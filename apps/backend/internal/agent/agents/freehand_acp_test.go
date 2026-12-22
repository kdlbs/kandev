package agents

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Identity, every command surface, detection, logos, and the session-dir
// template are pinned by the shared newACPAgentSpecs matrix. These cover what
// is FreeHand-specific: install, login, passthrough resume flags, permissions,
// and remote credentials.

func TestFreeHandACP_DisplayOrder(t *testing.T) {
	if got := NewFreeHandACP().DisplayOrder(); got != 25 {
		t.Errorf("DisplayOrder() = %d, want 25", got)
	}
}

func TestFreeHandACP_InstallScriptInstallsIntoFirstWritablePathDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install script is POSIX shell")
	}
	script := NewFreeHandACP().InstallScript()
	for _, needle := range []string{
		"curl -fsSL https://raw.githubusercontent.com/microsoft/FreeHand/main/install.sh",
		`UV_TOOL_BIN_DIR="$install_dir" bash "$tmp"`,
		"freehand --version",
	} {
		if !strings.Contains(script, needle) {
			t.Errorf("InstallScript missing %q", needle)
		}
	}

	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir fake bin: %v", err)
	}
	writeFakeFreeHandCurl(t, binDir)

	cmd := exec.Command("sh", "-c", script)
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + binDir + ":/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("InstallScript failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(binDir, "freehand")); err != nil {
		t.Fatalf("expected freehand binary in first writable PATH directory: %v", err)
	}
}

func TestFreeHandACP_InstallScriptPropagatesDownloadFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install script is POSIX shell")
	}
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write fake curl: %v", err)
	}
	cmd := exec.Command("sh", "-c", NewFreeHandACP().InstallScript())
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + binDir + ":/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("InstallScript succeeded after curl failure; output: %s", out)
	}
}

func TestFreeHandACP_InstallScriptIsEmptyOnWindows(t *testing.T) {
	if got := freehandInstallScript(osWindows); got != "" {
		t.Errorf("InstallScript() on Windows = %q, want empty", got)
	}
	if got := freehandInstallScript("linux"); got == "" {
		t.Error("InstallScript() on Linux is empty, want the POSIX installer")
	}
}

func TestFreeHandACP_LoginCommand(t *testing.T) {
	cmd := NewFreeHandACP().LoginCommand()
	if cmd == nil || !slices.Equal(cmd.Cmd, []string{"freehand", "login"}) {
		t.Fatalf("LoginCommand() = %+v, want freehand login", cmd)
	}
	if cmd.Description != "Sign in with your ChatGPT plan." {
		t.Errorf("LoginCommand description = %q", cmd.Description)
	}
	if len(cmd.Variants) != 0 {
		t.Errorf("LoginCommand variants = %v, want none", cmd.Variants)
	}
}

func TestFreeHandACP_PassthroughModelAndResume(t *testing.T) {
	a := NewFreeHandACP()
	cfg := a.PassthroughConfig()
	if got, want := cfg.ResumeFlag.Args(), []string{"-c"}; !slices.Equal(got, want) {
		t.Errorf("ResumeFlag = %#v, want %#v", got, want)
	}
	if got, want := cfg.SessionResumeFlag.Args(), []string{"--resume"}; !slices.Equal(got, want) {
		t.Errorf("SessionResumeFlag = %#v, want %#v", got, want)
	}

	cases := []struct {
		name string
		opts PassthroughOptions
		want []string
	}{
		{name: "model", opts: PassthroughOptions{Model: "gpt-5"}, want: []string{"freehand", "--model", "gpt-5"}},
		{name: "continue", opts: PassthroughOptions{Resume: true}, want: []string{"freehand", "-c"}},
		{name: "session", opts: PassthroughOptions{SessionID: "session-1"}, want: []string{"freehand", "--resume", "session-1"}},
		{name: "model and session", opts: PassthroughOptions{Model: "gpt-5", SessionID: "session-1"}, want: []string{"freehand", "--model", "gpt-5", "--resume", "session-1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertArgvEqual(t, "BuildPassthroughCommand", a.BuildPassthroughCommand(tc.opts).Args(), tc.want)
		})
	}
}

func TestFreeHandACP_HasNoPermissionSettings(t *testing.T) {
	if got := NewFreeHandACP().PermissionSettings(); len(got) != 0 {
		t.Errorf("PermissionSettings() = %v, want empty", got)
	}
}

func TestFreeHandACP_RemoteAuth(t *testing.T) {
	auth := NewFreeHandACP().RemoteAuth()
	if auth == nil || len(auth.Methods) != 3 {
		t.Fatalf("RemoteAuth() = %+v, want files + two env methods", auth)
	}

	files := auth.Methods[0]
	if files.Type != remoteAuthMethodTypeFiles || files.TargetRelDir != ".freehand" {
		t.Errorf("Methods[0] = %+v, want files into .freehand", files)
	}
	if files.Label != "" {
		t.Errorf("files label = %q, want the default Copy auth files label", files.Label)
	}
	for _, osName := range []string{"darwin", "linux"} {
		if got, want := files.SourceFiles[osName], []string{".freehand/auth.json"}; !slices.Equal(got, want) {
			t.Errorf("SourceFiles[%s] = %#v, want %#v", osName, got, want)
		}
	}

	for i, want := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY"} {
		method := auth.Methods[i+1]
		if method.Type != "env" || method.EnvVar != want {
			t.Errorf("Methods[%d] = %+v, want env %s", i+1, method, want)
		}
	}
}

