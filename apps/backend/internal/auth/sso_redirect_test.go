package auth

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSORedirectConfinesBrowserToApprovedEndpoint(t *testing.T) {
	const (
		endpoint = "https://idp.example.test/oidc/authorize?tenant=example"
		callback = "https://kandev.example.test:8443/api/v1/auth/sso/callback/fixture/oidc"
		state    = "host-generated-state"
	)
	query := url.Values{"redirect_uri": {callback}, "state": {state}, "response_type": {"code"}}
	valid := endpoint + "&" + query.Encode()
	require.NoError(t, ValidateSSOAuthorizeURL(valid, endpoint, state, callback))
	require.NoError(t, ValidateSSOAuthorizeURL(valid+"&response_mode=query", endpoint, state, callback))
	for _, tc := range []struct{ name, redirect string }{
		{"wrong endpoint path", strings.Replace(valid, "/oidc/authorize", "/different", 1)},
		{"wrong endpoint host", strings.Replace(valid, "idp.example.test", "other.example.test", 1)},
		{"wrong port", strings.Replace(valid, "idp.example.test", "idp.example.test:444", 1)},
		{"wrong protocol", strings.Replace(valid, "https:", "http:", 1)},
		{"changed fixed query", strings.Replace(valid, "tenant=example", "tenant=other", 1)},
		{"extra fixed query value", valid + "&tenant=other"},
		{"wrong state", strings.Replace(valid, state, "different", 1)},
		{"duplicate state", valid + "&state=" + state},
		{"wrong callback", strings.Replace(valid, url.QueryEscape(callback), "another-url", 1)},
		{"form callback", valid + "&response_mode=form_post"},
		{"fragment", valid + "#fragment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, ValidateSSOAuthorizeURL(tc.redirect, endpoint, state, callback), ErrSSORedirect)
		})
	}
}
