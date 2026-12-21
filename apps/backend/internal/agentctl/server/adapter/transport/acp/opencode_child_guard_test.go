package acp

import (
	"fmt"
	"testing"
	"time"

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

	t.Run("tracked launch completed without evidence stays inspectable without a job", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-evidence", "explore", "Inspect", "Check"))
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"call-evidence","status":"completed","rawOutput":{"output":"done","metadata":{"sessionID":"ses_no_status"}}}`)
		events := peer.barrier(t)
		require.Empty(t, openCodeJobObservations(events))
		tools := openCodeToolEvents(events)
		require.Len(t, tools, 1)
		require.Equal(t, "call-evidence", tools[0].ToolCallID)
		require.Equal(t, toolStatusComplete, tools[0].ToolStatus)
		require.Nil(t, tools[0].BackgroundWork)
		require.NotNil(t, tools[0].NormalizedPayload)
		require.Equal(t, "done", tools[0].NormalizedPayload.SubagentTask().ResultText)
		a.mu.RLock()
		launch := a.openCodeChildren.launches[openCodeLaunchKey{toolCallID: "call-evidence"}]
		a.mu.RUnlock()
		require.NotNil(t, launch)
		require.True(t, launch.resolved)
	})
}

func TestOpenCodePendingChildDrainsWhenParentLaunchEstablishes(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)
	peer := openCodeChildWire(t, a)
	peer.sendChild(openCodeChildStatus("root", "child-parent", "child-grand", 2, "Grand", "running"))
	meta := openCodeChildMetaJSON("child-grand", "child-parent", 2, "Grand")
	grandCall := fmt.Sprintf(
		`{"sessionUpdate":"tool_call","toolCallId":"child-grand:read","title":"Grand: Read","kind":"read","status":"pending","rawInput":{},"_meta":%s}`,
		meta,
	)
	peer.sendChild(openCodeChildUpdate("root", "child-parent", "child-grand", 2, "Grand", grandCall))
	events := peer.barrier(t)
	require.Empty(t, openCodeToolEvents(events), "frames stay pending until parent launch resolves")

	peer.sendUpdate("root", openCodeLaunchCall("launch-parent", "explore", "Parent", "Run"))
	peer.sendUpdate("root", openCodeLaunchResult("launch-parent", "child-parent", "running"))
	events = peer.barrier(t)
	cards := openCodeCardEvents(events)
	require.Len(t, cards, 2)
	require.Equal(t, "launch-parent", cards[0].ToolCallID)
	require.Equal(t, "child-grand", cards[1].ToolCallID)
	require.Equal(t, "launch-parent", cards[1].ParentToolCallID)
	var readCall *AgentEvent
	for i := range events {
		if events[i].ToolCallID == "child-grand:read" {
			readCall = &events[i]
		}
	}
	require.NotNil(t, readCall)
	require.Equal(t, "child-grand", readCall.ParentToolCallID)
	require.Equal(t, openCodeChildToolStatusPending, readCall.ToolStatus)
	require.Len(t, openCodeJobObservations(events), 2)
}

func TestOpenCodeChildToolSurvivesPromptEndSweep(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)
	peer := openCodeChildWire(t, a)
	peer.sendChild(openCodeChildStatus("root", "root", "child-parent", 1, "Parent", "running"))
	_ = peer.barrier(t)

	meta := openCodeChildMetaJSON("child-parent", "root", 1, "Parent")
	childTool := fmt.Sprintf(
		`{"sessionUpdate":"tool_call","toolCallId":"child-parent:sleep","title":"Parent: sleep","kind":"execute","status":"pending","rawInput":{"command":"sleep 30"},"_meta":%s}`,
		meta,
	)
	peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", childTool))
	peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"ordinary-foreground","title":"inspect","kind":"other","status":"pending","rawInput":{}}`)
	_ = peer.barrier(t)

	a.cancelPromptEndToolCalls("root")
	events := peer.barrier(t)
	cancelled := make(map[string]string)
	for _, event := range events {
		if event.ToolStatus == toolStatusCancelled {
			cancelled[event.ToolCallID] = event.ParentToolCallID
		}
	}
	require.NotContains(t, cancelled, "child-parent:sleep")
	require.Contains(t, cancelled, "ordinary-foreground")
	a.mu.RLock()
	_, childTracked := a.activeToolCalls["child-parent:sleep"]
	parent := a.toolCallParents["child-parent:sleep"]
	a.mu.RUnlock()
	require.True(t, childTracked)
	require.Equal(t, "child-parent", parent)
}

