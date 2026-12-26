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
	return runtime.GOOS == "linux" || runtime.GOOS == "darwin"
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
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "install.sh")
	if err := runGrokInstallerCommand(ctx, "curl", "-fsSL", grokInstallerURL, "-o", script); err != nil {
		return fmt.Errorf("download unified Grok installer: %w", err)
	}
	if err := runGrokInstallerCommand(ctx, "bash", script); err != nil {
		return fmt.Errorf("run unified Grok installer: %w", err)
	}
	version, err := detectGrokVersion(ctx, filepath.Join(homeDir, ".local", "bin", grokACPBin))
	if err != nil || !strings.HasPrefix(version, "2.") {
		return errors.New("installer did not produce a verified unified Grok runtime")
	}
	if progress != nil {
		progress("Installed Grok " + version)
	}
	return nil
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
