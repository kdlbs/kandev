package agents

import (
	"context"
	"os/exec"
	"time"

	"github.com/kandev/kandev/internal/agent/usage"
	"github.com/kandev/kandev/pkg/agent"
)

const (
	codexAppServerPackage = "@openai/codex"
	// Reviewed native app-server floor. It shares the ephemeral credential
	// store setting with the ACP bridge and is audited independently because
	// the native launch and thread resume paths differ from ACP.
	codexAppServerMinRuntimeVersion = "0.172.0"
)

var (
	_ Agent                  = (*CodexAppServer)(nil)
	_ InferenceAgent         = (*CodexAppServer)(nil)
	_ ManagedNPMRuntimeAgent = (*CodexAppServer)(nil)
	_ StoredProfilePreserver = (*CodexAppServer)(nil)
	_ StateSpecAgent         = (*CodexAppServer)(nil)
)

// CodexAppServer is the native app-server agent. Its registered descriptor
// remains available for stored-profile reads while the feature is disabled.
type CodexAppServer struct {
	enabled bool
}

func NewCodexAppServer(enabled bool) *CodexAppServer {
	return &CodexAppServer{enabled: enabled}
}

func (a *CodexAppServer) ID() string          { return "codex-app-server" }
func (a *CodexAppServer) Name() string        { return "OpenAI Codex app-server" }
func (a *CodexAppServer) DisplayName() string { return "Codex app server" }
func (a *CodexAppServer) Description() string {
	return "OpenAI Codex using its native app-server protocol."
}
func (a *CodexAppServer) Enabled() bool                                    { return a.enabled }
func (a *CodexAppServer) PreserveStoredProfilesWhenDisabled() bool         { return true }
func (a *CodexAppServer) DisplayOrder() int                                { return 3 }
func (a *CodexAppServer) Logo(_ LogoVariant) []byte                        { return nil }
func (a *CodexAppServer) PermissionSettings() map[string]PermissionSetting { return emptyPermSettings }
func (a *CodexAppServer) BillingType() usage.BillingType                   { return codexBillingType() }
func (a *CodexAppServer) ManagedNPMRuntime() ManagedNPMRuntimeSpec {
	return newManagedNPMRuntimeSpec(codexAppServerPackage, "app-server")
}
func (a *CodexAppServer) BuildCommand(opts CommandOptions) Command {
	return a.ManagedNPMRuntime().RuntimeCommand(opts.ManagedRuntimeVersion)
}

func (a *CodexAppServer) InferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		Supported: true,
		Protocol:  agent.ProtocolCodexAppServer,
		Command:   a.ManagedNPMRuntime().RuntimeCommand(""),
	}
}

func (a *CodexAppServer) IsInstalled(ctx context.Context) (*DiscoveryResult, error) {
	result, err := Detect(ctx, WithCommand("npx"))
	if err != nil {
		return result, err
	}
	result.SupportsMCP = true
	result.Capabilities = DiscoveryCapabilities{SupportsSessionResume: true}
	return result, nil
}

func (a *CodexAppServer) Runtime() *RuntimeConfig {
	canRecover := true
	return &RuntimeConfig{
		Image:           "kandev/multi-agent",
		Tag:             "latest",
		Cmd:             a.ManagedNPMRuntime().CachedCommand(),
		WorkingDir:      "{workspace}",
		RequiredEnv:     []string{"OPENAI_API_KEY"},
		Env:             map[string]string{},
		Mounts:          []MountTemplate{{Source: "{workspace}", Target: "/workspace"}},
		ResourceLimits:  ResourceLimits{MemoryMB: 4096, CPUCores: 2, Timeout: time.Hour},
		Protocol:        agent.ProtocolCodexAppServer,
		ProjectSkillDir: ".agents/skills",
		UserSkillDir:    ".codex/skills",
		SessionConfig: SessionConfig{
			LiveSessionLoad:     true,
			NativeSessionResume: true,
			CanRecover:          &canRecover,
			SessionDirTemplate:  "{home}/.codex",
			SessionDirTarget:    "/root/.codex",
		},
	}
}

func (a *CodexAppServer) RemoteAuth() *RemoteAuth {
	return &RemoteAuth{Methods: []RemoteAuthMethod{
		{
			Type:  remoteAuthMethodTypeFiles,
			Label: remoteAuthLabelCopyFiles,
			SourceFiles: map[string][]string{
				"darwin": {".codex/auth.json"},
				"linux":  {".codex/auth.json"},
			},
			TargetRelDir: ".codex",
		},
		{Type: "env", EnvVar: "OPENAI_API_KEY"},
	}}
}

// StateSpec keeps the native app-server credential store ephemeral while
// allowing API-key delivery to use a durable CODEX_HOME. The ACP gateway route
// is not part of the native protocol; only the API key is qualified here.
func (a *CodexAppServer) StateSpec() *AgentStateSpec {
	return &AgentStateSpec{
		StateSubdir:           "codex",
		StateEnvVar:           "CODEX_HOME",
		CredentialEnvVars:     []string{"OPENAI_API_KEY"},
		DurableSafeDeliveries: []string{StateDeliveryAPIKey},
		StateConfigRelPath:    "config.toml",
		StateConfigKey:        "cli_auth_credentials_store",
		StateConfigValue:      codexEphemeralAuthStore,
		EphemeralStoreConfig:  mergeCodexEphemeralAuthStore,
		RuntimePackage:        codexAppServerPackage,
		MinRuntimeVersion:     codexAppServerMinRuntimeVersion,
	}
}

func (a *CodexAppServer) PortableConfig() *PortableConfig {
	return &PortableConfig{Bundles: []PortableConfigBundle{{
		ID:    "codex.config",
		Label: "Copy Codex configuration",
		Files: []PortableConfigFile{{
			SourcePaths: map[string]string{
				"darwin":  ".codex/config.toml",
				"linux":   ".codex/config.toml",
				"windows": ".codex/config.toml",
			},
			TargetPath: ".codex/config.toml",
		}},
	}}}
}

func (a *CodexAppServer) LoginCommand() *LoginCommand {
	if _, err := exec.LookPath("codex"); err == nil {
		return &LoginCommand{Cmd: []string{"codex", "login", "--device-auth"}, Description: "Sign in with your OpenAI account."}
	}
	if _, err := exec.LookPath("npx"); err != nil {
		return nil
	}
	args := a.BuildCommand(CommandOptions{}).Args()
	if len(args) == 0 || args[len(args)-1] != "app-server" {
		return nil
	}
	args = append(args[:len(args)-1], "login", "--device-auth")
	return &LoginCommand{Cmd: args, Description: "Sign in with your OpenAI account."}
}

func (a *CodexAppServer) InstallScript() string {
	return "npm install -g " + codexAppServerPackage
}
