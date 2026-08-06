// Package judge 는 할루시네이션 가드 2층(LLM-as-judge)이다.
//
// 1층(guard, 규칙)은 답변의 [n] 인용이 컨텍스트 범위 안인지, 인용이 하나라도
// 있는지만 본다. 즉 "인용이 존재하고 번호가 유효한가"까지만 판정하고,
// 인용된 청크가 실제로 그 주장을 뒷받침하는지는 검사하지 않는다([1]을 아무
// 문장에나 붙여도 1층은 통과한다).
//
// 2층은 답변과 근거(검색된 청크)를 별도 LLM 호출에 주고, 각 주장이 근거로
// 실제 뒷받침되는지를 구조화 출력(JSON: grounded, unsupported)으로 판정한다.
//
// 정직한 한계(코드가 실제로 하는 그대로):
//   - 자기편향: 판정 모델이 생성 모델과 같은 Claude 계열이라 두 모델의 오류가
//     상관될 수 있다. 생성이 지어낸 것을 판정도 그럴듯하게 받아들일 수 있다.
//   - 주장 분해를 규칙적으로 하지 않는다. 답변을 문장 단위로 쪼개 인용과 1:1로
//     대조하는 것이 아니라, 답변 전체를 통째로 모델에게 준다. unsupported 목록은
//     판정 모델이 스스로 지목한 문장이지, 결정적 분해의 산물이 아니다.
//   - 근거를 전부 한꺼번에 준다. "인용 [n] 이 문장 n 을 뒷받침하는가"가 아니라
//     "검색된 근거 전체로 답변이 뒷받침되는가"를 본다. 인용 번호와 근거의 1:1
//     정합성은 검사하지 않는다.
//   - 비결정적이고 API 비용이 든다. 그래서 파이프라인은 1층을 통과한(=규칙만으로는
//     판정할 수 없는) 답변에만 2층을 호출한다.
package judge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Verdict 는 2층 판정 결과다.
type Verdict struct {
	Grounded    bool     // 모든 주장이 근거로 뒷받침되면 true
	Unsupported []string // 근거로 뒷받침되지 않는 주장(판정 모델이 지목)
	Reason      string
}

// Judge 는 근거 대비 답변의 사실성을 판정한다.
// evidence[i] 는 컨텍스트 [i+1] 번 청크의 본문이다(인용 번호와 정렬).
// 판정 인터페이스로 두어 파이프라인 로직을 실제 API 없이 mock 으로 단위 테스트한다.
type Judge interface {
	Judge(ctx context.Context, question, answer string, evidence []string) (Verdict, error)
}

// rawVerdict 는 판정 모델이 내는 JSON 스키마다.
type rawVerdict struct {
	Grounded    bool     `json:"grounded"`
	Unsupported []string `json:"unsupported"`
}

// parseVerdict 는 판정 모델의 원문 응답에서 JSON 을 뽑아 Verdict 로 바꾼다.
// 엄격 판정: grounded 플래그가 참이어도 unsupported 가 비어있지 않으면(모델이
// 스스로 모순되면) 통과로 보지 않는다. 가드는 보수적으로 판단한다.
func parseVerdict(s string) (Verdict, error) {
	js := extractJSON(s)
	if js == "" {
		return Verdict{}, fmt.Errorf("판정 응답에서 JSON 을 찾지 못했다: %q", s)
	}
	var rv rawVerdict
	if err := json.Unmarshal([]byte(js), &rv); err != nil {
		return Verdict{}, fmt.Errorf("판정 JSON 파싱 실패: %w", err)
	}

	grounded := rv.Grounded && len(rv.Unsupported) == 0
	v := Verdict{Grounded: grounded, Unsupported: rv.Unsupported}
	if grounded {
		v.Reason = "모든 주장이 근거로 뒷받침됨"
	} else {
		v.Reason = "근거로 뒷받침되지 않는 주장이 있음"
	}
	return v, nil
}

// extractJSON 은 앞뒤에 설명이 섞여 나와도 첫 '{' 와 마지막 '}' 사이를 잘라낸다.
// 모델이 코드블록이나 서론을 붙이는 경우를 견딘다.
func extractJSON(s string) string {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i < 0 || j < 0 || j < i {
		return ""
	}
	return s[i : j+1]
}
