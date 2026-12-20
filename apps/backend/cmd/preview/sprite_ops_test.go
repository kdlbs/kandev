package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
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

func TestPreviewUploadStagesPrivateArchiveOnlyAfterAllPartsArrive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Linux shell semantics")
	}
	dir := t.TempDir()
	liveArchive := filepath.Join(dir, "bundle.tar.gz")
	pendingArchive := filepath.Join(dir, "bundle.tar.gz.pending")
	upload := filepath.Join(dir, "upload")
	require.NoError(t, os.Mkdir(upload, 0o700))
	require.NoError(t, os.WriteFile(liveArchive, []byte("previous archive"), 0o600))
	bundle := "\x00preview data\x00"
	assemble := func() error {
		cmd := exec.CommandContext(t.Context(), "sh", "-c", spriteBundleAssembleScript, "assemble", upload, strconv.Itoa(len(bundle)), pendingArchive)
		return cmd.Run()
	}
	require.NoError(t, os.WriteFile(filepath.Join(upload, "part-00000000"), []byte(bundle[:3]), 0o600))
	require.Error(t, assemble())
	previous, err := os.ReadFile(liveArchive)
	require.NoError(t, err)
	require.Equal(t, "previous archive", string(previous))
	_, err = os.Lstat(pendingArchive)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, os.WriteFile(filepath.Join(upload, "part-00000001"), []byte(bundle[3:]), 0o600))
	require.NoError(t, assemble())
	current, err := os.ReadFile(pendingArchive)
	require.NoError(t, err)
	require.Equal(t, bundle, string(current))
	archiveInfo, err := os.Stat(pendingArchive)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), archiveInfo.Mode().Perm(), "pending archive must remain private before promotion")
	previous, err = os.ReadFile(liveArchive)
	require.NoError(t, err)
	require.Equal(t, "previous archive", string(previous), "assembly must leave the live archive unchanged")
}

