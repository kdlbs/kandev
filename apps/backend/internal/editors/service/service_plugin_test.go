package service

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	editormodels "github.com/kdlbs/kandev/apps/backend/internal/editors/models"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type pluginEditorTaskRepository struct {
	openEditorTaskRepository
	running *taskmodels.ExecutorRunning
}

func (r *pluginEditorTaskRepository) GetExecutorRunningBySessionID(_ context.Context, _ string) (*taskmodels.ExecutorRunning, error) {
	return r.running, nil
}

func TestOpenEditor_InternalVscodePluginExecutorRequiresCapability(t *testing.T) {
	const editorID = "embedded-vscode"
	for name, tc := range map[string]struct {
		editorCap bool
		wantErr   error
	}{
		"declared":   {editorCap: true},
		"undeclared": {editorCap: false, wantErr: ErrEditorUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			svc := NewService(
				&openEditorRepository{editor: &editormodels.Editor{ID: editorID, Kind: editorKindInternalVscode, Enabled: true}},
				&pluginEditorTaskRepository{
					openEditorTaskRepository: openEditorTaskRepository{
						session:  &taskmodels.TaskSession{ID: "session-1", ExecutorID: "executor-1"},
						executor: &taskmodels.Executor{ID: "executor-1", Type: taskmodels.ExecutorTypePluginRemote},
					},
					running: &taskmodels.ExecutorRunning{
						Runtime: agentruntime.RuntimePluginRemote,
						Metadata: map[string]interface{}{"plugin_executor": map[string]any{
							"phase":        "ready",
							"capabilities": map[string]any{"embedded_editor": tc.editorCap},
						}},
					},
				},
				&openEditorUserSettings{defaultEditorID: editorID},
			)
			url, err := svc.OpenEditor(context.Background(), OpenEditorInput{SessionID: "session-1", EditorID: editorID})
			if err != tc.wantErr {
				t.Fatalf("OpenEditor() error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && url != "internal://vscode" {
				t.Fatalf("OpenEditor() URL = %q, want internal://vscode", url)
			}
		})
	}
}

func TestOpenEditor_InternalVscodePluginExecutorWithoutRunningRecordFailsClosed(t *testing.T) {
	const editorID = "embedded-vscode"
	svc := NewService(
		&openEditorRepository{editor: &editormodels.Editor{ID: editorID, Kind: editorKindInternalVscode, Enabled: true}},
		&openEditorTaskRepository{
			session:  &taskmodels.TaskSession{ID: "session-1", ExecutorID: "executor-1"},
			executor: &taskmodels.Executor{ID: "executor-1", Type: taskmodels.ExecutorTypePluginRemote},
		},
		&openEditorUserSettings{defaultEditorID: editorID},
	)
	if _, err := svc.OpenEditor(context.Background(), OpenEditorInput{SessionID: "session-1", EditorID: editorID}); err != ErrEditorUnavailable {
		t.Fatalf("OpenEditor() error = %v, want ErrEditorUnavailable", err)
	}
}
