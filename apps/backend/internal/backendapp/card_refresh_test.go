package backendapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/plugins"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const cardRefreshTestAuthorUUID = "c30965fd-95ee-4322-8fbb-780eb3151bc1"

type cardRefreshAuthorTaskStub struct {
	task         *taskmodels.Task
	session      *taskmodels.TaskSession
	taskErr      error
	sessionErr   error
	lastIdentity authn.Identity
}

func (s *cardRefreshAuthorTaskStub) GetTask(ctx context.Context, _ string) (*taskmodels.Task, error) {
	s.lastIdentity, _ = authn.IdentityFromContext(ctx)
	return s.task, s.taskErr
}

func (s *cardRefreshAuthorTaskStub) GetTaskSession(ctx context.Context, _ string) (*taskmodels.TaskSession, error) {
	s.lastIdentity, _ = authn.IdentityFromContext(ctx)
	return s.session, s.sessionErr
}

func (*cardRefreshAuthorTaskStub) WorkspaceDecisionByID(context.Context, string) (authz.Decision, error) {
	return authz.Denied(), nil
}

type cardRefreshAuthorAccountsStub struct{}

func (cardRefreshAuthorAccountsStub) SignInEnabled() bool { return false }
func (cardRefreshAuthorAccountsStub) ListUsers(context.Context) ([]*usermodels.User, error) {
	return nil, nil
}
func (cardRefreshAuthorAccountsStub) IdentityForUser(context.Context, string) (authn.Identity, bool) {
	return authn.Identity{}, false
}

type cardRefreshMessengerStub struct {
	ctx     context.Context
	taskID  string
	session string
	text    string
	source  string
	sent    chan string
	err     error
}

func (s *cardRefreshMessengerStub) SendMessage(
	ctx context.Context, taskID, sessionID, text, source string,
) (plugins.PluginMessageResult, error) {
	s.ctx, s.taskID, s.session, s.text, s.source = ctx, taskID, sessionID, text, source
	if s.sent != nil {
		s.sent <- text
	}
	return plugins.PluginMessageResult{Status: "queued"}, s.err
}

type cardRefreshCandidateStub struct {
	candidate plugins.DraftCandidate
}

func (s cardRefreshCandidateStub) Candidate(
	plugins.Author, string, int64, string,
) (plugins.DraftCandidate, error) {
	return s.candidate, nil
}

func newCardRefreshBackendDeps() (pluginCardRefreshDeps, *cardRefreshAuthorTaskStub) {
	externalID, _ := taskservice.NewQuickChatCreationExternalID("refresh-admin", cardRefreshTestAuthorUUID)
	tasks := &cardRefreshAuthorTaskStub{
		task:    &taskmodels.Task{ID: "task-refresh", WorkspaceID: "workspace-refresh", IsEphemeral: true, ExternalID: externalID},
		session: &taskmodels.TaskSession{ID: "session-refresh", TaskID: "task-refresh", State: taskmodels.TaskSessionStateRunning},
	}
	access := &plugins.AuthorAccess{
		Tasks: tasks, Accounts: cardRefreshAuthorAccountsStub{},
		Local: authn.Identity{UserID: "refresh-admin", Role: authn.RoleAdmin}, LoopbackOnly: true,
	}
	return pluginCardRefreshDeps{access: access, tasks: tasks}, tasks
}

func TestPluginCardRefreshCheckVerifiesOwnerAndBusyStateAsSyntheticAdmin(t *testing.T) {
	deps, tasks := newCardRefreshBackendDeps()
	author, busy, err := deps.Check(context.Background(), "task-refresh", "session-refresh")
	require.NoError(t, err)
	require.True(t, busy)
	require.Equal(t, plugins.Author{
		UserID: "refresh-admin", Synthetic: true, WorkspaceID: "workspace-refresh",
		TaskID: "task-refresh", SessionID: "session-refresh",
	}, author)
	require.True(t, tasks.lastIdentity.Synthetic)
	require.Equal(t, authn.RoleAdmin, tasks.lastIdentity.Role)

	tasks.session.State = taskmodels.TaskSessionStateWaitingForInput
	_, busy, err = deps.Check(context.Background(), "task-refresh", "session-refresh")
	require.NoError(t, err)
	require.False(t, busy)
}

func TestPluginCardRefreshCheckSeparatesTransientGoneAndRefused(t *testing.T) {
	deps, tasks := newCardRefreshBackendDeps()
	transient := errors.New("database timeout")
	tasks.sessionErr = transient
	_, _, err := deps.Check(context.Background(), "task-refresh", "session-refresh")
	require.ErrorIs(t, err, transient)

	tasks.sessionErr = taskmodels.ErrTaskSessionNotFound
	_, _, err = deps.Check(context.Background(), "task-refresh", "session-refresh")
	require.ErrorIs(t, err, plugins.ErrCardRefreshChatGone)

	tasks.sessionErr = nil
	deps.access.LoopbackOnly = false
	_, _, err = deps.Check(context.Background(), "task-refresh", "session-refresh")
	require.ErrorIs(t, err, plugins.ErrCardRefreshAccessDenied)
}

