package acp

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
	sh "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

const testOpenCodeChildUpdateMethod = "opencode/session/child_update"

type openCodeWirePeer struct {
	a          *Adapter
	sendUpdate func(session, update string)
	sendChild  func(frame string)
}

func newOpenCodeChildTestAdapter(t *testing.T, enabled bool) *Adapter {
	t.Helper()
	return newShellWatchTestAdapter(t, openCodeAgentID, enabled, "root", 1)
}

func newOpenCodeChildAdapterWithConfig(t *testing.T, cfg *sh.Config) *Adapter {
	t.Helper()
	if cfg.WorkDir == "" {
		cfg.WorkDir = "/tmp/test"
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stderr"})
	require.NoError(t, err)
	a := NewAdapter(cfg, log)
	a.sessionID = "root"
	a.nativeGeneration = 1
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func openCodeChildWire(t *testing.T, a *Adapter) openCodeWirePeer {
	t.Helper()
	input, peer := io.Pipe()
	t.Cleanup(func() {
		_ = input.Close()
		_ = peer.Close()
	})
	client := acpclient.NewClient(
		acpclient.WithUpdateHandler(a.enqueueACPUpdate),
		acpclient.WithExtensionNotificationHandler(a.handleExtensionNotification),
	)
	acpsdk.NewClientSideConnection(client, io.Discard, input,
		acpsdk.WithAllowedExtensionNotifications(testOpenCodeChildUpdateMethod))
	sendUpdate := func(session, update string) {
		t.Helper()
		_, err := fmt.Fprintf(peer, `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":%q,"update":%s}}`+"\n", session, update)
		require.NoError(t, err)
	}
	sendChild := func(frame string) {
		t.Helper()
		_, err := fmt.Fprintf(peer, `{"jsonrpc":"2.0","method":%q,"params":%s}`+"\n", testOpenCodeChildUpdateMethod, frame)
		require.NoError(t, err)
	}
	return openCodeWirePeer{a: a, sendUpdate: sendUpdate, sendChild: sendChild}
}

func (p openCodeWirePeer) barrier(t *testing.T) []AgentEvent {
	t.Helper()
	const marker = "opencode-child-barrier"
	p.sendUpdate("root", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"`+marker+`"}}`)
	return collectOpenCodeChildEvents(t, p.a, func(events []AgentEvent) bool {
		for _, event := range events {
			if event.Text == marker {
				return true
			}
		}
		return false
	})
}

func collectOpenCodeChildEvents(t *testing.T, a *Adapter, until func([]AgentEvent) bool) []AgentEvent {
	t.Helper()
	var events []AgentEvent
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		if until(events) {
			return events
		}
		select {
		case event := <-a.Updates():
			events = append(events, event)
		case <-timer.C:
			require.Failf(t, "timed out waiting for OpenCode child events", "events: %+v", events)
			return events
		}
	}
}

func openCodeLaunchCall(callID, agent, description, prompt string) string {
	return fmt.Sprintf(`{"sessionUpdate":"tool_call","toolCallId":%q,"name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":%q,"description":%q,"prompt":%q}}`,
		callID, agent, description, prompt)
}

func openCodeLaunchResult(callID, childID, status string) string {
	receipt := fmt.Sprintf("The subagent is working in the background (sessionID: %s). "+
		`You will receive a <background-result kind="subagent"> message when it goes idle.`, childID)
	return fmt.Sprintf(`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"completed","content":[{"type":"content","content":{"type":"text","text":%q}}],"rawOutput":{"metadata":{"sessionID":%q,"status":%q}}}`,
		callID, receipt, childID, status)
}

func openCodeChildStatus(root, parent, child string, depth int, title, status string) string {
	return fmt.Sprintf(`{"rootSessionId":%q,"parentSessionId":%q,"childSessionId":%q,"depth":%d,"title":%q,"type":"status","status":%q}`,
		root, parent, child, depth, title, status)
}

func openCodeChildUpdate(root, parent, child string, depth int, title, update string) string {
	return fmt.Sprintf(`{"rootSessionId":%q,"parentSessionId":%q,"childSessionId":%q,"depth":%d,"title":%q,"type":"update","update":%s}`,
		root, parent, child, depth, title, update)
}

func openCodeChildToolCallJSON(child, parent string, depth int, title, callID, toolTitle, kind, input string) string {
	meta := fmt.Sprintf(`{"opencode/child-session":{"id":%q,"parentID":%q,"depth":%d,"title":%q}}`, child, parent, depth, title)
	return fmt.Sprintf(`{"sessionUpdate":"tool_call","toolCallId":%q,"title":%q,"kind":%q,"status":"pending","rawInput":%s,"_meta":%s}`,
		callID, title+": "+toolTitle, kind, input, meta)
}

func openCodeChildToolResultJSON(child, parent string, depth int, title, callID, output string) string {
	meta := fmt.Sprintf(`{"opencode/child-session":{"id":%q,"parentID":%q,"depth":%d,"title":%q}}`, child, parent, depth, title)
	return fmt.Sprintf(`{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":"completed","rawOutput":{"output":%q},"_meta":%s}`,
		callID, output, meta)
}