func TestOpenCodeAppendBoundedTextUTF8(t *testing.T) {
	require.Equal(t, "é", appendBoundedText("", "éx", 2))
	require.Equal(t, "a", appendBoundedText("", "aé", 2))
	require.Equal(t, "é", appendBoundedText("", "é", 2))
	require.Equal(t, "", appendBoundedText("", "é", 1))
	require.Equal(t, "ok", appendBoundedText("ok", "extra", 2))
}

func TestOpenCodeNativeGenerationTransitionSerializesWithNotificationWorker(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)

	a.openCodeChildDispatchMu.Lock()
	transitioned := make(chan []AgentEvent, 1)
	go func() {
		transitioned <- a.withNativeGenerationTransition("new-root", nil)
	}()
	select {
	case <-transitioned:
		t.Fatal("generation advanced while notification dispatch was in flight")
	case <-time.After(20 * time.Millisecond):
	}
	a.openCodeChildDispatchMu.Unlock()
	select {
	case <-transitioned:
	case <-time.After(time.Second):
		t.Fatal("generation transition did not proceed after dispatch released")
	}

	a.openCodeChildDispatchMu.Lock()
	barrier := make(chan struct{})
	workerDone := make(chan struct{})
	go func() {
		a.processNotifWork(notifWork{sync: barrier})
		close(workerDone)
	}()
	select {
	case <-barrier:
		t.Fatal("notification worker passed the barrier while generation transition held the lock")
	case <-time.After(20 * time.Millisecond):
	}
	a.openCodeChildDispatchMu.Unlock()
	select {
	case <-barrier:
	case <-time.After(time.Second):
		t.Fatal("notification worker did not resume after generation transition released the lock")
	}
	select {
	case <-workerDone:
	case <-time.After(time.Second):
		t.Fatal("notification worker did not exit processNotifWork")
	}
}

func TestOpenCodeExplicitNameBeatsSubagentTitle(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)
	peer := openCodeChildWire(t, a)
	peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"ordinary-title","name":"inspect","title":"subagent","kind":"other","status":"pending","rawInput":{"agent":"explore","description":"Example","prompt":"Analyze"}}`)
	peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"ordinary-title","status":"completed","rawOutput":{"output":"done"}}`)
	events := peer.barrier(t)
	tools := openCodeToolEvents(events)
	require.Len(t, tools, 2)
	require.Equal(t, "ordinary-title", tools[0].ToolCallID)
	require.Equal(t, toolStatusComplete, tools[1].ToolStatus)
	require.Empty(t, openCodeCardEvents(events))
	require.Empty(t, openCodeJobObservations(events))
}

func TestOpenCodeLaunchPruningKeepsRecordsBounded(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)
	a.mu.Lock()
	tracker := a.ensureOpenCodeTrackerLocked("root", 1)
	for i := 0; i < maxOpenCodeLaunchRecords; i++ {
		key := openCodeLaunchKey{toolCallID: fmt.Sprintf("seed-%d", i)}
		tracker.launches[key] = &openCodeLaunch{key: key, resolved: i == 0}
		tracker.launchOrder = append(tracker.launchOrder, key)
	}
	parent := openCodeLaunchParent{rootSessionID: "root", nativeGeneration: 1, parentSessionID: "root"}
	for i := 0; i < 8; i++ {
		key := openCodeLaunchKey{toolCallID: fmt.Sprintf("new-%d", i)}
		a.ensureOpenCodeLaunchLocked(parent, key, 0, tracker)
	}
	require.Len(t, tracker.launches, maxOpenCodeLaunchRecords)
	require.Len(t, tracker.launchOrder, maxOpenCodeLaunchRecords)
	_, oldestResolved := tracker.launches[openCodeLaunchKey{toolCallID: "seed-0"}]
	require.False(t, oldestResolved)
	for _, key := range tracker.launchOrder {
		require.Contains(t, tracker.launches, key)
	}
	a.mu.Unlock()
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

