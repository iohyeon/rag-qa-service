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

// Upsert 는 조각과 임베딩을 저장한다. content_hash 가 같으면 임베딩을 다시 쓰지 않는다(재색인 멱등).
func (s *Store) Upsert(ctx context.Context, c chunk.Chunk, embedding []float32) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chunks (source, section, chunk_index, content, content_hash, embedding)
		VALUES ($1, $2, $3, $4, $5, $6::vector)
		ON CONFLICT (source, chunk_index) DO UPDATE
		SET section = EXCLUDED.section,
		    content = EXCLUDED.content,
		    content_hash = EXCLUDED.content_hash,
		    embedding = EXCLUDED.embedding,
		    updated_at = now()
		WHERE chunks.content_hash <> EXCLUDED.content_hash`,
		c.Source, c.Section, c.Index, c.Content, c.Hash, vecToString(embedding))
	return err
}

// Result 는 검색된 근거 조각이다.
type Result struct {
	Source   string
	Section  string
	Content  string
	Distance float64
}

// Search 는 질의 벡터와 코사인 거리가 가까운 top-k 조각을 꺼낸다.
func (s *Store) Search(ctx context.Context, query []float32, topK int) ([]Result, error) {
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
	return out, rows.Err()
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
