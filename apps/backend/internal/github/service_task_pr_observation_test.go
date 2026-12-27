package github

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type countingObservationClient struct {
	*repositoryVisibilityClient
	getPRCalls int
	prErr      error
	basePR     *PR
}

func (c *countingObservationClient) GetPR(ctx context.Context, owner, repo string, number int) (*PR, error) {
	c.getPRCalls++
	if c.prErr != nil {
		return nil, c.prErr
	}
	if c.basePR != nil {
		return c.basePR, nil
	}
	return c.repositoryVisibilityClient.GetPR(ctx, owner, repo, number)
}

type observationServiceFixture struct {
	svc       *Service
	store     *Store
	client    *countingObservationClient
	taskStore *fakeTaskIssueStore
	eventBus  *mockEventBus
}

func newObservationServiceFixture(t *testing.T, attachRepository bool) *observationServiceFixture {
	t.Helper()
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.db.Exec(`
		INSERT INTO workspaces (id) VALUES ('ws-observation');
		INSERT INTO tasks (id, workspace_id) VALUES ('task-observation', 'ws-observation')`); err != nil {
		t.Fatalf("seed observation task: %v", err)
	}
	mock := NewMockClient()
	mock.SetPRDetail("acme", "demo", 42, &PR{
		Number: 42, HTMLURL: "https://github.com/acme/demo/pull/42", Title: "Observation",
		RepoOwner: "acme", RepoName: "demo", BaseRepoOwner: "acme", BaseRepoName: "demo",
		HeadBranch: "feature/observation", HeadSHA: "head-42", BaseBranch: "main",
		AuthorLogin: "agent", State: "open", CreatedAt: time.Now().UTC().Add(-time.Hour),
	}, nil)
	client := &countingObservationClient{
		repositoryVisibilityClient: &repositoryVisibilityClient{
			Client: mock, repos: map[string]GitHubRepo{"acme/demo": testGitHubRepo("acme", "demo")},
		},
	}
	taskRepos := []*taskmodels.TaskRepository(nil)
	if attachRepository {
		taskRepos = []*taskmodels.TaskRepository{{TaskID: "task-observation", RepositoryID: "repo-observation"}}
	}
	taskStore := &fakeTaskIssueStore{
		task:  &taskmodels.Task{ID: "task-observation", WorkspaceID: "ws-observation"},
		repos: taskRepos,
		entities: map[string]*taskmodels.Repository{
			"repo-observation": {
				ID: "repo-observation", WorkspaceID: "ws-observation", Provider: "github",
				ProviderHost: "https://github.com", ProviderOwner: "acme", ProviderName: "demo", ProviderRepoID: "100",
			},
		},
	}
	eb := &mockEventBus{}
	svc := NewService(client, AuthMethodPAT, nil, store, eb, testLogger(t))
	configureTestWorkspaceAuth(t, svc, client, "ws-observation")
	svc.SetTaskIssueStore(taskStore)
	_ = ctx
	return &observationServiceFixture{svc: svc, store: store, client: client, taskStore: taskStore, eventBus: eb}
}

func TestPRObservationRegistersUniqueWorkspaceRepositoryOutsideTaskCheckout(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	row, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/Acme/Demo/pull/42/files?w=1", nil,
	)
	if err != nil || !created || row == nil {
		t.Fatalf("RegisterObservationPRByURLForWorkspace() row=%+v created=%v err=%v", row, created, err)
	}
	if row.Source != TaskPRSourceObservation || row.RepositoryID != "repo-observation" ||
		row.PRNumber != 42 || row.Owner != "acme" || row.Repo != "demo" ||
		row.PRURL != "https://github.com/acme/demo/pull/42" || row.PRTitle != "Observation" ||
		row.WorkspaceID != "ws-observation" || row.TaskID != "task-observation" ||
		row.LastSyncedAt == nil {
		t.Fatalf("observation row = %+v", row)
	}
	stored, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
	if err != nil || stored == nil || stored.Source != TaskPRSourceObservation {
		t.Fatalf("stored observation = %+v, err=%v", stored, err)
	}
	if f.eventBus.publishedCount() != 1 {
		t.Fatalf("published events = %d, want one after commit", f.eventBus.publishedCount())
	}

	// Replay is idempotent: existing active row wins without another provider read.
	callsBefore := f.client.getPRCalls
	replayed, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	)
	if err != nil || created || replayed == nil || replayed.ID != row.ID {
		t.Fatalf("replayed observation = %+v created=%v err=%v", replayed, created, err)
	}
	if f.client.getPRCalls != callsBefore {
		t.Fatalf("replay performed %d provider reads, want 0", f.client.getPRCalls-callsBefore)
	}
	if f.eventBus.publishedCount() != 1 {
		t.Fatalf("published events after replay = %d, want 1", f.eventBus.publishedCount())
	}
}

