package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/yagavi/llm-inference-logger/pkg/llmwrapper"
	appmetrics "github.com/yagavi/llm-inference-logger/pkg/metrics"
	"github.com/yagavi/llm-inference-logger/pkg/models"
	"github.com/yagavi/llm-inference-logger/pkg/retry"
	"github.com/yagavi/llm-inference-logger/pkg/store"
)

type server struct {
	store   conversationStore
	wrapper llmClient
	context int
}

func main() {
	ctx := context.Background()
	databaseURL := env("DATABASE_URL", "postgres://llm:llm@localhost:5432/llm_logger?sslmode=disable")
	kafkaBrokers := strings.Split(env("KAFKA_BROKERS", "localhost:9092"), ",")

	var pg *store.PostgresStore
	if err := retry.Do("postgres", 20, 3*time.Second, func() error {
		var err error
		pg, err = store.NewPostgresStore(ctx, databaseURL)
		return err
	}); err != nil {
		log.Fatalf("postgres init failed: %v", err)
	}
	defer pg.Close()

	var wrapper *llmwrapper.Wrapper
	if err := retry.Do("kafka-producer", 20, 3*time.Second, func() error {
		var err error
		wrapper, err = llmwrapper.New(llmwrapper.Config{
			ProviderName:  env("PROVIDER_NAME", "groq"),
			APIKey:        os.Getenv("OPENAI_API_KEY"),
			BaseURL:       env("OPENAI_BASE_URL", "https://api.groq.com/openai/v1"),
			Model:         env("OPENAI_MODEL", "llama-3.1-8b-instant"),
			AnthropicKey:  os.Getenv("ANTHROPIC_API_KEY"),
			GeminiKey:     os.Getenv("GEMINI_API_KEY"),
			MaxOutputTokens: envInt("MAX_OUTPUT_TOKENS", 256),
			KafkaBrokers:  kafkaBrokers,
			KafkaTopic:    env("KAFKA_TOPIC", "inference-logs"),
			KafkaDLQTopic: env("KAFKA_DLQ_TOPIC", "inference-logs-dlq"),
		})
		return err
	}); err != nil {
		log.Fatalf("llm wrapper init failed: %v", err)
	}
	defer wrapper.Close()

	s := &server{
		store:   pg,
		wrapper: wrapper,
		context: envInt("CONTEXT_WINDOW", 6),
	}

	port := env("PORT", "8080")
	log.Printf("backend listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, newRouter(s)))
}

func (s *server) createSession(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"sessionId": uuid.NewString()})
}

