package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	dbpkg "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	indexFootprintSessionID           = "session-index-footprint-1"
	indexFootprintTaskID              = "task-index-footprint-1"
	indexFootprintTurnID              = "turn-index-footprint-1"
	indexFootprintToolCallID          = "tool-1-10"
	indexFootprintPendingID           = "pending-1-50"
	indexFootprintQuestionID          = "q1"
	indexFootprintRequestID           = "req-1-101"
	indexFootprintPermissionPending   = "perm-1-101"
	indexFootprintToolMessageID       = "msg-1-0010"
	indexFootprintPendingMessageID    = "msg-1-0050"
	indexFootprintPermissionMessageID = "msg-1-0101"
	indexFootprintRowsPerSession      = 300
	indexFootprintSessionCount        = 4
)

func indexFootprintBaseTime() time.Time {
	return time.Date(2026, 9, 5, 20, 0, 0, 0, time.UTC)
}

func seedIndexFootprintFixture(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	base := indexFootprintBaseTime()
	var workspaceID string
	require.NoError(t, repo.db.Get(&workspaceID, `SELECT id FROM workspaces ORDER BY created_at LIMIT 1`))
	for s := 0; s < indexFootprintSessionCount; s++ {
		taskID := fmt.Sprintf("task-index-footprint-%d", s)
		sessionID := fmt.Sprintf("session-index-footprint-%d", s)
		turnID := fmt.Sprintf("turn-index-footprint-%d", s)
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID}))
		require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
		require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
			ID: turnID, TaskSessionID: sessionID, TaskID: taskID,
			StartedAt: base, CreatedAt: base, UpdatedAt: base,
		}))
		userPromptSeq := 0
		for i := 0; i < indexFootprintRowsPerSession; i++ {
			messageType := "tool_call"
			metadata := fmt.Sprintf(`{"tool_call_id":"tool-%d-%d"}`, s, i)
			author := "agent"
			promptSeq := 0
			if i%50 == 0 {
				messageType = "clarification_request"
				metadata = fmt.Sprintf(`{"pending_id":"pending-%d-%d","question_id":"q1","status":"pending"}`, s, i)
			}
			if i%100 == 1 {
				messageType = "permission_request"
				metadata = fmt.Sprintf(
					`{"request_id":"req-%d-%d","pending_id":"perm-%d-%d","status":"pending"}`, s, i, s, i,
				)
			}
			if i%60 == 2 {
				author = "user"
				messageType = "message"
				metadata = "{}"
				userPromptSeq++
				promptSeq = userPromptSeq
			}
			_, err := repo.db.Exec(repo.db.Rebind(`
				INSERT INTO task_session_messages
					(id, task_session_id, task_id, turn_id, author_type, author_id, content,
					 requests_input, type, metadata, created_at, updated_at, prompt_seq)
				VALUES (?, ?, ?, ?, ?, '', 'fp', 0, ?, ?, ?, ?, ?)
			`),
				fmt.Sprintf("msg-%d-%04d", s, i), sessionID, taskID, turnID, author,
				messageType, metadata, base.Add(time.Duration(i)*time.Microsecond), base, promptSeq,
			)
			require.NoError(t, err)
		}
	}
	_, err := repo.db.Exec(`ANALYZE task_session_messages`)
	require.NoError(t, err)
}

func sqliteQueryPlan(t *testing.T, repo *Repository, query string, args ...interface{}) string {
	t.Helper()
	rows, err := repo.ro.Query(repo.ro.Rebind("EXPLAIN QUERY PLAN "+query), args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		lines = append(lines, detail)
	}
	require.NoError(t, rows.Err())
	return strings.Join(lines, "\n")
}

func postgresQueryPlan(t *testing.T, repo *Repository, query string, args ...interface{}) string {
	t.Helper()
	rows, err := repo.db.QueryxContext(
		context.Background(), repo.db.Rebind("EXPLAIN (COSTS OFF) "+query), args...,
	)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var lines []string
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		lines = append(lines, line)
	}
	require.NoError(t, rows.Err())
	return strings.Join(lines, "\n")
}

func requireQueryPlanIndex(t *testing.T, name, plan, index string) {
	t.Helper()
	if !strings.Contains(plan, index) {
		t.Fatalf("%s query plan does not use %s:\n%s", name, index, plan)
	}
}

func requireQueryPlanIndexChoice(t *testing.T, name, plan string, indexes ...string) {
	t.Helper()
	for _, index := range indexes {
		if strings.Contains(plan, index) {
			return
		}
	}
	t.Fatalf("%s query plan does not use any of %v:\n%s", name, indexes, plan)
}

