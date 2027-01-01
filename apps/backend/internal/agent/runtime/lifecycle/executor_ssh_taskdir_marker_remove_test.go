package lifecycle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSSHReclaimRemoveCommandRemovesMarkerAfterTaskDirectory(t *testing.T) {
	root := t.TempDir()
	taskDir := filepath.Join(root, "task")
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	if err := os.Mkdir(taskDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("runner root\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("sh", "-c", sshReclaimRemoveCmd(taskDir)).CombinedOutput(); err != nil {
		t.Fatalf("remove task directory: %v: %s", err, output)
	}
	if _, err := os.Stat(taskDir); !os.IsNotExist(err) {
		t.Fatalf("task directory remains: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker remains after task directory removal: %v", err)
	}
}

func TestSSHReclaimRemoveFailureKeepsMarker(t *testing.T) {
	root := t.TempDir()
	taskDir := filepath.Join(root, "task")
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	if err := os.Mkdir(taskDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("runner root\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(root, "rm-calls")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" >>" + shellQuote(calls) + "\n" +
		"case \"$*\" in *" + shellQuote(taskDir) + "*) exit 1 ;; esac\nexec /bin/rm \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "rm"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sh", "-c", sshReclaimRemoveCmd(taskDir))
	command.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("remove command succeeded despite refusal: %s", output)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("failed task directory removal removed marker: %v", err)
	}
	data, err := os.ReadFile(calls)
	if err != nil || strings.Count(string(data), "\n") != 1 {
		t.Fatalf("rm commands = %q, err=%v; want task removal only", data, err)
	}
}

func TestSSHWindowsRemoveDirectoryIncludesStopMarkerCleanup(t *testing.T) {
	const taskDir = `C:\kandev\tasks\task-1`
	script := removeWindowsRemoteDirScript(taskDir)
	markerRemoval := strings.Index(script, `Remove-Item -LiteralPath $stopMarker -Force -ErrorAction Stop`)
	removalCheck := strings.Index(script, `throw "failed to remove Windows directory $dirToRemove"`)
	if markerRemoval < 0 || removalCheck < 0 || markerRemoval < removalCheck {
		t.Fatalf("Windows remove script must remove the marker after confirming the task directory is gone: %s", script)
	}
}