func TestPRObservationConcurrentBranchDiscoveryPreservesOneRow(t *testing.T) {
	f := newObservationServiceFixture(t, true)
	ctx := context.Background()
	pr := &PR{
		Number: 42, RepoOwner: "acme", RepoName: "demo", HTMLURL: "https://github.com/acme/demo/pull/42",
		Title: "Watch discovery", HeadBranch: "feature/observation", BaseBranch: "main",
		AuthorLogin: "agent", State: "open", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := f.svc.RegisterExistingPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42",
		)
		errCh <- err
	}()
	go func() {
		defer wg.Done()
		_, err := f.svc.AssociatePRWithTask(ctx, "task-observation", "repo-observation", pr)
		errCh <- err
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent association error: %v", err)
		}
	}
	rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
	if err != nil {
		t.Fatalf("list task PRs: %v", err)
	}
	if len(rows) != 1 || rows[0].PRNumber != 42 || rows[0].Source != TaskPRSourceWatch {
		t.Fatalf("task PR rows = %+v, want one watch-owned row for #42", rows)
	}
}

func TestPRObservationExistingActiveWinsAndDetachSuppresses(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	now := time.Now().UTC()
	existing := &TaskPR{
		WorkspaceID: "ws-observation", TaskID: "task-observation", RepositoryID: "repo-observation",
		Owner: "acme", Repo: "demo", PRNumber: 42, PRURL: "https://github.com/acme/demo/pull/42",
		PRTitle: "Existing watch row", HeadBranch: "feature/observation", BaseBranch: "main",
		AuthorLogin: "agent", State: "open", CreatedAt: now, Source: TaskPRSourceWatch,
	}
	if err := f.store.CreateTaskPR(ctx, existing); err != nil {
		t.Fatalf("seed existing row: %v", err)
	}
	enabled := true
	if _, err := f.store.UpdateTaskPRAutomationOptions(ctx, "task-observation", "repo-observation", 42,
		TaskPRAutomationOptionsPatch{AutoFixEnabled: &enabled}, false); err != nil {
		t.Fatalf("seed automation option: %v", err)
	}
	row, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	)
	if err != nil || created || row == nil || row.ID != existing.ID || row.Source != TaskPRSourceWatch {
		t.Fatalf("existing active result row=%+v created=%v err=%v", row, created, err)
	}
	options, err := f.store.GetTaskPRAutomationOptions(ctx, "task-observation", "repo-observation", 42)
	if err != nil || !options.AutoFixEnabled {
		t.Fatalf("existing active automation options = %+v, err=%v", options, err)
	}

	if _, transitioned, err := f.store.DetachTaskPR(ctx, existing); err != nil || !transitioned {
		t.Fatalf("detach existing row: transitioned=%v err=%v", transitioned, err)
	}
	row, created, err = f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	)
	if !errors.Is(err, ErrTaskPRObservationSuppressed) || created || row == nil || row.DetachedAt == nil {
		t.Fatalf("detached observation result row=%+v created=%v err=%v", row, created, err)
	}
	rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
	if err != nil {
		t.Fatalf("list active task PRs: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("detached observation resurrected rows: %+v", rows)
	}
}

