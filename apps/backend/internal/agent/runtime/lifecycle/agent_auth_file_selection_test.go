package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

// TestManagedAuthFileMethodsHonorsExplicitSelection covers the Docker seeding
// policy: an explicit managed profile copies only the file methods it selected,
// while an implicit legacy profile keeps automatic seeding.
func TestManagedAuthFileMethodsHonorsExplicitSelection(t *testing.T) {
	piFileMethod := "agent:pi-acp:files:0"
	for _, tc := range []struct {
		name            string
		mode            authmode.Mode
		explicit        bool
		profileResolved bool
		profileConfig   map[string]string
		metadata        map[string]interface{}
		wantMethods     int
	}{
		{
			name:        "implicit managed keeps automatic seeding",
			mode:        authmode.Managed,
			wantMethods: 1,
		},
		{
			name:            "explicit managed file copy enabled",
			mode:            authmode.Managed,
			explicit:        true,
			profileResolved: true,
			profileConfig:   map[string]string{"remote_credentials": `["` + piFileMethod + `"]`},
			wantMethods:     1,
		},
		{
			name:            "explicit managed file copy disabled",
			mode:            authmode.Managed,
			explicit:        true,
			profileResolved: true,
			profileConfig:   map[string]string{"agent_config_bundles": `["pi.config"]`},
		},
		{
			name:            "explicit managed environment secret only",
			mode:            authmode.Managed,
			explicit:        true,
			profileResolved: true,
			profileConfig: map[string]string{
				"remote_auth_secrets": `{"agent:pi-acp:env:ANTHROPIC_API_KEY":"secret-1"}`,
			},
		},
		{
			name:            "explicit managed another agent selected",
			mode:            authmode.Managed,
			explicit:        true,
			profileResolved: true,
			profileConfig:   map[string]string{"remote_credentials": `["agent:codex-acp:files:0"]`},
		},
		{
			name:            "legacy metadata selection is honored",
			mode:            authmode.Managed,
			explicit:        true,
			profileResolved: false,
			metadata:        map[string]interface{}{"remote_credentials": `["` + piFileMethod + `"]`},
			wantMethods:     1,
		},
		{
			name: "executor mode copies nothing",
			mode: authmode.Executor,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			methods, err := managedAuthFileMethods(
				agents.NewPiACP(), tc.mode, tc.explicit, tc.profileResolved, tc.profileConfig, tc.metadata,
			)
			require.NoError(t, err)
			require.Len(t, methods, tc.wantMethods)
			if tc.wantMethods > 0 {
				require.Equal(t, piFileMethod, methods[0].MethodID)
				require.Equal(t, ".pi/agent", methods[0].TargetRelDir)
			}
		})
	}
}

// TestDockerSessionSeedHonorsExplicitManagedSelection proves the Local Docker
// wiring: disabling Copy auth files leaves the host credential out of the
// session mount while the selected bundle still arrives.
func TestDockerSessionSeedHonorsExplicitManagedSelection(t *testing.T) {
	for _, tc := range []struct {
		name          string
		explicit      bool
		profileConfig map[string]string
		wantAuth      bool
	}{
		{
			name:          "file copy enabled",
			explicit:      true,
			profileConfig: map[string]string{"remote_credentials": `["agent:pi-acp:files:0"]`},
			wantAuth:      true,
		},
		{
			name:          "file copy disabled",
			explicit:      true,
			profileConfig: map[string]string{},
		},
		{
			name:     "environment secret only",
			explicit: true,
			profileConfig: map[string]string{
				"remote_auth_secrets": `{"agent:pi-acp:env:ANTHROPIC_API_KEY":"secret-1"}`,
			},
		},
		{
			name:          "another agent selected",
			explicit:      true,
			profileConfig: map[string]string{"remote_credentials": `["agent:codex-acp:files:0"]`},
		},
		{
			name:     "implicit legacy managed",
			explicit: false,
			wantAuth: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hostHome := seedTestHostHome(t)
			writeFile(t, hostHome, ".pi/agent/auth.json", []byte(`{"anthropic":{"type":"oauth"}}`))
			writeFile(t, hostHome, ".pi/agent/settings.json", []byte(`{"theme":"dark"}`))

			dataDir := t.TempDir()
			request := &ExecutorCreateRequest{
				InstanceID:              "0123456789abcdef",
				AgentConfig:             agents.NewPiACP(),
				AgentAuthMode:           authmode.Managed,
				AgentAuthModeExplicit:   tc.explicit,
				ExecutorProfileResolved: true,
				ExecutorProfileConfig:   tc.profileConfig,
				Metadata: map[string]interface{}{
					MetadataKeyAgentConfigBundles: `["pi.config"]`,
				},
			}
			executor := &DockerExecutor{kandevHomeDir: dataDir, logger: newTestLogger()}
			require.NoError(t, executor.seedSessionDir(context.Background(), request))

			agentDir := filepath.Join(
				InstanceSessionRoot(dataDir, request.InstanceID), ".pi", "agent",
			)
			_, err := os.Stat(filepath.Join(agentDir, "auth.json"))
			if tc.wantAuth {
				require.NoError(t, err, "selected auth file must be seeded")
			} else {
				require.ErrorIs(t, err, os.ErrNotExist, "unselected auth file must not be seeded")
			}
			_, err = os.Stat(filepath.Join(agentDir, "settings.json"))
			require.NoError(t, err, "selected bundle must still be delivered")
		})
	}
}
