package lifecycle

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type countingSlotSecretStore struct {
	secrets.ScopedSecretStore
	secrets.SecretTransferStore
	secrets.SharedSecretStore
	secrets.OrgSecretStore
	secrets.ValueRevisionReader
	mu                  sync.Mutex
	sharedRevisionReads int
	orgRevisionReads    int
	unscopedReads       int
}

func (s *countingSlotSecretStore) SharedSecretRevision(ctx context.Context, id, workspaceID string) (string, error) {
	s.mu.Lock()
	s.sharedRevisionReads++
	s.mu.Unlock()
	return s.SharedSecretStore.SharedSecretRevision(ctx, id, workspaceID)
}

func (s *countingSlotSecretStore) OrgSecretRevision(ctx context.Context, id, orgID string, checks ...func(context.Context, *secrets.Secret) error) (string, error) {
	s.mu.Lock()
	s.orgRevisionReads++
	s.mu.Unlock()
	return s.OrgSecretStore.OrgSecretRevision(ctx, id, orgID, checks...)
}

func (s *countingSlotSecretStore) ValueRevisions(ctx context.Context, ids []string) (map[string]string, error) {
	s.mu.Lock()
	s.unscopedReads++
	s.mu.Unlock()
	return s.ValueRevisionReader.ValueRevisions(ctx, ids)
}

func (s *countingSlotSecretStore) resetReadCounts() {
	s.mu.Lock()
	s.sharedRevisionReads, s.orgRevisionReads, s.unscopedReads = 0, 0, 0
	s.mu.Unlock()
}

func (s *countingSlotSecretStore) readCounts() [3]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return [3]int{s.sharedRevisionReads, s.orgRevisionReads, s.unscopedReads}
}

type countingSlotRuntime struct {
	*secrets.Service
	metadataErr   error
	emptyRevision bool
}

func (r *countingSlotRuntime) WorkspaceSecretRevisionForAuthorities(
	ctx context.Context,
	secretID, workspaceID, launchUserID string,
) (string, error) {
	if r.metadataErr != nil {
		return "", r.metadataErr
	}
	if r.emptyRevision {
		return "", nil
	}
	return r.Service.WorkspaceSecretRevisionForAuthorities(ctx, secretID, workspaceID, launchUserID)
}

type slotTestFixture struct {
	t        *testing.T
	manager  *Manager
	service  *secrets.Service
	runtime  *countingSlotRuntime
	store    *countingSlotSecretStore
	reader   *recoveryEnvironmentReader
	profile  *models.ExecutorProfile
	agent    *AgentProfileInfo
	task     *models.Task
	session  *models.TaskSession
	records  *memoryLaunchEnvironmentStore
	mu       sync.Mutex
	bindings map[string]string
	bindErr  map[string]error
	lookups  map[string]int
	roles    map[string]authz.WorkspaceRole
	active   map[string]bool
	idents   map[string]authn.Identity
}

