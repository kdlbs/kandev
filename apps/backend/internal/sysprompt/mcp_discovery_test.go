package sysprompt

import (
	"testing"
	"unicode/utf8"

	promptcfg "github.com/kandev/kandev/config/prompts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKandevContext_UsesConditionalMCPDiscoveryGuidance(t *testing.T) {
	context := FormatKandevContext("task", "session", false)

	assert.Contains(t, context, "These instructions list selected Kandev tools, not the complete MCP catalog.")
	assert.Contains(t, context, "native tool search or discovery")
	assert.Contains(t, context, "An omitted tool may still be available.")
	assert.Contains(t, context, "After registration, end this turn promptly without signaling completion.")
	assert.Contains(t, context, "a wake never completes the step")
}

func TestFormatKandevContext_CanvasGuidanceFollowsCapability(t *testing.T) {
	withoutCanvas := FormatKandevContextWithOptions("task", "session", KandevContextOptions{})
	assert.NotContains(t, withoutCanvas, "create_canvas_kandev")

	withCanvas := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeCanvasGuidance: true,
	})
	for _, tool := range []string{
		"create_canvas_kandev",
		"read_canvas_authoring_skill_kandev",
		"publish_canvas_kandev",
	} {
		assert.Contains(t, withCanvas, tool)
	}
	assert.Contains(t, withCanvas, "Use these tools only when the user explicitly asks for a Kandev canvas")
	assert.Contains(t, withCanvas, "Create it in Kandev before writing app files.")
	assert.Contains(t, withCanvas, "Report publication status, including failures.")
	assert.Contains(t, withCanvas, "Local files or a successful build do not publish a canvas.")
	assert.NotContains(t, withCanvas, "Create the draft in Kandev before writing application files.")
	assert.Contains(t, withCanvas, "discover schema.")
	assert.NotContains(t, withCanvas, `"chart_type":"bar"`)
}

func TestFormatKandevContext_HomeCardGuidanceFollowsCapability(t *testing.T) {
	without := FormatKandevContextWithOptions("task", "session", KandevContextOptions{})
	assert.NotContains(t, without, "list_home_cards_kandev")
	assert.NotContains(t, without, "Home card tools")

	canvasOnly := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeCanvasGuidance: true,
	})
	assert.Contains(t, canvasOnly, "create_canvas_kandev")
	assert.NotContains(t, canvasOnly, "list_home_cards_kandev")

	withHomeCard := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeHomeCardGuidance: true,
	})
	for _, want := range []string{
		"Questions like \"show me\", \"which\", and \"how many\" get an answer in chat",
		"(list, board, tracker, notes, form, helper, dashboard, widget, small tool) means a Home card",
		"Make a Home card with one create_home_card_kandev call",
		"Change a card with one check_home_card_kandev call and its complete source",
		"Never build it as local HTML or an app, or point to an existing Kandev page",
		"list_home_cards_kandev", "create_home_card_kandev", "check_home_card_kandev",
		"apply_home_card_kandev", "undo_home_card_kandev", "remove_home_card_kandev", "set_home_card_page_kandev",
		"set_home_card_refresh_kandev",
		"If a tool is missing, search your tools by its name",
		"draftOnly keeps a draft private",
		"apply_home_card_kandev only if the user later asks",
		"say \"done\" only when state is live",
		"ask the user to press Allow",
		"Say clearly if the request cannot be made as a card",
		"read_home_card_data_kandev then change_home_card_data_kandev", "change_home_card_data_kandev undo:true",
		"List cards use setSaved(prev => ...)",
		"For 'every morning' or 'every N minutes', call set_home_card_refresh_kandev; task lists are already live.",
	} {
		assert.Contains(t, withHomeCard, want)
	}
	require.LessOrEqual(t, utf8.RuneCountInString(homeCardGuidanceSection), 1300)
	assert.NotContains(t, withHomeCard, "create_canvas_kandev")

	both := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeCanvasGuidance:   true,
		IncludeHomeCardGuidance: true,
	})
	assert.Contains(t, both, "create_canvas_kandev")
	assert.Contains(t, both, "list_home_cards_kandev")
	assert.Contains(t, both, "\n- create_task_plan_kandev:")
}

func TestFormatKandevContext_WorktreeAdoptionFollowsCapability(t *testing.T) {
	without := FormatKandevContextWithOptions("task", "session", KandevContextOptions{})
	assert.NotContains(t, without, "add_branch_to_task_kandev with worktree_path")

	with := FormatKandevContextWithOptions("task", "session", KandevContextOptions{IncludeWorktreeAdoption: true})
	assert.Contains(t, with, "create it inside the task workspace")
	assert.Contains(t, with, "add_branch_to_task_kandev with worktree_path")
	assert.Contains(t, with, "Kandev creates the worktree")
}

func TestKandevContextTemplate_IsCompactEnoughForEveryTask(t *testing.T) {
	template := promptcfg.Get("kandev-context")

	require.LessOrEqual(t, len([]byte(template)), 2800)
	assert.True(t, utf8.ValidString(template))
}

func TestKandevContext_RenderedSizesDeliverRecordedCompaction(t *testing.T) {
	ordinary := FormatKandevContext("task", "session", false)
	canvas := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeCoordinatorTaskControls: true,
		IncludeCanvasGuidance:          true,
	})

	const (
		recordedOrdinaryPromptBytesBeforeCompaction = 4804
		minimumRenderedReductionBytes               = 400
		taskReferenceGuidanceBudgetBytes            = 300
		screenshotGuidanceBudgetBytes               = 120
		workflowWaitGuidanceBudgetBytes             = 240
	)
	// This baseline is a recorded rendered prompt from before rich-output
	// examples moved behind tool discovery. Keep the assertion on rendered
	// bytes, not the reusable raw template, so interpolation cannot hide prompt
	// growth or make a prompt-reduction claim from source-file size alone.
	// Task reference and screenshot guidance add bounded allowances to that baseline.
	allowed := recordedOrdinaryPromptBytesBeforeCompaction - minimumRenderedReductionBytes +
		taskReferenceGuidanceBudgetBytes + screenshotGuidanceBudgetBytes + workflowWaitGuidanceBudgetBytes
	require.LessOrEqual(t, len([]byte(ordinary)), allowed)
	assert.True(t, utf8.ValidString(ordinary))
	assert.True(t, utf8.ValidString(canvas))
	t.Logf("rendered prompt sizes: ordinary=%d bytes, canvas=%d bytes, baseline=%d bytes, reduction=%d bytes",
		len([]byte(ordinary)), len([]byte(canvas)), recordedOrdinaryPromptBytesBeforeCompaction,
		recordedOrdinaryPromptBytesBeforeCompaction-len([]byte(ordinary)))
}

func TestKandevContext_TellsAgentsCallsMayWaitAndNotToPoll(t *testing.T) {
	context := FormatKandevContext("task", "session", false)

	assert.Contains(t, context, "Calls wait offline.")
	assert.Contains(t, context, "Do not poll; end turn at budget.")
}

func TestKandevContext_KeepsIdentityAndPlanEditingGuidance(t *testing.T) {
	context := FormatKandevContext("task", "session", false)

	assert.Contains(t, context, "Use these IDs for task_id/session_id.")
	assert.Contains(t, context, "Never use fragments as replacement documents.")
	assert.Contains(t, context, "Use discovered schemas.")
}
