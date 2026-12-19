package httpmw

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestEffectiveRequestOriginUsesTrustedForwardedAuthority(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(BindTrustedProxies([]string{"192.0.2.10"}))
	router.GET("/", func(c *gin.Context) {
		origin, ok := EffectiveRequestOrigin(c.Request)
		if !ok || origin != "https://login.example.test:8443" {
			t.Errorf("effective origin = %q, %v", origin, ok)
		}
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "http://backend.local/", nil)
	request.RemoteAddr = "192.0.2.10:443"
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Host", "login.example.test:8443")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name   string
		remote string
		proto  string
		host   string
	}{
		{name: "untrusted host", remote: "198.51.100.8:443", proto: "https", host: "login.example.test"},
		{name: "ambiguous proto", remote: "192.0.2.10:443", proto: "https,http", host: "login.example.test"},
		{name: "ambiguous host", remote: "192.0.2.10:443", proto: "https", host: "login.example.test,evil.test"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.Use(BindTrustedProxies([]string{"192.0.2.10"}))
			router.GET("/", func(c *gin.Context) {
				if _, ok := EffectiveRequestOrigin(c.Request); ok {
					t.Error("ambiguous or untrusted origin was accepted")
				}
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "http://backend.local/", nil)
			request.RemoteAddr = test.remote
			request.Header.Set("X-Forwarded-Proto", test.proto)
			request.Header.Set("X-Forwarded-Host", test.host)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent {
				t.Fatalf("status = %d", response.Code)
			}
		})
	}
}
