package backendapp

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
)

func TestAuthorToolsListensOnLoopbackOnly(t *testing.T) {
	cases := []struct {
		name string
		host string
		want bool
	}{
		{name: "default loopback", host: "", want: true},
		{name: "ipv4 loopback", host: "127.0.0.1", want: true},
		{name: "ipv6 loopback", host: "::1", want: true},
		{name: "localhost", host: loopbackHostname, want: true},
		{name: "several loopback hosts", host: "127.0.0.1,::1," + loopbackHostname, want: true},
		{name: "wildcard ipv4", host: "0.0.0.0", want: false},
		{name: "wildcard ipv6", host: "::", want: false},
		{name: "private interface", host: "192.168.1.5", want: false},
		{name: "hostname", host: "my-tailnet-host", want: false},
		{name: "loopback and private", host: "127.0.0.1,100.64.0.1", want: false},
		{name: "invalid host", host: "http://example.com", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Server.Host = tc.host
			require.Equal(t, tc.want, listensOnLoopbackOnly(cfg))
		})
	}
}
