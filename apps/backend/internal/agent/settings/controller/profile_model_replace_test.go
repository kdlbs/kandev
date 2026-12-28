package controller

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/secrets"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type replaceModelUtility struct {
	recordingProfileDiscoveryUtility
	status  hostutility.Status
	err     error
	onProbe func()
	// cached is the list that a request without Refresh reads.
	cached    *hostutility.AgentCapabilities
	refreshes int
}

func (u *replaceModelUtility) ProbeProfileCapabilities(
	_ context.Context, _ string, request hostutility.ProfileCapabilityRequest,
) (hostutility.ProfileCapabilityResult, error) {
	u.called, u.request = true, request
	if request.Refresh {
		u.refreshes++
	} else if u.cached != nil {
		return hostutility.ProfileCapabilityResult{Capabilities: *u.cached}, nil
	}
	if u.onProbe != nil {
		u.onProbe()
	}
	// A failed probe still lists models, so only the status can refuse them.
	return hostutility.ProfileCapabilityResult{Capabilities: hostutility.AgentCapabilities{
		Status: u.status, LastCheckedAt: time.Now(),
		Models: []hostutility.Model{{ID: "start-v2"}, {ID: "fallback-v2"}, {ID: "opus"}},
	}}, u.err
}

type replaceModelFixture struct {
	ctrl              *Controller
	repo              store.Repository
	utility           *replaceModelUtility
	hub               *captureBroadcaster
	codexID, claudeID string
}

func newReplaceModelFixture(t *testing.T) *replaceModelFixture {
	t.Helper()
	ctrl, repo, _, codexID, claudeID := newProviderTestController(t)
	f := &replaceModelFixture{
		ctrl: ctrl, repo: repo, codexID: codexID, claudeID: claudeID,
		utility: &replaceModelUtility{status: hostutility.StatusOK}, hub: &captureBroadcaster{},
	}
	ctrl.hostUtility = f.utility
	ctrl.hub = f.hub
	ctrl.hostCLIModels = map[string]hostCLIModelEntry{"codex-acp": {
		status: hostCLIModelStatusOK, models: []hostcli.Model{{ID: "host-account-only"}, {ID: "start-v2"}},
	}}
	return f
}

func (f *replaceModelFixture) profile(t *testing.T, edit func(*models.AgentProfile)) *models.AgentProfile {
	t.Helper()
	profile := &models.AgentProfile{
		AgentID: f.codexID, Name: "Followed", Model: "start-v1", FallbackModel: "fallback-v1", Enabled: true,
		EnvVars: []models.ProfileEnvVar{{Key: "REGION", Value: "eu"}},
	}
	if edit != nil {
		edit(profile)
	}
	require.NoError(t, f.repo.CreateAgentProfile(context.Background(), profile))
	return f.saved(t, profile.ID)
}

func (f *replaceModelFixture) saved(t *testing.T, id string) *models.AgentProfile {
	t.Helper()
	profile, err := f.repo.GetAgentProfile(context.Background(), id)
	require.NoError(t, err)
	return profile
}

func startRequest(id string) ReplaceProfileModelRequest {
	return ReplaceProfileModelRequest{
		PluginID: "follower", ProfileID: id, Field: models.ProfileModelStart, Expected: "start-v1", Model: "start-v2",
	}
}

