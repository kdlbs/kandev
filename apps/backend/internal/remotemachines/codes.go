package remotemachines

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"math/big"
	"regexp"
	"strings"
)

// crockford is the Crockford base32 alphabet: no I, L, O, or U.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const (
	linkCodeLength  = 6
	secretWordCount = 4
)

//go:embed words.txt
var wordListSource string

var secretWords = parseWords(wordListSource)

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

var linkCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$`)

func normalizeCode(typed string) string { return strings.ToLower(strings.TrimSpace(typed)) }

// validCode checks a normalized code. Generated codes have the same shape.
func validCode(code string) bool { return linkCodePattern.MatchString(code) }

// newLinkCode returns the public, hand-typable link code.
func newLinkCode() (string, error) {
	code, err := randomCrockford(linkCodeLength)
	return strings.ToLower(code), err
}

// parseWords reads one word per line and skips the attribution comments.
func parseWords(source string) []string {
	var words []string
	for line := range strings.Lines(source) {
		if word := strings.TrimSpace(line); word != "" && !strings.HasPrefix(word, "#") {
			words = append(words, word)
		}
	}
	return words
}

// newSecret returns four random words, which is at least 41 bits.
func newSecret() (string, error) {
	words := make([]string, secretWordCount)
	limit := big.NewInt(int64(len(secretWords)))
	for i := range words {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		words[i] = secretWords[n.Int64()]
	}
	return strings.Join(words, "-"), nil
}

var secretSeparators = strings.NewReplacer("-", "", " ", "", "\t", "")

// normalizeSecret accepts any case, and spaces, dashes, or nothing between
// the words.
func normalizeSecret(typed string) string {
	return secretSeparators.Replace(strings.ToLower(typed))
}

// secretMatches compares in constant time. An empty value never matches.
func secretMatches(secret, typed string) bool {
	want, got := normalizeSecret(secret), normalizeSecret(typed)
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
