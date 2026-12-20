package llmproxy

import (
	"bytes"
	"net"
)

// ForbiddenDestination reports addresses that neither direct egress nor the
// Mode A2 broker may reach unless the route explicitly pins them. It covers
// loopback, private, link-local, shared, documentation, benchmark, multicast,
// and reserved ranges.
func ForbiddenDestination(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsPrivate() {
		return true
	}
	if documentationIPv6.Contains(ip) {
		return true
	}
	ip4 := ip.To4()
	return ip4 != nil && forbiddenIPv4(ip4)
}

var documentationIPv6 = &net.IPNet{
	IP:   net.ParseIP("2001:db8::"),
	Mask: net.CIDRMask(32, 128),
}

var forbiddenIPv4Ranges = []struct {
	low  [4]byte
	high [4]byte
}{
	{low: [4]byte{100, 64, 0, 0}, high: [4]byte{100, 127, 255, 255}},
	{low: [4]byte{192, 0, 0, 0}, high: [4]byte{192, 0, 0, 255}},
	{low: [4]byte{198, 18, 0, 0}, high: [4]byte{198, 19, 255, 255}},
	{low: [4]byte{198, 51, 100, 0}, high: [4]byte{198, 51, 100, 255}},
	{low: [4]byte{203, 0, 113, 0}, high: [4]byte{203, 0, 113, 255}},
	{low: [4]byte{240, 0, 0, 0}, high: [4]byte{255, 255, 255, 255}},
}

func forbiddenIPv4(ip4 net.IP) bool {
	for _, candidate := range forbiddenIPv4Ranges {
		if bytes.Compare(ip4, candidate.low[:]) >= 0 && bytes.Compare(ip4, candidate.high[:]) <= 0 {
			return true
		}
	}
	return false
}
