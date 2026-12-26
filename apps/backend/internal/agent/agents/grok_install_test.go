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
		version, channel string
		wantErr          bool
	}{
		{"2.0.25 (build, public 1.0.116)", "unified", false},
		{"1.0.116", "legacy", true},
	} {
		t.Run(tc.channel, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(envHome, dir)
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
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
			if (err != nil) != tc.wantErr {
				t.Fatalf("install error = %v, want error %v", err, tc.wantErr)
			}
			if !tc.wantErr && !strings.Contains(progress, "2.0.25") {
				t.Fatalf("install output = %q", progress)
			}
			path, err := os.ReadFile(filepath.Join(dir, "download-path"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(string(path)); !os.IsNotExist(err) {
				t.Fatalf("installer cleanup = %v", err)
			}
		})
	}
}
