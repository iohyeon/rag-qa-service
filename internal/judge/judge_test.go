package judge

import (
	"reflect"
	"testing"
)

func TestParseVerdict(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		wantErr      bool
		wantGrounded bool
		wantUnsup    []string
	}{
		{
			name:         "모두 뒷받침되면 통과",
			raw:          `{"grounded": true, "unsupported": []}`,
			wantGrounded: true,
		},
		{
			name:         "근거 없는 주장이 있으면 차단",
			raw:          `{"grounded": false, "unsupported": ["경쟁이 생긴다"]}`,
			wantGrounded: false,
			wantUnsup:    []string{"경쟁이 생긴다"},
		},
		{
			name:         "서론·코드블록이 섞여 나와도 JSON 만 추출",
			raw:          "다음은 판정 결과입니다:\n```json\n{\"grounded\": true, \"unsupported\": []}\n```",
			wantGrounded: true,
		},
		{
			name:         "grounded=true 인데 unsupported 가 있으면 보수적으로 차단",
			raw:          `{"grounded": true, "unsupported": ["지어낸 수치"]}`,
			wantGrounded: false,
			wantUnsup:    []string{"지어낸 수치"},
		},
		{
			name:    "JSON 이 없으면 에러",
			raw:     "판정할 수 없습니다",
			wantErr: true,
		},
		{
			name:    "깨진 JSON 은 에러",
			raw:     `{"grounded": tru`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVerdict(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("에러를 기대했지만 nil (got=%+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("예상치 못한 에러: %v", err)
			}
			if got.Grounded != tt.wantGrounded {
				t.Errorf("Grounded = %v, want %v", got.Grounded, tt.wantGrounded)
			}
			if tt.wantUnsup != nil && !reflect.DeepEqual(got.Unsupported, tt.wantUnsup) {
				t.Errorf("Unsupported = %v, want %v", got.Unsupported, tt.wantUnsup)
			}
		})
	}
}
