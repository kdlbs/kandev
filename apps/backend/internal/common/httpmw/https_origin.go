package httpmw

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

var errHTTPSOrigin = errors.New("must be an absolute HTTPS origin without credentials, path, query, or fragment")

// HTTPSOrigin normalizes the host and effective port of an exact HTTPS origin.
// The result preserves non-default ports and has no trailing slash.
func HTTPSOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !isWellFormedOrigin(u) || strings.Contains(raw, "#") {
		return "", errHTTPSOrigin
	}
	host := strings.ToLower(u.Hostname())
	if !validOriginHost(host, strings.HasPrefix(u.Host, "[")) || strings.HasSuffix(u.Host, ":") {
		return "", errHTTPSOrigin
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", errHTTPSOrigin
		}
		if n != 443 {
			return "https://" + net.JoinHostPort(host, strconv.FormatUint(n, 10)), nil
		}
	}
	if strings.Contains(host, ":") {
		return "https://[" + host + "]", nil
	}
	return "https://" + host, nil
}

func validOriginHost(host string, bracketed bool) bool {
	if bracketed {
		ip, err := netip.ParseAddr(host)
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	for _, c := range host {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '-':
		default:
			return false
		}
	}
	return host != ""
}
