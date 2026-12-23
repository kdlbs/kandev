package cleanup

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var slowPageUpper = UpperBounds{SchemaVersion: 1, UpperTask: "task-upper", UpperMessageRow: 99}

var slowPageCursorA = Cursor{Category: CategoryToolPayloads, KeyAfter: "item-a"}

var slowPageCursorB = Cursor{Category: CategoryToolPayloads, KeyAfter: "item-b"}

type slowPageCall struct {
	selection NormalizedSelection
	cursor    Cursor
	upper     UpperBounds
	limits    PageLimits
}

type recordingCleanupAdapter struct {
	scriptedAdapter
	mu    sync.Mutex
	calls []slowPageCall
}

func (a *recordingCleanupAdapter) PreviewPage(
	ctx context.Context,
	selection NormalizedSelection,
	cursor Cursor,
	upper UpperBounds,
	limits PageLimits,
) (CandidatePage, error) {
	a.mu.Lock()
	a.calls = append(a.calls, slowPageCall{selection: selection, cursor: cursor, upper: upper, limits: limits})
	a.mu.Unlock()
	return a.scriptedAdapter.PreviewPage(ctx, selection, cursor, upper, limits)
}

func (a *recordingCleanupAdapter) recordedCalls() []slowPageCall {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]slowPageCall(nil), a.calls...)
}

func (a *recordingCleanupAdapter) callCount() int {
	a.scriptedAdapter.mu.Lock()
	defer a.scriptedAdapter.mu.Unlock()
	return a.scriptedAdapter.calls
}

func scriptedCallCount(a *scriptedAdapter) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls
}

type slowPageSnapshot struct {
	checked      int64
	selected     int64
	skipped      map[string]int64
	coverage     Coverage
	categories   []CategoryEstimate
	manifestKeys []string
}

func assertSlowPageRecovery(t *testing.T, stallCursor Cursor, stalledReads int) {
	t.Helper()
	control, _, _ := runSlowPageScan(t, newCanonicalSlowPageAdapter(0, Cursor{}))
	recovered, status, adapter := runSlowPageScan(t, newCanonicalSlowPageAdapter(stalledReads, stallCursor))
	require.Equal(t, control, recovered)
	require.Equal(t, "succeeded", status.Last.State)
	require.Equal(t, int64(2), status.Last.Checked)
	require.Equal(t, int64(300), status.Last.SelectedBytes)
	require.Equal(t, map[string]int64{"protected": 3, "invalid_candidate": 1}, status.Last.Skipped)
	require.Equal(t, []string{"tool_payloads\x00item-a", "tool_payloads\x00item-b"}, recovered.manifestKeys)

	calls := adapter.recordedCalls()
	stallIndex := 0
	for index, call := range calls {
		if call.cursor == stallCursor {
			stallIndex = index
			break
		}
	}
	require.GreaterOrEqual(t, len(calls), stallIndex+2)
	require.Equal(t, min(25, 50), calls[stallIndex+1].limits.MaxRows)
	require.Equal(t, int64(2048), calls[stallIndex+1].limits.MaxBytes)
	for index := stallIndex + 1; index <= stallIndex+stalledReads; index++ {
		require.Equal(t, stallCursor, calls[index].cursor)
		require.Equal(t, slowPageUpper, calls[index].upper)
		require.True(t, reflect.DeepEqual(calls[stallIndex].selection, calls[index].selection))
		require.Equal(t, int64(2048), calls[index].limits.MaxBytes)
	}
	if stalledReads == 2 {
		require.Equal(t, 1, calls[stallIndex+2].limits.MaxRows)
		require.Equal(t, 50, calls[stallIndex+3].limits.MaxRows, "normal page size resumes after progress")
	}
}

