package wire

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// ErrPublicKey rejects a public key that is not a raw Ed25519 key.
var ErrPublicKey = errors.New("remote_machines_invalid_public_key")

// Fingerprint returns the SSH-style digest of a machine key.
func Fingerprint(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// EncodePublicKey returns the wire form of a machine key.
func EncodePublicKey(public ed25519.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(public)
}

// DecodePublicKey parses the wire form of a machine key. Only the canonical
// encoding is accepted, so one key has exactly one stored text form.
func DecodePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(raw) != encoded {
		return nil, ErrPublicKey
	}
	return ed25519.PublicKey(raw), nil
}
