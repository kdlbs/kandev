package main

import "strings"

// previewScriptLines recognizes the inline e2e script subset used by ordered
// browser fixtures. ACP v2 delegates these scripts to the shared mock-agent
// executor so every directive, MCP call and cancellation path stays identical
// to the legacy transport.
func previewScriptLines(prompt string) []string {
	text := strings.TrimSpace(stripKandevSystem(prompt))
	if !strings.HasPrefix(text, "e2e:") && !strings.Contains(text, "\ne2e:") {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "e2e:") {
			lines = append(lines, line)
		}
	}
	return lines
}
