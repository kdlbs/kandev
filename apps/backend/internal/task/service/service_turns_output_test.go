package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
)

// lastTurnCompletedHadOutput returns the had_output flag of the most recently
// published turn.completed event, and whether such an event was found.
func lastTurnCompletedHadOutput(t *testing.T, eventBus *MockEventBus) (bool, bool) {
	t.Helper()
	published := eventBus.GetPublishedEvents()
	for i := len(published) - 1; i >= 0; i-- {
		ev := published[i]
		if ev.Type != events.TurnCompleted {
			continue
		}
		data, ok := ev.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("turn.completed event data is not a map: %T", ev.Data)
		}
		hadOutput, ok := data["had_output"].(bool)
		if !ok {
			t.Fatalf("turn.completed event missing had_output bool: %v", data["had_output"])
		}
		return hadOutput, true
	}
	return false, false
}

func lastTurnCompletedReceiptHadOutput(t *testing.T, eventBus *MockEventBus) (bool, bool) {
	t.Helper()
	published := eventBus.GetPublishedEvents()
	for i := len(published) - 1; i >= 0; i-- {
		ev := published[i]
		if ev.Type != events.TurnCompleted {
			continue
		}
		data, ok := ev.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("turn.completed event data is not a map: %T", ev.Data)
		}
		receipt, ok := data["conversation_receipt"].(*models.ConversationMutationReceipt)
		if !ok || receipt == nil {
			return false, false
		}
		for _, operation := range receipt.Operations {
			if operation.Entity != models.ConversationEntityTurn || operation.HadOutput == nil {
				continue
			}
			return *operation.HadOutput, true
		}
		return false, false
	}
	return false, false
}

func TestCompleteTurn_PublishesHadOutput(t *testing.T) {
	tests := []struct {
		name string
		msgs []*models.Message
		want bool
	}{
		{
			name: "empty turn with only launch notices",
			msgs: []*models.Message{
				{Type: models.MessageTypeScriptExecution, Content: "Environment prepared"},
				{Type: models.MessageTypeStatus, Content: "Started agent Mock"},
			},
			want: false,
		},
		{
			name: "turn with an agent text response",
			msgs: []*models.Message{
				{Type: models.MessageTypeMessage, Content: "Here is the answer"},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, eventBus, repo := createTestService(t)
			ctx := context.Background()
			setupTestTask(t, repo)
			sessionID := setupTestSession(t, repo)

			turn := &models.Turn{
				ID:            "turn-output",
				TaskSessionID: sessionID,
				TaskID:        "task-123",
				StartedAt:     time.Now().UTC(),
			}
			if err := repo.CreateTurn(ctx, turn); err != nil {
				t.Fatalf("CreateTurn: %v", err)
			}
			for i, m := range tt.msgs {
				m.ID = fmt.Sprintf("msg-%d", i)
				m.TaskSessionID = sessionID
				m.TaskID = "task-123"
				m.TurnID = turn.ID
				m.AuthorType = models.MessageAuthorAgent
				if err := repo.CreateMessage(ctx, m); err != nil {
					t.Fatalf("CreateMessage: %v", err)
				}
			}

			eventBus.ClearEvents()
			if err := svc.CompleteTurn(ctx, turn.ID); err != nil {
				t.Fatalf("CompleteTurn: %v", err)
			}

			got, found := lastTurnCompletedHadOutput(t, eventBus)
			if !found {
				t.Fatal("expected a turn.completed event to be published")
			}
			if got != tt.want {
				t.Errorf("had_output = %v, want %v", got, tt.want)
			}
			receiptGot, receiptFound := lastTurnCompletedReceiptHadOutput(t, eventBus)
			if !receiptFound {
				t.Fatal("conversation receipt missing had_output")
			}
			if receiptGot != tt.want {
				t.Errorf("conversation receipt had_output = %v, want %v", receiptGot, tt.want)
			}
		})
	}
}

