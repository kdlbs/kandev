package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

// TestRemoteInputsHonorExplicitManagedFileSelection covers Remote Docker's
// managed credential policy: an explicit profile copies only its selected file
// methods, while a legacy implicit profile keeps automatic seeding.
func TestRemoteInputsHonorExplicitManagedFileSelection(t *testing.T) {
	for _, tc := range []struct {
		name          string
		explicit      bool
		profileConfig map[string]string
		wantAuth      bool
	}{
		{
			name:     "file copy enabled",
			explicit: true,
			profileConfig: map[string]string{
				"agent_config_bundles": `["pi.config"]`,
				"remote_credentials":   `["agent:pi-acp:files:0"]`,
			},
			wantAuth: true,
		},
		{
			name:     "file copy disabled",
			explicit: true,
			profileConfig: map[string]string{
				"agent_config_bundles": `["pi.config"]`,
			},
		},
		{
			name:     "environment secret only",
			explicit: true,
			profileConfig: map[string]string{
				"agent_config_bundles": `["pi.config"]`,
				"remote_auth_secrets":  `{"agent:pi-acp:env:ANTHROPIC_API_KEY":"secret-1"}`,
			},
		},
		{
			name:     "another agent selected",
			explicit: true,
			profileConfig: map[string]string{
				"agent_config_bundles": `["pi.config"]`,
				"remote_credentials":   `["agent:codex-acp:files:0"]`,
			},
		},
		{
			name:     "implicit legacy managed",
			explicit: false,
			profileConfig: map[string]string{
				"agent_config_bundles": `["pi.config"]`,
			},
			wantAuth: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hostHome := seedTestHostHome(t)
			writeFile(t, hostHome, ".pi/agent/auth.json", []byte(`{"anthropic":{"type":"oauth"}}`))
			writeFile(t, hostHome, ".pi/agent/settings.json", []byte(`{"theme":"dark"}`))

			writer := &recordingArchiveWriter{}
			inputs := newRemoteInputsForTest(t, writer)
			require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", ContainerConfig{
				AgentConfig:             agents.NewPiACP(),
				AgentAuthMode:           authmode.Managed,
				AgentAuthModeExplicit:   tc.explicit,
				ExecutorProfileResolved: true,
				ExecutorProfileConfig:   tc.profileConfig,
				InstanceID:              "0123456789abcdef",
			}))

			entries := writer.entries(t)
			_, ok := entryByName(entries, "root/.pi/")
			require.True(t, ok, "managed mode must create the session directory: %v", entries)
			_, ok = entryByName(entries, "root/.pi/agent/settings.json")
			require.True(t, ok, "selected bundle must still be delivered: %v", entries)

			authEntry, hasAuth := entryByName(entries, "root/.pi/agent/auth.json")
			require.Equal(t, tc.wantAuth, hasAuth,
				"auth.json presence = %v, want %v; entries = %v", hasAuth, tc.wantAuth, entries)
			if hasAuth {
				require.Equal(t, `{"anthropic":{"type":"oauth"}}`, authEntry.body)
			}
		})
	}
}
