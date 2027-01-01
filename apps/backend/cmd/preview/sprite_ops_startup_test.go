package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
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
)

// AC-PLATFORM-PREVIEW-SPRITES-001.1: startup and public readiness work for
// two revisions on each filesystem model while the service remains unprivileged.
func TestPreviewSpriteStartupAndPublicReadiness(t *testing.T) {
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
				fixture.writeStartupBundle(t, revision)
				output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
				require.NoError(t, err, output)
				assertPreviewFixtureKandev(t, fixture, revision)

				output, err = runPreviewFixtureStartup(t, fixture)
				require.NoError(t, err, output)
				assertPreviewFixtureServiceState(t, fixture, revision)
				checkPreviewFixturePublicReadiness(t, fixture, revision)
				if revision == "revision-one" {
					seedPreviewFixtureOldData(t, fixture)
				}
			}
		})
	}
}

func TestPreviewSpriteDeploymentLeavesWritableForeignOwnedLogAlone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux permissions")
	}
	if os.Geteuid() != 0 {
		t.Skip("requires root to seed a log owned by another user")
	}
	fixture := newPreviewExtractFixture(t, false)
	fixture.writeBundle(t, "foreign-log-owner")
	logPath := filepath.Join(fixture.root, "var/log/kandev.log")
	require.NoError(t, os.WriteFile(logPath, []byte("existing log"), 0o666))
	require.NoError(t, os.Chown(logPath, 0, 0))
	require.NoError(t, os.Chmod(logPath, 0o666))

	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("install with writable foreign-owned log: %v: %s", err, output)
	}
	info, err := os.Stat(logPath)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o666), info.Mode().Perm())
	calls, err := os.ReadFile(fixture.sudoLog)
	require.NoError(t, err)
	require.Empty(t, calls)
}

func assertPreviewFixtureKandev(t *testing.T, fixture previewExtractFixture, revision string) {
	t.Helper()
	binaryPath := filepath.Join(fixture.root, "app/apps/backend/bin/kandev")
	binary, err := os.ReadFile(binaryPath)
	require.NoError(t, err)
	require.Contains(t, string(binary), `revision="`+revision+`"`)
	info, err := os.Stat(binaryPath)
	require.NoError(t, err)
	require.NotZero(t, info.Mode().Perm()&0o111)
}

func (f previewExtractFixture) writeStartupBundle(t *testing.T, revision string) {
	t.Helper()
	file, err := os.Create(f.bundlePath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	gz := gzip.NewWriter(file)
	writer := tar.NewWriter(gz)
	entryPath := "assets/index-" + revision + ".js"
	index := fmt.Sprintf(`<!doctype html><html><head><script type="module" crossorigin src="/%s"></script></head><body><div id="root"></div></body></html>`, entryPath)
	module := fmt.Sprintf("export const previewRevision = %q;\n", revision)
	entries := []struct {
		name string
		body string
		mode int64
		kind byte
		link string
	}{
		{name: "app/apps/backend/bin/kandev", body: previewFixtureKandevBinary(revision), mode: 0o755, kind: tar.TypeReg},
		{name: "app/apps/backend/bin/agentctl", body: "agentctl", mode: 0o755, kind: tar.TypeReg},
		{name: "app/apps/backend/bin/mock-agent", body: "mock-agent", mode: 0o755, kind: tar.TypeReg},
		{name: "app/apps/web/dist/index.html", body: index, mode: 0o644, kind: tar.TypeReg},
		{name: "app/apps/web/dist/" + entryPath, body: module, mode: 0o644, kind: tar.TypeReg},
		{name: "usr/local/bin/kandev", link: "/outside/legacy-kandev", mode: 0o755, kind: tar.TypeSymlink},
	}
	for _, entry := range entries {
		header := &tar.Header{Name: entry.name, Mode: entry.mode, Typeflag: entry.kind, Linkname: entry.link, Size: int64(len(entry.body))}
		require.NoError(t, writer.WriteHeader(header))
		if entry.kind == tar.TypeReg {
			_, err := io.WriteString(writer, entry.body)
			require.NoError(t, err)
		}
	}
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, file.Close())
}

func previewFixtureKandevBinary(revision string) string {
	return fmt.Sprintf(`#!/bin/sh
set -eu
revision=%q
[ "$#" -eq 5 ] || exit 91
[ "$1" = "start" ] && [ "$2" = "--backend-port" ] && [ "$3" = "12345" ] || exit 92
[ "$4" = "--verbose" ] && [ "$5" = "--headless" ] || exit 93
printf 'revision=%%s\nuid=%%s\nport=%%s\nhome=%%s\nweb=%%s\nmock=%%s\norigin=%%s\n' \
  "$revision" "$(id -u)" "$3" "$KANDEV_HOME_DIR" "$KANDEV_WEB_DIST_DIR" "$KANDEV_MOCK_AGENT" "$KANDEV_PREVIEW_PUBLIC_ORIGIN" \
  > "$KANDEV_HOME_DIR/service-state"
printf 'preview service revision=%%s uid=%%s\n' "$revision" "$(id -u)"
`, revision)
}

