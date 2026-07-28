package guard

import (
	"reflect"
	"testing"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name         string
		answer       string
		contextCount int
		wantGrounded bool
		wantCites    []int
		wantOOB      []int
	}{
		{
			name:         "정상 인용은 통과",
			answer:       "락이 풀린다 [1]. 경쟁이 생긴다 [2].",
			contextCount: 2,
			wantGrounded: true,
			wantCites:    []int{1, 2},
		},
		{
			name:         "인용이 하나도 없으면 차단",
			answer:       "락이 풀리고 경쟁이 발생한다.",
			contextCount: 2,
			wantGrounded: false,
		},
		{
			name:         "범위 밖 번호(위조 인용)는 차단",
			answer:       "근거는 [3] 이다.",
			contextCount: 2,
			wantGrounded: false,
			wantCites:    []int{3},
			wantOOB:      []int{3},
		},
		{
			name:         "0 번 인용도 범위 밖으로 차단",
			answer:       "근거 [0].",
			contextCount: 2,
			wantGrounded: false,
			wantCites:    []int{0},
			wantOOB:      []int{0},
		},
		{
			name:         "중복 인용은 한 번만 집계",
			answer:       "A [1]. B [1]. C [2].",
			contextCount: 2,
			wantGrounded: true,
			wantCites:    []int{1, 2},
		},
		{
			name:         "근거 없음 거절은 통과",
			answer:       "문서에 근거 없음",
			contextCount: 3,
			wantGrounded: true,
		},
		{
			name:         "공백 섞인 근거 없음 거절도 통과",
			answer:       "문서에  근거  없음",
			contextCount: 0,
			wantGrounded: true,
		},
		{
			name:         "일부만 범위 밖이어도 차단",
			answer:       "A [1]. B [5].",
			contextCount: 2,
			wantGrounded: false,
			wantCites:    []int{1, 5},
			wantOOB:      []int{5},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Check(tt.answer, tt.contextCount)
			if got.Grounded != tt.wantGrounded {
				t.Errorf("Grounded = %v, want %v (reason=%q)", got.Grounded, tt.wantGrounded, got.Reason)
			}
			if tt.wantCites != nil && !reflect.DeepEqual(got.Citations, tt.wantCites) {
				t.Errorf("Citations = %v, want %v", got.Citations, tt.wantCites)
			}
			if tt.wantOOB != nil && !reflect.DeepEqual(got.OutOfRange, tt.wantOOB) {
				t.Errorf("OutOfRange = %v, want %v", got.OutOfRange, tt.wantOOB)
			}
		})
	}
}
