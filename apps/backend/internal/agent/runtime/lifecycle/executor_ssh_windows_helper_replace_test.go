package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type windowsHelperHost struct {
	server *fakeSSHServer
	fs     *windowsDriveSFTPFS
	binDir string
	helper string
}

func newWindowsHelperHost(t *testing.T) *windowsHelperHost {
	t.Helper()
	driveRoot := t.TempDir()
	binDir := filepath.Join(driveRoot, "Users", "Kandev User", ".kandev", "bin")
	if err := os.MkdirAll(filepath.Dir(binDir), 0o755); err != nil {
		t.Fatal(err)
	}
	host := &windowsHelperHost{
		fs:     newWindowsDriveSFTPFS(driveRoot),
		binDir: binDir,
		helper: filepath.Join(t.TempDir(), "agentctl-windows-amd64.exe"),
	}
	t.Setenv("KANDEV_AGENTCTL_WINDOWS_AMD64_BINARY", host.helper)
	host.server = newFakeSSHServer(t, func(command, stdin string) sshExecResult {
		script, ok := decodeTestPowerShell(command, stdin)
		switch {
		case !ok:
			return sshFail("expected the PowerShell loader, got: " + command)
		case strings.Contains(script, "$env:USERPROFILE"):
			return sshOut(`C:\Users\Kandev User`)
		default:
			return sshOK
		}
	})
	host.server.enableSFTP()
	host.server.sftpHandler = host.fs.handlers()
	return host
}

func (h *windowsHelperHost) install(t *testing.T, data []byte, running bool) {
	t.Helper()
	bin := filepath.Join(h.binDir, "agentctl.exe")
	if err := os.MkdirAll(h.binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		t.Fatal(err)
	}
	h.fs.mu.Lock()
	h.fs.inUse[bin] = running
	h.fs.mu.Unlock()
}

func (h *windowsHelperHost) ensure(t *testing.T, data []byte) (string, error) {
	t.Helper()
	if err := os.WriteFile(h.helper, data, 0o755); err != nil {
		return "", err
	}
	return ensureAgentctlOnHost(context.Background(), h.server.dial(t), NewAgentctlResolver(newTestLogger()),
		SSHRemotePlatform{GOOS: "windows", GOARCH: "amd64"}, newTestLogger())
}

// @covers AC-EXECUTORS-SSH-WINDOWS-001.6
func TestSSHWindowsHelperUpgradeKeepsRunningImageAtItsPath(t *testing.T) {
	host := newWindowsHelperHost(t)
	host.install(t, []byte("MZ-v1"), true)

	v2 := []byte("MZ-v2")
	v2Sum := sha256.Sum256(v2)
	v2Path, err := host.ensure(t, v2)
	if err != nil {
		t.Fatalf("replacing a running helper: %v", err)
	}
	wantV2Path := joinWindowsRemotePath(`C:\Users\Kandev User\.kandev\bin`, hex.EncodeToString(v2Sum[:]), "agentctl.exe")
	if !strings.EqualFold(v2Path, wantV2Path) {
		t.Fatalf("versioned helper path = %q, want %q", v2Path, wantV2Path)
	}
	if got, err := os.ReadFile(filepath.Join(host.binDir, "agentctl.exe")); err != nil || string(got) != "MZ-v1" {
		t.Fatalf("running agentctl.exe = %q, %v; want the unchanged MZ-v1 image", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(host.binDir, hex.EncodeToString(v2Sum[:]), "agentctl.exe")); err != nil || string(got) != string(v2) {
		t.Fatalf("new helper = %q, %v; want MZ-v2", got, err)
	}

	// A later version gets its own path and leaves both earlier images intact.
	v3 := []byte("MZ-v3")
	v3Sum := sha256.Sum256(v3)
	if _, err := host.ensure(t, v3); err != nil {
		t.Fatalf("second upgrade: %v", err)
	}
	for _, version := range []struct {
		sum  [32]byte
		data []byte
	}{{v2Sum, v2}, {v3Sum, v3}} {
		got, err := os.ReadFile(filepath.Join(host.binDir, hex.EncodeToString(version.sum[:]), "agentctl.exe"))
		if err != nil || string(got) != string(version.data) {
			t.Fatalf("versioned helper %x = %q, %v; want %q", version.sum, got, err, version.data)
		}
	}
	if aside, _ := filepath.Glob(filepath.Join(host.binDir, "agentctl.exe.old-*")); len(aside) != 0 {
		t.Fatalf("helper upgrade created aside files: %v", aside)
	}
}

// @covers AC-EXECUTORS-SSH-WINDOWS-001.6
func TestSSHWindowsHelperUpgradeRepairsEmptyVersionedImage(t *testing.T) {
	host := newWindowsHelperHost(t)
	data := []byte("MZ-v1")
	sum := sha256.Sum256(data)
	versionDir := filepath.Join(host.binDir, hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "agentctl.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := host.ensure(t, data); err != nil {
		t.Fatalf("repairing an empty versioned helper: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(versionDir, "agentctl.exe"))
	if err != nil || string(got) != string(data) {
		t.Fatalf("versioned helper = %q, %v; want %q", got, err, data)
	}
}

// @covers AC-EXECUTORS-SSH-WINDOWS-001.6
func TestSSHWindowsHelperUpgradeFailurePreservesPreviousImage(t *testing.T) {
	host := newWindowsHelperHost(t)
	host.install(t, []byte("MZ-v1"), true)
	host.fs.failTempRename = true

	v2 := []byte("MZ-v2")
	v2Sum := sha256.Sum256(v2)
	if _, err := host.ensure(t, v2); err == nil {
		t.Fatal("expected the failed final rename to fail the upload")
	}
	if got, err := os.ReadFile(filepath.Join(host.binDir, "agentctl.exe")); err != nil || string(got) != "MZ-v1" {
		t.Fatalf("agentctl.exe = %q, %v after a failed upgrade; want unchanged MZ-v1", got, err)
	}
	if _, err := os.Stat(filepath.Join(host.binDir, hex.EncodeToString(v2Sum[:]), "agentctl.exe")); !os.IsNotExist(err) {
		t.Fatalf("failed upgrade left a helper at the new path: %v", err)
	}
	if tmp, _ := filepath.Glob(filepath.Join(host.binDir, hex.EncodeToString(v2Sum[:]), "agentctl.exe.tmp.*")); len(tmp) != 0 {
		t.Fatalf("temporary upload files remain: %v", tmp)
	}
}
