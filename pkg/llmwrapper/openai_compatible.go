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

type OpenAICompatibleProvider struct {
	name            string
	apiKey          string
	baseURL         string
	model           string
	maxOutputTokens int
	client          *http.Client
}

func (p *OpenAICompatibleProvider) Name() string { return p.name }

func (p *OpenAICompatibleProvider) Complete(ctx context.Context, messages []models.ChatMessage) (ChatResult, error) {
	body, err := json.Marshal(map[string]any{
		"model":      p.model,
		"messages":   messages,
		"temperature": 0.3,
		"max_tokens": p.maxOutputTokens,
	})
	if err != nil {
		return ChatResult{}, err
	}
	respBody, err := p.doRequest(ctx, body, false)
	if err != nil {
		return ChatResult{}, err
	}
	return parseOpenAIResponse(respBody)
}

func (p *OpenAICompatibleProvider) Stream(ctx context.Context, messages []models.ChatMessage, onChunk func(string) error) (ChatResult, error) {
	body, err := json.Marshal(map[string]any{
		"model":      p.model,
		"messages":   messages,
		"temperature": 0.3,
		"max_tokens": p.maxOutputTokens,
		"stream":     true,
	})
	if err != nil {
		return ChatResult{}, err
	}
	resp, err := p.post(ctx, body, true)
	if err != nil {
		return ChatResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return ChatResult{}, fmt.Errorf("provider error %d: %s", resp.StatusCode, string(b))
	}

	var content strings.Builder
	var usage Usage
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *Usage `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			usage = *chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		part := chunk.Choices[0].Delta.Content
		if part == "" {
			continue
		}
		content.WriteString(part)
		if onChunk != nil {
			if err := onChunk(part); err != nil {
				return ChatResult{}, err
			}
		}
	}
	return ChatResult{Content: content.String(), Usage: &usage}, scanner.Err()
}

func (p *OpenAICompatibleProvider) doRequest(ctx context.Context, body []byte, stream bool) ([]byte, error) {
	resp, err := p.post(ctx, body, stream)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("provider error %d: %s", resp.StatusCode, string(respBody))
	}
	return respBody, nil
}

func (p *OpenAICompatibleProvider) post(ctx context.Context, body []byte, stream bool) (*http.Response, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("API key is missing for provider %s", p.name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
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

func parseOpenAIResponse(respBody []byte) (ChatResult, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage Usage `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return ChatResult{}, err
	}
	content := ""
	if len(parsed.Choices) > 0 {
		content = parsed.Choices[0].Message.Content
	}
	usage := parsed.Usage
	return ChatResult{Content: content, Usage: &usage}, nil
}
