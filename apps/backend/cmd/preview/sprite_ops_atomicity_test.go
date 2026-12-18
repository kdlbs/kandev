package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/webapp"
	"github.com/stretchr/testify/require"
)

// AC-PLATFORM-PREVIEW-SPRITES-001.2: a late setup denial keeps the previous
// app and archive live, and a retry installs the staged revision.
func TestPreviewSpriteDeploymentLateSetupFailurePreservesLiveRevision(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, false)
	fixture.writeBundle(t, "previous-revision")
	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("install previous revision: %v: %s", err, output)
	}
	fixture.assertRevisionInstalled(t, "previous-revision")
	previousArchive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)

	fixture.writeBundle(t, "failed-revision")
	failedArchive, err := os.ReadFile(fixture.bundlePath)
	require.NoError(t, err)
	binDir := filepath.Join(fixture.root, "usr/local/bin")
	require.NoError(t, os.Remove(filepath.Join(binDir, "agentctl")))
	require.NoError(t, os.Chmod(binDir, 0o555))
	deniedSudo := "#!/bin/sh\nprintf 'permission denied\\n' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin/sudo"), []byte(deniedSudo), 0o755))

	output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	require.Error(t, err)
	require.Contains(t, output, "prepare executable links")
	installed, err := os.ReadFile(filepath.Join(fixture.root, "app/apps/backend/bin/kandev"))
	require.NoError(t, err)
	if string(installed) != "previous-revision" {
		t.Errorf("live application revision after denied setup = %q, want previous-revision", installed)
	}
	index, err := os.ReadFile(filepath.Join(fixture.root, "app/apps/web/dist/index.html"))
	require.NoError(t, err)
	if string(index) != "previous-revision" {
		t.Errorf("live index revision after denied setup = %q, want previous-revision", index)
	}
	assets, err := os.ReadDir(filepath.Join(fixture.root, "app/apps/web/dist/assets"))
	require.NoError(t, err)
	if len(assets) != 1 || assets[0].Name() != "previous-revision.js" {
		t.Errorf("live revision assets after denied setup = %v, want only previous-revision.js", assets)
	}
	archive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	if string(archive) != string(previousArchive) {
		t.Errorf("live archive changed after denied setup: got %d bytes, want previous %d bytes", len(archive), len(previousArchive))
	}
	if string(archive) == string(failedArchive) {
		t.Error("failed revision archive was published after denied setup")
	}
	stagedArchive, err := os.ReadFile(fixture.bundlePath)
	require.NoError(t, err)
	require.Equal(t, failedArchive, stagedArchive)

	require.NoError(t, os.Chmod(binDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin/sudo"), []byte(fixtureSudoShim(false)), 0o755))
	output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("retry after denied setup: %v: %s", err, output)
	}
	fixture.assertRevisionInstalled(t, "failed-revision")
	archive, err = os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	require.Equal(t, failedArchive, archive)
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: a denied executable-link replacement
// preserves the prior link and revision, and a fresh attempt succeeds.
func TestPreviewSpriteDeploymentLinkCreationFailurePreservesPreviousLink(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	for _, protected := range []bool{false, true} {
		name := "writable-system-paths"
		if protected {
			name = "protected-system-paths"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newPreviewExtractFixture(t, protected)
			fixture.writeBundle(t, "revision-one")
			restore := disableExecutableLinkCreation(t, fixture, protected)
			output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
			require.Error(t, err)
			require.Contains(t, output, "prepare executable links")
			systemBin := filepath.Join(fixture.root, "usr/local/bin")
			linkTarget, err := os.Readlink(filepath.Join(systemBin, "kandev"))
			require.NoError(t, err)
			require.Equal(t, fixture.outsideBin, linkTarget)
			for _, name := range []string{"agentctl", "mock-agent"} {
				_, err := os.Lstat(filepath.Join(systemBin, name))
				require.ErrorIs(t, err, os.ErrNotExist)
			}
			entries, err := os.ReadDir(systemBin)
			require.NoError(t, err)
			for _, entry := range entries {
				require.NotContains(t, entry.Name(), ".kandev-preview")
			}
			_, err = os.Lstat(filepath.Join(fixture.root, "app/apps"))
			require.ErrorIs(t, err, os.ErrNotExist)
			restore()
			output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
			require.NoError(t, err, output)
			fixture.assertRevisionInstalled(t, "revision-one")
		})
	}
}