func TestReplaceProfileModel(t *testing.T) {
	for _, tc := range []struct {
		field               models.ProfileModelField
		expected, model     string
		wantStart, wantBack string
	}{
		{models.ProfileModelStart, "start-v1", "start-v2", "start-v2", "fallback-v1"},
		{models.ProfileModelFallback, "fallback-v1", "fallback-v2", "start-v1", "fallback-v2"},
	} {
		t.Run(string(tc.field), func(t *testing.T) {
			f := newReplaceModelFixture(t)
			profile := f.profile(t, nil)
			req := startRequest(profile.ID)
			req.Field, req.Expected, req.Model = tc.field, tc.expected, tc.model

			got, err := f.ctrl.ReplaceProfileModel(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, &ReplaceProfileModelResult{Outcome: ProfileModelReplaced, CurrentModel: tc.model}, got)
			saved := f.saved(t, profile.ID)
			require.Equal(t, tc.wantStart, saved.Model)
			require.Equal(t, tc.wantBack, saved.FallbackModel)
			require.Equal(t, []string{ws.ActionAgentProfileUpdated}, f.hub.actions())
			require.Equal(t, "plugin:follower:"+profile.ID, f.utility.request.Context.Scope)
			require.Equal(t, "eu", f.utility.request.Context.Env["REGION"])

			f.utility.called = false
			got, err = f.ctrl.ReplaceProfileModel(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, &ReplaceProfileModelResult{Outcome: ProfileModelUnchanged, CurrentModel: tc.model}, got)
			req.Expected, req.Model = "never-saved", "other"
			got, err = f.ctrl.ReplaceProfileModel(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, &ReplaceProfileModelResult{Outcome: ProfileModelConflict, CurrentModel: tc.model}, got)
			require.Equal(t, saved, f.saved(t, profile.ID))
			require.False(t, f.utility.called, "a settled request must not start a probe")
			require.Len(t, f.hub.actions(), 1)
		})
	}
}

func TestReplaceProfileModelKeepsChoiceMadeDuringCheck(t *testing.T) {
	for choice, want := range map[string]ProfileModelOutcome{
		"person-choice": ProfileModelConflict,
		"start-v2":      ProfileModelUnchanged,
	} {
		t.Run(choice, func(t *testing.T) {
			f := newReplaceModelFixture(t)
			profile := f.profile(t, nil)
			var chosen *models.AgentProfile
			f.utility.onProbe = func() {
				edited := f.saved(t, profile.ID)
				edited.Model, edited.Name = choice, "Renamed"
				require.NoError(t, f.repo.UpdateAgentProfile(context.Background(), edited))
				chosen = f.saved(t, profile.ID)
			}
			got, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
			require.NoError(t, err)
			require.Equal(t, &ReplaceProfileModelResult{Outcome: want, CurrentModel: choice}, got)
			require.Equal(t, chosen, f.saved(t, profile.ID))
			require.Empty(t, f.hub.actions())
		})
	}
	t.Run("deleted", func(t *testing.T) {
		f := newReplaceModelFixture(t)
		profile := f.profile(t, nil)
		f.utility.onProbe = func() { require.NoError(t, f.repo.DeleteAgentProfile(context.Background(), profile.ID)) }
		_, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
		require.ErrorIs(t, err, ErrAgentProfileNotFound)
	})
}

// The check is valid only for the settings it ran with, so any save during it
// stops the write. The same request succeeds against the new settings.
func TestReplaceProfileModelRepeatsAfterSaveDuringCheck(t *testing.T) {
	for name, edit := range map[string]func(*models.AgentProfile){
		"environment": func(p *models.AgentProfile) { p.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}} },
		"rename":      func(p *models.AgentProfile) { p.Name = "Renamed" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newReplaceModelFixture(t)
			profile := f.profile(t, nil)
			f.utility.onProbe = func() {
				edited := f.saved(t, profile.ID)
				edit(edited)
				require.NoError(t, f.repo.UpdateAgentProfile(context.Background(), edited))
			}
			got, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
			require.ErrorIs(t, err, ErrProfileChanged)
			require.Nil(t, got)
			saved := f.saved(t, profile.ID)
			require.Equal(t, "start-v1", saved.Model)
			require.Empty(t, f.hub.actions())

			f.utility.onProbe = nil
			got, err = f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
			require.NoError(t, err)
			require.Equal(t, ProfileModelReplaced, got.Outcome)
			require.Equal(t, saved.EnvVars[0].Value, f.utility.request.Context.Env["REGION"])
			require.Equal(t, saved.Name, f.saved(t, profile.ID).Name)
		})
	}
}

