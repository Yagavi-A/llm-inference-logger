package llmwrapper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yagavi/llm-inference-logger/pkg/models"
)

type GeminiProvider struct {
	apiKey          string
	model           string
	maxOutputTokens int
	client          *http.Client
}

func (p *GeminiProvider) Name() string { return "gemini" }

func (p *GeminiProvider) Complete(ctx context.Context, messages []models.ChatMessage) (ChatResult, error) {
	body, err := p.buildBody(messages)
	if err != nil {
		return ChatResult{}, err
	}
	respBody, err := p.doRequest(ctx, body)
	if err != nil {
		return ChatResult{}, err
	}
	return p.parseResponse(respBody)
}

// Gemini streaming uses a different API shape; fall back to full completion for assignment scope.
func (p *GeminiProvider) Stream(ctx context.Context, messages []models.ChatMessage, onChunk func(string) error) (ChatResult, error) {
	result, err := p.Complete(ctx, messages)
	if err != nil {
		return result, err
	}
	if onChunk != nil && result.Content != "" {
		if err := onChunk(result.Content); err != nil {
			return ChatResult{}, err
		}
	}
	return result, nil
}

func (p *GeminiProvider) buildBody(messages []models.ChatMessage) ([]byte, error) {
	var contents []map[string]any
	for _, m := range messages {
		if m.Role == models.RoleSystem {
			contents = append(contents, map[string]any{
				"role": "user",
				"parts": []map[string]string{
					{"text": "System: " + m.Content},
				},
			})
			continue
		}
		role := "user"
		if m.Role == models.RoleAssistant {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]string{{"text": m.Content}},
		})
	}
	return json.Marshal(map[string]any{
		"contents": contents,
		"generationConfig": map[string]any{
			"maxOutputTokens": p.maxOutputTokens,
		},
	})
}

func (p *GeminiProvider) doRequest(ctx context.Context, body []byte) ([]byte, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is missing")
	}
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", p.model, p.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := p.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gemini error %d: %s", resp.StatusCode, string(respBody))
	}
	return respBody, nil
}

func (p *GeminiProvider) parseResponse(respBody []byte) (ChatResult, error) {
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return ChatResult{}, err
	}
	var content strings.Builder
	if len(parsed.Candidates) > 0 {
		for _, part := range parsed.Candidates[0].Content.Parts {
			content.WriteString(part.Text)
		}
	}
	usage := Usage{
		PromptTokens:     parsed.UsageMetadata.PromptTokenCount,
		CompletionTokens: parsed.UsageMetadata.CandidatesTokenCount,
		TotalTokens:      parsed.UsageMetadata.TotalTokenCount,
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	return ChatResult{Content: content.String(), Usage: &usage}, nil
}