// AC-PLATFORM-PREVIEW-SPRITES-001.1: inaccessible filesystem API parts are
// repaired before the command user assembles the archive.
func TestPreviewUploadRestoresInaccessiblePartOwnership(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux permissions and setpriv")
	}

	dir, err := os.MkdirTemp(os.TempDir(), "preview-upload-permissions-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	if os.Geteuid() == 0 {
		uid, gid = 65534, 65534
	}
	require.NoError(t, os.Chown(dir, int(uid), int(gid)))
	require.NoError(t, os.Chmod(dir, 0o755))

	staging := filepath.Join(dir, "staging")
	require.NoError(t, os.Mkdir(staging, 0o700))
	require.NoError(t, os.Chown(staging, int(uid), int(gid)))
	part := filepath.Join(staging, "part-00000000")
	bundle := "private preview bundle"
	require.NoError(t, os.WriteFile(part, []byte(bundle), 0o600))
	require.NoError(t, os.Chown(part, int(uid), int(gid)))
	require.NoError(t, os.Chmod(part, 0))

	liveArchive := filepath.Join(dir, "bundle.tar.gz")
	pendingArchive := filepath.Join(dir, "bundle.tar.gz.pending")
	require.NoError(t, os.WriteFile(liveArchive, []byte("previous archive"), 0o600))
	require.NoError(t, os.Chown(liveArchive, int(uid), int(gid)))
	binDir := filepath.Join(dir, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	owner := fmt.Sprintf("%d:%d", uid, gid)
	calls := filepath.Join(dir, "sudo-calls")
	sudo := fmt.Sprintf(`#!/bin/sh
set -eu
[ "$#" -eq 6 ]
[ "$1" = "-n" ]
[ "$2" = "chown" ]
[ "$3" = "--no-dereference" ]
[ "$4" = %q ]
[ "$5" = "--" ]
[ "$6" = %q ]
printf 'chown %%s %%s\n' "$4" "$6" >> %q
chmod u+r -- "$6"
`, owner, part, calls)
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "sudo"), []byte(sudo), 0o755))

	args := []string{"-c", spriteBundleAssembleScript, "assemble", staging, strconv.Itoa(len(bundle)), pendingArchive}
	cmd := exec.Command("sh", args...)
	if os.Geteuid() == 0 {
		setpriv, err := exec.LookPath("setpriv")
		require.NoError(t, err)
		setprivArgs := append([]string{"--reuid", strconv.FormatUint(uint64(uid), 10), "--regid", strconv.FormatUint(uint64(gid), 10), "--clear-groups", "--", "sh"}, args...)
		cmd = exec.Command(setpriv, setprivArgs...)
	}
	cmd.Env = append(os.Environ(), "PATH="+binDir+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("assemble with inaccessible part: %v: %s", err, output)
	}

	assembled, err := os.ReadFile(pendingArchive)
	require.NoError(t, err)
	require.Equal(t, bundle, string(assembled))
	previous, err := os.ReadFile(liveArchive)
	require.NoError(t, err)
	require.Equal(t, "previous archive", string(previous))
	callOutput, err := os.ReadFile(calls)
	require.NoError(t, err)
	require.Equal(t, "chown "+owner+" "+part+"\n", string(callOutput))
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: an untrusted link cannot replace the
// previously complete archive.
func TestPreviewUploadRejectsLinkedParts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Linux shell semantics")
	}

	dir := t.TempDir()
	staging := filepath.Join(dir, "staging")
	require.NoError(t, os.Mkdir(staging, 0o700))
	liveArchive := filepath.Join(dir, "bundle.tar.gz")
	pendingArchive := filepath.Join(dir, "bundle.tar.gz.pending")
	require.NoError(t, os.WriteFile(liveArchive, []byte("previous archive"), 0o600))
	bundle := "linked preview bundle"
	target := filepath.Join(dir, "outside-part")
	require.NoError(t, os.WriteFile(target, []byte(bundle), 0o600))
	require.NoError(t, os.Symlink(target, filepath.Join(staging, "part-00000000")))

	cmd := exec.CommandContext(t.Context(), "sh", "-c", spriteBundleAssembleScript, "assemble", staging, strconv.Itoa(len(bundle)), pendingArchive)
	if output, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("assemble linked part succeeded, want failure: %s", output)
	}
	previous, err := os.ReadFile(liveArchive)
	require.NoError(t, err)
	require.Equal(t, "previous archive", string(previous))
	_, err = os.Lstat(pendingArchive)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestWithSpriteUploadStagingCleansOwnedDirectoryAfterFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux permissions")
	}
	dir, err := os.MkdirTemp(os.TempDir(), "preview-upload-staging-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	if os.Geteuid() == 0 {
		uid, gid = 65534, 65534
	}
	require.NoError(t, os.Chown(dir, int(uid), int(gid)))
	require.NoError(t, os.Chmod(dir, 0o755))
	staging := filepath.Join(dir, "bundle.upload")
	var calls []string
	uploadFailure := errors.New("transfer interrupted")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err = withSpriteUploadStaging(
		ctx, staging,
		func(_ context.Context, path string, mode fs.FileMode) error {
			calls = append(calls, "create")
			if mode.Perm() != 0o700 {
				return fmt.Errorf("staging mode = %04o, want 0700", mode.Perm())
			}
			if err := os.Mkdir(path, mode.Perm()); err != nil {
				return err
			}
			return os.Chown(path, int(uid), int(gid))
		},
		func(_ context.Context, path string) error {
			calls = append(calls, "upload")
			part := filepath.Join(path, "part-00000000")
			if err := os.WriteFile(part, []byte("part"), 0o600); err != nil {
				return err
			}
			if os.Geteuid() == 0 {
				owner, err := exec.Command("stat", "-c", "%u", part).Output()
				if err != nil || strings.TrimSpace(string(owner)) != "0" {
					return fmt.Errorf("upload part owner = %q, err = %v", owner, err)
				}
			}
			cancel()
			return uploadFailure
		},
		func(ctx context.Context, path string) error {
			calls = append(calls, "cleanup")
			if ctx.Err() != nil {
				return fmt.Errorf("cleanup context canceled: %w", ctx.Err())
			}
			if _, ok := ctx.Deadline(); !ok {
				return errors.New("cleanup context has no deadline")
			}
			if os.Geteuid() == 0 {
				setpriv, err := exec.LookPath("setpriv")
				if err != nil {
					return err
				}
				args := []string{"--reuid", strconv.FormatUint(uint64(uid), 10), "--regid", strconv.FormatUint(uint64(gid), 10), "--clear-groups", "--", "rm", "-rf", "--", path}
				return exec.CommandContext(ctx, setpriv, args...).Run()
			}
			return os.RemoveAll(path)
		},
	)
	if !errors.Is(err, uploadFailure) {
		t.Fatalf("withSpriteUploadStaging() error = %v, want %v", err, uploadFailure)
	}
	require.Equal(t, []string{"create", "upload", "cleanup"}, calls)
	_, err = os.Lstat(staging)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestWithSpriteUploadStagingDoesNotCleanWhenCreateFails(t *testing.T) {
	staging := filepath.Join(t.TempDir(), "existing")
	require.NoError(t, os.Mkdir(staging, 0o700))
	sentinel := filepath.Join(staging, "keep")
	require.NoError(t, os.WriteFile(sentinel, []byte("existing staging"), 0o600))
	var uploadCalls, cleanupCalls int
	err := withSpriteUploadStaging(
		t.Context(), staging,
		func(context.Context, string, fs.FileMode) error { return os.ErrExist },
		func(context.Context, string) error { uploadCalls++; return nil },
		func(context.Context, string) error { cleanupCalls++; return os.RemoveAll(staging) },
	)
	require.ErrorContains(t, err, "create preview upload staging")
	require.Zero(t, uploadCalls)
	require.Zero(t, cleanupCalls)
	contents, err := os.ReadFile(sentinel)
	require.NoError(t, err)
	require.Equal(t, "existing staging", string(contents))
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
	if !strings.Contains(script, `rm -rf -- "$data_dir"`) {
		t.Errorf("expected the preview data directory to be reset")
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
	if !strings.Contains(script, `replace_link "$live_binary_dir/kandev" "$system_bin_dir/kandev"`) {
		t.Errorf("expected the native kandev link to be created explicitly")
	}
	if !strings.Contains(script, `--strip-components=1 -C "$stage_dir" app/`) {
		t.Errorf("expected extraction to be limited to the staged app subtree")
	}
	if strings.Contains(script, "tar -xzf /tmp/kandev-preview.tar.gz -C /") {
		t.Errorf("archive must not be extracted into the system root")
	}
	if !strings.Contains(script, `sudo -n chown --no-dereference "$uid:$gid" -- "$log_file"`) {
		t.Errorf("expected log ownership repair to avoid following links")
	}
	if strings.Contains(script, "sudo -n tar") || strings.Contains(script, "sudo -n bash") {
		t.Errorf("archive extraction and startup configuration must stay unprivileged")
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

// AC-PLATFORM-PREVIEW-SPRITES-001.1: both ownership models install two
// revisions while the service files remain owned by the command user.
func TestPreviewSpriteDeployment(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	for _, protected := range []bool{false, true} {
		name := "sprite-1-writable-system-paths"
		if protected {
			name = "sprite-2-protected-system-paths"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newPreviewExtractFixture(t, protected)
			for _, revision := range []string{"revision-one", "revision-two"} {
				fixture.writeBundle(t, revision)
				output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
				if err != nil {
					t.Fatalf("install %s: %v: %s", revision, err, output)
				}
				fixture.assertRevisionInstalled(t, revision)
				if revision == "revision-one" {
					oldData := filepath.Join(fixture.root, "data/old.db")
					require.NoError(t, os.WriteFile(oldData, []byte("old preview data"), 0o600))
					require.NoError(t, os.Chown(oldData, int(fixture.uid), int(fixture.gid)))
				}
			}
		})
	}
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: setup denial reports the failed stage,
// leaves no startup files, and permits a fresh attempt.
func TestPreviewSpriteDeploymentSetupFailureCanRetry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, true)
	sudoPath := filepath.Join(fixture.root, "bin/sudo")
	deniedSudo := "#!/bin/sh\nprintf 'permission denied\\n' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(sudoPath, []byte(deniedSudo), 0o755))
	fixture.writeBundle(t, "retry-revision")

	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	require.Error(t, err)
	require.Contains(t, output, "prepare application directory")
	for _, missing := range []string{
		"app",
		"app/start-kandev.sh",
		"data",
		"var/log/kandev.log",
	} {
		_, err := os.Lstat(filepath.Join(fixture.root, missing))
		require.ErrorIs(t, err, os.ErrNotExist)
	}
	linkTarget, err := os.Readlink(filepath.Join(fixture.root, "usr/local/bin/kandev"))
	require.NoError(t, err)
	require.Equal(t, fixture.outsideBin, linkTarget)

	require.NoError(t, os.WriteFile(sudoPath, []byte(fixtureSudoShim(true)), 0o755))
	output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("retry after setup denial: %v: %s", err, output)
	}
	fixture.assertRevisionInstalled(t, "retry-revision")
}

