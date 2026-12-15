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

func TestDecodePublicKeyAcceptsOnlyTheCanonicalForm(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	canonical := EncodePublicKey(public)
	if _, err := DecodePublicKey(canonical); err != nil {
		t.Fatalf("canonical key rejected: %v", err)
	}
	// 32 bytes leave two unused bits in the last character.
	last := strings.IndexByte(base64URL, canonical[len(canonical)-1])
	variants := map[string]string{
		"line break":    canonical[:10] + "\n" + canonical[10:],
		"carriage":      canonical[:10] + "\r" + canonical[10:],
		"trailing bits": canonical[:len(canonical)-1] + string(base64URL[last|1]),
	}
	for name, variant := range variants {
		if variant == canonical {
			t.Fatalf("%s variant equals the canonical form", name)
		}
		if _, err := DecodePublicKey(variant); err == nil {
			t.Errorf("%s variant of the same key was accepted", name)
		}
	}
}

const base64URL = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
