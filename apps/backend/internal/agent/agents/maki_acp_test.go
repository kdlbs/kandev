package agents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Identity, the fixed command surfaces, missing-binary detection, logos, and
// the session-dir template are pinned by the shared newACPAgentSpecs matrix.
// These cover what is Maki-specific.

// @covers AC-AGENTS-MAKI-ACP-001.2
func TestMakiACP_DetectionRequiresACPSubcommand(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("shell executable fixture is Unix-specific")
	}
	for _, tc := range []struct {
		name   string
		script string
		want   bool
	}{
		{name: "acp help answers", script: "#!/bin/sh\n[ \"$1 $2\" = \"acp --help\" ]\n", want: true},
		{name: "unrelated maki binary", script: "#!/bin/sh\n[ \"$1\" = \"--version\" ]\n", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(binDir, makiBin), []byte(tc.script), 0o755); err != nil {
				t.Fatalf("write fake maki: %v", err)
			}
			t.Setenv("PATH", binDir)

			result, err := NewMakiACP().IsInstalled(context.Background())
			if err != nil {
				t.Fatalf("IsInstalled error: %v", err)
			}
			if result.Available != tc.want || result.SupportsMCP != tc.want || result.Capabilities.SupportsSessionResume != tc.want {
				t.Errorf("IsInstalled() = %+v, want available, MCP, and resume = %t", result, tc.want)
			}
		})
	}
}

// @covers AC-AGENTS-MAKI-ACP-002.3
func TestMakiACP_PassthroughCommands(t *testing.T) {
	a := NewMakiACP()
	const model = "anthropic/claude-sonnet-5"
	for _, tc := range []struct {
		name string
		opts PassthroughOptions
		want []string
	}{
		{name: "prompt named like a subcommand", opts: PassthroughOptions{Prompt: "update"}, want: []string{"maki", "--", "update"}},
		{name: "model and flags precede the prompt", opts: PassthroughOptions{Model: model, CLIFlagTokens: []string{"--yolo"}, Prompt: "fix it"}, want: []string{"maki", "--model", model, "--yolo", "--", "fix it"}},
		{name: "continue", opts: PassthroughOptions{Resume: true}, want: []string{"maki", "-c"}},
		{name: "session", opts: PassthroughOptions{SessionID: "session-1"}, want: []string{"maki", "--resume", "session-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertArgvEqual(t, "BuildPassthroughCommand", a.BuildPassthroughCommand(tc.opts).Args(), tc.want)
		})
	}
}

// @covers AC-AGENTS-MAKI-ACP-003.1 AC-AGENTS-MAKI-ACP-003.5
func TestMakiACP_LoginCommand(t *testing.T) {
	cmd := NewMakiACP().LoginCommand()
	if cmd == nil || !slices.Equal(cmd.Cmd, makiLoginCommand(runtime.GOOS)) || cmd.Description == "" {
		t.Fatalf("LoginCommand() = %+v, want described maki auth login", cmd)
	}
	for goos, want := range map[string][]string{
		"darwin":  {"env", "-u", "XDG_STATE_HOME", "maki", "auth", "login"},
		"linux":   {"env", "-u", "XDG_STATE_HOME", "maki", "auth", "login"},
		osWindows: {"maki", "auth", "login"},
	} {
		if got := makiLoginCommand(goos); !slices.Equal(got, want) {
			t.Errorf("makiLoginCommand(%s) = %v, want %v", goos, got, want)
		}
	}
}

