package auth

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSOAssertionV2RequiresProviderBindingAndIssuerPin(t *testing.T) {
	const (
		provider = "oidc"
		binding  = "callback-private-binding"
		issuer   = "https://idp.example.test/application/kandev/"
	)
	base := SSOAssertion{
		Version: 2, AuthProvider: provider, Binding: binding, Issuer: issuer,
		Subject: "account-subject", Email: "user@example.test", EmailVerified: true,
		Groups: []string{"kandev-users"},
	}
	marshal := func(value SSOAssertion) []byte {
		t.Helper()
		raw, err := json.Marshal(value)
		require.NoError(t, err)
		return raw
	}
	got, err := DecodeSSOAssertion(marshal(base), provider, binding, issuer)
	require.NoError(t, err)
	require.Equal(t, base.Subject, got.Subject)
	require.Equal(t, base.Groups, got.Groups)

	for _, tc := range []struct {
		name   string
		modify func(*SSOAssertion)
	}{
		{"legacy", func(a *SSOAssertion) { a.Version = 1 }},
		{"cross_provider", func(a *SSOAssertion) { a.AuthProvider = "other" }},
		{"different_binding", func(a *SSOAssertion) { a.Binding = "mismatched" }},
		{"unapproved_issuer", func(a *SSOAssertion) { a.Issuer = strings.TrimSuffix(issuer, "/") }},
		{"empty_subject", func(a *SSOAssertion) { a.Subject = "" }},
		{"too_many_groups", func(a *SSOAssertion) { a.Groups = make([]string, 257) }},
		{"group_byte_limit", func(a *SSOAssertion) { a.Groups = []string{strings.Repeat("é", 129)} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertion := base
			tc.modify(&assertion)
			_, err := DecodeSSOAssertion(marshal(assertion), provider, binding, issuer)
			require.ErrorIs(t, err, ErrSSOAssertion)
		})
	}
}
