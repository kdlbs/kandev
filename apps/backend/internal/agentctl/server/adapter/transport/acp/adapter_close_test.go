package acp

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestAdapterCloseUnblocksDirectUpdateSender(t *testing.T) {
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	a := NewAdapter(&shared.Config{AgentID: "close-test", WorkDir: t.TempDir()}, log)
	for index := 0; index < cap(a.updatesCh); index++ {
		a.updatesCh <- AgentEvent{Type: streams.EventTypeReasoning}
	}

	senderDone := make(chan struct{})
	go func() {
		a.sendUpdate(AgentEvent{Type: streams.EventTypeReasoning})
		close(senderDone)
	}()

	if err := a.Close(); err != nil {
		t.Fatalf("close adapter: %v", err)
	}
	select {
	case <-senderDone:
	case <-time.After(2 * time.Second):
		t.Fatal("direct sendUpdate caller remained blocked during close")
	}
}

func TestAdapterCloseWithPendingOpenCodeOutput(t *testing.T) {
	for _, full := range []bool{false, true} {
		name := "space available"
		if full {
			name = "full queue"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := newTestAdapter()
				t.Cleanup(func() { require.NoError(t, a.Close()) })
				child := &openCodeChild{rootSessionID: "root", cardID: "card", workID: "job"}
				a.openCodeChildren = &openCodeChildTracker{children: map[string]*openCodeChild{"child": child}}
				_, emitted := child.output.append(child, "pending child tail")
				require.False(t, emitted)

				if full {
					for range cap(a.updatesCh) {
						a.updatesCh <- AgentEvent{Type: streams.EventTypeReasoning}
					}
				}
				require.NoError(t, a.Close())

				var events []AgentEvent
				for event := range a.Updates() {
					events = append(events, event)
				}
				if full {
					require.Len(t, events, cap(a.updatesCh))
					for _, event := range events {
						require.Equal(t, streams.EventTypeReasoning, event.Type)
					}
					return
				}
				require.Len(t, events, 1)
				require.Equal(t, streams.EventTypeBackgroundWorkOutput, events[0].Type)
				require.Equal(t, "job", events[0].BackgroundWorkOutput.WorkID)
				require.Equal(t, "pending child tail", events[0].BackgroundWorkOutput.Chunk)
			})
		})
	}
}
