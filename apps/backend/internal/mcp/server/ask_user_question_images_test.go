package mcp

import (
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/clarification/protocol"
	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestQuestionImagesSchemaAndValidation(t *testing.T) {
	s := newTaskModeServer(t, &testBackend{}, "task-current")
	schema, err := json.Marshal(s.mcpServer.ListTools()["ask_user_question_kandev"].Tool.InputSchema)
	require.NoError(t, err)
	require.Contains(t, string(schema), `"images"`)
	require.NotContains(t, buildQuestionSchemaItem()[propsKey], "images")
	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{{"prompt": "Approve?", "options": []map[string]interface{}{{"label": "Yes", "description": "Approve"}, {"label": "No", "description": "Reject"}}, "images": []map[string]interface{}{{"id": "a", "path": "../a.png", "alt": "A"}}}},
	})
	require.True(t, result.IsError)
}

func TestChoiceImagesSchemaAndValidation(t *testing.T) {
	optionProps := func(schema map[string]any) map[string]any {
		return schema[propsKey].(map[string]any)[optionsArg].(map[string]any)["items"].(map[string]any)[propsKey].(map[string]any)
	}
	require.Contains(t, optionProps(buildOperatorQuestionSchemaItem()), "images")
	require.NotContains(t, optionProps(buildQuestionSchemaItem()), "images")
	require.Error(t, validateQuestionImagePayloads([]map[string]any{{"options": []map[string]any{{"images": []map[string]any{{"id": "a", "path": "../a.png", "alt": "A"}}}}}}))
}

func TestChoiceImagesParentFieldsRejected(t *testing.T) {
	for _, images := range []any{[]any{}, []any{map[string]any{"id": "a", "path": "a.png", "alt": "A"}}} {
		backend := &testBackend{response: map[string]interface{}{}}
		profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityParentQuestion}, nil)
		s := NewWithProfile(backend, "child-session", "child-task", 10005, newTestLogger(t), "", false, profile)
		result := callTool(t, s, "ask_parent_question_kandev", map[string]any{"questions": []map[string]any{{"prompt": "Choose", "options": []map[string]any{{"label": "A", "description": "First", "images": images}, {"label": "B", "description": "Second"}}}}})
		require.True(t, result.IsError)
		require.Nil(t, backend.lastPayload)
	}
}

// @covers AC-TASKS-QUESTION-IMAGE-REVIEW-006.4
func TestQuestionImagesSchemaStatesBundleLimit(t *testing.T) {
	s := newTaskModeServer(t, &testBackend{}, "task-current")
	schema := s.mcpServer.ListTools()["ask_user_question_kandev"].Tool.InputSchema
	questions := schema.Properties[questionsArg].(map[string]any)
	description := questions[descriptionArg].(string)
	require.Contains(t, description, "16 distinct IDs per bundle")
	require.Contains(t, description, "4 references per question")
	require.Equal(t, protocol.MaxQuestionImageReferences, buildQuestionImageSchema(protocol.MaxQuestionImageReferences)["maxItems"])
}

// @covers AC-TASKS-QUESTION-IMAGE-REVIEW-009.1
func TestQuestionImagesSchemaOffersLabels(t *testing.T) {
	items := buildQuestionImageSchema(1)["items"].(map[string]any)
	label, ok := items[propsKey].(map[string]any)["label"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, protocol.ImageLabelPattern, label["pattern"])
	require.Contains(t, questionImageSchemaDescription(), "labels such as before or after")
}

// @covers AC-TASKS-QUESTION-IMAGES-004.5
func TestQuestionImagesSchemaExplainsRepositoryScopes(t *testing.T) {
	s := newTaskModeServer(t, &testBackend{}, "task-current")
	schema := s.mcpServer.ListTools()["ask_user_question_kandev"].Tool.InputSchema
	questions := schema.Properties[questionsArg].(map[string]any)
	description := questions[descriptionArg].(string)
	require.Contains(t, description, "Omit repo for paths relative to the source session workspace root")
	require.Contains(t, description, "set repo to its workspace-relative path. Resolve path inside that repository")
	require.Contains(t, description, "when the workspace is a repository and no child has that name")
}
