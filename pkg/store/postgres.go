package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yagavi/llm-inference-logger/pkg/models"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) Close() {
	s.pool.Close()
}

func (s *PostgresStore) CreateConversation(ctx context.Context, sessionID, title string) (models.Conversation, error) {
	id := uuid.NewString()
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO conversations (id, session_id, title, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', $4, $4)
	`, id, sessionID, title, now)
	if err != nil {
		return models.Conversation{}, err
	}
	return models.Conversation{
		ID: id, SessionID: sessionID, Title: title, Status: "active",
		CreatedAt: now.Format(time.RFC3339Nano), UpdatedAt: now.Format(time.RFC3339Nano),
	}, nil
}

func (s *PostgresStore) ListConversations(ctx context.Context, sessionID string) ([]models.Conversation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, session_id, title, status, created_at, updated_at
		FROM conversations
		WHERE session_id = $1
		ORDER BY updated_at DESC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Conversation
	for rows.Next() {
		var c models.Conversation
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&c.ID, &c.SessionID, &c.Title, &c.Status, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		c.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		c.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
		out = append(out, c)
	}
	if out == nil {
		out = []models.Conversation{}
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetConversation(ctx context.Context, id string) (*models.Conversation, error) {
	var c models.Conversation
	var createdAt, updatedAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, session_id, title, status, created_at, updated_at
		FROM conversations WHERE id = $1
	`, id).Scan(&c.ID, &c.SessionID, &c.Title, &c.Status, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	c.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
	c.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	return &c, nil
}

func (s *PostgresStore) SetConversationStatus(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE conversations SET status = $1, updated_at = $2 WHERE id = $3
	`, status, time.Now().UTC(), id)
	return err
}

func (s *PostgresStore) AddMessage(ctx context.Context, conversationID string, role models.ChatRole, content string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chat_messages (id, conversation_id, role, content, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, uuid.NewString(), conversationID, role, content, time.Now().UTC())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE conversations SET updated_at = $1 WHERE id = $2`, time.Now().UTC(), conversationID)
	return err
}

func (s *PostgresStore) GetMessages(ctx context.Context, conversationID string) ([]models.ChatMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT role, content FROM chat_messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC
	`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ChatMessage
	for rows.Next() {
		var m models.ChatMessage
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []models.ChatMessage{}
	}
	return out, rows.Err()
}

func (s *PostgresStore) ListInferenceLogs(ctx context.Context, sessionID, conversationID string, limit int) ([]models.InferenceLogRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `
		SELECT id, log_id, session_id, conversation_id, provider, model,
			request_started_at, request_ended_at, latency_ms, status,
			prompt_tokens, completion_tokens, total_tokens,
			input_preview, output_preview, error_message, created_at
		FROM inference_logs
		WHERE ($1 = '' OR session_id = $1)
		  AND ($2 = '' OR conversation_id = $2)
		ORDER BY created_at DESC
		LIMIT $3
	`
	rows, err := s.pool.Query(ctx, query, sessionID, conversationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.InferenceLogRecord
	for rows.Next() {
		var r models.InferenceLogRecord
		var startedAt, endedAt, createdAt time.Time
		var errorMessage *string
		if err := rows.Scan(
			&r.ID, &r.LogID, &r.SessionID, &r.ConversationID, &r.Provider, &r.Model,
			&startedAt, &endedAt, &r.LatencyMs, &r.Status,
			&r.PromptTokens, &r.CompletionTokens, &r.TotalTokens,
			&r.InputPreview, &r.OutputPreview, &errorMessage, &createdAt,
		); err != nil {
			return nil, err
		}
		if errorMessage != nil {
			r.ErrorMessage = *errorMessage
		}
		r.RequestStartedAt = startedAt.UTC().Format(time.RFC3339Nano)
		r.RequestEndedAt = endedAt.UTC().Format(time.RFC3339Nano)
		r.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		out = append(out, r)
	}
	if out == nil {
		out = []models.InferenceLogRecord{}
	}
	return out, rows.Err()
}

func (s *PostgresStore) InsertInferenceLog(ctx context.Context, log models.InferenceLog) (bool, error) {
	started, err := parseTime(log.RequestStartedAt)
	if err != nil {
		return false, err
	}
	ended, err := parseTime(log.RequestEndedAt)
	if err != nil {
		return false, err
	}

	logID := log.LogID
	if logID == "" {
		logID = uuid.NewString()
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO inference_logs (
			id, log_id, session_id, conversation_id, provider, model,
			request_started_at, request_ended_at, latency_ms, status,
			prompt_tokens, completion_tokens, total_tokens,
			input_preview, output_preview, error_message, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (log_id) DO NOTHING
	`, uuid.NewString(), logID, log.SessionID, log.ConversationID, log.Provider, log.Model,
		started, ended, log.LatencyMs, log.Status,
		log.PromptTokens, log.CompletionTokens, log.TotalTokens,
		log.InputPreview, log.OutputPreview, nullableString(log.ErrorMessage), time.Now().UTC())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func parseTime(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid timestamp: %s", value)
}

func nullableString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
