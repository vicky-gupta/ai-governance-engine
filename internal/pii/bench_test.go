package pii

import "testing"

// How long redacting a typical message takes with the built-in patterns
// (no NER): go test -run '^$' -bench Redact -benchmem ./internal/pii
func BenchmarkRedact(b *testing.B) {
	text := "Hi, I am anna.schmidt@example.de, IBAN DE89370400440532013000, phone +49 30 1234567. " +
		"My order A-1001 was supposed to arrive on Monday, can you check where it is?"
	for b.Loop() {
		NewRedactor().Redact(text)
	}
}
