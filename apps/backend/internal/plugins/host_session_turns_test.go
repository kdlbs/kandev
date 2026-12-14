package plugins

import (
	"context"
	"fmt"
	"testing"
	"time"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ sessionTurnTimingSource = (*taskservice.Service)(nil)

type fakeSessionTurnTimingSource struct {
	*fakeTaskDataSource
	result taskmodels.SessionTurnTimingResult
	err    error
	calls  []taskmodels.SessionTurnTimingFilter
}

func newFakeSessionTurnTimingSource() *fakeSessionTurnTimingSource {
	return &fakeSessionTurnTimingSource{
		fakeTaskDataSource: &fakeTaskDataSource{
			workspaces: []*taskmodels.Workspace{{ID: "workspace-one"}},
		},
	}
}

func (f *fakeSessionTurnTimingSource) ListSessionTurnTimings(
	_ context.Context,
	filter taskmodels.SessionTurnTimingFilter,
) (taskmodels.SessionTurnTimingResult, error) {
	f.calls = append(f.calls, filter)
	if f.err != nil {
		return taskmodels.SessionTurnTimingResult{}, f.err
	}
	result := f.result
	if filter.SessionID != "" {
		items := make([]taskmodels.SessionTurnTiming, 0, len(result.Items))
		for _, item := range result.Items {
			if item.SessionID == filter.SessionID {
				items = append(items, item)
			}
		}
		result.Items = items
	}
	return result, nil
}

func (f *fakeSessionTurnTimingSource) lastCall() taskmodels.SessionTurnTimingFilter {
	if len(f.calls) == 0 {
		return taskmodels.SessionTurnTimingFilter{}
	}
	return f.calls[len(f.calls)-1]
}

type contextErrorWorkspaceSource struct {
	*fakeSessionTurnTimingSource
	listErr error
}

func (f *contextErrorWorkspaceSource) ListWorkspaces(context.Context) ([]*taskmodels.Workspace, error) {
	return nil, f.listErr
}

func newSessionTurnHost(t *testing.T, source *fakeSessionTurnTimingSource, grants []string) *pluginHost {
	t.Helper()
	return newExactReadHost(t, source, []string{"session_turns"}, grants)
}

func sessionTurnTimingFixture() []taskmodels.SessionTurnTiming {
	started := time.Date(2026, 11, 2, 9, 0, 0, 123456789, time.UTC)
	completed := started.Add(10 * time.Minute)
	return []taskmodels.SessionTurnTiming{
		{TurnID: "turn-one", SessionID: "session-one", StartedAt: started, CompletedAt: &completed},
		{TurnID: "turn-two", SessionID: "session-two", StartedAt: started.Add(time.Hour)},
	}
}

func TestSessionTurnHostAuthorization(t *testing.T) {
	ctx := context.Background()
	source := newFakeSessionTurnTimingSource()
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}

	denied := newSessionTurnHost(t, source, nil)
	_, err := denied.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "denied", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	})
	if status.Code(err) != codes.PermissionDenied || len(source.calls) != 0 {
		t.Fatalf("missing grant = %v with %d source calls; want PermissionDenied before reading", err, len(source.calls))
	}

	host := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	reader := host.SessionTurns()
	page, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "allowed", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	})
	if err != nil || len(page.Items) != 2 || page.Items[0].TurnID != "turn-one" {
		t.Fatalf("authorized read = %+v, err=%v", page, err)
	}
	if page.Items[0].CompletedAt == nil || page.Items[1].CompletedAt != nil {
		t.Fatalf("wire projection lost completion presence: %+v", page.Items)
	}

	callsBefore := len(source.calls)
	for _, query := range []pluginsdk.SessionTurnQuery{
		{RequestID: "neither", WorkspaceID: "workspace-one", Page: pluginsdk.ExactReadPage{Limit: 10}},
		{RequestID: "both", WorkspaceID: "workspace-one", TaskID: "task-one", SessionID: "session-one", Page: pluginsdk.ExactReadPage{Limit: 10}},
	} {
		if _, err := reader.ListSessionTurns(ctx, query); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("selector query %+v = %v, want InvalidArgument", query, err)
		}
	}
	badFrom := "not-a-timestamp"
	if _, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "bad-time", WorkspaceID: "workspace-one", TaskID: "task-one",
		StartedFrom: &badFrom, Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("malformed time = %v, want InvalidArgument", err)
	}
	from := "2026-11-02T10:00:00Z"
	before := "2026-11-02T09:00:00Z"
	if _, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "reversed", WorkspaceID: "workspace-one", TaskID: "task-one",
		StartedFrom: &from, StartedBefore: &before, Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("reversed range = %v, want InvalidArgument", err)
	}
	if len(source.calls) != callsBefore {
		t.Fatalf("invalid requests reached the source %d times", len(source.calls)-callsBefore)
	}

	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: false}
	for _, query := range []pluginsdk.SessionTurnQuery{
		{RequestID: "foreign-task", WorkspaceID: "workspace-one", TaskID: "task-foreign", Page: pluginsdk.ExactReadPage{Limit: 10}},
		{RequestID: "foreign-session", WorkspaceID: "workspace-one", SessionID: "session-foreign", Page: pluginsdk.ExactReadPage{Limit: 10}},
	} {
		if _, err := reader.ListSessionTurns(ctx, query); status.Code(err) != codes.NotFound {
			t.Fatalf("foreign target %+v = %v, want NotFound", query, err)
		}
	}

	if _, err := host.service.approvalRevoke(host.installationID, "workspace-one", "human", "revoke", "revoke-session-turns"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "revoked", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("revoked read = %v, want PermissionDenied", err)
	}

	foreignInstallation := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	foreignInstallation.installationID = "foreign-installation"
	if _, err := foreignInstallation.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "foreign-installation", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("foreign installation = %v, want PermissionDenied", err)
	}

	source.err = fmt.Errorf("database is down")
	host = newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	if _, err := host.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "source-error", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("source error = %v, want Unavailable", err)
	}

	contextErrors := []struct {
		name string
		err  error
		want codes.Code
	}{
		{name: "canceled", err: context.Canceled, want: codes.Canceled},
		{name: "wrapped deadline", err: fmt.Errorf("load turn timing: %w", context.DeadlineExceeded), want: codes.DeadlineExceeded},
	}
	for _, tc := range contextErrors {
		source := newFakeSessionTurnTimingSource()
		source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}
		source.err = tc.err
		host := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
		if _, err := host.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
			RequestID: "source-" + tc.name, WorkspaceID: "workspace-one", TaskID: "task-one",
			Page: pluginsdk.ExactReadPage{Limit: 10},
		}); status.Code(err) != tc.want {
			t.Fatalf("source %s = %v, want %v", tc.name, err, tc.want)
		}

		wrapped := &contextErrorWorkspaceSource{
			fakeSessionTurnTimingSource: newFakeSessionTurnTimingSource(),
			listErr:                     tc.err,
		}
		host = newExactReadHost(t, wrapped, []string{"session_turns"}, []string{"host.v2.read:session_turns"})
		if _, err := host.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
			RequestID: "admission-" + tc.name, WorkspaceID: "workspace-one", TaskID: "task-one",
			Page: pluginsdk.ExactReadPage{Limit: 10},
		}); status.Code(err) != tc.want {
			t.Fatalf("admission %s = %v, want %v", tc.name, err, tc.want)
		}
	}

	storageFailure := &contextErrorWorkspaceSource{
		fakeSessionTurnTimingSource: newFakeSessionTurnTimingSource(),
		listErr:                     fmt.Errorf("workspace list failed"),
	}
	host = newExactReadHost(t, storageFailure, []string{"session_turns"}, []string{"host.v2.read:session_turns"})
	if _, err := host.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "admission-storage", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("admission storage error = %v, want Unavailable", err)
	}
}

