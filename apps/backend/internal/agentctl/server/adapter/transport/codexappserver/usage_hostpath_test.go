package codexappserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/common/logger"
	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/usage"
)

func TestHostConfiguredRawResponseUsageReachesWriterAndOffice(t *testing.T) {
	ctx := context.Background()
	hostInstallHome := t.TempDir()
	hostEnv := []string{
		"HOME=" + t.TempDir(),
		"CODEX_HOME=" + t.TempDir(),
		"OPENAI_API_KEY=synthetic-codex-account",
		"PATH=/usr/bin",
	}
	accountID, epoch := shared.DeriveUsageIdentity(hostInstallHome, "ws-codex", "codex-app-server", hostEnv)
	if accountID == "" || epoch == "" {
		t.Fatal("host configuration produced no provider identity")
	}
	adapter := NewAdapter(&shared.Config{
		AgentID:           "codex-app-server",
		UsageAccountID:    accountID,
		UsageCounterEpoch: epoch,
	}, nil)
	t.Cleanup(func() { _ = adapter.Close() })
	adapter.threadID = "thread-host"
	adapter.modelID = "gpt-5-codex"
	adapter.activeGeneration = 4
	adapter.handleRawResponseCompleted(map[string]any{
		"threadId": "thread-host", "turnId": "turn-codex", "responseId": "resp-host",
		"usage": map[string]any{
			"totalTokens": 12, "inputTokens": 10, "cachedInputTokens": 4,
			"cacheWriteInputTokens": 0, "outputTokens": 2, "reasoningOutputTokens": 1,
		},
	})
	event := <-adapter.Updates()
	if event.Type != "usage_observation" || event.UsageObservation == nil || event.Usage == nil {
		t.Fatalf("raw response event = %#v, want usage observation", event)
	}
	if event.UsageObservation.ProviderAccountID != accountID || event.UsageObservation.ProviderEpoch != epoch {
		t.Fatalf("observation scope = %q/%q, want host-derived %q/%q",
			event.UsageObservation.ProviderAccountID, event.UsageObservation.ProviderEpoch, accountID, epoch)
	}

	dbPath := filepath.Join(t.TempDir(), "codex-host.db")
	conn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	taskRepo, err := sqliterepo.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	officeRepo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := taskRepo.CreateTask(ctx, &models.Task{ID: "task-codex", WorkspaceID: "ws-codex", Title: "codex", Priority: "medium"}); err != nil {
		t.Fatal(err)
	}
	if err := taskRepo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-codex", TaskID: "task-codex", State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatal(err)
	}
	writer := usage.NewWriter(taskRepo, nil, nil)
	writer.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := writer.Subscribe(eb); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{
		"task_id": "task-codex", "session_id": "session-codex", "turn_id": "turn-codex",
		"usage_event_id": "evt-codex-host", "agent_id": "codex-app-server",
		"agent_type": "codex-app-server", "model": "gpt-5-codex",
		"usage": event.Usage, "usage_observation": event.UsageObservation,
	}
	if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject("session-codex"),
		bus.NewEvent(events.SessionPromptUsageUpdated, "test", payload)); err != nil {
		t.Fatal(err)
	}
	writer.Stop()
	rows, err := taskRepo.ListTaskUsageEvents(ctx, "task-codex", 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("task usage rows = %d err=%v, want 1", len(rows), err)
	}
	row := rows[0]
	if row.ProviderAccountID != accountID || row.ProviderEpoch != epoch ||
		row.ProviderThreadID != "thread-host" || row.ProviderTurnID != "turn-codex" ||
		row.ProviderResponseID != "resp-host" || row.TokensIn != 6 || row.TokensTotal != 12 {
		t.Fatalf("accepted codex row = %#v, want host scope and normalized tokens", row)
	}
	obligations, err := officeRepo.ListPendingUsageObligations(ctx, "ws-codex", 100)
	if err != nil || len(obligations) != 1 {
		t.Fatalf("pending obligations = %d err=%v, want 1", len(obligations), err)
	}
	var officePayload sqliterepo.OfficeObligationPayload
	if err := json.Unmarshal([]byte(obligations[0].Payload), &officePayload); err != nil {
		t.Fatal(err)
	}
	occurred, err := time.Parse(time.RFC3339Nano, officePayload.OccurredAt)
	if err != nil {
		t.Fatal(err)
	}
	usageEventID := officePayload.UsageEventID
	source := officemodels.CostSource(officePayload.CostSource)
	contract := int64(officePayload.ContractVersion)
	turnID := officePayload.TurnID
	tokensOut := officePayload.TokensOut
	officeEvent := &officemodels.CostEvent{
		SessionID: officePayload.SessionID, TaskID: officePayload.TaskID,
		AgentProfileID: officePayload.AgentProfileID, Model: officePayload.Model,
		Provider: officePayload.Provider, TokensIn: officePayload.TokensIn,
		TokensCachedIn: officePayload.TokensCachedRead + officePayload.TokensCachedWrite,
		CostSubcents:   officePayload.CostSubcents, Estimated: officePayload.Estimated,
		OccurredAt: occurred, UsageEventID: &usageEventID, CostSource: &source,
		CostContractVersion: &contract, TurnID: &turnID, TokensOut: &tokensOut,
	}
	receiptID, _, err := officeRepo.DeliverUsageObligation(ctx, officeEvent)
	if err != nil {
		t.Fatal(err)
	}
	if settled, err := officeRepo.SettleUsageObligation(ctx, obligations[0].ObligationID, receiptID); err != nil || !settled {
		t.Fatalf("settle office obligation = %v err=%v", settled, err)
	}
	eventsList, err := officeRepo.ListCostEvents(ctx, "ws-codex")
	if err != nil || len(eventsList) != 1 {
		t.Fatalf("office cost events = %d err=%v, want 1", len(eventsList), err)
	}
	officeRow := eventsList[0]
	if officeRow.TaskID != "task-codex" || officeRow.TokensIn != 6 || officeRow.TokensCachedIn != 4 ||
		officeRow.TokensOut == nil || *officeRow.TokensOut != 2 ||
		officeRow.CostSource == nil || *officeRow.CostSource != officemodels.CostSourceUnpriced {
		t.Fatalf("office codex event = %#v, want normalized tokens and unpriced provenance", officeRow)
	}
}