func TestConfigurationCommandFeedbackCompletionIsTransient(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn := &models.Turn{
		ID: "turn-configuration-command", TaskSessionID: sessionID, TaskID: "task-123", StartedAt: time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	userMessage := &models.Message{
		ID: "message-configuration-command", TaskSessionID: sessionID, TaskID: turn.TaskID,
		TurnID: turn.ID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "/model Mock Smart",
	}
	if err := repo.CreateMessage(ctx, userMessage); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	eventBus.ClearEvents()
	result := &streams.ConfigurationCommandResult{
		Status: "applied", ConfigID: "model", Requested: "Mock Smart", Effective: "Mock Smart", Confirmed: true,
	}
	if err := svc.CompleteTurnWithConfigurationResult(ctx, turn.ID, result); err != nil {
		t.Fatalf("CompleteTurnWithConfigurationResult: %v", err)
	}

	var completed map[string]interface{}
	for _, published := range eventBus.GetPublishedEvents() {
		if published.Type != events.TurnCompleted {
			continue
		}
		data, ok := published.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("turn.completed data has type %T", published.Data)
		}
		completed = data
		break
	}
	if completed == nil {
		t.Fatal("turn.completed event was not published")
	}
	if got, ok := completed["configuration_result"].(*streams.ConfigurationCommandResult); !ok || got == nil || *got != *result {
		t.Fatalf("turn.completed configuration_result = %#v, want %+v", completed["configuration_result"], result)
	}
	receipt, ok := completed["conversation_receipt"].(*models.ConversationMutationReceipt)
	if !ok || receipt == nil {
		t.Fatalf("conversation_receipt = %#v, want mutation receipt", completed["conversation_receipt"])
	}
	var receiptResult *streams.ConfigurationCommandResult
	for _, operation := range receipt.Operations {
		if operation.Entity == models.ConversationEntityTurn && operation.ID == turn.ID {
			receiptResult = operation.ConfigurationCommandResult
			break
		}
	}
	if receiptResult == nil || *receiptResult != *result {
		t.Fatalf("receipt configuration result = %+v, want %+v", receiptResult, result)
	}

	persisted, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if _, exists := persisted.Metadata["configuration_result"]; exists {
		t.Fatal("configuration result was persisted in turn metadata")
	}
}

// A turn that ends in a recoverable agent failure carries the error entry as
// its outcome, so its completion must report had_output=true even though the
// recovery/status message does not count as agent output. Otherwise the
// frontend shows a spurious empty-turn notice for the failed turn.
func TestCompleteTurn_ErrorTerminatedTurnReportsHadOutput(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn := &models.Turn{
		ID:            "turn-error-terminated",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		StartedAt:     time.Now().UTC(),
		Metadata:      map[string]interface{}{models.TurnMetaKeyErrorTerminated: true},
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	// Only a status message belongs to the turn — this would compute
	// had_output=false without the error-terminated marker.
	status := &models.Message{
		ID:            "msg-status",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		TurnID:        turn.ID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeStatus,
		Content:       "Agent encountered an error: boom",
	}
	if err := repo.CreateMessage(ctx, status); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	eventBus.ClearEvents()
	if err := svc.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}

	got, found := lastTurnCompletedHadOutput(t, eventBus)
	if !found {
		t.Fatal("expected a turn.completed event to be published")
	}
	if !got {
		t.Error("had_output = false, want true (error-terminated turn must suppress the notice)")
	}
}

// A synthetic lifecycle turn can legitimately complete with no agent output.
// Its ownership marker must reach the live event so clients do not present it
// as an empty user turn.
func TestCompleteTurn_PublishesLifecycleOnlyOwnershipMetadata(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	turn, err := svc.createCompletedTurn(ctx, session)
	if err != nil {
		t.Fatalf("createCompletedTurn: %v", err)
	}
	eventBus.ClearEvents()
	if err := svc.CompleteTurn(ctx, turn.ID); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}

	hadOutput, found := lastTurnCompletedHadOutput(t, eventBus)
	if !found {
		t.Fatal("expected a turn.completed event")
	}
	if hadOutput {
		t.Fatal("had_output = true, want false for lifecycle-only history")
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type != events.TurnCompleted {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("turn.completed data is %T, want map", event.Data)
		}
		metadata, ok := data["metadata"].(map[string]interface{})
		if !ok || metadata[models.TurnMetaKeyLifecycleOnly] != true {
			t.Fatalf("turn.completed metadata = %#v, want lifecycle_only=true", data["metadata"])
		}
		return
	}
	t.Fatal("turn.completed event not found")
}