func TestReplaceProfileModelRechecksWhenValidationFailsDuringSave(t *testing.T) {
	for name, tc := range map[string]struct {
		edit       func(*models.AgentProfile)
		wantResult *ReplaceProfileModelResult
		wantErr    error
		wantSaved  string
	}{
		"account changed": {
			edit: func(p *models.AgentProfile) {
				p.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}
			},
			wantErr: ErrProfileChanged, wantSaved: "start-v1",
		},
		"model changed": {
			edit: func(p *models.AgentProfile) { p.Model = "person-choice" },
			wantResult: &ReplaceProfileModelResult{
				Outcome: ProfileModelConflict, CurrentModel: "person-choice",
			},
			wantSaved: "person-choice",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newReplaceModelFixture(t)
			profile := f.profile(t, nil)
			f.utility.onProbe = func() {
				edited := f.saved(t, profile.ID)
				tc.edit(edited)
				require.NoError(t, f.repo.UpdateAgentProfile(context.Background(), edited))
			}
			req := startRequest(profile.ID)
			req.Model = "not-offered"

			got, err := f.ctrl.ReplaceProfileModel(context.Background(), req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, got)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.wantResult, got)
			}
			require.Equal(t, tc.wantSaved, f.saved(t, profile.ID).Model)
			require.Empty(t, f.hub.actions())
		})
	}
}

func TestReplaceProfileModelRefreshesOldList(t *testing.T) {
	for _, tc := range []struct {
		name          string
		age           time.Duration
		model         string
		host          func(*testing.T, *replaceModelFixture, string)
		want          error
		wantOutcome   ProfileModelOutcome
		wantSaved     string
		wantRefreshes int
	}{
		{name: "newly offered", age: 2 * time.Minute, model: "start-v2",
			wantOutcome: ProfileModelReplaced, wantSaved: "start-v2", wantRefreshes: 1},
		{name: "already listed", age: 2 * time.Minute, model: "start-v1b",
			wantOutcome: ProfileModelReplaced, wantSaved: "start-v1b"},
		{name: "missing from both lists", age: 2 * time.Minute, model: "unknown",
			want: ErrProfileModelNotOffered, wantSaved: "start-v1", wantRefreshes: 1},
		{name: "recent list", age: 10 * time.Second, model: "start-v2",
			want: ErrProfileModelNotOffered, wantSaved: "start-v1"},
		{name: "refresh error", age: 2 * time.Minute, model: "start-v2",
			host: func(_ *testing.T, f *replaceModelFixture, _ string) { f.utility.err = errors.New("probe failed") },
			want: ErrProfileModelsUnavailable, wantSaved: "start-v1", wantRefreshes: 1},
		{name: "refresh finds the agent signed out", age: 2 * time.Minute, model: "unknown",
			host: func(_ *testing.T, f *replaceModelFixture, _ string) {
				f.utility.status = hostutility.StatusAuthRequired
			},
			want: ErrProfileModelsUnavailable, wantSaved: "start-v1", wantRefreshes: 1},
		{name: "choice made during the refresh", age: 2 * time.Minute, model: "start-v2",
			host: func(t *testing.T, f *replaceModelFixture, id string) {
				f.utility.onProbe = func() {
					edited := f.saved(t, id)
					edited.Model = "person-choice"
					require.NoError(t, f.repo.UpdateAgentProfile(context.Background(), edited))
				}
			},
			wantOutcome: ProfileModelConflict, wantSaved: "person-choice", wantRefreshes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReplaceModelFixture(t)
			profile := f.profile(t, nil)
			f.utility.cached = &hostutility.AgentCapabilities{
				Status: hostutility.StatusOK, LastCheckedAt: time.Now().Add(-tc.age),
				Models: []hostutility.Model{{ID: "start-v1"}, {ID: "start-v1b"}},
			}
			if tc.host != nil {
				tc.host(t, f, profile.ID)
			}
			req := startRequest(profile.ID)
			req.Model = tc.model
			got, err := f.ctrl.ReplaceProfileModel(context.Background(), req)
			require.Equal(t, tc.wantRefreshes, f.utility.refreshes)
			require.Equal(t, tc.wantSaved, f.saved(t, profile.ID).Model)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				return
			}
			require.NoError(t, err)
			require.Equal(t, &ReplaceProfileModelResult{Outcome: tc.wantOutcome, CurrentModel: tc.wantSaved}, got)
		})
	}
}

