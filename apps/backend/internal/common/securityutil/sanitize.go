package securityutil

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxRawExcerptBytes caps the sanitized excerpt before persistence.
const MaxRawExcerptBytes = 4096

// MinSecretValueLength avoids treating short ordinary values as credentials.
const MinSecretValueLength = 8

const redactionMask = "***"

// redaction transforms a string, applied in sequence by applyRedactions.
type redaction func(string) string

// literalRedaction wraps a fixed regexp substitution as a redaction.
func literalRedaction(pattern, replace string) redaction {
	re := regexp.MustCompile(pattern)
	return func(s string) string { return re.ReplaceAllString(s, replace) }
}

// credentialRedactions matches only credential-shaped patterns: API keys,
// personal access tokens, auth headers, and password/secret/token
// assignments. It excludes the URL rewrite, the opaque session-id rule, the
// 32-plus-char catch-all, and home-path normalization, all of which are safe
// to apply to provider diagnostics but would mangle unrelated content (commit
// SHAs, UUIDs, base64 samples, URLs with paths) in user-authored text.
var credentialRedactions = []redaction{
	literalRedaction(`sk-[A-Za-z0-9_-]{12,}`, "sk-"+redactionMask),
	literalRedaction(`github_pat_[A-Za-z0-9_]{50,}`, "github_pat_"+redactionMask),
	literalRedaction(`ghp_[A-Za-z0-9]{30,}`, "ghp_"+redactionMask),
	// Kandev personal access tokens, including the ?token=<PAT> form used by
	// headerless WS clients.
	literalRedaction(`kandev_pat_[A-Za-z0-9_-]+`, "kandev_pat_"+redactionMask),
	literalRedaction(`kandev_agent_[A-Za-z0-9_-]+`, "kandev_agent_"+redactionMask),
	literalRedaction(`(?i)Bearer\s+[A-Za-z0-9._\-+/=]{20,}`, "Bearer "+redactionMask),
	literalRedaction(`(?i)Authorization:\s*[^\r\n]+`, "Authorization: "+redactionMask),
	literalRedaction(`--api-key[= ]\S+`, "--api-key "+redactionMask),
	redactAssignments,
	// URL userinfo (user:pass@host) carries a live credential even though the
	// rest of the URL does not. Unlike the full Sanitize tier's URL rewrite,
	// this masks only the userinfo and keeps the path and query intact. The
	// scheme is not restricted to http(s): any scheme://user:pass@ form
	// (postgres, mysql, redis, ...) carries the same live credential. The
	// userinfo class includes '@' so the match backtracks to the LAST '@'
	// before the next '/' or whitespace, matching how a real credential
	// embedding a raw '@' actually terminates.
	literalRedaction(`(?i)([a-z][a-z0-9+.-]*://)[^\s/?#]+@`, "$1"+redactionMask+"@"),
}

var redactions = append(append([]redaction{
	// Provider diagnostics may include account/workspace links and opaque
	// session identifiers. These are not useful recovery details and must not
	// cross the lifecycle or message boundaries.
	// Keep only the scheme and host. This preserves the existing safe-endpoint
	// contract used by MCP diagnostics while dropping paths, query strings, and
	// fragments that can carry account or workspace identifiers.
	literalRedaction(`(https?://)(?:[^@\s/]+@)?([^/\s?#]+)[^\s]*`, "$1$2"),
	literalRedaction(`\b(?:wrk|ses|run)_[A-Za-z0-9_-]+\b`, "[redacted-id]"),
}, credentialRedactions...), []redaction{
	literalRedaction(`[A-Za-z0-9+/=_-]{32,}`, redactionMask),
	literalRedaction(`/Users/[^/\s]+/`, "/Users/<redacted>/"),
	literalRedaction(`/home/[^/\s]+/`, "/home/<redacted>/"),
	redactLocalPaths,
}...)

