// Package envfile reads and edits dotenv files one line at a time. Edits
// replace only the lines of the targeted key, so comments, blank lines,
// ordering, line endings, and every other entry keep their original bytes.
package envfile

import (
	"errors"
	"fmt"
	"strings"
)

// Operation names accepted by Apply.
const (
	OpSet    = "set"
	OpRemove = "remove"
	OpRename = "rename"
)

// ReasonMultiline marks a quoted value that spans several lines. Such values
// are listed but not editable through Apply's set operation.
const ReasonMultiline = "multiline"

// MaxKeyLength matches the repository binding key limit.
const MaxKeyLength = 256

var (
	ErrInvalidKey   = errors.New("invalid environment key")
	ErrInvalidValue = errors.New("invalid environment value")
	ErrInvalidOp    = errors.New("invalid env file operation")
	ErrNotEditable  = errors.New("entry is not editable")
	ErrKeyNotFound  = errors.New("key not found")
	ErrKeyExists    = errors.New("key already defined")
)

// Entry is one definition found in a dotenv file. Line is 1-based and names
// the first line of the definition.
type Entry struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Line     int    `json:"line"`
	Editable bool   `json:"editable"`
	Reason   string `json:"reason,omitempty"`
}

// Op is one edit applied by Apply. NewKey is used only by rename.
type Op struct {
	Op     string `json:"op"`
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	NewKey string `json:"new_key,omitempty"`
}

// ValidKey reports whether key is a POSIX environment identifier within the
// binding length limit.
func ValidKey(key string) bool {
	if key == "" || len(key) > MaxKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		isAlpha := c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if !isAlpha && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// Parse returns every definition in file order, including repeated keys.
func Parse(content []byte) []Entry {
	parsed := parse(splitLines(string(content)))
	entries := make([]Entry, len(parsed))
	for i := range parsed {
		entries[i] = parsed[i].Entry
	}
	return entries
}

// Effective keeps the last definition of each key, which is the value dotenv
// loaders apply, in order of the key's first appearance.
func Effective(entries []Entry) []Entry {
	index := make(map[string]int, len(entries))
	result := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if i, ok := index[entry.Key]; ok {
			result[i] = entry
			continue
		}
		index[entry.Key] = len(result)
		result = append(result, entry)
	}
	return result
}

// Apply runs ops in order and returns the edited content.
func Apply(content []byte, ops []Op) ([]byte, error) {
	lines := splitLines(string(content))
	for _, op := range ops {
		if !ValidKey(op.Key) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidKey, op.Key)
		}
		var err error
		switch op.Op {
		case OpSet:
			lines, err = applySet(lines, op.Key, op.Value)
		case OpRemove:
			lines, err = applyRemove(lines, op.Key)
		case OpRename:
			lines, err = applyRename(lines, op.Key, op.NewKey)
		default:
			err = fmt.Errorf("%w: %q", ErrInvalidOp, op.Op)
		}
		if err != nil {
			return nil, err
		}
	}
	return []byte(strings.Join(lines, "")), nil
}

func applySet(lines []string, key, value string) ([]string, error) {
	if strings.ContainsRune(value, 0) {
		return nil, ErrInvalidValue
	}
	parsed := parse(lines)
	for i := len(parsed) - 1; i >= 0; i-- {
		entry := parsed[i]
		if entry.Key != key {
			continue
		}
		if !entry.Editable {
			return nil, fmt.Errorf("%w: %s", ErrNotEditable, key)
		}
		replacement := entry.prefix + renderValue(value, entry.quote) + entry.suffix + entry.ending
		return replaceSpan(lines, entry.start, entry.end, []string{replacement}), nil
	}
	ending := lineEnding(lines)
	if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
		lines[n-1] += ending
	}
	return append(lines, key+"="+renderValue(value, 0)+ending), nil
}

// applyRename changes the key of every definition in place, keeping each
// line's position, export prefix, spacing, quoting, and line ending.
func applyRename(lines []string, key, newKey string) ([]string, error) {
	if !ValidKey(newKey) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidKey, newKey)
	}
	if newKey == key {
		return lines, nil
	}
	parsed := parse(lines)
	renamed := false
	for _, entry := range parsed {
		if entry.Key == newKey {
			return nil, fmt.Errorf("%w: %s", ErrKeyExists, newKey)
		}
	}
	out := append([]string(nil), lines...)
	for _, entry := range parsed {
		if entry.Key != key {
			continue
		}
		head := strings.TrimRight(entry.prefix[:strings.LastIndexByte(entry.prefix, '=')], " \t")
		keyAt := len(head) - len(key)
		out[entry.start] = out[entry.start][:keyAt] + newKey + out[entry.start][len(head):]
		renamed = true
	}
	if !renamed {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotFound, key)
	}
	return out, nil
}

// lineEnding returns the file's line ending, preferring CRLF when the first
// terminated line uses it.
func lineEnding(lines []string) string {
	for _, line := range lines {
		if strings.HasSuffix(line, "\r\n") {
			return "\r\n"
		}
		if strings.HasSuffix(line, "\n") {
			return "\n"
		}
	}
	return "\n"
}

func applyRemove(lines []string, key string) ([]string, error) {
	parsed := parse(lines)
	removed := false
	for i := len(parsed) - 1; i >= 0; i-- {
		if parsed[i].Key == key {
			lines = replaceSpan(lines, parsed[i].start, parsed[i].end, nil)
			removed = true
		}
	}
	if !removed {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotFound, key)
	}
	return lines, nil
}

func replaceSpan(lines []string, start, end int, replacement []string) []string {
	out := make([]string, 0, len(lines)-(end-start+1)+len(replacement))
	out = append(out, lines[:start]...)
	out = append(out, replacement...)
	return append(out, lines[end+1:]...)
}

// splitLines splits content after every newline, keeping line endings.
func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
