package shared

import (
	"fmt"
	"strings"
)

// langPlaintext is the fallback language identifier for files without a known extension.
const langPlaintext = "plaintext"

// GenerateUnifiedDiff creates a unified diff string from old and new content.
func GenerateUnifiedDiff(oldStr, newStr, path string, startLine int) string {
	diff, _ := GenerateUnifiedDiffExact(oldStr, newStr, path, startLine)
	return diff
}

// GenerateUnifiedDiffExact also reports whether the line diff is exact.
// False means the bounded diff search fell back to deleting and adding the
// entire unmatched middle, so callers must not treat its counts as verified.
func GenerateUnifiedDiffExact(oldStr, newStr, path string, startLine int) (string, bool) {
	if oldStr == "" && newStr == "" {
		return "", true
	}
	if oldStr == newStr {
		return "", true
	}

	oldLines := splitDiffSourceLines(oldStr)
	newLines := splitDiffSourceLines(newStr)
	if startLine == 0 {
		startLine = 1
	}

	ops, exact := lineDiffOps(oldLines, newLines)
	var sb strings.Builder
	fmt.Fprintf(&sb, "diff --git a/%s b/%s\n", path, path)
	sb.WriteString("index 0000000..0000000 100644\n")
	fmt.Fprintf(&sb, "--- a/%s\n", path)
	fmt.Fprintf(&sb, "+++ b/%s\n", path)
	fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", startLine, len(oldLines), startLine, len(newLines))
	for _, op := range ops {
		sb.WriteByte(op.kind)
		sb.WriteString(op.text)
		sb.WriteString("\n")
		if op.noNewline {
			sb.WriteString("\\ No newline at end of file\n")
		}
	}
	return sb.String(), exact
}

type diffSourceLine struct {
	text       string
	terminated bool
}

type lineDiffOp struct {
	kind      byte
	text      string
	noNewline bool
}

// maxMyersTraceEdits caps the edit distance explored so trace memory stays
// quadratic only up to this bound (about 2 MB at 512 edits) instead of growing
// with the product of input lines and edit distance.
const maxMyersTraceEdits = 512

// lineDiffOps preserves unchanged lines as context so callers can distinguish
// actual changed lines from surrounding content.
func lineDiffOps(oldLines, newLines []diffSourceLine) ([]lineDiffOp, bool) {
	prefix := commonLinePrefix(oldLines, newLines)
	oldRest := oldLines[prefix:]
	newRest := newLines[prefix:]
	suffix := commonLineSuffix(oldRest, newRest)
	oldMiddle := oldRest[:len(oldRest)-suffix]
	newMiddle := newRest[:len(newRest)-suffix]

	ops := make([]lineDiffOp, 0, len(oldLines)+len(newLines))
	for _, line := range oldLines[:prefix] {
		ops = append(ops, lineDiffOp{kind: ' ', text: line.text, noNewline: !line.terminated})
	}
	middleOps, exact := myersDiffOps(oldMiddle, newMiddle)
	if !exact {
		middleOps = replacementDiffOps(oldMiddle, newMiddle)
	}
	ops = append(ops, middleOps...)
	for _, line := range oldRest[len(oldRest)-suffix:] {
		ops = append(ops, lineDiffOp{kind: ' ', text: line.text, noNewline: !line.terminated})
	}
	return ops, exact
}

func commonLinePrefix(a, b []diffSourceLine) int {
	n := min(len(a), len(b))
	prefix := 0
	for prefix < n && a[prefix] == b[prefix] {
		prefix++
	}
	return prefix
}

func commonLineSuffix(a, b []diffSourceLine) int {
	n := min(len(a), len(b))
	suffix := 0
	for suffix < n && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	return suffix
}

func myersDiffOps(oldLines, newLines []diffSourceLine) ([]lineDiffOp, bool) {
	if len(oldLines) == 0 {
		return positiveDiffOps('+', newLines), true
	}
	if len(newLines) == 0 {
		return positiveDiffOps('-', oldLines), true
	}
	maxEdits := len(oldLines) + len(newLines)
	center := maxEdits + 1
	v := make([]int, 2*maxEdits+3)
	limit := min(maxEdits, maxMyersTraceEdits)
	trace := make([][]int, 0, limit+1)
	for d := 0; d <= limit; d++ {
		trace = append(trace, append([]int(nil), v[center-d-1:center+d+2]...))
		for k := -d; k <= d; k += 2 {
			index := center + k
			x := 0
			switch {
			case k == -d:
				x = v[index+1]
			case k != d && v[index-1] < v[index+1]:
				x = v[index+1]
			default:
				x = v[index-1] + 1
			}
			y := x - k
			for x < len(oldLines) && y < len(newLines) && oldLines[x] == newLines[y] {
				x++
				y++
			}
			v[index] = x
			if x >= len(oldLines) && y >= len(newLines) {
				return backtrackDiff(trace, oldLines, newLines), true
			}
		}
	}
	return nil, false
}