// credentialAssignmentKey matches a password/secret/token/api-key field name
// plus its `:`/`=` separator, but not the value: the value is consumed
// separately by scanValue, which needs to make quote- and delimiter-aware
// decisions a single regexp alternation cannot express reliably (see
// redactAssignments). The key's surrounding quote is optional but, when
// present, must match on both sides (`"key"` or `'key'`) — RE2 has no
// backreferences, so the three shapes (double-quoted, single-quoted, bare)
// are spelled out as separate alternatives instead of an independent
// `["']?` on each side, which could consume an opening quote with no
// corresponding closing quote and silently drop it from the output.
var credentialAssignmentKey = regexp.MustCompile(`(?i)(?:"([A-Za-z0-9_.-]*(?:password|secret|token|api[_-]?key)[A-Za-z0-9_.-]*)"|'([A-Za-z0-9_.-]*(?:password|secret|token|api[_-]?key)[A-Za-z0-9_.-]*)'|([A-Za-z0-9_.-]*(?:password|secret|token|api[_-]?key)[A-Za-z0-9_.-]*))\s*[:=]\s*`)

// assignmentKeySpan returns the start/end offsets of whichever
// credentialAssignmentKey alternative (double-quoted, single-quoted, or
// bare) matched the key name in a FindAllStringSubmatchIndex result.
func assignmentKeySpan(loc []int) (int, int) {
	for i := 1; i <= 3; i++ {
		if start := loc[2*i]; start != -1 {
			return start, loc[2*i+1]
		}
	}
	return -1, -1
}

// isBareDecimalInteger reports whether s consists of one or more ASCII
// digits and nothing else.
func isBareDecimalInteger(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isCountKey reports whether a credential-like assignment key is a known
// token-count field. Only these fields can preserve a bare decimal value.
func isCountKey(key string) bool {
	switch strings.ToLower(key) {
	case "tokens", "max_tokens", "input_tokens", "output_tokens",
		"total_tokens", "prompt_tokens", "completion_tokens":
		return true
	default:
		return false
	}
}

// redactAssignments replaces each password/secret/token/api-key assignment
// with its key name and a mask, consuming the value with scanValue so an
// embedded quote or leading structural delimiter cannot truncate the match
// early and leave part of the credential in cleartext. A bare decimal integer
// is preserved only for the explicit token-count keys, because the key pattern
// also matches non-credential fields that contain a keyword as a substring.
func redactAssignments(s string) string {
	matches := credentialAssignmentKey.FindAllStringSubmatchIndex(s, -1)
	if matches == nil {
		return s
	}
	var b strings.Builder
	last := 0
	for _, loc := range matches {
		start, end := loc[0], loc[1]
		if start < last {
			// Already consumed as part of a preceding assignment's value.
			continue
		}
		valueLen := scanValue(s[end:])
		keyStart, keyEnd := assignmentKeySpan(loc)
		b.WriteString(s[last:start])
		if isCountKey(s[keyStart:keyEnd]) && isBareDecimalInteger(s[end:end+valueLen]) {
			b.WriteString(s[start : end+valueLen])
		} else {
			b.WriteString(s[keyStart:keyEnd])
			b.WriteString(": ")
			b.WriteString(redactionMask)
		}
		last = end + valueLen
	}
	b.WriteString(s[last:])
	return b.String()
}

// delimiterBytes identify closing structural characters that can follow a
// bare value. Commas and semicolons are handled only as part of a trailing
// structural suffix, because either can appear inside a credential value.
const delimiterBytes = "}])>"

func isSpaceByte(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	default:
		return false
	}
}

func isDelimiterByte(c byte) bool {
	return strings.IndexByte(delimiterBytes, c) >= 0
}

// scanValue returns the byte length of the credential value starting at s[0].
// A value starting with a quote is scanned by scanQuoted; anything else,
// including a value whose first character is itself a structural delimiter
// (`,`, `}`, ...), is scanned by scanBare so at least one character is always
// consumed.
func scanValue(s string) int {
	if len(s) == 0 {
		return 0
	}
	if s[0] == '"' || s[0] == '\'' {
		if n, ok := scanQuoted(s); ok {
			return n
		}
	}
	return scanBare(s)
}

// scanBare consumes a bare value until whitespace. A closing delimiter at the
// end of the token is kept outside the value so JSON-like structure survives;
// a delimiter inside the token remains part of the value and cannot expose a
// suffix after redaction.
func scanBare(s string) int {
	n := len(s)
	i := 0
	for i < n {
		c := s[i]
		if isSpaceByte(c) {
			break
		}
		i++
	}
	if i == 0 {
		return 0
	}
	suffixStart := i
	hasClosingDelimiter := false
	for suffixStart > 0 {
		c := s[suffixStart-1]
		switch {
		case isDelimiterByte(c):
			hasClosingDelimiter = true
			suffixStart--
		case c == ',' || c == ';':
			suffixStart--
		default:
			if hasClosingDelimiter && suffixStart > 0 {
				return suffixStart
			}
			return i
		}
	}
	return i
}

