package config

import (
	"os"
	"testing"
)

func TestGetenvFloat(t *testing.T) {
	t.Setenv("MAX_DISTANCE_TEST", "0.42")
	if got := getenvFloat("MAX_DISTANCE_TEST", 0.6); got != 0.42 {
		t.Errorf("환경변수 파싱 = %v, want 0.42", got)
	}
	if got := getenvFloat("MISSING_KEY_XYZ", 0.6); got != 0.6 {
		t.Errorf("미설정 시 기본값 = %v, want 0.6", got)
	}
	t.Setenv("MAX_DISTANCE_BAD", "not-a-number")
	if got := getenvFloat("MAX_DISTANCE_BAD", 0.6); got != 0.6 {
		t.Errorf("파싱 실패 시 기본값 = %v, want 0.6", got)
	}
}

func TestLoadDefaults(t *testing.T) {
	// 주변 환경변수의 영향을 받지 않도록 관련 키를 비운다.
	os.Unsetenv("MAX_DISTANCE")
	os.Unsetenv("TOP_K")

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MaxDistance != 0.6 {
		t.Errorf("MaxDistance 기본값 = %v, want 0.6", c.MaxDistance)
	}
	if c.TopK != 4 {
		t.Errorf("TopK 기본값 = %v, want 4", c.TopK)
	}
}
