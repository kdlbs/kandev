package acpcompat

import (
	"testing"
	"time"
)

// agy 1.6.3 stores an error step as a protobuf record. These fixtures keep
// its printable fields and stand-in length bytes: the ACP form carries compact
// google.rpc detail entries, the print-mode form the full API error JSON.
const (
	antigravityCLIQuotaMessage = "Your usage limit has been reached. Contact your administrator to enable overages."

	antigravityCLIACPQuotaRecord = "\x0a\x07session\x12\x51" + antigravityCLIQuotaMessage +
		"\x1a\x70RESOURCE_EXHAUSTED (code 429): " + antigravityCLIQuotaMessage +
		"R\x86\x01{\"@type\":\"type.googleapis.com/google.rpc.ErrorInfo\",\"reason\":\"QUOTA_EXHAUSTED\"," +
		"\"domain\":\"cloudcode-pa.googleapis.com\",\"metadata\":{\"model\":\"gemini-4-neon-high\"," +
		"\"quotaResetDelay\":\"0s\",\"uiMessage\":\"true\"}}" +
		"RF{\"@type\":\"type.googleapis.com/google.rpc.RetryInfo\",\"retryDelay\":\"0s\"}(\x00"

	antigravityCLIPrintQuotaRecord = "\x0a\x07session\x12\x51" + antigravityCLIQuotaMessage +
		"\x1a\x70RESOURCE_EXHAUSTED (code 429): " + antigravityCLIQuotaMessage +
		"\xc2\x01HTTP 429 Too Many Requests\n{\n  \"error\": {\n    \"code\": 429,\n" +
		"    \"details\": [\n      {\n        \"@type\": \"type.googleapis.com/google.rpc.ErrorInfo\",\n" +
		"        \"metadata\": {\n          \"quotaResetDelay\": \"1h30m0s\"\n        },\n" +
		"        \"reason\": \"QUOTA_EXHAUSTED\"\n      }\n    ],\n" +
		"    \"message\": \"" + antigravityCLIQuotaMessage + "\",\n    \"status\": \"RESOURCE_EXHAUSTED\"\n  }\n}"
)

func TestAntigravityNativeErrorPayloadCLIRecord(t *testing.T) {
	cases := []struct {
		name      string
		payload   string
		wantDelay time.Duration
	}{
		{name: "ACP session record", payload: antigravityCLIACPQuotaRecord},
		{name: "print mode record", payload: antigravityCLIPrintQuotaRecord, wantDelay: 90 * time.Minute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, ok := ParseAntigravityNativeErrorPayload([]byte(tc.payload))
			if !ok {
				t.Fatal("CLI record was not parsed")
			}
			if env.HTTPStatus != 429 || env.Status != "RESOURCE_EXHAUSTED" || env.Reason != "QUOTA_EXHAUSTED" {
				t.Fatalf("fields = (%d, %q, %q)", env.HTTPStatus, env.Status, env.Reason)
			}
			if !env.QuotaExhausted {
				t.Error("QuotaExhausted = false")
			}
			if env.Message != antigravityCLIQuotaMessage {
				t.Fatalf("message = %q, want the provider sentence without record bytes", env.Message)
			}
			if env.ResetDelay != tc.wantDelay {
				t.Fatalf("reset delay = %v, want %v", env.ResetDelay, tc.wantDelay)
			}
			if env.ResetHint != nil {
				t.Fatalf("reset hint = %v, want none", env.ResetHint)
			}
		})
	}
}

func TestAntigravityNativeErrorPayloadCLIStatusAfterUppercaseByte(t *testing.T) {
	// A length byte of 0x52 renders as "R" directly before the status token.
	payload := []byte("\x1aRRESOURCE_EXHAUSTED (code 429): Slow down.\x00")
	env, ok := ParseAntigravityNativeErrorPayload(payload)
	if !ok {
		t.Fatal("record was not parsed")
	}
	if env.Status != "RESOURCE_EXHAUSTED" || env.HTTPStatus != 429 || env.Message != "Slow down." {
		t.Fatalf("fields = (%q, %d, %q)", env.Status, env.HTTPStatus, env.Message)
	}
	if env.QuotaExhausted || env.Reason != "" {
		t.Fatalf("quota = %v reason = %q, want no quota evidence without a reason", env.QuotaExhausted, env.Reason)
	}
}

func TestAntigravityNativeErrorPayloadKeepsHarnessLine(t *testing.T) {
	// The Go harness line stays authoritative when both forms are present.
	payload := []byte("Error 503, Message: Backend busy., Status: UNAVAILABLE\n" +
		"RESOURCE_EXHAUSTED (code 429): Other text.\n" +
		`{"reason":"QUOTA_EXHAUSTED","quotaResetDelay":"1h"}`)
	env, ok := ParseAntigravityNativeErrorPayload(payload)
	if !ok {
		t.Fatal("payload was not parsed")
	}
	if env.HTTPStatus != 503 || env.Status != "UNAVAILABLE" || env.Message != "Backend busy." ||
		env.QuotaExhausted || env.ResetDelay != 0 {
		t.Fatalf("fields = (%d, %q, %q)", env.HTTPStatus, env.Status, env.Message)
	}
}

func TestAntigravityCLIMessageBoundary(t *testing.T) {
	const message = "Model gemini-2.5-pro quota exhausted"
	const status = "RESOURCE_EXHAUSTED (code 429): " + message
	payload := append([]byte{0x1a, byte(len(status))}, status...)
	payload = append(payload, "R\x02{}"...)
	env, ok := ParseAntigravityNativeErrorPayload(payload)
	if !ok || env.Message != message {
		t.Fatalf("message = %q, want %q", env.Message, message)
	}
}