func disableExecutableLinkCreation(t *testing.T, fixture previewExtractFixture, protected bool) func() {
	t.Helper()
	binDir := filepath.Join(fixture.root, "bin")
	if protected {
		sudoPath := filepath.Join(binDir, "sudo")
		original, err := os.ReadFile(sudoPath)
		require.NoError(t, err)
		realPath := filepath.Join(binDir, "sudo-real")
		require.NoError(t, os.WriteFile(realPath, original, 0o755))
		denied := `#!/bin/sh
if [ "$1" = "-n" ] && [ "$2" = "ln" ]; then
  printf 'denied executable link\n' >&2
  exit 1
fi
exec "$(dirname "$0")/sudo-real" "$@"
`
		require.NoError(t, os.WriteFile(sudoPath, []byte(denied), 0o755))
		return func() {
			require.NoError(t, os.WriteFile(sudoPath, original, 0o755))
			require.NoError(t, os.Remove(realPath))
		}
	}
	lnPath := filepath.Join(binDir, "ln")
	denied := "#!/bin/sh\nprintf 'denied executable link\\n' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(lnPath, []byte(denied), 0o755))
	return func() {
		require.NoError(t, os.Remove(lnPath))
	}
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: a failed archive staging copy leaves the
// previous revision and preview data in place and allows a retry.
func TestPreviewSpriteDeploymentArchiveStagingFailurePreservesData(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, false)
	fixture.writeBundle(t, "revision-one")
	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("install previous revision: %v: %s", err, output)
	}
	fixture.assertRevisionInstalled(t, "revision-one")
	oldData := filepath.Join(fixture.root, "data/old.db")
	require.NoError(t, os.WriteFile(oldData, []byte("old preview data"), 0o600))
	require.NoError(t, os.Chown(oldData, int(fixture.uid), int(fixture.gid)))
	previousArchive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)

	fixture.writeBundle(t, "revision-two")
	candidateArchive, err := os.ReadFile(fixture.bundlePath)
	require.NoError(t, err)
	cpPath := filepath.Join(fixture.root, "bin/cp")
	require.NoError(t, os.WriteFile(cpPath, []byte("#!/bin/sh\nprintf 'disk full\\n' >&2\nexit 1\n"), 0o755))
	output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	require.Error(t, err)
	require.Contains(t, output, "publish preview bundle: could not stage complete archive")
	fixture.assertRevisionInstalled(t, "revision-one")
	data, err := os.ReadFile(oldData)
	require.NoError(t, err)
	require.Equal(t, "old preview data", string(data))
	archive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	require.Equal(t, previousArchive, archive)
	staged, err := os.ReadFile(fixture.bundlePath)
	require.NoError(t, err)
	require.Equal(t, candidateArchive, staged)

	require.NoError(t, os.Remove(cpPath))
	output, err = fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	require.NoError(t, err, output)
	fixture.assertRevisionInstalled(t, "revision-two")
	_, err = os.Lstat(oldData)
	require.ErrorIs(t, err, os.ErrNotExist)
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: an archive denial cannot expose staged
// web assets to the already-running handler.
func TestPreviewSpriteArchiveFailureKeepsLiveHandlerOnPreviousAssets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, false)
	fixture.writeBundle(t, "previous-revision")
	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("install previous revision: %v: %s", err, output)
	}
	previousArchive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)

	fixture.writeBundle(t, "failed-revision")
	archiveMarker := filepath.Join(fixture.root, "archive-promotion-started")
	continueMarker := filepath.Join(fixture.root, "continue-archive-promotion")
	mvShim := `#!/bin/sh
case "$2" in
  "$PREVIEW_LIVE_BUNDLE".stage.*)
    : > "$PREVIEW_ARCHIVE_MARKER"
    while [ ! -e "$PREVIEW_CONTINUE_MARKER" ]; do sleep 0.01; done
    printf 'denied archive promotion\\n' >&2
    exit 1
    ;;
esac
exec /bin/mv "$@"
`
	require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin/mv"), []byte(mvShim), 0o755))

	cmd := fixture.scriptCommand(t, buildExtractScript(12345, "https://preview.example"))
	cmd.Env = append(cmd.Env,
		"PREVIEW_LIVE_BUNDLE="+fixture.liveBundlePath,
		"PREVIEW_ARCHIVE_MARKER="+archiveMarker,
		"PREVIEW_CONTINUE_MARKER="+continueMarker,
	)
	var outputBuffer bytes.Buffer
	cmd.Stdout = &outputBuffer
	cmd.Stderr = &outputBuffer
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState != nil {
			return
		}
		_ = os.WriteFile(continueMarker, []byte("continue"), 0o600)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})

	require.Eventually(t, func() bool {
		_, err := os.Stat(archiveMarker)
		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "archive promotion should reach the controlled denial")

	liveDist := filepath.Join(fixture.root, "app/apps/web/dist")
	handler := webapp.NewHandler(os.DirFS(liveDist))
	observeAsset := func(name string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/assets/"+name+".js", nil))
		return response
	}
	firstResponse := observeAsset("previous-revision")
	failedResponse := observeAsset("failed-revision")
	if firstResponse.Code != 200 || firstResponse.Body.String() != "previous-revision" {
		t.Errorf("previous live asset during denied archive promotion = %d %q, want 200 %q", firstResponse.Code, firstResponse.Body.String(), "previous-revision")
	}
	if failedResponse.Code != 404 {
		t.Errorf("staged failed asset during denied archive promotion = %d, want 404", failedResponse.Code)
	}

	require.NoError(t, os.WriteFile(continueMarker, []byte("continue"), 0o600))
	err = cmd.Wait()
	require.Error(t, err)
	require.Contains(t, outputBuffer.String(), "publish preview bundle: could not promote staged archive")
	fixture.assertRevisionInstalled(t, "previous-revision")
	archive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	require.Equal(t, previousArchive, archive)
}

