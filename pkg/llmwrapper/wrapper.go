package llmwrapper

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	"github.com/yagavi/llm-inference-logger/pkg/models"
	"github.com/yagavi/llm-inference-logger/pkg/redact"
	appmetrics "github.com/yagavi/llm-inference-logger/pkg/metrics"
	"github.com/yagavi/llm-inference-logger/pkg/retry"
)

type Config struct {
	ProviderName  string
	APIKey        string
	BaseURL       string
	Model         string
	AnthropicKey  string
	GeminiKey     string
	MaxOutputTokens int
	KafkaBrokers  []string
	KafkaTopic    string
	KafkaDLQTopic string
}

type Wrapper struct {
	cfg      Config
	provider Provider
	producer sarama.SyncProducer
}

type ChatResult struct {
	Content   string
	Usage     *Usage
	LatencyMs int64
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func New(cfg Config) (*Wrapper, error) {
	producerCfg := sarama.NewConfig()
	producerCfg.Producer.Return.Successes = true
	producerCfg.Producer.RequiredAcks = sarama.WaitForLocal

	producer, err := sarama.NewSyncProducer(cfg.KafkaBrokers, producerCfg)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}

	provider, err := NewProvider(ProviderConfig{
		Name:            cfg.ProviderName,
		APIKey:          cfg.APIKey,
		Model:           cfg.Model,
		BaseURL:         cfg.BaseURL,
		AnthropicKey:    cfg.AnthropicKey,
		GeminiKey:       cfg.GeminiKey,
		MaxOutputTokens: cfg.MaxOutputTokens,
	})
	if err != nil {
		producer.Close()
		return nil, err
	}

	return &Wrapper{cfg: cfg, provider: provider, producer: producer}, nil
}

func (w *Wrapper) Close() error {
	return w.producer.Close()
}

func (w *Wrapper) ProviderName() string {
	return w.provider.Name()
}

func (w *Wrapper) Model() string {
	return w.cfg.Model
}

func (w *Wrapper) Complete(ctx context.Context, sessionID, conversationID string, messages []models.ChatMessage) (ChatResult, error) {
	started := time.Now().UTC()
	inputPreview := redact.Text(truncate(previewMessages(messages), 280))

	result, err := w.provider.Complete(ctx, messages)
	ended := time.Now().UTC()
	latency := ended.Sub(started).Milliseconds()

	if err != nil {
		_ = w.publishLog(sessionID, conversationID, started, ended, "error", inputPreview, "", nil, err)
		return ChatResult{}, err
	}

	_ = w.publishLog(sessionID, conversationID, started, ended, "success", inputPreview, redact.Text(truncate(result.Content, 280)), result.Usage, nil)
	return ChatResult{Content: result.Content, Usage: result.Usage, LatencyMs: latency}, nil
}

func (w *Wrapper) Stream(ctx context.Context, sessionID, conversationID string, messages []models.ChatMessage, onChunk func(string) error) (ChatResult, error) {
	started := time.Now().UTC()
	inputPreview := redact.Text(truncate(previewMessages(messages), 280))

	result, err := w.provider.Stream(ctx, messages, onChunk)
	ended := time.Now().UTC()
	latency := ended.Sub(started).Milliseconds()

	if err != nil {
		_ = w.publishLog(sessionID, conversationID, started, ended, "error", inputPreview, "", nil, err)
		return ChatResult{}, err
	}

	_ = w.publishLog(sessionID, conversationID, started, ended, "success", inputPreview, redact.Text(truncate(result.Content, 280)), result.Usage, nil)
	return ChatResult{Content: result.Content, Usage: result.Usage, LatencyMs: latency}, nil
}

func (w *Wrapper) publishLog(sessionID, conversationID string, started, ended time.Time, status, inputPreview, outputPreview string, usage *Usage, callErr error) error {
	logID := uuid.NewString()
	logEntry := models.InferenceLog{
		LogID:            logID,
		SessionID:        sessionID,
		ConversationID:   conversationID,
		Provider:         w.provider.Name(),
		Model:            w.cfg.Model,
		RequestStartedAt: started.Format(time.RFC3339Nano),
		RequestEndedAt:   ended.Format(time.RFC3339Nano),
		LatencyMs:        ended.Sub(started).Milliseconds(),
		Status:           status,
		InputPreview:     inputPreview,
		OutputPreview:    outputPreview,
	}
	if usage != nil {
		p, c, t := usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens
		logEntry.PromptTokens, logEntry.CompletionTokens, logEntry.TotalTokens = &p, &c, &t
	}
	if callErr != nil {
		logEntry.ErrorMessage = truncate(callErr.Error(), 280)
	}

	data, err := json.Marshal(logEntry)
	if err != nil {
		return err
	}

	msg := &sarama.ProducerMessage{
		Topic: w.cfg.KafkaTopic,
		Key:   sarama.StringEncoder(logID),
		Value: sarama.ByteEncoder(data),
	}

	publishErr := retry.Do("kafka-publish", 3, 500*time.Millisecond, func() error {
		_, _, err := w.producer.SendMessage(msg)
		return err
	})
	if publishErr != nil {
		appmetrics.KafkaPublishErrors.Inc()
		log.Printf("kafka publish failed logId=%s: %v", logID, publishErr)
		if w.cfg.KafkaDLQTopic != "" {
			if _, _, dlqErr := w.producer.SendMessage(&sarama.ProducerMessage{
				Topic: w.cfg.KafkaDLQTopic,
				Key:   sarama.StringEncoder(logID),
				Value: sarama.ByteEncoder(data),
			}); dlqErr != nil {
				log.Printf("kafka dlq publish failed logId=%s: %v", logID, dlqErr)
			} else {
				appmetrics.KafkaDLQPublished.Inc()
			}
		}
		return publishErr
	}
	return nil
}

func previewMessages(messages []models.ChatMessage) string {
	parts := make([]string, 0, len(messages))
	for _, m := range messages {
		parts = append(parts, fmt.Sprintf("%s: %s", m.Role, m.Content))
	}
	return strings.Join(parts, "\n")
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}
