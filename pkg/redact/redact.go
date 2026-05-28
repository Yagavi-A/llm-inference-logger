package redact

import "regexp"

var (
	emailPattern = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phonePattern = regexp.MustCompile(`(?:\+?1[-.\s]?)?(?:\(?\d{3}\)?[-.\s]?)?\d{3}[-.\s]?\d{4}`)
	apiKeyPattern = regexp.MustCompile(`(?i)\b(sk|gsk|xox|api[_-]?key)[-_]?[a-z0-9]{8,}\b`)
)

// Text masks common PII before logs are published to Kafka or stored as previews.
func Text(value string) string {
	if value == "" {
		return value
	}
	out := emailPattern.ReplaceAllString(value, "[REDACTED_EMAIL]")
	out = phonePattern.ReplaceAllString(out, "[REDACTED_PHONE]")
	out = apiKeyPattern.ReplaceAllString(out, "[REDACTED_SECRET]")
	return out
}