// @covers AC-TASKS-RETAINED-DETAIL-STORAGE-002.1
func TestMessageIndexFootprintPlans(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedIndexFootprintFixture(t, repo)
	ctx := context.Background()
	driver := repo.db.DriverName()
	base := indexFootprintBaseTime()

	toolQuery, toolArgs := toolCallMessageQuery(driver, indexFootprintSessionID, indexFootprintToolCallID)
	plan := sqliteQueryPlan(t, repo, toolQuery, toolArgs...)
	requireQueryPlanIndex(t, "tool", plan, messageToolCallIndexName)
	toolMessage, err := repo.GetMessageByToolCallID(ctx, indexFootprintSessionID, indexFootprintToolCallID)
	require.NoError(t, err)
	require.Equal(t, indexFootprintToolMessageID, toolMessage.ID)

	plan = sqliteQueryPlan(
		t, repo, permissionMessageIdentityQuery(driver),
		indexFootprintTaskID, indexFootprintSessionID,
		indexFootprintRequestID, indexFootprintPermissionPending,
	)
	if strings.Contains(plan, "SCAN task_session_messages") {
		t.Fatalf("permission query plans a table scan:\n%s", plan)
	}
	requireQueryPlanIndex(t, "permission", plan, "USING")
	permissionMessage, err := repo.GetPermissionMessageByIdentity(
		ctx, indexFootprintTaskID, indexFootprintSessionID,
		indexFootprintRequestID, indexFootprintPermissionPending,
	)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPermissionMessageID, permissionMessage.ID)

	sessionPendingQuery, sessionPendingArgs := pendingSessionMessageQuery(
		driver, indexFootprintSessionID, indexFootprintPendingID,
	)
	plan = sqliteQueryPlan(t, repo, sessionPendingQuery, sessionPendingArgs...)
	requireQueryPlanIndex(t, "session pending", plan, messagePendingIndexName)
	pendingMessage, err := repo.GetMessageByPendingID(ctx, indexFootprintSessionID, indexFootprintPendingID)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPendingMessageID, pendingMessage.ID)

	plan = sqliteQueryPlan(t, repo, findMessagesByPendingIDQuery(driver), indexFootprintPendingID)
	requireQueryPlanIndex(t, "pending lookup", plan, messagePendingLookupIndexName)
	if strings.Contains(plan, "USE TEMP B-TREE FOR ORDER BY") {
		t.Fatalf("pending lookup plans a sort:\n%s", plan)
	}
	pendingMessages, err := repo.FindMessagesByPendingID(ctx, indexFootprintPendingID)
	require.NoError(t, err)
	require.Equal(t, []string{indexFootprintPendingMessageID}, messageIDs(pendingMessages))

	plan = sqliteQueryPlan(
		t, repo, pendingQuestionMessageQuery(driver),
		indexFootprintSessionID, indexFootprintPendingID, indexFootprintQuestionID,
	)
	requireQueryPlanIndexChoice(t, "pending question", plan, messagePendingIndexName, messagePendingLookupIndexName)
	questionMessage, err := repo.FindMessageByPendingIDAndQuestion(
		ctx, indexFootprintSessionID, indexFootprintPendingID, indexFootprintQuestionID,
	)
	require.NoError(t, err)
	require.Equal(t, indexFootprintPendingMessageID, questionMessage.ID)

	plan = sqliteQueryPlan(
		t, repo, clarificationClaimQuery(driver), base,
		indexFootprintPendingID, indexFootprintPendingID,
	)
	requireQueryPlanIndex(t, "clarification claim", plan, messagePendingLookupIndexName)
	requireQueryPlanIndex(t, "clarification claim", plan, "idx_messages_clarification_bundle")
	interactionQuery, interactionArgs := buildPendingInteractionQuery(driver, models.PendingInteractionFilter{
		SessionIDs: []string{indexFootprintSessionID},
	})
	plan = sqliteQueryPlan(t, repo, interactionQuery, interactionArgs...)
	requireQueryPlanIndex(t, "pending interaction join", plan, "idx_messages_clarification_bundle")
	interactions, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		SessionIDs: []string{indexFootprintSessionID},
	})
	require.NoError(t, err)
	require.Len(t, interactions, 7)

	plan = sqliteQueryPlan(t, repo, listMessagesByTurnIDQuery, indexFootprintTurnID)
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
			pagePlan := sqliteQueryPlan(t, repo, query, args...)
			requireQueryPlanIndex(t, tc.name, pagePlan, tc.index)
			if strings.Contains(pagePlan, "USE TEMP B-TREE FOR ORDER BY") {
				t.Fatalf("%s plans a sort:\n%s", tc.name, pagePlan)
			}
			messages, _, err := repo.ListMessagesPaginated(ctx, indexFootprintSessionID, tc.opts)
			require.NoError(t, err)
			require.Equal(t, tc.wantIDs, messageIDs(messages))
		})
	}

	plan = sqliteQueryPlan(
		t, repo, cleanupToolSessionRowsQuery, indexFootprintSessionID, int64(0), int64(1<<62), 100,
	)
	requireQueryPlanIndex(t, "rowid page", plan, "idx_messages_session_id")
	if strings.Contains(plan, "USE TEMP B-TREE FOR ORDER BY") {
		t.Fatalf("rowid page plans a sort:\n%s", plan)
	}
	rows, err := repo.ro.QueryContext(
		ctx, repo.ro.Rebind(cleanupToolSessionRowsQuery),
		indexFootprintSessionID, int64(0), int64(1<<62), 100,
	)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var rowPageIDs []string
	var previousRowID int64
	for rows.Next() {
		var rowID, bytes, storedBytes int64
		var id, messageType, payloadDigest string
		require.NoError(t, rows.Scan(&rowID, &id, &messageType, &bytes, &payloadDigest, &storedBytes))
		require.Greater(t, rowID, previousRowID)
		previousRowID = rowID
		rowPageIDs = append(rowPageIDs, id)
	}
	require.NoError(t, rows.Err())
	require.Len(t, rowPageIDs, 100)
	require.Equal(t, "msg-1-0000", rowPageIDs[0])
}

