package process

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
)

// @covers AC-AGENTS-GROK-001.1
func TestManagerRefusesUnverifiedProviderExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX script fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "grok"), []byte("#!/bin/sh\necho other tool\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{cfg: &config.InstanceConfig{AgentType: "grok-acp", AgentArgs: []string{"grok"}}}
	err := manager.prepareFinalCommand()
	if err == nil || !strings.Contains(err.Error(), "not a supported Grok CLI") {
		t.Fatalf("error = %v, want setup guidance", err)
	}
}
