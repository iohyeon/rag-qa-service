package chunk

import (
	"strings"
	"testing"
)

func TestSplitByHeaderSections(t *testing.T) {
	md := "# 제목\n\n## 섹션 A\n본문 a\n\n## 섹션 B\n본문 b\n"
	chunks := Split("doc.md", md)

	if len(chunks) != 2 {
		t.Fatalf("조각 수 = %d, want 2 (%+v)", len(chunks), chunks)
	}
	if chunks[0].Section != "섹션 A" || chunks[1].Section != "섹션 B" {
		t.Errorf("섹션 라벨 = %q,%q", chunks[0].Section, chunks[1].Section)
	}
	if chunks[0].Content != "본문 a" || chunks[1].Content != "본문 b" {
		t.Errorf("본문 = %q,%q", chunks[0].Content, chunks[1].Content)
	}
	for i, c := range chunks {
		if c.Source != "doc.md" {
			t.Errorf("chunk[%d].Source = %q, want doc.md", i, c.Source)
		}
	}
}

// Index 는 문서 전체에서 0-based 연속이어야 한다. Reindex 의 유령행 삭제 하한(firstStaleIndex)이
// 이 성질에 의존하므로 회귀로 고정한다.
func TestSplitContiguousZeroBasedIndex(t *testing.T) {
	md := manyParas("## 섹션\n", 6, 300) // 목표 크기(700)를 넘겨 여러 조각으로 쪼개지게 만든다.
	chunks := Split("doc.md", md)

	if len(chunks) < 2 {
		t.Fatalf("여러 조각으로 쪼개져야 한다: len=%d", len(chunks))
	}
	for i, c := range chunks {
		if c.Index != i {
			t.Errorf("chunk[%d].Index = %d, 0-based 연속이 아니다", i, c.Index)
		}
	}
}

// 문서가 짧아지면 조각 수가 줄고 최대 인덱스도 내려간다 = 이전 색인의 높은 인덱스 행이 유령으로 남는
// 조건. firstStaleIndex(=조각 수)가 그 유령 삭제 하한으로 정확함을 함께 확인한다.
func TestSplitShrinkReducesIndexes(t *testing.T) {
	long := manyParas("## 섹션\n", 6, 300)
	short := "## 섹션\n짧아진 본문\n"

	longChunks := Split("doc.md", long)
	shortChunks := Split("doc.md", short)

	if len(shortChunks) >= len(longChunks) {
		t.Fatalf("짧은 문서 조각 수(%d)가 긴 문서(%d)보다 작아야 한다", len(shortChunks), len(longChunks))
	}
	maxLong := longChunks[len(longChunks)-1].Index
	maxShort := shortChunks[len(shortChunks)-1].Index
	if maxShort >= maxLong {
		t.Fatalf("짧은 문서 최대 인덱스(%d)가 긴 문서(%d)보다 작아야 유령행이 생긴다", maxShort, maxLong)
	}
	// 재색인 후 short 조각 수(=삭제 하한) 이상의 인덱스(maxShort+1..maxLong)가 유령으로 남아야 함을 확인.
	if len(shortChunks) > maxLong {
		t.Fatalf("삭제 하한(%d)이 긴 문서 최대 인덱스(%d)보다 크면 유령행이 없다", len(shortChunks), maxLong)
	}
}

func TestSplitSkipsEmpty(t *testing.T) {
	if got := Split("doc.md", "   \n\n  \n"); len(got) != 0 {
		t.Errorf("빈 문서는 조각 0 이어야 한다: %+v", got)
	}
}

// manyParas 는 header 아래에 para 개의 문단(각 chars 글자)을 빈 줄로 이어 붙인 마크다운을 만든다.
func manyParas(header string, para, chars int) string {
	var b strings.Builder
	b.WriteString(header)
	for i := 0; i < para; i++ {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(strings.Repeat("가", chars))
	}
	b.WriteString("\n")
	return b.String()
}