func TestPRObservationAuthorizationAndIdentityFailuresStayUnlinked(t *testing.T) {
	t.Run("revoked workspace access", func(t *testing.T) {
		f := newObservationServiceFixture(t, false)
		f.svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return errors.New("revoked") })
		row, err := f.svc.RegisterExistingPRByURLForWorkspace(
			context.Background(), "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42",
		)
		if !errors.Is(err, ErrTaskPRObservationUnavailable) || row != nil {
			t.Fatalf("row=%+v err=%v, want unavailable", row, err)
		}
		if f.client.getPRCalls != 0 {
			t.Fatalf("provider reads = %d, want 0 before authorization", f.client.getPRCalls)
		}
	})

	t.Run("revoked before commit", func(t *testing.T) {
		f := newObservationServiceFixture(t, false)
		calls := 0
		f.svc.SetWorkspaceAuthorizer(func(context.Context, string) error {
			calls++
			if calls >= 2 {
				return errors.New("revoked")
			}
			return nil
		})
		row, err := f.svc.RegisterExistingPRByURLForWorkspace(
			context.Background(), "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42",
		)
		if !errors.Is(err, ErrTaskPRObservationUnavailable) || row != nil {
			t.Fatalf("row=%+v err=%v, want unavailable", row, err)
		}
		rows, _ := f.store.ListTaskPRsByTask(context.Background(), "task-observation")
		if len(rows) != 0 {
			t.Fatalf("revoked registration persisted rows: %+v", rows)
		}
	})

	t.Run("base repository mismatch", func(t *testing.T) {
		f := newObservationServiceFixture(t, false)
		f.client.basePR = &PR{
			Number: 42, Title: "Fork", RepoOwner: "acme", RepoName: "demo",
			BaseRepoOwner: "other", BaseRepoName: "upstream", State: "open",
		}
		row, err := f.svc.RegisterExistingPRByURLForWorkspace(
			context.Background(), "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42",
		)
		if !errors.Is(err, ErrTaskPRObservationUnavailable) || row != nil {
			t.Fatalf("row=%+v err=%v, want unavailable", row, err)
		}
		rows, _ := f.store.ListTaskPRsByTask(context.Background(), "task-observation")
		if len(rows) != 0 {
			t.Fatalf("mismatched PR persisted rows: %+v", rows)
		}
	})

	t.Run("provider failure", func(t *testing.T) {
		f := newObservationServiceFixture(t, false)
		f.client.prErr = errors.New("provider failed for https://github.com/private/repo/pull/42")
		row, err := f.svc.RegisterExistingPRByURLForWorkspace(
			context.Background(), "ws-observation", "user-2", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42",
		)
		if !errors.Is(err, ErrTaskPRObservationUnavailable) || row != nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("row=%+v err=%v, want generic unavailable", row, err)
		}
	})
}

func TestPRObservationExcludedFromAutomationAndComparison(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	observation, err := f.svc.RegisterExistingPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42",
	)
	if err != nil || observation == nil {
		t.Fatalf("register observation: %v", err)
	}
	targets, err := f.svc.resolveTaskPRAutomationTargets(ctx, "task-observation", nil, nil)
	if err != nil || len(targets) != 0 {
		t.Fatalf("automation fan-out targets = %+v, err=%v; want none", targets, err)
	}
	observationTarget := "repo-observation"
	observationNumber := 42
	if _, err := f.svc.resolveTaskPRAutomationTargets(ctx, "task-observation", &observationTarget, &observationNumber); !errors.Is(err, ErrTaskPRNotLinked) {
		t.Fatalf("explicit observation automation target error = %v, want ErrTaskPRNotLinked", err)
	}
	options, err := f.svc.taskPRAutomationOptionsList(ctx, "task-observation")
	if err != nil || len(options) != 0 {
		t.Fatalf("automation option list = %+v, err=%v; want observation excluded", options, err)
	}
	states, err := f.svc.taskCIPRStates(ctx, "task-observation")
	if err != nil || len(states) != 0 {
		t.Fatalf("CI PR states = %+v, err=%v; want observation excluded", states, err)
	}

	observer := &recordingComparisonObserver{}
	f.svc.SetComparisonTargetObserver(observer)
	if err := f.svc.SyncTaskPR(ctx, "task-observation", &PRStatus{
		PR: &PR{
			Number: 42, RepoOwner: "acme", RepoName: "demo", Title: "Updated observation",
			HeadBranch: "feature/observation", BaseBranch: "main", State: "merged",
			MergedAt: pointerTime(time.Now().UTC()),
		},
		OutcomeFieldsPopulated: true,
	}); err != nil {
		t.Fatalf("SyncTaskPR observation: %v", err)
	}
	if observer.calls != 0 {
		t.Fatalf("comparison reconciliation called %d times for observation", observer.calls)
	}
	updated, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
	if err != nil || updated == nil || updated.State != prStateMerged || updated.Source != TaskPRSourceObservation {
		t.Fatalf("updated observation = %+v, err=%v", updated, err)
	}
}