func replacementDiffOps(oldLines, newLines []diffSourceLine) []lineDiffOp {
	ops := make([]lineDiffOp, 0, len(oldLines)+len(newLines))
	for _, line := range oldLines {
		ops = append(ops, lineDiffOp{kind: '-', text: line.text, noNewline: !line.terminated})
	}
	for _, line := range newLines {
		ops = append(ops, lineDiffOp{kind: '+', text: line.text, noNewline: !line.terminated})
	}
	return ops
}

func positiveDiffOps(kind byte, lines []diffSourceLine) []lineDiffOp {
	ops := make([]lineDiffOp, 0, len(lines))
	for _, line := range lines {
		ops = append(ops, lineDiffOp{kind: kind, text: line.text, noNewline: !line.terminated})
	}
	return ops
}

func backtrackDiff(trace [][]int, oldLines, newLines []diffSourceLine) []lineDiffOp {
	x, y := len(oldLines), len(newLines)
	reversed := make([]lineDiffOp, 0, x+y)
	for d := len(trace) - 1; d >= 0; d-- {
		row := trace[d]
		at := func(k int) int {
			return row[k+d+1]
		}
		k := x - y
		prevK := k - 1
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			prevK = k + 1
		}
		prevX := at(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			line := oldLines[x-1]
			reversed = append(reversed, lineDiffOp{kind: ' ', text: line.text, noNewline: !line.terminated})
			x--
			y--
		}
		if d == 0 {
			continue
		}
		if x == prevX {
			line := newLines[y-1]
			reversed = append(reversed, lineDiffOp{kind: '+', text: line.text, noNewline: !line.terminated})
			y--
		} else {
			line := oldLines[x-1]
			reversed = append(reversed, lineDiffOp{kind: '-', text: line.text, noNewline: !line.terminated})
			x--
		}
	}
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	return reversed
}

// SplitLines splits content into lines without counting a final newline as an
// extra empty line.
func SplitLines(s string) []string {
	lines := splitDiffSourceLines(s)
	out := make([]string, len(lines))
	for index, line := range lines {
		out[index] = line.text
	}
	return out
}

func splitDiffSourceLines(s string) []diffSourceLine {
	if s == "" {
		return nil
	}
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(normalized, "\n")
	terminated := strings.HasSuffix(normalized, "\n")
	if terminated {
		parts = parts[:len(parts)-1]
	}
	lines := make([]diffSourceLine, len(parts))
	for index, text := range parts {
		lines[index] = diffSourceLine{text: text, terminated: terminated || index < len(parts)-1}
	}
	return lines
}

// DetectLanguage maps file extension to language identifier.
// Used for syntax highlighting in diffs.
func DetectLanguage(path string) string {
	if path == "" {
		return langPlaintext
	}

	// Find last dot
	lastDot := -1
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '.' {
			lastDot = i
			break
		}
		if path[i] == '/' {
			break // No extension found
		}
	}

	if lastDot == -1 || lastDot == len(path)-1 {
		return langPlaintext
	}

	ext := path[lastDot+1:]

	langMap := map[string]string{
		"ts":   "typescript",
		"tsx":  "typescript",
		"js":   "javascript",
		"jsx":  "javascript",
		"py":   "python",
		"go":   "go",
		"rs":   "rust",
		"java": "java",
		"cpp":  "cpp",
		"c":    "c",
		"h":    "c",
		"hpp":  "cpp",
		"css":  "css",
		"html": "html",
		"json": "json",
		"md":   "markdown",
		"yaml": "yaml",
		"yml":  "yaml",
		"sh":   "bash",
		"bash": "bash",
	}

	if lang, ok := langMap[ext]; ok {
		return lang
	}
	return langPlaintext
}
