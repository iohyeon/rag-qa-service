package pipeline

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/iohyeon/rag-qa-service/internal/judge"
	"github.com/iohyeon/rag-qa-service/internal/store"
)

// fakeJudge 는 실제 Claude API 없이 2층 로직을 검증하기 위한 mock 이다.
// 호출 횟수와 넘겨받은 근거를 기록해 계층 순서와 배선을 단언할 수 있게 한다.
type fakeJudge struct {
	calls       int
	verdict     judge.Verdict
	err         error
	gotEvidence []string
}

func (f *fakeJudge) Judge(_ context.Context, _, _ string, evidence []string) (judge.Verdict, error) {
	f.calls++
	f.gotEvidence = evidence
	return f.verdict, f.err
}

func twoChunks() []store.Result {
	return []store.Result{
		{Content: "락이 풀린다"},
		{Content: "경쟁이 생긴다"},
	}
}

// TestEvaluate_LayerOrdering 은 계층 방어의 순서와 각 경로를 검증한다.
// 핵심: 1층 실패 시 2층(judge)은 호출되지 않는다(싼 층 먼저).
func TestEvaluate_LayerOrdering(t *testing.T) {
	tests := []struct {
		name         string
		text         string
		verdict      judge.Verdict
		judgeErr     error
		enableJudge  bool
		wantGuardOK  bool // 1층 통과 여부
		wantJudgeNil bool // 2층 verdict 가 nil 인가(미실행)
		wantCalls    int  // judge 호출 횟수
		wantAccepted bool // 최종 승인
	}{
		{
			name:         "1층 통과 + 2층 뒷받침 → 승인, judge 1회 호출",
			text:         "락이 풀린다 [1]. 경쟁이 생긴다 [2].",
			verdict:      judge.Verdict{Grounded: true},
			enableJudge:  true,
			wantGuardOK:  true,
			wantJudgeNil: false,
			wantCalls:    1,
			wantAccepted: true,
		},
		{
			name:         "1층 통과 + 2층 뒷받침 실패 → 반려, judge 1회 호출",
			text:         "락이 풀린다 [1]. 화성에 물이 있다 [2].",
			verdict:      judge.Verdict{Grounded: false, Unsupported: []string{"화성에 물이 있다"}},
			enableJudge:  true,
			wantGuardOK:  true,
			wantJudgeNil: false,
			wantCalls:    1,
			wantAccepted: false,
		},
		{
			name:         "1층 실패(인용 없음) → 2층 미호출",
			text:         "락이 풀리고 경쟁이 발생한다.",
			enableJudge:  true,
			wantGuardOK:  false,
			wantJudgeNil: true,
			wantCalls:    0,
			wantAccepted: false,
		},
		{
			name:         "1층 실패(위조 인용) → 2층 미호출",
			text:         "근거는 [3] 이다.",
			enableJudge:  true,
			wantGuardOK:  false,
			wantJudgeNil: true,
			wantCalls:    0,
			wantAccepted: false,
		},
		{
			name:         "정직한 거절 → 2층 미호출, 승인",
			text:         "문서에 근거 없음",
			enableJudge:  true,
			wantGuardOK:  true,
			wantJudgeNil: true,
			wantCalls:    0,
			wantAccepted: true,
		},
		{
			name:         "2층 비활성 → judge 미호출, 1층만으로 승인",
			text:         "락이 풀린다 [1]. 경쟁이 생긴다 [2].",
			enableJudge:  false,
			wantGuardOK:  true,
			wantJudgeNil: true,
			wantCalls:    0,
			wantAccepted: true,
		},
		{
			name:         "2층 호출 실패 → fail-open, 1층 결과 유지·승인",
			text:         "락이 풀린다 [1]. 경쟁이 생긴다 [2].",
			judgeErr:     errors.New("판정기 장애"),
			enableJudge:  true,
			wantGuardOK:  true,
			wantJudgeNil: true,
			wantCalls:    1,
			wantAccepted: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeJudge{verdict: tt.verdict, err: tt.judgeErr}
			p := &Pipeline{}
			if tt.enableJudge {
				p.judge = fake
			}

			report, verdict := p.evaluate(context.Background(), "질문", tt.text, twoChunks())

			if report.Grounded != tt.wantGuardOK {
				t.Errorf("1층 Grounded = %v, want %v (reason=%q)", report.Grounded, tt.wantGuardOK, report.Reason)
			}
			if (verdict == nil) != tt.wantJudgeNil {
				t.Errorf("2층 verdict nil = %v, want %v", verdict == nil, tt.wantJudgeNil)
			}
			if fake.calls != tt.wantCalls {
				t.Errorf("judge 호출 횟수 = %d, want %d", fake.calls, tt.wantCalls)
			}

			ans := Answer{Guard: report, Judge: verdict}
			if got := ans.Accepted(); got != tt.wantAccepted {
				t.Errorf("Accepted() = %v, want %v", got, tt.wantAccepted)
			}
		})
	}
}

// TestEvaluate_EvidenceWiring 은 컨텍스트 청크 본문이 그대로 judge 에 전달되는지 확인한다.
func TestEvaluate_EvidenceWiring(t *testing.T) {
	fake := &fakeJudge{verdict: judge.Verdict{Grounded: true}}
	p := &Pipeline{judge: fake}

	p.evaluate(context.Background(), "질문", "락이 풀린다 [1]. 경쟁이 생긴다 [2].", twoChunks())

	want := []string{"락이 풀린다", "경쟁이 생긴다"}
	if !reflect.DeepEqual(fake.gotEvidence, want) {
		t.Errorf("judge 에 전달된 근거 = %v, want %v", fake.gotEvidence, want)
	}
}
