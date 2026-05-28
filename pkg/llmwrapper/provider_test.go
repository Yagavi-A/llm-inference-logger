package llmwrapper

import "testing"

func TestNewProvider_groq(t *testing.T) {
	p, err := NewProvider(ProviderConfig{
		Name:    "groq",
		APIKey:  "test",
		BaseURL: "https://api.groq.com/openai/v1",
		Model:   "llama-3.1-8b-instant",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "groq" {
		t.Fatalf("got %q", p.Name())
	}
}

func TestNewProvider_anthropic(t *testing.T) {
	p, err := NewProvider(ProviderConfig{Name: "anthropic", AnthropicKey: "k", Model: "claude-3-5-haiku-20241022"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "anthropic" {
		t.Fatalf("got %q", p.Name())
	}
}

func TestNewProvider_unsupported(t *testing.T) {
	_, err := NewProvider(ProviderConfig{Name: "unknown-vendor"})
	if err == nil {
		t.Fatal("expected error")
	}
}
