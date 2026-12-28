package acp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func openCodeChildTextUpdate(root, parent, child string, depth int, title, text string) string {
	return openCodeChildUpdate(root, parent, child, depth, title,
		fmt.Sprintf(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":%q}}`, text))
}

func openCodeOutputEvents(events []AgentEvent) []AgentEvent {
	var chunks []AgentEvent
	for _, event := range events {
		if event.Type == streams.EventTypeBackgroundWorkOutput && event.BackgroundWorkOutput != nil {
			chunks = append(chunks, event)
		}
	}
	return chunks
}

func assertContiguousOpenCodeOutput(
	t *testing.T, events []AgentEvent, sessionID, cardID, workID string,
) string {
	t.Helper()
	var combined strings.Builder
	var expectedOffset int64
	for _, event := range events {
		chunk := event.BackgroundWorkOutput
		require.NotNil(t, chunk)
		require.Equal(t, sessionID, event.SessionID)
		require.Equal(t, sessionID, chunk.SessionID)
		require.Equal(t, cardID, event.ParentToolCallID)
		require.Equal(t, workID, chunk.WorkID)
		require.Equal(t, workID, chunk.RunID)
		require.Equal(t, "stdout", chunk.Stream)
		require.NotEmpty(t, chunk.Chunk)
		require.Equal(t, expectedOffset, chunk.Offset)
		expectedOffset += int64(len(chunk.Chunk))
		combined.WriteString(chunk.Chunk)
	}
	return combined.String()
}

// @covers AC-AGENTS-BACKGROUND-WORK-004.1
func TestOpenCodeChildOutputStreams(t *testing.T) {
	a := newOpenCodeChildTestAdapter(t, true)
	peer := openCodeChildWire(t, a)

	peer.sendUpdate("root", openCodeLaunchCall("call-check", "explore", "Check", "Inspect parser"))
	peer.sendUpdate("root", openCodeLaunchResult("call-check", "child-a", "running"))
	peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Check", "running"))

	peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", "The parser "))
	peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", "accepts empty input."))
	peer.sendChild(openCodeChildUpdate("root", "root", "child-a", 1, "Check",
		openCodeChildToolCallJSON("child-a", "root", 1, "Check", "child-a:read-1", "Read file", "read", `{"filePath":"a.txt"}`)))
	peer.sendChild(openCodeChildUpdate("root", "root", "child-a", 1, "Check",
		openCodeChildToolResultJSON("child-a", "root", 1, "Check", "child-a:read-1", "ok")))
	peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", "Checking "))
	peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", "callers next."))
	peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Check", "completed"))

	events := peer.barrier(t)
	cards := openCodeCardEvents(events)
	require.NotEmpty(t, cards)
	cardID := cards[0].ToolCallID
	require.NotNil(t, cards[0].NormalizedPayload.BackgroundWork())
	require.NotNil(t, cards[0].NormalizedPayload.BackgroundWork().Capabilities)
	require.Equal(t, "events_only", cards[0].NormalizedPayload.BackgroundWork().Capabilities.Discovery)
	require.Equal(t, "stream", cards[0].NormalizedPayload.BackgroundWork().Capabilities.Output)
	require.True(t, cards[0].NormalizedPayload.BackgroundWork().Capabilities.Transcript)

	observations := openCodeJobObservations(events)
	require.GreaterOrEqual(t, len(observations), 2)
	workID := observations[0].WorkID
	require.Equal(t, "events_only", observations[0].Capabilities.Discovery)
	require.Equal(t, "stream", observations[0].Capabilities.Output)
	require.True(t, observations[0].Capabilities.Transcript)
	require.False(t, observations[0].Capabilities.Parentage)
	require.False(t, observations[0].Capabilities.ReasoningSummary)
	require.False(t, observations[0].Capabilities.AttributableUsage)
	require.Empty(t, observations[0].Capabilities.Actions)

	firstRunningIdx, firstChunkIdx, lastChunkIdx, terminalIdx := -1, -1, -1, -1
	for i, event := range events {
		if event.BackgroundWork != nil && event.BackgroundWork.State == streams.RunStateRunning && firstRunningIdx == -1 {
			firstRunningIdx = i
		}
		if event.Type == streams.EventTypeBackgroundWorkOutput {
			if firstChunkIdx == -1 {
				firstChunkIdx = i
			}
			lastChunkIdx = i
		}
		if event.BackgroundWork != nil && event.BackgroundWork.State == streams.RunStateCompleted {
			terminalIdx = i
		}
	}
	require.GreaterOrEqual(t, firstRunningIdx, 0)
	require.Greater(t, firstChunkIdx, firstRunningIdx)
	require.Greater(t, terminalIdx, lastChunkIdx)

	chunks := openCodeOutputEvents(events)
	require.Len(t, chunks, 2, "small deltas before and after the tool frame should combine")
	combined := assertContiguousOpenCodeOutput(t, chunks, "root", cardID, workID)
	require.Equal(t, "The parser accepts empty input.\n\nChecking callers next.", combined)

	lastCard := cards[len(cards)-1]
	require.Equal(t, "The parser accepts empty input.Checking callers next.", lastCard.NormalizedPayload.SubagentTask().ResultText)
}

// @covers AC-AGENTS-BACKGROUND-WORK-004.1
func TestOpenCodeChildOutputBoundaries(t *testing.T) {
	t.Run("tool separators preserve paragraph boundaries", testOpenCodeChildOutputToolSeparators)

	t.Run("first frame chunk emits running before chunk and flushes on newline", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)

		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-nl", 1, "Check", "hel"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-nl", 1, "Check", "lo"))
		events := peer.barrier(t)
		require.Empty(t, openCodeOutputEvents(events), "short line without newline stays buffered")
		obs := openCodeJobObservations(events)
		require.Len(t, obs, 1)
		require.Equal(t, streams.RunStateRunning, obs[0].State)

		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-nl", 1, "Check", "\n"))
		events = peer.barrier(t)
		chunks := openCodeOutputEvents(events)
		require.Len(t, chunks, 1)
		require.Equal(t, "hello\n", assertContiguousOpenCodeOutput(t, chunks, "root", "child-nl", obs[0].WorkID))
	})

	t.Run("buffer exceeding 1 KiB without newline flushes immediately", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-big", 1, "Check", "running"))
		events := peer.barrier(t)
		workID := openCodeJobObservations(events)[0].WorkID

		partA := strings.Repeat("a", 600)
		partB := strings.Repeat("b", 500)
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-big", 1, "Check", partA))
		require.Empty(t, openCodeOutputEvents(peer.barrier(t)))

		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-big", 1, "Check", partB))
		chunks := openCodeOutputEvents(peer.barrier(t))
		require.Len(t, chunks, 1)
		require.Equal(t, partA+partB, assertContiguousOpenCodeOutput(t, chunks, "root", "child-big", workID))
	})

	t.Run("interrupt flushes buffered tail before terminal observation", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-int", 1, "Check", "running"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-int", 1, "Check", "last words"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-int", 1, "Check", "interrupted"))
		events := peer.barrier(t)
		workID := openCodeJobObservations(events)[0].WorkID

		chunkIdx, terminalIdx := -1, -1
		for i, event := range events {
			if event.Type == streams.EventTypeBackgroundWorkOutput {
				chunkIdx = i
			}
			if event.BackgroundWork != nil && event.BackgroundWork.State == streams.RunStateInterrupted {
				terminalIdx = i
			}
		}
		require.GreaterOrEqual(t, chunkIdx, 0)
		require.Greater(t, terminalIdx, chunkIdx)
		chunks := openCodeOutputEvents(events)
		require.Len(t, chunks, 1)
		require.Equal(t, "last words", assertContiguousOpenCodeOutput(t, chunks, "root", "child-int", workID))
	})

	t.Run("adapter close flushes a buffered short line", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-close", 1, "Check", "running"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-close", 1, "Check", "last words"))
		events := peer.barrier(t)
		require.Empty(t, openCodeOutputEvents(events))

		require.NoError(t, a.Close())
		for event := range a.Updates() {
			events = append(events, event)
		}
		chunks := openCodeOutputEvents(events)
		require.Len(t, chunks, 1)
		workID := openCodeJobObservations(events)[0].WorkID
		require.Equal(t, "last words", assertContiguousOpenCodeOutput(t, chunks, "root", "child-close", workID))
	})

	t.Run("session replacement flushes buffered tail before unknown observation", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendChild(openCodeChildStatus("root", "root", "child-ret", 1, "Check", "running"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-ret", 1, "Check", "before replace"))
		events := peer.barrier(t)
		workID := openCodeJobObservations(events)[0].WorkID
		require.Empty(t, openCodeOutputEvents(events))

		a.mu.Lock()
		retired := a.advanceNativeGenerationLocked("new-root")
		a.sessionID = "new-root"
		a.mu.Unlock()

		require.Len(t, retired, 2)
		require.Equal(t, streams.EventTypeBackgroundWorkOutput, retired[0].Type)
		require.Equal(t, "before replace", assertContiguousOpenCodeOutput(t, retired[:1], "new-root", "child-ret", workID))
		require.NotNil(t, retired[1].BackgroundWork)
		require.Equal(t, streams.RunStateUnknown, retired[1].BackgroundWork.State)
		require.Equal(t, "new-root", retired[1].SessionID)
		require.Equal(t, "new-root", retired[1].BackgroundWork.SessionID)
	})

	t.Run("follow-up round restarts offsets with a new work ID", func(t *testing.T) {
		a := newOpenCodeChildTestAdapter(t, true)
		peer := openCodeChildWire(t, a)
		peer.sendUpdate("root", openCodeLaunchCall("call-round", "explore", "Check", "Round 1"))
		peer.sendUpdate("root", openCodeLaunchResult("call-round", "child-r", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-r", 1, "Check", "running"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-r", 1, "Check", "round one"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-r", 1, "Check", "completed"))
		firstEvents := peer.barrier(t)
		firstWorkID := openCodeJobObservations(firstEvents)[0].WorkID
		firstChunks := openCodeOutputEvents(firstEvents)
		require.Len(t, firstChunks, 1)
		require.Equal(t, "round one", assertContiguousOpenCodeOutput(t, firstChunks, "root", "call-round", firstWorkID))

		peer.sendUpdate("root", `{"sessionUpdate":"tool_call","toolCallId":"call-round-2","name":"subagent","kind":"think","title":"subagent","status":"pending","rawInput":{"agent":"explore","description":"Check","prompt":"Round 2","sessionID":"child-r"}}`)
		peer.sendUpdate("root", openCodeLaunchResult("call-round-2", "child-r", "running"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-r", 1, "Check", "running"))
		peer.sendChild(openCodeChildTextUpdate("root", "root", "child-r", 1, "Check", "round two"))
		peer.sendChild(openCodeChildStatus("root", "root", "child-r", 1, "Check", "completed"))
		secondEvents := peer.barrier(t)
		secondWorkID := openCodeJobObservations(secondEvents)[0].WorkID
		require.NotEqual(t, firstWorkID, secondWorkID)
		secondChunks := openCodeOutputEvents(secondEvents)
		require.Len(t, secondChunks, 1)
		require.Equal(t, int64(0), secondChunks[0].BackgroundWorkOutput.Offset)
		require.Equal(t, "round two", assertContiguousOpenCodeOutput(t, secondChunks, "root", "call-round", secondWorkID))
	})
}

func testOpenCodeChildOutputToolSeparators(t *testing.T) {
	for _, test := range []struct {
		name, before, expected string
	}{
		{name: "one trailing newline", before: "café\n", expected: "café\n\nnext"},
		{name: "two trailing newlines", before: "café\n\n", expected: "café\n\nnext"},
		{name: "tool before text", expected: "next"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newOpenCodeChildTestAdapter(t, true)
			peer := openCodeChildWire(t, a)
			peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Check", "running"))
			if test.before != "" {
				peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", test.before))
			}
			peer.sendChild(openCodeChildUpdate("root", "root", "child-a", 1, "Check",
				openCodeChildToolCallJSON("child-a", "root", 1, "Check", "child-a:read-1", "Read file", "read", `{"filePath":"a.txt"}`)))
			peer.sendChild(openCodeChildTextUpdate("root", "root", "child-a", 1, "Check", "next"))
			peer.sendChild(openCodeChildStatus("root", "root", "child-a", 1, "Check", "completed"))
			events := peer.barrier(t)
			workID := openCodeJobObservations(events)[0].WorkID
			chunks := openCodeOutputEvents(events)
			require.Equal(t, test.expected, assertContiguousOpenCodeOutput(t, chunks, "root", "child-a", workID))
		})
	}
}
