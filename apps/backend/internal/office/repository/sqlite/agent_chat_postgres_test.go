package sqlite_test

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestPostgresOfficeAgentChatFirstSendAndReplay(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newAuthorProviderRepo(t, db)
	ctx := t.Context()
	_, err := repo.ExecRaw(ctx, `INSERT INTO workspaces
 (id,name,office_workflow_id,created_at,updated_at) VALUES ('w','Office','office',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	require.NoError(t, err)

	msg, err := repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "send", "Hello", "")
	require.NoError(t, err)
	replay, err := repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "send", "Hello", "")
	require.NoError(t, err)
	require.Equal(t, msg.ID, replay.ID)
	created, err := repo.SaveAgentChatReply(ctx, msg.TaskID, "a", "turn", "Hi")
	require.NoError(t, err)
	require.True(t, created)
	page, err := repo.AgentChatHistory(ctx, "w", "a", "")
	require.NoError(t, err)
	require.Len(t, page.Messages, 2)
	require.Equal(t, msg.ID, page.Messages[0].ID)
	require.Equal(t, "Hi", page.Messages[1].Body)
}