func TestSessionTurnHostSnapshots(t *testing.T) {
	ctx := context.Background()
	source := newFakeSessionTurnTimingSource()
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}
	host := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	reader := host.SessionTurns()
	query := pluginsdk.SessionTurnQuery{
		RequestID: "first", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 1},
	}
	first, err := reader.ListSessionTurns(ctx, query)
	if err != nil || len(first.Items) != 1 || !first.PageInfo.HasMore || first.PageInfo.NextCursor == "" {
		t.Fatalf("first page = %+v, err=%v", first, err)
	}
	if source.lastCall().Limit != sessionTurnsSourceLimit {
		t.Fatalf("first page source limit = %d, want %d", source.lastCall().Limit, sessionTurnsSourceLimit)
	}
	source.result.Items[1].TurnID = "turn-changed"
	continuation := pluginsdk.SessionTurnQuery{
		RequestID: "second", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 1, Cursor: first.PageInfo.NextCursor, SnapshotVersion: first.PageInfo.SnapshotVersion},
	}
	second, err := reader.ListSessionTurns(ctx, continuation)
	if err != nil || len(second.Items) != 1 || second.Items[0].TurnID != "turn-two" {
		t.Fatalf("continuation page = %+v, err=%v; want the frozen snapshot row", second, err)
	}
	if source.lastCall().Limit != 0 {
		t.Fatalf("continuation scope check limit = %d, want 0", source.lastCall().Limit)
	}

	changedFilter := continuation
	changedFilter.TaskID = ""
	changedFilter.SessionID = "session-one"
	if _, err := reader.ListSessionTurns(ctx, changedFilter); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("changed filter continuation = %v, want FailedPrecondition", err)
	}

	// A transfer commits by removing the target from this workspace before the
	// next continuation. The cached snapshot must not bypass the scope check.
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: false}
	if _, err := reader.ListSessionTurns(ctx, continuation); status.Code(err) != codes.NotFound {
		t.Fatalf("transferred continuation = %v, want NotFound", err)
	}

	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}
	if _, err := host.service.approvalRevoke(host.installationID, "workspace-one", "human", "revoke", "revoke-session-turns"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ListSessionTurns(ctx, continuation); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("revoked continuation = %v, want PermissionDenied", err)
	}
	if _, err := host.service.approvalGrant(host.installationID, "workspace-one", 3,
		ManifestCapabilityDigest(host.service.installedRecordByInstallationID(host.installationID).Manifest),
		[]string{"host.v2.read:session_turns"}, "human", "regrant", "regrant-session-turns"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ListSessionTurns(ctx, continuation); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("replaced approval continuation = %v, want FailedPrecondition", err)
	}

	completedAt := time.Date(2026, 11, 2, 9, 30, 0, 0, time.UTC)
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: []taskmodels.SessionTurnTiming{{
		TurnID: "turn-one", SessionID: "session-one",
		StartedAt:   time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC),
		CompletedAt: &completedAt,
	}}}
	fresh, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "fresh", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	})
	if err != nil || len(fresh.Items) != 1 || fresh.Items[0].CompletedAt == nil ||
		*fresh.Items[0].CompletedAt != "2026-11-02T09:30:00Z" {
		t.Fatalf("fresh read = %+v, err=%v; want the newly completed turn", fresh, err)
	}

	from := "2026-11-02T10:00:00+01:00"
	before := "2026-11-02T12:00:00+01:00"
	if _, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "bounded", WorkspaceID: "workspace-one", TaskID: "task-one",
		StartedFrom: &from, StartedBefore: &before, Page: pluginsdk.ExactReadPage{Limit: 1},
	}); err != nil {
		t.Fatal(err)
	}
	last := source.lastCall()
	wantFrom := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	wantBefore := time.Date(2026, 11, 2, 11, 0, 0, 0, time.UTC)
	if last.StartedFrom == nil || !last.StartedFrom.Equal(wantFrom) ||
		last.StartedBefore == nil || !last.StartedBefore.Equal(wantBefore) {
		t.Fatalf("normalized bounds = %+v, want UTC bounds", last)
	}

	rows := make([]taskmodels.SessionTurnTiming, exactSnapshotMaxRows+1)
	for i := range rows {
		rows[i] = taskmodels.SessionTurnTiming{
			TurnID: fmt.Sprintf("turn-%04d", i), SessionID: "session-one",
			StartedAt: time.Date(2026, 11, 2, 0, 0, 0, i, time.UTC),
		}
	}
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: rows}
	if _, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "overflow", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("oversized read = %v, want ResourceExhausted", err)
	}
}

