package github

import (
	"context"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"reflect"
	"testing"
	"time"
)

func TestServiceDetachTaskPRAuthorizesWorkspaceAndPublishesRemoval(t *testing.T) {
	svc, store, eventBus := setupSyncTest(t)
	contract, ok := any(svc).(interface {
		DetachTaskPR(context.Context, string, string) (*TaskPR, error)
	})
	if !ok {
		t.Fatal("Service does not implement DetachTaskPR")
	}
	ctx := context.Background()
	first := &TaskPR{
		WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo",
		PRNumber: 1, PRURL: "https://github.com/acme/demo/pull/1", PRTitle: "old", HeadBranch: "old",
		BaseBranch: "main", State: "merged", CreatedAt: time.Now().UTC(),
	}
	second := &TaskPR{
		WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo",
		PRNumber: 2, PRURL: "https://github.com/acme/demo/pull/2", PRTitle: "new", HeadBranch: "new",
		BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC().Add(time.Second),
	}
	if err := store.CreateTaskPR(ctx, first); err != nil {
		t.Fatalf("create first PR: %v", err)
	}
	if err := store.CreateTaskPR(ctx, second); err != nil {
		t.Fatalf("create second PR: %v", err)
	}
	var authorizedWorkspace string
	svc.SetWorkspaceAuthorizer(func(_ context.Context, workspaceID string) error {
		authorizedWorkspace = workspaceID
		return nil
	})

	detached, err := contract.DetachTaskPR(ctx, "ws-1", first.ID)
	if err != nil {
		t.Fatalf("detach task PR: %v", err)
	}
	if detached == nil || detached.ID != first.ID || detached.DetachedAt == nil {
		t.Fatalf("detached = %+v, want stamped first row", detached)
	}
	if authorizedWorkspace != "ws-1" {
		t.Fatalf("authorized workspace = %q, want ws-1", authorizedWorkspace)
	}
	active, err := store.ListTaskPRsByTask(ctx, "task-1")
	if err != nil {
		t.Fatalf("list active task PRs: %v", err)
	}
	if len(active) != 1 || active[0].ID != second.ID {
		t.Fatalf("active task PRs = %+v, want sibling only", active)
	}
	if eventBus.publishedCount() != 1 {
		t.Fatalf("published events = %d, want one deletion event", eventBus.publishedCount())
	}
	eventBus.mu.Lock()
	event := eventBus.events[0]
	eventBus.mu.Unlock()
	if event.Type != "github.task_pr.deleted" {
		t.Fatalf("event type = %q, want github.task_pr.deleted", event.Type)
	}
	payload := reflect.ValueOf(event.Data)
	if payload.Kind() == reflect.Pointer {
		payload = payload.Elem()
	}
	if !payload.IsValid() || payload.FieldByName("AssociationID").String() != first.ID || payload.FieldByName("TaskID").String() != first.TaskID || payload.FieldByName("WorkspaceID").String() != first.WorkspaceID {
		t.Fatalf("event payload = %#v, want first association identity", event.Data)
	}
}

func TestServiceDetachTaskPRFailsClosedForWorkspaceMismatch(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	contract, ok := any(svc).(interface {
		DetachTaskPR(context.Context, string, string) (*TaskPR, error)
	})
	if !ok {
		t.Fatal("Service does not implement DetachTaskPR")
	}
	pr := &TaskPR{WorkspaceID: "ws-1", TaskID: "task-1", Owner: "acme", Repo: "demo", PRNumber: 1, CreatedAt: time.Now().UTC()}
	if err := store.CreateTaskPR(context.Background(), pr); err != nil {
		t.Fatalf("create PR: %v", err)
	}

	_, err := contract.DetachTaskPR(context.Background(), "ws-other", pr.ID)
	if err == nil || err.Error() != "github task PR not found" {
		t.Fatalf("error = %v, want github task PR not found", err)
	}
	active, err := store.ListTaskPRsByTask(context.Background(), pr.TaskID)
	if err != nil {
		t.Fatalf("list task PRs: %v", err)
	}
	if len(active) != 1 || active[0].ID != pr.ID {
		t.Fatalf("active task PRs = %+v, want association unchanged", active)
	}
}

