package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxPRChangelogBytes = 32 * 1024

var (
	errInvalidPRChangelog = errors.New("invalid PR changelog fragment")
	changelogMediaURL     = regexp.MustCompile(`^https://(?:raw\.githubusercontent\.com|media\.githubusercontent\.com|github\.com/user-attachments)/[A-Za-z0-9._~/%-]+$`)
	jsonUnicodeEscape     = regexp.MustCompile(`\\\\|\\u([a-fA-F0-9]{4})`)
)

type PRChangelogFragment struct {
	SchemaVersion int               `json:"schemaVersion"`
	Summary       string            `json:"summary"`
	Category      string            `json:"category,omitempty"`
	Media         *PRChangelogMedia `json:"media,omitempty"`
}

type PRChangelogMedia struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

func changelogPath(path string) bool {
	return path == ".changelog" || strings.HasPrefix(path, ".changelog/")
}

func invalidChangelogCharacters(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
	})
}

// Go's JSON decoder replaces unpaired UTF-16 escapes. Reject those escapes
// before decoding so public text has the same interpretation in Go and Node.
func validChangelogUnicode(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	pairEnd := -1
	for _, match := range jsonUnicodeEscape.FindAllSubmatchIndex(data, -1) {
		if match[2] < 0 {
			continue
		}
		value, _ := strconv.ParseUint(string(data[match[2]:match[3]]), 16, 16)
		switch {
		case value >= 0xD800 && value <= 0xDBFF:
			if pairEnd >= 0 {
				return false
			}
			pairEnd = match[1]
		case value >= 0xDC00 && value <= 0xDFFF:
			if pairEnd != match[0] {
				return false
			}
			pairEnd = -1
		case pairEnd >= 0:
			return false
		}
	}
	return pairEnd < 0
}

func decodeChangelogObject(data []byte, fields ...string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errInvalidPRChangelog
	}
	result := make(map[string]json.RawMessage, len(fields))
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || result[key] != nil || !containsChangelogField(fields, key) {
			return nil, errInvalidPRChangelog
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return nil, errInvalidPRChangelog
		}
		result[key] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, errInvalidPRChangelog
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errInvalidPRChangelog
	}
	return result, nil
}

func containsChangelogField(fields []string, key string) bool {
	for _, field := range fields {
		if key == field {
			return true
		}
	}
	return false
}

func decodeNoteText(raw json.RawMessage) (string, error) {
	var text string
	if json.Unmarshal(raw, &text) != nil || invalidChangelogCharacters(text) {
		return "", errInvalidPRChangelog
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 280 {
		return "", errInvalidPRChangelog
	}
	return text, nil
}

func decodePRChangelog(data []byte) (*PRChangelogFragment, error) {
	if len(data) > maxPRChangelogBytes || !validChangelogUnicode(data) {
		return nil, errInvalidPRChangelog
	}
	fields, err := decodeChangelogObject(data, "schemaVersion", "summary", "media", "category")
	if err != nil {
		return nil, err
	}
	var version float64
	if json.Unmarshal(fields["schemaVersion"], &version) != nil || version != 2 {
		return nil, errInvalidPRChangelog
	}
	summary, err := decodeNoteText(fields["summary"])
	if err != nil || summary == "" {
		return nil, errInvalidPRChangelog
	}
	fragment := &PRChangelogFragment{SchemaVersion: 2, Summary: summary}
	if category := fields["category"]; category != nil {
		if json.Unmarshal(category, &fragment.Category) != nil ||
			(fragment.Category != "warning" && fragment.Category != "breaking") {
			return nil, errInvalidPRChangelog
		}
	}
	if fields["media"] != nil {
		fragment.Media, err = decodeChangelogMedia(fields["media"])
	}
	return fragment, err
}

func decodeChangelogMedia(raw json.RawMessage) (*PRChangelogMedia, error) {
	fields, err := decodeChangelogObject(raw, "url", "alt")
	if err != nil {
		return nil, err
	}
	var url string
	if json.Unmarshal(fields["url"], &url) != nil || len(url) > 1024 || !changelogMediaURL.MatchString(url) {
		return nil, errInvalidPRChangelog
	}
	alt, err := decodeNoteText(fields["alt"])
	if err != nil || alt == "" {
		return nil, errInvalidPRChangelog
	}
	return &PRChangelogMedia{URL: url, Alt: alt}, nil
}