func TestSessionTurnHostWire(t *testing.T) {
	ctx := context.Background()
	source := newFakeSessionTurnTimingSource()
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}
	host := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	wireHost := dialPluginHostOverWire(t, host)
	reader, ok := pluginsdk.HostSessionTurns(wireHost)
	if !ok {
		t.Fatal("plugin Host transport does not expose session turn timing")
	}
	first, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "wire-turns-one", WorkspaceID: "workspace-one", SessionID: "session-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	})
	if err != nil || len(first.Items) != 1 {
		t.Fatalf("wire session-one turns = %+v, err=%v", first, err)
	}
	if first.Items[0].TurnID != "turn-one" || first.Items[0].SessionID != "session-one" ||
		first.Items[0].StartedAt != "2026-11-02T09:00:00.123456789Z" {
		t.Fatalf("wire timing fields = %+v", first.Items[0])
	}
	if first.Items[0].CompletedAt == nil || *first.Items[0].CompletedAt != "2026-11-02T09:10:00.123456789Z" {
		t.Fatalf("wire completed timestamp = %v", first.Items[0].CompletedAt)
	}
	if source.lastCall().SessionID != "session-one" || source.lastCall().TaskID != "" {
		t.Fatalf("wire selector = %+v, want session-one", source.lastCall())
	}
	second, err := reader.ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "wire-turns-two", WorkspaceID: "workspace-one", SessionID: "session-two",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	})
	if err != nil || len(second.Items) != 1 {
		t.Fatalf("wire session-two turns = %+v, err=%v", second, err)
	}
	if second.Items[0].TurnID != "turn-two" || second.Items[0].SessionID != "session-two" ||
		second.Items[0].StartedAt != "2026-11-02T10:00:00.123456789Z" {
		t.Fatalf("wire session-two timing fields = %+v", second.Items[0])
	}
	if second.Items[0].CompletedAt != nil {
		t.Fatalf("wire open turn completion = %v, want nil", second.Items[0].CompletedAt)
	}
	if source.lastCall().SessionID != "session-two" {
		t.Fatalf("wire selector = %+v, want session-two", source.lastCall())
	}
	if first.PageInfo.Receipt.InstallationID != host.installationID || second.PageInfo.Receipt.InstallationID != host.installationID {
		t.Fatalf("wire page receipts = %+v / %+v", first.PageInfo.Receipt, second.PageInfo.Receipt)
	}
	exact, ok := pluginsdk.HostV2(wireHost)
	if !ok {
		t.Fatal("wire Host does not expose exact host capabilities")
	}
	if _, err := exact.GetCapabilityContext(ctx, "workspace-one"); err != nil {
		t.Fatalf("existing Host read after turn timing: %v", err)
	}
}

