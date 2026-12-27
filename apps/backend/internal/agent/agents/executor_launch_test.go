package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// @covers AC-AGENTS-GROK-001.1
func TestVerifyExecutorLaunch(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("requires POSIX script fixtures")
	}
	const cursorBuild = "2026.06.04-5fd875e"
	unified := `{"currentVersion":"2.0.25 (build, public 1.0.116)","channel":"unified"}`
	for _, tc := range []struct {
		name, agent, command, grok, cursor string
		wantErr                            bool
	}{
		{name: "unified Grok", agent: "grok-acp", command: "grok", grok: unified},
		{name: "legacy Grok", agent: "grok-acp", command: "grok", grok: "1.0.116"},
		{name: "unknown Grok", agent: "grok-acp", command: "grok", grok: "other tool", wantErr: true},
		{name: "Grok 2.x off the unified channel", agent: "grok-acp", command: "grok", grok: `{"currentVersion":"2.0.25","channel":"stable"}`, wantErr: true},
		{name: "missing Grok is left to process start", agent: "grok-acp", command: "grok"},
		{name: "host-verified path", agent: "grok-acp", command: "/opt/grok", grok: "other tool"},
		{name: "distinct Cursor", agent: "cursor-acp", command: "cursor-agent", cursor: cursorBuild},
		{name: "Cursor replaced by Grok", agent: "cursor-acp", command: "cursor-agent", cursor: "grok 2.0.25 [unified]", wantErr: true},
		{name: "other provider", agent: "codex-acp", command: "grok", grok: "other tool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			for name, output := range map[string]string{"grok": tc.grok, "cursor-agent": tc.cursor} {
				if output == "" {
					continue
				}
				script := "#!/bin/sh\nprintf '%s\\n' '" + output + "'\n"
				if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			err := VerifyExecutorLaunch(context.Background(), tc.agent, tc.command)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}