func runPreviewFixtureStartup(t *testing.T, fixture previewExtractFixture) (string, error) {
	t.Helper()
	generatedPath := filepath.Join(fixture.root, "app/start-kandev.sh")
	generated, err := os.ReadFile(generatedPath)
	require.NoError(t, err)
	localStartPath := filepath.Join(fixture.root, "app/start-kandev-local.sh")
	localScript := strings.NewReplacer(
		"/var/log/kandev.log", filepath.Join(fixture.root, "var/log/kandev.log"),
		"cd /app", "cd "+filepath.Join(fixture.root, "app"),
		"mkdir -p /data", "mkdir -p "+filepath.Join(fixture.root, "data"),
		"KANDEV_HOME_DIR=/data", "KANDEV_HOME_DIR="+filepath.Join(fixture.root, "data"),
		"KANDEV_WEB_DIST_DIR=/app/apps/web/dist", "KANDEV_WEB_DIST_DIR="+filepath.Join(fixture.root, "app/apps/web/dist"),
	).Replace(string(generated))
	require.NoError(t, os.WriteFile(localStartPath, []byte(localScript), 0o755))
	require.NoError(t, os.Chown(localStartPath, int(fixture.uid), int(fixture.gid)))

	for name, content := range map[string]string{
		"sudo":  "#!/bin/sh\necho unexpected sudo during service startup >&2\nexit 94\n",
		"pkill": "#!/bin/sh\nexit 0\n",
		"sleep": "#!/bin/sh\nexit 0\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin", name), []byte(content), 0o755))
	}
	args := []string{localStartPath}
	cmd := exec.Command("bash", args...)
	if os.Geteuid() == 0 {
		setpriv, err := exec.LookPath("setpriv")
		require.NoError(t, err)
		setprivArgs := append([]string{"--reuid", strconv.FormatUint(uint64(fixture.uid), 10), "--regid", strconv.FormatUint(uint64(fixture.gid), 10), "--clear-groups", "--", "bash"}, args...)
		cmd = exec.Command(setpriv, setprivArgs...)
	}
	path := filepath.Join(fixture.root, "usr/local/bin") + ":" + filepath.Join(fixture.root, "bin") + ":" + os.Getenv("PATH")
	cmd.Env = append(os.Environ(), "PATH="+path)
	output, err := cmd.CombinedOutput()
	require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin/sudo"), []byte(fixtureSudoShim(fixture.protected)), 0o755))
	return string(output), err
}

func assertPreviewFixtureServiceState(t *testing.T, fixture previewExtractFixture, revision string) {
	t.Helper()
	statePath := filepath.Join(fixture.root, "data/service-state")
	state, err := os.ReadFile(statePath)
	require.NoError(t, err)
	want := fmt.Sprintf("revision=%s\nuid=%d\nport=12345\nhome=%s\nweb=%s\nmock=true\norigin=https://preview.example\n",
		revision, fixture.uid, filepath.Join(fixture.root, "data"), filepath.Join(fixture.root, "app/apps/web/dist"))
	require.Equal(t, want, string(state))
	log, err := os.ReadFile(filepath.Join(fixture.root, "var/log/kandev.log"))
	require.NoError(t, err)
	require.Contains(t, string(log), "preview service revision="+revision+" uid="+strconv.FormatUint(uint64(fixture.uid), 10))
	if revision == "revision-two" {
		require.NotContains(t, string(log), "revision-one")
	}
}

func seedPreviewFixtureOldData(t *testing.T, fixture previewExtractFixture) {
	t.Helper()
	oldData := filepath.Join(fixture.root, "data/old.db")
	require.NoError(t, os.WriteFile(oldData, []byte("old preview data"), 0o600))
	require.NoError(t, os.Chown(oldData, int(fixture.uid), int(fixture.gid)))
}

func checkPreviewFixturePublicReadiness(t *testing.T, fixture previewExtractFixture, revision string) {
	t.Helper()
	distDir := filepath.Join(fixture.root, "app/apps/web/dist")
	index, err := os.ReadFile(filepath.Join(distDir, "index.html"))
	require.NoError(t, err)
	entryPath := "/assets/index-" + revision + ".js"
	module, err := os.ReadFile(filepath.Join(distDir, filepath.FromSlash(strings.TrimPrefix(entryPath, "/"))))
	require.NoError(t, err)
	require.Contains(t, string(index), entryPath)
	require.Contains(t, string(module), revision)
	requests := &previewRequestLog{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.record(r)
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
		case entryPath:
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(module)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	opts := previewTestOptions(server.Client().Transport)
	opts.timeout = time.Second
	if err := checkPublicPreviewWithOptions(t.Context(), server.URL, opts); err != nil {
		t.Fatalf("public readiness for %s: %v", revision, err)
	}
	got := requests.snapshot()
	require.Len(t, got, 2)
	require.Equal(t, "/", got[0].url)
	require.Equal(t, entryPath, got[1].url)
	require.Empty(t, got[0].origin)
	require.Equal(t, server.URL, got[1].origin)
}
