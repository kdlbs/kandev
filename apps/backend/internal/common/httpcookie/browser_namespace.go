package httpcookie

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

var ErrAmbiguousBrowserCookie = errors.New("more than one browser credential matched")

// BrowserNamespace derives names from the receiving canonical HTTPS port and
// configured cookie base. The legacy namespace remains separate.
type BrowserNamespace struct {
	bindingName string
	portPrefix  string
	slotPrefix  string
}

func NewBrowserNamespace(port uint16, base string) BrowserNamespace {
	if base == "" {
		base = DefaultSessionName
	}
	baseDigest := sha256.Sum256([]byte(base))
	portString := strconv.FormatUint(uint64(port), 10)
	prefix := BrowserCredentialSlotPrefix + portString + "_"
	bindingName := BrowserBindingName
	if port != 443 {
		bindingName += "_" + portString
	}
	return BrowserNamespace{
		bindingName: bindingName,
		portPrefix:  prefix,
		slotPrefix:  prefix + hex.EncodeToString(baseDigest[:16]) + "_",
	}
}

func (n BrowserNamespace) BindingName() string { return n.bindingName }

func (n BrowserNamespace) SlotName(binding string, revision uint64) string {
	return n.slotPrefix + binding + "_" + strconv.FormatUint(revision, 10)
}

// IsCredentialName includes residue at this port even from a retired base.
func (n BrowserNamespace) IsCredentialName(name string) bool {
	return name == n.bindingName || strings.HasPrefix(name, n.portPrefix)
}

// OwnsSlotName accepts current and retired base tags in this port's family,
// but not names from a different browser binding.
func (n BrowserNamespace) OwnsSlotName(name, owner string) bool {
	slot, ok := strings.CutPrefix(name, n.portPrefix)
	if !ok {
		return false
	}
	tag, rest, ok := strings.Cut(slot, "_")
	if !ok || len(tag) != 32 {
		return false
	}
	binding, revision, ok := strings.Cut(rest, "_")
	if !ok || binding != owner {
		return false
	}
	for _, c := range tag {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	number, err := strconv.ParseUint(revision, 10, 63)
	return err == nil && number > 0
}

// CurrentSlot never lets another slot displace the name owned by the database.
func (n BrowserNamespace) CurrentSlot(r *http.Request, binding string, revision uint64) (string, error) {
	return ExactCookieValue(r, n.SlotName(binding, revision))
}

// ExactCookieValue looks across all Cookie header lines, refusing duplicates.
func ExactCookieValue(r *http.Request, name string) (string, error) {
	cookies := r.CookiesNamed(name)
	if len(cookies) > 1 {
		return "", ErrAmbiguousBrowserCookie
	}
	if len(cookies) == 1 {
		return cookies[0].Value, nil
	}
	return "", nil
}