// @covers AC-TASKS-RETAINED-DETAIL-STORAGE-002.2
func TestMessageIndexFootprintReplay(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		repo := newRepoForSessionTests(t)
		testMessageIndexFootprintReplay(t, repo)
	})
	t.Run("postgres", func(t *testing.T) {
		repo := openPostgresRepo(t)
		testMessageIndexFootprintReplay(t, repo)
	})
}

func testMessageIndexFootprintReplay(t *testing.T, repo *Repository) {
	t.Helper()
	installLegacyMessageIndexes(t, repo)
	seedIndexFootprintFixture(t, repo)
	before := captureIndexFootprintResults(t, repo)

	require.NoError(t, repo.ensureMessageMetadataIndexes())
	require.NoError(t, repo.ensurePromptOrderIndex())
	for _, index := range []string{
		messageToolCallIndexName, messageParentCallIndexName, messagePendingIndexName, messagePromptUserOrderIndexName,
		"idx_messages_turn", "idx_messages_metadata_tool_call_id", "idx_messages_metadata_parent_tool_call_id",
		"idx_messages_metadata_pending_id", "idx_messages_metadata_pending_id_lookup",
		"idx_messages_prompt_user_order",
	} {
		require.Equal(t, 1, countIndexByName(t, repo, index), "after create step: %s", index)
	}

	started, err := NewWithDB(repo.db, repo.db, nil)
	require.NoError(t, err)
	assertMessageIndexFootprintState(t, started)
	require.Equal(t, before, captureIndexFootprintResults(t, started))

	replayed, err := NewWithDB(repo.db, repo.db, nil)
	require.NoError(t, err)
	assertMessageIndexFootprintState(t, replayed)
	require.Equal(t, before, captureIndexFootprintResults(t, replayed))
	for i := 0; i < 2; i++ {
		analytics, err := analyticssqlite.NewWithDB(repo.db, repo.db)
		require.NoError(t, err)
		require.NotNil(t, analytics)
		assertMessageIndexFootprintState(t, repo)
		require.Equal(t, before, captureIndexFootprintResults(t, repo))
	}
}

func installLegacyMessageIndexes(t *testing.T, repo *Repository) {
	t.Helper()
	driver := repo.db.DriverName()
	ctx := context.Background()
	for _, index := range []string{
		messageToolCallIndexName, messageParentCallIndexName, messagePendingIndexName, messagePromptUserOrderIndexName,
	} {
		_, err := repo.db.ExecContext(ctx, "DROP INDEX IF EXISTS "+index)
		require.NoError(t, err)
	}
	toolExpr := dialect.JSONExtract(driver, "metadata", "tool_call_id")
	parentExpr := dialect.JSONExtract(driver, "metadata", "parent_tool_call_id")
	pendingExpr := dialect.JSONExtract(driver, "metadata", "pending_id")
	promptUser := fmt.Sprintf(
		"CREATE INDEX IF NOT EXISTS idx_messages_prompt_user_order ON task_session_messages(task_session_id, author_type, (%s), id)",
		dialect.NormalizedMicrosecond(driver, "created_at"),
	)
	if dialect.IsPostgres(driver) {
		promptUser = "CREATE INDEX IF NOT EXISTS idx_messages_prompt_user_order ON task_session_messages(task_session_id, author_type, created_at, id)"
	}
	for _, statement := range []string{
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_messages_metadata_tool_call_id ON task_session_messages(task_session_id, (%s))`, toolExpr),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_messages_metadata_parent_tool_call_id ON task_session_messages(task_session_id, (%s))`, parentExpr),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_messages_metadata_pending_id ON task_session_messages(task_session_id, (%s))`, pendingExpr),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_messages_metadata_pending_id_lookup ON task_session_messages((%s))`, pendingExpr),
		promptUser,
		`CREATE INDEX IF NOT EXISTS idx_messages_turn ON task_session_messages(turn_id)`,
	} {
		_, err := repo.db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
}

