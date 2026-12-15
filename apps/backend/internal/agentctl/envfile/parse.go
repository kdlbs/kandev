package envfile

import "strings"

// parsedEntry keeps the source formatting around a definition so a set
// operation can rewrite only its value.
type parsedEntry struct {
	Entry
	start, end int // 0-based line indexes, inclusive
	prefix     string
	quote      byte
	suffix     string
	ending     string
}

func parse(lines []string) []parsedEntry {
	var entries []parsedEntry
	for i := 0; i < len(lines); i++ {
		entry, ok := parseDefinition(lines, i)
		if !ok {
			continue
		}
		entries = append(entries, entry)
		i = entry.end
	}
	return entries
}

func parseDefinition(lines []string, i int) (parsedEntry, bool) {
	body, ending := splitEnding(lines[i])
	rest := strings.TrimLeft(body, " \t")
	if rest == "" || rest[0] == '#' {
		return parsedEntry{}, false
	}
	if after, ok := strings.CutPrefix(rest, "export "); ok {
		rest = strings.TrimLeft(after, " \t")
	}
	eq := strings.IndexByte(rest, '=')
	if eq < 0 {
		return parsedEntry{}, false
	}
	key := strings.TrimSpace(rest[:eq])
	if !ValidKey(key) {
		return parsedEntry{}, false
	}
	afterEq := rest[eq+1:]
	raw := strings.TrimLeft(afterEq, " \t")
	entry := parsedEntry{
		Entry:  Entry{Key: key, Line: i + 1, Editable: true},
		start:  i,
		end:    i,
		prefix: body[:len(body)-len(raw)],
		ending: ending,
	}
	if len(raw) < len(afterEq) && strings.HasPrefix(raw, "#") {
		// "KEY= # note" is an empty value followed by a comment.
		entry.prefix = body[:len(body)-len(afterEq)]
		entry.suffix = afterEq
		return entry, true
	}
	if raw == "" || (raw[0] != '"' && raw[0] != '\'') {
		entry.Value, entry.suffix = splitUnquoted(raw)
		return entry, true
	}
	entry.quote = raw[0]
	closeAt := findClosingQuote(raw[1:], entry.quote)
	if closeAt < 0 {
		entry.Editable = false
		entry.Reason = ReasonMultiline
		entry.end = findMultilineEnd(lines, i+1, entry.quote)
		return entry, true
	}
	inner := raw[1 : closeAt+1]
	entry.suffix = raw[closeAt+2:]
	entry.Value = inner
	if entry.quote == '"' {
		entry.Value = unescapeDouble(inner)
	}
	return entry, true
}

func splitEnding(line string) (string, string) {
	if strings.HasSuffix(line, "\r\n") {
		return line[:len(line)-2], "\r\n"
	}
	if strings.HasSuffix(line, "\n") {
		return line[:len(line)-1], "\n"
	}
	return line, ""
}

// splitUnquoted separates an unquoted value from trailing spaces and an
// inline comment, which dotenv loaders require to follow whitespace.
func splitUnquoted(raw string) (string, string) {
	end := len(raw)
	for i := 1; i < len(raw); i++ {
		if raw[i] == '#' && (raw[i-1] == ' ' || raw[i-1] == '\t') {
			end = i
			break
		}
	}
	value := strings.TrimRight(raw[:end], " \t")
	return value, raw[len(value):]
}

func findClosingQuote(s string, quote byte) int {
	for i := 0; i < len(s); i++ {
		if quote == '"' && s[i] == '\\' {
			i++
			continue
		}
		if s[i] == quote {
			return i
		}
	}
	return -1
}

func findMultilineEnd(lines []string, from int, quote byte) int {
	for j := from; j < len(lines); j++ {
		if findClosingQuote(lines[j], quote) >= 0 {
			return j
		}
	}
	return len(lines) - 1
}

func unescapeDouble(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case '"', '\\':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func renderValue(value string, quote byte) string {
	switch {
	case quote == '\'' && !strings.ContainsAny(value, "'\r\n"):
		return "'" + value + "'"
	case quote == 0 && safeUnquoted(value):
		return value
	default:
		return `"` + escapeDouble(value) + `"`
	}
}

func safeUnquoted(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		isWord := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if !isWord && !strings.ContainsRune("_./:@%+,=-", rune(c)) {
			return false
		}
	}
	return true
}

func escapeDouble(value string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(value)
}