func TestReplaceProfileModelRefusals(t *testing.T) {
	unavailable := func(status hostutility.Status) func(*replaceModelFixture) {
		return func(f *replaceModelFixture) { f.utility.status = status }
	}
	for _, tc := range []struct {
		name    string
		profile func(*replaceModelFixture, *models.AgentProfile)
		host    func(*replaceModelFixture)
		request func(*ReplaceProfileModelRequest)
		want    error
	}{
		{name: "unknown field", request: func(r *ReplaceProfileModelRequest) { r.Field = "mode" }, want: ErrProfileModelRequest},
		{name: "empty expected", request: func(r *ReplaceProfileModelRequest) { r.Expected = " " }, want: ErrProfileModelRequest},
		{name: "empty model", request: func(r *ReplaceProfileModelRequest) { r.Model = "" }, want: ErrProfileModelRequest},
		{name: "missing", request: func(r *ReplaceProfileModelRequest) { r.ProfileID = "missing" }, want: ErrAgentProfileNotFound},
		{name: "workspace-owned", profile: func(_ *replaceModelFixture, p *models.AgentProfile) { p.WorkspaceID = "workspace-1" }, want: ErrAgentProfileNotFound},
		{name: "dynamic", profile: func(_ *replaceModelFixture, p *models.AgentProfile) { p.AgentID = agents.DynamicAgentID }, want: ErrProfileModelNotReplaceable},
		{name: "custom provider", profile: func(_ *replaceModelFixture, p *models.AgentProfile) {
			p.ProviderKind, p.ProviderBaseURL = models.ProviderKindOpenAICompatible, "https://provider.example/v1"
		}, want: ErrProfileModelNotReplaceable},
		{name: "exact model in terminal mode", profile: func(_ *replaceModelFixture, p *models.AgentProfile) {
			p.RequireExactModel, p.CLIPassthrough = true, true
		}, want: ErrProfileModelExactRule},
		{name: "exact alias against environment", profile: func(f *replaceModelFixture, p *models.AgentProfile) {
			p.AgentID, p.RequireExactModel = f.claudeID, true
			p.EnvVars = []models.ProfileEnvVar{{Key: claudeModelEnvVar, Value: "claude-opus-4"}}
		}, request: func(r *ReplaceProfileModelRequest) { r.Model = "opus" }, want: ErrProfileModelExactRule},
		{name: "Copilot Fusion", profile: func(f *replaceModelFixture, p *models.AgentProfile) {
			p.AgentID = agents.CopilotACPAgentID
			p.CLIFlags = []models.CLIFlag{{Flag: "--model fusion --fusion-tier standard --reasoning-effort none", Enabled: true}}
		}, want: ErrProfileModelNotReplaceable},
		{name: "only the agent-wide list offers it", request: func(r *ReplaceProfileModelRequest) { r.Model = "host-account-only" }, want: ErrProfileModelNotOffered},
		{name: "probing", host: unavailable(hostutility.StatusProbing), want: ErrProfileModelsUnavailable},
		{name: "signed out", host: unavailable(hostutility.StatusAuthRequired), want: ErrProfileModelsUnavailable},
		{name: "failed", host: unavailable(hostutility.StatusFailed), want: ErrProfileModelsUnavailable},
		{name: "not configured", host: func(f *replaceModelFixture) { f.ctrl.hostUtility = nil }, want: ErrProfileModelsUnavailable},
		{name: "probe error", host: func(f *replaceModelFixture) { f.utility.err = errors.New("exec /home/person/bin/agent") }, want: ErrProfileModelsUnavailable},
		{name: "workspace secret", profile: func(_ *replaceModelFixture, p *models.AgentProfile) {
			p.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "slot"}}
		}, want: ErrProfileModelsUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReplaceModelFixture(t)
			for _, id := range []string{agents.DynamicAgentID, agents.CopilotACPAgentID} {
				require.NoError(t, f.repo.CreateAgent(context.Background(), &models.Agent{ID: id, Name: id}))
			}
			profile := f.profile(t, func(p *models.AgentProfile) {
				if tc.profile != nil {
					tc.profile(f, p)
				}
			})
			if tc.host != nil {
				tc.host(f)
			}
			req := startRequest(profile.ID)
			if tc.request != nil {
				tc.request(&req)
			}
			got, err := f.ctrl.ReplaceProfileModel(context.Background(), req)
			require.Nil(t, got)
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, profile, f.saved(t, profile.ID))
			require.Empty(t, f.hub.actions())
		})
	}
}

