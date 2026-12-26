package repoclone

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
)

func TestCloneProgressPreservesRedactedStderrDiagnostic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell Git fixture")
	}
	binDir := t.TempDir()
	git := "#!/bin/sh\n" +
		strings.Repeat("printf '%s\\n' 'remote: noisy status line' >&2\n", 200) +
		`printf "%s\n" "fatal: unable to access 'https://alice:fixture-token@example.com/acme/repo.git/': SSL certificate problem: unable to get local issuer certificate" >&2
exit 128
`
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(git), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cloner := NewCloner(Config{BasePath: binDir}, ProtocolHTTPS, "", logger.Default())
	err := cloner.clone(
		WithProgress(t.Context(), func(Progress) {}),
		"https://example.com/acme/repo.git",
		filepath.Join(binDir, "repo"),
		&cloneAuth{origin: "https://example.com", username: "alice", password: "fixture-token"},
	)
	if err == nil || !strings.Contains(err.Error(), "SSL certificate problem") {
		t.Fatalf("clone error = %v, want preserved SSL certificate diagnostic", err)
	}
	if strings.Contains(err.Error(), "fixture-token") || strings.Contains(err.Error(), "alice") {
		t.Fatalf("clone error exposed credential material: %v", err)
	}
	if len(err.Error()) > maxGitDiagnosticBytes+128 {
		t.Fatalf("clone error length = %d, want bounded tail", len(err.Error()))
	}
}
