package remotemachines

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHelperSource serves one helper file per platform from a directory.
type fakeHelperSource struct {
	dir    string
	pinned map[string]string
}

func (f fakeHelperSource) ResolveHelper(_ context.Context, platform string) (string, error) {
	path := filepath.Join(f.dir, strings.ReplaceAll(platform, "/", "-"))
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return path, nil
}

func (f fakeHelperSource) PinnedHelperDigest(platform string) (string, bool, error) {
	digest, ok := f.pinned[platform]
	return digest, ok, nil
}

// writeFakeHelper writes an executable that records its arguments and stdin
// source instead of enrolling.
func writeFakeHelper(t *testing.T, dir, platform string) string {
	t.Helper()
	body := "#!/bin/sh\necho \"helper $*\" > \"$HELPER_RECORD\"\nexit 3\n"
	path := filepath.Join(dir, strings.ReplaceAll(platform, "/", "-"))
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func TestHelperCatalogDigests(t *testing.T) {
	dir := t.TempDir()
	digest := writeFakeHelper(t, dir, "linux/amd64")
	catalog := NewHelperCatalog(fakeHelperSource{dir: dir, pinned: map[string]string{"darwin/arm64": "abc123"}})
	downloads := catalog.Downloads(context.Background(), "https://kandev.example.com")
	got := map[string]HelperDownload{}
	for _, d := range downloads {
		got[d.Platform] = d
	}
	if got["linux/amd64"].SHA256 != digest || got["linux/amd64"].URL != "https://kandev.example.com/api/v1/remote-machines/helpers/linux-amd64" {
		t.Fatalf("unpinned helper = %+v", got["linux/amd64"])
	}
	if got["darwin/arm64"].SHA256 != "abc123" {
		t.Fatalf("pinned helper = %+v", got["darwin/arm64"])
	}
	if _, ok := got["linux/arm64"]; ok || len(downloads) != 2 {
		t.Fatalf("unavailable platforms must be omitted: %+v", downloads)
	}
}

type scriptRun struct {
	out      string
	exitCode int
	record   string
	tmpLeft  []os.DirEntry
}

// runBootstrap executes the rendered script under sh with stubbed uname and
// curl. The curl stub copies the fake helper named by the requested URL.
func runBootstrap(t *testing.T, script, unameS, unameM, helperDir string) scriptRun {
	t.Helper()
	bin, tmp := t.TempDir(), t.TempDir()
	stubs := map[string]string{
		"uname": "#!/bin/sh\ncase \"$1\" in -s) echo " + unameS + ";; -m) echo " + unameM + ";; esac\n",
		"curl":  "#!/bin/sh\nwhile [ $# -gt 0 ]; do case \"$1\" in -o) out=$2; shift 2;; -*) shift;; *) url=$1; shift;; esac; done\ncp \"" + helperDir + "/${url##*/}\" \"$out\"\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(t.TempDir(), "record")
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TMPDIR="+tmp, "HELPER_RECORD="+record)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	run := scriptRun{out: out.String()}
	if exitErr, ok := err.(*exec.ExitError); ok {
		run.exitCode = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(record); err == nil {
		run.record = strings.TrimSpace(string(data))
	}
	run.tmpLeft, _ = os.ReadDir(tmp)
	return run
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.1 AC-EXECUTORS-MACHINE-ENROLL-002.2 AC-EXECUTORS-MACHINE-ENROLL-002.3
func TestBootstrapScriptVerifiesAndRunsHelper(t *testing.T) {
	if _, err := exec.LookPath("sha256sum"); err != nil {
		t.Skip("sha256sum not available")
	}
	helperDir := t.TempDir()
	digest := writeFakeHelper(t, helperDir, "linux/arm64")
	downloads := []HelperDownload{{Platform: "linux/arm64", SHA256: digest}, {Platform: "darwin/amd64", SHA256: strings.Repeat("0", 64)}}
	script := renderBootstrap("https://kandev.example.com", "k7dm2x", downloads)

	run := runBootstrap(t, script, "Linux", "aarch64", helperDir)
	if run.exitCode != 3 || run.record != "helper connect https://kandev.example.com/m/k7dm2x" {
		t.Fatalf("verified run: exit=%d record=%q out=%s", run.exitCode, run.record, run.out)
	}
	if len(run.tmpLeft) != 0 {
		t.Fatalf("temporary files left behind: %v", run.tmpLeft)
	}

	if err := os.WriteFile(filepath.Join(helperDir, "darwin-amd64"), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	run = runBootstrap(t, script, "Darwin", "x86_64", helperDir)
	if run.exitCode != 1 || run.record != "" || !strings.Contains(run.out, "checksum mismatch") || len(run.tmpLeft) != 0 {
		t.Fatalf("tampered run: exit=%d record=%q out=%s left=%v", run.exitCode, run.record, run.out, run.tmpLeft)
	}

	run = runBootstrap(t, script, "FreeBSD", "riscv64", helperDir)
	if run.exitCode != 1 || !strings.Contains(run.out, "freebsd/riscv64") || !strings.Contains(run.out, "linux/amd64") || len(run.tmpLeft) != 0 {
		t.Fatalf("unsupported run: exit=%d out=%s", run.exitCode, run.out)
	}
}

func TestUnavailableBootstrapIsGeneric(t *testing.T) {
	script := renderUnavailableBootstrap()
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 || !strings.Contains(string(out), "unavailable") {
		t.Fatalf("unavailable script: %v %s", err, out)
	}
}

func TestBootstrapQuotesValues(t *testing.T) {
	script := renderBootstrap("https://kandev.example.com/it's", "k7dm2x", nil)
	if !strings.Contains(script, `'https://kandev.example.com/it'\''s'`) {
		t.Fatalf("pairing URL is not shell-quoted:\n%s", script)
	}
}
