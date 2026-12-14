package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type workspaceOverviewCountTestRepo struct {
	repository.TaskRepository
	count func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error)
}

type workspaceOverviewTaskRepoWithoutCounter struct {
	repository.TaskRepository
}

func (r *workspaceOverviewCountTestRepo) CountWorkspaceWaitingTasks(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
	return r.count(ctx, workspaceIDs)
}

type workspaceOverviewWorkspaceTestRepo struct {
	repository.WorkspaceRepository
	rows      []*models.Workspace
	listErr   error
	memberErr error
}

func (r *workspaceOverviewWorkspaceTestRepo) ListWorkspaces(ctx context.Context) ([]*models.Workspace, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	if r.rows != nil {
		return r.rows, nil
	}
	return r.WorkspaceRepository.ListWorkspaces(ctx)
}

func (r *workspaceOverviewWorkspaceTestRepo) ListWorkspaceIDsForMember(ctx context.Context, userID string) (map[string]string, error) {
	if r.memberErr != nil {
		return nil, r.memberErr
	}
	return r.WorkspaceRepository.ListWorkspaceIDsForMember(ctx, userID)
}

type workspaceOverviewCollaborationTestBoundary struct {
	denyID string
	errID  string
	err    error
}

func (*workspaceOverviewCollaborationTestBoundary) Enabled() bool { return true }

func (*workspaceOverviewCollaborationTestBoundary) IsConversation(context.Context) bool { return true }

func (*workspaceOverviewCollaborationTestBoundary) CallerTaskID(context.Context) string {
	return "agent-task"
}

func (b *workspaceOverviewCollaborationTestBoundary) Authorize(_ context.Context, workspaceID string, _ models.WorkspaceCollaborationAction) error {
	if workspaceID == b.denyID {
		return ErrForbidden
	}
	if workspaceID == b.errID {
		return b.err
	}
	return nil
}

func newWorkspaceOverviewCountsTestService(t *testing.T) (*Service, *sqlite.Repository, *workspaceOverviewCountTestRepo) {
	t.Helper()
	svc, _, repo := createTestService(t)
	// Join the fixture's cleanup worker before tests replace repository dependencies.
	svc.StopTaskResourceCleanupWorker()
	counter := &workspaceOverviewCountTestRepo{TaskRepository: repo}
	svc.tasks = counter
	return svc, repo, counter
}

func setWorkspaceOverviewTestRows(svc *Service, repo *sqlite.Repository, rows []*models.Workspace) {
	svc.workspaces = &workspaceOverviewWorkspaceTestRepo{
		WorkspaceRepository: repo,
		rows:                rows,
	}
}

func TestWorkspaceOverviewCountsSortRowsAndPreserveZero(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{
		{ID: "ws-z", Name: "Zulu"},
		{ID: "ws-b", Name: "Alpha"},
		{ID: "ws-a", Name: "Alpha"},
	})

	var gotBatches [][]string
	var readDeadline time.Time
	counter.count = func(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("count query has no whole-read deadline")
		}
		if time.Until(deadline) <= 0 || time.Until(deadline) > workspaceOverviewReadTimeout {
			t.Fatalf("count query deadline remaining = %v, want at most %v", time.Until(deadline), workspaceOverviewReadTimeout)
		}
		readDeadline = deadline
		gotBatches = append(gotBatches, append([]string(nil), workspaceIDs...))
		return map[string]models.WorkspaceWaitingCounts{"ws-a": {}, "ws-z": {Input: 7, WIP: 4}}, nil
	}

	got, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if got.Partial {
		t.Fatal("Partial = true, want false")
	}
	if len(got.Workspaces) != 3 {
		t.Fatalf("got %d workspace rows, want 3", len(got.Workspaces))
	}
	wantIDs := []string{"ws-a", "ws-b", "ws-z"}
	for i, row := range got.Workspaces {
		if row.WorkspaceID != wantIDs[i] {
			t.Errorf("row %d workspace_id = %q, want %q", i, row.WorkspaceID, wantIDs[i])
		}
		if row.Status != workspaceOverviewStatusReady {
			t.Errorf("row %q status = %q, want ready", row.WorkspaceID, row.Status)
		}
		if row.WaitingInputTasks == nil || row.WIPWaitingTasks == nil {
			t.Fatalf("row %q omitted a successful count", row.WorkspaceID)
		}
	}
	if count := *got.Workspaces[0].WaitingInputTasks; count != 0 {
		t.Errorf("ws-a count = %d, want explicit zero", count)
	}
	if count := *got.Workspaces[1].WaitingInputTasks; count != 0 {
		t.Errorf("ws-b missing map entry count = %d, want zero", count)
	}
	if count := *got.Workspaces[2].WaitingInputTasks; count != 7 {
		t.Errorf("ws-z count = %d, want 7", count)
	}
	if count := *got.Workspaces[2].WIPWaitingTasks; count != 4 {
		t.Errorf("ws-z WIP count = %d, want 4", count)
	}
	wantBatches := [][]string{{"ws-a", "ws-b", "ws-z"}}
	if !reflect.DeepEqual(gotBatches, wantBatches) {
		t.Errorf("count batches = %v, want %v", gotBatches, wantBatches)
	}
	if readDeadline.IsZero() {
		t.Error("count query did not observe a shared read deadline")
	}
}

