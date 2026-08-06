// Package pipeline 은 질의 온라인 경로를 조립한다:
// 질문 임베딩 → pgvector top-k 검색 → Claude 생성(인용 강제) → 인용 검증 가드.
package pipeline

import (
	"context"
	"time"

	"github.com/iohyeon/rag-qa-service/internal/embed"
	"github.com/iohyeon/rag-qa-service/internal/guard"
	"github.com/iohyeon/rag-qa-service/internal/judge"
	"github.com/iohyeon/rag-qa-service/internal/llm"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

type Pipeline struct {
	embedder    *embed.Client
	store       *store.Store
	llm         *llm.Client
	topK        int
	maxDistance float64
	judge       judge.Judge // nil 이면 2층 비활성(1층 규칙만)
}

// Option 은 파이프라인의 선택적 구성이다.
type Option func(*Pipeline)

// WithJudge 는 가드 2층(LLM-as-judge)을 켠다. 넘기지 않으면 2층은 비활성이다.
func WithJudge(j judge.Judge) Option {
	return func(p *Pipeline) { p.judge = j }
}

func New(e *embed.Client, s *store.Store, l *llm.Client, topK int, maxDistance float64, opts ...Option) *Pipeline {
	p := &Pipeline{embedder: e, store: s, llm: l, topK: topK, maxDistance: maxDistance}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Answer 는 관측 지표(검색 지연, 생성 지연)를 함께 담아 반환한다.
type Answer struct {
	Text       string
	Sources    []store.Result
	Guard      guard.Report   // 1층: 규칙(인용 검증)
	Judge      *judge.Verdict // 2층: LLM-as-judge. nil 이면 미실행(비활성이거나 1층에서 판정됨)
	RetrieveMS int64
	GenerateMS int64
}

// Accepted 는 두 층을 모두 통과했는지를 최종 판정한다.
// 1층이 막았거나, 2층이 실행됐고 뒷받침 실패면 반려한다.
func (a Answer) Accepted() bool {
	if !a.Guard.Grounded {
		return false
	}
	if a.Judge != nil && !a.Judge.Grounded {
		return false
	}
	return true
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

	// 3) 계층 방어 가드: 1층(규칙) → 통과분에 한해 2층(judge)
	report, verdict := p.evaluate(ctx, question, text, results)

	return Answer{
		Text:       text,
		Sources:    results,
		Guard:      report,
		Judge:      verdict,
		RetrieveMS: retrieveMS,
		GenerateMS: generateMS,
	}, nil
}

// evaluate 는 계층 방어 로직이다(임베더/스토어/LLM 과 무관하게 순수 판정만 하므로
// mock judge 로 단위 테스트할 수 있다).
//
// 싼 층 먼저: 1층(규칙)이 막았거나(인용 없음·위조 인용), 정직한 거절이거나,
// 2층이 비활성이면 비싼 judge 호출을 건너뛴다. 규칙만으로는 판정할 수 없는
// (=인용이 유효하지만 실제 뒷받침 여부가 애매한) 답변에만 2층을 호출한다.
func (p *Pipeline) evaluate(ctx context.Context, question, text string, results []store.Result) (guard.Report, *judge.Verdict) {
	report := guard.Check(text, len(results))
	if !report.Grounded || guard.IsRefusal(text) || p.judge == nil {
		return report, nil
	}

	evidence := make([]string, len(results))
	for i, r := range results {
		evidence[i] = r.Content
	}

	v, err := p.judge.Judge(ctx, question, text, evidence)
	if err != nil {
		// 판정 호출 실패는 fail-open: 1층은 이미 통과했으므로 그 결과를 유지한다.
		// (판정기 장애가 답변 전체를 막지 않게 한다.)
		return report, nil
	}
	return report, &v
}
