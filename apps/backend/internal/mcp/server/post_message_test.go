package mcp

import (
	"context"
	"errors"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
)

const legacyQuestionPlacement = "outside this call, before it"

type fakePostedMessagePublisher struct {
	notDurable bool
	content    string
	calls      int
	settles    int
	id         string
	err        error
}

func (f *fakePostedMessagePublisher) SettlePostedMessages(context.Context) { f.settles++ }

func (f *fakePostedMessagePublisher) PostedMessagesAvailable() bool { return !f.notDurable }

func (f *fakePostedMessagePublisher) PublishPostedMessage(_ context.Context, content string) (string, error) {
	f.calls++
	f.content = content
	return f.id, f.err
}

func newPostMessageServer(t *testing.T, publisher PostedMessagePublisher, capabilities ...mcpprofile.Capability) *Server {
	t.Helper()
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, capabilities, nil)
	return NewWithProfile(&testBackend{}, "session", "task", 10005, newTestLogger(t), "", false, profile,
		WithPostedMessagePublisher(publisher))
}

func questionToolText(t *testing.T, s *Server) string {
	t.Helper()
	tool, ok := s.mcpServer.ListTools()["ask_user_question_kandev"]
	require.True(t, ok)
	text := tool.Tool.Description
	for _, name := range []string{"context", contextParagraphsArg} {
		property, ok := toolInputProperties(t, s, "ask_user_question_kandev")[name].(map[string]interface{})
		require.True(t, ok)
		text += "\n" + property["description"].(string)
	}
	return text
}

func TestPostMessageToolRequiresCapabilityQuestionToolAndPublisher(t *testing.T) {
	publisher := &fakePostedMessagePublisher{}
	enabled := newPostMessageServer(t, publisher, mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage)
	tool, ok := enabled.mcpServer.ListTools()[postMessageToolName]
	require.True(t, ok, "Claude question sessions must register post_message_kandev")
	assert.Contains(t, tool.Tool.Description, "verbatim")
	assert.Contains(t, tool.Tool.Description, "wait for this call's result, then call ask_user_question_kandev next")
	assert.Contains(t, tool.Tool.Description, "routine progress")
	question := questionToolText(t, enabled)
	assert.Contains(t, question, postMessageToolName)
	assert.NotContains(t, question, legacyQuestionPlacement)

	disabled := map[string]*Server{
		"no post capability":   newPostMessageServer(t, publisher, mcpprofile.CapabilityUserQuestion),
		"no question tool":     newPostMessageServer(t, publisher, mcpprofile.CapabilityPostMessage),
		"no runtime publisher": newPostMessageServer(t, nil, mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage),
		"non-durable runtime": newPostMessageServer(t, &fakePostedMessagePublisher{notDurable: true},
			mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage),
	}
	for name, s := range disabled {
		t.Run(name, func(t *testing.T) {
			assert.NotContains(t, s.mcpServer.ListTools(), postMessageToolName)
			if _, hasQuestion := s.mcpServer.ListTools()["ask_user_question_kandev"]; hasQuestion {
				question := questionToolText(t, s)
				assert.NotContains(t, question, postMessageToolName)
				assert.Contains(t, question, legacyQuestionPlacement)
			}
		})
	}
}

func TestPostMessageToolPublishesContentVerbatim(t *testing.T) {
	publisher := &fakePostedMessagePublisher{id: "post-1"}
	s := newPostMessageServer(t, publisher, mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage)
	content := "  ## Options\n\n1. **Pin**  \n"

	result := callTool(t, s, postMessageToolName, map[string]interface{}{"content": content})
	require.False(t, result.IsError)
	assert.Equal(t, 1, publisher.calls)
	assert.Equal(t, content, publisher.content)
	assert.Equal(t, map[string]any{"message_id": "post-1"}, result.StructuredContent)
}

func TestPostMessageToolReturnsPublisherErrors(t *testing.T) {
	publisher := &fakePostedMessagePublisher{err: errors.New("content must contain non-whitespace text")}
	s := newPostMessageServer(t, publisher, mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage)

	result := callTool(t, s, postMessageToolName, map[string]interface{}{"content": "   "})
	require.True(t, result.IsError)
	text, ok := result.Content[0].(mcplib.TextContent)
	require.True(t, ok)
	assert.Contains(t, text.Text, "non-whitespace")
}

type settleOrderBackend struct {
	testBackend
	publisher    *fakePostedMessagePublisher
	settlesAtAsk int
}

func (b *settleOrderBackend) RequestPayload(ctx context.Context, action string, payload, result interface{}) error {
	b.settlesAtAsk = b.publisher.settles
	return b.testBackend.RequestPayload(ctx, action, payload, result)
}

func TestAskUserQuestionSettlesPostedMessagesFirst(t *testing.T) {
	publisher := &fakePostedMessagePublisher{}
	backend := &settleOrderBackend{publisher: publisher}
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask,
		[]mcpprofile.Capability{mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage}, nil)
	s := NewWithProfile(backend, "session", "task", 10005, newTestLogger(t), "", false, profile,
		WithPostedMessagePublisher(publisher))

	callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []interface{}{map[string]interface{}{
			"prompt":  "Pick one",
			"options": []interface{}{map[string]interface{}{"label": "A", "description": "a"}, map[string]interface{}{"label": "B", "description": "b"}},
		}},
	})
	assert.Equal(t, 1, backend.settlesAtAsk, "posted explanations must commit before the question is created")
}

func TestPostMessageToolRejectsUnknownArguments(t *testing.T) {
	publisher := &fakePostedMessagePublisher{id: "post-1"}
	s := newPostMessageServer(t, publisher, mcpprofile.CapabilityUserQuestion, mcpprofile.CapabilityPostMessage)
	schema := s.mcpServer.ListTools()[postMessageToolName].Tool.InputSchema
	assert.Equal(t, false, schema.AdditionalProperties)

	result := callTool(t, s, postMessageToolName, map[string]interface{}{"content": "text", "session_id": "other"})
	require.True(t, result.IsError)
	assert.Equal(t, 0, publisher.calls)
}