// Containers mount only the session directory, so copied sign-ins must land
// inside it.
//
// @covers AC-AGENTS-MAKI-ACP-003.3 AC-AGENTS-MAKI-ACP-003.4
func TestMakiACP_RemoteAuthTargetsSessionDirectory(t *testing.T) {
	a := NewMakiACP()
	session := a.Runtime().SessionConfig
	if !session.NativeSessionResume || !session.SupportsRecovery() {
		t.Errorf("SessionConfig = %+v, want native resume and recovery", session)
	}
	if session.SessionDirTarget != "/root/.local/state/maki" {
		t.Errorf("SessionDirTarget = %q, want /root/.local/state/maki", session.SessionDirTarget)
	}

	auth := a.RemoteAuth()
	if auth == nil || len(auth.Methods) == 0 || auth.Methods[0].Type != remoteAuthMethodTypeFiles {
		t.Fatalf("RemoteAuth() = %+v, want a files method first", auth)
	}
	files := auth.Methods[0]
	authDir := strings.TrimPrefix(session.SessionDirTemplate, "{home}/") + "/auth"
	if files.TargetRelDir != authDir {
		t.Errorf("TargetRelDir = %q, want %q", files.TargetRelDir, authDir)
	}
	var want []string
	for _, provider := range []string{"anthropic", "openai", "google", "copilot", "xai", "zai"} {
		want = append(want, authDir+"/"+provider+".json")
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := files.SourceFiles[goos]; !slices.Equal(got, want) {
			t.Errorf("SourceFiles[%s] = %v, want %v", goos, got, want)
		}
	}

	var envVars []string
	for _, method := range auth.Methods[1:] {
		envVars = append(envVars, method.EnvVar)
	}
	if want := []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY"}; !slices.Equal(envVars, want) {
		t.Errorf("env methods = %v, want %v", envVars, want)
	}
}

// makiWorkingCurl is a fake curl whose installer honors MAKI_INSTALL_DIR.
const makiWorkingCurl = `#!/bin/sh
[ "$2" = "https://maki.sh/install.sh" ] && [ "$3" = "-o" ] || exit 1
cat > "$4" <<'INSTALL'
printf '#!/bin/sh\n[ "$1 $2" = "acp --help" ]\n' > "$MAKI_INSTALL_DIR/maki"
chmod +x "$MAKI_INSTALL_DIR/maki"
INSTALL
`

// @covers AC-AGENTS-MAKI-ACP-003.2
func TestMakiACP_InstallScript(t *testing.T) {
	if got := makiInstallScript(osWindows); got != "" {
		t.Errorf("InstallScript() on Windows = %q, want empty", got)
	}
	if runtime.GOOS == osWindows {
		t.Skip("install script is POSIX shell")
	}

	for _, tc := range []struct {
		name    string
		curl    string
		slash   string
		wantErr bool
	}{
		{name: "installs into the first writable PATH directory", curl: makiWorkingCurl},
		{name: "accepts a PATH directory with a trailing slash", curl: makiWorkingCurl, slash: "/"},
		{name: "propagates a download failure", curl: "#!/bin/sh\nexit 1\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(tc.curl), 0o755); err != nil {
				t.Fatalf("write fake curl: %v", err)
			}
			cmd := exec.Command("sh", "-c", NewMakiACP().InstallScript())
			cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=relative:" + binDir + tc.slash + ":/usr/bin:/bin"}
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantErr {
				t.Fatalf("InstallScript error = %v, want error %t\n%s", err, tc.wantErr, out)
			}
			if _, statErr := os.Stat(filepath.Join(binDir, makiBin)); (statErr != nil) != tc.wantErr {
				t.Fatalf("maki in the first writable PATH directory: %v, want missing %t", statErr, tc.wantErr)
			}
		})
	}
}

// A stale maki earlier on PATH than the install directory must fail the
// install. The installer skips read-only PATH directories, so the stale binary
// keeps shadowing the new one. Root writes to read-only directories, so this
// case is skipped when run as root.
//
// @covers AC-AGENTS-MAKI-ACP-003.2
func TestMakiACP_InstallScriptFailsWhenOlderMakiShadowsInstall(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("install script is POSIX shell")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes to read-only directories, so the stale directory would not be skipped")
	}

	shadowDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(shadowDir, makiBin), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write stale maki: %v", err)
	}
	if err := os.Chmod(shadowDir, 0o555); err != nil {
		t.Fatalf("make stale directory read-only: %v", err)
	}
	// Restore write access so t.TempDir can remove the directory.
	t.Cleanup(func() { _ = os.Chmod(shadowDir, 0o755) })

	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(makiWorkingCurl), 0o755); err != nil {
		t.Fatalf("write fake curl: %v", err)
	}
	cmd := exec.Command("sh", "-c", NewMakiACP().InstallScript())
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + shadowDir + ":" + binDir + ":/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("InstallScript succeeded while an older maki shadows the install\n%s", out)
	}
	if want := "PATH resolves maki to " + filepath.Join(shadowDir, makiBin); !strings.Contains(string(out), want) {
		t.Errorf("error output = %q, want it to name %q", out, want)
	}
}