// AbandonOpenTurns sweeps orphan turns on resume; it must report had_output=true
// so the frontend never shows an empty-turn notice for a swept orphan.
func TestAbandonOpenTurns_PublishesHadOutputTrue(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn := &models.Turn{
		ID:            "turn-orphan",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		StartedAt:     time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}

	eventBus.ClearEvents()
	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	got, found := lastTurnCompletedHadOutput(t, eventBus)
	if !found {
		t.Fatal("expected a turn.completed event to be published")
	}
	if !got {
		t.Error("had_output = false, want true (orphan sweep must suppress the notice)")
	}
}

func TestTurnHadAgentOutput(t *testing.T) {
	const turnID = "turn-1"

	agentMsg := func(t models.MessageType, content string) *models.Message {
		return &models.Message{TurnID: turnID, AuthorType: models.MessageAuthorAgent, Type: t, Content: content}
	}

	tests := []struct {
		name string
		msgs []*models.Message
		want bool
	}{
		{
			name: "no messages",
			msgs: nil,
			want: false,
		},
		{
			name: "only a user prompt",
			msgs: []*models.Message{
				{TurnID: turnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "/pr-fixup"},
			},
			want: false,
		},
		{
			name: "agent text response",
			msgs: []*models.Message{agentMsg(models.MessageTypeMessage, "Here is the answer")},
			want: true,
		},
		{
			name: "agent default-typed text (empty type)",
			msgs: []*models.Message{agentMsg("", "Done")},
			want: true,
		},
		{
			name: "agent message with only whitespace content",
			msgs: []*models.Message{agentMsg(models.MessageTypeMessage, "   \n  ")},
			want: false,
		},
		{
			name: "agent tool call",
			msgs: []*models.Message{agentMsg(models.MessageTypeToolCall, "")},
			want: true,
		},
		{
			name: "agent search tool",
			msgs: []*models.Message{agentMsg(models.MessageTypeToolSearch, "")},
			want: true,
		},
		{
			name: "agent content chunk",
			msgs: []*models.Message{agentMsg(models.MessageTypeContent, "partial")},
			want: true,
		},
		{
			name: "agent plan",
			msgs: []*models.Message{agentMsg(models.MessageTypeAgentPlan, "")},
			want: true,
		},
		{
			name: "todo is visible output",
			msgs: []*models.Message{agentMsg(models.MessageTypeTodo, "")},
			want: true,
		},
		{
			name: "a permission request is visible output",
			msgs: []*models.Message{agentMsg(models.MessageTypePermissionRequest, "")},
			want: true,
		},
		{
			name: "a clarification request is visible output",
			msgs: []*models.Message{agentMsg(models.MessageTypeClarificationRequest, "")},
			want: true,
		},
		{
			name: "lifecycle status notices are not output",
			msgs: []*models.Message{agentMsg(models.MessageTypeStatus, "Started agent Mock")},
			want: false,
		},
		{
			name: "script execution notices are not output",
			msgs: []*models.Message{agentMsg(models.MessageTypeScriptExecution, "Environment prepared")},
			want: false,
		},
		{
			name: "only thinking is not output",
			msgs: []*models.Message{agentMsg(models.MessageTypeThinking, "hmm")},
			want: false,
		},
		{
			name: "only a log line is not output",
			msgs: []*models.Message{agentMsg(models.MessageTypeLog, "debug")},
			want: false,
		},
		{
			name: "only progress is not output",
			msgs: []*models.Message{agentMsg(models.MessageTypeProgress, "50%")},
			want: false,
		},
		{
			name: "an empty first turn with only launch notices",
			msgs: []*models.Message{
				{TurnID: turnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "/e2e:empty-turn"},
				agentMsg(models.MessageTypeScriptExecution, "Environment prepared"),
				agentMsg(models.MessageTypeStatus, "Started agent Mock"),
			},
			want: false,
		},
		{
			name: "output belongs to a different turn",
			msgs: []*models.Message{
				{TurnID: "other-turn", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage, Content: "elsewhere"},
			},
			want: false,
		},
		{
			name: "noise plus real output",
			msgs: []*models.Message{
				agentMsg(models.MessageTypeThinking, "let me think"),
				agentMsg(models.MessageTypeLog, "log"),
				agentMsg(models.MessageTypeToolCall, ""),
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := turnHadAgentOutput(tt.msgs, turnID); got != tt.want {
				t.Errorf("turnHadAgentOutput() = %v, want %v", got, tt.want)
			}
		})
	}
}