// AC-PLATFORM-PREVIEW-SPRITES-001.2: failed final app promotion rolls back the
// already-promoted startup script and archive.
func TestPreviewSpriteApplicationPromotionFailureRollsBackStartupAndArchive(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux shell semantics")
	}
	fixture := newPreviewExtractFixture(t, false)
	fixture.writeBundle(t, "previous-revision")
	output, err := fixture.runScript(t, buildExtractScript(12345, "https://preview.example"))
	if err != nil {
		t.Fatalf("install previous revision: %v: %s", err, output)
	}
	previousArchive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	previousStart, err := os.ReadFile(filepath.Join(fixture.root, "app/start-kandev.sh"))
	require.NoError(t, err)

	fixture.writeBundle(t, "failed-revision")
	failedArchive, err := os.ReadFile(fixture.bundlePath)
	require.NoError(t, err)
	mvShim := `#!/bin/sh
case "$2" in
  "$PREVIEW_APP_DIR"/.kandev-preview-stage.*/apps)
    if [ "$3" = "$PREVIEW_APP_DIR/apps" ]; then
      printf 'denied application promotion\\n' >&2
      exit 1
    fi
    ;;
esac
exec /bin/mv "$@"
`
	require.NoError(t, os.WriteFile(filepath.Join(fixture.root, "bin/mv"), []byte(mvShim), 0o755))
	cmd := fixture.scriptCommand(t, buildExtractScript(54321, "https://candidate.example"))
	cmd.Env = append(cmd.Env, "PREVIEW_APP_DIR="+filepath.Join(fixture.root, "app"))
	outputBytes, err := cmd.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(outputBytes), "publish application: could not promote staged package")
	fixture.assertRevisionInstalled(t, "previous-revision")

	startScript, err := os.ReadFile(filepath.Join(fixture.root, "app/start-kandev.sh"))
	require.NoError(t, err)
	require.Equal(t, previousStart, startScript)
	archive, err := os.ReadFile(fixture.liveBundlePath)
	require.NoError(t, err)
	require.Equal(t, previousArchive, archive)
	require.NotEqual(t, failedArchive, archive)

	handler := webapp.NewHandler(os.DirFS(filepath.Join(fixture.root, "app/apps/web/dist")))
	previousResponse := httptest.NewRecorder()
	handler.ServeHTTP(previousResponse, httptest.NewRequest("GET", "/assets/previous-revision.js", nil))
	require.Equal(t, 200, previousResponse.Code)
	require.Equal(t, "previous-revision", previousResponse.Body.String())
}
