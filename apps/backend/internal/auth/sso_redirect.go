package auth

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/common/httpmw"
)

var ErrSSORedirect = errors.New("sso: invalid authorization redirect")

// ValidateSSOAuthorizeURL accepts redirects only to the pinned HTTPS endpoint,
// with its fixed query and the host-issued state and callback URI preserved.
func ValidateSSOAuthorizeURL(location, endpoint, state, callback string) error {
	target, targetOrigin, err := ssoAuthorizationURL(location)
	if err != nil {
		return err
	}
	approved, approvedOrigin, err := ssoAuthorizationURL(endpoint)
	if err != nil || targetOrigin != approvedOrigin || target.EscapedPath() != approved.EscapedPath() {
		return ErrSSORedirect
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil || state == "" || callback == "" ||
		!slices.Equal(query["state"], []string{state}) ||
		!slices.Equal(query["redirect_uri"], []string{callback}) ||
		(query.Has("response_mode") && !slices.Equal(query["response_mode"], []string{"query"})) {
		return ErrSSORedirect
	}
	fixed, err := url.ParseQuery(approved.RawQuery)
	if err != nil {
		return ErrSSORedirect
	}
	for name, values := range fixed {
		if !slices.Equal(query[name], values) {
			return ErrSSORedirect
		}
	}
	return nil
}

func ssoAuthorizationURL(raw string) (*url.URL, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || strings.Contains(raw, "#") {
		return nil, "", ErrSSORedirect
	}
	origin, err := httpmw.HTTPSOrigin(u.Scheme + "://" + u.Host)
	if err != nil {
		return nil, "", ErrSSORedirect
	}
	return u, origin, nil
}
