package github

import (
	"context"
	"testing"
	"time"
)

func observationAdoptionPR(title string) *PR {
	return &PR{
		Number: 42, HTMLURL: "https://github.com/acme/demo/pull/42", Title: title,
		RepoOwner: "acme", RepoName: "demo", BaseRepoOwner: "acme", BaseRepoName: "demo",
		HeadRepoOwner: "acme", HeadRepoName: "demo", HeadBranch: "feature/observation",
		HeadSHA: "head-42", BaseBranch: "main", AuthorLogin: "agent", State: "open",
		CreatedAt: time.Now().UTC().Add(-time.Hour),
	}
}

func observationAdoptionStatus(title string) *PRStatus {
	requiredReviews := 1
	return &PRStatus{
		PR:              observationAdoptionPR(title),
		ChecksState:     "success",
		ReviewState:     "approved",
		RequiredReviews: &requiredReviews,
	}
}

func lastTaskPRUpdated(t *testing.T, eb *mockEventBus) *TaskPR {
	t.Helper()
	eb.mu.Lock()
	defer eb.mu.Unlock()
	for i := len(eb.events) - 1; i >= 0; i-- {
		if pr, ok := eb.events[i].Data.(*TaskPR); ok {
			return pr
		}
	}
	return nil
}

func TestAssociatePRWithTaskAdoptsActiveObservationByWatch(t *testing.T) {
	t.Run("observation first", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observation, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || !created || observation == nil {
			t.Fatalf("register observation row=%+v created=%v err=%v", observation, created, err)
		}
		observer := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observer)

		associated, err := f.svc.AssociatePRWithTask(
			ctx, "task-observation", "repo-observation", observationAdoptionPR("Watch discovery"),
		)
		if err != nil || associated == nil {
			t.Fatalf("AssociatePRWithTask row=%+v err=%v", associated, err)
		}
		if associated.ID != observation.ID || associated.Source != TaskPRSourceWatch {
			t.Fatalf("adopted row = %+v, want id %s source %q", associated, observation.ID, TaskPRSourceWatch)
		}
		stored, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
		if err != nil || stored == nil || stored.Source != TaskPRSourceWatch || stored.ID != observation.ID {
			t.Fatalf("stored row = %+v err=%v, want adopted watch row", stored, err)
		}
		if observer.calls != 1 {
			t.Fatalf("comparison reconciliation calls = %d, want 1", observer.calls)
		}
		if event := lastTaskPRUpdated(t, f.eventBus); event == nil || event.Source != TaskPRSourceWatch {
			t.Fatalf("last task PR update = %+v, want adopted watch event", event)
		}
	})

	t.Run("watch first", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observer := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observer)

		watchRow, err := f.svc.AssociatePRWithTask(
			ctx, "task-observation", "repo-observation", observationAdoptionPR("Watch discovery"),
		)
		if err != nil || watchRow == nil || watchRow.Source != TaskPRSourceWatch {
			t.Fatalf("watch association row=%+v err=%v", watchRow, err)
		}
		replayed, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || created || replayed == nil {
			t.Fatalf("observation replay row=%+v created=%v err=%v", replayed, created, err)
		}
		if replayed.ID != watchRow.ID || replayed.Source != TaskPRSourceWatch {
			t.Fatalf("replayed row = %+v, want existing watch row", replayed)
		}
		if observer.calls != 1 {
			t.Fatalf("comparison reconciliation calls = %d, want 1", observer.calls)
		}
		rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
		if err != nil || len(rows) != 1 || rows[0].Source != TaskPRSourceWatch {
			t.Fatalf("task PR rows = %+v err=%v, want one watch row", rows, err)
		}
	})

	t.Run("watch leaves detached observation suppressed", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observation, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || !created || observation == nil {
			t.Fatalf("register observation row=%+v created=%v err=%v", observation, created, err)
		}
		if _, transitioned, err := f.store.DetachTaskPR(ctx, observation.ID); err != nil || !transitioned {
			t.Fatalf("detach observation transitioned=%v err=%v", transitioned, err)
		}
		observer := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observer)

		associated, err := f.svc.AssociatePRWithTask(
			ctx, "task-observation", "repo-observation", observationAdoptionPR("Watch discovery"),
		)
		if err != nil || associated == nil {
			t.Fatalf("AssociatePRWithTask row=%+v err=%v", associated, err)
		}
		if associated.DetachedAt == nil || associated.Source != TaskPRSourceObservation {
			t.Fatalf("detached row = %+v, want suppressed observation tombstone", associated)
		}
		if observer.calls != 0 {
			t.Fatalf("comparison reconciliation calls = %d, want 0", observer.calls)
		}
		active, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
		if err != nil || len(active) != 0 {
			t.Fatalf("active task PR rows = %+v err=%v, want none", active, err)
		}
	})
}