func openCodeChildChunkUpdate(root, parent, child string, depth int, title, metaID, text string) string {
	chunk := fmt.Sprintf(
		`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":%q},"_meta":{"opencode/child-session":{"id":%q,"parentID":%q,"depth":%d}}}`,
		text, metaID, parent, depth,
	)
	return openCodeChildUpdate(root, parent, child, depth, title, chunk)
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildChunkMetadataValidation(t *testing.T) {
	t.Run("rejects foreign first chunk before activation", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildChunkUpdate("root", "root", "ses_review", 1, "Inspect", "other", "foreign"))
		events := peer.barrier(t)
		require.Empty(t, openCodeToolEvents(events))
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		tracker := a.openCodeChildren
		a.mu.RUnlock()
		if tracker != nil {
			require.Empty(t, tracker.children)
		}
	})

	t.Run("matching chunk activates and accumulates", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildChunkUpdate("root", "root", "ses_review", 1, "Inspect", "ses_review", "legit"))
		events := peer.barrier(t)
		require.Len(t, openCodeCardEvents(events), 1)
		require.Len(t, openCodeJobObservations(events), 1)
		a.mu.RLock()
		child := a.openCodeChildren.children["ses_review"]
		a.mu.RUnlock()
		require.NotNil(t, child)
		require.Equal(t, "legit", child.resultText)
	})

	t.Run("rejects foreign chunk on active child", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "ses_review", 1, "Inspect", "running"))
		events := peer.barrier(t)
		require.Len(t, openCodeCardEvents(events), 1)

		peer.sendChild(openCodeChildChunkUpdate("root", "root", "ses_review", 1, "Inspect", "other", "foreign"))
		events = peer.barrier(t)
		require.Empty(t, openCodeToolEvents(events))
		require.Empty(t, openCodeCardEvents(events))
		require.Empty(t, openCodeJobObservations(events))
		a.mu.RLock()
		child := a.openCodeChildren.children["ses_review"]
		resultText := ""
		if child != nil {
			resultText = child.resultText
		}
		a.mu.RUnlock()
		require.Empty(t, resultText)

		peer.sendChild(openCodeChildChunkUpdate("root", "root", "ses_review", 1, "Inspect", "ses_review", "legit"))
		events = peer.barrier(t)
		require.Empty(t, openCodeToolEvents(events))
		a.mu.RLock()
		child = a.openCodeChildren.children["ses_review"]
		resultText = ""
		if child != nil {
			resultText = child.resultText
		}
		a.mu.RUnlock()
		require.Equal(t, "legit", resultText)
	})
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeDuplicateFollowUpReplay(t *testing.T) {
	for _, mode := range []string{"failed", "success"} {
		t.Run("duplicate "+mode+" follow-up cannot rearm", func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			peer.sendUpdate("root", openCodeLaunchCall("call-explore", "explore", "Explore", "First"))
			peer.sendUpdate("root", openCodeLaunchResult("call-explore", "child-a", "running"))
			peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
			peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
			events := peer.barrier(t)
			firstJobs := openCodeJobObservations(events)
			require.NotEmpty(t, firstJobs)
			workID := firstJobs[0].WorkID

			sendFollow := func() {
				peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"follow","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Continue","prompt":"Second","sessionID":"child-a"}}`)
				if mode == "failed" {
					peer.sendUpdate("root", `{"sessionUpdate":"tool_call_update","toolCallId":"follow","status":"failed","rawOutput":{"error":"denied"}}`)
					return
				}
				peer.sendUpdate("root", openCodeLaunchResult("follow", "child-a", "running"))
			}

			sendFollow()
			if mode == "success" {
				peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
				peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
			}
			events = peer.barrier(t)
			if mode == "success" {
				secondJobs := openCodeJobObservations(events)
				require.Len(t, secondJobs, 2)
				workID = secondJobs[0].WorkID
				require.NotEqual(t, firstJobs[0].WorkID, workID)
			} else {
				require.Empty(t, openCodeJobObservations(events))
			}
			a.mu.RLock()
			child := a.openCodeChildren.children["child-a"]
			launch := a.openCodeChildren.launches[openCodeLaunchKey{toolCallID: "follow"}]
			a.mu.RUnlock()
			require.NotNil(t, launch)
			require.True(t, launch.resolved)
			require.NotNil(t, child)
			require.True(t, child.terminal)
			require.Equal(t, workID, child.workID)

			sendFollow()
			peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
			events = peer.barrier(t)
			require.Empty(t, openCodeToolEvents(events))
			require.Empty(t, openCodeCardEvents(events))
			require.Empty(t, openCodeJobObservations(events))
			a.mu.RLock()
			child = a.openCodeChildren.children["child-a"]
			launch = a.openCodeChildren.launches[openCodeLaunchKey{toolCallID: "follow"}]
			a.mu.RUnlock()
			require.NotNil(t, child)
			require.True(t, child.terminal)
			require.Equal(t, openCodeChildStatusCompleted, child.status)
			require.Equal(t, workID, child.workID)
			require.False(t, child.followUpPending)
			require.Nil(t, child.followUpLaunch)
			require.Empty(t, child.nextDescription)
			require.Empty(t, child.nextPrompt)
			require.Empty(t, child.nextAgent)
			require.NotNil(t, launch)
			require.True(t, launch.resolved)
		})
	}
}

func openCodeOrdinaryInputCallJSON(callID, title string, meta string) string {
	if meta != "" {
		meta = `,"_meta":` + meta
	}
	return fmt.Sprintf(
		`{"sessionUpdate":"tool_call","toolCallId":%q,"name":"inspect","title":%q,"kind":"other","status":"pending","rawInput":{"agent":"explore","description":"Example","prompt":"Analyze"}%s}`,
		callID, title, meta,
	)
}

func openCodeOrdinaryInputResultJSON(callID, rawOutput, meta string) string {
	if meta != "" {
		meta = `,"_meta":` + meta
	}
	return fmt.Sprintf(
		`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"completed","rawOutput":%s%s}`,
		callID, rawOutput, meta,
	)
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeOrdinaryToolWithSubagentInputShape(t *testing.T) {
	cases := []struct {
		name      string
		rawOutput string
	}{
		{name: "success", rawOutput: `{"output":"done"}`},
		{name: "metadata", rawOutput: `{"metadata":{"sessionID":"ses_review","status":"running"}}`},
	}
	for _, tc := range cases {
		t.Run("root "+tc.name, func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			peer.sendUpdate("root", openCodeOrdinaryInputCallJSON("ordinary", "inspect", ""))
			peer.sendUpdate("root", openCodeOrdinaryInputResultJSON("ordinary", tc.rawOutput, ""))
			events := peer.barrier(t)
			tools := openCodeToolEvents(events)
			require.Len(t, tools, 2)
			require.Equal(t, streams.EventTypeToolCall, tools[0].Type)
			require.Equal(t, "ordinary", tools[0].ToolCallID)
			require.Equal(t, openCodeChildToolStatusPending, tools[0].ToolStatus)
			require.Equal(t, streams.EventTypeToolUpdate, tools[1].Type)
			require.Equal(t, "ordinary", tools[1].ToolCallID)
			require.Equal(t, toolStatusComplete, tools[1].ToolStatus)
			require.Empty(t, openCodeCardEvents(events))
			require.Empty(t, openCodeJobObservations(events))
		})

		t.Run("nested "+tc.name, func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			peer.sendChild(openCodeChildStatus("root", "root", "child-parent", 1, "Parent", "running"))
			events := peer.barrier(t)
			require.Len(t, openCodeCardEvents(events), 1)

			meta := openCodeChildMetaJSON("child-parent", "root", 1, "Parent")
			call := openCodeOrdinaryInputCallJSON("child-parent:ordinary", "Parent: inspect", meta)
			peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", call))
			result := openCodeOrdinaryInputResultJSON("child-parent:ordinary", tc.rawOutput, meta)
			peer.sendChild(openCodeChildUpdate("root", "root", "child-parent", 1, "Parent", result))
			events = peer.barrier(t)
			tools := openCodeToolEvents(events)
			require.Len(t, tools, 2)
			require.Equal(t, streams.EventTypeToolCall, tools[0].Type)
			require.Equal(t, "child-parent:ordinary", tools[0].ToolCallID)
			require.Equal(t, "child-parent", tools[0].ParentToolCallID)
			require.Equal(t, openCodeChildToolStatusPending, tools[0].ToolStatus)
			require.Equal(t, streams.EventTypeToolUpdate, tools[1].Type)
			require.Equal(t, "child-parent:ordinary", tools[1].ToolCallID)
			require.Equal(t, "child-parent", tools[1].ParentToolCallID)
			require.Equal(t, toolStatusComplete, tools[1].ToolStatus)
			require.Empty(t, openCodeCardEvents(events))
			require.Empty(t, openCodeJobObservations(events))
			a.mu.RLock()
			children := a.openCodeChildren.children
			a.mu.RUnlock()
			require.Len(t, children, 1)
			require.Contains(t, children, "child-parent")
		})
	}
}
