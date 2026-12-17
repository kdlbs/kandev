package agents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sync/singleflight"

	"github.com/kandev/kandev/internal/agent/usage"
	"github.com/kandev/kandev/pkg/agent"
)

const zcodeBin = "zcode"

var (
	_ Agent                  = (*ZCodeACP)(nil)
	_ InferenceAgent         = (*ZCodeACP)(nil)
	_ ManagedNPMRuntimeAgent = (*ZCodeACP)(nil)
)

// ZCodeACP uses the community ACP bridge to drive the installed ZCode CLI.
// ZCode owns the account, model catalog and native conversation store.
type ZCodeACP struct {
	versionChecks singleflight.Group
}

func NewZCodeACP() *ZCodeACP { return &ZCodeACP{} }

func (a *ZCodeACP) ID() string              { return "zcode-acp" }
func (a *ZCodeACP) Name() string            { return "ZCode ACP Agent" }
func (a *ZCodeACP) DisplayName() string     { return "ZCode" }
func (a *ZCodeACP) Description() string     { return "ZCode (zcode-acp-server)" }
func (a *ZCodeACP) Enabled() bool           { return true }
func (a *ZCodeACP) DisplayOrder() int       { return 26 }
func (a *ZCodeACP) Logo(LogoVariant) []byte { return nil }

func (a *ZCodeACP) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	if err := ctx.Err(); err != nil {
		return &DiscoveryResult{}, err
	}
	if _, err := exec.LookPath("npx"); err != nil {
		return &DiscoveryResult{}, nil
	}
	path, err := exec.LookPath(zcodeBin)
	if err != nil {
		return &DiscoveryResult{}, nil
	}
	// Concurrent profile lookups share one expensive Node startup. The
	// bounded check can outlive an individual caller's wait.
	check := a.versionChecks.DoChan(path, func() (any, error) {
		found, _, err := runCommandCheck(context.WithoutCancel(ctx), path, commandCheckTimeout, "--version")
		return found, err
	})
	select {
	case <-ctx.Done():
		return &DiscoveryResult{}, ctx.Err()
	case result := <-check:
		if result.Err != nil || result.Val != true {
			return &DiscoveryResult{}, result.Err
		}
	}
	result := &DiscoveryResult{Available: true, MatchedPath: path, SupportsMCP: true}
	result.Capabilities.SupportsSessionResume = true
	return result, nil
}

func (a *ZCodeACP) ManagedNPMRuntime() ManagedNPMRuntimeSpec {
	return newManagedNPMRuntimeSpec("zcode-acp-server", "server", "--backend", zcodeBin)
}

func (a *ZCodeACP) BuildCommand(opts CommandOptions) Command {
	return a.ManagedNPMRuntime().ACPCommand(opts.ManagedRuntimeVersion)
}

// The bridge locates the bundled provider catalog relative to a JavaScript
// entry. An extensionless PATH link hides that directory from its resolver.
func zcodeCatalogEntry() string {
	if entry := os.Getenv("ZCODE_BIN"); entry != "" {
		return entry
	}
	path, err := exec.LookPath(zcodeBin)
	if err != nil {
		return ""
	}
	entry, err := filepath.EvalSymlinks(path)
	if err != nil || filepath.Base(entry) != "zcode.cjs" {
		return ""
	}
	return entry
}

func (a *ZCodeACP) Runtime() *RuntimeConfig {
	canRecover := true
	env := map[string]string{
		// The server alias reads the backend from the environment and defaults to yolo mode.
		"ZCODE_ACP_BACKEND": zcodeBin,
		"ZCODE_ACP_MODE":    "build",
		"ZCODE_ACP_RUNTIME": "node",
	}
	if entry := zcodeCatalogEntry(); entry != "" {
		env["ZCODE_BIN"] = entry
	}
	return &RuntimeConfig{
		Cmd:            a.ManagedNPMRuntime().CachedACPCommand(),
		WorkingDir:     "{workspace}",
		Protocol:       agent.ProtocolACP,
		ResourceLimits: DefaultResourceLimits,
		Env:            env,
		SessionConfig:  SessionConfig{NativeSessionResume: true, CanRecover: &canRecover},
	}
}

func (a *ZCodeACP) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{Supported: true, Command: a.ManagedNPMRuntime().CachedACPCommand()}
}

func (a *ZCodeACP) PermissionSettings() map[string]PermissionSetting { return emptyPermSettings }
func (a *ZCodeACP) InstallScript() string                            { return "" }
func (a *ZCodeACP) RemoteAuth() *RemoteAuth                          { return nil }
func (a *ZCodeACP) BillingType() usage.BillingType                   { return defaultBillingType() }
