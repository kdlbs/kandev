package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

// annotationTaskCreator is a minimal TaskCreator fake for the annotation
// predicate: it can report a task's workspace and, unlike
// recordingTaskCreator, can distinguish "no such task" from "lookup
// failed".
type annotationTaskCreator struct {
	workspaces map[string]string
	lookupErr  error
	lookups    []string
}

func (c *annotationTaskCreator) GetTaskWorkspaceID(_ context.Context, taskID string) (string, error) {
	c.lookups = append(c.lookups, taskID)
	if c.lookupErr != nil {
		return "", c.lookupErr
	}
	return c.workspaces[taskID], nil
}

func (c *annotationTaskCreator) GetTaskProjectID(context.Context, string) (string, error) {
	return "", nil
}
func (c *annotationTaskCreator) CreateOfficeTaskAsAgent(
	context.Context, string, string, string, string, string, string, string, shared.AgentTaskRelations,
) (string, error) {
	return "", nil
}
func (c *annotationTaskCreator) CreateOfficeSubtaskAsAgent(
	context.Context, string, string, string, string, string, string, shared.AgentTaskRelations,
) (string, error) {
	return "", nil
}

func tasklessAnnotationRunCtx(workspaceID string, tasks *annotationTaskCreator) (RunContext, *Actions) {
	runCtx, actions, _ := tasklessAnnotationRunCtxWithWriter(workspaceID, tasks)
	return runCtx, actions
}

func tasklessAnnotationRunCtxWithWriter(
	workspaceID string, tasks *annotationTaskCreator,
) (RunContext, *Actions, *recordingCommentWriter) {
	runCtx := RunContext{
		AgentID:     "agent-1",
		WorkspaceID: workspaceID,
		TaskID:      "",
		RunID:       "run-1",
		Capabilities: Capabilities{
			CanPostComments: true,
		},
	}
	writer := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: writer, Tasks: tasks})
	return runCtx, actions, writer
}

func TestPostComment_TasklessRunAnnotatesTaskInWorkspace(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{"task-x": "ws-1"}}
	runCtx, actions := tasklessAnnotationRunCtx("ws-1", tasks)

	if err := actions.PostComment(context.Background(), runCtx, "task-x", "blocker found"); err != nil {
		t.Fatalf("PostComment: %v", err)
	}
}

func TestPostComment_TasklessRunRefusesCrossWorkspaceTarget(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{"task-x": "ws-2"}}
	runCtx, actions, writer := tasklessAnnotationRunCtxWithWriter("ws-1", tasks)

	err := actions.PostComment(context.Background(), runCtx, "task-x", "blocker found")
	if !errors.Is(err, ErrTaskOutOfScope) {
		t.Fatalf("error = %v, want ErrTaskOutOfScope", err)
	}
	if len(writer.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", writer.comments)
	}
}

func TestPostComment_TasklessRunRefusesNonexistentTargetWithSameSentinelAsCrossWorkspace(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{}}
	runCtx, actions, writer := tasklessAnnotationRunCtxWithWriter("ws-1", tasks)

	err := actions.PostComment(context.Background(), runCtx, "no-such-task", "blocker found")
	if !errors.Is(err, ErrTaskOutOfScope) {
		t.Fatalf("error = %v, want ErrTaskOutOfScope (anti-oracle: same sentinel as cross-workspace)", err)
	}
	if len(writer.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", writer.comments)
	}
}

func TestPostComment_TasklessRunFailedLookupReturnsErrorNotRefusal(t *testing.T) {
	lookupErr := errors.New("db unavailable")
	tasks := &annotationTaskCreator{lookupErr: lookupErr}
	runCtx, actions := tasklessAnnotationRunCtx("ws-1", tasks)

	err := actions.PostComment(context.Background(), runCtx, "task-x", "blocker found")
	if !errors.Is(err, lookupErr) {
		t.Fatalf("error = %v, want the raw lookup error surfaced (not a 403 refusal)", err)
	}
	if errors.Is(err, shared.ErrForbidden) {
		t.Fatalf("a failed lookup must not be reported as a forbidden refusal: %v", err)
	}
}

func TestPostComment_ProjectChatSurfacesWorkspaceLookupFailure(t *testing.T) {
	failure := errors.New("db unavailable")
	run, actions := tasklessAnnotationRunCtx("ws", &annotationTaskCreator{lookupErr: failure})
	run.TaskID = "chat"
	run.Capabilities = run.Capabilities.WithTaskScope("assigned")
	run.Capabilities.ChatProjectID = "project"
	if err := actions.PostComment(t.Context(), run, "assigned", "update"); !errors.Is(err, failure) {
		t.Fatalf("got %v, want workspace lookup failure", err)
	}
}

func TestPostComment_TasklessRunEmptyWorkspaceClaimRefusesBeforeResolvingTarget(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{"task-x": ""}}
	runCtx, actions, writer := tasklessAnnotationRunCtxWithWriter("", tasks)

	err := actions.PostComment(context.Background(), runCtx, "task-x", "blocker found")
	if !errors.Is(err, ErrWorkspaceOutOfScope) {
		t.Fatalf("error = %v, want ErrWorkspaceOutOfScope", err)
	}
	if len(tasks.lookups) != 0 {
		t.Fatalf("target should not be resolved when the run's own workspace claim is empty: %v", tasks.lookups)
	}
	if len(writer.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", writer.comments)
	}
}

