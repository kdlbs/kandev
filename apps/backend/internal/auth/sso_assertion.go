package auth

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
)

var ErrSSOAssertion = errors.New("sso: invalid login assertion")

const (
	ssoAssertionVersion  = 2
	maxSSOAssertionSize  = 512 << 10
	maxSSOGroups         = 256
	maxSSOGroupSizeBytes = 256
)

// SSOAssertion is the adapter's assertion-v2 directive, not an authorization
// decision. The host derives the composite provider key independently.
type SSOAssertion struct {
	Version       int      `json:"version"`
	AuthProvider  string   `json:"auth_provider"`
	Binding       string   `json:"binding"`
	Issuer        string   `json:"issuer"`
	Subject       string   `json:"subject"`
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	DisplayName   string   `json:"display_name"`
	Groups        []string `json:"groups"`
}

// DecodeSSOAssertion checks the wire contract against the selected callback's
// host-issued binding and approved issuer. Never expose the raw directive on
// error: it contains credential material and identity claims.
func DecodeSSOAssertion(data []byte, providerID, binding, issuer string) (SSOAssertion, error) {
	var assertion SSOAssertion
	if len(data) > maxSSOAssertionSize || json.Unmarshal(data, &assertion) != nil ||
		assertion.Version != ssoAssertionVersion || providerID == "" || assertion.AuthProvider != providerID ||
		binding == "" || subtle.ConstantTimeCompare([]byte(binding), []byte(assertion.Binding)) != 1 ||
		issuer == "" || assertion.Issuer != issuer || assertion.Subject == "" || len(assertion.Groups) > maxSSOGroups {
		return SSOAssertion{}, ErrSSOAssertion
	}
	for _, group := range assertion.Groups {
		if len(group) > maxSSOGroupSizeBytes {
			return SSOAssertion{}, ErrSSOAssertion
		}
	}
	return assertion, nil
}
