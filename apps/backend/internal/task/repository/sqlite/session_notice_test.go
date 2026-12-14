package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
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
			for _, sequence := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 1} {
				receipt := sessionNoticeTestReceipt(t, sequence, firstAt)
				_, err := repo.ReceiveAgentDeliveryEvent(ctx, receipt, receipt.Sequence)
				require.NoError(t, err)
				_, err = repo.ProjectAgentDeliveryEvent(ctx, receipt, copilotManagedPluginsDeliveryEffect(receipt))
				require.NoError(t, err)
			}

			notices, err := repo.ListTaskSessionNotices(ctx, copilotSkillBudgetSessionID)
			require.NoError(t, err)
			require.Len(t, notices, 10)
			require.Equal(t, "receipt:copilot-skill-budget-stream:0000000000000000001", notices[0].Key)
			require.Equal(t, "receipt:copilot-skill-budget-stream:0000000000000000010", notices[9].Key)
			require.Equal(t, notices[0].SessionNotice, notices[9].SessionNotice)
			require.Equal(t, "MCP server unavailable", notices[0].Title)
			bySession, err := repo.ListTaskSessionNoticesBySession(ctx, []string{copilotSkillBudgetSessionID, "other-session"})
			require.NoError(t, err)
			require.Equal(t, map[string][]models.SessionNotice{copilotSkillBudgetSessionID: notices}, bySession)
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