func TestServiceDetachTaskPRAllowsLegacyEmptyWorkspace(t *testing.T) {
	svc, store, eventBus := setupSyncTest(t)
	ctx := context.Background()
	pr := &TaskPR{
		TaskID: "task-legacy", Owner: "acme", Repo: "demo", PRNumber: 7,
		PRURL: "https://github.com/acme/demo/pull/7", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateTaskPR(ctx, pr); err != nil {
		t.Fatalf("create legacy PR: %v", err)
	}
	var authorizedWorkspace string
	svc.SetWorkspaceAuthorizer(func(_ context.Context, workspaceID string) error {
		authorizedWorkspace = workspaceID
		return nil
	})

	detached, err := svc.DetachTaskPR(ctx, "ws-legacy", pr.ID)
	if err != nil {
		t.Fatalf("detach legacy PR: %v", err)
	}
	if detached == nil || detached.DetachedAt == nil {
		t.Fatalf("detached legacy PR = %+v, want stamped row", detached)
	}
	if authorizedWorkspace != "ws-legacy" {
		t.Fatalf("authorized workspace = %q, want ws-legacy", authorizedWorkspace)
	}
	if eventBus.publishedCount() != 1 {
		t.Fatalf("published events = %d, want one deletion event", eventBus.publishedCount())
	}
	eventBus.mu.Lock()
	event := eventBus.events[0]
	eventBus.mu.Unlock()
	payload := reflect.ValueOf(event.Data)
	if payload.Kind() == reflect.Pointer {
		payload = payload.Elem()
	}
	if payload.FieldByName("WorkspaceID").String() != "ws-legacy" {
		t.Fatalf("event workspace = %q, want ws-legacy", payload.FieldByName("WorkspaceID").String())
	}
}

func TestAssociatePRWithTaskDoesNotResurrectDetachedAssociation(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := &TaskPR{
		WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo",
		PRNumber: 3, PRURL: "https://github.com/acme/demo/pull/3", PRTitle: "old", HeadBranch: "old",
		BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatalf("create PR: %v", err)
	}
	if _, _, err := store.DetachTaskPR(ctx, row); err != nil {
		t.Fatalf("detach PR: %v", err)
	}

	associated, err := svc.AssociatePRWithTask(ctx, row.TaskID, row.RepositoryID, &PR{
		Number: 3, RepoOwner: "acme", RepoName: "demo", HTMLURL: row.PRURL, Title: "old", HeadBranch: "old", BaseBranch: "main", State: "open",
	})
	if err != nil {
		t.Fatalf("associate PR: %v", err)
	}
	if associated == nil || associated.DetachedAt == nil {
		t.Fatalf("associated = %+v, want detached tombstone to remain", associated)
	}
	active, err := store.ListTaskPRsByTask(ctx, row.TaskID)
	if err != nil {
		t.Fatalf("list active PRs: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("active PRs = %+v, want no resurrected row", active)
	}
}

func TestAssociatePRWithTaskExplicitLinkRestoresDetachedAssociation(t *testing.T) {
	svc, store, eventBus := setupSyncTest(t)
	ctx := context.Background()
	row := &TaskPR{
		WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo",
		PRNumber: 4, PRURL: "https://github.com/acme/demo/pull/4", PRTitle: "old", HeadBranch: "old",
		BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatalf("create PR: %v", err)
	}
	if _, _, err := store.DetachTaskPR(ctx, row); err != nil {
		t.Fatalf("detach PR: %v", err)
	}

	freshPR := &PR{
		Number: 4, RepoOwner: "acme", RepoName: "demo", HTMLURL: "https://github.com/acme/demo/pull/4",
		Title: "fresh title", HeadBranch: "fresh-branch", BaseBranch: "develop", AuthorLogin: "bob",
		State: "closed", MergeableState: "dirty", Additions: 8, Deletions: 3,
	}
	associated, err := svc.associatePRWithTask(ctx, row.WorkspaceID, row.TaskID, row.RepositoryID, freshPR, true, true, TaskPRSourceURLLink)
	if err != nil {
		t.Fatalf("explicitly associate PR: %v", err)
	}
	if associated == nil || associated.DetachedAt != nil {
		t.Fatalf("associated = %+v, want active restored row", associated)
	}
	if associated.PRURL != freshPR.HTMLURL || associated.PRTitle != freshPR.Title ||
		associated.HeadBranch != freshPR.HeadBranch || associated.BaseBranch != freshPR.BaseBranch ||
		associated.AuthorLogin != freshPR.AuthorLogin || associated.State != freshPR.State ||
		associated.MergeableState != freshPR.MergeableState || associated.Additions != freshPR.Additions ||
		associated.Deletions != freshPR.Deletions {
		t.Fatalf("restored PR = %+v, want fresh GitHub data", associated)
	}
	active, err := store.ListTaskPRsByTask(ctx, row.TaskID)
	if err != nil {
		t.Fatalf("list active PRs: %v", err)
	}
	if len(active) != 1 || active[0].ID != row.ID {
		t.Fatalf("active PRs = %+v, want restored row", active)
	}
	if eventBus.publishedCount() != 1 {
		t.Fatalf("published events = %d, want one restoration update", eventBus.publishedCount())
	}
}

// TestAssociatePRWithTaskExplicitLinkOnAlreadyMergedDetachedPRPopulatesOutcomeFields
// is the detached -> merged -> relink regression: a PR that was detached
// while open, then merged upstream while nobody was watching, then relinked
// via the explicit URL flow (a GetPR-based, populating fetch) must not
// surface with merged_at set and merged_by_login left NULL from before the
// detach (AC-36). RestoreTaskPR previously updated only lifecycle/display
// columns and left the five outcome fields untouched.
func TestAssociatePRWithTaskExplicitLinkOnAlreadyMergedDetachedPRPopulatesOutcomeFields(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := &TaskPR{
		WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo",
		PRNumber: 5, PRURL: "https://github.com/acme/demo/pull/5", PRTitle: "old", HeadBranch: "old",
		BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatalf("create PR: %v", err)
	}
	if _, _, err := store.DetachTaskPR(ctx, row); err != nil {
		t.Fatalf("detach PR: %v", err)
	}

	mergedAt := time.Now().UTC()
	mergedPR := &PR{
		Number: 5, RepoOwner: "acme", RepoName: "demo", HTMLURL: "https://github.com/acme/demo/pull/5",
		Title: "merged while detached", HeadBranch: "old", BaseBranch: "main", AuthorLogin: "bob",
		State: prStateMerged, MergedAt: &mergedAt,
		Draft: false, IsDraftObserved: true,
		ChangedFiles: 12, ChangedFilesObserved: true,
		MergedByLogin: "carlosflorencio",
	}
	associated, err := svc.associatePRWithTask(ctx, row.WorkspaceID, row.TaskID, row.RepositoryID, mergedPR, true, true, TaskPRSourceURLLink)
	if err != nil {
		t.Fatalf("explicitly associate PR: %v", err)
	}
	if associated == nil || associated.MergedAt == nil {
		t.Fatalf("associated = %+v, want merged with a timestamp", associated)
	}
	if associated.MergedByLogin == nil || *associated.MergedByLogin != "carlosflorencio" {
		t.Errorf("merged_by_login = %v, want %q (AC-36 requires non-NULL once merged_at is set)",
			associated.MergedByLogin, "carlosflorencio")
	}
	if associated.IsDraft == nil || *associated.IsDraft != false {
		t.Errorf("is_draft = %v, want false observed, not NULL", associated.IsDraft)
	}
	if associated.ChangedFiles == nil || *associated.ChangedFiles != 12 {
		t.Errorf("changed_files = %v, want 12 observed, not NULL", associated.ChangedFiles)
	}
}

// movedTaskObserver refuses to hold a task that has left the workspace.
type movedTaskObserver struct {
	comparisonTargetObserverStub
	removed bool
}

func (*movedTaskObserver) ReserveTaskPlacement(context.Context, string, string) (context.Context, func(), error) {
	return nil, nil, repoerrors.ErrTaskRepositoryPlacementChanged
}

func (o *movedTaskObserver) RemoveComparisonTargetForChange(context.Context, string, string, string, string, int) error {
	o.removed = true
	return nil
}

// The comparison target goes only together with its association.
func TestServiceDetachTaskPRKeepsTargetOfMovedTask(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	observer := &movedTaskObserver{}
	svc.SetComparisonTargetObserver(observer)
	ctx := context.Background()
	pr := &TaskPR{WorkspaceID: "ws-1", TaskID: "task-1", RepositoryID: "repo-1", Owner: "acme", Repo: "demo", PRNumber: 1,
		PRURL: "https://github.com/acme/demo/pull/1", PRTitle: "Change", HeadBranch: "change", BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC()}
	if err := store.CreateTaskPR(ctx, pr); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DetachTaskPR(ctx, "ws-1", pr.ID); !errors.Is(err, ErrTaskPRNotFound) || observer.removed {
		t.Fatalf("DetachTaskPR = %v, target removed = %t; want ErrTaskPRNotFound and the target kept", err, observer.removed)
	}
}

// A link action found the detached association before a move rebound it.
func TestRestoreTaskPRReportsReboundAssociation(t *testing.T) {
	store := newTestStore(t)
	_, err := store.RestoreTaskPR(context.Background(), "", "task-1", "repo-source", &PRStatus{PR: &PR{Number: 1, State: "open"}})
	if !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("RestoreTaskPR = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
}

// Linking from a tab that was open before the move names the source repository.
func TestControllerReportsLinkToMovedTaskAsNotFound(t *testing.T) {
	svc, _ := setupWatchServiceTest(t)
	svc.SetTaskIssueStore(&fakeTaskIssueStore{task: &taskmodels.Task{ID: "task-1"},
		repos: []*taskmodels.TaskRepository{{ID: "attachment", RepositoryID: "repo-destination"}}})
	router := gin.New()
	useControllerTestWorkspace(router)
	NewController(svc, newControllerTestLogger()).RegisterHTTPRoutes(router)
	response := doControllerJSON(t, router, http.MethodPost, "/api/v1/github/task-prs", map[string]string{
		"workspace_id": "ws-1", "task_id": "task-1", "repository_id": "repo-source", "pr_url": "https://github.com/acme/demo/pull/1"})
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", response.Code, response.Body)
	}
}

// A link without a repository keeps its key when the task moves, so linking from
// a tab that was open before the move finds the row of the destination.
func TestLinkingFromAWorkspaceTheTaskLeftKeepsItsAssociation(t *testing.T) {
	for _, detached := range []bool{false, true} {
		t.Run(fmt.Sprintf("detached=%t", detached), func(t *testing.T) {
			svc, store := setupWatchServiceTest(t)
			ctx := context.Background()
			seeded := seedControllerTaskPR(t, store, "task-1", 7)
			if detached {
				if _, err := store.db.Exec(`UPDATE github_task_prs SET detached_at = ? WHERE id = ?`, time.Now().UTC(), seeded.ID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.db.Exec(`INSERT INTO workspaces (id) VALUES ('ws-2'); UPDATE tasks SET workspace_id = 'ws-2'; UPDATE github_task_prs SET workspace_id = 'ws-2'`); err != nil {
				t.Fatal(err)
			}
			link := func(workspaceID string) error {
				_, err := svc.associatePRWithTask(ctx, workspaceID, "task-1", "",
					&PR{Number: 7, RepoOwner: "acme", RepoName: "widget", State: "open"}, true, true, TaskPRSourceURLLink)
				return err
			}
			if err := link("ws-1"); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("link from the workspace the task left = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
			stored, err := store.GetTaskPRByRepoAndNumberIncludingDetached(ctx, "task-1", "", 7)
			if err != nil || (stored.DetachedAt != nil) != detached {
				t.Fatalf("association = %+v, %v; want detached = %t", stored, err, detached)
			}
			if _, err := store.RestoreTaskPR(ctx, "ws-1", "task-1", "", &PRStatus{PR: &PR{Number: 7}}); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("RestoreTaskPR = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
			if err := link("ws-2"); err != nil {
				t.Fatalf("link from the workspace of the task = %v", err)
			}
		})
	}
}

// The switches of an unlinked pull request would apply again to a later link.
func TestAutomationSwitchesNeedALinkedPullRequest(t *testing.T) {
	_, store := setupWatchServiceTest(t)
	ctx := context.Background()
	pr := seedControllerTaskPR(t, store, "task-1", 7)
	enabled := true
	patch := TaskPRAutomationOptionsPatch{AutoMergeEnabled: &enabled}
	if _, err := store.UpdateTaskPRAutomationOptions(ctx, "task-1", "", 7, patch, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.DetachTaskPR(ctx, pr); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateTaskPRAutomationOptions(ctx, "task-1", "", 7, patch, false); !errors.Is(err, ErrTaskPRNotLinked) {
		t.Fatalf("UpdateTaskPRAutomationOptions = %v, want ErrTaskPRNotLinked", err)
	}
	var rows int
	if err := store.db.Get(&rows, `SELECT COUNT(*) FROM github_task_pr_automation_options`); err != nil || rows != 0 {
		t.Fatalf("switches = %d, %v; want none", rows, err)
	}
}
