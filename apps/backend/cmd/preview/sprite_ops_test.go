package main

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestPreviewUploadReplacesArchiveOnlyAfterAllPartsArrive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Linux shell semantics")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "bundle.tar.gz")
	upload := filepath.Join(dir, "upload")
	require.NoError(t, os.Mkdir(upload, 0o700))
	require.NoError(t, os.WriteFile(archive, []byte("previous archive"), 0o600))
	bundle := "\x00preview data\x00"
	assemble := func() error {
		cmd := exec.CommandContext(t.Context(), "sh", "-c", spriteBundleAssembleScript, "assemble", upload, strconv.Itoa(len(bundle)), archive)
		return cmd.Run()
	}
	require.NoError(t, os.WriteFile(filepath.Join(upload, "part-00000000"), []byte(bundle[:3]), 0o600))
	require.Error(t, assemble())
	previous, err := os.ReadFile(archive)
	require.NoError(t, err)
	require.Equal(t, "previous archive", string(previous))
	require.NoError(t, os.WriteFile(filepath.Join(upload, "part-00000001"), []byte(bundle[3:]), 0o600))
	require.NoError(t, assemble())
	current, err := os.ReadFile(archive)
	require.NoError(t, err)
	require.Equal(t, bundle, string(current))
}

func TestPreviewUploadUsesBoundedParts(t *testing.T) {
	bundle := strings.Repeat("a", spriteBundlePartSize) + "remainder"
	var names []string
	var sizes []int
	err := uploadSpriteBundleParts(t.Context(), strings.NewReader(bundle), "/tmp/bundle", func(_ context.Context, name string, payload []byte, _ fs.FileMode) error {
		names = append(names, name)
		sizes = append(sizes, len(payload))
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"/tmp/bundle/part-00000000", "/tmp/bundle/part-00000001"}, names)
	require.Equal(t, []int{spriteBundlePartSize, len("remainder")}, sizes)
}

type testNetworkError struct {
	temporary bool
}

func (e testNetworkError) Error() string   { return "test network error" }
func (e testNetworkError) Timeout() bool   { return false }
func (e testNetworkError) Temporary() bool { return e.temporary }

func TestIsTransientSpriteErrorClassifiesTemporaryNetworkErrors(t *testing.T) {
	if !isTransientSpriteError(fmt.Errorf("lookup: %w", testNetworkError{temporary: true})) {
		t.Fatal("temporary network error should be retryable")
	}
	if isTransientSpriteError(testNetworkError{}) {
		t.Fatal("permanent network error should not be retryable")
	}
}

func TestGetOrCreateSpriteRetriesTransientGet(t *testing.T) {
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		if getCalls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"name":"kandev-pr-2115","status":"created"}`))
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	sprite, err := getOrCreateSprite(t.Context(), client, "kandev-pr-2115")
	if err != nil {
		t.Fatalf("getOrCreateSprite() error = %v", err)
	}
	if sprite.Name() != "kandev-pr-2115" {
		t.Errorf("sprite.Name() = %q", sprite.Name())
	}
	if getCalls != 2 {
		t.Errorf("get calls = %d, want 2", getCalls)
	}
}

func TestGetOrCreateSpriteRetriesBeyondThreeTransientErrors(t *testing.T) {
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		if getCalls <= 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"name":"kandev-pr-3895","status":"created"}`))
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	sprite, err := getOrCreateSprite(t.Context(), client, "kandev-pr-3895")
	if err != nil {
		t.Fatalf("getOrCreateSprite() error after transient outage = %v", err)
	}
	if sprite.Name() != "kandev-pr-3895" {
		t.Errorf("sprite.Name() = %q", sprite.Name())
	}
	if getCalls != 4 {
		t.Errorf("get calls = %d, want 4 after three transient failures", getCalls)
	}
}

