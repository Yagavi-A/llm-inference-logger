package llmwrapper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yagavi/llm-inference-logger/pkg/models"
)

type AnthropicProvider struct {
	apiKey          string
	model           string
	maxOutputTokens int
	client          *http.Client
}

func (p *AnthropicProvider) Name() string { return "anthropic" }

func (p *AnthropicProvider) Complete(ctx context.Context, messages []models.ChatMessage) (ChatResult, error) {
	body, err := p.buildBody(messages, false)
	if err != nil {
		return ChatResult{}, err
	}
	respBody, err := p.doRequest(ctx, body, false)
	if err != nil {
		return ChatResult{}, err
	}
	return p.parseResponse(respBody)
}

func (p *AnthropicProvider) Stream(ctx context.Context, messages []models.ChatMessage, onChunk func(string) error) (ChatResult, error) {
	body, err := p.buildBody(messages, true)
	if err != nil {
		return ChatResult{}, err
	}
	resp, err := p.doRequestRaw(ctx, body, true)
	if err != nil {
		return ChatResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return ChatResult{}, fmt.Errorf("anthropic error %d: %s", resp.StatusCode, string(b))
	}

	var content strings.Builder
	var usage Usage
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event struct {
			Type  string `json:"type"`
			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			continue
		}
		if event.Type == "message_delta" {
			usage.PromptTokens = event.Usage.InputTokens
			usage.CompletionTokens = event.Usage.OutputTokens
			usage.TotalTokens = event.Usage.InputTokens + event.Usage.OutputTokens
		}
		if event.Type == "content_block_delta" && event.Delta.Text != "" {
			content.WriteString(event.Delta.Text)
			if onChunk != nil {
				if err := onChunk(event.Delta.Text); err != nil {
					return ChatResult{}, err
				}
			}
		}
	}
	u := usage
	return ChatResult{Content: content.String(), Usage: &u}, scanner.Err()
}

func (p *AnthropicProvider) buildBody(messages []models.ChatMessage, stream bool) ([]byte, error) {
	system := ""
	var msgs []map[string]string
	for _, m := range messages {
		if m.Role == models.RoleSystem {
			system = m.Content
			continue
		}
		role := "user"
		if m.Role == models.RoleAssistant {
			role = "assistant"
		}
		msgs = append(msgs, map[string]string{"role": role, "content": m.Content})
	}
	payload := map[string]any{
		"model":      p.model,
		"max_tokens": p.maxOutputTokens,
		"messages":   msgs,
	}
	if system != "" {
		payload["system"] = system
	}
	if stream {
		payload["stream"] = true
	}
	return json.Marshal(payload)
}

func (p *AnthropicProvider) doRequest(ctx context.Context, body []byte, stream bool) ([]byte, error) {
	resp, err := p.doRequestRaw(ctx, body, stream)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("anthropic error %d: %s", resp.StatusCode, string(respBody))
	}
	return respBody, nil
}

func (p *AnthropicProvider) doRequestRaw(ctx context.Context, body []byte, stream bool) (*http.Response, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY is missing")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	client := p.client
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

func (p *AnthropicProvider) parseResponse(respBody []byte) (ChatResult, error) {
	var parsed struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return ChatResult{}, err
	}
	var content strings.Builder
	for _, block := range parsed.Content {
		content.WriteString(block.Text)
	}
	usage := Usage{
		PromptTokens:     parsed.Usage.InputTokens,
		CompletionTokens: parsed.Usage.OutputTokens,
		TotalTokens:      parsed.Usage.InputTokens + parsed.Usage.OutputTokens,
	}
	return ChatResult{Content: content.String(), Usage: &usage}, nil
}
