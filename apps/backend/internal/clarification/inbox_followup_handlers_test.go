package clarification

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

type fakeInboxRecoveryStore struct {
	fakeInboxBundleStore
	blocks      []taskmodels.WorkspaceRecoveryBlockSummary
	hasMore     bool
	err         error
	lastOptions taskmodels.ListWorkspaceRecoveryBlocksOptions
}

func (f *fakeInboxRecoveryStore) ListOpenWorkspaceRecoveryBlocks(
	_ context.Context, options taskmodels.ListWorkspaceRecoveryBlocksOptions,
) ([]taskmodels.WorkspaceRecoveryBlockSummary, bool, error) {
	f.lastOptions = options
	return f.blocks, f.hasMore, f.err
}

func TestHttpListInboxRecoveryBlocks_ListsBlocks(t *testing.T) {
	createdAt := testInboxNow.Add(-30 * time.Minute)
	updatedAt := createdAt.Add(15 * time.Minute)
	store := &fakeInboxRecoveryStore{
		blocks: []taskmodels.WorkspaceRecoveryBlockSummary{{
			BlockID: "b1", SessionID: "s1", SessionState: "WAITING_FOR_INPUT", TaskID: "t1",
			TaskTitle: "Blocked task", Reason: "native_resume_failed", ConsumerReference: "agent_delivery",
			CreatedAt: createdAt, UpdatedAt: updatedAt,
		}},
		hasMore: true,
	}
	h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{}, &store.fakeInboxBundleStore)
	h.inboxBundles = store

	rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1&limit=1", h.httpListInboxRecoveryBlocks)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if store.lastOptions.WorkspaceID != "w1" || store.lastOptions.Limit != 1 || store.lastOptions.CursorBlockID != "" {
		t.Fatalf("reader options = %+v, want workspace w1, limit 1, and no cursor", store.lastOptions)
	}
	var body inboxRecoveryListResponse
	decodeInboxBody(t, rec, &body)
	if len(body.Blocks) != 1 || body.Count != 1 || !body.Truncated || body.NextCursor != encodeInboxCursor(createdAt, "b1") {
		t.Fatalf("body = %+v, want b1 truncated", body)
	}
	got := body.Blocks[0]
	if got.BlockID != "b1" || got.TaskID != "t1" || got.TaskTitle != "Blocked task" || got.SessionID != "s1" ||
		got.SessionState != "WAITING_FOR_INPUT" || got.Reason != "native_resume_failed" ||
		got.ConsumerReference != "agent_delivery" || got.CreatedAt != createdAt.Format(time.RFC3339) ||
		got.UpdatedAt != updatedAt.Format(time.RFC3339) {
		t.Fatalf("block = %+v, want all response fields mapped", got)
	}

	store.blocks = []taskmodels.WorkspaceRecoveryBlockSummary{{
		BlockID: "b2", SessionID: "s2", SessionState: "FAILED", TaskID: "t2",
		TaskTitle: "Next blocked task", Reason: "native_resume_failed", CreatedAt: updatedAt, UpdatedAt: updatedAt,
	}}
	store.hasMore = false
	rec = runInboxGet(h,
		"/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1&limit=1&cursor="+body.NextCursor,
		h.httpListInboxRecoveryBlocks,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("second page status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if store.lastOptions.WorkspaceID != "w1" || store.lastOptions.Limit != 1 ||
		!store.lastOptions.CursorCreatedAt.Equal(createdAt) || store.lastOptions.CursorBlockID != "b1" {
		t.Fatalf("second page options = %+v, want cursor at %s/b1", store.lastOptions, createdAt)
	}
	body = inboxRecoveryListResponse{}
	decodeInboxBody(t, rec, &body)
	if len(body.Blocks) != 1 || body.Blocks[0].BlockID != "b2" || body.Truncated || body.NextCursor != "" {
		t.Fatalf("second page body = %+v, want b2 without more", body)
	}
}

func TestHttpListInboxRecoveryBlocks_Errors(t *testing.T) {
	t.Run("forbidden", func(t *testing.T) {
		store := &fakeInboxRecoveryStore{}
		h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{authzErr: repoerrors.ErrWorkspaceNotFound}, &store.fakeInboxBundleStore)
		h.inboxBundles = store
		rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1", h.httpListInboxRecoveryBlocks)
		if rec.Code != http.StatusNotFound || store.lastOptions.WorkspaceID != "" {
			t.Fatalf("status = %d (reader options %+v), want 404 without a read", rec.Code, store.lastOptions)
		}
	})
	t.Run("store failure", func(t *testing.T) {
		store := &fakeInboxRecoveryStore{err: errors.New("boom")}
		h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{}, &store.fakeInboxBundleStore)
		h.inboxBundles = store
		rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1", h.httpListInboxRecoveryBlocks)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
	t.Run("unsupported store", func(t *testing.T) {
		h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{}, &fakeInboxBundleStore{})
		rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1", h.httpListInboxRecoveryBlocks)
		if rec.Code != http.StatusNotImplemented {
			t.Fatalf("status = %d, want 501", rec.Code)
		}
	})
	t.Run("limit cap", func(t *testing.T) {
		store := &fakeInboxRecoveryStore{}
		h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{}, &store.fakeInboxBundleStore)
		h.inboxBundles = store
		rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1&limit=201", h.httpListInboxRecoveryBlocks)
		if rec.Code != http.StatusOK || store.lastOptions.Limit != maxInboxLimit {
			t.Fatalf("status = %d, reader limit = %d, want 200 and limit %d", rec.Code, store.lastOptions.Limit, maxInboxLimit)
		}
	})
	t.Run("invalid cursor", func(t *testing.T) {
		store := &fakeInboxRecoveryStore{}
		h := newInboxTestHandler(t, nil, alwaysAllowAuthorizer{}, &fakeInboxTasks{}, &store.fakeInboxBundleStore)
		h.inboxBundles = store
		rec := runInboxGet(h, "/api/v1/clarification-inbox/recovery-blocks?workspace_id=w1&cursor=invalid", h.httpListInboxRecoveryBlocks)
		if rec.Code != http.StatusBadRequest || store.lastOptions.WorkspaceID != "" {
			t.Fatalf("status = %d, reader options = %+v, want 400 without a read", rec.Code, store.lastOptions)
		}
	})
}
