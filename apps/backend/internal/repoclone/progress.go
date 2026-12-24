package repoclone

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Transfer struct {
	Percent int    `json:"percent"`
	Bytes   *int64 `json:"bytes,omitempty"`
}

type Progress struct {
	Kind        string
	Transfer    *Transfer
	Done        bool
	Failed      bool
	AuthFailed  bool
	FailureCode string
}

type progressKey struct{}

const (
	FailureCodeAuthentication    = "authentication"
	FailureCodeUnsupportedFilter = "unsupported_filter"
)

func WithProgress(ctx context.Context, report func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

const filterUnsupportedWarning = "filtering not recognized"

var errFilterUnsupported = errors.New("repository server does not support on-demand downloads")

var receiving = regexp.MustCompile(`^Receiving objects:\s+([0-9]{1,3})% \([0-9]+/[0-9]+\)(?:,\s+([0-9]+(?:\.[0-9]+)?) (bytes|KiB|MiB|GiB|TiB))?(?:[ ,]|$)`)

type transferWriter struct {
	line              []byte
	overflow          bool
	last              time.Time
	pending           *Transfer
	diagnostic        []byte
	report            func(Progress)
	authFailed        bool
	filterUnsupported bool
}

func (w *transferWriter) Write(data []byte) (int, error) {
	for _, b := range data {
		switch {
		case b == '\r' || b == '\n':
			w.record()
		case len(w.line) < 1024:
			w.line = append(w.line, b)
		default:
			w.overflow = true
		}
	}
	return len(data), nil
}

func (w *transferWriter) record() {
	line := strings.TrimSpace(string(w.line))
	w.line = w.line[:0]
	if w.overflow {
		w.overflow = false
		return
	}
	if strings.Contains(strings.ToLower(line), filterUnsupportedWarning) {
		w.filterUnsupported = true
	}
	if isGitAuthenticationFailure([]byte(line)) {
		w.authFailed = true
	}
	m := receiving.FindStringSubmatch(line)
	if m == nil {
		w.appendDiagnosticTail(line)
		return
	}
	percent, _ := strconv.Atoi(m[1])
	if percent > 100 {
		return
	}
	sample := &Transfer{Percent: percent}
	if m[2] != "" {
		n, err := strconv.ParseFloat(m[2], 64)
		scale := map[string]float64{"bytes": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40}
		if err == nil && n*scale[m[3]] < 1<<53 {
			size := int64(n * scale[m[3]])
			sample.Bytes = &size
		}
	}
	w.pending = sample
	if time.Since(w.last) >= 250*time.Millisecond {
		w.flush()
	}
}

func isGitAuthenticationFailure(output []byte) bool {
	lower := strings.ToLower(string(output))
	return strings.Contains(lower, "authentication failed") ||
		strings.Contains(lower, "could not read username") ||
		strings.Contains(lower, "permission denied (publickey)")
}

func (w *transferWriter) appendDiagnosticTail(line string) {
	if line == "" {
		return
	}
	entry := append([]byte(line), '\n')
	if len(entry) >= maxGitDiagnosticBytes {
		w.diagnostic = append(w.diagnostic[:0], entry[len(entry)-maxGitDiagnosticBytes:]...)
		return
	}
	if overflow := len(w.diagnostic) + len(entry) - maxGitDiagnosticBytes; overflow > 0 {
		start := overflow
		if newline := bytes.IndexByte(w.diagnostic[start:], '\n'); newline >= 0 {
			start += newline + 1
		} else {
			start = len(w.diagnostic)
		}
		w.diagnostic = append(w.diagnostic[:0], w.diagnostic[start:]...)
	}
	w.diagnostic = append(w.diagnostic, entry...)
}

func (w *transferWriter) flush() {
	if w.pending == nil {
		return
	}
	w.report(Progress{Kind: "repository_clone", Transfer: w.pending})
	w.pending = nil
	w.last = time.Now()
}
