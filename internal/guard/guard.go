// Package guard 는 할루시네이션 가드 1층(규칙 기반)이다.
// 답변의 [n] 인용이 실제 컨텍스트 번호 범위 안인지, 인용이 하나라도 있는지 검사한다.
// 범위 밖 번호(지어낸 인용)나 인용이 전혀 없는 사실 답변을 걸러낸다.
package guard

import (
	"regexp"
	"strconv"
)

var citationRe = regexp.MustCompile(`\[(\d+)\]`)

type Report struct {
	Grounded   bool  // 통과 여부
	Citations  []int // 답변에서 실제로 인용된 번호(중복 제거)
	OutOfRange []int // 컨텍스트 범위를 벗어난 인용 번호
	Reason     string
}

// Check 는 답변 텍스트와 컨텍스트 개수(contextCount)를 받아 인용을 검증한다.
func Check(answer string, contextCount int) Report {
	// "문서에 근거 없음" 은 정직한 거절이므로 통과로 본다.
	if IsRefusal(answer) {
		return Report{Grounded: true, Reason: "근거 없음 거절(정상)"}
	}

	seen := map[int]bool{}
	var cites, oob []int
	for _, m := range citationRe.FindAllStringSubmatch(answer, -1) {
		n, _ := strconv.Atoi(m[1])
		if seen[n] {
			continue
		}
		seen[n] = true
		cites = append(cites, n)
		if n < 1 || n > contextCount {
			oob = append(oob, n)
		}
	}

	switch {
	case len(cites) == 0:
		return Report{Grounded: false, Reason: "인용이 하나도 없다(근거 미표기)"}
	case len(oob) > 0:
		return Report{Grounded: false, Citations: cites, OutOfRange: oob,
			Reason: "존재하지 않는 컨텍스트 번호를 인용했다(위조 인용)"}
	default:
		return Report{Grounded: true, Citations: cites, Reason: "인용 검증 통과"}
	}
}

// IsRefusal 은 답변이 "문서에 근거 없음" 형태의 정직한 거절인지 판정한다.
// 가드 2층(judge)은 검증할 주장이 없는 이 거절에는 호출하지 않는다.
func IsRefusal(answer string) bool {
	return regexp.MustCompile(`문서에\s*근거\s*없음`).MatchString(answer)
}
