package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agent/proctree"
)

const grokInstallerURL = "https://x.ai/cli/unified/install.sh"

// InstallScript is also used by remote Unix prepare scripts, so it leaves the
// installer directory on PATH in the calling shell after successful setup.
func (*GrokACP) InstallScript() string {
	return `( tmp=$(mktemp) || exit 1; trap 'rm -f "$tmp"' EXIT; curl -fsSL ` + grokInstallerURL +
		` -o "$tmp" && bash "$tmp" && version=$("$HOME/.local/bin/grok" version --json) && printf '%s\n' "$version" | grep -Eq '"currentVersion"[[:space:]]*:[[:space:]]*"2\.[0-9]+\.[0-9]+([ "])' && printf '%s\n' "$version" | grep -Eq '"channel"[[:space:]]*:[[:space:]]*"unified"' ) && export PATH="$HOME/.local/bin:$PATH"`
}

func (*GrokACP) SupportsLocalInstall() bool {
	return runtime.GOOS == osLinux || runtime.GOOS == "darwin"
}

func (a *GrokACP) LocalInstall(ctx context.Context, progress func(string)) error {
	if !a.SupportsLocalInstall() {
		return errors.New("unified Grok setup is supported on Linux and macOS")
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve Grok install location: %w", err)
	}
	dir, err := os.MkdirTemp("", "kandev-grok-install-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	script := filepath.Join(dir, "install.sh")
	if err := runGrokInstallerCommand(ctx, "curl", "-fsSL", grokInstallerURL, "-o", script); err != nil {
		return fmt.Errorf("download unified Grok installer: %w", err)
	}
	if err := runGrokInstallerCommand(ctx, "bash", script); err != nil {
		return fmt.Errorf("run unified Grok installer: %w", err)
	}
	installDir := filepath.Join(homeDir, ".local", "bin")
	version, err := detectGrokVersion(ctx, filepath.Join(installDir, grokACPBin))
	if err != nil || !strings.HasPrefix(version, "2.") {
		return errors.New("installer did not produce a verified unified Grok runtime")
	}
	if err := verifyGrokOnPath(ctx, installDir); err != nil {
		return err
	}
	if progress != nil {
		progress("Installed Grok " + version)
	}
	return nil
}

// verifyGrokOnPath checks the executable that discovery and launch will use,
// which is the first grok on PATH and not necessarily the installed one.
func verifyGrokOnPath(ctx context.Context, installDir string) error {
	path, err := exec.LookPath(grokACPBin)
	if err != nil {
		return fmt.Errorf("unified Grok is installed in %s, which is not on the PATH of the Kandev service; add it and restart Kandev", installDir)
	}
	version, err := detectGrokVersion(ctx, path)
	if err == nil && strings.HasPrefix(version, "2.") {
		return nil
	}
	return fmt.Errorf("%s shadows the unified Grok in %s; remove the older Grok or put %s first on the PATH of the Kandev service", path, installDir, installDir)
}

func runGrokInstallerCommand(ctx context.Context, name string, args ...string) error {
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
