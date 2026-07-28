package store

import (
	"testing"

	"github.com/iohyeon/rag-qa-service/internal/chunk"
)

// Task C 회귀: 거리 임계값 필터. 무관한(먼) 조각을 버리고, 다 걸러지면 nil(len==0)을 돌려줘
// 파이프라인의 "근거 없음" 경로로 빠지게 한다.
func TestFilterByDistance(t *testing.T) {
	results := []Result{
		{Source: "a", Distance: 0.10},
		{Source: "b", Distance: 0.55},
		{Source: "c", Distance: 0.80}, // 임계값(0.6) 초과 → 버림
	}

	kept := filterByDistance(results, 0.6)
	if len(kept) != 2 {
		t.Fatalf("남은 결과 = %d, want 2 (%+v)", len(kept), kept)
	}
	if kept[0].Source != "a" || kept[1].Source != "b" {
		t.Errorf("남은 출처 = %q,%q", kept[0].Source, kept[1].Source)
	}
}

func TestFilterByDistanceThresholdIsInclusive(t *testing.T) {
	results := []Result{{Source: "edge", Distance: 0.6}}
	if got := filterByDistance(results, 0.6); len(got) != 1 {
		t.Errorf("경계값(거리==임계값)은 살려야 한다: %+v", got)
	}
}

func TestFilterByDistanceAllDropped(t *testing.T) {
	results := []Result{{Distance: 0.9}, {Distance: 1.2}}
	got := filterByDistance(results, 0.6)
	if len(got) != 0 {
		t.Errorf("전부 임계값 초과면 빈 결과여야 한다: %+v", got)
	}
}

func TestFilterByDistanceDisabled(t *testing.T) {
	results := []Result{{Distance: 0.9}, {Distance: 1.9}}
	if got := filterByDistance(results, 0); len(got) != 2 {
		t.Errorf("maxDistance<=0 이면 필터를 꺼야 한다: %+v", got)
	}
	if got := filterByDistance(results, -1); len(got) != 2 {
		t.Errorf("음수 maxDistance 도 필터 꺼짐: %+v", got)
	}
}

// Task B 회귀: 유령행 삭제 하한 = 이번 색인 조각 수. Split 이 0-based 연속 인덱스를 주므로
// 유효 인덱스는 0..N-1 이고 N 이상은 삭제 대상이다.
func TestFirstStaleIndex(t *testing.T) {
	cases := []int{0, 1, 3, 10}
	for _, n := range cases {
		chunks := make([]chunk.Chunk, n)
		for i := range chunks {
			chunks[i].Index = i
		}
		if got := firstStaleIndex(chunks); got != n {
			t.Errorf("firstStaleIndex(len=%d) = %d, want %d", n, got, n)
		}
	}
}

func TestVecToString(t *testing.T) {
	if got := vecToString([]float32{0.1, 0.2, -0.5}); got != "[0.1,0.2,-0.5]" {
		t.Errorf("vecToString = %q", got)
	}
	if got := vecToString(nil); got != "[]" {
		t.Errorf("빈 벡터 = %q, want []", got)
	}
}