// scanQuoted consumes a quoted value starting at s[0], honoring backslash
// escapes so an escaped quote does not end the string early. It returns
// ok=false if no closing quote is found before a newline or the end of s, so
// the caller falls back to bare scanning.
//
// A closing quote ends the value when it is followed by whitespace, the end
// of the string, or a trailing structural suffix. Otherwise the quote did not
// terminate the credential, and scanning continues to consume the value.
func scanQuoted(s string) (int, bool) {
	n := len(s)
	quote := s[0]
	j := 1
	for j < n {
		switch {
		case s[j] == '\\' && j+1 < n:
			j += 2
		case s[j] == quote:
			j++
			return extendPastQuote(s, j), true
		case s[j] == '\n' || s[j] == '\r':
			return 0, false
		default:
			j++
		}
	}
	return 0, false
}

// extendPastQuote is called once a closing quote is found at s[:j]. See
// scanQuoted for when the scan needs to continue past that quote.
func extendPastQuote(s string, j int) int {
	n := len(s)
	if j >= n || isSpaceByte(s[j]) {
		return j
	}
	if isDelimiterByte(s[j]) {
		if isTrailingStructuralSuffix(s[j:]) {
			return j
		}
		return j + scanBare(s[j:])
	}
	return j + scanContinuation(s[j:])
}

// isTrailingStructuralSuffix reports whether s starts with a closing
// delimiter and then contains only structural punctuation until whitespace or
// the end. Such a suffix belongs to the surrounding object, not the value.
func isTrailingStructuralSuffix(s string) bool {
	if len(s) == 0 || !isDelimiterByte(s[0]) {
		return false
	}
	hasClosingDelimiter := false
	for i := 0; i < len(s) && !isSpaceByte(s[i]); i++ {
		switch {
		case isDelimiterByte(s[i]):
			hasClosingDelimiter = true
		case s[i] != ',' && s[i] != ';':
			return false
		}
	}
	return hasClosingDelimiter
}

// scanContinuation scans the trailing content directly after a quote that
// turned out not to terminate the value. It behaves like scanBare (stopping
// at whitespace or a structural delimiter) but re-enters scanQuoted on
// another quote character, since that one might be the real terminator.
func scanContinuation(s string) int {
	n := len(s)
	i := 0
	for i < n {
		c := s[i]
		if isSpaceByte(c) {
			return i
		}
		if c == '"' || c == '\'' {
			if extra, ok := scanQuoted(s[i:]); ok {
				return i + extra
			}
			i++
			continue
		}
		if isDelimiterByte(c) {
			return i
		}
		i++
	}
	return i
}

// localUnixPathPattern and localWindowsPathPattern back redactLocalPaths,
// the last rule in the broad redactions tier: any absolute filesystem path
// mentioned in provider diagnostics can carry a workspace or account
// identifier, so it is collapsed to a fixed placeholder rather than only
// normalizing the well-known /Users and /home prefixes above.
var (
	localUnixPathPattern            = regexp.MustCompile(`/(?:[^/\s"']+/)+[^\r\n\s"'<>]+`)
	localWindowsPathPattern         = regexp.MustCompile(`(?i)[A-Z]:[\\/][^\r\n"']+`)
	providerSlashDatePattern        = regexp.MustCompile(`\b\d{1,2}/\d{1,2}/(?:\d{2}|\d{4})\b`)
	datePrefixedRelativePathPattern = regexp.MustCompile(
		`\b\d{4}-\d{2}-\d{2}/[^/\s"'<>]+(?:/[^/\s"'<>]+)*`,
	)
)

type protectedDate struct {
	marker string
	value  string
}

func redactLocalPaths(s string) string {
	masked, dates := maskStandaloneDates(s)
	return restoreProtectedDates(redactLocalPathsMasked(masked), dates)
}

