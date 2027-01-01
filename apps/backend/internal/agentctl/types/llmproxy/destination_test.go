package llmproxy

import (
	"net"
	"testing"
)

func TestForbiddenDestination(t *testing.T) {
	for _, tc := range []struct {
		address string
		want    bool
	}{
		{address: "127.0.0.1", want: true},
		{address: "10.0.0.1", want: true},
		{address: "169.254.169.254", want: true},
		{address: "100.64.0.1", want: true},
		{address: "100.127.255.254", want: true},
		{address: "192.0.0.8", want: true},
		{address: "198.18.0.1", want: true},
		{address: "198.51.100.10", want: true},
		{address: "203.0.113.10", want: true},
		{address: "240.0.0.1", want: true},
		{address: "255.255.255.255", want: true},
		{address: "2001:db8::1", want: true},
		{address: "fd00::1", want: true},
		{address: "8.8.8.8", want: false},
		{address: "1.1.1.1", want: false},
		{address: "2606:4700:4700::1111", want: false},
	} {
		if got := ForbiddenDestination(net.ParseIP(tc.address)); got != tc.want {
			t.Fatalf("ForbiddenDestination(%s) = %v, want %v", tc.address, got, tc.want)
		}
	}
	if !ForbiddenDestination(nil) {
		t.Fatal("nil destination was allowed")
	}
}
