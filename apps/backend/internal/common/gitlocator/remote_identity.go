package gitlocator

import (
	"net/url"
	"strings"
)

// ParseRemoteIdentity returns a normalized provider origin and full project
// path. HTTP(S) origins preserve their scheme; SSH remotes use ssh://host.
func ParseRemoteIdentity(remoteURL string) (origin, projectPath string) {
	remoteURL = strings.TrimSpace(remoteURL)
	if remoteURL == "" {
		return "", ""
	}
	if strings.Contains(remoteURL, "@") && !strings.Contains(remoteURL, "://") {
		_, remoteURL, _ = strings.Cut(remoteURL, "@")
		host, path, ok := cutSCPHostPath(remoteURL)
		if !ok {
			return "", ""
		}
		return normalizeRemoteIdentity("ssh", host, path)
	}
	parsed, err := url.Parse(remoteURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", ""
	}
	return normalizeRemoteIdentity(parsed.Scheme, parsed.Host, parsed.Path)
}

// cutSCPHostPath splits an scp-style remote's "host:path" segment (the part
// after "git@"), honoring bracketed IPv6 literals such as
// "[::1]:group/project.git" whose embedded colons would otherwise be
// mistaken for the host/path separator by a plain strings.Cut on ":".
func cutSCPHostPath(rest string) (host, path string, ok bool) {
	if strings.HasPrefix(rest, "[") {
		closeIdx := strings.Index(rest, "]")
		if closeIdx < 0 || closeIdx+1 >= len(rest) || rest[closeIdx+1] != ':' {
			return "", "", false
		}
		return rest[:closeIdx+1], rest[closeIdx+2:], true
	}
	return strings.Cut(rest, ":")
}

func normalizeRemoteIdentity(scheme, host, path string) (string, string) {
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	host = strings.ToLower(strings.TrimSpace(host))
	if scheme != "http" && scheme != "https" && scheme != "ssh" {
		return "", ""
	}
	path = strings.TrimSuffix(strings.Trim(strings.TrimSpace(path), "/"), ".git")
	if host == "" || path == "" || !strings.Contains(path, "/") {
		return "", ""
	}
	return scheme + "://" + host, path
}
