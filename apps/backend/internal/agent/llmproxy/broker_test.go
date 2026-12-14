package llmproxy

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type brokerFixture struct {
	broker *Broker
	repo   *tasksqlite.Repository
	peer   *fakeBindingPeer
	owner  llmproxy.Owner
	now    time.Time
}

func newBrokerFixture(t *testing.T) *brokerFixture {
	t.Helper()
	ctx := context.Background()
	connection, err := db.OpenSQLite(filepath.Join(t.TempDir(), "broker.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	sqlConnection := sqlx.NewDb(connection, "sqlite3")
	repo, err := tasksqlite.NewWithDB(sqlConnection, sqlConnection, logger.Default())
	if err != nil {
		t.Fatalf("new repository: %v", err)
	}
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace"}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-1", WorkspaceID: "ws-1", Title: "Task"}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 3}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:               owner.SessionID,
		TaskID:           "task-1",
		State:            models.TaskSessionStateRunning,
		AgentExecutionID: owner.ExecutionID,
		Metadata: map[string]interface{}{
			HarnessGenerationMetadataKey: owner.HarnessGeneration,
		},
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               owner.ExecutionID,
		TaskID:           "task-1",
		SessionID:        owner.SessionID,
		AgentExecutionID: owner.ExecutionID,
		Status:           models.ExecutorRunningStatusRunning,
	}); err != nil {
		t.Fatalf("create running execution: %v", err)
	}
	peer := newFakeBindingPeer()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	broker := NewBroker(BrokerConfig{
		Store:  repo,
		Routes: testRegistry(t, ""),
		Resolve: func(_ context.Context, req ResolveRequest) (llmproxy.Credential, error) {
			if req.Ref.SecretID == "expired" {
				expired := now.Add(-time.Minute)
				return llmproxy.Credential{Value: "expired-secret", ExpiresAt: &expired}, nil
			}
			return llmproxy.Credential{Value: "secret-" + req.RouteID}, nil
		},
		Logger: logger.Default(),
		Now:    func() time.Time { return now },
	})
	return &brokerFixture{broker: broker, repo: repo, peer: peer, owner: owner, now: now}
}

func testRegistry(t *testing.T, upstreamURL string) *Registry {
	t.Helper()
	if upstreamURL == "" {
		upstreamURL = "https://provider.example"
	}
	entries := []RegistryEntry{
		{
			ID:                      "/openai",
			Provider:                llmproxy.ProviderOpenAI,
			UpstreamURL:             upstreamURL,
			AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthBearer},
			DefaultAuthKind:         llmproxy.AuthBearer,
			AllowPrivateDestination: true,
		},
		{
			ID:                      "/anthropic",
			Provider:                llmproxy.ProviderAnthropic,
			UpstreamURL:             upstreamURL,
			AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthXAPIKey, llmproxy.AuthBearer},
			DefaultAuthKind:         llmproxy.AuthXAPIKey,
			AllowPrivateDestination: true,
		},
		{
			ID:                      "/gemini",
			Provider:                llmproxy.ProviderGemini,
			UpstreamURL:             upstreamURL,
			AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthGoogleAPIKey, llmproxy.AuthBearer},
			DefaultAuthKind:         llmproxy.AuthGoogleAPIKey,
			AllowPrivateDestination: true,
		},
		{
			ID:                      "/gateway/acme",
			Provider:                llmproxy.ProviderGateway,
			UpstreamURL:             upstreamURL,
			AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthBearer},
			DefaultAuthKind:         llmproxy.AuthBearer,
			AllowPrivateDestination: true,
		},
	}
	registry, err := NewRegistry(entries, nil)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	return registry
}

type fakeBindingPeer struct {
	mu            sync.Mutex
	binding       *llmproxy.Binding
	revoked       uint64
	calls         int
	failNext      error
	beforeInstall func()
	afterInstall  func()
}

func newFakeBindingPeer() *fakeBindingPeer {
	return &fakeBindingPeer{}
}

func (p *fakeBindingPeer) ProbeLLMProxyBinding(_ context.Context, owner llmproxy.Owner) (llmproxy.BindingStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.binding == nil || p.binding.Owner != owner {
		return llmproxy.BindingStatus{Generation: p.revoked}, nil
	}
	return statusForBinding(*p.binding), nil
}

