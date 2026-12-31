package lifecycle

import (
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestStreamEventTime(t *testing.T) {
	receipt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	t.Run("age to event time", func(t *testing.T) {
		require.Equal(t, receipt.Add(-3*time.Hour), streamEventTimeFor(receipt, (3*time.Hour).Milliseconds()))
		require.Equal(t, receipt, streamEventTimeFor(receipt, time.Second.Milliseconds()))
		require.Equal(t, receipt, streamEventTimeFor(receipt, 0))
		require.Equal(t, receipt, streamEventTimeFor(receipt, -5000))
		require.Equal(t, receipt, streamEventTimeFor(receipt, 1999))
		require.Equal(t, receipt.Add(-2*time.Second), streamEventTimeFor(receipt, 2000))
		huge := streamEventTimeFor(receipt, int64(1)<<62)
		require.False(t, huge.After(receipt), "a wrong age cannot create a future time")
	})

	t.Run("strictly increasing within one connection", func(t *testing.T) {
		processor := &streamEventProcessor{}
		old := processor.stampEventTime(agentctl.AgentEvent{DeliveryAgeMS: (3 * time.Hour).Milliseconds()}, receipt)
		recent := processor.stampEventTime(agentctl.AgentEvent{DeliveryAgeMS: 1000}, receipt)
		fresh := processor.stampEventTime(agentctl.AgentEvent{}, receipt)
		require.Equal(t, receipt.Add(-3*time.Hour), old.EventTime)
		require.Equal(t, receipt, recent.EventTime)
		require.Equal(t, recent.EventTime.Add(time.Microsecond), fresh.EventTime)
		require.True(t, old.EventTime.Before(recent.EventTime))
		require.True(t, recent.EventTime.Before(fresh.EventTime))
	})

	t.Run("microsecond spacing within one connection", func(t *testing.T) {
		processor := &streamEventProcessor{}
		firstReceipt := receipt.Add(123456789 * time.Nanosecond)
		first := processor.stampEventTime(agentctl.AgentEvent{}, firstReceipt)
		second := processor.stampEventTime(agentctl.AgentEvent{}, firstReceipt.Add(100*time.Nanosecond))
		require.True(t, second.EventTime.Sub(first.EventTime) >= time.Microsecond,
			"events in one microsecond must be raised by at least one microsecond: first=%v second=%v",
			first.EventTime, second.EventTime)
		require.True(t, second.EventTime.Truncate(time.Microsecond).After(first.EventTime.Truncate(time.Microsecond)))
	})

	t.Run("durable payload does not include age", func(t *testing.T) {
		execution := &AgentExecution{
			ID: "exec-1", TaskID: "task-1", SessionID: "session-1",
			DeliveryMode: DurableDeliveryV1, DeliveryStreamID: "stream-1",
			DeliveryIncarnationID: "incarnation-1", DeliveryHarnessGeneration: 1,
		}
		base := agentctl.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "hello",
			DeliveryStreamID: "stream-1", DeliveryIncarnationID: "incarnation-1",
			DeliveryHarnessGeneration: 1, DeliverySequence: 1, ProtocolMessageID: "message-1",
		}
		old := base
		old.DeliveryAgeMS = (3 * time.Hour).Milliseconds()
		old.EventTime = receipt.Add(-3 * time.Hour)
		fresh := base
		fresh.DeliveryAgeMS = 1000
		fresh.EventTime = receipt

		oldDurable := durableAgentEvent(execution, old)
		freshDurable := durableAgentEvent(execution, fresh)
		require.Equal(t, oldDurable.Payload, freshDurable.Payload,
			"replay age must not change the durable payload or its hash input")
		require.NotContains(t, string(oldDurable.Payload), "delivery_age_ms")
		require.Equal(t, old.EventTime, oldDurable.EventTime)
		require.Equal(t, fresh.EventTime, freshDurable.EventTime)
	})

	t.Run("recovered replay uses journal time capped at now", func(t *testing.T) {
		past := receipt.Add(-2 * time.Hour)
		require.Equal(t, past, recoveredDeliveryEventTime(past, receipt))
		require.Equal(t, receipt, recoveredDeliveryEventTime(receipt.Add(time.Hour), receipt))
		require.Equal(t, receipt, recoveredDeliveryEventTime(time.Time{}, receipt))
	})
}