func newSlotTestFixture(t *testing.T) *slotTestFixture {
	t.Helper()
	base := newRuntimeSecretOwnerManager(t)
	f := &slotTestFixture{t: t}
	rawStore := base.secretStore
	f.store = &countingSlotSecretStore{
		ScopedSecretStore:   rawStore.(secrets.ScopedSecretStore),
		SecretTransferStore: rawStore.(secrets.SecretTransferStore),
		SharedSecretStore:   rawStore.(secrets.SharedSecretStore),
		OrgSecretStore:      rawStore.(secrets.OrgSecretStore),
		ValueRevisionReader: rawStore.(secrets.ValueRevisionReader),
	}
	f.roles = map[string]authz.WorkspaceRole{
		"launcher": authz.WorkspaceRoleOwner,
		"viewer":   authz.WorkspaceRoleCollaborator,
		"other":    authz.WorkspaceRoleCollaborator,
	}
	f.active = map[string]bool{"launcher": true, "viewer": true, "other": true, "admin": true}
	f.idents = map[string]authn.Identity{
		"launcher": {UserID: "launcher", Role: authn.RoleMember, OrgID: "tenant"},
		"viewer":   {UserID: "viewer", Role: authn.RoleMember, OrgID: "tenant"},
		"other":    {UserID: "other", Role: authn.RoleMember, OrgID: "tenant"},
		"admin":    {UserID: "admin", Role: authn.RoleAdmin, OrgID: "tenant"},
	}
	f.bindings = map[string]string{}
	f.bindErr = map[string]error{}
	f.lookups = map[string]int{}
	f.profile = &models.ExecutorProfile{ID: "exec-1", EnvVars: []models.ProfileEnvVar{}}
	f.task = &models.Task{ID: "task-1", WorkspaceID: "ws-1", Metadata: map[string]interface{}{}}
	f.session = &models.TaskSession{
		ID: "session-1", TaskID: "task-1", ExecutorActorUserID: "launcher", ExecutorProfileID: "exec-1",
	}
	f.service = secrets.NewService(secrets.NewUserVisibleStore(f.store), base.logger)
	f.service.SetAuthEnabled(func() bool { return true })
	f.service.SetOrganizationsEnabled(func() bool { return true })
	f.service.SetSharedSecretAuthority(func(ctx context.Context, _ string, userID string) (authz.Decision, error) {
		if userID == "" {
			if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
				userID = identity.UserID
			}
		}
		f.mu.Lock()
		role, ok := f.roles[userID]
		active := f.active[userID]
		f.mu.Unlock()
		if !ok || !active {
			return authz.Denied(), nil
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	f.service.SetOrgIdentityResolver(func(_ context.Context, userID string) (authn.Identity, bool) {
		f.mu.Lock()
		identity, ok := f.idents[userID]
		active := f.active[userID]
		f.mu.Unlock()
		return identity, ok && active
	})
	f.runtime = &countingSlotRuntime{Service: f.service}
	f.reader = &recoveryEnvironmentReader{
		fakeExecutorProfileReader: fakeExecutorProfileReader{
			task: f.task, session: f.session,
			profiles: map[string]*models.ExecutorProfile{"exec-1": f.profile},
		},
		repositories: map[string]*models.Repository{},
	}
	f.records = &memoryLaunchEnvironmentStore{
		records: map[string][]byte{}, currentExecutionIDs: map[string]string{"session-1": "execution-1"},
	}
	f.manager = f.buildManager()
	return f
}

func (f *slotTestFixture) buildManager() *Manager {
	m := newTestManager(f.t)
	m.secretStore = f.store
	m.SetSecretRuntimeResolver(f.runtime)
	m.executorProfileReader = f.reader
	m.launchEnvironmentStore = f.records
	m.runningWriter = &launchFreshnessRunningReader{running: &models.ExecutorRunning{
		SessionID: "session-1", TaskID: "task-1", AgentExecutionID: "execution-1",
	}}
	m.workspaceProfileSlotResolver = func(_ context.Context, workspaceID, slotID string) (string, error) {
		key := workspaceID + "|" + slotID
		f.mu.Lock()
		defer f.mu.Unlock()
		f.lookups[key]++
		if err := f.bindErr[key]; err != nil {
			return "", err
		}
		target := f.bindings[key]
		if target == "" {
			return "", errors.New("unbound slot")
		}
		return target, nil
	}
	if f.agent != nil {
		f.session.AgentProfileID = "agent-1"
		m.profileResolver = &stubProfileResolver{profile: f.agent}
		m.registry = newTestRegistry()
	}
	return m
}

func (f *slotTestFixture) recreateManager() {
	f.manager = f.buildManager()
	running := f.manager.runningWriter.(*launchFreshnessRunningReader)
	if f.records.currentExecutionIDs["session-1"] != "" {
		running.running.AgentExecutionID = f.records.currentExecutionIDs["session-1"]
	}
}

func (f *slotTestFixture) contextFor(userID string) context.Context {
	f.mu.Lock()
	identity := f.idents[userID]
	f.mu.Unlock()
	return authn.WithIdentity(context.Background(), identity)
}

func (f *slotTestFixture) createShared(name, value string) string {
	f.t.Helper()
	item, err := f.service.Create(f.contextFor("launcher"), &secrets.CreateSecretRequest{
		Name: name, Value: value, Scope: secrets.ScopeWorkspace, WorkspaceID: "ws-1",
		OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators,
	})
	require.NoError(f.t, err)
	return item.ID
}

func (f *slotTestFixture) createOrg(name, value string) string {
	f.t.Helper()
	item, err := f.service.Create(f.contextFor("admin"), &secrets.CreateSecretRequest{
		Name: name, Value: value, OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg,
	})
	require.NoError(f.t, err)
	return item.ID
}

func (f *slotTestFixture) createGlobal(name, value string) string {
	f.t.Helper()
	item, err := f.service.Create(f.contextFor("launcher"), &secrets.CreateSecretRequest{Name: name, Value: value})
	require.NoError(f.t, err)
	return item.ID
}

func (f *slotTestFixture) rotateShared(secretID, value string) {
	f.t.Helper()
	_, err := f.service.UpdateWorkspaceSecret(f.contextFor("launcher"), secretID, "ws-1", &secrets.UpdateSecretRequest{Value: &value})
	require.NoError(f.t, err)
}

func (f *slotTestFixture) rotateOrg(secretID, value string) {
	f.t.Helper()
	_, err := f.service.UpdateOrgSecret(f.contextFor("admin"), secretID, &secrets.UpdateSecretRequest{Value: &value})
	require.NoError(f.t, err)
}

func (f *slotTestFixture) rotateGlobal(secretID, value string) {
	f.t.Helper()
	_, err := f.service.Update(f.contextFor("launcher"), secretID, &secrets.UpdateSecretRequest{Value: &value})
	require.NoError(f.t, err)
}

func (f *slotTestFixture) bindSlot(profile *models.ExecutorProfile, key, slot, workspaceID, target string) {
	profile.EnvVars = append(profile.EnvVars, models.ProfileEnvVar{Key: key, WorkspaceSecretSlotID: slot})
	if target != "" {
		f.bindings[workspaceID+"|"+slot] = target
	}
}

func (f *slotTestFixture) setBinding(workspaceID, slot, target string) {
	f.mu.Lock()
	if target == "" {
		delete(f.bindings, workspaceID+"|"+slot)
	} else {
		f.bindings[workspaceID+"|"+slot] = target
	}
	f.mu.Unlock()
}

func (f *slotTestFixture) resetLookups() {
	f.mu.Lock()
	f.lookups = map[string]int{}
	f.mu.Unlock()
}

func (f *slotTestFixture) lookupCount(workspaceID, slot string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lookups[workspaceID+"|"+slot]
}

func (f *slotTestFixture) setCurrentExecution(executionID string) {
	f.records.currentExecutionIDs["session-1"] = executionID
	if running, ok := f.manager.runningWriter.(*launchFreshnessRunningReader); ok {
		running.running.AgentExecutionID = executionID
	}
}

func (f *slotTestFixture) launch(executionID string) (*LaunchRequest, map[string]string) {
	f.t.Helper()
	return f.launchWithMetadata(executionID, nil)
}

func (f *slotTestFixture) launchWithMetadata(executionID string, metadata map[string]interface{}) (*LaunchRequest, map[string]string) {
	f.t.Helper()
	f.setCurrentExecution(executionID)
	definitions := executorProfileEnvironmentDefinitionsFromProfile(f.profile)
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, EnvironmentDefinitions: definitions,
		Metadata: metadata,
	}
	ctx := f.contextFor("launcher")
	env, err := f.manager.resolveStrictEnvironment(ctx, executionID, req, &testAgent{id: "test-agent", enabled: true}, f.agent)
	require.NoError(f.t, err)
	f.manager.persistLaunchEnvironmentRecord(ctx, &AgentExecution{
		ID: executionID, SessionID: "session-1", TaskEnvironmentID: "environment-1",
	}, req.launchEnvironmentRecord)
	return req, env
}

func (f *slotTestFixture) pendingRequest() TaskEnvironmentConflictRequest {
	return TaskEnvironmentConflictRequest{
		SessionID: "session-1", TaskID: "task-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, ExecutorProfileID: "exec-1",
	}
}

func (f *slotTestFixture) pending(ctx context.Context) ([]runtimeenv.KeyChange, bool, error) {
	return f.manager.TaskEnvironmentPending(ctx, "session-1", f.pendingRequest())
}

func slotChangeMap(changes []runtimeenv.KeyChange) map[string]string {
	keys := make(map[string]string, len(changes))
	for _, change := range changes {
		keys[change.Key] = change.Change
		if change.Cause != "" {
			keys[change.Key] += ":" + change.Cause
		}
	}
	return keys
}