func TestBuildExtractScriptRejectsApplicationSymlinks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, false)
	outsideApp := filepath.Join(fixture.root, "outside-app")
	require.NoError(t, os.Mkdir(outsideApp, 0o755))
	marker := filepath.Join(outsideApp, "keep")
	require.NoError(t, os.WriteFile(marker, []byte("outside app"), 0o600))
	require.NoError(t, os.Symlink(outsideApp, filepath.Join(fixture.root, "app")))
	fixture.writeBundle(t, "must-not-extract")

	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	require.Error(t, err)
	require.Contains(t, output, "prepare application directory")
	contents, err := os.ReadFile(marker)
	require.NoError(t, err)
	require.Equal(t, "outside app", string(contents))
	_, err = os.Lstat(filepath.Join(outsideApp, "apps"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

type previewExtractFixture struct {
	root           string
	bundlePath     string
	liveBundlePath string
	sudoLog        string
	outsideBin     string
	uid            uint32
	gid            uint32
	protected      bool
}

func newPreviewExtractFixture(t *testing.T, protected bool) previewExtractFixture {
	t.Helper()
	root, err := os.MkdirTemp(os.TempDir(), "preview-extract-")
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, dir := range []string{
			root,
			filepath.Join(root, "usr"),
			filepath.Join(root, "usr/local"),
			filepath.Join(root, "usr/local/bin"),
			filepath.Join(root, "var"),
			filepath.Join(root, "var/log"),
		} {
			if _, err := os.Lstat(dir); err == nil {
				if err := os.Chmod(dir, 0o755); err != nil {
					t.Errorf("restore fixture permissions for cleanup at %s: %v", dir, err)
				}
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove preview fixture %s: %v", root, err)
		}
	})
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	if os.Geteuid() == 0 {
		uid, gid = 65534, 65534
	}
	require.NoError(t, os.Chown(root, int(uid), int(gid)))
	require.NoError(t, os.Chmod(root, 0o755))
	tmpDir := filepath.Join(root, "tmp")
	require.NoError(t, os.Mkdir(tmpDir, 0o755))
	require.NoError(t, os.Chown(tmpDir, int(uid), int(gid)))
	require.NoError(t, os.Chmod(tmpDir, 0o755))
	systemBin := filepath.Join(root, "usr/local/bin")
	logDir := filepath.Join(root, "var/log")
	require.NoError(t, os.MkdirAll(systemBin, 0o755))
	require.NoError(t, os.MkdirAll(logDir, 0o755))
	outsideDir := filepath.Join(root, "outside-bin")
	require.NoError(t, os.Mkdir(outsideDir, 0o755))
	outsideBin := filepath.Join(outsideDir, "kandev")
	require.NoError(t, os.WriteFile(outsideBin, []byte("outside binary"), 0o600))
	require.NoError(t, os.Chown(outsideBin, int(uid), int(gid)))
	require.NoError(t, os.Symlink(outsideBin, filepath.Join(systemBin, "kandev")))
	for _, dir := range []string{filepath.Join(root, "usr"), filepath.Join(root, "usr/local"), systemBin, filepath.Join(root, "var"), logDir} {
		require.NoError(t, os.Chown(dir, int(uid), int(gid)))
		mode := fs.FileMode(0o755)
		if protected {
			mode = 0o555
		}
		require.NoError(t, os.Chmod(dir, mode))
	}
	binDir := filepath.Join(root, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	sudoLog := filepath.Join(root, "sudo-calls")
	require.NoError(t, os.WriteFile(sudoLog, nil, 0o666))
	require.NoError(t, os.Chmod(sudoLog, 0o666))
	sudo := fixtureSudoShim(protected)
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "sudo"), []byte(sudo), 0o755))
	if protected {
		require.NoError(t, os.Chmod(root, 0o555))
	}
	return previewExtractFixture{
		root: root, bundlePath: filepath.Join(tmpDir, "kandev-preview.pending"),
		liveBundlePath: filepath.Join(tmpDir, "kandev-preview.tar.gz"),
		sudoLog:        sudoLog, outsideBin: outsideBin, uid: uid, gid: gid, protected: protected,
	}
}

