// Package config 는 환경변수에서 실행 설정을 읽는다.
package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL   string
	EmbedderURL   string
	AnthropicKey  string
	ClaudeModel   string
	TopK          int
	MaxTokens     int64
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:  getenv("DATABASE_URL", "postgres://rag:rag@localhost:5432/rag?sslmode=disable"),
		EmbedderURL:  getenv("EMBEDDER_URL", "http://localhost:18080"),
		AnthropicKey: os.Getenv("ANTHROPIC_API_KEY"),
		ClaudeModel:  getenv("CLAUDE_MODEL", "claude-opus-4-8"),
		TopK:         getenvInt("TOP_K", 4),
		MaxTokens:    int64(getenvInt("MAX_TOKENS", 1024)),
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
