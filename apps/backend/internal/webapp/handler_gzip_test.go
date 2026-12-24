package webapp

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebAppGzipCompressesStaticTextAssets(t *testing.T) {
	body := strings.Repeat("console.log('hello');\n", 200)
	handler := NewHandler(fstest.MapFS{
		"index.html":             {Data: []byte(`<html><head></head><body></body></html>`)},
		"assets/index-abc123.js": {Data: []byte(body)},
	})

	req := httptest.NewRequest(http.MethodGet, "/assets/index-abc123.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Code)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	reader, err := gzip.NewReader(bytes.NewReader(resp.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer func() { _ = reader.Close() }()
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if string(decoded) != body {
		t.Fatalf("decoded asset mismatch")
	}
}

func TestWebAppGzipBypassesRangeRequests(t *testing.T) {
	body := strings.Repeat("console.log('hello');\n", 200)
	handler := NewHandler(fstest.MapFS{
		"index.html":             {Data: []byte(`<html><head></head><body></body></html>`)},
		"assets/index-abc123.js": {Data: []byte(body)},
	})
	req := httptest.NewRequest(http.MethodGet, "/assets/index-abc123.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-9")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty for range", got)
	}
	if resp.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", resp.Code)
	}
}

func TestWebAppGzipLeavesShellUncompressedAndNoTransform(t *testing.T) {
	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte(`<html><head><meta name="kandev-boot-capabilities" content="task-summary-v1" /></head><body></body></html>`)},
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("shell Content-Encoding = %q, want empty", got)
	}
	if got := resp.Header().Get("Cache-Control"); got != "no-store, no-transform" {
		t.Fatalf("Cache-Control = %q, want no-store, no-transform", got)
	}
}

func TestWebAppBootPayloadReceivesTaskSummaryCapability(t *testing.T) {
	var options BootPayloadOptions
	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte(`<html><head><meta name="kandev-boot-capabilities" content="task-summary-v1 timeline-v1" /></head><body></body></html>`)},
	}, WithPayloadBuilder(func(_ *http.Request, route RouteClassification, opts BootPayloadOptions) BootPayload {
		options = opts
		return NewBootPayload(route, RuntimeConfig{}, nil)
	}))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/", nil))
	if !options.TaskSummary || !options.Timeline {
		t.Fatal("boot payload options did not negotiate both declared capabilities")
	}
}

func TestWebAppBootPayloadStaysFullWithoutCapability(t *testing.T) {
	var options BootPayloadOptions
	handler := NewHandler(fstest.MapFS{
		"index.html": {Data: []byte(`<html><head></head><body></body></html>`)},
	}, WithPayloadBuilder(func(_ *http.Request, route RouteClassification, opts BootPayloadOptions) BootPayload {
		options = opts
		return NewBootPayload(route, RuntimeConfig{}, nil)
	}))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/", nil))
	if options.TaskSummary || options.Timeline {
		t.Fatal("boot payload negotiated summary without the capability marker")
	}
}
