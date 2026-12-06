package llmproxy

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ValidateEncodedPath rejects encoded path separators before URL.Path
// decoding can turn them into ordinary separators.
func ValidateEncodedPath(escapedPath string) error {
	lower := strings.ToLower(escapedPath)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return errors.New("route path contains an encoded path separator")
	}
	return nil
}

// ValidateRouteSuffix rejects path forms that could escape or reinterpret the
// registered upstream prefix.
func ValidateRouteSuffix(suffix string) error {
	if suffix == "" {
		return nil
	}
	if !strings.HasPrefix(suffix, "/") {
		return errors.New("route suffix must start with /")
	}
	if strings.ContainsAny(suffix, "\\\x00\r\n") {
		return errors.New("route suffix contains an invalid character")
	}
	lower := strings.ToLower(suffix)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return errors.New("route suffix contains an encoded path separator")
	}
	if strings.ContainsAny(suffix, "\\\x00\r\n") || strings.Contains(suffix, "//") {
		return errors.New("route suffix is not canonical")
	}
	for _, segment := range strings.Split(suffix, "/") {
		if segment == "." || segment == ".." {
			return errors.New("route suffix contains a relative segment")
		}
	}
	return nil
}

// RejectCredentialQuery rejects credential-bearing query parameters at the
// local and broker boundaries.
func RejectCredentialQuery(rawQuery string) error {
	if rawQuery == "" {
		return nil
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return fmt.Errorf("request query is not valid: %w", err)
	}
	for key := range values {
		switch strings.ToLower(key) {
		case "api_key", "apikey", "key", "token", "access_token", "authorization", "x-api-key", "x-goog-api-key", "secret":
			return fmt.Errorf("credential query parameter %q is not allowed", key)
		}
	}
	return nil
}

// JoinUpstreamURLWithPrefix appends a validated suffix to the upstream base
// and applies a route version prefix exactly once. A suffix that already
// starts with the prefix (for example a client that sends /v1/responses) is
// preserved unchanged, and a base path that already ends with the prefix is
// not versioned twice.
func JoinUpstreamURLWithPrefix(base *url.URL, suffix, versionPrefix string) (*url.URL, error) {
	if base == nil {
		return nil, errors.New("upstream base is required")
	}
	if versionPrefix != "" {
		normalized := "/" + strings.Trim(versionPrefix, "/")
		candidate := "/" + strings.TrimPrefix(suffix, "/")
		if strings.HasSuffix(strings.TrimSuffix(base.Path, "/"), normalized) {
			switch {
			case candidate == normalized:
				suffix = ""
			case strings.HasPrefix(candidate, normalized+"/"):
				suffix = strings.TrimPrefix(candidate, normalized)
			default:
				suffix = candidate
			}
		} else if candidate != normalized && !strings.HasPrefix(candidate, normalized+"/") {
			suffix = normalized + candidate
		}
	}
	return JoinUpstreamURL(base, suffix)
}

// JoinUpstreamURL appends a validated relative suffix to the registered
// upstream base. The registry entry supplies scheme, host, and base path.
func JoinUpstreamURL(base *url.URL, suffix string) (*url.URL, error) {
	if base == nil {
		return nil, errors.New("upstream base is required")
	}
	if base.Scheme != "https" || base.Host == "" {
		return nil, errors.New("upstream base must be an absolute https url")
	}
	if base.User != nil {
		return nil, errors.New("upstream base must not carry userinfo")
	}
	if err := ValidateRouteSuffix(suffix); err != nil {
		return nil, err
	}
	joined := *base
	basePath := strings.TrimSuffix(base.Path, "/")
	suffixPath := "/" + strings.TrimPrefix(suffix, "/")
	joined.Path = basePath + suffixPath
	if joined.Path == "" {
		joined.Path = "/"
	}
	joined.RawPath = ""
	joined.RawQuery = ""
	joined.Fragment = ""
	return &joined, nil
}
