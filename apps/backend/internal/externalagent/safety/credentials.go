// Package safety detects inline credentials that must not cross the external
// management boundary. It is deliberately conservative: a detected pattern is
// treated as a credential even when a human could argue otherwise.
package safety

import (
	"net/url"
	"regexp"
	"strings"
)

var credentialTextPattern = regexp.MustCompile(`(?i)(` +
	`authorization\s*[:=]\s*(bearer|basic|token)\b|` +
	`bearer\s+[a-z0-9._~+/=-]{8,}|` +
	`(?:api[-_ ]?key|access[-_ ]?token|refresh[-_ ]?token|client[-_ ]?secret|` +
	`secret[-_ ]?key|password|passwd|private[-_ ]?key|token)\s*[:=]\s*["']?[^\s"']{4,}|` +
	`(?:^|[^a-z0-9])(?:(?:sk|ghp|gho|ghs|github_pat|xox[baprs])[-_][a-z0-9_-]{8,}|AKIA[A-Z0-9]{8,})` +
	`)`)

var sensitiveQueryKeys = map[string]struct{}{
	"accesstoken":   {},
	"apikey":        {},
	"auth":          {},
	"authorization": {},
	"clientsecret":  {},
	"credential":    {},
	"credentials":   {},
	"key":           {},
	"password":      {},
	"passwd":        {},
	"refreshtoken":  {},
	"secret":        {},
	"secretkey":     {},
	"sig":           {},
	"signature":     {},
	"token":         {},
}

var credentialArgumentNames = map[string]struct{}{
	"accesstoken":   {},
	"apikey":        {},
	"auth":          {},
	"authorization": {},
	"clientsecret":  {},
	"credential":    {},
	"credentials":   {},
	"key":           {},
	"password":      {},
	"passwd":        {},
	"refreshtoken":  {},
	"secret":        {},
	"secretkey":     {},
	"token":         {},
}

// URLHasInlineCredentials reports URL userinfo or a credential-bearing query
// parameter. It never returns the offending value.
func URLHasInlineCredentials(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return true
	}
	if parsed.User != nil {
		return true
	}
	for key := range parsed.Query() {
		if _, ok := sensitiveQueryKeys[normalizeName(key)]; ok {
			return true
		}
	}
	return false
}

// TextHasInlineCredentials reports common credential assignments, bearer
// headers, credential-shaped prefixes, and URLs with embedded credentials.
func TextHasInlineCredentials(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if credentialTextPattern.MatchString(value) {
		return true
	}
	for _, field := range strings.Fields(value) {
		if credentialArgument(field) {
			return true
		}
		if URLHasInlineCredentials(field) && strings.Contains(field, "://") {
			return true
		}
	}
	return false
}

// ArgumentsHaveInlineCredentials reports credential-shaped values or flags.
func ArgumentsHaveInlineCredentials(args []string) bool {
	for _, arg := range args {
		if TextHasInlineCredentials(arg) || credentialArgument(arg) {
			return true
		}
	}
	return false
}

func credentialArgument(arg string) bool {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return false
	}
	if strings.Contains(arg, "://") && URLHasInlineCredentials(arg) {
		return true
	}
	hasOptionPrefix := strings.HasPrefix(arg, "-")
	name, _, hasAssignment := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	if !hasOptionPrefix && !hasAssignment {
		return false
	}
	_, ok := credentialArgumentNames[normalizeName(name)]
	return ok
}

// EnvInputHasCredentials reports a credential-shaped name or literal value.
func EnvInputHasCredentials(key, value string) bool {
	return envKeySensitive(key) || TextHasInlineCredentials(value)
}

func envKeySensitive(key string) bool {
	for _, segment := range strings.FieldsFunc(strings.ToLower(key), func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	}) {
		if _, ok := credentialArgumentNames[normalizeName(segment)]; ok {
			return true
		}
	}
	return false
}

func normalizeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", "")
	value = strings.ReplaceAll(value, "-", "")
	return value
}