func TestFreeHandACP_SessionConfig(t *testing.T) {
	rt := NewFreeHandACP().Runtime()
	sc := rt.SessionConfig
	if !sc.NativeSessionResume || sc.CanRecover == nil || !*sc.CanRecover {
		t.Errorf("SessionConfig = %+v, want native resume and recovery", sc)
	}
	if sc.SessionDirTemplate != "{home}/.freehand" || sc.SessionDirTarget != "/root/.freehand" {
		t.Errorf("SessionConfig = %+v, want isolated .freehand home", sc)
	}
	if rt.ProjectMCPStrategy != nil {
		t.Errorf("ProjectMCPStrategy = %#v, want nil", rt.ProjectMCPStrategy)
	}
	if !rt.ModelFlag.IsEmpty() {
		t.Errorf("Runtime.ModelFlag = %#v, want none", rt.ModelFlag.Args())
	}
	if rt.ProjectSkillDir != "" {
		t.Errorf("ProjectSkillDir = %q, want none", rt.ProjectSkillDir)
	}
}

func writeFakeFreeHandCurl(t *testing.T, binDir string) {
	t.Helper()
	fakeCurl := `#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then
    shift
    out="$1"
  fi
  shift
done
cat > "$out" <<'INSTALL'
#!/bin/sh
set -eu
mkdir -p "$UV_TOOL_BIN_DIR"
cat > "$UV_TOOL_BIN_DIR/freehand" <<'FREEHAND'
#!/bin/sh
echo "freehand 0.1.0"
FREEHAND
chmod +x "$UV_TOOL_BIN_DIR/freehand"
INSTALL
`
	if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(fakeCurl), 0o755); err != nil {
		t.Fatalf("write fake curl: %v", err)
	}
}

func TestFreeHandACP_InstallScriptKeepsGlobCharactersLiteral(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install script is POSIX shell")
	}
	root := t.TempDir()
	literalDir := filepath.Join(root, "cli[1]")
	globMatchDir := filepath.Join(root, "cli1")
	for _, dir := range []string{literalDir, globMatchDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeFakeFreeHandCurl(t, literalDir)

	cmd := exec.Command("sh", "-c", NewFreeHandACP().InstallScript())
	cmd.Env = []string{
		"HOME=" + t.TempDir(),
		"PATH=" + literalDir + ":" + globMatchDir + ":/usr/bin:/bin",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("InstallScript failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(literalDir, "freehand")); err != nil {
		t.Fatalf("expected freehand in literal PATH entry %s: %v", literalDir, err)
	}
	if _, err := os.Stat(filepath.Join(globMatchDir, "freehand")); !os.IsNotExist(err) {
		t.Fatalf("installer wrote into glob expansion %s instead of the literal PATH entry", globMatchDir)
	}
}

func TestFreeHandACP_AnthropicRemoteAuthSetupSelectsProvider(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("setup script is POSIX shell")
	}
	var setup string
	for _, method := range NewFreeHandACP().RemoteAuth().Methods {
		if method.EnvVar == "ANTHROPIC_API_KEY" {
			setup = method.SetupScript
		}
	}
	if setup == "" {
		t.Fatal("ANTHROPIC_API_KEY method has no provider setup script")
	}

	run := func(t *testing.T, home string) map[string]any {
		t.Helper()
		cmd := exec.Command("bash", "-eu", "-c", setup)
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup script failed: %v\n%s", err, out)
		}
		configPath := filepath.Join(home, ".freehand", "config.json")
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("read config: %v", err)
		}
		var config map[string]any
		if err := json.Unmarshal(data, &config); err != nil {
			t.Fatalf("decode config: %v", err)
		}
		info, err := os.Stat(configPath)
		if err != nil {
			t.Fatalf("stat config: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("config permissions = %04o, want 0600", got)
		}
		return config
	}

	t.Run("creates a minimal config", func(t *testing.T) {
		config := run(t, t.TempDir())
		if got := config["provider"]; got != "anthropic" {
			t.Errorf("provider = %v, want anthropic", got)
		}
	})

	t.Run("preserves existing settings", func(t *testing.T) {
		home := t.TempDir()
		dir := filepath.Join(home, ".freehand")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir config dir: %v", err)
		}
		original := `{"provider":"openai-responses","model":"gpt-6","mcp_servers":{"docs":{"url":"https://example.test"}}}`
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(original), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		config := run(t, home)
		if got := config["provider"]; got != "anthropic" {
			t.Errorf("provider = %v, want anthropic", got)
		}
		if got := config["model"]; got != "gpt-6" {
			t.Errorf("model = %v, want preserved gpt-6", got)
		}
		servers, ok := config["mcp_servers"].(map[string]any)
		if !ok || servers["docs"] == nil {
			t.Errorf("mcp_servers = %#v, want preserved docs server", config["mcp_servers"])
		}
	})
}
