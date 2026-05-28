package redact

import "testing"

func TestText_redactsEmail(t *testing.T) {
	got := Text("contact me at user@example.com please")
	if got == "contact me at user@example.com please" {
		t.Fatalf("email not redacted: %s", got)
	}
	if want := "[REDACTED_EMAIL]"; !contains(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestText_redactsAPIKey(t *testing.T) {
	got := Text("key is gsk_abcdefghijklmnopqrstuvwxyz")
	if !contains(got, "[REDACTED_SECRET]") {
		t.Fatalf("got %q", got)
	}
}


func contains(s, sub string) bool {
	return stringsContains(s, sub)
}

func stringsContains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && findSub(s, sub))
}

func findSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
