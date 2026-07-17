// Package chunk 는 마크다운 문서를 검색 단위 조각으로 자른다.
//
// 전략: `## ` 섹션 헤더로 1차 분할한다. 코퍼스가 마크다운이라 섹션이 곧 의미 경계이고,
// 헤더가 그대로 인용 출처(section)가 된다. 섹션이 목표 크기를 넘으면 문단 단위로
// 다시 쪼개며 인접 조각을 겹친다(overlap). 경계에서 문맥이 끊겨 근거가 사라지는 것을 막는다.
package chunk

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

type Chunk struct {
	Source  string
	Section string
	Index   int
	Content string
	Hash    string
}

const (
	// 대략적 목표 크기(문자 기준). 한국어 혼용이라 토큰이 아니라 문자로 근사한다.
	targetChars  = 700
	overlapChars = 120
)

// Split 은 파일명과 마크다운 본문을 받아 조각 목록을 만든다.
func Split(source, markdown string) []Chunk {
	sections := splitByHeader(markdown)
	var chunks []Chunk
	idx := 0
	for _, sec := range sections {
		for _, body := range splitLong(sec.body) {
			text := strings.TrimSpace(body)
			if text == "" {
				continue
			}
			chunks = append(chunks, Chunk{
				Source:  source,
				Section: sec.header,
				Index:   idx,
				Content: text,
				Hash:    hash(sec.header + "\n" + text),
			})
			idx++
		}
	}
	return chunks
}

type section struct {
	header string
	body   string
}

// splitByHeader 는 `## ` 로 시작하는 줄을 섹션 경계로 삼는다.
func splitByHeader(md string) []section {
	lines := strings.Split(md, "\n")
	var out []section
	cur := section{header: "(intro)"}
	var buf []string
	flush := func() {
		cur.body = strings.Join(buf, "\n")
		out = append(out, cur)
		buf = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			cur = section{header: strings.TrimSpace(strings.TrimPrefix(trimmed, "##"))}
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			// 최상위 제목은 헤더 라벨로만 쓰고 본문에는 넣지 않는다.
			flush()
			cur = section{header: strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))}
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return out
}

// splitLong 은 목표 크기를 넘는 본문을 문단 단위로 쪼개고 overlap 을 준다.
func splitLong(body string) []string {
	body = strings.TrimSpace(body)
	if len([]rune(body)) <= targetChars {
		return []string{body}
	}
	paras := strings.Split(body, "\n\n")
	var out []string
	var cur strings.Builder
	for _, p := range paras {
		if cur.Len() > 0 && len([]rune(cur.String()))+len([]rune(p)) > targetChars {
			out = append(out, cur.String())
			// overlap: 직전 조각 끝부분을 다음 조각 앞에 실어 경계 문맥을 보존한다.
			cur.Reset()
			cur.WriteString(tail(out[len(out)-1], overlapChars))
			cur.WriteString("\n\n")
		}
		cur.WriteString(p)
		cur.WriteString("\n\n")
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, cur.String())
	}
	return out
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
