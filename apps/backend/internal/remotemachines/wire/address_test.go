package wire

import (
	"errors"
	"testing"
)

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.4
func TestLinkAddressPolicy(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"https://kandev.example.com", "https://kandev.example.com", true},
		{"https://kandev.example.com/", "https://kandev.example.com", true},
		{"https://kandev.example.com/base/", "https://kandev.example.com/base", true},
		{"http://localhost:38429", "http://localhost:38429", true},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080", true},
		{"http://10.8.4.12:38429", "http://10.8.4.12:38429", true},
		{"http://172.17.0.1:9000", "http://172.17.0.1:9000", true},
		{"http://192.168.1.5", "http://192.168.1.5", true},
		{"http://100.101.102.103", "http://100.101.102.103", true},
		{"http://[fd7a:115c:a1e0::1]:80", "http://[fd7a:115c:a1e0::1]:80", true},
		{"http://[::1]:80", "http://[::1]:80", true},
		{"http://kandev.example.com", "", false},
		{"http://kandev.lan", "", false},
		{"http://8.8.8.8", "", false},
		{"http://100.128.0.1", "", false},
		{"ftp://10.0.0.1", "", false},
		{"https://user:pw@kandev.example.com", "", false},
		{"https://kandev.example.com?x=1", "", false},
		{"https://kandev.example.com#frag", "", false},
		{"kandev.example.com", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, err := NormalizeAddress(tc.raw)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("NormalizeAddress(%q) = %q, %v; want %q", tc.raw, got, err, tc.want)
			}
			continue
		}
		if !errors.Is(err, ErrAddress) {
			t.Errorf("NormalizeAddress(%q) = %q, %v; want ErrAddress", tc.raw, got, err)
		}
	}
}
