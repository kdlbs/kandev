package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/pkg/agent"
)

func TestMistralVibeACPMetadata(t *testing.T) {
	a := NewMistralVibeACP()
	if a.ID() != "mistral-vibe-acp" {
		t.Errorf("ID() = %q, want mistral-vibe-acp", a.ID())
	}
	if a.DisplayName() != "Mistral Vibe" {
		t.Errorf("DisplayName() = %q, want Mistral Vibe", a.DisplayName())
	}
	if !a.Enabled() {
		t.Error("Enabled() = false, want true")
	}
	if a.Name() == "" || a.Description() == "" {
		t.Error("Name() and Description() must be non-empty")
	}
}

func TestMistralVibeACPBuildCommandLaunchesVibeACP(t *testing.T) {
	args := NewMistralVibeACP().BuildCommand(CommandOptions{}).Args()
	if len(args) != 1 || args[0] != "vibe-acp" {
		t.Errorf("BuildCommand args = %v, want [vibe-acp]", args)
	}
}

func TestMistralVibeACPRuntimeConfig(t *testing.T) {
	rt := NewMistralVibeACP().Runtime()
	if rt.Protocol != agent.ProtocolACP {
		t.Errorf("Protocol = %v, want ACP", rt.Protocol)
	}
	if args := rt.Cmd.Args(); len(args) != 1 || args[0] != "vibe-acp" {
		t.Errorf("Cmd args = %v, want [vibe-acp]", args)
	}
	if rt.WorkingDir != "{workspace}" {
		t.Errorf("WorkingDir = %q, want {workspace}", rt.WorkingDir)
	}
	if rt.SessionConfig.SessionDirTemplate != "{home}/.vibe" {
		t.Errorf("SessionDirTemplate = %q, want {home}/.vibe", rt.SessionConfig.SessionDirTemplate)
	}
	// MISTRAL_API_KEY is declared so a key held by the credential manager is
	// injected into local launches; injection skips missing values, so
	// subscription login still needs no key.
	if len(rt.RequiredEnv) != 1 || rt.RequiredEnv[0] != "MISTRAL_API_KEY" {
		t.Errorf("RequiredEnv = %#v, want [MISTRAL_API_KEY]", rt.RequiredEnv)
	}
}

// The runtime is externally owned (manual update-capability class): Kandev
// must not auto-run an installer during executor provisioning. Manual
// guidance stays available through RuntimeReleaseSource.
func TestMistralVibeACPInstallScriptDisabledForExternallyManagedRuntime(t *testing.T) {
	a := NewMistralVibeACP()
	if script := a.InstallScript(); script != "" {
		t.Errorf("InstallScript() = %q, want empty (externally owned runtime must not be auto-provisioned)", script)
	}
	if src := a.RuntimeReleaseSource(); src.GuidanceURL == "" {
		t.Error("RuntimeReleaseSource().GuidanceURL is empty, want manual install guidance to remain available")
	}
}

// Passthrough mode shows a terminal directly, so it must launch the
// interactive `vibe` TUI. `vibe-acp` speaks ACP over stdin/stdout and cannot
// accept terminal input.
func TestMistralVibeACPPassthroughUsesInteractiveVibe(t *testing.T) {
	cfg := NewMistralVibeACP().PassthroughConfig()
	if !cfg.Supported {
		t.Fatal("passthrough is not supported, want supported")
	}
	args := cfg.PassthroughCmd.Args()
	if len(args) != 1 || args[0] != "vibe" {
		t.Errorf("PassthroughCmd args = %v, want [vibe] (interactive TUI, not the ACP server binary)", args)
	}
}

func TestMistralVibeACPRuntimeReleaseSourceIsReadOnlyPyPIMetadata(t *testing.T) {
	source := NewMistralVibeACP().RuntimeReleaseSource()
	if source.GitHubRepository != "mistralai/mistral-vibe" {
		t.Errorf("GitHubRepository = %q, want mistralai/mistral-vibe", source.GitHubRepository)
	}
	if !strings.Contains(source.GuidanceURL, "pypi.org/project/mistral-vibe") {
		t.Errorf("GuidanceURL = %q, want the PyPI project page", source.GuidanceURL)
	}
	if source.NPM != "" {
		t.Errorf("NPM = %q, want empty (Vibe is not published on npm)", source.NPM)
	}
}