func TestPRObservationRejectsSelectedHostMismatchBeforeFetch(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	connection := &WorkspaceConnection{
		WorkspaceID: "ws-observation", Source: ConnectionSourcePAT, GitHubHost: "git.example.com",
		Login: "test-user", Status: ConnectionStatusActive, CredentialGeneration: 1,
	}
	f.svc.resolver = NewCredentialResolver(testConnectionReader{
		workspaces: map[string]*WorkspaceConnection{"ws-observation": connection},
	}, nil)
	f.svc.resolver.SetAutomationProvider(testAutomationCredentialProvider{client: f.client})

	row, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	)
	if !errors.Is(err, ErrTaskPRObservationUnavailable) || created || row != nil {
		t.Fatalf("cross-host registration row=%+v created=%v err=%v, want unavailable", row, created, err)
	}
	if f.client.getPRCalls != 0 {
		t.Fatalf("cross-host provider reads = %d, want 0", f.client.getPRCalls)
	}
	rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
	if err != nil || len(rows) != 0 {
		t.Fatalf("cross-host registration persisted rows = %+v, err=%v", rows, err)
	}
}

func TestPRObservationRejectsStaleCredentialsAfterCommitLockWait(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	connection := &WorkspaceConnection{
		WorkspaceID: "ws-observation", Source: ConnectionSourcePAT, GitHubHost: defaultGitHubHost,
		Login: "test-user", Status: ConnectionStatusActive, CredentialGeneration: 1,
	}
	f.svc.resolver = NewCredentialResolver(testConnectionReader{
		workspaces: map[string]*WorkspaceConnection{"ws-observation": connection},
	}, nil)
	f.svc.resolver.SetAutomationProvider(testAutomationCredentialProvider{client: f.client})

	lock := f.svc.workspaceConnectionMutationLock("ws-observation")
	lock.Lock()
	unlocked := false
	unlock := func() {
		if !unlocked {
			unlocked = true
			lock.Unlock()
		}
	}
	defer unlock()
	verified := make(chan struct{})
	verifierCalls := 0
	verify := func(context.Context, string, string, string, GitHubPullRequestURLIdentity) error {
		verifierCalls++
		if verifierCalls == 2 {
			connection.CredentialGeneration++
			close(verified)
		}
		return nil
	}
	result := make(chan error, 1)
	go func() {
		_, _, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", verify,
		)
		result <- err
	}()
	select {
	case <-verified:
	case <-time.After(5 * time.Second):
		t.Fatal("registration did not reach the pre-commit verifier")
	}
	unlock()
	err := <-result
	if !errors.Is(err, ErrTaskPRObservationUnavailable) {
		t.Fatalf("stale credential registration error = %v, want unavailable", err)
	}
	if f.client.getPRCalls != 1 {
		t.Fatalf("provider reads = %d, want 1", f.client.getPRCalls)
	}
	rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
	if err != nil || len(rows) != 0 {
		t.Fatalf("stale credential registration persisted rows = %+v, err=%v", rows, err)
	}
	if f.eventBus.publishedCount() != 0 {
		t.Fatalf("stale credential registration published %d events, want 0", f.eventBus.publishedCount())
	}
}

