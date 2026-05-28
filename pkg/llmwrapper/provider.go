package llmwrapper

import (
	"context"
	"fmt"
	"strings"

	"github.com/yagavi/llm-inference-logger/pkg/models"
)

// Provider implements chat completion for a specific LLM vendor.
type Provider interface {
	Name() string
	Complete(ctx context.Context, messages []models.ChatMessage) (ChatResult, error)
	Stream(ctx context.Context, messages []models.ChatMessage, onChunk func(string) error) (ChatResult, error)
}

type ProviderConfig struct {
	Name          string
	APIKey        string
	Model         string
	BaseURL       string // openai-compatible
	AnthropicKey  string
	GeminiKey     string
	MaxOutputTokens int
}

func NewProvider(cfg ProviderConfig) (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(cfg.Name))
	switch name {
	case "openai", "groq", "openrouter", "":
		return &OpenAICompatibleProvider{
			name:            defaultName(name, "openai"),
			apiKey:          cfg.APIKey,
			baseURL:         cfg.BaseURL,
			model:           cfg.Model,
			maxOutputTokens: defaultTokens(cfg.MaxOutputTokens),
		}, nil
	case "anthropic", "claude":
		key := cfg.AnthropicKey
		if key == "" {
			key = cfg.APIKey
		}
		return &AnthropicProvider{
			apiKey:          key,
			model:           defaultModel(cfg.Model, "claude-3-5-haiku-20241022"),
			maxOutputTokens: defaultTokens(cfg.MaxOutputTokens),
		}, nil
	case "gemini", "google":
		key := cfg.GeminiKey
		if key == "" {
			key = cfg.APIKey
		}
		return &GeminiProvider{
			apiKey:          key,
			model:           defaultModel(cfg.Model, "gemini-2.0-flash"),
			maxOutputTokens: defaultTokens(cfg.MaxOutputTokens),
		}, nil
	default:
		return nil, fmt.Errorf("unsupported provider: %s (use openai, groq, anthropic, or gemini)", cfg.Name)
	}
}

func defaultName(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func defaultModel(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func defaultTokens(value int) int {
	if value <= 0 {
		return 256
	}
	return value
}
