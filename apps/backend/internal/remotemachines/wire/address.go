// Package wire holds the remote machine contract shared by the backend and the
// agentctl helper: the address policy, key fingerprints, and protocol frames.
// It must not import storage or server packages.
package wire

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

// ErrAddress rejects an address that is neither HTTPS nor a private HTTP route.
var ErrAddress = errors.New("remote_machines_invalid_address")

var privatePrefixes = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fc00::/7"),
}

// NormalizeAddress validates a pairing or control base URL and returns it
// without a trailing slash. HTTPS is always accepted. Plain HTTP is accepted
// only for localhost and loopback, RFC 1918, CGNAT, and IPv6 unique-local IP
// literals, so a machine never sends the secret or its traffic over public HTTP.
func NormalizeAddress(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !u.IsAbs() || u.Hostname() == "" || u.Opaque != "" {
		return "", ErrAddress
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", ErrAddress
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !IsPrivateHost(u.Hostname()) {
			return "", ErrAddress
		}
	default:
		return "", ErrAddress
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

// IsPrivateHost reports whether host is localhost or a private IP literal.
func IsPrivateHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return true
	}
	for _, prefix := range privatePrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
