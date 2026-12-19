package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

func TestLateSubagentFallbackOwnership(t *testing.T) {
	t.Run("message buffers coalescing and protocol appends preserve child owner", func(t *testing.T) {
		mgr, eventBus := createTestManagerWithTracking()
		execution := createTestExecution("exec-fallback", "task-fallback", "session-fallback")
		require.NoError(t, mgr.executionStore.Add(execution))
		t.Cleanup(func() { mgr.closeStreamCoalescer(execution) })

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "late child\n", ParentToolCallID: "launch",
		})
		messages := streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 1)
		require.Equal(t, "launch", messages[0].Data.ParentToolCallID)
		require.False(t, messages[0].Data.IsAppend)
		childID := messages[0].Data.MessageID

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "child more\n", ParentToolCallID: "launch",
		})
		mgr.flushStreamCoalescer(execution)
		messages = streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 2)
		require.Equal(t, childID, messages[1].Data.MessageID)
		require.True(t, messages[1].Data.IsAppend)
		require.Equal(t, "launch", messages[1].Data.ParentToolCallID)

		// A buffered child fragment must flush with its owner before root text opens
		// a separate segment.
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "child partial no newline", ParentToolCallID: "launch",
		})
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "root line\n",
		})
		mgr.flushStreamCoalescer(execution)
		messages = streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 4)
		require.Equal(t, childID, messages[2].Data.MessageID)
		require.True(t, messages[2].Data.IsAppend)
		require.Equal(t, "launch", messages[2].Data.ParentToolCallID)
		require.Equal(t, "child partial no newline", messages[2].Data.Text)
		rootID := messages[3].Data.MessageID
		require.NotEqual(t, childID, rootID)
		require.False(t, messages[3].Data.IsAppend)
		require.Empty(t, messages[3].Data.ParentToolCallID)
		require.Equal(t, "root line\n", messages[3].Data.Text)

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "root more\n",
		})
		mgr.flushStreamCoalescer(execution)
		messages = streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 5)
		require.Equal(t, rootID, messages[4].Data.MessageID)
		require.True(t, messages[4].Data.IsAppend)
		require.Empty(t, messages[4].Data.ParentToolCallID)

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "child protocol\n", ParentToolCallID: "launch", ProtocolMessageID: "native",
		})
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "root protocol\n", ProtocolMessageID: "native",
		})
		mgr.flushStreamCoalescer(execution)
		messages = streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 7)
		childProtocolID := messages[5].Data.MessageID
		require.NotEqual(t, rootID, childProtocolID)
		require.NotEqual(t, messages[6].Data.MessageID, childProtocolID)
		require.False(t, messages[5].Data.IsAppend)
		require.False(t, messages[6].Data.IsAppend)
		require.Equal(t, "launch", messages[5].Data.ParentToolCallID)
		require.Empty(t, messages[6].Data.ParentToolCallID)

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: " child protocol appended", ParentToolCallID: "launch", ProtocolMessageID: "native",
		})
		mgr.flushStreamCoalescer(execution)
		messages = streamEventsOfType(eventBus, "message_streaming")
		require.Len(t, messages, 8)
		require.Equal(t, childProtocolID, messages[7].Data.MessageID)
		require.True(t, messages[7].Data.IsAppend)
		require.Equal(t, "launch", messages[7].Data.ParentToolCallID)
	})

	t.Run("reasoning buffers coalescing and protocol appends preserve child owner", func(t *testing.T) {
		mgr, eventBus := createTestManagerWithTracking()
		execution := createTestExecution("exec-reasoning-fallback", "task-fallback", "session-fallback")
		require.NoError(t, mgr.executionStore.Add(execution))
		t.Cleanup(func() { mgr.closeStreamCoalescer(execution) })

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: "late thought\n", ParentToolCallID: "launch",
		})
		thinking := streamEventsOfType(eventBus, thinkingStreamingEventType)
		require.Len(t, thinking, 1)
		require.Equal(t, "launch", thinking[0].Data.ParentToolCallID)
		require.False(t, thinking[0].Data.IsAppend)
		childID := thinking[0].Data.MessageID

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: " child thought partial", ParentToolCallID: "launch",
		})
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: "root thought\n",
		})
		mgr.flushStreamCoalescer(execution)
		thinking = streamEventsOfType(eventBus, thinkingStreamingEventType)
		require.Len(t, thinking, 3)
		require.Equal(t, childID, thinking[1].Data.MessageID)
		require.True(t, thinking[1].Data.IsAppend)
		require.Equal(t, "launch", thinking[1].Data.ParentToolCallID)
		require.Equal(t, "child thought partial", thinking[1].Data.Text)
		require.NotEqual(t, childID, thinking[2].Data.MessageID)
		require.False(t, thinking[2].Data.IsAppend)
		require.Empty(t, thinking[2].Data.ParentToolCallID)
		require.Equal(t, "root thought\n", thinking[2].Data.Text)

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: "child reason protocol\n", ParentToolCallID: "launch", ProtocolMessageID: "thought",
		})
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: "root reason protocol\n", ProtocolMessageID: "thought",
		})
		mgr.flushStreamCoalescer(execution)
		thinking = streamEventsOfType(eventBus, thinkingStreamingEventType)
		require.Len(t, thinking, 5)
		childProtocolID := thinking[3].Data.MessageID
		require.NotEqual(t, thinking[4].Data.MessageID, childProtocolID)
		require.False(t, thinking[3].Data.IsAppend)
		require.False(t, thinking[4].Data.IsAppend)
		require.Equal(t, "launch", thinking[3].Data.ParentToolCallID)
		require.Empty(t, thinking[4].Data.ParentToolCallID)

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: " child thought appended", ParentToolCallID: "launch", ProtocolMessageID: "thought",
		})
		mgr.flushStreamCoalescer(execution)
		thinking = streamEventsOfType(eventBus, thinkingStreamingEventType)
		require.Len(t, thinking, 6)
		require.Equal(t, childProtocolID, thinking[5].Data.MessageID)
		require.True(t, thinking[5].Data.IsAppend)
		require.Equal(t, "launch", thinking[5].Data.ParentToolCallID)
	})

	t.Run("buffer flush preserves message and reasoning owners", func(t *testing.T) {
		mgr, eventBus := createTestManagerWithTracking()
		execution := createTestExecution("exec-flush-fallback", "task-fallback", "session-fallback")
		require.NoError(t, mgr.executionStore.Add(execution))
		t.Cleanup(func() { mgr.closeStreamCoalescer(execution) })

		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: "message_chunk", Text: "child flush message", ParentToolCallID: "launch",
		})
		mgr.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: agentEventReasoning, ReasoningText: "child flush reasoning", ParentToolCallID: "launch",
		})
		mgr.flushMessageBuffer(execution, execution.promptGenerationSnapshot(), "")
		mgr.flushStreamCoalescer(execution)

		messages := streamEventsOfType(eventBus, "message_streaming")
		require.NotEmpty(t, messages)
		lastMessage := messages[len(messages)-1]
		require.Equal(t, "child flush message", lastMessage.Data.Text)
		require.Equal(t, "launch", lastMessage.Data.ParentToolCallID)
		thinking := streamEventsOfType(eventBus, thinkingStreamingEventType)
		require.NotEmpty(t, thinking)
		lastThinking := thinking[len(thinking)-1]
		require.Equal(t, "child flush reasoning", lastThinking.Data.Text)
		require.Equal(t, "launch", lastThinking.Data.ParentToolCallID)
	})
}
