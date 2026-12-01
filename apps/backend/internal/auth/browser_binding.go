package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/common/httpmw"
)

var ErrBrowserBindingProof = errors.New("auth: invalid browser binding proof")

type BrowserBindingProof struct {
	origin string
	key    [sha256.Size]byte
}

// NewBrowserBindingProof scopes browser identities and authenticated envelopes
// to the canonical origin and a persistent installation key.
func NewBrowserBindingProof(key []byte, origin string) (BrowserBindingProof, error) {
	normalized, err := httpmw.HTTPSOrigin(origin)
	if err != nil || len(key) != sha256.Size {
		return BrowserBindingProof{}, ErrBrowserBindingProof
	}
	return BrowserBindingProof{origin: normalized, key: [sha256.Size]byte(key)}, nil
}

// Owner derives a stable identity from a canonical, 256-bit bootstrap secret.
func (p *BrowserBindingProof) Owner(secret string) (string, error) {
	encoding := base64.RawURLEncoding.Strict()
	var decoded [sha256.Size]byte
	if len(secret) != encoding.EncodedLen(len(decoded)) {
		return "", ErrBrowserBindingProof
	}
	n, err := encoding.Decode(decoded[:], []byte(secret))
	if err != nil || n != len(decoded) {
		return "", ErrBrowserBindingProof
	}
	return hex.EncodeToString(p.mac("kandev-browser-owner", string(decoded[:]))), nil
}

func (p *BrowserBindingProof) Seal(owner, leaseID string) string {
	body := owner + "." + leaseID
	return body + "." + base64.RawURLEncoding.EncodeToString(p.mac("kandev-browser-envelope", body))
}

func (p *BrowserBindingProof) Open(envelope string) (owner, leaseID string, err error) {
	const bodyLength = sha256.Size*2 + 1 + 36
	encoding := base64.RawURLEncoding.Strict()
	if len(envelope) != bodyLength+1+encoding.EncodedLen(sha256.Size) || envelope[bodyLength] != '.' {
		return "", "", ErrBrowserBindingProof
	}
	body := envelope[:bodyLength]
	var signature [sha256.Size]byte
	n, err := encoding.Decode(signature[:], []byte(envelope[bodyLength+1:]))
	if err != nil || n != len(signature) || !hmac.Equal(signature[:], p.mac("kandev-browser-envelope", body)) {
		return "", "", ErrBrowserBindingProof
	}
	owner, leaseID, ok := strings.Cut(body, ".")
	if !ok || len(owner) != sha256.Size*2 || uuid.Validate(leaseID) != nil {
		return "", "", ErrBrowserBindingProof
	}
	return owner, leaseID, nil
}

func (p *BrowserBindingProof) mac(domain, value string) []byte {
	mac := hmac.New(sha256.New, p.key[:])
	_, _ = io.WriteString(mac, domain+"\x00"+p.origin+"\x00")
	_, _ = io.WriteString(mac, value)
	return mac.Sum(nil)
}