func TestWorkspaceOverviewCountsBatchesSequentiallyAndKeepsSuccessfulGroups(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	rows := make([]*models.Workspace, 0, 801)
	for i := 0; i < 801; i++ {
		id := fmt.Sprintf("ws-%03d", i)
		name := fmt.Sprintf("Workspace %03d", i)
		rows = append(rows, &models.Workspace{ID: id, Name: name})
	}
	setWorkspaceOverviewTestRows(svc, repo, rows)

	firstQueryEntered := make(chan struct{})
	secondQueryEntered := make(chan struct{})
	releaseFirstQuery := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseFirstQuery) }) }
	t.Cleanup(release)
	var callCount atomic.Int32
	var active atomic.Int32
	var firstDeadline time.Time
	var mu sync.Mutex
	var gotBatches [][]string
	counter.count = func(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		if active.Add(1) > 1 {
			t.Error("count batches overlapped")
		}
		defer active.Add(-1)

		call := callCount.Add(1)
		deadline, ok := ctx.Deadline()
		switch {
		case !ok:
			t.Error("batch query has no deadline")
		case call == 1:
			mu.Lock()
			firstDeadline = deadline
			mu.Unlock()
		default:
			mu.Lock()
			wantDeadline := firstDeadline
			mu.Unlock()
			if !deadline.Equal(wantDeadline) {
				t.Errorf("batch %d deadline = %v, want shared deadline %v", call, deadline, wantDeadline)
			}
		}
		mu.Lock()
		gotBatches = append(gotBatches, append([]string(nil), workspaceIDs...))
		mu.Unlock()

		switch call {
		case 1:
			close(firstQueryEntered)
			<-releaseFirstQuery
			counts := make(map[string]models.WorkspaceWaitingCounts, len(workspaceIDs))
			for _, workspaceID := range workspaceIDs {
				counts[workspaceID] = models.WorkspaceWaitingCounts{Input: 1, WIP: 2}
			}
			return counts, nil
		case 2:
			close(secondQueryEntered)
			return nil, context.DeadlineExceeded
		default:
			return map[string]models.WorkspaceWaitingCounts{workspaceIDs[0]: {Input: 3}}, nil
		}
	}

	type result struct {
		overview WorkspaceOverviewCounts
		err      error
	}
	resultReady := make(chan result, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		overview, err := svc.GetWorkspaceOverviewCounts(ctx)
		resultReady <- result{overview: overview, err: err}
	}()
	select {
	case <-firstQueryEntered:
	case gotResult := <-resultReady:
		t.Fatalf("GetWorkspaceOverviewCounts returned before a count query: %#v, %v", gotResult.overview, gotResult.err)
	case <-time.After(time.Second):
		cancel()
		release()
		<-resultReady
		t.Fatal("GetWorkspaceOverviewCounts did not start a count query")
	}
	select {
	case <-secondQueryEntered:
		release()
		<-resultReady
		t.Fatal("a later batch started before the first batch completed")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	gotResult := <-resultReady
	if gotResult.err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", gotResult.err)
	}
	if !gotResult.overview.Partial {
		t.Fatal("Partial = false, want true after a failed batch")
	}
	if len(gotResult.overview.Workspaces) != 801 {
		t.Fatalf("got %d workspace rows, want 801", len(gotResult.overview.Workspaces))
	}
	if ready, unavailable := countWorkspaceOverviewStatuses(gotResult.overview.Workspaces); ready != 401 || unavailable != 400 {
		t.Errorf("ready/unavailable rows = %d/%d, want 401/400", ready, unavailable)
	}
	if row := gotResult.overview.Workspaces[0]; row.WorkspaceID != "ws-000" || row.Status != workspaceOverviewStatusReady || row.WaitingInputTasks == nil || *row.WaitingInputTasks != 1 {
		t.Errorf("first row = %#v, want ws-000 ready with count 1", row)
	}
	if row := gotResult.overview.Workspaces[400]; row.WorkspaceID != "ws-400" || row.Status != workspaceOverviewStatusUnavailable || row.WaitingInputTasks != nil || row.WIPWaitingTasks != nil {
		t.Errorf("failed-group row = %#v, want ws-400 unavailable without a count", row)
	}
	if row := gotResult.overview.Workspaces[800]; row.WorkspaceID != "ws-800" || row.Status != workspaceOverviewStatusReady || row.WaitingInputTasks == nil || *row.WaitingInputTasks != 3 {
		t.Errorf("last row = %#v, want ws-800 ready with count 3", row)
	}
	wantBatchSizes := []int{400, 400, 1}
	if len(gotBatches) != len(wantBatchSizes) {
		t.Fatalf("got %d batches, want %d", len(gotBatches), len(wantBatchSizes))
	}
	for i, batch := range gotBatches {
		if len(batch) != wantBatchSizes[i] {
			t.Errorf("batch %d size = %d, want %d", i, len(batch), wantBatchSizes[i])
		}
	}
}