func runSlowPageScan(
	t *testing.T,
	adapter *recordingCleanupAdapter,
) (slowPageSnapshot, Status, *recordingCleanupAdapter) {
	t.Helper()
	f := newCleanupFixture(t)
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	svc := New(f.pool, Options{
		Candidates: adapter, Now: func() time.Time { return now }, PageRows: 50, PageBytes: 2048,
	})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.NotNil(t, status.Last)
	manifest := loadPersistedManifest(t, f, id)
	keys := make([]string, 0, 2)
	for _, page := range manifest.Pages {
		for _, item := range page.Items {
			keys = append(keys, item.Category+"\x00"+item.Key)
		}
	}
	sort.Strings(keys)
	return slowPageSnapshot{
		checked: status.Last.Checked, selected: status.Last.SelectedBytes,
		skipped: status.Last.Skipped, coverage: status.Last.Coverage,
		categories: status.Last.Categories, manifestKeys: keys,
	}, status, adapter
}

func newCanonicalSlowPageAdapter(stalledReads int, stallCursor Cursor) *recordingCleanupAdapter {
	adapter := &recordingCleanupAdapter{}
	var mu sync.Mutex
	var stalledAtCursor int
	adapter.scriptedAdapter.preview = func(
		_ context.Context,
		_ int,
		_ NormalizedSelection,
		cursor Cursor,
		_ UpperBounds,
		_ PageLimits,
	) (CandidatePage, error) {
		if cursor == stallCursor && stalledReads > 0 {
			mu.Lock()
			stall := stalledAtCursor < stalledReads
			if stall {
				stalledAtCursor++
			}
			mu.Unlock()
			if stall {
				return CandidatePage{
					Next: cursor, Upper: slowPageUpper, Partial: true, LimitReached: true,
					Skipped: map[string]int64{"discarded_deadline_scan": int64(stalledAtCursor)},
				}, nil
			}
		}
		return canonicalSlowPage(cursor)
	}
	return adapter
}

func canonicalSlowPage(cursor Cursor) (CandidatePage, error) {
	switch cursor {
	case (Cursor{}):
		return CandidatePage{
			Items: []CandidateItem{{Category: CategoryToolPayloads, Key: "item-a", Owner: "messages", Version: "v1", Bytes: 100}},
			Next:  slowPageCursorA, Upper: slowPageUpper, Skipped: map[string]int64{"protected": 1},
		}, nil
	case slowPageCursorA:
		return CandidatePage{Next: slowPageCursorB, Upper: slowPageUpper, Skipped: map[string]int64{"protected": 2}}, nil
	case slowPageCursorB:
		return CandidatePage{
			Items: []CandidateItem{{Category: CategoryToolPayloads, Key: "item-b", Owner: "messages", Version: "v2", Bytes: 200}},
			Next:  slowPageCursorB, Done: true, Upper: slowPageUpper,
			Skipped: map[string]int64{"invalid_candidate": 1},
		}, nil
	default:
		return CandidatePage{}, fmt.Errorf("unexpected cursor: %+v", cursor)
	}
}

func testSlowPageExhaustion(t *testing.T) {
	f := newCleanupFixture(t)
	var logMu sync.Mutex
	var logText string
	adapter := &recordingCleanupAdapter{}
	adapter.scriptedAdapter.preview = func(
		ctx context.Context,
		call int,
		selection NormalizedSelection,
		cursor Cursor,
		upper UpperBounds,
		limits PageLimits,
	) (CandidatePage, error) {
		page, err := canonicalSlowPage(cursor)
		if err != nil {
			return page, err
		}
		page.Items = nil
		page.Next = cursor
		page.Partial = true
		page.LimitReached = true
		page.Skipped = map[string]int64{"private-row-id": int64(call)}
		return page, nil
	}
	now := time.Now().UTC()
	svc := New(f.pool, Options{
		Candidates: adapter, Now: func() time.Time { return now }, PageRows: 50,
		Log: func(_ context.Context, message string, err error) {
			logMu.Lock()
			defer logMu.Unlock()
			logText = message + ": " + fmt.Sprint(err)
		},
	})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, "failed", status.Last.State)
	require.Equal(t, "analysis_stalled", status.Last.Error)
	require.False(t, status.Last.Coverage.Complete)
	require.True(t, status.Last.Coverage.Partial)
	require.Equal(t, 3, adapter.callCount())
	require.Zero(t, countPreviewManifests(t, f, id))
	_, err = svc.Run(context.Background(), RunRequest{
		PreviewID: id, RequestID: "stalled-analysis", BackupChoice: "skip",
	}, "admin-1")
	require.Error(t, err)
	logMu.Lock()
	defer logMu.Unlock()
	require.Contains(t, logText, "category=tool_payloads")
	require.Contains(t, logText, "attempts=3")
	require.Contains(t, logText, "elapsed=")
	require.NotContains(t, logText, id)
	require.NotContains(t, logText, "private-row-id")
}

