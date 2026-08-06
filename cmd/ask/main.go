// ask 는 질문 하나를 받아 RAG 파이프라인을 돌린다(온라인 경로).
// 생성 토큰을 실시간 스트리밍하고, 답 아래에 출처와 인용 검증 결과를 붙인다.
//
//	go run ./cmd/ask "분산락 TTL이 트랜잭션보다 먼저 만료되면?"
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/iohyeon/rag-qa-service/internal/config"
	"github.com/iohyeon/rag-qa-service/internal/embed"
	"github.com/iohyeon/rag-qa-service/internal/judge"
	"github.com/iohyeon/rag-qa-service/internal/llm"
	"github.com/iohyeon/rag-qa-service/internal/pipeline"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

func main() {
	question := strings.TrimSpace(strings.Join(os.Args[1:], " "))
	if question == "" {
		log.Fatal(`사용법: go run ./cmd/ask "질문"`)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := cfg.RequireAnthropicKey(); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	// 가드 2층(LLM-as-judge)은 설정으로 켜고 끈다. 켜면 생성과 같은 모델로
	// 별도 판정 호출이 붙는다.
	var opts []pipeline.Option
	if cfg.JudgeEnabled {
		opts = append(opts, pipeline.WithJudge(
			judge.NewClaude(cfg.AnthropicKey, cfg.ClaudeModel, cfg.MaxTokens),
		))
	}

	p := pipeline.New(
		embed.New(cfg.EmbedderURL),
		st,
		llm.New(cfg.AnthropicKey, cfg.ClaudeModel, cfg.MaxTokens),
		cfg.TopK,
		cfg.MaxDistance,
		opts...,
	)

	fmt.Printf("Q: %s\n\nA: ", question)
	ans, err := p.Ask(ctx, question, func(tok string) { fmt.Print(tok) })
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println()

	// 출처
	if len(ans.Sources) > 0 {
		fmt.Println("\n[출처]")
		for i, s := range ans.Sources {
			fmt.Printf("  [%d] %s / %s (거리 %.3f)\n", i+1, s.Source, s.Section, s.Distance)
		}
	}

	// 할루시네이션 가드: 1층(규칙) + 2층(judge) 계층 방어
	fmt.Printf("\n[가드 1층·규칙] %s — %s\n", passMark(ans.Guard.Grounded), ans.Guard.Reason)

	switch {
	case ans.Judge != nil:
		fmt.Printf("[가드 2층·judge] %s — %s\n", passMark(ans.Judge.Grounded), ans.Judge.Reason)
		for _, u := range ans.Judge.Unsupported {
			fmt.Printf("    · 근거 없는 주장: %s\n", u)
		}
	case cfg.JudgeEnabled:
		fmt.Println("[가드 2층·judge] SKIP — 1층에서 판정되어 호출 안 함")
	default:
		fmt.Println("[가드 2층·judge] OFF — JUDGE_ENABLED=false")
	}

	if !ans.Accepted() {
		fmt.Println("  근거를 벗어난 답이다. 서비스라면 이 답을 반려하고 '문서에 근거 없음'으로 대체한다.")
	}

	// 관측 지표
	fmt.Printf("\n[관측] 검색 %dms, 생성 %dms\n", ans.RetrieveMS, ans.GenerateMS)
}

func passMark(ok bool) string {
	if ok {
		return "PASS"
	}
	return "BLOCK"
}
