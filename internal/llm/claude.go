// Package llm 은 검색된 근거로 Claude 에 답을 생성시킨다.
// 시스템 프롬프트로 "컨텍스트에만 근거"와 "문장마다 [n] 인용"을 강제한다.
// 인용 번호는 guard 패키지에서 실제 컨텍스트 범위와 대조해 검증한다.
package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

const systemPrompt = `너는 주어진 컨텍스트에만 근거해 한국어로 답한다.
규칙:
- 각 문장 끝에, 근거가 된 컨텍스트 번호를 [n] 형식으로 표기한다.
- 근거가 없는 내용은 쓰지 말고, 답을 못 하겠으면 "문서에 근거 없음"이라고만 답한다.
- 컨텍스트에 없는 수치나 사실을 지어내지 않는다.`

type Client struct {
	inner anthropic.Client
	model string
	maxTk int64
}

func New(apiKey, model string, maxTokens int64) *Client {
	// 키가 있으면 옵션으로 주고, 없으면 SDK 가 ANTHROPIC_API_KEY 환경변수를 쓴다.
	var opts []option.RequestOption
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	c := anthropic.NewClient(opts...)
	return &Client{inner: c, model: model, maxTk: maxTokens}
}

// Generate 는 근거 조각으로 프롬프트를 조립하고, 토큰을 스트리밍 출력하며 최종 답을 모아 돌려준다.
func (c *Client) Generate(ctx context.Context, question string, results []store.Result, sink func(string)) (string, error) {
	user := buildPrompt(question, results)

	stream := c.inner.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: c.maxTk,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(user)),
		},
	})

	var answer strings.Builder
	for stream.Next() {
		event := stream.Current()
		switch ev := event.AsAny().(type) {
		case anthropic.ContentBlockDeltaEvent:
			if d, ok := ev.Delta.AsAny().(anthropic.TextDelta); ok {
				answer.WriteString(d.Text)
				if sink != nil {
					sink(d.Text)
				}
			}
		}
	}
	if err := stream.Err(); err != nil {
		return "", fmt.Errorf("Claude 생성 실패: %w", err)
	}
	return answer.String(), nil
}

// buildPrompt 은 컨텍스트를 번호와 출처로 감싼다. 이 번호가 인용/가드의 기준이 된다.
func buildPrompt(question string, results []store.Result) string {
	var b strings.Builder
	b.WriteString("[컨텍스트]\n")
	for i, r := range results {
		fmt.Fprintf(&b, "[%d] (출처: %s / %s)\n%s\n\n", i+1, r.Source, r.Section, r.Content)
	}
	b.WriteString("[질문]\n")
	b.WriteString(question)
	return b.String()
}
