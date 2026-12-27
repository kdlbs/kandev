package process

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/logger"
	commonopencodeplugin "github.com/kandev/kandev/internal/common/opencodeplugin"
	"github.com/kandev/kandev/pkg/agent"
)

func newOpenCodePluginManager(t *testing.T, mutate func(*config.InstanceConfig)) *Manager {
	t.Helper()
	home := t.TempDir()
	work := t.TempDir()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	cfg := &config.InstanceConfig{
		HomeDir:                    home,
		WorkDir:                    work,
		SessionID:                  "session-1",
		TaskID:                     "task-1",
		Protocol:                   agent.ProtocolACP,
		AgentType:                  agents.OpenCodeACPAgentID,
		AgentEnv:                   []string{"PATH=/usr/bin", "OPENCODE_CONFIG=/home/user/opencode.json"},
		AgentBackgroundWorkEnabled: true,
		OpenCodePluginRuntime: &agentctltypes.OpenCodePluginRuntime{
			Family: "v2", Source: "managed", Version: "2.4.2",
		},
	}
	if mutate != nil {
		mutate(cfg)
	}
	manager := NewManager(cfg, log)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		manager.closeOpenCodePlugin(ctx)
	})
	return manager
}

func TestOpenCodePluginLaunchPreparesHostAndInlineConfiguration(t *testing.T) {
	manager := newOpenCodePluginManager(t, nil)
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host)
	bootstrap := host.BootstrapPath()
	require.FileExists(t, bootstrap)
	info, err := os.Stat(bootstrap)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	value := processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv)
	require.NotEmpty(t, value)
	var document map[string]any
	require.NoError(t, json.Unmarshal([]byte(value), &document))
	plugins := document["plugins"].([]any)
	require.Len(t, plugins, 1)
	entry := plugins[0].(map[string]any)
	require.Equal(t, host.ArtifactDir(), entry["package"])
	require.Equal(t, bootstrap, entry["options"].(map[string]any)["bootstrapFile"])
	require.Equal(t, "/home/user/opencode.json", processEnvValue(manager.cfg.AgentEnv, "OPENCODE_CONFIG"))

	first := host
	manager.prepareOpenCodePlugin()
	require.Same(t, first, manager.openCodePlugin(), "repeated preparation must keep one host")
	require.Equal(t, value, processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv),
		"repeated preparation must not duplicate the plugin entry")
}

func TestOpenCodePluginLaunchAcceptsStableVersionsAtOrAboveMinimum(t *testing.T) {
	for _, version := range []string{"2.2.0", "2.2.1", "2.4.2", "2.10.0"} {
		t.Run(version, func(t *testing.T) {
			manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
				cfg.OpenCodePluginRuntime.Version = version
			})
			manager.prepareOpenCodePlugin()
			require.NotNil(t, manager.openCodePlugin())
		})
	}
}

func TestOpenCodePluginEligibilityReasonFields(t *testing.T) {
	cases := []struct {
		name        string
		version     string
		wantReason  string
		wantVersion bool
	}{
		{
			name: "below minimum", version: "2.1.9",
			wantReason: commonopencodeplugin.ReasonRuntimeVersionIneligible, wantVersion: true,
		},
		{
			name: "invalid version", version: "2.4",
			wantReason: commonopencodeplugin.ReasonRuntimeVersionIneligible,
		},
		{
			name: "missing version", version: "",
			wantReason: commonopencodeplugin.ReasonRuntimeVersionMissing,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fields := openCodePluginIneligibleFields(testCase.wantReason, &agentctltypes.OpenCodePluginRuntime{
				Family: "v2", Source: "managed", Version: testCase.version,
			})
			values := make(map[string]string, len(fields))
			for _, field := range fields {
				if field.Type == zapcore.StringType {
					values[field.Key] = field.String
				}
			}
			require.Equal(t, testCase.wantReason, values["reason"])
			if testCase.wantVersion {
				require.Equal(t, testCase.version, values["version"])
			} else {
				require.NotContains(t, values, "version")
			}
		})
	}
}

func TestOpenCodePluginRuntimeSkipsNonOpenCodeWithoutReason(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.AgentType = "claude-acp"
		cfg.OpenCodePluginRuntime = nil
	})
	runtime, reason := manager.openCodePluginRuntime()
	require.Nil(t, runtime)
	require.Empty(t, reason)
}