func (s *server) createConversation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"sessionId"`
		Title     string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId is required"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "New conversation"
	}
	conv, err := s.store.CreateConversation(r.Context(), req.SessionID, title)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, conv)
}

func (s *server) listConversations(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId query param is required"})
		return
	}
	conversations, err := s.store.ListConversations(r.Context(), sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": conversations})
}

func (s *server) getMessages(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conv, err := s.store.GetConversation(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Conversation not found"})
		return
	}
	messages, err := s.store.GetMessages(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conv, "messages": messages})
}

func (s *server) cancelConversation(w http.ResponseWriter, r *http.Request) {
	s.updateStatus(w, r, "cancelled")
}

func (s *server) resumeConversation(w http.ResponseWriter, r *http.Request) {
	s.updateStatus(w, r, "active")
}

func (s *server) updateStatus(w http.ResponseWriter, r *http.Request, status string) {
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetConversation(r.Context(), id); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Conversation not found"})
		return
	}
	if err := s.store.SetConversationStatus(r.Context(), id, status); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) chat(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		SessionID string `json:"sessionId"`
		Message   string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SessionID == "" || strings.TrimSpace(req.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId and message are required"})
		return
	}

	_, messages, err := s.prepareChat(r, id, req.SessionID, req.Message)
	if err != nil {
		writeChatError(w, err)
		return
	}

	start := time.Now()
	result, err := s.wrapper.Complete(r.Context(), req.SessionID, id, messages)
	appmetrics.LLMRequestDuration.WithLabelValues("backend").Observe(time.Since(start).Seconds())
	if err != nil {
		appmetrics.LLMRequestsTotal.WithLabelValues("backend", "error").Inc()
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	appmetrics.LLMRequestsTotal.WithLabelValues("backend", "success").Inc()

	if err := s.store.AddMessage(r.Context(), id, models.RoleAssistant, result.Content); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message": map[string]string{"role": "assistant", "content": result.Content},
		"metrics": map[string]any{
			"latencyMs": result.LatencyMs,
			"usage":     result.Usage,
		},
	})
}

func (s *server) chatStream(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		SessionID string `json:"sessionId"`
		Message   string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SessionID == "" || strings.TrimSpace(req.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId and message are required"})
		return
	}

	conv, messages, err := s.prepareChat(r, id, req.SessionID, req.Message)
	if err != nil {
		writeChatError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = flushResponse(w)

	start := time.Now()
	var fullContent strings.Builder
	result, err := s.wrapper.Stream(r.Context(), req.SessionID, id, messages, func(chunk string) error {
		fullContent.WriteString(chunk)
		payload, _ := json.Marshal(map[string]string{"type": "chunk", "content": chunk})
		return writeSSE(w, payload)
	})
	appmetrics.LLMRequestDuration.WithLabelValues("backend").Observe(time.Since(start).Seconds())
	if err != nil {
		appmetrics.LLMRequestsTotal.WithLabelValues("backend", "error").Inc()
		payload, _ := json.Marshal(map[string]string{"type": "error", "error": err.Error()})
		_ = writeSSE(w, payload)
		return
	}
	appmetrics.LLMRequestsTotal.WithLabelValues("backend", "success").Inc()

	content := fullContent.String()
	if content == "" {
		content = result.Content
	}
	if err := s.store.AddMessage(r.Context(), id, models.RoleAssistant, content); err != nil {
		payload, _ := json.Marshal(map[string]string{"type": "error", "error": err.Error()})
		_ = writeSSE(w, payload)
		return
	}

	donePayload, _ := json.Marshal(map[string]any{
		"type": "done",
		"metrics": map[string]any{
			"latencyMs": result.LatencyMs,
			"usage":     result.Usage,
		},
		"conversation": conv,
	})
	_ = writeSSE(w, donePayload)
}

func (s *server) listInferenceLogs(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("sessionId")
	conversationID := r.URL.Query().Get("conversationId")
	limit := envInt("LOGS_LIMIT", 50)
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil {
			limit = n
		}
	}
	logs, err := s.store.ListInferenceLogs(r.Context(), sessionID, conversationID, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

type chatPrepError struct {
	status  int
	message string
}

func (e *chatPrepError) Error() string { return e.message }

func (s *server) prepareChat(r *http.Request, id, sessionID, message string) (*models.Conversation, []models.ChatMessage, error) {
	conv, err := s.store.GetConversation(r.Context(), id)
	if err != nil || conv.SessionID != sessionID {
		return nil, nil, &chatPrepError{status: http.StatusNotFound, message: "Conversation not found"}
	}
	if conv.Status == "cancelled" {
		return nil, nil, &chatPrepError{status: http.StatusConflict, message: "Conversation is cancelled. Resume before chatting."}
	}
	if err := s.store.AddMessage(r.Context(), id, models.RoleUser, strings.TrimSpace(message)); err != nil {
		return nil, nil, &chatPrepError{status: http.StatusInternalServerError, message: err.Error()}
	}
	history, err := s.store.GetMessages(r.Context(), id)
	if err != nil {
		return nil, nil, &chatPrepError{status: http.StatusInternalServerError, message: err.Error()}
	}
	if len(history) > s.context {
		history = history[len(history)-s.context:]
	}
	messages := append([]models.ChatMessage{{
		Role:    models.RoleSystem,
		Content: "You are a concise and helpful assistant. Keep answers accurate and practical.",
	}}, history...)
	return conv, messages, nil
}

func writeChatError(w http.ResponseWriter, err error) {
	if ce, ok := err.(*chatPrepError); ok {
		writeJSON(w, ce.status, map[string]string{"error": ce.message})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
