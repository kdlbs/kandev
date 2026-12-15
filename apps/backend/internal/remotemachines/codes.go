package remotemachines

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"math/big"
	"strings"
)

// crockford is the Crockford base32 alphabet: no I, L, O, or U.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const (
	linkCodeLength = 6
	secretLength   = 16
	secretGroup    = 4
)

func randomCrockford(n int) (string, error) {
	var b strings.Builder
	limit := big.NewInt(int64(len(crockford)))
	for range n {
		i, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		b.WriteByte(crockford[i.Int64()])
	}
	return b.String(), nil
}

// newLinkCode returns the public, hand-typable link code.
func newLinkCode() (string, error) {
	code, err := randomCrockford(linkCodeLength)
	return strings.ToLower(code), err
}

// newSecret returns an 80-bit secret shown as four groups of four.
func newSecret() (string, error) {
	raw, err := randomCrockford(secretLength)
	if err != nil {
		return "", err
	}
	groups := make([]string, 0, secretLength/secretGroup)
	for i := 0; i < secretLength; i += secretGroup {
		groups = append(groups, raw[i:i+secretGroup])
	}
	return strings.Join(groups, "-"), nil
}

// normalizeSecret accepts the forgiving input people type: any case, spaces,
// hyphens, and the Crockford aliases O for 0 and I or L for 1.
func normalizeSecret(typed string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(typed) {
		switch r {
		case '-', ' ', '\t':
		case 'O':
			b.WriteByte('0')
		case 'I', 'L':
			b.WriteByte('1')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func secretDigest(secret string) string {
	sum := sha256.Sum256([]byte(normalizeSecret(secret)))
	return hex.EncodeToString(sum[:])
}

// secretMatches compares in constant time. The secret is server-generated and
// high-entropy, so a fast digest is sufficient.
func secretMatches(storedDigest, typed string) bool {
	if typed == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(storedDigest), []byte(secretDigest(typed))) == 1
}