func lastCompletedTurnMetadata(t *testing.T, eventBus *MockEventBus) map[string]interface{} {
	t.Helper()
	published := eventBus.GetPublishedEvents()
	for i := len(published) - 1; i >= 0; i-- {
		event := published[i]
		if event.Type != events.TurnCompleted {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("turn.completed data has type %T", event.Data)
		}
		metadata, _ := data["metadata"].(map[string]interface{})
		return metadata
	}
	t.Fatal("turn.completed event was not published")
	return nil
}

func TestCompleteTurnWithOutcomePersistsReplyOutcome(t *testing.T) {
	tests := []struct {
		name              string
		disposition       streams.ReplyDisposition
		userContent       string
		agentMessages     []*models.Message
		configuration     *streams.ConfigurationCommandResult
		errorTerminated   bool
		wantOutcome       string
		wantHadOutput     bool
		wantConfiguration bool
	}{
		{
			name:          "clean empty prompt completion is empty",
			disposition:   streams.ReplyDispositionCompleted,
			userContent:   "Summarize the changes",
			wantOutcome:   "empty",
			wantHadOutput: false,
		},
		{
			name:          "explicit content filter is preserved",
			disposition:   streams.ReplyDispositionContentFiltered,
			userContent:   "Try the blocked prompt",
			wantOutcome:   "content_filtered",
			wantHadOutput: false,
		},
		{
			name:        "thinking and tool output suppress the notice",
			disposition: streams.ReplyDispositionCompleted,
			userContent: "Run the check",
			agentMessages: []*models.Message{
				{Type: models.MessageTypeThinking, Content: "let me think"},
				{Type: models.MessageTypeToolCall, Content: ""},
			},
			wantOutcome:   "none",
			wantHadOutput: true,
		},
		{
			name:          "excluded cancellation is none",
			disposition:   streams.ReplyDispositionExcluded,
			userContent:   "Cancel me",
			wantOutcome:   "none",
			wantHadOutput: false,
		},
		{
			name:              "validated configuration receipt supersedes the notice",
			disposition:       streams.ReplyDispositionCompleted,
			userContent:       "/model Mock Smart",
			configuration:     &streams.ConfigurationCommandResult{Status: "applied", ConfigID: "model", Requested: "Mock Smart", Effective: "Mock Smart", Confirmed: true},
			wantOutcome:       "none",
			wantHadOutput:     false,
			wantConfiguration: true,
		},
		{
			name:            "error terminated turn is none even without output",
			disposition:     streams.ReplyDispositionExcluded,
			userContent:     "Fail please",
			errorTerminated: true,
			wantOutcome:     "none",
			wantHadOutput:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, eventBus, repo := createTestService(t)
			ctx := context.Background()
			setupTestTask(t, repo)
			sessionID := setupTestSession(t, repo)

			turn := &models.Turn{
				ID:            "turn-reply-outcome",
				TaskSessionID: sessionID,
				TaskID:        "task-123",
				StartedAt:     time.Now().UTC(),
			}
			if tt.errorTerminated {
				turn.Metadata = map[string]interface{}{models.TurnMetaKeyErrorTerminated: true}
			}
			if err := repo.CreateTurn(ctx, turn); err != nil {
				t.Fatalf("CreateTurn: %v", err)
			}
			userMessage := &models.Message{
				ID: "message-user", TaskSessionID: sessionID, TaskID: turn.TaskID,
				TurnID: turn.ID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
				Content: tt.userContent,
			}
			if err := repo.CreateMessage(ctx, userMessage); err != nil {
				t.Fatalf("CreateMessage user: %v", err)
			}
			for index, message := range tt.agentMessages {
				message.ID = fmt.Sprintf("message-agent-%d", index)
				message.TaskSessionID = sessionID
				message.TaskID = turn.TaskID
				message.TurnID = turn.ID
				message.AuthorType = models.MessageAuthorAgent
				if err := repo.CreateMessage(ctx, message); err != nil {
					t.Fatalf("CreateMessage agent: %v", err)
				}
			}

			eventBus.ClearEvents()
			if err := svc.CompleteTurnWithOutcome(ctx, turn.ID, tt.configuration, tt.disposition); err != nil {
				t.Fatalf("CompleteTurnWithOutcome: %v", err)
			}

			stored, err := repo.GetTurn(ctx, turn.ID)
			if err != nil {
				t.Fatalf("GetTurn: %v", err)
			}
			if got := stored.Metadata["reply_outcome"]; got != tt.wantOutcome {
				t.Fatalf("persisted reply_outcome = %#v, want %q", got, tt.wantOutcome)
			}
			if stored.CompletedAt == nil {
				t.Fatal("turn was not marked complete")
			}
			metadata := lastCompletedTurnMetadata(t, eventBus)
			if got := metadata["reply_outcome"]; got != tt.wantOutcome {
				t.Fatalf("event reply_outcome = %#v, want %q", got, tt.wantOutcome)
			}
			hadOutput, found := lastTurnCompletedHadOutput(t, eventBus)
			if !found {
				t.Fatal("turn.completed event is missing had_output")
			}
			if hadOutput != tt.wantHadOutput {
				t.Fatalf("had_output = %v, want %v", hadOutput, tt.wantHadOutput)
			}
			if tt.wantConfiguration {
				if got, ok := lastCompletedConfigurationResult(t, eventBus); !ok || got == nil {
					t.Fatal("validated configuration result was not published")
				}
			}
		})
	}
}

