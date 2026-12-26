package agents

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @covers AC-AGENTS-GROK-001.1
func TestGrokLocalInstallVerifiesInstalledExecutable(t *testing.T) {
	agent := NewGrokACP()
	if !agent.SupportsLocalInstall() {
		t.Skip("requires a supported Unix host")
	}
	for _, tc := range []struct {
		name, version, channel string
		path                   func(home string) []string
		wantErr                string
	}{
		{"unified", "2.0.25 (build, public 1.0.116)", "unified", installedFirst, ""},
		{"legacy", "1.0.116", "legacy", installedFirst, "verified unified"},
		{"older grok earlier on PATH", "2.0.25", "unified", shadowedByOldGrok, "shadow"},
		{"install directory not on PATH", "2.0.25", "unified", func(string) []string { return nil }, "not on the PATH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(envHome, dir)
			path := append([]string{dir}, tc.path(dir)...)
			t.Setenv("PATH", strings.Join(append(path, "/usr/bin", "/bin"), string(os.PathListSeparator)))
			curl := `#!/bin/sh
[ "$2" = '` + grokInstallerURL + `' ] && [ "$3" = "-o" ] || exit 1
cat > "$4" <<'INSTALLER'
set -e
mkdir -p "$HOME/.local/bin"
cat > "$HOME/.local/bin/grok" <<'GROK'
#!/bin/sh
[ "$*" = "version --json" ] || exit 2
printf '%s\n' '{"currentVersion":"` + tc.version + `","channel":"` + tc.channel + `"}'
GROK
chmod +x "$HOME/.local/bin/grok"
INSTALLER
printf '%s' "$4" > "$HOME/download-path"
`
			if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0700); err != nil {
				t.Fatal(err)
			}
			var progress string
			err := agent.LocalInstall(context.Background(), func(message string) { progress = message })
			if (err != nil) != (tc.wantErr != "") || (err != nil && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("install error = %v, want %q", err, tc.wantErr)
			}
			if tc.wantErr == "" && !strings.Contains(progress, "2.0.25") {
				t.Fatalf("install output = %q", progress)
			}
			script, err := os.ReadFile(filepath.Join(dir, "download-path"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(string(script)); !os.IsNotExist(err) {
				t.Fatalf("installer cleanup = %v", err)
			}
		})
	}
}

func installedFirst(home string) []string {
	return []string{filepath.Join(home, ".local", "bin")}
}

func shadowedByOldGrok(home string) []string {
	old := filepath.Join(home, "old")
	_ = os.MkdirAll(old, 0o700)
	_ = os.WriteFile(filepath.Join(old, "grok"), []byte("#!/bin/sh\necho 1.0.116\n"), 0o700)
	return []string{old, filepath.Join(home, ".local", "bin")}
}