func maskStandaloneDates(s string) (string, []protectedDate) {
	indices := providerSlashDatePattern.FindAllStringIndex(s, -1)
	if len(indices) == 0 {
		return s, nil
	}
	eligible := standaloneDateMatches(s, indices)
	if !anyEligibleDate(eligible) {
		return s, nil
	}
	prefix := "kandevdatemask"
	for strings.Contains(s, prefix) {
		prefix += "x"
	}
	dates := make([]protectedDate, 0, len(indices))
	var masked strings.Builder
	masked.Grow(len(s))
	last := 0
	for i, index := range indices {
		if !eligible[i] {
			continue
		}
		start, end := index[0], index[1]
		masked.WriteString(s[last:start])
		marker := `"` + prefix + strconv.Itoa(len(dates)) + "x\""
		masked.WriteString(marker)
		dates = append(dates, protectedDate{marker: marker, value: s[start:end]})
		last = end
	}
	masked.WriteString(s[last:])
	return masked.String(), dates
}

func standaloneDateMatches(s string, matches [][]int) []bool {
	eligible := make([]bool, len(matches))
	matchIndex := 0
	for tokenStart := 0; tokenStart < len(s); {
		for tokenStart < len(s) && isSpaceByte(s[tokenStart]) {
			tokenStart++
		}
		tokenEnd := tokenStart
		for tokenEnd < len(s) && !isSpaceByte(s[tokenEnd]) {
			tokenEnd++
		}
		firstMatch := matchIndex
		for matchIndex < len(matches) && matches[matchIndex][0] < tokenEnd {
			matchIndex++
		}
		if firstMatch < matchIndex && standaloneDateToken(s, tokenStart, tokenEnd, matches[firstMatch:matchIndex]) {
			for i := firstMatch; i < matchIndex; i++ {
				eligible[i] = true
			}
		}
		tokenStart = tokenEnd
	}
	return eligible
}

func standaloneDateToken(s string, start, end int, matches [][]int) bool {
	for _, match := range matches {
		if !validSlashDate(s[match[0]:match[1]]) || hasDateFilenameSuffix(s, match[1], end) {
			return false
		}
	}
	matchIndex := 0
	for i := start; i < end; i++ {
		if matchIndex < len(matches) && i == matches[matchIndex][0] {
			i = matches[matchIndex][1] - 1
			matchIndex++
			continue
		}
		if isPathSeparator(s[i]) {
			return false
		}
	}
	return true
}

func validSlashDate(value string) bool {
	parts := strings.Split(value, "/")
	if len(parts) != 3 {
		return false
	}
	month, monthErr := strconv.Atoi(parts[0])
	day, dayErr := strconv.Atoi(parts[1])
	year, yearErr := strconv.Atoi(parts[2])
	if monthErr != nil || dayErr != nil || yearErr != nil {
		return false
	}
	if len(parts[2]) == 2 {
		year += 2000
	}
	if year < 1 || year > 9999 {
		return false
	}
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return int(date.Month()) == month && date.Day() == day && date.Year() == year
}

func hasDateFilenameSuffix(s string, end, tokenEnd int) bool {
	return end+1 < tokenEnd && s[end] == '.' && isASCIIAlphaNumeric(s[end+1])
}

func isASCIIAlphaNumeric(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}

func isPathSeparator(value byte) bool {
	return value == '/' || value == '\\'
}

func anyEligibleDate(eligible []bool) bool {
	for _, value := range eligible {
		if value {
			return true
		}
	}
	return false
}

func restoreProtectedDates(s string, dates []protectedDate) string {
	if len(dates) == 0 {
		return s
	}
	replacements := make([]string, 0, 2*len(dates))
	for _, date := range dates {
		replacements = append(replacements, date.marker, date.value)
	}
	return strings.NewReplacer(replacements...).Replace(s)
}

func redactLocalPathsMasked(s string) string {
	s = redactDatePrefixedRelativePaths(s)
	s = localWindowsPathPattern.ReplaceAllStringFunc(s, func(path string) string {
		if len(path) >= 4 && path[2:4] == "//" {
			return path
		}
		return "[path-redacted]"
	})
	matches := localUnixPathPattern.FindAllStringIndex(s, -1)
	if len(matches) == 0 {
		return s
	}

	var redacted strings.Builder
	redacted.Grow(len(s))
	last := 0
	for _, match := range matches {
		start, end := match[0], match[1]
		redacted.WriteString(s[last:start])
		path := s[start:end]
		if start >= 2 && s[start-2:start] == ":/" {
			redacted.WriteString(path)
			last = end
			continue
		}
		redacted.WriteString(redactUnixPath(path))
		last = end
	}
	redacted.WriteString(s[last:])
	return redacted.String()
}

