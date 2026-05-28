package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yagavi/llm-inference-logger/pkg/llmwrapper"
	"github.com/yagavi/llm-inference-logger/pkg/models"
)

type mockStore struct {
	conversations map[string]models.Conversation
	messages      map[string][]models.ChatMessage
	logs          []models.InferenceLogRecord
}

func newMockStore() *mockStore {
	return &mockStore{
		conversations: map[string]models.Conversation{},
		messages:      map[string][]models.ChatMessage{},
		logs:          []models.InferenceLogRecord{},
	}
}

func (m *mockStore) CreateConversation(_ context.Context, sessionID, title string) (models.Conversation, error) {
	c := models.Conversation{
		ID: "conv-1", SessionID: sessionID, Title: title, Status: "active",
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	m.conversations[c.ID] = c
	return c, nil
}

func (m *mockStore) ListConversations(_ context.Context, sessionID string) ([]models.Conversation, error) {
	var out []models.Conversation
	for _, c := range m.conversations {
		if c.SessionID == sessionID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *mockStore) GetConversation(_ context.Context, id string) (*models.Conversation, error) {
	c, ok := m.conversations[id]
	if !ok {
		return nil, errNotFound{}
	}
	return &c, nil
}

func (m *mockStore) SetConversationStatus(_ context.Context, id, status string) error {
	c, ok := m.conversations[id]
	if !ok {
		return errNotFound{}
	}
	c.Status = status
	m.conversations[id] = c
	return nil
}

func (m *mockStore) AddMessage(_ context.Context, conversationID string, role models.ChatRole, content string) error {
	m.messages[conversationID] = append(m.messages[conversationID], models.ChatMessage{Role: role, Content: content})
	return nil
}

func (m *mockStore) GetMessages(_ context.Context, conversationID string) ([]models.ChatMessage, error) {
	return m.messages[conversationID], nil
}

func (m *mockStore) ListInferenceLogs(_ context.Context, sessionID, conversationID string, _ int) ([]models.InferenceLogRecord, error) {
	var out []models.InferenceLogRecord
	for _, l := range m.logs {
		if sessionID != "" && l.SessionID != sessionID {
			continue
		}
		if conversationID != "" && l.ConversationID != conversationID {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

type errNotFound struct{}

func (errNotFound) Error() string { return "not found" }

type mockLLM struct {
	reply string
}

func (m *mockLLM) Complete(_ context.Context, _, _ string, _ []models.ChatMessage) (llmwrapper.ChatResult, error) {
	return llmwrapper.ChatResult{Content: m.reply, LatencyMs: 10}, nil
}

func (m *mockLLM) Stream(_ context.Context, _, _ string, _ []models.ChatMessage, onChunk func(string) error) (llmwrapper.ChatResult, error) {
	if onChunk != nil {
		_ = onChunk(m.reply)
	}
	return llmwrapper.ChatResult{Content: m.reply, LatencyMs: 10}, nil
}

func TestHealth(t *testing.T) {
	s := &server{store: newMockStore(), wrapper: &mockLLM{reply: "hi"}}
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestCreateSession(t *testing.T) {
	s := &server{store: newMockStore(), wrapper: &mockLLM{}}
	req := httptest.NewRequest(http.MethodPost, "/api/session", nil)
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, req)
	var body map[string]string
	_ = json.NewDecoder(rec.Body).Decode(&body)
	if body["sessionId"] == "" {
		t.Fatal("expected sessionId")
	}
}

func TestChat_success(t *testing.T) {
	store := newMockStore()
	s := &server{store: store, wrapper: &mockLLM{reply: "Hello there"}, context: 6}
	conv, _ := store.CreateConversation(context.Background(), "sess-1", "Test")

	body := `{"sessionId":"sess-1","message":"hi"}`
	req := httptest.NewRequest(http.MethodPost, "/api/conversations/"+conv.ID+"/chat", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	msg := resp["message"].(map[string]any)
	if msg["content"] != "Hello there" {
		t.Fatalf("got %v", msg["content"])
	}
}

func TestChat_cancelledConversation(t *testing.T) {
	store := newMockStore()
	conv, _ := store.CreateConversation(context.Background(), "sess-1", "Test")
	_ = store.SetConversationStatus(context.Background(), conv.ID, "cancelled")
	s := &server{store: store, wrapper: &mockLLM{reply: "nope"}, context: 6}

	body := `{"sessionId":"sess-1","message":"hi"}`
	req := httptest.NewRequest(http.MethodPost, "/api/conversations/"+conv.ID+"/chat", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestListInferenceLogs(t *testing.T) {
	store := newMockStore()
	store.logs = []models.InferenceLogRecord{{
		ID: "1", LogID: "log-1", SessionID: "sess-1", ConversationID: "conv-1",
		Provider: "groq", Model: "llama", Status: "success", LatencyMs: 100,
		InputPreview: "user: hi", OutputPreview: "hello", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}}
	s := &server{store: store, wrapper: &mockLLM{}}
	req := httptest.NewRequest(http.MethodGet, "/api/inference-logs?sessionId=sess-1", nil)
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var resp struct {
		Logs []models.InferenceLogRecord `json:"logs"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if len(resp.Logs) != 1 {
		t.Fatalf("got %d logs", len(resp.Logs))
	}
}