func assertMessageIndexFootprintState(t *testing.T, repo *Repository) {
	t.Helper()
	for _, index := range []string{
		"idx_messages_turn", "idx_messages_metadata_tool_call_id", "idx_messages_metadata_parent_tool_call_id",
		"idx_messages_metadata_pending_id", "idx_messages_metadata_pending_id_lookup",
		"idx_messages_prompt_user_order",
	} {
		require.Zero(t, countIndexByName(t, repo, index), "legacy index %s remained", index)
	}
	for _, index := range []string{
		messageToolCallIndexName, messageParentCallIndexName, messagePendingIndexName, messagePendingLookupIndexName,
		messagePromptOrderIndexName, messagePromptUserOrderIndexName,
		"idx_messages_clarification_bundle", "idx_messages_session_id", "idx_messages_turn_id",
	} {
		require.Equal(t, 1, countIndexByName(t, repo, index), "replacement index %s", index)
	}
	for _, index := range []string{
		messageToolCallIndexName, messageParentCallIndexName, messagePendingIndexName,
		messagePendingLookupIndexName, messagePromptUserOrderIndexName,
	} {
		definition, err := dbpkg.IndexDefinitionContext(context.Background(), repo.db, index)
		require.NoError(t, err)
		require.Contains(t, strings.ToLower(definition), "where", "index %s is not partial", index)
	}
}

func countIndexByName(t *testing.T, repo *Repository, index string) int {
	t.Helper()
	query := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`
	if dialect.IsPostgres(repo.db.DriverName()) {
		query = `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?`
	}
	var count int
	require.NoError(t, repo.db.Get(&count, repo.db.Rebind(query), index))
	return count
}

type indexFootprintResults struct {
	toolID       string
	permissionID string
	pendingID    string
	pendingIDs   []string
	questionID   string
	turnIDs      []string
	userPage     []string
	agentPage    []string
	interactions []string
}

func captureIndexFootprintResults(t *testing.T, repo *Repository) indexFootprintResults {
	t.Helper()
	ctx := context.Background()
	var out indexFootprintResults
	toolMessage, err := repo.GetMessageByToolCallID(ctx, indexFootprintSessionID, indexFootprintToolCallID)
	require.NoError(t, err)
	out.toolID = toolMessage.ID
	permissionMessage, err := repo.GetPermissionMessageByIdentity(
		ctx, indexFootprintTaskID, indexFootprintSessionID,
		indexFootprintRequestID, indexFootprintPermissionPending,
	)
	require.NoError(t, err)
	out.permissionID = permissionMessage.ID
	pendingMessage, err := repo.GetMessageByPendingID(ctx, indexFootprintSessionID, indexFootprintPendingID)
	require.NoError(t, err)
	out.pendingID = pendingMessage.ID
	pendingMessages, err := repo.FindMessagesByPendingID(ctx, indexFootprintPendingID)
	require.NoError(t, err)
	out.pendingIDs = messageIDs(pendingMessages)
	questionMessage, err := repo.FindMessageByPendingIDAndQuestion(
		ctx, indexFootprintSessionID, indexFootprintPendingID, indexFootprintQuestionID,
	)
	require.NoError(t, err)
	out.questionID = questionMessage.ID
	turnMessages, err := repo.ListMessagesByTurnID(ctx, indexFootprintTurnID)
	require.NoError(t, err)
	out.turnIDs = messageIDs(turnMessages)
	userMessages, _, err := repo.ListMessagesPaginated(ctx, indexFootprintSessionID, models.ListMessagesOptions{
		Limit: 10, Sort: "desc", AuthorType: "user",
	})
	require.NoError(t, err)
	out.userPage = promptIndexedMessageIDs(userMessages)
	agentMessages, _, err := repo.ListMessagesPaginated(ctx, indexFootprintSessionID, models.ListMessagesOptions{
		Limit: 10, Sort: "desc", AuthorType: "agent",
	})
	require.NoError(t, err)
	out.agentPage = promptIndexedMessageIDs(agentMessages)
	interactions, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		SessionIDs: []string{indexFootprintSessionID},
	})
	require.NoError(t, err)
	out.interactions = messageIDs(interactions)
	return out
}

func promptIndexedMessageIDs(messages []*models.Message) []string {
	ids := make([]string, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, fmt.Sprintf("%s:%d", message.ID, message.PromptIndex))
	}
	return ids
}