func TestGetOrCreateSpriteReconcilesTransientCreateFailure(t *testing.T) {
	getCalls := 0
	createCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			getCalls++
			if getCalls == 1 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"name":"kandev-pr-2115","status":"created"}`))
		case http.MethodPost:
			createCalls++
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected %s request", r.Method)
		}
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	sprite, err := getOrCreateSprite(t.Context(), client, "kandev-pr-2115")
	if err != nil {
		t.Fatalf("getOrCreateSprite() error = %v", err)
	}
	if sprite.Name() != "kandev-pr-2115" {
		t.Errorf("sprite.Name() = %q", sprite.Name())
	}
	if createCalls != 1 {
		t.Errorf("create calls = %d, want 1", createCalls)
	}
	if getCalls != 2 {
		t.Errorf("get calls = %d, want 2", getCalls)
	}
}

func TestGetOrCreateSpriteDoesNotRetryPermanentErrors(t *testing.T) {
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	_, err := getOrCreateSprite(t.Context(), client, "kandev-pr-2115")
	if err == nil {
		t.Fatal("getOrCreateSprite() error = nil, want permanent error")
	}
	if getCalls != 1 {
		t.Errorf("get calls = %d, want 1", getCalls)
	}
}

func TestGetOrCreateSpriteReturnsFinalTransientErrorAfterRetryBudget(t *testing.T) {
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	_, err := getOrCreateSprite(t.Context(), client, "kandev-pr-2115")
	if err == nil {
		t.Fatal("getOrCreateSprite() error = nil, want transient error")
	}
	if !strings.Contains(err.Error(), "get sprite") {
		t.Errorf("getOrCreateSprite() error = %v, want get sprite error", err)
	}
	if getCalls != spriteControlRetries {
		t.Errorf("get calls = %d, want %d", getCalls, spriteControlRetries)
	}
}

func TestSpriteRetryDelayCapsRetryAfter(t *testing.T) {
	err := &sprites.APIError{
		StatusCode:        http.StatusServiceUnavailable,
		RetryAfterSeconds: int(spriteRetryMaxDelay/time.Second) + 1,
	}

	if got := spriteRetryDelay(1, err); got != spriteRetryMaxDelay {
		t.Fatalf("spriteRetryDelay() = %v, want cap %v", got, spriteRetryMaxDelay)
	}
}

func TestEnablePublicURLRetriesTransientUpdate(t *testing.T) {
	updateCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			updateCalls++
			if updateCalls == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			_, _ = w.Write([]byte(`{"name":"kandev-pr-2115","url":"https://preview.example"}`))
		default:
			t.Errorf("unexpected %s %s request", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	got, err := enablePublicURL(t.Context(), client, "kandev-pr-2115")
	if err != nil {
		t.Fatalf("enablePublicURL() error = %v", err)
	}
	if got != "https://preview.example" {
		t.Fatalf("enablePublicURL() = %q, want preview URL", got)
	}
	if updateCalls != 2 {
		t.Fatalf("URL settings update calls = %d, want 2", updateCalls)
	}
}

func TestEnablePublicURLReturnsErrorAfterRetryBudget(t *testing.T) {
	updateCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			updateCalls++
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected %s %s request", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	_, err := enablePublicURL(t.Context(), client, "kandev-pr-2115")
	if err == nil {
		t.Fatal("enablePublicURL() error = nil, want transient error after budget exhausted")
	}
	if updateCalls != spriteControlRetries {
		t.Fatalf("URL settings update calls = %d, want %d", updateCalls, spriteControlRetries)
	}
}

func TestEnablePublicURLRetriesTransientSpriteLookup(t *testing.T) {
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			getCalls++
			if getCalls == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"name":"kandev-pr-2115","url":"https://preview.example"}`))
		default:
			t.Errorf("unexpected %s %s request", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	got, err := enablePublicURL(t.Context(), client, "kandev-pr-2115")
	if err != nil {
		t.Fatalf("enablePublicURL() error = %v", err)
	}
	if got != "https://preview.example" {
		t.Fatalf("enablePublicURL() = %q, want preview URL", got)
	}
	if getCalls != 2 {
		t.Fatalf("sprite GET calls = %d, want 2", getCalls)
	}
}