func (p *fakeBindingPeer) InstallLLMProxyBinding(_ context.Context, req llmproxy.InstallRequest) (llmproxy.BindingStatus, error) {
	p.mu.Lock()
	before := p.beforeInstall
	after := p.afterInstall
	p.mu.Unlock()
	if before != nil {
		before()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failNext != nil {
		err := p.failNext
		p.failNext = nil
		return llmproxy.BindingStatus{}, err
	}
	current := uint64(0)
	if p.binding != nil {
		current = p.binding.Generation
	}
	if req.ExpectedGeneration != current {
		return llmproxy.BindingStatus{}, ErrConflict
	}
	if req.Binding.Generation <= p.revoked {
		return llmproxy.BindingStatus{}, ErrConflict
	}
	copy := req.Binding
	p.binding = &copy
	p.calls++
	if after != nil {
		p.mu.Unlock()
		after()
		p.mu.Lock()
	}
	return statusForBinding(copy), nil
}

func (p *fakeBindingPeer) RevokeLLMProxyBinding(_ context.Context, req llmproxy.RevokeRequest) (llmproxy.BindingStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.binding != nil && p.binding.Owner == req.Owner {
		p.binding = nil
	}
	if req.Generation > p.revoked {
		p.revoked = req.Generation
	}
	return llmproxy.BindingStatus{Generation: p.revoked}, nil
}

func statusForBinding(binding llmproxy.Binding) llmproxy.BindingStatus {
	status := llmproxy.BindingStatus{
		Installed:  true,
		Mode:       binding.Mode,
		Owner:      binding.Owner,
		Generation: binding.Generation,
	}
	for _, route := range binding.Routes {
		status.Routes = append(status.Routes, llmproxy.RouteStatus{
			ID: route.ID, Provider: route.Provider, AuthKind: route.AuthKind,
		})
	}
	return status
}

func (f *brokerFixture) evidence() PeerEvidence {
	return PeerEvidence{Authenticated: true, InstanceID: "instance-1", Owner: f.owner, ActorSynthetic: true}
}

func (f *brokerFixture) install(t *testing.T, generation uint64, mode llmproxy.Mode) llmproxy.BindingStatus {
	t.Helper()
	opts := InstallOptions{
		Mode:       mode,
		Generation: generation,
		Routes:     []RouteSelection{{RouteID: "/openai"}},
	}
	opts.Credentials = []CredentialRef{{RouteID: "/openai", SecretID: "static"}}
	status, err := f.broker.Install(context.Background(), f.evidence(), f.peer, opts)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	return status
}

func TestLLMProxyBrokerAuthorization(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()

	for _, state := range models.AllTaskSessionStates {
		t.Run(string(state), func(t *testing.T) {
			session, err := fixture.repo.GetTaskSession(ctx, fixture.owner.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			session.State = state
			if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
				t.Fatal(err)
			}
			_, _, err = fixture.broker.Authorize(ctx, fixture.evidence(), false)
			admitted := state == models.TaskSessionStateStarting ||
				state == models.TaskSessionStateRunning ||
				state == models.TaskSessionStateWaitingForInput
			if admitted && err != nil {
				t.Fatalf("state %s denied: %v", state, err)
			}
			if !admitted && !errors.Is(err, ErrDenied) {
				t.Fatalf("state %s error = %v, want ErrDenied", state, err)
			}
		})
	}

	session, _ := fixture.repo.GetTaskSession(ctx, fixture.owner.SessionID)
	session.State = models.TaskSessionStateRunning
	if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	wrong := fixture.evidence()
	wrong.Owner.ExecutionID = "other-exec"
	if _, _, err := fixture.broker.Authorize(ctx, wrong, false); !errors.Is(err, ErrDenied) {
		t.Fatalf("wrong execution error = %v", err)
	}
	wrong = fixture.evidence()
	wrong.Owner.HarnessGeneration = 99
	if _, _, err := fixture.broker.Authorize(ctx, wrong, false); !errors.Is(err, ErrDenied) {
		t.Fatalf("wrong generation error = %v", err)
	}
	unauthenticated := fixture.evidence()
	unauthenticated.Authenticated = false
	if _, _, err := fixture.broker.Authorize(ctx, unauthenticated, false); !errors.Is(err, ErrDenied) {
		t.Fatalf("tokenless error = %v", err)
	}
	noInstance := fixture.evidence()
	noInstance.InstanceID = ""
	if _, _, err := fixture.broker.Authorize(ctx, noInstance, false); !errors.Is(err, ErrDenied) {
		t.Fatalf("missing instance proof error = %v", err)
	}
	if err := fixture.repo.ArchiveTask(ctx, "task-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.broker.Authorize(ctx, fixture.evidence(), false); !errors.Is(err, ErrDenied) {
		t.Fatalf("archived task error = %v", err)
	}
	if _, _, err := fixture.broker.Authorize(ctx, fixture.evidence(), true); err != nil {
		t.Fatalf("archived revoke authorization: %v", err)
	}
}

func TestLLMProxyBrokerRevoke(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	status := fixture.install(t, 1, llmproxy.ModeA1Static)
	if !status.Installed || status.Generation != 1 {
		t.Fatalf("status = %+v", status)
	}
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/openai"}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "other"}},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed refs error = %v", err)
	}

	revoked, pushed, err := fixture.broker.Revoke(ctx, fixture.evidence(), fixture.peer, 2)
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if pushed != true || revoked.Installed {
		t.Fatalf("revoke result = %+v pushed=%v", revoked, pushed)
	}
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/openai"}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "static"}},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale reinstall error = %v", err)
	}
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  2,
		Routes:      []RouteSelection{{RouteID: "/openai"}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "static"}},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("generation at revocation floor error = %v", err)
	}
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  3,
		Routes:      []RouteSelection{{RouteID: "/openai"}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "static"}},
	}); err != nil {
		t.Fatalf("successor install: %v", err)
	}
}

