package inbox

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestListHiddenChunksRecoveryKeys(t *testing.T) {
	now := time.Now().UTC()
	wake := now.Add(time.Hour)
	reader := &readerStub{}
	store := &sidecarStub{}
	for i := 0; i < inboxIDChunkSize+1; i++ {
		key := fmt.Sprintf("block-%03d", i)
		reader.blocks = append(reader.blocks, models.WorkspaceRecoveryBlockSummary{
			BlockID: key, TaskID: "task-" + key, CreatedAt: now.Add(time.Duration(i) * time.Second),
		})
		store.entries = append(store.entries, models.InboxItemSidecar{
			UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindRecovery,
			Key: key, State: models.InboxItemSidecarSnoozed, SnoozeUntil: &wake,
		})
	}

	got := NewService(reader, store).ListView(context.Background(), "workspace", "user", hiddenView)
	if got.Sources["recovery"].Status != "ok" || len(got.Items) != inboxIDChunkSize+1 {
		t.Fatalf("hidden recovery source = %d rows, status %q; want %d rows and ok", len(got.Items), got.Sources["recovery"].Status, inboxIDChunkSize+1)
	}
	if len(reader.recoveryBatchSizes) != 2 || reader.recoveryBatchSizes[0] != inboxIDChunkSize || reader.recoveryBatchSizes[1] != 1 {
		t.Fatalf("recovery key batches = %v, want [%d 1]", reader.recoveryBatchSizes, inboxIDChunkSize)
	}
}
