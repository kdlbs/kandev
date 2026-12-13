package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// Opaque credential format. Browser-session tokens, personal access tokens
// (PATs), and external agent tokens are 256-bit random values; only their
// SHA-256 hex digest is persisted, so a database leak does not leak usable
// credentials.
//
// PATs and external agent tokens are prefixed for recognizability in logs/UIs:
//
//	kandev_pat_<8 hex prefix>_<43 char base64url secret>
//	kandev_agent_<8 hex prefix>_<43 char base64url secret>
//
// The prefix is stored in plaintext alongside the hash so the UI can display
// "kandev_pat_ab12cd34_…" for identification after the secret is gone. The
// distinct external prefix keeps the credential out of every established
// bearer path (PAT, WebSocket, External MCP, Office) by construction.
const (
	// PATPrefix marks personal access tokens.
	PATPrefix = "kandev_pat_"
	// ExternalAgentTokenPrefix marks external agent tokens issued for one
	// workspace and access level.
	ExternalAgentTokenPrefix = "kandev_agent_"

	tokenSecretBytes = 32
	patIDBytes       = 4 // 8 hex chars
)

// GenerateSessionToken returns a new opaque session token and its storage hash.
func GenerateSessionToken() (token, hash string, err error) {
	secret, err := randomToken(tokenSecretBytes)
	if err != nil {
		return "", "", err
	}
	return secret, HashToken(secret), nil
}

// GeneratePAT returns a new personal access token, its display prefix, and its
// storage hash. The full token is shown to the user exactly once.
func GeneratePAT() (token, prefix, hash string, err error) {
	return generatePrefixedToken(PATPrefix)
}

// GenerateExternalAgentToken returns a new external agent token, its display
// prefix, and its storage hash. The full token is shown to the user exactly
// once.
func GenerateExternalAgentToken() (token, prefix, hash string, err error) {
	return generatePrefixedToken(ExternalAgentTokenPrefix)
}

func generatePrefixedToken(tokenPrefix string) (token, prefix, hash string, err error) {
	idBytes := make([]byte, patIDBytes)
	if _, err := rand.Read(idBytes); err != nil {
		return "", "", "", fmt.Errorf("generate token prefix: %w", err)
	}
	secret, err := randomToken(tokenSecretBytes)
	if err != nil {
		return "", "", "", err
	}
	prefix = hex.EncodeToString(idBytes)
	token = tokenPrefix + prefix + "_" + secret
	return token, prefix, HashToken(token), nil
}

// HashToken returns the hex-encoded SHA-256 digest used for storage/lookup.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// IsPATFormat reports whether a bearer credential looks like a kandev PAT.
// Used by the middleware to distinguish PATs from other bearer schemes
// (e.g. office agent JWTs) without a database round-trip.
func IsPATFormat(token string) bool {
	return strings.HasPrefix(token, PATPrefix)
}

// IsExternalAgentTokenFormat reports whether a bearer credential looks like an
// external agent token. Established bearer paths only accept IsPATFormat, so
// the distinct prefix is what keeps this credential from authenticating there.
func IsExternalAgentTokenFormat(token string) bool {
	return strings.HasPrefix(token, ExternalAgentTokenPrefix)
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
