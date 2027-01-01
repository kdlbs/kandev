package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	spritesutil "github.com/kandev/kandev/internal/sprites"
)

func TestReadSpriteBackend(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		wantBackend spriteBackend
		wantError   string
		wantMissing bool
	}{
		{name: "root response", status: http.StatusOK, body: `{"name":"fixture","backend":"sprites_2"}`, wantBackend: spriteBackendV2},
		{name: "wrapped response", status: http.StatusOK, body: `{"data":{"name":"fixture","backend":"sprites_1"}}`, wantBackend: spriteBackendV1},
		{name: "missing backend", status: http.StatusOK, body: `{"name":"fixture"}`, wantError: "backend is not reported"},
		{name: "different resource", status: http.StatusOK, body: `{"name":"other","backend":"sprites_1"}`, wantError: "different resource"},
		{name: "different wrapped resource", status: http.StatusOK, body: `{"data":{"name":"other","backend":"sprites_1"}}`, wantError: "different resource"},
		{name: "conflicting resource", status: http.StatusOK, body: `{"name":"fixture","backend":"sprites_1","data":{"name":"fixture","backend":"sprites_2"}}`, wantError: "conflicting backend"},
		{name: "unknown backend", status: http.StatusOK, body: `{"name":"fixture","backend":"sprites_3"}`, wantError: "not supported"},
		{name: "provider error is sanitized", status: http.StatusForbidden, body: `Bearer fixture-secret must not leak`, wantError: "HTTP 403"},
		{name: "missing resource", status: http.StatusNotFound, body: `not found`, wantMissing: true},
		{name: "oversized response", status: http.StatusOK, body: strings.Repeat("x", spritesMetadataLimit+1), wantError: "exceeds"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var invalidRequest string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.Path != "/v1/sprites/fixture" {
					invalidRequest = req.Method + " " + req.URL.Path
				}
				if got := req.Header.Get("Authorization"); got != "Bearer fixture-secret" {
					invalidRequest = "authorization header was not set"
				}
				if got := req.Header.Get("Sprites-Api-Version"); got != spritesAPIVersion {
					invalidRequest = "Sprites-Api-Version header was not set"
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			got, err := readSpriteBackend(context.Background(), "fixture-secret", "fixture", server.URL)
			if invalidRequest != "" {
				t.Fatalf("provider request: %s", invalidRequest)
			}
			if test.wantMissing {
				if !errors.Is(err, spritesutil.ErrSpriteNotFound) {
					t.Fatalf("readSpriteBackend error = %v, want ErrSpriteNotFound", err)
				}
				return
			}
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("readSpriteBackend error = %v, want %q", err, test.wantError)
				}
				if strings.Contains(err.Error(), "fixture-secret") || strings.Contains(err.Error(), "must not leak") {
					t.Fatalf("provider response leaked into error: %v", err)
				}
				return
			}
			if err != nil || got != test.wantBackend {
				t.Fatalf("readSpriteBackend = %q, %v; want %q, nil", got, err, test.wantBackend)
			}
		})
	}
}

func TestResolveSpriteBackendBinding(t *testing.T) {
	for _, test := range []struct {
		name      string
		actual    spriteBackend
		saved     string
		reconnect bool
		wantErr   bool
	}{
		{name: "new resource", actual: spriteBackendV2},
		{name: "legacy metadata without binding", actual: spriteBackendV1, reconnect: true},
		{name: "same retained backend", actual: spriteBackendV2, saved: string(spriteBackendV2), reconnect: true},
		{name: "backend changed", actual: spriteBackendV2, saved: string(spriteBackendV1), reconnect: true, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := resolveSpriteBackendBinding(test.actual, test.saved, test.reconnect)
			if (err != nil) != test.wantErr {
				t.Fatalf("resolveSpriteBackendBinding error = %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}