func TestLLMProxyBrokerRevokeNext(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.install(t, 1, llmproxy.ModeA2)
	status, pushed, err := fixture.broker.RevokeNext(context.Background(), fixture.evidence(), fixture.peer)
	if err != nil {
		t.Fatalf("revoke next: %v", err)
	}
	if !pushed || status.Generation != 2 {
		t.Fatalf("revoke next = %+v pushed=%v", status, pushed)
	}
	if _, err := fixture.broker.ResolveStream(context.Background(), fixture.evidence(), "/openai"); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("post-revoke resolve error = %v", err)
	}
}

func TestLLMProxyCredentialFence(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	fixture.install(t, 1, llmproxy.ModeA1Static)

	resolveEntered := make(chan struct{})
	releaseResolve := make(chan struct{})
	fixture.broker.resolve = func(_ context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		close(resolveEntered)
		<-releaseResolve
		return llmproxy.Credential{Value: "secret-" + req.RouteID}, nil
	}
	installDone := make(chan error, 1)
	go func() {
		_, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
			Mode:        llmproxy.ModeA1Static,
			Generation:  2,
			Routes:      []RouteSelection{{RouteID: "/openai"}},
			Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "static"}},
		})
		installDone <- err
	}()
	<-resolveEntered
	if _, _, err := fixture.broker.Revoke(ctx, fixture.evidence(), fixture.peer, 3); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	close(releaseResolve)
	if err := <-installDone; !errors.Is(err, ErrConflict) {
		t.Fatalf("racing install error = %v, want conflict", err)
	}
	if fixture.peer.binding != nil {
		t.Fatal("revoked binding was resurrected")
	}
}

