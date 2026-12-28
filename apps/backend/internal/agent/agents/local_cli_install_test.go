package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestLocalCLIInstall(t *testing.T) {
	if runtime.GOOS == osWindows || !nativeCLIHost() {
		t.Skip("POSIX fixture")
	}
	home := t.TempDir()
	t.Setenv(envHome, home)
	t.Setenv("PATH", home+":/usr/bin:/bin")
	curl := `#!/bin/sh
while [ "$1" != "-o" ]; do shift || exit 1; done
case "$3" in
 https://claude.ai/install.sh) name=claude ;;
 https://antigravity.google/cli/install.sh) name=agy ;;
 *) exit 2 ;;
esac
echo "name=$name" > "$2"
cat >> "$2" <<'INSTALL'
set -e
[ -z "$SKIP_INSTALL" ] || exit 0
mkdir -p "$HOME/.local/bin"
bin="$HOME/.local/bin/$name"
cat > "$bin" <<'CLI'
#!/bin/sh
case "$*" in
 --version) echo '2.1.1' ;;
 'acp --help') echo 'Flags:'; echo '  --process-per-session' ;;
 *) exit 1 ;;
esac
CLI
chmod +x "$bin"
INSTALL
exit "${DOWNLOAD_ERROR:-0}"
`
	if err := os.WriteFile(filepath.Join(home, "curl"), []byte(curl), 0700); err != nil {
		t.Fatal(err)
	}
	claude := NewClaudeACP()
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := claude.LocalInstall(cancelled, nil); err == nil {
		t.Fatal("cancelled installation succeeded")
	}
	t.Setenv("DOWNLOAD_ERROR", "1")
	if err := claude.LocalInstall(ctx, nil); err == nil || !strings.Contains(err.Error(), "download") {
		t.Fatalf("download error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatal("ran partial download")
	}
	t.Setenv("DOWNLOAD_ERROR", "0")
	t.Setenv("SKIP_INSTALL", "1")
	if err := claude.LocalInstall(ctx, nil); err == nil || !strings.Contains(err.Error(), "verify Claude") {
		t.Fatalf("missing CLI error = %v", err)
	}
	t.Setenv("SKIP_INSTALL", "")
	if err := claude.LocalInstall(ctx, nil); err != nil {
		t.Fatal(err)
	}
	found, err := NewClaudeACP().IsInstalled(ctx)
	if err != nil || !found.Available || found.MatchedPath != claude.LoginCommand().Cmd[0] || found.MatchedPath != claude.HostCLI().Executable {
		t.Fatalf("discovery = %+v, %v", found, err)
	}
	if !strings.Contains(strings.Join(claude.BuildCommand(CommandOptions{}).Args(), " "), claudeACPPackage) {
		t.Fatal("local CLI replaced the managed Claude bridge")
	}
	broken := []byte("#!/bin/sh\necho 'Node.js v16.20.2' >&2\nexit 1\n")
	if err := os.WriteFile(filepath.Join(home, "claude"), broken, 0700); err != nil {
		t.Fatal(err)
	}
	if err := claude.LocalInstall(ctx, nil); err == nil || !strings.Contains(err.Error(), "verify Claude") {
		t.Fatalf("shadowing broken Claude error = %v", err)
	}
	agy := NewAntigravityACP()
	if err := agy.LocalInstall(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "agy"), []byte("#!/bin/sh\necho 1.4.0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := agy.LocalInstall(ctx, nil); err == nil {
		t.Fatal("shadowing legacy agy was accepted")
	}
}

func TestLocalCLIInstallWindows(t *testing.T) {
	ext, shell, args := nativeInstallerCommand(osWindows)
	want := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-File"}
	if ext != ".ps1" || shell != "powershell.exe" || !slices.Equal(args, want) {
		t.Fatalf("unexpected installer command: %s %s %v", ext, shell, args)
	}
}
