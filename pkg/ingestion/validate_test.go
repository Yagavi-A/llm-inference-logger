package ingestion

import (
	"testing"

	"github.com/yagavi/llm-inference-logger/pkg/models"
)

func TestValidateLog_ok(t *testing.T) {
	err := ValidateLog(models.InferenceLog{
		LogID:          "log-1",
		SessionID:      "sess-1",
		ConversationID: "conv-1",
		Provider:       "groq",
		Model:          "llama-3.1-8b-instant",
		Status:         "success",
		InputPreview:   "user: hi",
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestValidateLog_missingLogID(t *testing.T) {
	err := ValidateLog(models.InferenceLog{
		SessionID:      "sess-1",
		ConversationID: "conv-1",
		Provider:       "groq",
		Model:          "m",
		Status:         "success",
		InputPreview:   "x",
	})
	if err == nil || err.Error() != "logId required" {
		t.Fatalf("got %v", err)
	}
}

func TestValidateLog_invalidStatus(t *testing.T) {
	err := ValidateLog(models.InferenceLog{
		LogID:          "log-1",
		SessionID:      "s",
		ConversationID: "c",
		Provider:       "groq",
		Model:          "m",
		Status:         "pending",
		InputPreview:   "x",
	})
	if err == nil || err.Error() != "invalid status" {
		t.Fatalf("got %v", err)
	}
}