func TestPRWatchResultAdoptsActiveObservationByWatch(t *testing.T) {
	createWatch := func(t *testing.T, f *observationServiceFixture, prNumber int) *PRWatch {
		t.Helper()
		watch, err := f.svc.CreatePRWatchForWorkspace(
			context.Background(), "ws-observation", "session-observation", "task-observation",
			"repo-observation", "acme", "demo", prNumber, "feature/observation",
		)
		if err != nil || watch == nil {
			t.Fatalf("CreatePRWatchForWorkspace watch=%+v err=%v", watch, err)
		}
		return watch
	}

	t.Run("status result after observation", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observation, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || !created || observation == nil {
			t.Fatalf("register observation row=%+v created=%v err=%v", observation, created, err)
		}
		observe := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observe)
		watch := createWatch(t, f, 42)

		applied, changed, err := f.svc.applyPRWatchStatusResult(
			ctx, watch, observationAdoptionStatus("Watch status"), time.Now().UTC(), false,
		)
		if err != nil || !applied || !changed {
			t.Fatalf("applyPRWatchStatusResult applied=%v changed=%v err=%v", applied, changed, err)
		}
		stored, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
		if err != nil || stored == nil || stored.ID != observation.ID || stored.Source != TaskPRSourceWatch {
			t.Fatalf("stored row = %+v err=%v, want adopted watch row", stored, err)
		}
		if observe.calls != 1 || observe.syncCalls != 1 {
			t.Fatalf("comparison reconciliation calls=%d sync=%d, want 1 sync call", observe.calls, observe.syncCalls)
		}
		if event := lastTaskPRUpdated(t, f.eventBus); event == nil || event.Source != TaskPRSourceWatch {
			t.Fatalf("last task PR update = %+v, want adopted watch event", event)
		}
	})

	t.Run("status result before observation", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observe := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observe)
		watch := createWatch(t, f, 42)

		applied, _, err := f.svc.applyPRWatchStatusResult(
			ctx, watch, observationAdoptionStatus("Watch status"), time.Now().UTC(), false,
		)
		if err != nil || !applied {
			t.Fatalf("applyPRWatchStatusResult applied=%v err=%v", applied, err)
		}
		watchRow, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
		if err != nil || watchRow == nil || watchRow.Source != TaskPRSourceWatch {
			t.Fatalf("watch row = %+v err=%v", watchRow, err)
		}
		replayed, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || created || replayed == nil {
			t.Fatalf("observation replay row=%+v created=%v err=%v", replayed, created, err)
		}
		if replayed.ID != watchRow.ID || replayed.Source != TaskPRSourceWatch {
			t.Fatalf("replayed row = %+v, want existing watch row", replayed)
		}
		if observe.calls != 1 || observe.syncCalls != 1 {
			t.Fatalf("comparison reconciliation calls=%d sync=%d, want 1 sync call", observe.calls, observe.syncCalls)
		}
		rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
		if err != nil || len(rows) != 1 || rows[0].Source != TaskPRSourceWatch {
			t.Fatalf("task PR rows = %+v err=%v, want one watch row", rows, err)
		}
	})

	t.Run("discovery after observation", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observation, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || !created || observation == nil {
			t.Fatalf("register observation row=%+v created=%v err=%v", observation, created, err)
		}
		observe := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observe)
		watch := createWatch(t, f, 0)

		accepted, promoted, err := f.svc.applyPRWatchDiscoveryResult(
			ctx, watch, observationAdoptionPR("Watch discovery"), time.Now().UTC(),
		)
		if err != nil || !accepted || !promoted {
			t.Fatalf("applyPRWatchDiscoveryResult accepted=%v promoted=%v err=%v", accepted, promoted, err)
		}
		stored, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
		if err != nil || stored == nil || stored.ID != observation.ID || stored.Source != TaskPRSourceWatch {
			t.Fatalf("stored row = %+v err=%v, want adopted watch row", stored, err)
		}
		if observe.calls != 1 || observe.syncCalls != 0 {
			t.Fatalf("comparison reconciliation calls=%d sync=%d, want 1 discovery call", observe.calls, observe.syncCalls)
		}
		if event := lastTaskPRUpdated(t, f.eventBus); event == nil || event.Source != TaskPRSourceWatch {
			t.Fatalf("last task PR update = %+v, want adopted watch event", event)
		}
	})

	t.Run("discovery before observation", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observe := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observe)
		watch := createWatch(t, f, 0)

		accepted, _, err := f.svc.applyPRWatchDiscoveryResult(
			ctx, watch, observationAdoptionPR("Watch discovery"), time.Now().UTC(),
		)
		if err != nil || !accepted {
			t.Fatalf("applyPRWatchDiscoveryResult accepted=%v err=%v", accepted, err)
		}
		watchRow, err := f.store.GetTaskPRByRepoAndNumber(ctx, "task-observation", "repo-observation", 42)
		if err != nil || watchRow == nil || watchRow.Source != TaskPRSourceWatch {
			t.Fatalf("watch row = %+v err=%v", watchRow, err)
		}
		replayed, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || created || replayed == nil {
			t.Fatalf("observation replay row=%+v created=%v err=%v", replayed, created, err)
		}
		if replayed.ID != watchRow.ID || replayed.Source != TaskPRSourceWatch {
			t.Fatalf("replayed row = %+v, want existing watch row", replayed)
		}
		if observe.calls != 1 || observe.syncCalls != 0 {
			t.Fatalf("comparison reconciliation calls=%d sync=%d, want 1 discovery call", observe.calls, observe.syncCalls)
		}
		rows, err := f.store.ListTaskPRsByTask(ctx, "task-observation")
		if err != nil || len(rows) != 1 || rows[0].Source != TaskPRSourceWatch {
			t.Fatalf("task PR rows = %+v err=%v, want one watch row", rows, err)
		}
	})

	t.Run("status result leaves detached observation suppressed", func(t *testing.T) {
		f := newObservationServiceFixture(t, true)
		ctx := context.Background()
		observation, created, err := f.svc.RegisterObservationPRByURLForWorkspace(
			ctx, "ws-observation", "user-1", "task-observation", "repo-observation",
			"https://github.com/acme/demo/pull/42", nil,
		)
		if err != nil || !created || observation == nil {
			t.Fatalf("register observation row=%+v created=%v err=%v", observation, created, err)
		}
		if _, transitioned, err := f.store.DetachTaskPR(ctx, observation.ID); err != nil || !transitioned {
			t.Fatalf("detach observation transitioned=%v err=%v", transitioned, err)
		}
		observe := &recordingComparisonObserver{}
		f.svc.SetComparisonTargetObserver(observe)
		watch := createWatch(t, f, 42)

		applied, _, err := f.svc.applyPRWatchStatusResult(
			ctx, watch, observationAdoptionStatus("Watch status"), time.Now().UTC(), false,
		)
		if err != nil || !applied {
			t.Fatalf("applyPRWatchStatusResult applied=%v err=%v", applied, err)
		}
		stored, err := f.store.GetTaskPRByRepoAndNumberIncludingDetached(
			ctx, "task-observation", "repo-observation", 42,
		)
		if err != nil || stored == nil || stored.DetachedAt == nil || stored.Source != TaskPRSourceObservation {
			t.Fatalf("stored row = %+v err=%v, want suppressed observation tombstone", stored, err)
		}
		if observe.calls != 0 {
			t.Fatalf("comparison reconciliation calls = %d, want 0", observe.calls)
		}
	})
}