func TestPluginCardRefreshSendUsesSyntheticAdminAndScheduledSource(t *testing.T) {
	messenger := &cardRefreshMessengerStub{}
	deps := pluginCardRefreshDeps{messenger: messenger}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "viewer", Role: authn.RoleMember})
	require.NoError(t, deps.Send(ctx, "task-refresh", "session-refresh", "Update the summary"))
	identity, ok := authn.IdentityFromContext(messenger.ctx)
	require.True(t, ok)
	require.True(t, identity.Synthetic)
	require.Equal(t, authn.RoleAdmin, identity.Role)
	require.Equal(t, "task-refresh", messenger.taskID)
	require.Equal(t, "session-refresh", messenger.session)
	require.Equal(t, "Update the summary", messenger.text)
	require.Equal(t, "card-refresh", messenger.source)
}

func TestPluginCardRefreshRunDueForwardsCompletePromptToMessenger(t *testing.T) {
	deps, tasks := newCardRefreshBackendDeps()
	messenger := &cardRefreshMessengerStub{sent: make(chan string, 1)}
	deps.messenger = messenger
	tasks.session.State = taskmodels.TaskSessionStateWaitingForInput
	author := plugins.Author{
		UserID: "refresh-admin", Synthetic: true, WorkspaceID: "workspace-refresh",
		TaskID: "task-refresh", SessionID: "session-refresh",
	}
	module := []byte(`const note = useSaved("summary");`)
	digestSum := sha256.Sum256(module)
	id := "refresh-card"
	drafts := cardRefreshCandidateStub{candidate: plugins.DraftCandidate{
		ID: id, Revision: 1, Title: "Scheduled Work Summary",
		Digest: hex.EncodeToString(digestSum[:]), Module: module, AutoApply: true,
	}}
	store := plugins.NewCardStore(t.TempDir(), drafts, func(context.Context) (bool, bool, error) {
		return true, false, nil
	}, nil)
	ctx := context.Background()
	state, err := store.Apply(ctx, author, plugins.CardApplyRequest{
		RequestID: "apply-refresh", ID: id, Draft: 1, Digest: drafts.candidate.Digest,
		AutoApply: true,
	})
	require.NoError(t, err)
	require.NotNil(t, state.Pending)
	_, err = store.Allow(ctx, author, state.Pending.Operation)
	require.NoError(t, err)
	claim, err := store.Claim(ctx, author, author.SessionID, state.Pending.Operation)
	require.NoError(t, err)
	_, err = store.Entry(author, author.SessionID, claim.Operation, claim.Handle)
	require.NoError(t, err)
	_, err = store.Confirm(ctx, author, author.SessionID, claim.Operation, claim.Handle)
	require.NoError(t, err)
	_, err = store.SetRefresh(author, plugins.CardRefreshRequest{
		ID: id, EveryMinutes: intPointer(30), Instruction: "Update the summary",
	})
	require.NoError(t, err)

	runAt := time.Now().Add(31 * time.Minute)
	plugins.NewCardRefreshRunner(store, deps).RunDue(ctx, runAt)
	want := "Scheduled update of Home card \"Scheduled Work Summary\" (id " + id + ") at " +
		runAt.Format(time.RFC3339) + ".\n" +
		"Update the summary\n" +
		"Read it with read_home_card_data_kandev, then write with change_home_card_data_kandev.\n" +
		"Write even if nothing changed. Do not create, change or remove cards or tasks."
	select {
	case got := <-messenger.sent:
		require.Equal(t, want, got)
	case <-time.After(time.Second):
		t.Fatal("scheduled prompt did not reach the plugin messenger")
	}
}

type cardRefreshStarterStub struct {
	calls int
	deps  plugins.CardRefreshDeps
}

func (s *cardRefreshStarterStub) StartCardRefresh(_ context.Context, deps plugins.CardRefreshDeps) func() error {
	s.calls++
	s.deps = deps
	return func() error { return nil }
}

func TestPluginCardRefreshStartupIsWorkbenchGatedAndRegistersCleanup(t *testing.T) {
	cfg := &config.Config{}
	starter := &cardRefreshStarterStub{}
	registered := 0
	addCleanup := func(func() error) { registered++ }
	startPluginCardRefresh(context.Background(), cfg, &auth.Service{}, &taskservice.Service{},
		&cardRefreshMessengerStub{}, starter, addCleanup)
	require.Zero(t, starter.calls)
	require.Zero(t, registered)

	cfg.Features.Workbench = true
	startPluginCardRefresh(context.Background(), cfg, &auth.Service{}, &taskservice.Service{},
		&cardRefreshMessengerStub{}, starter, addCleanup)
	require.Equal(t, 1, starter.calls)
	require.Equal(t, 1, registered)
	require.NotNil(t, starter.deps)
}
