package ingestion

import "github.com/yagavi/llm-inference-logger/pkg/models"

func ValidateLog(logEntry models.InferenceLog) error {
	if logEntry.SessionID == "" || logEntry.ConversationID == "" || logEntry.Provider == "" || logEntry.Model == "" {
		return errString("missing required fields")
	}
	if logEntry.Status != "success" && logEntry.Status != "error" {
		return errString("invalid status")
	}
	if logEntry.LogID == "" {
		return errString("logId required")
	}
	if logEntry.InputPreview == "" {
		return errString("inputPreview required")
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }
