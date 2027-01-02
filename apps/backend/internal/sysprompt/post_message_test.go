package sysprompt

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const legacyPreQuestionPlacement = "outside this call, before it"

func TestFormatKandevContext_PostMessageGuidanceOnlyWhenOffered(t *testing.T) {
	claude := FormatKandevContextWithOptions("task-abc", "session-xyz", KandevContextOptions{
		IncludeUserQuestionTool: true,
		IncludePostMessageTool:  true,
	})
	for _, expected := range []string{
		"- post_message_kandev(content): Post Markdown",
		"verbatim",
		"may be summarized away",
		"post anything longer first, wait for its result, then ask with no prose between",
		"routine progress",
		"Hard user-input barrier",
		"A new user message ends the wait.",
		"each question and its options self-contained",
	} {
		assert.Contains(t, claude, expected)
	}
	assert.NotContains(t, claude, legacyPreQuestionPlacement)
	assertPostListedBeforeQuestion(t, claude)

	other := FormatKandevContextWithOptions("task-abc", "session-xyz", KandevContextOptions{
		IncludeUserQuestionTool: true,
	})
	assert.NotContains(t, other, "post_message_kandev")
	assert.Contains(t, other, legacyPreQuestionPlacement)

	parent := FormatKandevContextWithOptions("task-abc", "session-xyz", KandevContextOptions{
		Autopilot:                 true,
		IncludeParentQuestionTool: true,
		IncludePostMessageTool:    true,
	})
	assert.NotContains(t, parent, "post_message_kandev", "autopilot children never receive the operator tools")
}

func TestFormatOfficeContext_ListsPostMessageOnlyWhenOffered(t *testing.T) {
	offered := FormatOfficeContextWithPackages("task", "session", OfficeContextOptions{IncludePostMessageTool: true})
	assert.Contains(t, offered, "- post_message_kandev:")
	assert.Contains(t, offered, "wait for its result, then call ask_user_question_kandev with no prose in between")
	assert.Contains(t, offered, "- ask_user_question_kandev:")
	assertPostListedBeforeQuestion(t, offered)

	other := FormatOfficeContextWithPackages("task", "session", OfficeContextOptions{})
	assert.NotContains(t, other, "post_message_kandev")
	assert.Contains(t, other, "- ask_user_question_kandev:")
}

func TestPostMessageGuidanceFitsTheOrdinaryPromptBudget(t *testing.T) {
	assert.LessOrEqual(t, len(postMessageQuestionSection), len(userQuestionSection))
	ordinary := FormatKandevContext("task", "session", false)
	claude := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeCoordinatorTaskControls: true,
		IncludePostMessageTool:         true,
	})
	assert.Contains(t, claude, "- post_message_kandev(content):")
	assert.LessOrEqual(t, len(claude), len(ordinary))
}

func assertPostListedBeforeQuestion(t *testing.T, prompt string) {
	t.Helper()
	post := strings.Index(prompt, "- post_message_kandev")
	question := strings.Index(prompt, "- ask_user_question_kandev:")
	assert.True(t, post >= 0 && question > post, "post_message_kandev must be listed before ask_user_question_kandev")
}
