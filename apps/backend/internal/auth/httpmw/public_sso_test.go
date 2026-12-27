package httpmw

import (
	"net/http"
	"testing"
)

func TestPublicSSORoutesAreExactAndReadOnly(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodGet, "/api/v1/sso/binding/start", true},
		{http.MethodGet, "/api/v1/sso/binding/callback", true},
		{http.MethodPost, "/api/v1/sso/binding/start", false},
		{http.MethodPost, "/api/v1/sso/binding/connect", false},
		{http.MethodGet, "/api/v1/sso/binding/connect", false},
		{http.MethodGet, "/api/v1/sso//callback", false},
		{http.MethodGet, "/api/v1/sso/binding/callback/extra", false},
	}
	for _, test := range cases {
		if got := isPublicPath(test.method, test.path); got != test.want {
			t.Errorf("isPublicPath(%q, %q) = %v, want %v", test.method, test.path, got, test.want)
		}
	}
}