func openCodeCardEvents(events []AgentEvent) []AgentEvent {
	var cards []AgentEvent
	for _, event := range events {
		if event.NormalizedPayload != nil && event.NormalizedPayload.SubagentTask() != nil {
			cards = append(cards, event)
		}
	}
	return cards
}

func openCodeJobObservations(events []AgentEvent) []streams.WorkloadRunObservation {
	var observations []streams.WorkloadRunObservation
	for _, event := range events {
		if event.BackgroundWork != nil {
			observations = append(observations, *event.BackgroundWork)
		}
	}
	return observations
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.1
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.3
func TestOpenCodeChildWire(t *testing.T) {
	meta := handshakeMeta(t, openCodeAgentID)
	require.Equal(t, true, meta["opencode/child-session-updates"])
	require.Equal(t, true, meta["terminal_output"])

	for _, launchFirst := range []bool{true, false} {
		name := "child first"
		if launchFirst {
			name = "launch first"
		}
		t.Run(name, func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			launch := openCodeLaunchCall("call-explore", "explore", "Explore", "Inspect the code")
			launchResult := openCodeLaunchResult("call-explore", "child-a", "running")
			created := openCodeChildStatus("root", "root", "child-a", 1, "Explore", "created")
			running := openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running")
			if launchFirst {
				peer.sendUpdate("root", launch)
				peer.sendUpdate("root", launchResult)
				peer.sendChild(created)
				peer.sendChild(running)
			} else {
				peer.sendChild(created)
				peer.sendChild(running)
				peer.sendUpdate("root", launch)
				peer.sendUpdate("root", launchResult)
			}
			readCall := openCodeChildUpdate("root", "root", "child-a", 1, "Explore",
				openCodeChildToolCallJSON("child-a", "root", 1, "Explore", "child-a:read-1", "Read file", "read", `{"filePath":"/workspace/a.txt"}`))
			readResult := openCodeChildUpdate("root", "root", "child-a", 1, "Explore",
				openCodeChildToolResultJSON("child-a", "root", 1, "Explore", "child-a:read-1", "file contents"))
			textChunk := openCodeChildUpdate("root", "root", "child-a", 1, "Explore",
				`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Child final answer"}}`)
			completed := openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed")
			peer.sendChild(readCall)
			peer.sendChild(readResult)
			peer.sendChild(textChunk)
			peer.sendChild(completed)
			events := peer.barrier(t)

			cards := openCodeCardEvents(events)
			require.NotEmpty(t, cards)
			cardID := cards[0].ToolCallID
			require.NotEmpty(t, cardID)
			require.Equal(t, streams.EventTypeToolCall, cards[0].Type)
			require.Equal(t, "running", cards[0].ToolStatus)
			for _, card := range cards {
				require.Equal(t, cardID, card.ToolCallID, "emitted card ID must stay stable")
				require.Equal(t, "root", card.SessionID)
			}
			last := cards[len(cards)-1]
			require.Equal(t, "complete", last.ToolStatus)
			require.Equal(t, "Explore", last.NormalizedPayload.SubagentTask().Description)
			require.Equal(t, "Inspect the code", last.NormalizedPayload.SubagentTask().Prompt)
			require.Equal(t, "explore", last.NormalizedPayload.SubagentTask().SubagentType)
			require.Equal(t, "child-a", last.NormalizedPayload.SubagentTask().ChildSessionID)
			require.Equal(t, "completed", last.NormalizedPayload.SubagentTask().Status)
			require.Contains(t, last.NormalizedPayload.SubagentTask().ResultText, "Child final answer")

			var toolCall, toolResult *AgentEvent
			for i := range events {
				event := &events[i]
				if event.ToolCallID == "child-a:read-1" {
					if event.Type == streams.EventTypeToolCall {
						toolCall = event
					} else {
						toolResult = event
					}
				}
			}
			require.NotNil(t, toolCall)
			require.NotNil(t, toolResult)
			require.Equal(t, cardID, toolCall.ParentToolCallID)
			require.Equal(t, cardID, toolResult.ParentToolCallID)
			require.Equal(t, "Read file", toolCall.ToolTitle, "exact child title prefix is stripped")
			require.Equal(t, "complete", toolResult.ToolStatus)
			require.Equal(t, "root", toolResult.SessionID)

			for _, event := range events {
				require.NotEqual(t, streams.EventTypeComplete, event.Type)
				if event.Type == streams.EventTypeMessageChunk && event.Text != "opencode-child-barrier" {
					require.NotContains(t, event.Text, "Child final answer")
					require.Empty(t, event.ParentToolCallID)
				}
			}
			observations := openCodeJobObservations(events)
			require.GreaterOrEqual(t, len(observations), 2)
			workID := observations[0].WorkID
			require.NotEmpty(t, workID)
			for _, obs := range observations {
				require.Equal(t, workID, obs.WorkID)
				require.Equal(t, streams.WorkloadKindSubagent, obs.Kind)
				require.Equal(t, cardID, obs.SourceCallID)
				require.Equal(t, "Explore", obs.Title)
			}
			require.Equal(t, streams.RunStateCompleted, observations[len(observations)-1].State)
			require.NotNil(t, observations[len(observations)-1].FinishedAt)
		})
	}
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildIsolation(t *testing.T) {
	t.Run("a child outliving its launch prevents session replacement", func(t *testing.T) {
		child := &openCodeChild{active: true}
		a := &Adapter{openCodeChildren: &openCodeChildTracker{
			rootSessionID: "root", children: map[string]*openCodeChild{"child": child},
		}}
		require.True(t, a.sessionHasUnresolvedBackgroundWorkLocked("root"))
		require.False(t, a.sessionHasUnresolvedBackgroundWorkLocked("other"))
		child.terminal = true
		require.False(t, a.sessionHasUnresolvedBackgroundWorkLocked("root"))
	})

	t.Run("legacy task and other peers stay unchanged", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"legacy-task","title":"task","kind":"other","status":"in_progress","rawInput":{"description":"Legacy","prompt":"Old task","subagent_type":"explore"}}`)
		events := peer.barrier(t)
		var legacy *AgentEvent
		for i := range events {
			if events[i].ToolCallID == "legacy-task" {
				legacy = &events[i]
			}
		}
		require.NotNil(t, legacy)
		require.NotNil(t, legacy.NormalizedPayload.SubagentTask())
		require.Empty(t, openCodeJobObservations(events))
		require.False(t, strings.HasPrefix(legacy.ToolCallID, "child-"))

		cursor := newShellWatchTestAdapter(t, cursorAgentID, true, "root", 1)
		cursor.handleExtensionNotification(openCodeChildUpdateMethod, []byte(openCodeChildStatus("root", "root", "child-c", 1, "Explore", "running")))
		require.Empty(t, drainEvents(cursor))
		require.Nil(t, cursor.openCodeChildren)
	})

	t.Run("cards work with job display disabled", func(t *testing.T) {
		a := newOpenCodeChildAdapterWithConfig(t, &sh.Config{
			AgentID: openCodeAgentID, AgentBackgroundWorkEnabled: false,
		})
		meta := handshakeMeta(t, openCodeAgentID)
		require.Equal(t, true, meta["opencode/child-session-updates"])
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-disabled", "explore", "Explore", "Disabled job"))
		peer.sendUpdate("root", openCodeLaunchResult("call-disabled", "child-disabled", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-disabled", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-disabled", 1, "Explore", "failed"))
		events := peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 2)
		require.Equal(t, "running", cards[0].ToolStatus)
		require.Equal(t, "error", cards[1].ToolStatus)
		require.Equal(t, "failed", cards[1].NormalizedPayload.SubagentTask().Status)
	})

	t.Run("rejects conflicting ancestry and stale reports", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 2, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "child-a", "child-a", 2, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-b", 2, "Wrong depth", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "child-a", "child-a", 2, "Cycle", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-b", 1, "Child B", "created"))
		peer.sendChild(openCodeChildStatus("root", "child-a", "child-b", 2, "Child B", "running"))
		peer.sendChild(openCodeChildStatus("other-root", "root", "foreign", 1, "Foreign", "running"))
		peer.sendChild(`{"rootSessionId":"root","parentSessionId":"root","childSessionId":"","depth":1,"type":"status","status":"running"}`)
		peer.sendChild(`{"rootSessionId":"root","parentSessionId":"root","childSessionId":"bad","depth":1,"type":"update","update":{}}`)
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "interrupted"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		sendUnknownOpenCodeFollowUp(t, peer)
		events := peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 2, "one card call and its terminal update")
		for _, card := range cards {
			require.Equal(t, "child-a", card.NormalizedPayload.SubagentTask().ChildSessionID)
		}
		observations := openCodeJobObservations(events)
		require.Len(t, observations, 2)
		require.Equal(t, observations[0].WorkID, observations[1].WorkID)
		require.Equal(t, streams.RunStateInterrupted, observations[1].State)
		require.Equal(t, "interrupted", cards[1].NormalizedPayload.SubagentTask().Status)
	})

	t.Run("closing the connection discards the live binding", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-close", 1, "Explore", "running"))
		events := peer.barrier(t)
		require.Len(t, openCodeCardEvents(events), 1)
		require.NoError(t, a.Close())
		a.mu.RLock()
		tracker := a.openCodeChildren
		closed := a.closed
		a.mu.RUnlock()
		require.Nil(t, tracker)
		require.True(t, closed)
	})

	t.Run("late parent resolution and replacement discard", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "child-parent", "child-grand", 2, "Grand", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-parent", 1, "Parent", "running"))
		events := peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 2)
		parentCard := cards[0]
		grandCard := cards[1]
		require.Equal(t, "child-parent", parentCard.ToolCallID)
		require.Equal(t, "child-grand", grandCard.ToolCallID)
		require.Equal(t, "child-parent", grandCard.ParentToolCallID)

		peer.sendChild(openCodeChildStatus("root", "child-parent", "child-after", 2, "After", "running"))
		events = peer.barrier(t)
		require.Len(t, openCodeCardEvents(events), 1)
		var retired []AgentEvent
		a.mu.Lock()
		retired = a.advanceNativeGenerationLocked("new-root")
		a.sessionID = "new-root"
		a.mu.Unlock()
		retiredByID := make(map[string]AgentEvent, len(retired))
		for _, event := range retired {
			require.Equal(t, streams.EventTypeToolUpdate, event.Type)
			require.Equal(t, "new-root", event.SessionID)
			require.Equal(t, openCodeChildStatusUnknown, event.ToolStatus)
			require.NotNil(t, event.NormalizedPayload)
			require.Equal(t, openCodeChildStatusUnknown,
				event.NormalizedPayload.SubagentTask().Status)
			require.NotNil(t, event.BackgroundWork)
			require.Equal(t, event.ToolCallID, event.BackgroundWork.SourceCallID)
			require.Equal(t, streams.RunStateUnknown, event.BackgroundWork.State)
			require.Equal(t, "new-root", event.BackgroundWork.SessionID)
			require.NotEmpty(t, event.BackgroundWork.WorkID)
			require.False(t, event.NormalizedPayload.BackgroundWork().Ended)
			retiredByID[event.ToolCallID] = event
		}
		require.Len(t, retiredByID, 3)
		require.Equal(t, "child-parent", retiredByID["child-grand"].ParentToolCallID)
		require.Equal(t, "child-parent", retiredByID["child-after"].ParentToolCallID)
		a.handleExtensionNotification(openCodeChildUpdateMethod,
			[]byte(openCodeChildStatus("root", "child-parent", "child-stale", 2, "Stale", "completed")))
		require.True(t, a.syncNotifQueue())
		require.Empty(t, drainEvents(a))
		a.mu.RLock()
		tracker := a.openCodeChildren
		a.mu.RUnlock()
		require.Nil(t, tracker)
	})

	t.Run("follow-up requires a confirmed new round", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		call := nextOpenCodeTestCall()
		peer.sendUpdate("root", openCodeLaunchCall(call, "explore", "Explore", "First"))
		peer.sendUpdate("root", openCodeLaunchResult(call, "child-a", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		events := peer.barrier(t)
		firstObs := openCodeJobObservations(events)
		require.NotEmpty(t, firstObs)
		firstWorkID := firstObs[0].WorkID

		// An explicit follow-up call/result alone cannot reopen the card or job.
		peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"call-follow","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Continue","prompt":"Second round","sessionID":"child-a"}}`)
		peer.sendUpdate("root", openCodeLaunchResult("call-follow", "child-a", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "completed"))
		afterFollow := peer.barrier(t)
		require.Empty(t, openCodeCardEvents(afterFollow))
		require.Empty(t, openCodeJobObservations(afterFollow))

		// The provider's running status confirms the new round.
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Explore", "interrupted"))
		events = peer.barrier(t)
		cards := openCodeCardEvents(events)
		require.Len(t, cards, 2)
		require.Equal(t, "running", cards[0].ToolStatus)
		require.Equal(t, "cancelled", cards[1].ToolStatus)
		require.Equal(t, "Continue", cards[0].NormalizedPayload.SubagentTask().Description)
		obs := openCodeJobObservations(events)
		require.Len(t, obs, 2)
		require.NotEqual(t, firstWorkID, obs[0].WorkID)
		require.Equal(t, obs[0].WorkID, obs[1].WorkID)
		require.Equal(t, streams.RunStateInterrupted, obs[1].State)
	})
}

func sendUnknownOpenCodeFollowUp(t *testing.T, peer openCodeWirePeer) {
	t.Helper()
	peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"call-unknown-follow","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Unknown","prompt":"Continue","sessionID":"child-missing"}}`)
	peer.sendUpdate("root", openCodeLaunchResult("call-unknown-follow", "child-missing", "running"))
}

func nextOpenCodeTestCall() string { return "call-explore" }
