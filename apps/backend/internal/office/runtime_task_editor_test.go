package office

import (
	"context"
	"errors"
	"slices"
	"testing"

	rt "github.com/kdlbs/kandev/apps/backend/internal/office/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type recordingTaskWriter struct {
	request *taskservice.UpdateTaskRequest
	err     error
}

func (w *recordingTaskWriter) UpdateTask(_ context.Context, _ string, req *taskservice.UpdateTaskRequest) (*models.Task, error) {
	w.request = req
	return nil, w.err
}

func TestRuntimeTaskEditor(t *testing.T) {
	run := rt.RunContext{WorkspaceID: "ws"}
	for _, tc := range []struct {
		name, parent       string
		writerErr, wantErr error
	}{
		{name: "rename and reparent", parent: "parent"},
		{name: "different project", parent: "foreign", wantErr: rt.ErrTaskOutOfScope},
		{name: "membership changed", writerErr: repoerrors.ErrOfficeTaskEditScope, wantErr: rt.ErrTaskOutOfScope},
		{name: "invalid parent", parent: "parent", writerErr: taskservice.ErrInvalidParent, wantErr: rt.ErrInvalidTaskEdit},
		{name: "overlong title", writerErr: taskservice.ErrTaskTitleTooLong, wantErr: rt.ErrInvalidTaskEdit},
		{name: "missing writer", wantErr: rt.ErrRuntimeDependencyMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &recordingTaskWriter{err: tc.writerErr}
			var fields []string
			editor := runtimeTaskEditor{
				project: func(_ context.Context, ws, id string) (string, error) {
					if ws != run.WorkspaceID {
						t.Fatalf("unexpected workspace %q", ws)
					}
					if id == "foreign" {
						return "other", nil
					}
					return "game", nil
				},
				publish: func(_ context.Context, id string, changed ...string) {
					if id != "card" {
						t.Fatalf("unexpected card %q", id)
					}
					fields = changed
				},
			}
			if tc.wantErr != rt.ErrRuntimeDependencyMissing {
				editor.writer = writer
			}
			title := "  Build  "
			edit := rt.TaskEdit{Title: &title, Parent: &tc.parent}
			err := editor.EditOfficeTask(context.Background(), run, "card", edit)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
			if tc.writerErr != nil && tc.writerErr != repoerrors.ErrOfficeTaskEditScope && !errors.Is(err, tc.writerErr) {
				t.Fatalf("lost validation error: %v", err)
			}
			if err != nil {
				if fields != nil || tc.writerErr == nil && writer.request != nil {
					t.Fatal("failed edit published or wrote unexpectedly")
				}
				return
			}
			req := writer.request
			if req == nil || req.Title == nil || *req.Title != "Build" || req.ParentID != edit.Parent ||
				req.OfficeEditScope == nil || *req.OfficeEditScope != (models.OfficeTaskEditScope{WorkspaceID: "ws", ProjectID: "game"}) ||
				!slices.Equal(fields, []string{"title", "parent_id", "metadata"}) {
				t.Fatalf("unexpected write %+v, published %v", req, fields)
			}
		})
	}
}
