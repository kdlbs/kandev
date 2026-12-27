package codexappserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/pkg/codexappserver"
)

func TestStaleTurnUsageDoesNotMarkResumedThreadBusy(t *testing.T) {
	a := NewAdapter(&shared.Config{}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.threadID = "root"
	a.handleNotification(context.Background(), codexappserver.NotificationTokenUsage,
		json.RawMessage(`{"threadId":"root","turnId":"historical-turn"}`))
	if a.turnID != "" || a.promptPending {
		t.Fatalf("idle thread became busy: turn=%q pending=%v", a.turnID, a.promptPending)
	}
}
