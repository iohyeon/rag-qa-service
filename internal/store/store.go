// Package store 는 pgvector 에 조각을 저장하고 코사인 top-k 로 검색한다.
// 벡터는 `[0.1,0.2,...]` 문자열로 보내 SQL 에서 ::vector 로 캐스팅한다(별도 드라이버 타입 불필요).
package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/iohyeon/rag-qa-service/internal/chunk"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("DB 연결 실패: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// upsertSQL 은 조각 한 개를 저장한다. content_hash 가 같으면 임베딩을 다시 쓰지 않는다(변경분만 갱신).
const upsertSQL = `
	INSERT INTO chunks (source, section, chunk_index, content, content_hash, embedding)
	VALUES ($1, $2, $3, $4, $5, $6::vector)
	ON CONFLICT (source, chunk_index) DO UPDATE
	SET section = EXCLUDED.section,
	    content = EXCLUDED.content,
	    content_hash = EXCLUDED.content_hash,
	    embedding = EXCLUDED.embedding,
	    updated_at = now()
	WHERE chunks.content_hash <> EXCLUDED.content_hash`

// Reindex 는 한 source 의 조각을 한 트랜잭션에서 통째로 다시 색인한다.
//
// 버그 배경: upsert 만 하면 ON CONFLICT (source, chunk_index) 로 겹치는 순번만 갱신하고,
// 문서가 짧아져 조각 수가 줄면 이전 색인의 높은 chunk_index 행이 유령으로 남아 계속 검색됐다.
// 즉 재색인이 멱등이 아니었다.
//
// 해결: 이번 색인 조각들을 모두 upsert 한 뒤, 이번 색인의 조각 수(=유효 인덱스 0..N-1)를
// 초과하는 이전 색인 행을 같은 트랜잭션에서 지운다. 삽입과 삭제가 원자적으로 일어나 중간에
// 유령 조각이 검색되는 창이 없다. Split 이 0-based 연속 인덱스를 부여하므로 firstStaleIndex
// (= 조각 수)가 곧 삭제 하한이다.
func (s *Store) Reindex(ctx context.Context, source string, chunks []chunk.Chunk, embeddings [][]float32) error {
	if len(chunks) != len(embeddings) {
		return fmt.Errorf("조각/임베딩 개수 불일치: chunks=%d embeddings=%d", len(chunks), len(embeddings))
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // Commit 성공 후의 Rollback 은 무해(no-op).

	for i, c := range chunks {
		if _, err := tx.Exec(ctx, upsertSQL,
			c.Source, c.Section, c.Index, c.Content, c.Hash, vecToString(embeddings[i])); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM chunks WHERE source = $1 AND chunk_index >= $2`,
		source, firstStaleIndex(chunks)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// firstStaleIndex 는 이번 색인이 만든 조각들을 받아, 삭제해야 할 chunk_index 하한을 돌려준다.
// Split 이 0-based 연속 인덱스를 주므로 유효 인덱스는 0..len-1 이고, len 이상은 이전 색인의 유령 행이다.
// (순수 함수로 분리해 DB 없이 회귀 테스트할 수 있게 한다.)
func firstStaleIndex(chunks []chunk.Chunk) int { return len(chunks) }

// Result 는 검색된 근거 조각이다.
type Result struct {
	Source   string
	Section  string
	Content  string
	Distance float64
}

// Search 는 질의 벡터와 코사인 거리가 가까운 top-k 조각을 꺼낸 뒤, maxDistance 보다 먼
// (=덜 유사한) 조각을 버린다. 무관한 질문이 들어오면 결과가 비어 파이프라인의 "근거 없음"
// 경로로 빠진다. maxDistance <= 0 이면 필터를 끈다(항상 topK 반환).
func (s *Store) Search(ctx context.Context, query []float32, topK int, maxDistance float64) ([]Result, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT source, section, content, embedding <=> $1::vector AS distance
		FROM chunks
		ORDER BY embedding <=> $1::vector
		LIMIT $2`,
		vecToString(query), topK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Result
	for rows.Next() {
		var r Result
		if err := rows.Scan(&r.Source, &r.Section, &r.Content, &r.Distance); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return filterByDistance(out, maxDistance), nil
}

// filterByDistance 는 최대 거리 임계값을 넘는 결과를 버린다. results 는 거리 오름차순 정렬을
// 가정하지만 순서에 의존하지 않고 각 항목을 검사한다. maxDistance <= 0 이면 필터를 끄고 그대로
// 돌려준다. 전부 걸러지면 nil 을 돌려줘 호출부가 len==0 으로 "근거 없음" 처리를 하게 한다.
// (순수 함수라 DB 없이 회귀 테스트할 수 있다.)
func filterByDistance(results []Result, maxDistance float64) []Result {
	if maxDistance <= 0 {
		return results
	}
	var kept []Result
	for _, r := range results {
		if r.Distance <= maxDistance {
			kept = append(kept, r)
		}
	}
	return kept
}

// vecToString 은 []float32 를 pgvector 리터럴 `[v1,v2,...]` 로 만든다.
func vecToString(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