func fixtureSudoShim(protected bool) string {
	if !protected {
		return `#!/bin/sh
printf 'unexpected sudo call: %s\n' "$*" >&2
exit 90
`
	}
	//nolint:dupword // shell branches contain repeated fi tokens.
	return `#!/bin/sh
set -eu
[ "$1" = "-n" ] || exit 91
shift
command=$1
shift
printf '%s %s\n' "$command" "$*" >> "$PREVIEW_SUDO_LOG"
target=
for arg do target=$arg; done
parent=$(dirname "$target")
parent_mode=$(stat -c %a "$parent")
chmod u+w "$parent"
if [ "$command" = "rm" ] && [ -d "$target" ] && [ ! -L "$target" ]; then
  chmod -R u+rwX "$target"
fi
if "$command" "$@"; then status=0; else status=$?; fi
chmod "$parent_mode" "$parent"
if [ "$command" = "mkdir" ]; then
  case "$target" in
    "$PREVIEW_FIXTURE_ROOT/usr"|"$PREVIEW_FIXTURE_ROOT/usr/local"|"$PREVIEW_FIXTURE_ROOT/usr/local/bin"|"$PREVIEW_FIXTURE_ROOT/var"|"$PREVIEW_FIXTURE_ROOT/var/log") chmod 0555 "$target" ;;
  esac
fi
if [ "$command" = "chown" ]; then
  if [ -d "$target" ]; then chmod u+rwx "$target"; else chmod u+rw "$target"; fi
fi
exit "$status"
`
}