func testSlowPageInconsistentUpper(t *testing.T) {
	f := newCleanupFixture(t)
	adapter := &scriptedAdapter{preview: func(
		_ context.Context, call int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, _ PageLimits,
	) (CandidatePage, error) {
		if call == 1 {
			return CandidatePage{Next: cursor, Upper: slowPageUpper, Partial: true, LimitReached: true}, nil
		}
		changedUpper := slowPageUpper
		changedUpper.UpperMessageRow++
		return CandidatePage{
			Items: []CandidateItem{{Category: CategoryToolPayloads, Key: "late-item", Owner: "messages", Bytes: 100}},
			Next:  slowPageCursorA, Upper: changedUpper,
		}, nil
	}}
	svc := New(f.pool, Options{Candidates: adapter})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, "analysis_stalled", status.Last.Error)
	require.Zero(t, status.Last.Checked)
	require.Equal(t, 2, scriptedCallCount(adapter))
	require.Zero(t, countPreviewManifests(t, f, id))
}

func testSlowPageUnflaggedStall(t *testing.T) {
	f := newCleanupFixture(t)
	adapter := &scriptedAdapter{preview: func(
		_ context.Context, _ int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, _ PageLimits,
	) (CandidatePage, error) {
		return CandidatePage{Next: cursor, Partial: true}, nil
	}}
	svc := New(f.pool, Options{Candidates: adapter})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, "analysis_stalled", status.Last.Error)
	require.Equal(t, 1, scriptedCallCount(adapter))
}

func testSlowPageAdapterError(t *testing.T) {
	f := newCleanupFixture(t)
	adapter := &scriptedAdapter{preview: func(
		_ context.Context, call int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, _ PageLimits,
	) (CandidatePage, error) {
		if call == 1 {
			return CandidatePage{Next: cursor, Partial: true, LimitReached: true}, nil
		}
		return CandidatePage{}, errors.New("read failed")
	}}
	svc := New(f.pool, Options{Candidates: adapter})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, "analysis_failed", status.Last.Error)
	require.Equal(t, 2, scriptedCallCount(adapter))
}

func testSlowPageGenerationChange(t *testing.T) {
	f := newCleanupFixture(t)
	var svc *Service
	adapter := &scriptedAdapter{preview: func(
		_ context.Context, _ int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, _ PageLimits,
	) (CandidatePage, error) {
		svc.setPersistentGeneration(svc.currentGeneration() + 1)
		return CandidatePage{Next: cursor, Upper: slowPageUpper, Partial: true, LimitReached: true}, nil
	}}
	svc = New(f.pool, Options{Candidates: adapter, DatabasePath: f.path})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, errorCodeDatabaseChanged, status.Last.Error)
	require.Equal(t, 1, scriptedCallCount(adapter))
	require.Zero(t, countPreviewManifests(t, f, id))
}

func testSlowPageCancellation(t *testing.T) {
	f := newCleanupFixture(t)
	retryStarted := make(chan struct{})
	adapter := &scriptedAdapter{preview: func(
		ctx context.Context, call int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, _ PageLimits,
	) (CandidatePage, error) {
		if call == 1 {
			return CandidatePage{Next: cursor, Upper: slowPageUpper, Partial: true, LimitReached: true}, nil
		}
		close(retryStarted)
		<-ctx.Done()
		return CandidatePage{}, ctx.Err()
	}}
	svc := New(f.pool, Options{Candidates: adapter})
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	select {
	case <-retryStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("analysis did not start a recovery read")
	}
	status, err := svc.Cancel(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "cancelled", status.Last.State)
	require.Equal(t, 2, scriptedCallCount(adapter))
	require.Zero(t, countPreviewManifests(t, f, id))
}
