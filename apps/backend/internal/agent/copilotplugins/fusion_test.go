package copilotplugins

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCopilotFusionWindowsHelpUsesNodeInsteadOfShell(t *testing.T) {
	root := t.TempDir()
	shim := filepath.Join(root, "npx.cmd")
	node := filepath.Join(root, "node.exe")
	script := filepath.Join(root, "node_modules", "npm", "bin", "npx-cli.js")
	args := []string{"@github/copilot@1.0.129", "help", "config"}
	if _, _, err := windowsSyntaxHelpExecutable(shim, args); !errors.Is(err, ErrExecutableUnavailable) {
		t.Fatalf("unqualified npm install was accepted: %v", err)
	}
	for _, path := range []string{node, script} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, launcher := range []string{shim, filepath.Join(root, "npx")} {
		executable, got, err := windowsSyntaxHelpExecutable(launcher, args)
		if err != nil || executable != node || !slices.Equal(got, append([]string{script}, args...)) {
			t.Fatalf("unexpected Windows help command: %q %v (%v)", executable, got, err)
		}
	}
}