func TestSessionTurnHostAvailability(t *testing.T) {
	ctx := context.Background()
	source := newFakeSessionTurnTimingSource()
	source.result = taskmodels.SessionTurnTimingResult{TargetVisible: true, Items: sessionTurnTimingFixture()}
	host := newSessionTurnHost(t, source, []string{"host.v2.read:session_turns"})
	wireHost := dialPluginHostOverWire(t, host)
	exact, ok := pluginsdk.HostV2(wireHost)
	if !ok {
		t.Fatal("wire Host does not expose exact host capabilities")
	}
	capability, err := exact.GetCapabilityContext(ctx, "workspace-one")
	if err != nil {
		t.Fatal(err)
	}
	assertSessionTurnCapability(t, capability, true, "")
	found := false
	for _, operation := range capability.Operations {
		if operation.Method == sessionTurnsListMethod {
			found = true
		}
	}
	if !found {
		t.Fatal("session turn timing method missing from capability discovery")
	}

	unauthorized := newSessionTurnHost(t, source, nil)
	unauthorizedCapability, err := unauthorized.GetCapabilityContext(ctx, "workspace-one")
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range unauthorizedCapability.Operations {
		if operation.Method != sessionTurnsListMethod {
			continue
		}
		if !operation.Supported || operation.Authorized || operation.UnavailableReason == "" {
			t.Fatalf("ungranted capability = %+v, want supported but unauthorized", operation)
		}
	}

	missing := newExactReadHost(t, &fakeTaskDataSource{
		workspaces: []*taskmodels.Workspace{{ID: "workspace-one"}},
	}, []string{"session_turns"}, []string{"host.v2.read:session_turns"})
	missingCapability, err := missing.GetCapabilityContext(ctx, "workspace-one")
	if err != nil {
		t.Fatal(err)
	}
	assertSessionTurnCapability(t, missingCapability, false, "session_turn_timing_data_unavailable")
	if _, err := missing.SessionTurns().ListSessionTurns(ctx, pluginsdk.SessionTurnQuery{
		RequestID: "missing-source", WorkspaceID: "workspace-one", TaskID: "task-one",
		Page: pluginsdk.ExactReadPage{Limit: 10},
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("missing source read = %v, want Unavailable", err)
	}
}

func assertSessionTurnCapability(t *testing.T, capability *pluginsdk.CapabilityContext, supported bool, reason string) {
	t.Helper()
	for _, operation := range capability.Operations {
		if operation.Method != sessionTurnsListMethod {
			continue
		}
		if operation.Supported != supported || operation.UnavailableReason != reason {
			t.Fatalf("session turn capability = %+v, want supported=%v reason=%q", operation, supported, reason)
		}
		if supported && !operation.Authorized {
			t.Fatalf("supported session turn capability is not authorized: %+v", operation)
		}
		return
	}
	t.Fatal("session turn timing method missing from capability discovery")
}