func TestOpenCodePluginLaunchStaysOffForEveryDisabledPath(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*config.InstanceConfig)
	}{
		{name: "shared background off", mutate: func(cfg *config.InstanceConfig) { cfg.AgentBackgroundWorkEnabled = false }},
		{name: "runtime evidence missing", mutate: func(cfg *config.InstanceConfig) { cfg.OpenCodePluginRuntime = nil }},
		{name: "v1 runtime", mutate: func(cfg *config.InstanceConfig) { cfg.OpenCodePluginRuntime.Family = "v1" }},
		{name: "below minimum version", mutate: func(cfg *config.InstanceConfig) { cfg.OpenCodePluginRuntime.Version = "2.1.9" }},
		{name: "invalid version", mutate: func(cfg *config.InstanceConfig) { cfg.OpenCodePluginRuntime.Version = "2.4" }},
		{name: "missing version", mutate: func(cfg *config.InstanceConfig) { cfg.OpenCodePluginRuntime.Version = "" }},
		{name: "other provider", mutate: func(cfg *config.InstanceConfig) { cfg.AgentType = "claude-acp" }},
		{name: "other provider without runtime evidence", mutate: func(cfg *config.InstanceConfig) {
			cfg.AgentType = "claude-acp"
			cfg.OpenCodePluginRuntime = nil
		}},
		{name: "non-ACP protocol", mutate: func(cfg *config.InstanceConfig) { cfg.Protocol = "pty" }},
		{name: "utility session", mutate: func(cfg *config.InstanceConfig) { cfg.TaskID = "" }},
		{name: "stripped variable", mutate: func(cfg *config.InstanceConfig) { cfg.StripEnv = []string{openCodeConfigContentEnv} }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manager := newOpenCodePluginManager(t, testCase.mutate)
			manager.prepareOpenCodePlugin()
			require.Nil(t, manager.openCodePlugin())
			require.Empty(t, processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv))
			require.Equal(t, "/home/user/opencode.json", processEnvValue(manager.cfg.AgentEnv, "OPENCODE_CONFIG"))
		})
	}
}

func TestOpenCodePluginLaunchPreservesMalformedUserConfiguration(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.AgentEnv = append(cfg.AgentEnv, openCodeConfigContentEnv+"={not json")
	})
	manager.prepareOpenCodePlugin()
	require.Nil(t, manager.openCodePlugin(), "a conflict must not activate the integration")
	require.Equal(t, "{not json", processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv),
		"user configuration must not be erased or repaired")
}

func TestOpenCodePluginFallbackEnvironmentRestoresBaseConfiguration(t *testing.T) {
	const base = `{"plugins":["user-plugin"]}`
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.AgentEnv = append(cfg.AgentEnv, openCodeConfigContentEnv+"="+base)
	})
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host)
	oldBootstrap := host.BootstrapPath()
	injected := processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv)
	var composed map[string]any
	require.NoError(t, json.Unmarshal([]byte(injected), &composed))
	plugins, ok := composed["plugins"].([]any)
	require.True(t, ok)
	require.Len(t, plugins, 2)
	entry, ok := plugins[1].(map[string]any)
	require.True(t, ok)
	options, ok := entry["options"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, oldBootstrap, options["bootstrapFile"])
	command := &exec.Cmd{Env: []string{openCodeConfigContentEnv + "=" + injected}}
	manager.closeOpenCodePlugin(context.Background())
	manager.restoreOpenCodePluginEnvironment()
	manager.cfg.HomeDir = ""
	manager.prepareOpenCodePlugin()
	require.Nil(t, manager.openCodePlugin(), "forced preparation failure")
	manager.updateFallbackCommandPluginEnv(command)
	value, present := processEnvEntry(command.Env, openCodeConfigContentEnv)
	require.True(t, present)
	require.Equal(t, base, value)
	require.NotContains(t, value, oldBootstrap)
}

func TestOpenCodePluginLaunchCleanupRemovesPrivateFiles(t *testing.T) {
	manager := newOpenCodePluginManager(t, nil)
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host)
	bootstrap := host.BootstrapPath()
	manager.closeOpenCodePlugin(context.Background())
	require.Nil(t, manager.openCodePlugin())
	require.NoFileExists(t, bootstrap)
}

func TestOpenCodePluginLaunchContextOnlyWithoutSharedBackground(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.AgentBackgroundWorkEnabled = false
		cfg.OpenCodePluginRuntime.Version = "2.5.1"
	})
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host, "context measurements must not depend on shell inspection")
	contextRaw, err := opencodeplugin.MarshalContextWindowConfig(opencodeplugin.ContextWindowBinding{
		NativeSessionID: "session-1", NativeGeneration: 1, TurnID: "1",
	})
	require.NoError(t, err)
	require.True(t, host.SetBehaviorConfig(opencodeplugin.BehaviorContextWindow, contextRaw),
		"context-window behavior must be hosted")
	shellRaw, err := opencodeplugin.MarshalShellConfig([]opencodeplugin.Claim{pluginClaim()})
	require.NoError(t, err)
	require.False(t, host.SetBehaviorConfig(opencodeplugin.BehaviorShellOutcomes, shellRaw),
		"shell claims must not be hosted without shared background work")
	scheduledRaw, err := opencodeplugin.MarshalScheduledConfig(opencodeplugin.ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 1,
	})
	require.NoError(t, err)
	require.False(t, host.SetBehaviorConfig(opencodeplugin.BehaviorScheduledTurns, scheduledRaw),
		"scheduled observations must not be hosted without shared background work")
}

func TestOpenCodePluginLaunchContextRequiresContextCapableRuntime(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.AgentBackgroundWorkEnabled = false
		cfg.OpenCodePluginRuntime.Version = "2.4.2"
	})
	manager.prepareOpenCodePlugin()
	require.Nil(t, manager.openCodePlugin(), "no behavior qualifies on 2.4.2 without shared background work")
	require.Empty(t, processEnvValue(manager.cfg.AgentEnv, openCodeConfigContentEnv))
}