// A plugin's background call carries no user, so the profile's secrets must
// resolve without one or refuse the change.
func TestReplaceProfileModelResolvesSecretsWithoutUser(t *testing.T) {
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	vault, cleanup, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	owner := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner"})
	require.NoError(t, vault.Create(owner, &secrets.SecretWithValue{
		Secret: secrets.Secret{ID: "personal", Name: "Personal"}, Value: "personal-value",
	}))

	f := newReplaceModelFixture(t)
	f.ctrl.SetSecretStore(secrets.NewUserVisibleStore(vault))
	organization := secrets.NewService(secrets.NewUserVisibleStore(vault), f.ctrl.logger)
	organization.SetAuthEnabled(func() bool { return true })
	f.ctrl.SetOrgSecretAuthority(organization)
	withSecret := func(id string) *models.AgentProfile {
		return f.profile(t, func(p *models.AgentProfile) {
			p.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", SecretID: id}}
		})
	}

	got, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(withSecret("personal").ID))
	require.NoError(t, err)
	require.Equal(t, ProfileModelReplaced, got.Outcome)
	require.Equal(t, "personal-value", f.utility.request.Context.Env["TOKEN"])

	f.utility.called = false
	for _, id := range []string{"org-secret:central", "deleted"} {
		_, err = f.ctrl.ReplaceProfileModel(context.Background(), startRequest(withSecret(id).ID))
		require.ErrorIs(t, err, ErrProfileModelsUnavailable)
		require.NotContains(t, err.Error(), id)
	}
	require.False(t, f.utility.called)
}

// Kandev restores the agent's defaults on untouched profiles at startup.
func TestReplacedProfileModelSurvivesStartupSync(t *testing.T) {
	f := newReplaceModelFixture(t)
	profile := f.profile(t, nil)
	require.False(t, profile.UserModified)
	_, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
	require.NoError(t, err)
	saved := f.saved(t, profile.ID)
	require.NoError(t, f.ctrl.updateExistingProfiles(context.Background(), []*models.AgentProfile{f.saved(t, profile.ID)},
		profileSyncParams{displayName: "Codex", defaultModel: "agent-default"}))
	require.Equal(t, saved, f.saved(t, profile.ID))
}

// Session start reads the saved profile and has no plugin dependency.
func TestReplacedProfileModelIsUsedByNextSession(t *testing.T) {
	f := newReplaceModelFixture(t)
	profile := f.profile(t, nil)
	_, err := f.ctrl.ReplaceProfileModel(context.Background(), startRequest(profile.ID))
	require.NoError(t, err)
	info, err := lifecycle.NewStoreProfileResolver(f.repo, f.ctrl.agentRegistry).ResolveProfile(context.Background(), profile.ID)
	require.NoError(t, err)
	require.Equal(t, "start-v2", info.Model)
	require.Equal(t, "fallback-v1", info.FallbackModel)
}
