package opencode

import "strings"

// IsBenignNPMLine reports whether a CLI output line is npm notice/warn noise
// that carries no credential payload.
func IsBenignNPMLine(line string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(line))
	if trimmed == "" {
		return true
	}
	return strings.HasPrefix(trimmed, "npm notice") ||
		strings.HasPrefix(trimmed, "npm warn") ||
		strings.HasPrefix(trimmed, "npm http")
}

// StripBenignNPMPreamble removes benign npm notice/warn lines from the leading
// and trailing edges of CLI output, preserving the payload lines between them.
func StripBenignNPMPreamble(data []byte) ([]byte, bool) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	start, end := 0, len(lines)
	for start < end && IsBenignNPMLine(lines[start]) {
		start++
	}
	for end > start && IsBenignNPMLine(lines[end-1]) {
		end--
	}
	if start >= end {
		return nil, false
	}
	return []byte(strings.Join(lines[start:end], "\n")), true
}