func (f previewExtractFixture) writeBundle(t *testing.T, revision string) {
	t.Helper()
	file, err := os.Create(f.bundlePath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	gz := gzip.NewWriter(file)
	writer := tar.NewWriter(gz)
	entries := []struct {
		name, body, link string
		mode             int64
		kind             byte
	}{
		{name: "app/apps/backend/bin/kandev", body: revision, mode: 0o644, kind: tar.TypeReg},
		{name: "app/apps/backend/bin/agentctl", body: "agentctl", mode: 0o644, kind: tar.TypeReg},
		{name: "app/apps/backend/bin/mock-agent", body: "mock-agent", mode: 0o644, kind: tar.TypeReg},
		{name: "app/apps/web/dist/index.html", body: revision, mode: 0o644, kind: tar.TypeReg},
		{name: "app/apps/web/dist/assets/" + revision + ".js", body: revision, mode: 0o644, kind: tar.TypeReg},
		{name: "usr/local/bin/kandev", link: "/outside/legacy-kandev", mode: 0o755, kind: tar.TypeSymlink},
		{name: "usr/local/bin/legacy-extra", body: "must not be extracted", mode: 0o644, kind: tar.TypeReg},
	}
	for _, entry := range entries {
		header := &tar.Header{Name: entry.name, Mode: entry.mode, Typeflag: entry.kind, Linkname: entry.link, Size: int64(len(entry.body))}
		require.NoError(t, writer.WriteHeader(header))
		if entry.kind == tar.TypeReg {
			_, err := writer.Write([]byte(entry.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, file.Close())
	require.NoError(t, os.Chown(f.bundlePath, int(f.uid), int(f.gid)))
	require.NoError(t, os.Chmod(f.bundlePath, 0o600))
}

func (f previewExtractFixture) scriptCommand(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	paths := strings.NewReplacer(
		"app_dir=/app", "app_dir="+filepath.Join(f.root, "app"),
		"data_dir=/data", "data_dir="+filepath.Join(f.root, "data"),
		"live_bundle=/tmp/kandev-preview.tar.gz", "live_bundle="+f.liveBundlePath,
		"system_bin_dir=/usr/local/bin", "system_bin_dir="+filepath.Join(f.root, "usr/local/bin"),
		"for path in /usr /usr/local ", "for path in "+filepath.Join(f.root, "usr")+" "+filepath.Join(f.root, "usr/local")+" ",
		"ensure_directory /var ", "ensure_directory "+filepath.Join(f.root, "var")+" ",
		"log_dir=/var/log", "log_dir="+filepath.Join(f.root, "var/log"),
	).Replace(script)
	args := []string{"-c", paths, "extract", f.bundlePath}
	cmd := exec.Command("bash", args...)
	if os.Geteuid() == 0 {
		setpriv, err := exec.LookPath("setpriv")
		require.NoError(t, err)
		setprivArgs := append([]string{"--reuid", strconv.FormatUint(uint64(f.uid), 10), "--regid", strconv.FormatUint(uint64(f.gid), 10), "--clear-groups", "--", "bash"}, args...)
		cmd = exec.Command(setpriv, setprivArgs...)
	}
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(f.root, "bin")+":"+os.Getenv("PATH"), "PREVIEW_SUDO_LOG="+f.sudoLog, "PREVIEW_FIXTURE_ROOT="+f.root)
	return cmd
}

func (f previewExtractFixture) runScript(t *testing.T, script string) (string, error) {
	t.Helper()
	cmd := f.scriptCommand(t, script)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func (f previewExtractFixture) assertRevisionInstalled(t *testing.T, revision string) {
	t.Helper()
	binDir := filepath.Join(f.root, "app/apps/backend/bin")
	installed, err := os.ReadFile(filepath.Join(binDir, "kandev"))
	require.NoError(t, err)
	require.Equal(t, revision, string(installed))
	index, err := os.ReadFile(filepath.Join(f.root, "app/apps/web/dist/index.html"))
	require.NoError(t, err)
	require.Equal(t, revision, string(index))
	asset := filepath.Join(f.root, "app/apps/web/dist/assets", revision+".js")
	contents, err := os.ReadFile(asset)
	require.NoError(t, err)
	require.Equal(t, revision, string(contents))
	for _, name := range []string{"kandev", "agentctl", "mock-agent"} {
		info, err := os.Stat(filepath.Join(binDir, name))
		require.NoError(t, err)
		require.NotZero(t, info.Mode().Perm()&0o111)
	}
	linkTarget, err := os.Readlink(filepath.Join(f.root, "usr/local/bin/kandev"))
	require.NoError(t, err)
	require.Equal(t, filepath.Join(binDir, "kandev"), linkTarget)
	outsideContents, err := os.ReadFile(f.outsideBin)
	require.NoError(t, err)
	require.Equal(t, "outside binary", string(outsideContents))
	_, err = os.Lstat(filepath.Join(f.root, "usr/local/bin/legacy-extra"))
	require.ErrorIs(t, err, os.ErrNotExist)
	startScript, err := os.ReadFile(filepath.Join(f.root, "app/start-kandev.sh"))
	require.NoError(t, err)
	require.Contains(t, string(startScript), "--backend-port 12345")
	require.Contains(t, string(startScript), `preview_origin="https://preview.example"`)
	logInfo, err := os.Stat(filepath.Join(f.root, "var/log/kandev.log"))
	require.NoError(t, err)
	require.NotZero(t, logInfo.Mode().Perm()&0o200)
	if revision == "revision-two" {
		_, err := os.Lstat(filepath.Join(f.root, "data/old.db"))
		require.ErrorIs(t, err, os.ErrNotExist)
		if f.protected {
			calls, err := os.ReadFile(f.sudoLog)
			require.NoError(t, err)
			for _, command := range []string{"mkdir", "rm", "ln", "touch"} {
				require.Contains(t, string(calls), command+" ")
			}
			require.NotContains(t, string(calls), "tar ")
			require.NotContains(t, string(calls), "bash ")
		}
	}
	if !f.protected {
		calls, err := os.ReadFile(f.sudoLog)
		require.NoError(t, err)
		require.Empty(t, calls)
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