func countWorkspaceOverviewStatuses(rows []WorkspaceOverviewCount) (ready, unavailable int) {
	for _, row := range rows {
		switch row.Status {
		case workspaceOverviewStatusReady:
			ready++
		case workspaceOverviewStatusUnavailable:
			unavailable++
		}
	}
	return ready, unavailable
}

func TestWorkspaceOverviewCountsStopsOnRequestCancellation(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	rows := make([]*models.Workspace, 0, 401)
	for i := 0; i < 401; i++ {
		id := fmt.Sprintf("ws-%03d", i)
		rows = append(rows, &models.Workspace{ID: id, Name: id})
	}
	setWorkspaceOverviewTestRows(svc, repo, rows)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	counter.count = func(_ context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		calls.Add(1)
		cancel()
		return map[string]models.WorkspaceWaitingCounts{workspaceIDs[0]: {Input: 9}}, nil
	}
	_, err := svc.GetWorkspaceOverviewCounts(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("GetWorkspaceOverviewCounts error = %v, want context.Canceled", err)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("count batches called %d times after cancellation, want 1", got)
	}
}

func TestWorkspaceOverviewCountsUsesOrdinaryWorkspaceAuthorization(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{
		{ID: "ws-own", Name: "Own", OwnerID: "user-a", OrgID: "org-a"},
		{ID: "ws-foreign", Name: "Foreign", OwnerID: "user-b", OrgID: "org-a"},
		{ID: "ws-cross-org", Name: "Cross org", OwnerID: "user-a", OrgID: "org-b"},
	})

	previousTenancy := tenancyEnforced
	SetTenancyEnforced(true)
	t.Cleanup(func() { SetTenancyEnforced(previousTenancy) })
	ctx := authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "user-a",
		OrgID:  "org-a",
		Role:   authn.RoleMember,
	})
	var queriedIDs []string
	counter.count = func(_ context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		queriedIDs = append(queriedIDs, workspaceIDs...)
		return map[string]models.WorkspaceWaitingCounts{"ws-own": {Input: 2}}, nil
	}

	got, err := svc.GetWorkspaceOverviewCounts(ctx)
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].WorkspaceID != "ws-own" {
		t.Fatalf("workspace rows = %#v, want only ws-own", got.Workspaces)
	}
	if !reflect.DeepEqual(queriedIDs, []string{"ws-own"}) {
		t.Errorf("queried IDs = %v, want only authorized ws-own", queriedIDs)
	}
}

func TestWorkspaceOverviewCountsFailsClosedOnAccessLookupError(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	rows := []*models.Workspace{{ID: "ws-a", Name: "Workspace", OwnerID: "user-a"}}
	lookupErr := errors.New("membership read failed")
	svc.workspaces = &workspaceOverviewWorkspaceTestRepo{
		WorkspaceRepository: repo,
		rows:                rows,
		memberErr:           lookupErr,
	}
	calls := 0
	counter.count = func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error) {
		calls++
		return map[string]models.WorkspaceWaitingCounts{"ws-a": {Input: 1}}, nil
	}

	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-a", Role: authn.RoleMember})
	if got, err := svc.GetWorkspaceOverviewCounts(ctx); !errors.Is(err, lookupErr) || len(got.Workspaces) != 0 {
		t.Fatalf("GetWorkspaceOverviewCounts = (%#v, %v), want no rows and the access error", got, err)
	}
	if calls != 0 {
		t.Errorf("counted %d batches after access resolution failed, want 0", calls)
	}
	legacy, err := svc.ListWorkspaces(ctx)
	if err != nil || len(legacy) != 0 {
		t.Errorf("legacy ListWorkspaces = (%v, %v), want empty successful list", legacy, err)
	}
}

