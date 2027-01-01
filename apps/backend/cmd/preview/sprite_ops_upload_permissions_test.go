package main

import (
	"fmt"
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

// AC-PLATFORM-PREVIEW-SPRITES-001.2: recover a Filesystem-API root-owned
// private part through real ownership repair before assembling the bundle.
func TestPreviewUploadRestoresRootOwnedPart(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux permissions and setpriv")
	}
	if os.Geteuid() != 0 {
		t.Skip("requires root to perform the controlled ownership repair")
	}

	dir, err := os.MkdirTemp(os.TempDir(), "preview-upload-root-part-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	const uid, gid = 65534, 65534
	require.NoError(t, os.Chown(dir, uid, gid))
	require.NoError(t, os.Chmod(dir, 0o755))

	staging := filepath.Join(dir, "staging")
	require.NoError(t, os.Mkdir(staging, 0o700))
	require.NoError(t, os.Chown(staging, uid, gid))
	part := filepath.Join(staging, "part-00000000")
	bundle := "private preview bundle"
	require.NoError(t, os.WriteFile(part, []byte(bundle), 0o600))

	requestPath := filepath.Join(dir, "sudo-request")
	donePath := filepath.Join(dir, "sudo-done")
	binDir := filepath.Join(dir, "bin")
	require.NoError(t, os.Mkdir(binDir, 0o755))
	sudo := `#!/bin/sh
set -eu
[ "$#" -eq 6 ]
[ "$1" = "-n" ]
[ "$2" = "chown" ]
[ "$3" = "--no-dereference" ]
[ "$4" = "65534:65534" ]
[ "$5" = "--" ]
[ "$6" = "$PREVIEW_ROOT_PART" ]
printf '%s\n' "$6" > "$PREVIEW_SUDO_REQUEST"
while [ ! -e "$PREVIEW_SUDO_DONE" ]; do sleep 0.01; done
`
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "sudo"), []byte(sudo), 0o755))
	pendingArchive := filepath.Join(dir, "bundle.tar.gz.pending")
	setpriv, err := exec.LookPath("setpriv")
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), setpriv,
		"--reuid", strconv.Itoa(uid), "--regid", strconv.Itoa(gid), "--clear-groups", "--",
		"sh", "-c", spriteBundleAssembleScript, "assemble", staging, strconv.Itoa(len(bundle)), pendingArchive,
	)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"PREVIEW_ROOT_PART="+part,
		"PREVIEW_SUDO_REQUEST="+requestPath,
		"PREVIEW_SUDO_DONE="+donePath,
	)
	helperDone, stopHelper := repairRootPartOwnership(requestPath, donePath, part, uid, gid)
	output, runErr := cmd.CombinedOutput()
	close(stopHelper)
	helperErr := <-helperDone
	require.NoError(t, helperErr)
	if runErr != nil {
		t.Fatalf("assemble with root-owned part: %v: %s", runErr, output)
	}

	owner, err := exec.Command("stat", "-c", "%u:%g", part).Output()
	require.NoError(t, err)
	require.Equal(t, "65534:65534", strings.TrimSpace(string(owner)))
	mode, err := exec.Command("stat", "-c", "%a", part).Output()
	require.NoError(t, err)
	require.Equal(t, "600", strings.TrimSpace(string(mode)))
	assembled, err := os.ReadFile(pendingArchive)
	require.NoError(t, err)
	require.Equal(t, bundle, string(assembled))
	archiveOwner, err := exec.Command("stat", "-c", "%u:%g", pendingArchive).Output()
	require.NoError(t, err)
	require.Equal(t, "65534:65534", strings.TrimSpace(string(archiveOwner)))
}

func repairRootPartOwnership(requestPath, donePath, part string, uid, gid int) (<-chan error, chan<- struct{}) {
	done := make(chan error, 1)
	stop := make(chan struct{})
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for {
			requested, err := os.ReadFile(requestPath)
			if err == nil {
				done <- finishRootPartRepair(strings.TrimSpace(string(requested)), donePath, part, uid, gid)
				return
			}
			if time.Now().After(deadline) {
				done <- fmt.Errorf("timed out waiting for ownership repair request")
				return
			}
			select {
			case <-stop:
				done <- fmt.Errorf("assembly exited before requesting ownership repair")
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return done, stop
}

func finishRootPartRepair(requested, donePath, part string, uid, gid int) error {
	if requested != part {
		return fmt.Errorf("ownership repair requested %q, want %q", requested, part)
	}
	if err := os.Chown(part, uid, gid); err != nil {
		return err
	}
	return os.WriteFile(donePath, []byte("ok"), 0o644)
}
