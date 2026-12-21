package process

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/pkg/agent"
)

func TestBuildAdapterConfigDerivesStableScopedUsageIdentity(t *testing.T) {
	cases := []struct {
		name     string
		agent    string
		protocol agent.Protocol
		env      []string
	}{
		{
			name: "opencode acp", agent: "opencode-acp", protocol: agent.ProtocolACP,
			env: []string{"HOME=/tmp/synthetic-home-a", "OPENCODE_CONFIG_DIR=/tmp/opencode-config-a", "OPENAI_API_KEY=synthetic-key-a", "PATH=/usr/bin"},
		},
		{
			name: "codex app server", agent: "codex-app-server", protocol: agent.ProtocolCodexAppServer,
			env: []string{"HOME=/tmp/synthetic-home-a", "CODEX_HOME=/tmp/codex-home-a", "OPENAI_API_KEY=synthetic-key-a", "PATH=/usr/bin"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			newManager := func(workspaceID string, env []string) (*Manager, string, string) {
				base := &config.Config{
					HomeDir:  home,
					Defaults: config.InstanceDefaults{AgentCommand: "cat", WorkDir: t.TempDir()},
				}
				overrides := &config.InstanceOverrides{
					InstanceID: "host-instance", WorkspaceID: workspaceID,
					AgentType: tc.agent, Protocol: tc.protocol,
					AgentCommand: "cat", WorkDir: t.TempDir(), Env: env,
				}
				instanceCfg, err := base.NewInstanceConfig(0, overrides)
				if err != nil {
					t.Fatalf("NewInstanceConfig: %v", err)
				}
				manager := NewManager(instanceCfg, newTestLogger(t))
				if err := manager.buildAdapterConfig(); err != nil {
					t.Fatalf("buildAdapterConfig: %v", err)
				}
				t.Cleanup(func() { _ = manager.adapter.Close() })
				wantAccount, wantEpoch := shared.DeriveUsageIdentity(home, workspaceID, tc.agent, env)
				return manager, wantAccount, wantEpoch
			}

			manager, wantAccount, wantEpoch := newManager("ws-owner-a", tc.env)
			if wantAccount == "" || wantEpoch == "" {
				t.Fatal("host config produced empty derived identity")
			}
			if manager.adapterCfg.UsageAccountID != wantAccount || manager.adapterCfg.UsageCounterEpoch != wantEpoch {
				t.Fatalf("adapter config identity = %q/%q, want host-derived %q/%q",
					manager.adapterCfg.UsageAccountID, manager.adapterCfg.UsageCounterEpoch, wantAccount, wantEpoch)
			}
			sharedCfg := manager.adapterCfg.ToSharedConfig()
			if sharedCfg.UsageAccountID != wantAccount || sharedCfg.UsageCounterEpoch != wantEpoch {
				t.Fatalf("shared adapter identity = %q/%q, want host-derived %q/%q",
					sharedCfg.UsageAccountID, sharedCfg.UsageCounterEpoch, wantAccount, wantEpoch)
			}
			// A restarted process with the same host config and account scope
			// derives the identical opaque identity.
			restarted, restartedAccount, restartedEpoch := newManager("ws-owner-a", append([]string(nil), tc.env...))
			if restarted.adapterCfg.UsageAccountID != manager.adapterCfg.UsageAccountID ||
				restarted.adapterCfg.UsageCounterEpoch != manager.adapterCfg.UsageCounterEpoch {
				t.Fatalf("restart identity = %q/%q (derived %q/%q), want stable %q/%q",
					restarted.adapterCfg.UsageAccountID, restarted.adapterCfg.UsageCounterEpoch,
					restartedAccount, restartedEpoch, manager.adapterCfg.UsageAccountID, manager.adapterCfg.UsageCounterEpoch)
			}
			// Distinct workspace owners must never share an account scope.
			otherOwner, _, _ := newManager("ws-owner-b", append([]string(nil), tc.env...))
			if otherOwner.adapterCfg.UsageAccountID == manager.adapterCfg.UsageAccountID {
				t.Fatalf("distinct workspace owners shared identity %q", otherOwner.adapterCfg.UsageAccountID)
			}
		})
	}
}
