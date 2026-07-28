// index 는 corpus 디렉터리의 마크다운을 색인한다(오프라인 경로).
// 청킹 → 배치 임베딩 → pgvector upsert. 문서 변경 시 다시 실행한다.
//
//	go run ./cmd/index --dir ./corpus
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/iohyeon/rag-qa-service/internal/chunk"
	"github.com/iohyeon/rag-qa-service/internal/config"
	"github.com/iohyeon/rag-qa-service/internal/embed"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

func main() {
	dir := flag.String("dir", "./corpus", "색인할 마크다운 디렉터리")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	emb := embed.New(cfg.EmbedderURL)

	files, err := filepath.Glob(filepath.Join(*dir, "*.md"))
	if err != nil {
		log.Fatal(err)
	}
	if len(files) == 0 {
		log.Fatalf("색인할 .md 파일이 없다: %s", *dir)
	}

	total := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		source := filepath.Base(f)
		chunks := chunk.Split(source, string(raw))
		if len(chunks) == 0 {
			continue
		}

		// 배치 임베딩: 조각을 모아 한 번에 사이드카로 보낸다.
		texts := make([]string, len(chunks))
		for i, c := range chunks {
			texts[i] = c.Content
		}
		vecs, err := emb.Embed(ctx, texts)
		if err != nil {
			log.Fatal(err)
		}
		if len(vecs) != len(chunks) {
			log.Fatalf("임베딩 개수 불일치: chunks=%d vecs=%d", len(chunks), len(vecs))
		}

		// 한 트랜잭션에서 통째로 재색인한다: 조각을 upsert 하고, 문서가 짧아져 조각 수가
		// 줄었을 때 이전 색인에서 남은 높은 chunk_index 행(유령 조각)을 지운다(재색인 멱등).
		if err := st.Reindex(ctx, source, chunks, vecs); err != nil {
			log.Fatal(err)
		}
		total += len(chunks)
		fmt.Printf("색인: %-40s %3d 조각\n", source, len(chunks))
	}
	fmt.Printf("완료: %d개 파일, %d 조각\n", len(files), total)
}
