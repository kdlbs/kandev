package process

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestToolImagesJournalCapacity(t *testing.T) {
	for _, limit := range []int64{deliverylimits.MaxEventBytes, 128 << 10} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			manager := newAllToolManager(t, limit)
			data := strings.Repeat("A", 1868584)
			forwardAllToolUpdates(manager, adapter.AgentEvent{Type: streams.EventTypeMessageChunk, ProtocolMessageID: "image", ContentBlocks: []streams.ContentBlock{{Type: "image", Data: data, MimeType: "image/png"}}}, adapter.AgentEvent{Type: streams.EventTypeComplete})
			events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
			require.NoError(t, err)
			require.Len(t, events, 2)
			var event streams.AgentEvent
			require.NoError(t, json.Unmarshal(events[0].Payload, &event))
			require.Len(t, event.ContentBlocks, 1)
			if limit == deliverylimits.MaxEventBytes {
				require.Equal(t, data, event.ContentBlocks[0].Data)
			} else {
				require.Empty(t, event.ContentBlocks[0].Data)
			}
		})
	}
}
