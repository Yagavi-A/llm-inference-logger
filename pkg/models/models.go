package models

type ChatRole string

const (
	RoleSystem    ChatRole = "system"
	RoleUser      ChatRole = "user"
	RoleAssistant ChatRole = "assistant"
)

type ChatMessage struct {
	Role    ChatRole `json:"role"`
	Content string   `json:"content"`
}

type Conversation struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type InferenceLog struct {
	LogID              string `json:"logId"`
	SessionID          string `json:"sessionId"`
	ConversationID     string `json:"conversationId"`
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	RequestStartedAt   string `json:"requestStartedAt"`
	RequestEndedAt     string `json:"requestEndedAt"`
	LatencyMs          int64  `json:"latencyMs"`
	Status             string `json:"status"`
	PromptTokens       *int   `json:"promptTokens,omitempty"`
	CompletionTokens   *int   `json:"completionTokens,omitempty"`
	TotalTokens        *int   `json:"totalTokens,omitempty"`
	InputPreview       string `json:"inputPreview"`
	OutputPreview      string `json:"outputPreview"`
	ErrorMessage       string `json:"errorMessage,omitempty"`
}

type InferenceLogRecord struct {
	ID                 string `json:"id"`
	LogID              string `json:"logId"`
	SessionID          string `json:"sessionId"`
	ConversationID     string `json:"conversationId"`
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	RequestStartedAt   string `json:"requestStartedAt"`
	RequestEndedAt     string `json:"requestEndedAt"`
	LatencyMs          int64  `json:"latencyMs"`
	Status             string `json:"status"`
	PromptTokens       *int   `json:"promptTokens,omitempty"`
	CompletionTokens   *int   `json:"completionTokens,omitempty"`
	TotalTokens        *int   `json:"totalTokens,omitempty"`
	InputPreview       string `json:"inputPreview"`
	OutputPreview      string `json:"outputPreview"`
	ErrorMessage       string `json:"errorMessage,omitempty"`
	CreatedAt          string `json:"createdAt"`
}