func lastCompletedConfigurationResult(
	t *testing.T,
	eventBus *MockEventBus,
) (*streams.ConfigurationCommandResult, bool) {
	t.Helper()
	published := eventBus.GetPublishedEvents()
	for i := len(published) - 1; i >= 0; i-- {
		event := published[i]
		if event.Type != events.TurnCompleted {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		if !ok {
			return nil, false
		}
		result, ok := data["configuration_result"].(*streams.ConfigurationCommandResult)
		return result, ok
	}
	return nil, false
}

func TestCompleteTurnWithOutcomePreservesFirstDecisionOnRetry(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)
	turn := &models.Turn{
		ID: "turn-reply-retry", TaskSessionID: sessionID, TaskID: "task-123", StartedAt: time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	if err := repo.CreateMessage(ctx, &models.Message{
		ID: "message-user", TaskSessionID: sessionID, TaskID: turn.TaskID,
		TurnID: turn.ID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "First prompt",
	}); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	if err := svc.CompleteTurnWithOutcome(ctx, turn.ID, nil, streams.ReplyDispositionCompleted); err != nil {
		t.Fatalf("first CompleteTurnWithOutcome: %v", err)
	}
	if err := svc.CompleteTurnWithOutcome(ctx, turn.ID, nil, streams.ReplyDispositionContentFiltered); err != nil {
		t.Fatalf("retry CompleteTurnWithOutcome: %v", err)
	}
	stored, err := repo.GetTurn(ctx, turn.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got := stored.Metadata["reply_outcome"]; got != "empty" {
		t.Fatalf("retry replaced the first terminal decision with %#v", got)
	}

	nextTurn := &models.Turn{
		ID: "turn-reply-next", TaskSessionID: sessionID, TaskID: "task-123", StartedAt: time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, nextTurn); err != nil {
		t.Fatalf("CreateTurn next: %v", err)
	}
	if err := repo.CreateMessage(ctx, &models.Message{
		ID: "message-user-next", TaskSessionID: sessionID, TaskID: nextTurn.TaskID,
		TurnID: nextTurn.ID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "Next prompt",
	}); err != nil {
		t.Fatalf("CreateMessage next: %v", err)
	}
	if err := svc.CompleteTurnWithOutcome(ctx, nextTurn.ID, nil, streams.ReplyDispositionContentFiltered); err != nil {
		t.Fatalf("next CompleteTurnWithOutcome: %v", err)
	}
	stored, err = repo.GetTurn(ctx, nextTurn.ID)
	if err != nil {
		t.Fatalf("GetTurn next: %v", err)
	}
	if got := stored.Metadata["reply_outcome"]; got != "content_filtered" {
		t.Fatalf("next turn inherited outcome %#v, want content_filtered", got)
	}
}