func TestPRObservationPopulatesObservedDraftAndReadyTransition(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	f.client.basePR = &PR{
		Number: 42, HTMLURL: "https://github.com/acme/demo/pull/42", Title: "Draft observation",
		RepoOwner: "acme", RepoName: "demo", BaseRepoOwner: "acme", BaseRepoName: "demo",
		HeadBranch: "feature/observation", HeadSHA: "head-42", BaseBranch: "main",
		AuthorLogin: "agent", State: "open", Draft: true, IsDraftObserved: true,
		CreatedAt: time.Now().UTC().Add(-time.Hour),
	}
	row, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	)
	if err != nil || !created || row == nil {
		t.Fatalf("register draft observation row=%+v created=%v err=%v", row, created, err)
	}
	if row.IsDraft == nil || !*row.IsDraft {
		t.Fatalf("observation is_draft = %v, want true", row.IsDraft)
	}
	if err := f.svc.SyncTaskPR(ctx, "task-observation", &PRStatus{
		PR: &PR{
			Number: 42, RepoOwner: "acme", RepoName: "demo", Title: "Ready observation",
			HeadBranch: "feature/observation", BaseBranch: "main", State: "open",
			Draft: false, IsDraftObserved: true,
		},
		OutcomeFieldsPopulated: true,
	}); err != nil {
		t.Fatalf("SyncTaskPR ready transition: %v", err)
	}
	stored, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
	if err != nil || stored == nil {
		t.Fatalf("load updated observation = %+v, err=%v", stored, err)
	}
	if stored.IsDraft == nil || *stored.IsDraft {
		t.Fatalf("ready observation is_draft = %v, want false", stored.IsDraft)
	}
	if stored.Source != TaskPRSourceObservation {
		t.Fatalf("observation source = %q, want %q", stored.Source, TaskPRSourceObservation)
	}
}

func pointerTime(value time.Time) *time.Time { return &value }

type recordingComparisonObserver struct {
	calls     int
	syncCalls int
}

func (o *recordingComparisonObserver) ReconcileComparisonTarget(
	context.Context, string, taskmodels.ComparisonTargetCandidate,
) (*taskmodels.ComparisonTargetReconciliation, error) {
	o.calls++
	return &taskmodels.ComparisonTargetReconciliation{}, nil
}

func (o *recordingComparisonObserver) ReconcileComparisonTargetFromSync(
	context.Context, string, taskmodels.ComparisonTargetCandidate,
) (*taskmodels.ComparisonTargetReconciliation, error) {
	o.calls++
	o.syncCalls++
	return &taskmodels.ComparisonTargetReconciliation{}, nil
}

func (o *recordingComparisonObserver) RemoveComparisonTargetForChange(
	context.Context, string, string, string, string, int,
) error {
	o.calls++
	return nil
}

func (o *recordingComparisonObserver) ReserveTaskPlacement(ctx context.Context, _, _ string) (context.Context, func(), error) {
	return ctx, func() {}, nil
}

func TestPRObservationReadsFilterRevokedWorkspaceAccess(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	row, err := f.svc.RegisterExistingPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42",
	)
	if err != nil || row == nil {
		t.Fatalf("register observation: %v", err)
	}
	f.svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return errors.New("revoked") })
	got, err := f.svc.GetTaskPR(ctx, "task-observation")
	if err != nil || got != nil {
		t.Fatalf("GetTaskPR after revoke = %+v, err=%v; want hidden", got, err)
	}
	byTask, err := f.svc.ListTaskPRs(ctx, []string{"task-observation"})
	if err != nil || len(byTask["task-observation"]) != 0 {
		t.Fatalf("ListTaskPRs after revoke = %+v, err=%v; want filtered", byTask, err)
	}
	if _, err := f.svc.ListWorkspaceTaskPRs(ctx, "ws-observation"); err == nil {
		t.Fatal("ListWorkspaceTaskPRs succeeded after workspace access was revoked")
	}
}

func TestExistingTaskPRRepositoryIDFindsOwnAssociation(t *testing.T) {
	f := newObservationServiceFixture(t, false)
	ctx := context.Background()
	candidates := []string{"repo-observation", "repo-other"}

	got, err := f.svc.ExistingTaskPRRepositoryID(ctx, "task-observation", candidates, 42)
	if err != nil || got != "" {
		t.Fatalf("before registration: got %q, err=%v; want no association", got, err)
	}
	if _, _, err := f.svc.RegisterObservationPRByURLForWorkspace(
		ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
		"https://github.com/acme/demo/pull/42", nil,
	); err != nil {
		t.Fatalf("RegisterObservationPRByURLForWorkspace() err=%v", err)
	}
	got, err = f.svc.ExistingTaskPRRepositoryID(ctx, "task-observation", candidates, 42)
	if err != nil || got != "repo-observation" {
		t.Fatalf("after registration: got %q, err=%v; want repo-observation", got, err)
	}
	got, err = f.svc.ExistingTaskPRRepositoryID(ctx, "task-observation", []string{"repo-other"}, 42)
	if err != nil || got != "" {
		t.Fatalf("association outside candidates: got %q, err=%v; want none", got, err)
	}
}