func TestMistralVibeACPIsInstalledDetectsBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vibe-acp")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	result, err := NewMistralVibeACP().IsInstalled(context.Background())
	if err != nil {
		t.Fatalf("IsInstalled returned error: %v", err)
	}
	if !result.Available {
		t.Error("Available = false, want true when vibe-acp is on PATH")
	}
	if !result.SupportsMCP {
		t.Error("SupportsMCP = false, want true")
	}
}

func TestMistralVibeACPIsInstalledMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	result, err := NewMistralVibeACP().IsInstalled(context.Background())
	if err != nil {
		t.Fatalf("IsInstalled returned error: %v", err)
	}
	if result.Available {
		t.Error("Available = true, want false when vibe-acp is not on PATH")
	}
}

func TestMistralVibeACPNativeRuntimeVersionProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vibe-acp")
	// Verified against vibe-acp 3.1.4: `vibe-acp --version` prints "vibe-acp 3.1.4".
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'vibe-acp 3.1.4\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	version, err := NewMistralVibeACP().ProbeNativeRuntimeVersion(context.Background())
	if err != nil {
		t.Fatalf("ProbeNativeRuntimeVersion returned error: %v", err)
	}
	if version != "3.1.4" {
		t.Errorf("version = %q, want 3.1.4", version)
	}
}

func TestMistralVibeACPNativeRuntimeVersionProbeRejectsMalformedOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vibe-acp")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'not-a-version\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := NewMistralVibeACP().ProbeNativeRuntimeVersion(context.Background()); err == nil {
		t.Error("expected error for malformed version output")
	}
}

func TestMistralVibeACPNativeRuntimeVersionProbeRejectsPrerelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vibe-acp")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'vibe-acp 3.2.0-rc1\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := NewMistralVibeACP().ProbeNativeRuntimeVersion(context.Background()); err == nil {
		t.Error("expected error for prerelease version")
	}
}

func TestMistralVibeACPNativeRuntimeVersionProbeStripsCredentials(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vibe-acp")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nif [ -n \"$MISTRAL_API_KEY\" ]; then printf 'credential-visible\\n'; else printf 'vibe-acp 3.1.4\\n'; fi\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MISTRAL_API_KEY", "sk-qualification-leak")

	version, err := NewMistralVibeACP().ProbeNativeRuntimeVersion(context.Background())
	if err != nil {
		t.Fatalf("ProbeNativeRuntimeVersion returned error: %v", err)
	}
	if version != "3.1.4" {
		t.Errorf("version = %q, want 3.1.4 (probe environment must not forward MISTRAL_API_KEY)", version)
	}
}

func TestMistralVibeACPRemoteAuthOffersMistralAPIKeyEnvOnly(t *testing.T) {
	auth := NewMistralVibeACP().RemoteAuth()
	if auth == nil || len(auth.Methods) != 1 {
		t.Fatalf("RemoteAuth methods = %+v, want exactly one env method", auth)
	}
	method := auth.Methods[0]
	if method.Type != "env" || method.EnvVar != "MISTRAL_API_KEY" {
		t.Errorf("method = %+v, want env MISTRAL_API_KEY", method)
	}
	if method.SourceFiles != nil || method.TargetRelDir != "" {
		t.Errorf("method carries file copy config %+v, want env-only so no credential file travels", method)
	}
}

func TestMistralVibeACPInferenceConfig(t *testing.T) {
	cfg := NewMistralVibeACP().InferenceConfig()
	if cfg == nil || !cfg.Supported {
		t.Fatal("InferenceConfig must be supported")
	}
	if args := cfg.Command.Args(); len(args) != 1 || args[0] != "vibe-acp" {
		t.Errorf("InferenceConfig command args = %v, want [vibe-acp]", args)
	}
}
