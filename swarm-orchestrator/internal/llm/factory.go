package llm

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Config holds resolved LLM provider settings. All fields are optional —
// NewFromEnv() fills them in from environment variables.
type Config struct {
	Provider string
	APIKey   string
	BaseURL  string
	Model    string
}

// NewFromEnv creates an LLMClient from environment variables.
// Returns nil (not an error) when no provider is configured so callers can
// gracefully degrade. Returns an error only on an explicitly configured but
// broken provider.
//
// Auto-detect priority:
//  1. Explicit LLM_PROVIDER env var
//  2. ANTHROPIC_API_KEY present → anthropic
//  3. OPENAI_API_KEY present → openai
//  4. Ollama reachable at http://localhost:11434 → ollama
//  5. nil (no LLM configured)
func NewFromEnv() (LLMClient, error) {
	provider := os.Getenv("LLM_PROVIDER")
	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	model := os.Getenv("LLM_MODEL")

	if provider == "" {
		if k := os.Getenv("ANTHROPIC_API_KEY"); k != "" {
			provider = "anthropic"
			if apiKey == "" {
				apiKey = k
			}
		} else if k := os.Getenv("OPENAI_API_KEY"); k != "" {
			provider = "openai"
			if apiKey == "" {
				apiKey = k
			}
		} else if ollamaReachable() {
			provider = "ollama"
		}
	}

	if provider == "" {
		return nil, nil // no LLM configured — not an error
	}

	return New(Config{Provider: provider, APIKey: apiKey, BaseURL: baseURL, Model: model})
}

// New creates an LLMClient from an explicit Config.
func New(cfg Config) (LLMClient, error) {
	switch strings.ToLower(cfg.Provider) {
	case "anthropic":
		if cfg.APIKey == "" {
			cfg.APIKey = os.Getenv("ANTHROPIC_API_KEY")
		}
		if cfg.APIKey == "" {
			return nil, fmt.Errorf("anthropic provider requires LLM_API_KEY or ANTHROPIC_API_KEY")
		}
		return newAnthropicClient(cfg.APIKey, cfg.Model), nil

	case "openai":
		if cfg.APIKey == "" {
			cfg.APIKey = os.Getenv("OPENAI_API_KEY")
		}
		return newOpenAIClient("openai", cfg.BaseURL, cfg.APIKey, cfg.Model), nil

	case "openrouter":
		return newOpenAIClient("openrouter", cfg.BaseURL, cfg.APIKey, cfg.Model), nil

	case "ollama":
		return newOpenAIClient("ollama", cfg.BaseURL, "", cfg.Model), nil

	default:
		return nil, fmt.Errorf("unknown LLM provider: %q (valid: anthropic, openai, openrouter, ollama)", cfg.Provider)
	}
}

func ollamaReachable() bool {
	c := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := c.Get("http://localhost:11434")
	if err != nil {
		return false
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode < 500
}
