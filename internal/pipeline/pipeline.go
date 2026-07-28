// Package pipeline 은 질의 온라인 경로를 조립한다:
// 질문 임베딩 → pgvector top-k 검색 → Claude 생성(인용 강제) → 인용 검증 가드.
package pipeline

import (
	"context"
	"time"

	"github.com/iohyeon/rag-qa-service/internal/embed"
	"github.com/iohyeon/rag-qa-service/internal/guard"
	"github.com/iohyeon/rag-qa-service/internal/llm"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

type Pipeline struct {
	embedder    *embed.Client
	store       *store.Store
	llm         *llm.Client
	topK        int
	maxDistance float64
}

func New(e *embed.Client, s *store.Store, l *llm.Client, topK int, maxDistance float64) *Pipeline {
	return &Pipeline{embedder: e, store: s, llm: l, topK: topK, maxDistance: maxDistance}
}

// Answer 는 관측 지표(검색 지연, 생성 지연)를 함께 담아 반환한다.
type Answer struct {
	Text        string
	Sources     []store.Result
	Guard       guard.Report
	RetrieveMS  int64
	GenerateMS  int64
}

// Ask 는 한 질문을 처리한다. sink 는 생성 토큰을 실시간으로 흘려보낼 콜백(스트리밍)이다.
func (p *Pipeline) Ask(ctx context.Context, question string, sink func(string)) (Answer, error) {
	// 1) 질문 임베딩 + 검색
	t0 := time.Now()
	qvec, err := p.embedder.EmbedOne(ctx, question)
	if err != nil {
		return Answer{}, err
	}
	results, err := p.store.Search(ctx, qvec, p.topK, p.maxDistance)
	if err != nil {
		return Answer{}, err
	}
	retrieveMS := time.Since(t0).Milliseconds()

	// 검색이 비면(또는 거리 임계값에 다 걸러지면) 생성으로 넘어가지 않고 즉시 거절한다(garbage-in 방지).
	if len(results) == 0 {
		return Answer{
			Text:       "문서에 근거 없음",
			Guard:      guard.Report{Grounded: true, Reason: "검색 결과 없음"},
			RetrieveMS: retrieveMS,
		}, nil
	}

	// 2) 생성(인용 강제)
	t1 := time.Now()
	text, err := p.llm.Generate(ctx, question, results, sink)
	if err != nil {
		return Answer{}, err
	}
	generateMS := time.Since(t1).Milliseconds()

	// 3) 인용 검증 가드
	report := guard.Check(text, len(results))

	return Answer{
		Text:       text,
		Sources:    results,
		Guard:      report,
		RetrieveMS: retrieveMS,
		GenerateMS: generateMS,
	}, nil
}
