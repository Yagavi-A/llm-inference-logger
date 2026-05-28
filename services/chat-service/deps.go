package main

import (
	"context"

	"github.com/yagavi/llm-inference-logger/pkg/llmwrapper"
	"github.com/yagavi/llm-inference-logger/pkg/models"
)

type conversationStore interface {
	CreateConversation(ctx context.Context, sessionID, title string) (models.Conversation, error)
	ListConversations(ctx context.Context, sessionID string) ([]models.Conversation, error)
	GetConversation(ctx context.Context, id string) (*models.Conversation, error)
	SetConversationStatus(ctx context.Context, id, status string) error
	AddMessage(ctx context.Context, conversationID string, role models.ChatRole, content string) error
	GetMessages(ctx context.Context, conversationID string) ([]models.ChatMessage, error)
	ListInferenceLogs(ctx context.Context, sessionID, conversationID string, limit int) ([]models.InferenceLogRecord, error)
}

type llmClient interface {
	Complete(ctx context.Context, sessionID, conversationID string, messages []models.ChatMessage) (llmwrapper.ChatResult, error)
	Stream(ctx context.Context, sessionID, conversationID string, messages []models.ChatMessage, onChunk func(string) error) (llmwrapper.ChatResult, error)
}
