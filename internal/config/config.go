// Package config 는 환경변수에서 실행 설정을 읽는다.
package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL  string
	EmbedderURL  string
	AnthropicKey string
	ClaudeModel  string
	TopK         int
	MaxTokens    int64
	// MaxDistance 는 검색 근거로 인정할 최대 코사인 거리(0에 가까울수록 유사).
	// pgvector `<=>` 는 코사인 거리(=1-코사인유사도)로 범위는 [0,2] 다.
	// 이 값보다 먼(=덜 유사한) 조각은 근거에서 버린다. 무관한 질문에 "가장 덜 먼" 조각을
	// 억지로 주입하는 것을 막기 위한 임계값이다.
	MaxDistance float64
	// JudgeEnabled 는 할루시네이션 가드 2층(LLM-as-judge)을 켤지 결정한다.
	// 켜면 질의마다 판정용 Claude 호출이 한 번 더 들어간다(비용 증가). 끄면 1층(규칙)만.
	JudgeEnabled bool
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:  getenv("DATABASE_URL", "postgres://rag:rag@localhost:5432/rag?sslmode=disable"),
		EmbedderURL:  getenv("EMBEDDER_URL", "http://localhost:18080"),
		AnthropicKey: os.Getenv("ANTHROPIC_API_KEY"),
		ClaudeModel:  getenv("CLAUDE_MODEL", "claude-opus-4-8"),
		TopK:         getenvInt("TOP_K", 4),
		MaxTokens:    int64(getenvInt("MAX_TOKENS", 1024)),
		// 기본값 0.6: paraphrase-multilingual-MiniLM 계열에서 관련 조각은 대개 거리 0.2~0.5,
		// 무관한 조각은 0.7 이상으로 벌어진다. 0.6 이면 관련 근거는 살리고 무관 근거는 걸러낸다.
		// 0 이하로 두면 필터를 끈다(항상 topK 반환).
		MaxDistance: getenvFloat("MAX_DISTANCE", 0.6),
		// 기본값 true: 인용 가드가 이 레포의 차별점이라 2층까지 켜 둔다.
		// 비용을 아끼려면 JUDGE_ENABLED=false 로 1층만 돌린다.
		JudgeEnabled: getenvBool("JUDGE_ENABLED", true),
	}
	return c, nil
}

// RequireAnthropicKey 는 생성 단계 실행 전에 키 존재를 확인한다(색인만 할 땐 불필요).
func (c Config) RequireAnthropicKey() error {
	if c.AnthropicKey == "" {
		return fmt.Errorf("ANTHROPIC_API_KEY 가 설정되지 않았다 (.env 확인)")
	}
	return nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getenvInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func getenvBool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
