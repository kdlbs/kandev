package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestSessionNoticeProjectionKeepsIndependentOccurrences(t *testing.T) {
	for name, open := range map[string]func(*testing.T) *Repository{
		"sqlite": newRepoForSessionTests, "postgres": openPostgresRepo,
	} {
		t.Run(name, func(t *testing.T) {
			repo := open(t)
			seedCopilotSkillBudgetSession(t, repo)
			ctx := context.Background()
			firstAt := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
			first := sessionNoticeTestReceipt(t, 1, firstAt)
			second := sessionNoticeTestReceipt(t, 2, firstAt.Add(time.Second))
			for _, receipt := range []*models.AgentDeliveryEvent{first, second, first} {
				_, err := repo.ReceiveAgentDeliveryEvent(ctx, receipt, receipt.Sequence)
				require.NoError(t, err)
				_, err = repo.ProjectAgentDeliveryEvent(ctx, receipt, copilotManagedPluginsDeliveryEffect(receipt))
				require.NoError(t, err)
			}

			notices, err := repo.ListTaskSessionNotices(ctx, first.SessionID)
			require.NoError(t, err)
			require.Len(t, notices, 2)
			require.NotEqual(t, notices[0].Key, notices[1].Key)
			require.Equal(t, notices[0].SessionNotice, notices[1].SessionNotice)
			require.Equal(t, "MCP server unavailable", notices[0].Title)
		})
	}
}

func sessionNoticeTestReceipt(t *testing.T, sequence int64, at time.Time) *models.AgentDeliveryEvent {
	t.Helper()
	receipt := copilotSkillBudgetDeliveryEvent(t, sequence, at, copilotSkillBudgetFirstText)
	receipt.EventType = "session_notice"
	receipt.Payload = []byte(`{"type":"session_notice","session_notice":{"agent_type":"copilot-acp","severity":"warning","title":"MCP server unavailable","description":"Continuing without it."}}`)
	return receipt
}
