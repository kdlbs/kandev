package mcp

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	sandboxURIPrefix       = "sandbox:/mnt/data/"
	maxSandboxURIBytes     = 4096
	sandboxURICanonicalErr = "sandboxUri must be a canonical sandbox:/mnt/data/ name"
)

var doublePercentEncoding = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

func isUnreservedSandboxByte(value byte) bool {
	return (value >= 'A' && value <= 'Z') ||
		(value >= 'a' && value <= 'z') ||
		(value >= '0' && value <= '9') ||
		value == '-' || value == '.' || value == '_' || value == '~'
}

func isUpperHexByte(value byte) bool {
	return (value >= '0' && value <= '9') || (value >= 'A' && value <= 'F')
}

func hexSandboxByte(value byte) byte {
	if value >= '0' && value <= '9' {
		return value - '0'
	}
	return value - 'A' + 10
}

func isSandboxControlRune(value rune) bool {
	return value <= 0x1f || (value >= 0x7f && value <= 0x9f)
}

func canonicalSandboxSegment(segment string) string {
	var encoded strings.Builder
	for _, value := range []byte(segment) {
		if isUnreservedSandboxByte(value) {
			encoded.WriteByte(value)
		} else {
			encoded.WriteString(fmt.Sprintf("%%%02X", value))
		}
	}
	return encoded.String()
}

func decodePercentByte(high, low byte) (byte, bool) {
	if !isUpperHexByte(high) || !isUpperHexByte(low) {
		return 0, false
	}
	return (hexSandboxByte(high) << 4) | hexSandboxByte(low), true
}

func appendSandboxSegmentByte(
	decoded []byte,
	segment string,
	index int,
) ([]byte, int, bool) {
	value := segment[index]
	if value > 0x7f {
		return decoded, index, false
	}
	if isUnreservedSandboxByte(value) {
		return append(decoded, value), index + 1, true
	}
	if value != '%' || index+2 >= len(segment) {
		return decoded, index, false
	}
	decodedValue, ok := decodePercentByte(segment[index+1], segment[index+2])
	if !ok {
		return decoded, index, false
	}
	return append(decoded, decodedValue), index + 3, true
}

func isValidDecodedSandboxSegment(decoded string) bool {
	if decoded == "" || decoded == "." || decoded == ".." {
		return false
	}
	if strings.ContainsAny(decoded, `/\`) || doublePercentEncoding.MatchString(decoded) {
		return false
	}
	for _, character := range decoded {
		if isSandboxControlRune(character) {
			return false
		}
	}
	return true
}

func decodeSandboxSegment(segment string) (string, bool) {
	if segment == "" {
		return "", false
	}
	decodedBytes := make([]byte, 0, len(segment))
	for index := 0; index < len(segment); {
		next, nextIndex, ok := appendSandboxSegmentByte(decodedBytes, segment, index)
		if !ok {
			return "", false
		}
		decodedBytes, index = next, nextIndex
	}
	if !utf8.Valid(decodedBytes) {
		return "", false
	}
	decoded := string(decodedBytes)
	if !isValidDecodedSandboxSegment(decoded) {
		return "", false
	}
	return decoded, true
}

// isCanonicalSandboxURI accepts only exact sandbox:/mnt/data/ names with
// canonical uppercase UTF-8 percent encoding and path-safe segments.
func isCanonicalSandboxURI(value string) bool {
	if len(value) > maxSandboxURIBytes || !strings.HasPrefix(value, sandboxURIPrefix) {
		return false
	}
	remainder := value[len(sandboxURIPrefix):]
	if remainder == "" {
		return false
	}
	for _, segment := range strings.Split(remainder, "/") {
		decoded, ok := decodeSandboxSegment(segment)
		if !ok || canonicalSandboxSegment(decoded) != segment {
			return false
		}
	}
	return true
}
