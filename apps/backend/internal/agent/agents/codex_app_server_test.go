package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/kandev/kandev/pkg/agent"
)

func TestCodexAppServerRuntimeIdentity(t *testing.T) {
	disabled := NewCodexAppServer(false)
	if disabled.ID() != "codex-app-server" || disabled.DisplayName() != "Codex app server" {
		t.Fatalf("native identity = (%q, %q)", disabled.ID(), disabled.DisplayName())
	}
	if disabled.Enabled() {
		t.Fatal("Codex app-server must be disabled when its feature flag is off")
	}
	if !disabled.PreserveStoredProfilesWhenDisabled() {
		t.Fatal("disabled native profiles must remain readable")
	}
	if inference, ok := any(disabled).(InferenceAgent); !ok || !inference.InferenceConfig().Supported || inference.InferenceConfig().Protocol != agent.ProtocolCodexAppServer {
		t.Fatal("native Codex must expose native one-shot inference")
	}
	if _, ok := any(disabled).(OpenAICompatibleProviderAgent); ok {
		t.Fatal("native Codex must not claim OpenAI-compatible gateway support")
	}

	runtime := disabled.Runtime()
	if runtime.Protocol != agent.ProtocolCodexAppServer {
		t.Fatalf("runtime protocol = %q", runtime.Protocol)
	}
	if !runtime.SessionConfig.NativeSessionResume {
		t.Fatal("native session resume is not enabled")
	}
	codexVersion := MustDefaultManagedNPMRuntimeVersion("@openai/codex")
	want := []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "@openai/codex@" + codexVersion, "app-server"}
	if got := runtime.Cmd.Args(); !slices.Equal(got, want) {
		t.Fatalf("runtime command = %#v, want %#v", got, want)
	}
	if got := disabled.BuildCommand(CommandOptions{}).Args(); !slices.Equal(got, want) {
		t.Fatalf("agent command = %#v, want %#v", got, want)
	}
	if got := NewCodexAppServer(true).Enabled(); !got {
		t.Fatal("enabled native agent ignored the feature flag")
	}
}

func TestCodexAppServerNpxPrerequisiteProjectsSignInCommand(t *testing.T) {
	binDir := t.TempDir()
	npxPath := filepath.Join(binDir, "npx")
	if runtime.GOOS == "windows" {
		npxPath += ".exe"
	}
	if err := os.WriteFile(npxPath, []byte("npx fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	agent := NewCodexAppServer(true)
	availability, err := agent.IsInstalled(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !availability.Available || availability.MatchedPath != npxPath {
		t.Fatalf("availability = %+v, want npx launcher", availability)
	}
	login := agent.LoginCommand()
	if login == nil || len(login.Cmd) < 5 || login.Cmd[0] != "npx" ||
		!slices.Equal(login.Cmd[len(login.Cmd)-2:], []string{"login", "--device-auth"}) {
		t.Fatalf("login command = %+v, want an npx Codex sign-in command", login)
	}
	if !slices.Contains(login.Cmd, "@openai/codex@"+MustDefaultManagedNPMRuntimeVersion(codexAppServerPackage)) {
		t.Fatalf("login command = %#v, want the pinned app-server runtime package", login.Cmd)
	}
}
