package remotemachines

import (
	"regexp"
	"strings"
	"testing"
)

func TestLinkCodeShape(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := newLinkCode()
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{6}$`).MatchString(code) {
			t.Fatalf("code %q is not 6 lowercase Crockford characters", code)
		}
		seen[code] = true
	}
	if len(seen) < 195 {
		t.Fatalf("codes repeat too often: %d unique of 200", len(seen))
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.7
func TestSecretShapeAndNormalization(t *testing.T) {
	if len(secretWords) < 1290 {
		t.Fatalf("word list has %d words, want at least 1290", len(secretWords))
	}
	unique := map[string]bool{}
	for _, word := range secretWords {
		if !regexp.MustCompile(`^[a-z]{3,5}$`).MatchString(word) || unique[word] {
			t.Fatalf("word %q is malformed or repeated", word)
		}
		unique[word] = true
	}
	seen := map[string]bool{}
	for range 200 {
		secret, err := newSecret()
		if err != nil {
			t.Fatal(err)
		}
		words := strings.Split(secret, "-")
		if len(words) != 4 {
			t.Fatalf("secret %q does not have four words", secret)
		}
		for _, word := range words {
			if !unique[word] {
				t.Fatalf("secret %q uses the unlisted word %q", secret, word)
			}
		}
		seen[secret] = true
	}
	if len(seen) != 200 {
		t.Fatalf("secrets repeat: %d unique of 200", len(seen))
	}
	const secret = "maple-river-candle-fox"
	for _, typed := range []string{secret, "Maple River\tCANDLE fox", "maplerivercandlefox", " maple-river-candle-fox "} {
		if !secretMatches(secret, typed) {
			t.Errorf("secretMatches rejected %q", typed)
		}
	}
	for _, typed := range []string{"", " - ", "maple-river-candle-box", "maple-river-candle"} {
		if secretMatches(secret, typed) {
			t.Errorf("secretMatches accepted %q", typed)
		}
	}
	if secretMatches("", "") {
		t.Error("a cleared secret must match nothing")
	}
}