func TestLLMProxyBrokerRouteSecurity(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/unknown"}},
		Credentials: []CredentialRef{{RouteID: "/unknown", SecretID: "static"}},
	}); !errors.Is(err, ErrDenied) {
		t.Fatalf("unknown route error = %v", err)
	}
	if _, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA1Static,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/openai", AuthKind: llmproxy.AuthXAPIKey}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "static"}},
	}); !errors.Is(err, ErrDenied) {
		t.Fatalf("disallowed auth error = %v", err)
	}

	selections := []struct {
		routeID string
		kind    llmproxy.AuthKind
	}{
		{"/anthropic", ""},
		{"/anthropic", llmproxy.AuthBearer},
		{"/gemini", ""},
		{"/gemini", llmproxy.AuthBearer},
		{"/gateway/acme", ""},
	}
	for i, tc := range selections {
		generation := uint64(2*i + 2)
		_, err := fixture.broker.Install(ctx, fixture.evidence(), fixture.peer, InstallOptions{
			Mode:        llmproxy.ModeA1Static,
			Generation:  generation,
			Routes:      []RouteSelection{{RouteID: tc.routeID, AuthKind: tc.kind}},
			Credentials: []CredentialRef{{RouteID: tc.routeID, SecretID: "static"}},
		})
		if err != nil {
			t.Fatalf("route %s kind %s: %v", tc.routeID, tc.kind, err)
		}
		if tc.routeID == "/anthropic" {
			if fixture.peer.binding == nil || len(fixture.peer.binding.Routes) != 1 {
				t.Fatalf("missing anthropic binding")
			}
			wantKind := llmproxy.AuthXAPIKey
			if tc.kind == llmproxy.AuthBearer {
				wantKind = llmproxy.AuthBearer
			}
			if got := fixture.peer.binding.Routes[0].AuthKind; got != wantKind {
				t.Fatalf("anthropic auth kind = %q, want %q", got, wantKind)
			}
		}
		if _, _, err := fixture.broker.Revoke(ctx, fixture.evidence(), fixture.peer, generation+1); err != nil {
			t.Fatalf("revoke: %v", err)
		}
	}
}

func TestLLMProxyResumeAdmission(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	session, _ := fixture.repo.GetTaskSession(ctx, fixture.owner.SessionID)
	session.State = models.TaskSessionStateCompleted
	if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.broker.Authorize(ctx, fixture.evidence(), false); !errors.Is(err, ErrDenied) {
		t.Fatalf("terminal emit error = %v", err)
	}
	if _, _, err := fixture.broker.Authorize(ctx, fixture.evidence(), true); err != nil {
		t.Fatalf("terminal revoke authorization: %v", err)
	}

	session.State = models.TaskSessionStateStarting
	if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	status := fixture.install(t, 1, llmproxy.ModeA2)
	if !status.Installed {
		t.Fatalf("a2 install = %+v", status)
	}
	if route, err := fixture.broker.ResolveStream(ctx, fixture.evidence(), "/openai"); err != nil || route.Generation != 1 {
		t.Fatalf("starting-generation resolve = %+v, err=%v", route, err)
	}
}

func TestLLMProxyAuthRecovery(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	fixture.install(t, 1, llmproxy.ModeA2)
	if _, err := fixture.broker.ResolveStream(ctx, fixture.evidence(), "/openai"); err != nil {
		t.Fatalf("resolve before revoke: %v", err)
	}
	if _, _, err := fixture.broker.Revoke(ctx, fixture.evidence(), fixture.peer, 2); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := fixture.broker.ResolveStream(ctx, fixture.evidence(), "/openai"); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("post-revoke resolve error = %v, want auth_required", err)
	}
}

func TestLLMProxyStaleAckDoesNotOverwriteRevocation(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.install(t, 1, llmproxy.ModeA2)
	entered := make(chan struct{})
	release := make(chan struct{})
	fixture.peer.beforeInstall = func() {
		close(entered)
		<-release
	}
	installDone := make(chan error, 1)
	go func() {
		_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
			Mode:        llmproxy.ModeA2,
			Generation:  2,
			Routes:      []RouteSelection{{RouteID: "/openai"}},
			Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "secret"}},
		})
		installDone <- err
	}()
	<-entered
	if _, _, err := fixture.broker.Revoke(context.Background(), fixture.evidence(), fixture.peer, 3); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	close(release)
	if err := <-installDone; !errors.Is(err, ErrConflict) {
		t.Fatalf("stale install error = %v", err)
	}
	if _, err := fixture.broker.ResolveStream(context.Background(), fixture.evidence(), "/openai"); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("post-race resolve error = %v, want auth_required", err)
	}
}

func TestLLMProxyArchiveDuringLookupDeniesInstall(t *testing.T) {
	fixture := newBrokerFixture(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	fixture.broker.resolve = func(_ context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		close(entered)
		<-release
		return llmproxy.Credential{Value: "secret-" + req.RouteID}, nil
	}
	done := make(chan error, 1)
	go func() {
		_, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
			Mode:        llmproxy.ModeA1Static,
			Generation:  1,
			Routes:      []RouteSelection{{RouteID: "/openai"}},
			Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "secret"}},
		})
		done <- err
	}()
	<-entered
	if err := fixture.repo.ArchiveTask(context.Background(), "task-1"); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrDenied) {
		t.Fatalf("archived install error = %v", err)
	}
	if fixture.peer.calls != 0 {
		t.Fatalf("peer install calls = %d, want 0", fixture.peer.calls)
	}
}

