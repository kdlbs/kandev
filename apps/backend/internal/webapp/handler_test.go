package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// @covers AC-PLATFORM-I18N-001.15
func TestRussianMissingIndexUsesRequestLanguage(t *testing.T) {
	t.Parallel()
	handler := NewHandler(fstest.MapFS{})
	for _, tc := range []struct{ header, want string }{
		{"ru-RU", "Веб-приложение Kandev недоступно."},
		{"en", "The Kandev web app is unavailable."},
		{"unknown", "The Kandev web app is unavailable."},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", tc.header)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusServiceUnavailable || strings.TrimSpace(resp.Body.String()) != tc.want {
			t.Errorf("Accept-Language %q: got %d %q, want 503 %q", tc.header, resp.Code, resp.Body, tc.want)
		}
	}
}

func TestHandlerServesStaticAssetBeforeRouteClassification(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html":             {Data: []byte("<html><head></head><body></body></html>")},
		"fonts/seti/seti.woff":   {Data: []byte("font")},
		"assets/index-abc123.js": {Data: []byte("console.log('ok')")},
	})

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/fonts/seti/seti.woff", nil)
	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := strings.TrimSpace(resp.Body.String()); got != "font" {
		t.Fatalf("body = %q, want font", got)
	}
}

func TestHandlerServesWebManifestWithManifestContentType(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html":           {Data: []byte("<html><head></head><body></body></html>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"Kandev"}`)},
	})

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Content-Type"); got != "application/manifest+json" {
		t.Fatalf("Content-Type = %q, want application/manifest+json", got)
	}
}

func TestHandlerInjectsBootPayloadForSPARoutes(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body><div id=\"root\"></div></body></html>")},
	})

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/t/task-1", nil)
	handler.ServeHTTP(resp, req)

	body := resp.Body.String()
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", resp.Code, http.StatusOK, body)
	}
	if !strings.Contains(body, bootPayloadGlobal) {
		t.Fatalf("body missing boot payload: %s", body)
	}
	if !strings.Contains(body, `"taskId":"task-1"`) {
		t.Fatalf("body missing task route params: %s", body)
	}
	if got := resp.Header().Get("Cache-Control"); got != "no-store, no-transform" {
		t.Fatalf("Cache-Control = %q, want no-store, no-transform", got)
	}
}

func TestHandlerReturnsNotFoundForAPIMiss(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body></body></html>")},
	})

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusNotFound)
	}
}

func TestHandlerServesServiceWorkerWithRevalidationHeaders(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body></body></html>")},
		"sw.js":      {Data: []byte("self.skipWaiting()")},
	})

	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/sw.js", nil))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	if got := resp.Header().Get("Service-Worker-Allowed"); got != "/" {
		t.Fatalf("Service-Worker-Allowed = %q, want /", got)
	}
	if got := resp.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("Content-Type = %q, want text/javascript", got)
	}
}

func TestHandlerRevalidatesManifestButKeepsAssetsImmutable(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html":             {Data: []byte("<html><head></head><body></body></html>")},
		"manifest.webmanifest":   {Data: []byte(`{"name":"Kandev"}`)},
		"assets/index-abc123.js": {Data: []byte("1")},
	})

	for path, want := range map[string]string{
		"/manifest.webmanifest":   "no-cache",
		"/assets/index-abc123.js": "public, max-age=31536000, immutable",
	} {
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		if got := resp.Header().Get("Cache-Control"); got != want {
			t.Fatalf("%s Cache-Control = %q, want %q", path, got, want)
		}
	}
}

func TestHandlerDoesNotFallBackToSPAShellForMissingServiceWorker(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body></body></html>")},
	})

	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/sw.js", nil))

	if resp.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d (a worker URL must never answer with the HTML shell)", resp.Code, http.StatusNotFound)
	}
}
