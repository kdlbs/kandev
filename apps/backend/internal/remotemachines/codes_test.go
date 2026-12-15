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

func TestSecretShapeAndNormalization(t *testing.T) {
	secret, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$`).MatchString(secret) {
		t.Fatalf("secret %q has the wrong shape", secret)
	}
	digest := secretDigest(secret)
	typed := strings.ToLower(strings.ReplaceAll(secret, "-", " "))
	if secretDigest(typed) != digest {
		t.Fatal("lowercase and spaced input must match the generated secret")
	}
	if !secretMatches(digest, typed) || secretMatches(digest, "0000-0000-0000-0000") || secretMatches(digest, "") {
		t.Fatal("secretMatches accepted the wrong value")
	}
	if secretDigest("O1IL") != secretDigest("0111") {
		t.Fatal("Crockford aliases O, I, and L must normalize")
	}
}
