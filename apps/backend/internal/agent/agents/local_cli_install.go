package agents

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agent/antigravityruntime"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/proctree"
)

func nativeCLIHost() bool {
	return (runtime.GOOS == osLinux || runtime.GOOS == "darwin" || runtime.GOOS == osWindows) &&
		(runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")
}

func (*ClaudeACP) SupportsLocalInstall() bool      { return nativeCLIHost() }
func (*AntigravityACP) SupportsLocalInstall() bool { return nativeCLIHost() }

// Services may have started before the vendor created ~/.local/bin.
func claudeExecutable() string {
	const name = "claude"
	if _, err := exec.LookPath(name); err == nil {
		return name
	}
	if home, err := os.UserHomeDir(); err == nil {
		if path, err := exec.LookPath(filepath.Join(home, ".local", "bin", name)); err == nil {
			return path
		}
	}
	return name
}

func (a *ClaudeACP) LocalInstall(ctx context.Context, progress func(string)) error {
	if err := installNativeCLI(ctx, "https://claude.ai/install", progress); err != nil {
		return err
	}
	spec := a.HostCLI()
	// Installation requires a successful probe even when a failing shim prints a version.
	spec.VersionParser = hostcli.ParseVersion
	version, err := spec.DetectVersion(ctx, hostcli.ExecRunner{}, spec.Executable)
	if err != nil {
		return fmt.Errorf("verify Claude Code: check the service PATH and ~/.local/bin/claude: %w", err)
	}
	if progress != nil {
		progress("Installed Claude Code " + version)
	}
	return ctx.Err()
}

func (*AntigravityACP) LocalInstall(ctx context.Context, progress func(string)) error {
	if err := installNativeCLI(ctx, "https://antigravity.google/cli/install", progress); err != nil {
		return err
	}
	selected, err := antigravityruntime.ResolveCLI(ctx, antigravityruntime.ResolveOptions{})
	if err != nil {
		return fmt.Errorf("verify agy acp: update agy and check the service PATH: %w", err)
	}
	if progress != nil {
		progress("Installed Antigravity CLI " + selected.Version)
	}
	return ctx.Err()
}

func nativeInstallerCommand(goos string) (extension, shell string, args []string) {
	if goos == osWindows {
		// Scope the policy to this installer process. Group Policy still takes precedence.
		return ".ps1", "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-File"}
	}
	return ".sh", "bash", nil
}

func installNativeCLI(ctx context.Context, endpoint string, progress func(string)) error {
	if !nativeCLIHost() {
		return fmt.Errorf("CLI setup unavailable on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "kandev-cli-install-")
	if err != nil {
		return fmt.Errorf("create installer directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	extension, shell, args := nativeInstallerCommand(runtime.GOOS)
	script := filepath.Join(dir, "install"+extension)
	if progress != nil {
		progress("Downloading CLI installer\n")
	}
	if err := runInstallerCommand(ctx, "curl", "-q", "-fsSL", "--proto", "=https", "--max-time", "60",
		"--max-filesize", "1048576", "-o", script, endpoint+extension); err != nil {
		return fmt.Errorf("download CLI installer: %w", err)
	}
	if progress != nil {
		progress("Running CLI installer\n")
	}
	if err := runInstallerCommand(ctx, shell, append(args, script)...); err != nil {
		return fmt.Errorf("run CLI installer: %w", err)
	}
	return ctx.Err()
}

func runInstallerCommand(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	proctree.Prepare(cmd)
	var mu sync.Mutex
	var tree proctree.Tree
	cleanup := sync.OnceFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		tree.Kill(cmd)
	})
	cmd.Cancel = func() error { cleanup(); return nil }

	mu.Lock()
	if err := cmd.Start(); err != nil {
		mu.Unlock()
		return err
	}
	tree, err := proctree.Capture(cmd)
	mu.Unlock()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	defer cleanup()
	return cmd.Wait()
}
