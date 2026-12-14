package safety

import "testing"

func TestURLHasInlineCredentials(t *testing.T) {
	for _, raw := range []string{
		"https://user:password@example.test/v1",
		"https://example.test/v1?access_token=raw",
		"https://example.test/v1?api-key=raw",
		"not a url ://",
	} {
		if !URLHasInlineCredentials(raw) {
			t.Fatalf("URLHasInlineCredentials(%q) = false, want true", raw)
		}
	}
	for _, raw := range []string{
		"", "https://example.test/v1", "https://example.test/v1?page=2",
	} {
		if URLHasInlineCredentials(raw) {
			t.Fatalf("URLHasInlineCredentials(%q) = true, want false", raw)
		}
	}
}

func TestTextAndArgumentsDetectInlineCredentials(t *testing.T) {
	for _, value := range []string{
		"Authorization: Bearer abcdefghijkl",
		"sandbox --api-key=raw",
		"sk-abcdefghijklmnop",
		"https://user:password@example.test/v1",
		"token=abcdef",
	} {
		if !TextHasInlineCredentials(value) {
			t.Fatalf("TextHasInlineCredentials(%q) = false, want true", value)
		}
	}
	for _, value := range []string{
		"literal-value", "sandbox --", "https://example.test/v1",
		"auth", "risk-management",
	} {
		if TextHasInlineCredentials(value) {
			t.Fatalf("TextHasInlineCredentials(%q) = true, want false", value)
		}
	}
	if !EnvInputHasCredentials("AWS_SECRET_ACCESS_KEY", "bare-value") {
		t.Fatal("credential-shaped environment key was not detected")
	}
	if EnvInputHasCredentials("PROJECT_NAME", "risk-management") {
		t.Fatal("ordinary environment key/value was flagged")
	}
	if !ArgumentsHaveInlineCredentials([]string{"tool", "--token", "raw"}) {
		t.Fatal("credential argument flag was not detected")
	}
	if ArgumentsHaveInlineCredentials([]string{"--verbose", "tool"}) {
		t.Fatal("safe arguments were flagged")
	}
}