func TestWorkspaceOverviewCountsUsesCollaborationResolution(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{
		{ID: "ws-allowed", Name: "Allowed"},
		{ID: "ws-denied", Name: "Denied"},
	})
	boundary := &workspaceOverviewCollaborationTestBoundary{denyID: "ws-denied"}
	svc.SetWorkspaceCollaboration(boundary, nil)
	var queriedIDs []string
	counter.count = func(_ context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		queriedIDs = append(queriedIDs, workspaceIDs...)
		return map[string]models.WorkspaceWaitingCounts{"ws-allowed": {Input: 1}}, nil
	}

	got, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].WorkspaceID != "ws-allowed" {
		t.Fatalf("workspace rows = %#v, want only ws-allowed", got.Workspaces)
	}
	if !reflect.DeepEqual(queriedIDs, []string{"ws-allowed"}) {
		t.Errorf("queried IDs = %v, want only collaboration-authorized ws-allowed", queriedIDs)
	}

	boundary.denyID = ""
	boundary.errID = "ws-allowed"
	boundary.err = errors.New("collaboration access read failed")
	queriedIDs = nil
	if _, err := svc.GetWorkspaceOverviewCounts(context.Background()); !errors.Is(err, boundary.err) {
		t.Fatalf("GetWorkspaceOverviewCounts error = %v, want collaboration access failure", err)
	}
	if len(queriedIDs) != 0 {
		t.Errorf("queried IDs after collaboration access failure = %v, want none", queriedIDs)
	}
}

func TestWorkspaceOverviewCountsSkipsNilWorkspaceRows(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{{ID: "ws-a", Name: "A"}, nil})
	counter.count = func(_ context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		if !reflect.DeepEqual(workspaceIDs, []string{"ws-a"}) {
			t.Errorf("queried IDs = %v, want ws-a", workspaceIDs)
		}
		return map[string]models.WorkspaceWaitingCounts{"ws-a": {}}, nil
	}

	got, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].WorkspaceID != "ws-a" {
		t.Fatalf("workspace rows = %#v, want one ws-a row", got.Workspaces)
	}
}

func TestWorkspaceOverviewCountsEmptyAccessSetSkipsCounter(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{})
	calls := 0
	counter.count = func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error) {
		calls++
		return nil, nil
	}

	got, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if len(got.Workspaces) != 0 || got.Partial {
		t.Errorf("empty overview = %#v, want empty and complete", got)
	}
	if calls != 0 {
		t.Errorf("counted %d batches for empty access set, want 0", calls)
	}
}

func TestWorkspaceOverviewCountsWorkspaceListErrorIsReturned(t *testing.T) {
	svc, repo, counter := newWorkspaceOverviewCountsTestService(t)
	listErr := errors.New("workspace list read failed")
	svc.workspaces = &workspaceOverviewWorkspaceTestRepo{
		WorkspaceRepository: repo,
		listErr:             listErr,
	}
	countCalls := 0
	counter.count = func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error) {
		countCalls++
		return nil, nil
	}

	if _, err := svc.GetWorkspaceOverviewCounts(context.Background()); !errors.Is(err, listErr) {
		t.Fatalf("GetWorkspaceOverviewCounts error = %v, want workspace list error", err)
	}
	if countCalls != 0 {
		t.Errorf("counted %d batches after workspace list failed, want 0", countCalls)
	}
	if legacy, err := svc.ListWorkspaces(context.Background()); err == nil || len(legacy) != 0 {
		if err == nil {
			t.Errorf("legacy ListWorkspaces returned %v with no list error", legacy)
		} else {
			t.Errorf("legacy ListWorkspaces error = %v, want list error", err)
		}
	}
}

func TestWorkspaceOverviewCountsUnavailableCounterMarksRowsUnavailable(t *testing.T) {
	svc, repo, _ := newWorkspaceOverviewCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{{ID: "ws-a", Name: "A"}})
	svc.tasks = workspaceOverviewTaskRepoWithoutCounter{TaskRepository: repo}

	got, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if !got.Partial || len(got.Workspaces) != 1 {
		t.Fatalf("overview = %#v, want one partial row", got)
	}
	if got.Workspaces[0].Status != workspaceOverviewStatusUnavailable || got.Workspaces[0].WaitingInputTasks != nil {
		t.Errorf("row = %#v, want unavailable with no count", got.Workspaces[0])
	}
}