func redactDatePrefixedRelativePaths(s string) string {
	matches := datePrefixedRelativePathPattern.FindAllStringIndex(s, -1)
	if len(matches) == 0 {
		return s
	}
	var redacted strings.Builder
	redacted.Grow(len(s))
	last := 0
	for _, match := range matches {
		start, end := match[0], match[1]
		if start > 0 && isPathSeparator(s[start-1]) {
			continue
		}
		redacted.WriteString(s[last:start])
		redacted.WriteString("[path-redacted]")
		last = end
	}
	redacted.WriteString(s[last:])
	return redacted.String()
}

func redactUnixPath(path string) string {
	if strings.Contains(path, "[path-redacted]") {
		return path
	}
	switch {
	case strings.HasPrefix(path, "/Users/"):
		return "/Users/<redacted>/[path-redacted]"
	case strings.HasPrefix(path, "/home/"):
		return "/home/<redacted>/[path-redacted]"
	default:
		return "[path-redacted]"
	}
}

// applyRedactionsUnbounded runs rules over the entire input with no output
// cap, so every credential's key marker is guaranteed to stay attached to its
// full value regardless of length. The credential rules have no maximum
// matched length, so any caller that instead cut its input to a fixed window
// before redacting could split a marker from a value long enough to cross
// the window boundary, leaving the split-off remainder unredacted.
func applyRedactionsUnbounded(s string, rules []redaction) string {
	for _, r := range rules {
		s = r(s)
	}
	return s
}

func applyRedactions(s string, rules []redaction) string {
	s = applyRedactionsUnbounded(s, rules)
	if len(s) > MaxRawExcerptBytes {
		cut := MaxRawExcerptBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return s
}

// Sanitize redacts likely credentials, normalizes home paths, and truncates
// to MaxRawExcerptBytes. The function is idempotent: applying it twice
// equals applying it once. Use this for provider stdout/stderr and other
// diagnostic text, where collapsing opaque identifiers and paths is
// acceptable collateral.
func Sanitize(s string) string {
	return applyRedactions(s, redactions)
}

// SanitizeCredentials redacts only credential-shaped patterns (API keys,
// tokens, auth headers, password/secret/token assignments) and truncates to
// MaxRawExcerptBytes. Unlike Sanitize, it leaves URLs, opaque IDs, and any
// other 32-plus-char run untouched, so it is safe to apply to user-authored
// text (a task description, a plan) that must not carry a live credential
// across a provider boundary but should otherwise survive intact. It is
// idempotent for the same reason Sanitize is.
func SanitizeCredentials(s string) string {
	return applyRedactions(s, credentialRedactions)
}

// SanitizeCredentialsUnbounded applies the same rule set as
// SanitizeCredentials but without the MaxRawExcerptBytes output cap. Use
// this for user-authored text that must reach its destination whole, such
// as a task's primary launch prompt, where truncation would silently drop
// instructions rather than only redact credentials.
func SanitizeCredentialsUnbounded(s string) string {
	return applyRedactionsUnbounded(s, credentialRedactions)
}

// RedactSecretValues replaces literal values with the longest values first.
func RedactSecretValues(text string, values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key, value := range values {
		if value != "" {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := values[keys[i]], values[keys[j]]
		if len(left) == len(right) {
			return keys[i] < keys[j]
		}
		return len(left) > len(right)
	})
	for _, key := range keys {
		text = strings.ReplaceAll(text, values[key], "[REDACTED]")
	}
	return text
}

// SanitizeFullUnbounded applies the same rule set as Sanitize but without the
// MaxRawExcerptBytes output cap. Use this only when the caller will apply its
// own tail truncation afterward (see dynamic.sanitizedTail): sanitizing
// before cutting, rather than cutting a window and sanitizing that, is what
// guarantees a credential is never split from its key marker by the cut.
func SanitizeFullUnbounded(s string) string {
	return applyRedactionsUnbounded(s, redactions)
}

type sanitizedError struct {
	cause   error
	message string
}

func (e *sanitizedError) Error() string { return e.message }
func (e *sanitizedError) Unwrap() error { return e.cause }

// SanitizeError redacts an error message while preserving errors.Is/errors.As
// access to the original cause for control flow.
func SanitizeError(err error) error {
	if err == nil {
		return nil
	}
	message := Sanitize(err.Error())
	if message == err.Error() {
		return err
	}
	return &sanitizedError{cause: err, message: message}
}
