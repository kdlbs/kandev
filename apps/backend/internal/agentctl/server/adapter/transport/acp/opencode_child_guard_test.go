package acp

import (
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func openCodeToolEvents(events []AgentEvent) []AgentEvent {
	var tools []AgentEvent
	for _, event := range events {
		if event.ToolCallID != "" {
			tools = append(tools, event)
		}
	}
	return tools
}

func openCodeChildMetaJSON(childID, parentID string, depth int, title string) string {
	return fmt.Sprintf(
		`{"opencode/child-session":{"id":%q,"parentID":%q,"depth":%d,"title":%q}}`,
		childID, parentID, depth, title,
	)
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildRejectsUnrelatedResultFrames(t *testing.T) {
	receipt := "The subagent is working in the background (sessionID: ses_review). " +
		`You will receive a <background-result kind="subagent"> message when it goes idle.`
	cases := []struct {
		name   string
		callID string
		update string
	}{
		{
			name:   "metadata without running status",
			callID: "ordinary-metadata",
			update: `{"sessionUpdate":"tool_call_update","toolCallId":"ordinary-metadata","status":"completed","rawOutput":{"metadata":{"sessionID":"ses_review"}}}`,
		},
		{
			name:   "running metadata without subagent identity",
			callID: "ordinary-running-metadata",
			update: `{"sessionUpdate":"tool_call_update","toolCallId":"ordinary-running-metadata","status":"completed","rawOutput":{"metadata":{"sessionID":"ses_review","status":"running"}}}`,
		},
		{
			name:   "receipt text without subagent identity",
			callID: "ordinary-receipt",
			update: fmt.Sprintf(
				`{"sessionUpdate":"tool_call_update","toolCallId":"ordinary-receipt","status":"completed","content":[{"type":"content","content":{"type":"text","text":%q}}],"rawOutput":{"metadata":{"sessionID":"ses_review","status":"running"}}}`,
				receipt,
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			peer.sendUpdate("root", fmt.Sprintf(
				`{"sessionUpdate":"tool_call","toolCallId":%q,"title":"inspect","kind":"other","status":"pending","rawInput":{}}`,
				tc.callID,
			))
			peer.sendUpdate("root", tc.update)
			events := peer.barrier(t)
			require.Empty(t, openCodeCardEvents(events))
			require.Empty(t, openCodeJobObservations(events))

			tools := openCodeToolEvents(events)
			require.Len(t, tools, 2)
			require.Equal(t, tc.callID, tools[0].ToolCallID)
			require.Equal(t, openCodeChildToolStatusPending, tools[0].ToolStatus)
			require.Equal(t, tc.callID, tools[1].ToolCallID)
			require.Equal(t, toolStatusComplete, tools[1].ToolStatus,
				"ordinary tool completion must stay on the normal path")

			a.mu.RLock()
			tracker := a.openCodeChildren
			a.mu.RUnlock()
			if tracker != nil {
				require.Empty(t, tracker.children)
				require.Empty(t, tracker.launches)
			}
		})
	}

	t.Run("tracked launch requires valid child evidence", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-evidence", "explore", "Inspect", "Check"))
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"call-evidence","status":"completed","rawOutput":{"metadata":{"sessionID":"ses_no_status"}}}`)
		events := peer.barrier(t)
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		launch := a.openCodeChildren.launches[openCodeLaunchKey{toolCallID: "call-evidence"}]
		a.mu.RUnlock()
		require.NotNil(t, launch)
		require.False(t, launch.resolved)
	})
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildRejectsInvalidUpdateBeforeActivation(t *testing.T) {
	t.Run("invalid first frames then valid delivery", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		invalidMeta := openCodeChildUpdate("root", "root", "ses_review", 1, "Inspect",
			openCodeChildToolCallJSON(
				"different", "root", 1, "Inspect", "different:read", "Read", "read", "{}",
			))
		invalidCallID := openCodeChildUpdate("root", "root", "ses_review", 1, "Inspect",
			openCodeChildToolCallJSON(
				"ses_review", "root", 1, "Inspect", "other:read", "Read", "read", "{}",
			))
		peer.sendChild(invalidMeta)
		peer.sendChild(invalidCallID)
		events := peer.barrier(t)
		require.Empty(t, openCodeToolEvents(events))
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		tracker := a.openCodeChildren
		a.mu.RUnlock()
		if tracker != nil {
			require.Empty(t, tracker.children)
			require.Empty(t, tracker.launches)
			require.Empty(t, tracker.pending)
		}

		valid := openCodeChildUpdate("root", "root", "ses_review", 1, "Inspect",
			openCodeChildToolCallJSON(
				"ses_review", "root", 1, "Inspect", "ses_review:read", "Read", "read", "{}",
			))
		peer.sendChild(valid)
		events = peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 1)
		require.Equal(t, "ses_review", cards[0].ToolCallID)
		require.Equal(t, openCodeChildToolStatusRunning, cards[0].ToolStatus)
		require.Len(t, openCodeJobObservations(events), 1)
		var readTool *AgentEvent
		for i := range events {
			if events[i].ToolCallID == "ses_review:read" {
				readTool = &events[i]
			}
		}
		require.NotNil(t, readTool)
		require.Equal(t, "ses_review", readTool.ParentToolCallID)
	})

	t.Run("invalid result cannot resolve pending nested launch", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-parent", 1, "Parent", "running"))
		events := peer.barrier(t)
		parentCards := openCodeCardEvents(events)
		require.Len(t, parentCards, 1)
		parentCardID := parentCards[0].ToolCallID

		const nestedCallID = "child-parent:nested-call"
		nestedLaunch := fmt.Sprintf(
			`{"sessionUpdate":"tool_call","toolCallId":%q,"name":"subagent","kind":"think","title":"Parent: subagent","status":"pending","rawInput":{"agent":"reviewer","description":"Nested","prompt":"Check"},"_meta":%s}`,
			nestedCallID,
			openCodeChildMetaJSON("child-parent", "root", 1, "Parent"),
		)
		peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", nestedLaunch))
		invalidResult := fmt.Sprintf(
			`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"completed","rawOutput":{"metadata":{"sessionID":"child-nested","status":"running"}},"_meta":%s}`,
			nestedCallID,
			openCodeChildMetaJSON("different", "root", 1, "Parent"),
		)
		peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", invalidResult))
		events = peer.barrier(t)
		require.Empty(t, openCodeToolEvents(events))
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		launch := a.openCodeChildren.launches[openCodeLaunchKey{
			parentChildID: "child-parent", toolCallID: nestedCallID,
		}]
		a.mu.RUnlock()
		require.NotNil(t, launch)
		require.False(t, launch.resolved)

		validResult := fmt.Sprintf(
			`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"completed","rawOutput":{"metadata":{"sessionID":"child-nested","status":"running"}},"_meta":%s}`,
			nestedCallID,
			openCodeChildMetaJSON("child-parent", "root", 1, "Parent"),
		)
		peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", validResult))
		events = peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 1)
		require.Equal(t, nestedCallID, cards[0].ToolCallID)
		require.Equal(t, parentCardID, cards[0].ParentToolCallID)
		require.Equal(t, "child-nested", cards[0].NormalizedPayload.SubagentTask().ChildSessionID)
		require.Len(t, openCodeJobObservations(events), 1)
	})
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildFollowUpFailureAndReplay(t *testing.T) {
	t.Run("failed follow-up clears pending state and ignores stale running", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-explore", "explore", "Explore", "First"))
		peer.sendUpdate("root", openCodeLaunchResult("call-explore", "child-a", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		events := peer.barrier(t)
		firstJobs := openCodeJobObservations(events)
		require.NotEmpty(t, firstJobs)
		firstWorkID := firstJobs[0].WorkID

		peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"call-follow","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Continue","prompt":"Second","sessionID":"child-a"}}`)
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"call-follow","status":"failed","rawOutput":{"error":"denied"}}`)
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		events = peer.barrier(t)

		cards := openCodeCardEvents(events)
		require.Len(t, cards, 1)
		require.Equal(t, "call-follow", cards[0].ToolCallID)
		require.Equal(t, toolStatusError, cards[0].ToolStatus)
		require.Equal(t, "denied", cards[0].NormalizedPayload.SubagentTask().ResultText)
		require.Nil(t, cards[0].BackgroundWork)
		require.Empty(t, openCodeJobObservations(events),
			"a failed follow-up and stale running replay must not start a new job")

		a.mu.RLock()
		child := a.openCodeChildren.children["child-a"]
		a.mu.RUnlock()
		require.NotNil(t, child)
		require.True(t, child.terminal)
		require.Equal(t, openCodeChildStatusCompleted, child.status)
		require.Equal(t, firstWorkID, child.workID)
		require.False(t, child.followUpPending)
		require.Nil(t, child.followUpLaunch)
		require.Empty(t, child.nextDescription)
		require.Empty(t, child.nextPrompt)
		require.Empty(t, child.nextAgent)
	})

	t.Run("successful follow-up ignores stale replay after settlement", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-explore", "explore", "Explore", "First"))
		peer.sendUpdate("root", openCodeLaunchResult("call-explore", "child-a", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		events := peer.barrier(t)
		firstJobs := openCodeJobObservations(events)
		require.NotEmpty(t, firstJobs)
		firstWorkID := firstJobs[0].WorkID

		peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"call-follow","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Continue","prompt":"Second","sessionID":"child-a"}}`)
		peer.sendUpdate("root", openCodeLaunchResult("call-follow", "child-a", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		events = peer.barrier(t)
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))

		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		events = peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 1)
		require.Equal(t, openCodeChildToolStatusRunning, cards[0].ToolStatus)
		require.Equal(t, "Continue", cards[0].NormalizedPayload.SubagentTask().Description)
		secondJobs := openCodeJobObservations(events)
		require.Len(t, secondJobs, 1)
		secondWorkID := secondJobs[0].WorkID
		require.NotEqual(t, firstWorkID, secondWorkID)

		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		events = peer.barrier(t)
		cards = openCodeCardEvents(events)
		require.Len(t, cards, 1)
		require.Equal(t, toolStatusComplete, cards[0].ToolStatus)
		replayJobs := openCodeJobObservations(events)
		require.Len(t, replayJobs, 1)
		require.Equal(t, secondWorkID, replayJobs[0].WorkID)
		require.Equal(t, streams.RunStateCompleted, replayJobs[0].State)
	})
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeFailedLaunchOutcome(t *testing.T) {
	t.Run("root failed launch is inspectable without a job", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("bad", "explore", "Inspect", "Go"))
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"bad","status":"failed","rawOutput":{"error":"denied"}}`)
		events := peer.barrier(t)
		tools := openCodeToolEvents(events)
		require.Len(t, tools, 1)
		event := tools[0]
		require.Equal(t, streams.EventTypeToolCall, event.Type)
		require.Equal(t, "bad", event.ToolCallID)
		require.Empty(t, event.ParentToolCallID)
		require.Equal(t, toolStatusError, event.ToolStatus)
		require.NotNil(t, event.NormalizedPayload)
		task := event.NormalizedPayload.SubagentTask()
		require.NotNil(t, task)
		require.Equal(t, "Inspect", task.Description)
		require.Equal(t, "explore", task.SubagentType)
		require.Equal(t, "Go", task.Prompt)
		require.Equal(t, openCodeChildStatusFailed, task.Status)
		require.Equal(t, "denied", task.ResultText)
		require.Nil(t, event.BackgroundWork)
		require.Nil(t, event.NormalizedPayload.BackgroundWork())
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		tracker := a.openCodeChildren
		a.mu.RUnlock()
		require.NotNil(t, tracker)
		require.Empty(t, tracker.children)
		require.True(t, tracker.launches[openCodeLaunchKey{toolCallID: "bad"}].resolved)
	})

	t.Run("nested failed launch keeps parent attribution without a job", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-parent", 1, "Parent", "running"))
		events := peer.barrier(t)
		parentCards := openCodeCardEvents(events)
		require.Len(t, parentCards, 1)
		parentCardID := parentCards[0].ToolCallID

		const nestedCallID = "child-parent:nested-fail"
		nestedLaunch := fmt.Sprintf(
			`{"sessionUpdate":"tool_call","toolCallId":%q,"name":"subagent","kind":"think","title":"Parent: subagent","status":"pending","rawInput":{"agent":"reviewer","description":"Nested","prompt":"Check"},"_meta":%s}`,
			nestedCallID,
			openCodeChildMetaJSON("child-parent", "root", 1, "Parent"),
		)
		peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", nestedLaunch))
		nestedFailure := fmt.Sprintf(
			`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"failed","rawOutput":{"error":"denied"},"_meta":%s}`,
			nestedCallID,
			openCodeChildMetaJSON("child-parent", "root", 1, "Parent"),
		)
		peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", nestedFailure))
		events = peer.barrier(t)
		tools := openCodeToolEvents(events)
		require.Len(t, tools, 1)
		event := tools[0]
		require.Equal(t, streams.EventTypeToolCall, event.Type)
		require.Equal(t, nestedCallID, event.ToolCallID)
		require.Equal(t, parentCardID, event.ParentToolCallID)
		require.Equal(t, toolStatusError, event.ToolStatus)
		require.Equal(t, "denied", event.NormalizedPayload.SubagentTask().ResultText)
		require.Nil(t, event.BackgroundWork)
		require.Nil(t, event.NormalizedPayload.BackgroundWork())
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		children := a.openCodeChildren.children
		a.mu.RUnlock()
		require.Len(t, children, 1)
		require.Contains(t, children, "child-parent")
	})

	t.Run("unmatched failed results stay inspectable", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"ghost","status":"failed","rawOutput":{"error":"denied"}}`)
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"ghost-sub","name":"subagent","status":"failed","rawOutput":{"error":"denied"}}`)
		events := peer.barrier(t)
		tools := openCodeToolEvents(events)
		require.Len(t, tools, 2)
		require.Equal(t, "ghost", tools[0].ToolCallID)
		require.Equal(t, toolStatusError, tools[0].ToolStatus)
		require.Empty(t, openCodeJobObservations(events))
		require.Equal(t, "ghost-sub", tools[1].ToolCallID)
		require.Equal(t, toolStatusError, tools[1].ToolStatus)
		require.NotNil(t, tools[1].NormalizedPayload)
		require.Equal(t, "denied", tools[1].NormalizedPayload.SubagentTask().ResultText)
		require.Nil(t, tools[1].BackgroundWork)
		require.Empty(t, openCodeJobObservations(events))
	})
}
