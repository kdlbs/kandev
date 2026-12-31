// Package gitfetchdiag projects a failed contribution fetch into fixed diagnostics.
package gitfetchdiag

import (
	"fmt"
	"regexp"
	"strings"
)

type Reason string

const (
	Unknown        Reason = "unknown"
	HTTP504        Reason = "http_504"
	Authentication Reason = "git_authentication_required"
	AccessDenied   Reason = "git_access_denied"
	Transport      Reason = "git_transport_unavailable"
	Timeout        Reason = "git_timeout"
	MissingRef     Reason = "source_branch_missing"

	captureLimit      = 16 * 1024
	preparePrefix     = "kandev: "
	missingPrefix     = "fatal: couldn't find remote ref "
	PrepareExitPrefix = "kandev-fetch-exit="
)

type diagnostic struct {
	reason  Reason
	message string
	pattern *regexp.Regexp
}

// Patterns match Git's own C-locale diagnostics. Remote sideband text is
// prefixed with "remote:" and cannot establish one of these reasons.
var diagnostics = []diagnostic{
	{HTTP504, "contribution source fetch failed (HTTP 504)", regexp.MustCompile(
		`^(error: RPC failed; HTTP 504 curl [0-9]+([[:space:]]|$)|fatal: unable to access .+: The requested URL returned error: 504$)`)},
	{Authentication, "contribution source fetch failed: Git authentication is required", regexp.MustCompile(
		`^fatal: (Authentication failed for |could not read (Username|Password) for |unable to access .+: The requested URL returned error: 401$)`)},
	{AccessDenied, "contribution source fetch failed: Git access was denied", regexp.MustCompile(
		`^(fatal: unable to access .+: The requested URL returned error: 403$|[^[:space:]@:]+@[^[:space:]]+: Permission denied \()`)},
	{Transport, "contribution source fetch failed: Git could not reach the server", regexp.MustCompile(
		`^fatal: unable to access .+: (Could not resolve (host|proxy):|Failed to connect to |SSL certificate problem:)`)},
	{Timeout, "contribution source fetch failed: Git timed out", regexp.MustCompile(
		`^fatal: unable to access .+: (Operation timed out|Connection timed out)`)},
	{MissingRef, "contribution source branch is missing", nil},
	{Unknown, "could not fetch the contribution source branch", nil},
}

func (reason Reason) Message() string {
	for _, entry := range diagnostics {
		if entry.reason == reason {
			return entry.message
		}
	}
	return ""
}

func (reason Reason) Error() string { return reason.Message() }

func PrepareReason(line string) Reason {
	message, ok := strings.CutPrefix(line, preparePrefix)
	if ok {
		for _, entry := range diagnostics {
			if message == entry.message {
				return entry.reason
			}
		}
	}
	return ""
}

// Capture consumes stderr without retaining more than one diagnostic budget.
type Capture struct {
	stderr   []byte
	overflow bool
}

func (c *Capture) Write(p []byte) (int, error) {
	if !c.overflow {
		if len(p) > captureLimit-len(c.stderr) {
			c.stderr = nil
			c.overflow = true
		} else {
			c.stderr = append(c.stderr, p...)
		}
	}
	return len(p), nil
}

func (c *Capture) Reason(ref string) Reason {
	if c.overflow || len(c.stderr) == 0 || c.stderr[len(c.stderr)-1] != '\n' {
		return Unknown
	}
	var found Reason
	for line := range strings.SplitSeq(string(c.stderr), "\n") {
		line = strings.TrimSuffix(line, "\r")
		for _, entry := range diagnostics {
			matches := entry.pattern != nil && entry.pattern.MatchString(line) ||
				entry.reason == MissingRef && line == missingPrefix+ref
			if matches {
				if found != "" && found != entry.reason {
					return Unknown
				}
				found = entry.reason
			}
		}
	}
	if found == "" {
		return Unknown
	}
	return found
}

// PrepareClassifier builds the POSIX awk program used in the remote shell.
// The shell appends its exit status without a leading newline, so a partial
// Git line cannot be mistaken for a complete diagnostic.
func PrepareClassifier() string {
	var script strings.Builder
	fmt.Fprintf(&script, `
function record(reason) {
  if (found != "" && found != reason) ambiguous = 1
  found = reason
}
{ last = $0; size += length($0) + 1; sub(/\r$/, "") }
size > %d { next }
$0 == %q ref { record(%q) }
`, captureLimit+len(PrepareExitPrefix)+4, missingPrefix, MissingRef)
	for _, entry := range diagnostics {
		if entry.pattern != nil {
			fmt.Fprintf(&script, "/%s/ { record(%q) }\n", strings.ReplaceAll(entry.pattern.String(), "/", `\/`), entry.reason)
		}
	}
	fmt.Fprintf(&script, `END {
  status = last
  sub(/^.*%s/, "", status)
  if (status == "0") { print "ok"; exit }
  if (ambiguous || last != %q status || size - length(last) - 1 > %d) found = ""
`, PrepareExitPrefix, PrepareExitPrefix, captureLimit)
	for _, entry := range diagnostics {
		fmt.Fprintf(&script, "  if (found == %q) { print %q; exit }\n", entry.reason, preparePrefix+entry.message)
	}
	fmt.Fprintf(&script, "  print %q\n}\n", preparePrefix+Unknown.Message())
	return script.String()
}
