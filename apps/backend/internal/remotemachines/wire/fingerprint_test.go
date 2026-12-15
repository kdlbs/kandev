package wire

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
)

func TestFingerprintMatchesSSHFormat(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := Fingerprint(public)
	if !strings.HasPrefix(fingerprint, "SHA256:") || strings.HasSuffix(fingerprint, "=") || len(fingerprint) != 7+43 {
		t.Fatalf("unexpected fingerprint %q", fingerprint)
	}
}