func TestLLMProxyStreamUsesPersistedActor(t *testing.T) {
	fixture := newBrokerFixture(t)
	var gotActor string
	fixture.broker.resolve = func(_ context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		gotActor = req.ActorUserID
		return llmproxy.Credential{Value: "secret-" + req.RouteID}, nil
	}
	evidence := fixture.evidence()
	evidence.ActorUserID = "owner-1"
	evidence.ActorRole = "member"
	if _, err := fixture.broker.Install(context.Background(), evidence, fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA2,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/openai"}},
		Credentials: []CredentialRef{{RouteID: "/openai", SecretID: "secret"}},
	}); err != nil {
		t.Fatalf("install: %v", err)
	}
	// A tunnel resolves later from a different context; the persisted actor
	// scope must still be used.
	streamEvidence := fixture.evidence()
	streamEvidence.ActorUserID = ""
	if _, err := fixture.broker.ResolveStream(context.Background(), streamEvidence, "/openai"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if gotActor != "owner-1" {
		t.Fatalf("resolver actor = %q, want owner-1", gotActor)
	}
}

func TestLLMProxyReconcileAfterPeerReplacement(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.install(t, 1, llmproxy.ModeA2)
	// Simulate a replacement helper process: the peer lost its RAM binding.
	fixture.peer.mu.Lock()
	fixture.peer.binding = nil
	fixture.peer.mu.Unlock()
	if _, err := fixture.broker.Reconcile(context.Background(), fixture.evidence(), fixture.peer); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if _, err := fixture.broker.ResolveStream(context.Background(), fixture.evidence(), "/openai"); err != nil {
		t.Fatalf("resolve after reconcile: %v", err)
	}
	if _, _, err := fixture.broker.Revoke(context.Background(), fixture.evidence(), fixture.peer, 2); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := fixture.broker.Reconcile(context.Background(), fixture.evidence(), fixture.peer); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("reconcile after revoke error = %v, want auth_required", err)
	}
}

func TestLLMProxyReconcileTerminalSessionSkipsCredentialResolution(t *testing.T) {
	fixture := newBrokerFixture(t)
	ctx := context.Background()
	fixture.install(t, 1, llmproxy.ModeA2)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.owner.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	session.State = models.TaskSessionStateCompleted
	if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}

	var resolveCalls atomic.Int32
	resolve := fixture.broker.resolve
	fixture.broker.resolve = func(ctx context.Context, req ResolveRequest) (llmproxy.Credential, error) {
		resolveCalls.Add(1)
		return resolve(ctx, req)
	}
	if _, err := fixture.broker.Reconcile(ctx, fixture.evidence(), fixture.peer); !errors.Is(err, ErrDenied) {
		t.Fatalf("terminal reconcile error = %v, want denied", err)
	}
	if got := resolveCalls.Load(); got != 0 {
		t.Fatalf("credential resolutions = %d, want 0", got)
	}
}

func TestLLMProxyMetrics(t *testing.T) {
	fixture := newBrokerFixture(t)
	fixture.install(t, 1, llmproxy.ModeA2)
	if _, err := fixture.broker.ResolveStream(context.Background(), fixture.evidence(), "/openai"); err != nil {
		t.Fatal(err)
	}
	var builder strings.Builder
	fixture.broker.Metrics().WritePrometheus(&builder)
	text := builder.String()
	for _, expected := range []string{
		"agent_auth_broker_requests_total",
		`provider="openai"`,
		`delivery="a2"`,
		`outcome="ok"`,
		"agent_proxy_active_streams",
		"agent_proxy_stream_bytes_total",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("metrics missing %q:\n%s", expected, text)
		}
	}
	if strings.Contains(text, fixture.owner.SessionID) || strings.Contains(text, "secret-") {
		t.Fatalf("metrics leaked an identifier or secret")
	}
}
