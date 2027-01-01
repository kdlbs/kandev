package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-RETAINED-DETAIL-STORAGE-002.1
func TestMessageIndexFootprintPostgresPlans(t *testing.T) {
	repo := openPostgresRepo(t)
	seedIndexFootprintFixture(t, repo)
	ctx := context.Background()
	driver := repo.db.DriverName()
	base := indexFootprintBaseTime()

	toolQuery, toolArgs := toolCallMessageQuery(driver, indexFootprintSessionID, indexFootprintToolCallID)
	plan := postgresQueryPlan(t, repo, toolQuery, toolArgs...)
	requireQueryPlanIndex(t, "tool", plan, messageToolCallIndexName)
	toolMessage, err := repo.GetMessageByToolCallID(ctx, indexFootprintSessionID, indexFootprintToolCallID)
	require.NoError(t, err)
	require.Equal(t, indexFootprintToolMessageID, toolMessage.ID)

	plan = postgresQueryPlan(
		t, repo, permissionMessageIdentityQuery(driver),
		indexFootprintTaskID, indexFootprintSessionID,
		indexFootprintRequestID, indexFootprintPermissionPending,
	)
	if strings.Contains(plan, "Seq Scan on task_session_messages") {
		t.Fatalf("permission query plans a sequential scan:\n%s", plan)
	}
	if !strings.Contains(plan, "Index Scan") && !strings.Contains(plan, "Bitmap Index Scan") {
		t.Fatalf("permission query plan does not use an index:\n%s", plan)
	}
	permissionMessage, err := repo.GetPermissionMessageByIdentity(
		ctx, indexFootprintTaskID, indexFootprintSessionID,
		indexFootprintRequestID, indexFootprintPermissionPending,
	)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPermissionMessageID, permissionMessage.ID)

	sessionPendingQuery, sessionPendingArgs := pendingSessionMessageQuery(
		driver, indexFootprintSessionID, indexFootprintPendingID,
	)
	plan = postgresQueryPlan(t, repo, sessionPendingQuery, sessionPendingArgs...)
	requireQueryPlanIndex(t, "session pending", plan, messagePendingIndexName)
	pendingMessage, err := repo.GetMessageByPendingID(ctx, indexFootprintSessionID, indexFootprintPendingID)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPendingMessageID, pendingMessage.ID)

	plan = postgresQueryPlan(t, repo, findMessagesByPendingIDQuery(driver), indexFootprintPendingID)
	requireQueryPlanIndex(t, "pending lookup", plan, messagePendingLookupIndexName)
	pendingMessages, err := repo.FindMessagesByPendingID(ctx, indexFootprintPendingID)
	require.NoError(t, err)
	require.Equal(t, []string{indexFootprintPendingMessageID}, messageIDs(pendingMessages))

	plan = postgresQueryPlan(
		t, repo, pendingQuestionMessageQuery(driver),
		indexFootprintSessionID, indexFootprintPendingID, indexFootprintQuestionID,
	)
	requireQueryPlanIndexChoice(t, "pending question", plan, messagePendingIndexName, messagePendingLookupIndexName)
	questionMessage, err := repo.FindMessageByPendingIDAndQuestion(
		ctx, indexFootprintSessionID, indexFootprintPendingID, indexFootprintQuestionID,
	)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPendingMessageID, questionMessage.ID)

	plan = postgresQueryPlan(
		t, repo, clarificationClaimQuery(driver), base,
		indexFootprintPendingID, indexFootprintPendingID,
	)
	requireQueryPlanIndex(t, "clarification claim", plan, messagePendingLookupIndexName)
	requireQueryPlanIndex(t, "clarification claim", plan, "idx_messages_clarification_bundle")
	interactionQuery, interactionArgs := buildPendingInteractionQuery(driver, models.PendingInteractionFilter{
		SessionIDs: []string{indexFootprintSessionID},
	})
	plan = postgresQueryPlan(t, repo, interactionQuery, interactionArgs...)
	requireQueryPlanIndex(t, "pending interaction join", plan, "idx_messages_clarification_bundle")
	interactions, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		SessionIDs: []string{indexFootprintSessionID},
	})
	require.NoError(t, err)
	require.Len(t, interactions, 7)

	plan = postgresQueryPlan(t, repo, listMessagesByTurnIDQuery, indexFootprintTurnID)
	requireQueryPlanIndex(t, "turn", plan, "idx_messages_turn_id")
	turnMessages, err := repo.ListMessagesByTurnID(ctx, indexFootprintTurnID)
	require.NoError(t, err)
	require.Len(t, turnMessages, indexFootprintRowsPerSession)
	require.Equal(t, "msg-1-0000", turnMessages[0].ID)
	require.Equal(t, "msg-1-0299", turnMessages[len(turnMessages)-1].ID)

	for _, tc := range []struct {
		name    string
		opts    models.ListMessagesOptions
		index   string
		wantIDs []string
	}{
		{
			name:    "user prompt",
			opts:    models.ListMessagesOptions{Limit: 10, Sort: "desc", AuthorType: "user"},
			index:   messagePromptUserOrderIndexName,
			wantIDs: []string{"msg-1-0242", "msg-1-0182", "msg-1-0122", "msg-1-0062", "msg-1-0002"},
		},
		{
			name:    "user prompt list",
			opts:    models.ListMessagesOptions{Limit: 10, Sort: "desc", AuthorTypes: []string{"user"}},
			index:   messagePromptUserOrderIndexName,
			wantIDs: []string{"msg-1-0242", "msg-1-0182", "msg-1-0122", "msg-1-0062", "msg-1-0002"},
		},
		{
			name:  "agent page",
			opts:  models.ListMessagesOptions{Limit: 10, Sort: "desc", AuthorType: "agent"},
			index: messagePromptOrderIndexName,
			wantIDs: []string{
				"msg-1-0299", "msg-1-0298", "msg-1-0297", "msg-1-0296", "msg-1-0295",
				"msg-1-0294", "msg-1-0293", "msg-1-0292", "msg-1-0291", "msg-1-0290",
			},
		},
		{
			name:  "mixed pages",
			opts:  models.ListMessagesOptions{Limit: 10, Sort: "desc", AuthorTypes: []string{"user", "agent"}},
			index: messagePromptOrderIndexName,
			wantIDs: []string{
				"msg-1-0299", "msg-1-0298", "msg-1-0297", "msg-1-0296", "msg-1-0295",
				"msg-1-0294", "msg-1-0293", "msg-1-0292", "msg-1-0291", "msg-1-0290",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args := buildListMessagesQuery(
				driver, indexFootprintSessionID, tc.opts, nil, "", "DESC", tc.opts.Limit,
			)
			pagePlan := postgresQueryPlan(t, repo, query, args...)
			requireQueryPlanIndex(t, tc.name, pagePlan, tc.index)
			if strings.Contains(pagePlan, "Sort") {
				t.Fatalf("%s plans a sort:\n%s", tc.name, pagePlan)
			}
			messages, _, err := repo.ListMessagesPaginated(ctx, indexFootprintSessionID, tc.opts)
			require.NoError(t, err)
			require.Equal(t, tc.wantIDs, messageIDs(messages))
		})
	}
}
