package judge

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// systemPrompt 은 판정 모델을 "근거 밖은 모두 거짓"으로 세팅하고 JSON 만 강제한다.
const systemPrompt = `너는 RAG 답변 검증관이다. [근거]로 주어진 문서 조각만을 참으로 간주하고,
[답변]의 각 주장이 그 근거로 뒷받침되는지 판정한다.
규칙:
- 근거에서 직접 확인되지 않는 주장은 뒷받침되지 않는 것으로 본다.
- 근거에 없는 수치·사실·인과관계를 답변이 덧붙였다면 그 주장은 뒷받침되지 않는다.
- 출력은 오직 JSON 하나. 형식: {"grounded": <true|false>, "unsupported": [<뒷받침되지 않는 주장 문장>, ...]}
- 모든 주장이 뒷받침되면 grounded=true, unsupported=[].
- 하나라도 근거가 없으면 grounded=false 이고 unsupported 에 그 주장 문장을 담는다.
- 설명, 서론, 코드블록 없이 JSON 만 출력한다.`

// ClaudeJudge 는 Claude 를 별도 호출해 근거 대비 사실성을 판정하는 2층 구현이다.
// 생성(llm 패키지)과 별개의 호출·프롬프트를 쓴다.
type ClaudeJudge struct {
	inner anthropic.Client
	model string
	maxTk int64
}

var _ Judge = (*ClaudeJudge)(nil)

// NewClaude 는 생성 클라이언트(llm.New)와 같은 방식으로 키/모델을 받는다.
// 키가 비면 SDK 가 ANTHROPIC_API_KEY 환경변수를 쓴다.
func NewClaude(apiKey, model string, maxTokens int64) *ClaudeJudge {
	var opts []option.RequestOption
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	return &ClaudeJudge{inner: anthropic.NewClient(opts...), model: model, maxTk: maxTokens}
}

// Judge 는 비스트리밍 단발 호출로 판정 JSON 을 받아 파싱한다.
func (c *ClaudeJudge) Judge(ctx context.Context, question, answer string, evidence []string) (Verdict, error) {
	msg, err := c.inner.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: c.maxTk,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(buildPrompt(question, answer, evidence))),
		},
	})
	if err != nil {
		return Verdict{}, fmt.Errorf("판정 LLM 호출 실패: %w", err)
	}

	var b strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return parseVerdict(b.String())
}

// buildPrompt 은 번호 붙인 근거 + 질문 + 답변을 판정용으로 조립한다.
// 근거 번호는 인용 [n] 과 정렬된다.
func buildPrompt(question, answer string, evidence []string) string {
	var b strings.Builder
	b.WriteString("[근거]\n")
	for i, e := range evidence {
		fmt.Fprintf(&b, "[%d] %s\n\n", i+1, e)
	}
	b.WriteString("[질문]\n")
	b.WriteString(question)
	b.WriteString("\n\n[답변]\n")
	b.WriteString(answer)
	return b.String()
}