func TestPostComment_TaskBoundRunUnaffectedByEmptyWorkspaceClaim(t *testing.T) {
	// A task-bound run's annotation predicate never reads runCtx.WorkspaceID,
	// so an empty claim (which would refuse a taskless run) has no effect.
	comments := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: comments})
	runCtx := RunContext{
		AgentID:      "agent-1",
		WorkspaceID:  "",
		TaskID:       "task-1",
		RunID:        "run-1",
		Capabilities: Capabilities{CanPostComments: true},
	}

	if err := actions.PostComment(context.Background(), runCtx, "task-1", "status update"); err != nil {
		t.Fatalf("PostComment: %v", err)
	}
	if len(comments.comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments.comments))
	}
}

func TestPostComment_TaskBoundRunRefusesAnyOtherTarget(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{"task-2": "ws-1"}}
	comments := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: comments, Tasks: tasks})
	runCtx := RunContext{
		AgentID:      "agent-1",
		WorkspaceID:  "ws-1",
		TaskID:       "task-1",
		RunID:        "run-1",
		Capabilities: Capabilities{CanPostComments: true},
	}

	err := actions.PostComment(context.Background(), runCtx, "task-2", "hello")
	if !errors.Is(err, ErrTaskOutOfScope) {
		t.Fatalf("error = %v, want ErrTaskOutOfScope", err)
	}
	if len(tasks.lookups) != 0 {
		t.Fatalf("task-bound annotation must not consult workspace lookups: %v", tasks.lookups)
	}
	if len(comments.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", comments.comments)
	}
}

func TestPostComment_EmptyBodyRefusedBeforeBranch(t *testing.T) {
	tasks := &annotationTaskCreator{}
	comments := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: comments, Tasks: tasks})
	runCtx := RunContext{
		AgentID:      "agent-1",
		WorkspaceID:  "ws-1",
		RunID:        "run-1",
		Capabilities: Capabilities{CanPostComments: true},
	}

	err := actions.PostComment(context.Background(), runCtx, "task-x", "   ")
	if !errors.Is(err, ErrCommentBodyRequired) {
		t.Fatalf("error = %v, want ErrCommentBodyRequired", err)
	}
	if len(tasks.lookups) != 0 {
		t.Fatalf("body validation must precede target resolution: %v", tasks.lookups)
	}
	if len(comments.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", comments.comments)
	}
}

func TestPostComment_NoTargetAndNoBoundTaskRefuses(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{}}
	runCtx, actions, writer := tasklessAnnotationRunCtxWithWriter("ws-1", tasks)

	err := actions.PostComment(context.Background(), runCtx, "", "blocker found")
	if !errors.Is(err, ErrTaskOutOfScope) {
		t.Fatalf("error = %v, want ErrTaskOutOfScope", err)
	}
	if len(writer.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", writer.comments)
	}
}

func TestPostComment_TaskBoundRunPaddedTargetMatchingOwnTaskSucceeds(t *testing.T) {
	comments := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: comments})
	runCtx := RunContext{
		AgentID:      "agent-1",
		WorkspaceID:  "ws-1",
		TaskID:       "task-1",
		RunID:        "run-1",
		Capabilities: Capabilities{CanPostComments: true},
	}

	if err := actions.PostComment(context.Background(), runCtx, "  task-1  ", "status update"); err != nil {
		t.Fatalf("PostComment: %v", err)
	}
	if len(comments.comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments.comments))
	}
	if comments.comments[0].TaskID != "task-1" {
		t.Fatalf("TaskID = %q, want trimmed task-1", comments.comments[0].TaskID)
	}
}

func TestPostComment_WildcardBoundRunRefusesSelfMatchTarget(t *testing.T) {
	// A run whose payload injected task_id="*" stays task-bound with
	// RunContext.TaskID == WildcardTaskScope (context_builder.go#build). An
	// omitted request task_id defaults to runCtx.TaskID (handler.go), so
	// the resolved target here is the sentinel itself — the self-match must
	// still refuse rather than treat "*" as an ordinary bound task id.
	tasks := &annotationTaskCreator{}
	comments := &recordingCommentWriter{}
	actions := NewActions(ActionDependencies{Comments: comments, Tasks: tasks})
	runCtx := RunContext{
		AgentID:      "agent-1",
		WorkspaceID:  "ws-1",
		TaskID:       WildcardTaskScope,
		RunID:        "run-1",
		Capabilities: Capabilities{CanPostComments: true},
	}

	err := actions.PostComment(context.Background(), runCtx, WildcardTaskScope, "hello")
	if !errors.Is(err, ErrTaskOutOfScope) {
		t.Fatalf("error = %v, want ErrTaskOutOfScope — a wildcard-bound run must never self-match", err)
	}
	if len(comments.comments) != 0 {
		t.Fatalf("expected no comment recorded on refusal, got %v", comments.comments)
	}
}

func TestPostComment_AnnotationIsNotIdempotent(t *testing.T) {
	tasks := &annotationTaskCreator{workspaces: map[string]string{"task-x": "ws-1"}}
	runCtx, actions, writer := tasklessAnnotationRunCtxWithWriter("ws-1", tasks)

	for i := 0; i < 2; i++ {
		if err := actions.PostComment(context.Background(), runCtx, "task-x", "same body"); err != nil {
			t.Fatalf("PostComment call %d: %v", i, err)
		}
	}
	if len(writer.comments) != 2 {
		t.Fatalf("expected 2 recorded comments (no dedup), got %d", len(writer.comments))
	}
}
