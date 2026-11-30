package plugins

import "strings"

const authLoginHeader = "X-Kandev-Auth-Login"

func isSSOControlHeader(canonicalName string) bool {
	return canonicalName == authLoginHeader || strings.HasPrefix(canonicalName, "X-Kandev-Login-")
}

// takeAuthLoginDirective removes the reserved SSO login directive header from a
// plugin webhook response's headers and returns its value. It strips *every*
// case variant (e.g. both `X-Kandev-Auth-Login` and `x-kandev-auth-login`,
// which are distinct Go map keys) so no variant can be relayed to the browser,
// regardless of whether the plugin holds the `auth` capability. If a plugin
// sends more than one variant, ambiguous is true and the caller must reject:
// map iteration order is nondeterministic, so we must never pick one arbitrarily
// and authenticate a possibly-different asserted identity.
func takeAuthLoginDirective(headers map[string]string) (raw string, present, ambiguous bool) {
	var matches int
	for key, value := range headers {
		if strings.EqualFold(key, authLoginHeader) {
			raw = value
			matches++
			delete(headers, key)
		}
	}
	switch matches {
	case 0:
		return "", false, false
	case 1:
		return raw, true, false
	default:
		return "", true, true
	}
}
