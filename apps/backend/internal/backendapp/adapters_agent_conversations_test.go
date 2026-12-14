package backendapp

import (
	"context"
	"database/sql"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type managedAdmissionAgent struct {
	agents.Agent
	id       string
	supports bool
}

func (a managedAdmissionAgent) ID() string { return a.id }

func (a managedAdmissionAgent) Runtime() *agents.RuntimeConfig {
	return &agents.RuntimeConfig{SupportsManagedToolPolicy: a.supports}
}

type managedAdmissionAgentRegistry map[string]agents.Agent

func (r managedAdmissionAgentRegistry) Get(id string) (agents.Agent, bool) {
	agent, ok := r[id]
	return agent, ok
}

type managedAdmissionProfileLookup struct {
	agents         map[string]*settingsmodels.Agent
	profileAgentID string
}

func (l managedAdmissionProfileLookup) GetAgentProfile(context.Context, string) (*settingsmodels.AgentProfile, error) {
	return &settingsmodels.AgentProfile{ID: "profile", AgentID: l.profileAgentID, Enabled: true}, nil
}

func (l managedAdmissionProfileLookup) GetAgent(_ context.Context, id string) (*settingsmodels.Agent, error) {
	agent, ok := l.agents[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return agent, nil
}

// @covers AC-PLUGINS-MANAGED-COORDINATION-002.1, AC-PLUGINS-MANAGED-COORDINATION-002.4
func TestManagedConversationAdmissionWiring(t *testing.T) {
	harness := newBootStateTestHarness(t)
	ctx := context.Background()
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "managed-wiring", Name: "Managed"}))
	store, err := state.NewStore(db.NewPool(harness.db, harness.db))
	require.NoError(t, err)
	registry := managedAdmissionAgentRegistry{
		"claude-acp": managedAdmissionAgent{id: "claude-acp", supports: true},
	}
	svc := NewAgentConversationService(harness.taskRepo,
		managedAdmissionProfileLookup{
			profileAgentID: "agent-row-1",
			agents:         map[string]*settingsmodels.Agent{"agent-row-1": {ID: "agent-row-1", Name: "claude-acp"}},
		},
		registry, store, nil)
	spec := pluginsdk.ManagedAgentConversationSpec{WorkspaceID: "managed-wiring", InstanceKey: "lead", AgentProfileID: "profile", BasePrompt: "original", ApprovalRevision: 1, ManifestDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	first, _, err := svc.EnsureManaged(ctx, "plugin", "installation", spec, "create", "digest")
	require.NoError(t, err)
	require.NoError(t, harness.taskRepo.UpdateTaskSessionState(ctx, first.SessionID, models.TaskSessionStateRunning, ""))
	spec.ExpectedRevision, spec.BasePrompt = first.Revision, "rejected"
	_, _, err = svc.EnsureManaged(ctx, "plugin", "installation", spec, "update", "update-digest")
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	task, err := harness.taskRepo.GetTask(ctx, first.TaskID)
	require.NoError(t, err)
	require.Equal(t, "original", task.Metadata["kandev.base_prompt"])
}

func TestAgentConversationProfileAdapterManagedToolPolicy(t *testing.T) {
	dynamic := agents.NewDynamicAgent()
	supported := managedAdmissionAgent{id: "claude-acp", supports: true}
	unsupported := managedAdmissionAgent{id: "codex", supports: false}

	tests := []struct {
		name         string
		profileAgent string
		agentRow     *settingsmodels.Agent
		agentErr     error
		registry     managedAdmissionAgentRegistry
		wantSupport  bool
		wantFound    bool
	}{
		{
			name: "concrete supported", profileAgent: "agent-row-1",
			agentRow:    &settingsmodels.Agent{ID: "agent-row-1", Name: "claude-acp"},
			registry:    managedAdmissionAgentRegistry{"claude-acp": supported},
			wantSupport: true, wantFound: true,
		},
		{
			name: "concrete unsupported", profileAgent: "agent-row-2",
			agentRow:    &settingsmodels.Agent{ID: "agent-row-2", Name: "codex"},
			registry:    managedAdmissionAgentRegistry{"codex": unsupported},
			wantSupport: false, wantFound: true,
		},
		{
			name: "dynamic routing", profileAgent: "agent-row-dynamic",
			agentRow:    &settingsmodels.Agent{ID: "agent-row-dynamic", Name: agents.DynamicAgentID},
			registry:    managedAdmissionAgentRegistry{agents.DynamicAgentID: dynamic},
			wantSupport: false, wantFound: true,
		},
		{
			name: "row id equals dynamic marker", profileAgent: agents.DynamicAgentID,
			agentRow:    &settingsmodels.Agent{ID: agents.DynamicAgentID, Name: "claude-acp"},
			registry:    managedAdmissionAgentRegistry{"claude-acp": supported},
			wantSupport: true, wantFound: true,
		},
		{
			name: "unknown agent row", profileAgent: "missing-agent-row",
			agentErr:    sql.ErrNoRows,
			registry:    managedAdmissionAgentRegistry{"missing": supported},
			wantSupport: false, wantFound: true,
		},
		{
			name: "registry miss", profileAgent: "agent-row-3",
			agentRow:    &settingsmodels.Agent{ID: "agent-row-3", Name: "unregistered"},
			registry:    managedAdmissionAgentRegistry{},
			wantSupport: false, wantFound: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := managedAdmissionProfileRepo{
				profile:  &settingsmodels.AgentProfile{ID: "profile", AgentID: test.profileAgent, Enabled: true},
				agent:    test.agentRow,
				agentErr: test.agentErr,
			}
			adapter := agentConversationProfileAdapter{repo: repo, registry: test.registry}
			info, found, err := adapter.GetProfile(context.Background(), "profile")
			require.NoError(t, err)
			require.Equal(t, test.wantFound, found)
			require.Equal(t, test.wantSupport, info.SupportsManagedToolPolicy)
			require.True(t, info.Enabled)
		})
	}
}

func TestAgentConversationProfileAdapterPassesProfileLookupFailures(t *testing.T) {
	adapter := agentConversationProfileAdapter{
		repo: managedAdmissionProfileRepo{
			profile:  &settingsmodels.AgentProfile{ID: "profile", AgentID: "agent-row-1", Enabled: true},
			agentErr: context.DeadlineExceeded,
		},
		registry: managedAdmissionAgentRegistry{"claude-acp": managedAdmissionAgent{id: "claude-acp", supports: true}},
	}
	_, found, err := adapter.GetProfile(context.Background(), "profile")
	require.False(t, found)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

type managedAdmissionProfileRepo struct {
	profile  *settingsmodels.AgentProfile
	agent    *settingsmodels.Agent
	agentErr error
}

func (r managedAdmissionProfileRepo) GetAgentProfile(context.Context, string) (*settingsmodels.AgentProfile, error) {
	if r.profile == nil {
		return nil, sql.ErrNoRows
	}
	return r.profile, nil
}

func (r managedAdmissionProfileRepo) GetAgent(context.Context, string) (*settingsmodels.Agent, error) {
	if r.agentErr != nil {
		return nil, r.agentErr
	}
	if r.agent == nil {
		return nil, sql.ErrNoRows
	}
	return r.agent, nil
}

var _ agentConversationAgentRegistry = managedAdmissionAgentRegistry{}