func TestEnablePublicURLDoesNotRetryPermanentUpdateError(t *testing.T) {
	updateCalls := 0
	getCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			updateCalls++
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sprites/kandev-pr-2115":
			getCalls++
			_, _ = w.Write([]byte(`{"name":"kandev-pr-2115","url":"https://preview.example"}`))
		default:
			t.Errorf("unexpected %s %s request", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	_, err := enablePublicURL(t.Context(), client, "kandev-pr-2115")
	if err == nil {
		t.Fatal("enablePublicURL() error = nil, want unauthorized error")
	}
	if updateCalls != 1 {
		t.Fatalf("URL settings update calls = %d, want 1", updateCalls)
	}
	if getCalls != 0 {
		t.Fatalf("sprite GET calls = %d, want 0 after update failure", getCalls)
	}
}

func TestBuildExtractScript(t *testing.T) {
	const previewOrigin = "https://kandev-pr-1-bwo7.sprites.app"
	script := buildExtractScript(12345, previewOrigin)

	if !strings.Contains(script, "--backend-port 12345") {
		t.Errorf("expected --backend-port 12345 in script, got:\n%s", script)
	}
	if !strings.Contains(script, "rm -rf /data") {
		t.Errorf("expected rm -rf /data in script")
	}
	if !strings.Contains(script, "KANDEV_MOCK_AGENT=true") {
		t.Errorf("expected KANDEV_MOCK_AGENT=true in script")
	}
	if strings.Contains(script, "KANDEV_MOCK_AGENT=only") {
		t.Errorf("preview must retain the built-in agent catalogue")
	}
	if !strings.Contains(script, "KANDEV_WEB_DIST_DIR=/app/apps/web/dist") {
		t.Errorf("expected KANDEV_WEB_DIST_DIR to point at packaged Vite dist")
	}
	if !strings.Contains(script, "KANDEV_WEB_TITLE_PREFIX=Preview") {
		t.Errorf("expected preview title prefix in script")
	}
	if !strings.Contains(script, `KANDEV_PREVIEW_PUBLIC_ORIGIN="$preview_origin"`) {
		t.Errorf("expected the preview public origin export in script")
	}
	if !strings.Contains(script, `preview_origin="`+previewOrigin+`"`) {
		t.Errorf("expected the start script to bake in the preview origin")
	}
	if !strings.Contains(script, "ln -sf /app/apps/backend/bin/kandev      /usr/local/bin/kandev") {
		t.Errorf("expected native kandev symlink in script")
	}
	if !strings.Contains(script, "exec kandev start") {
		t.Errorf("expected script to launch through kandev start")
	}
	if !strings.Contains(script, "--headless") {
		t.Errorf("expected headless CLI launch")
	}
	if strings.Contains(script, "nohup node") {
		t.Errorf("script should not start web outside the CLI supervisor")
	}
	if strings.Contains(script, ".next") {
		t.Errorf("script should not refer to Next.js build output")
	}
	if strings.Contains(script, "/app/apps/backend/bin/kandev >") {
		t.Errorf("script should not launch the backend binary directly")
	}
}

// TestKandevReadyURLPollsReadyNotHealth is the regression test for Review
// round 3 finding R3-1: waitForKandev used to poll /health, which this
// branch redefined as an unconditional-200 liveness probe served by the
// bootstrap handler the instant the socket binds. That made preview-env CI
// (.github/workflows/preview-env.yml) declare the deploy ready — and post
// the PR comment with the URL — while every non-/health path, including the
// whole app, was still returning the bootstrap handler's 503 "starting".
//
// Expected pre-fix failure: kandevReadyURL did not exist (waitForKandev
// built the URL inline as ".../health"), so this fails to compile against
// the pre-fix code, and once inlined the URL would end in /health, not
// /ready.
func TestKandevReadyURLPollsReadyNotHealth(t *testing.T) {
	got := kandevReadyURL(4173)
	want := "http://localhost:4173/ready"
	if got != want {
		t.Fatalf("kandevReadyURL(4173) = %q, want %q", got, want)
	}
	if strings.Contains(got, "/health") {
		t.Fatalf("kandevReadyURL must not poll /health — the bootstrap handler answers "+
			"200 there before the real router exists, so preview-env would declare "+
			"success while every other path still 503s: %q", got)
	}
}
