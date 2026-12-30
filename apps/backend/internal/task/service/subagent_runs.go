package service

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	subagentSettledRosterLimit   = 100
	subagentResultPreviewMaxRune = 200
)

// SubagentRunDTO is one roster row for a stored subagent launch.
type SubagentRunDTO struct {
	ToolCallID       string     `json:"tool_call_id"`
	ParentToolCallID string     `json:"parent_tool_call_id,omitempty"`
	SourceMessageID  string     `json:"source_message_id,omitempty"`
	TurnID           string     `json:"turn_id,omitempty"`
	Title            string     `json:"title,omitempty"`
	SubagentType     string     `json:"subagent_type,omitempty"`
	Model            string     `json:"model,omitempty"`
	TotalTokens      *int64     `json:"total_tokens,omitempty"`
	ToolUseCount     *int64     `json:"tool_use_count,omitempty"`
	DurationMs       *int64     `json:"duration_ms,omitempty"`
	AgentID          string     `json:"agent_id,omitempty"`
	ChildSessionID   string     `json:"child_session_id,omitempty"`
	ToolStatus       string     `json:"tool_status,omitempty"`
	AgentStatus      string     `json:"agent_status,omitempty"`
	IsAsync          bool       `json:"is_async"`
	ObservedAt       time.Time  `json:"observed_at"`
	SettledAt        *time.Time `json:"settled_at,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ResultPreview    string     `json:"result_preview,omitempty"`
	HasDetails       bool       `json:"has_details"`
	// Waiting reports a pending request that the user must answer.
	Waiting bool `json:"waiting"`
}

// SubagentRunsResponse is the session roster payload.
type SubagentRunsResponse struct {
	Subagents []SubagentRunDTO `json:"subagents"`
}

// SubagentRunUpdate is the session.subagent.updated event payload. The row
// fields stay at the top level beside the routing session_id.
type SubagentRunUpdate struct {
	SessionID string `json:"session_id"`
	SubagentRunDTO
}

// GetSessionID routes the notification to the owning session's subscribers.
func (u SubagentRunUpdate) GetSessionID() string { return u.SessionID }

// SubagentMessagesRequest selects one page of a launch's direct children.
type SubagentMessagesRequest struct {
	SessionID string
	CallID    string
	Before    string
	Limit     int
}

// SubagentMessagesPage is the card message plus one newest-first child page.
type SubagentMessagesPage struct {
	Card     *models.Message
	Messages []*models.Message
	HasMore  bool
}

// ListSubagentRuns returns every unsettled launch plus the newest 100 settled
// launches for the session, one row per tool call ID.
func (s *Service) ListSubagentRuns(ctx context.Context, sessionID string) ([]SubagentRunDTO, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, errors.New("session id is required")
	}
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	if s.subagentContexts == nil {
		return []SubagentRunDTO{}, nil
	}
	rows, err := s.subagentContexts.ListSubagentContextsBySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	selected := selectSubagentRosterRows(rows, subagentSettledRosterLimit)
	runs := make([]SubagentRunDTO, 0, len(selected))
	for _, row := range selected {
		run, err := s.buildSubagentRun(ctx, sessionID, row)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	if err := s.markRunsFromMessages(ctx, sessionID, runs); err != nil {
		return nil, err
	}
	return runs, nil
}

// markRunsFromMessages sets Waiting, and sets HasDetails on launches whose card
// carries no prompt or result but whose agent has already sent messages.
func (s *Service) markRunsFromMessages(ctx context.Context, sessionID string, runs []SubagentRunDTO) error {
	if len(runs) == 0 {
		return nil
	}
	reader, ok := s.messages.(repository.SubagentMessageRepository)
	if !ok {
		if s.logger != nil {
			s.logger.Warn("subagent message repository not configured; pending requests are not reported",
				zap.String("session_id", sessionID))
		}
		return nil
	}
	waiting, err := reader.ListSubagentWaitingCallIDs(ctx, sessionID)
	if err != nil {
		return err
	}
	var parents []string
	if slices.ContainsFunc(runs, func(run SubagentRunDTO) bool { return !run.HasDetails }) {
		if parents, err = reader.ListSubagentParentCallIDs(ctx, sessionID); err != nil {
			return err
		}
	}
	for i := range runs {
		runs[i].Waiting = slices.Contains(waiting, runs[i].ToolCallID)
		runs[i].HasDetails = runs[i].HasDetails || slices.Contains(parents, runs[i].ToolCallID)
	}
	return nil
}

// ListSubagentMessages returns a launch's card message and one newest-first
// page of its direct children after rehydrating externalized payloads.
func (s *Service) ListSubagentMessages(
	ctx context.Context,
	req SubagentMessagesRequest,
) (*SubagentMessagesPage, error) {
	sessionID := strings.TrimSpace(req.SessionID)
	callID := req.CallID
	if sessionID == "" || callID == "" {
		return nil, errors.New("session id and call id are required")
	}
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	if s.messages == nil {
		return nil, errors.New("message repository not configured")
	}
	card, err := s.loadSubagentCard(ctx, sessionID, callID)
	if err != nil {
		return nil, err
	}
	reader, ok := s.messages.(repository.SubagentMessageRepository)
	if !ok {
		return nil, errors.New("subagent message repository not configured")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultMessagesPageSize
	}
	if limit > MaxMessagesPageSize {
		limit = MaxMessagesPageSize
	}
	messages, hasMore, err := reader.ListSubagentChildMessages(
		ctx, sessionID, callID, strings.TrimSpace(req.Before), limit,
	)
	if err != nil {
		return nil, err
	}
	if err := s.rehydrateSubagentMessages(ctx, card, messages...); err != nil {
		return nil, err
	}
	return &SubagentMessagesPage{Card: card, Messages: messages, HasMore: hasMore}, nil
}

// loadSubagentCard resolves the launch card through the tool-call index. A
// call ID absent from the session is reported as not found.
func (s *Service) loadSubagentCard(
	ctx context.Context,
	sessionID, callID string,
) (*models.Message, error) {
	card, err := s.messages.GetMessageByToolCallID(ctx, sessionID, callID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", repoerrors.ErrMessageNotFound, callID)
		}
		return nil, err
	}
	if card == nil || card.TaskSessionID != sessionID {
		return nil, fmt.Errorf("%w: %s", repoerrors.ErrMessageNotFound, callID)
	}
	return card, nil
}

func (s *Service) rehydrateSubagentMessages(ctx context.Context, card *models.Message, messages ...*models.Message) error {
	all := make([]*models.Message, 0, len(messages)+1)
	if card != nil {
		all = append(all, card)
	}
	all = append(all, messages...)
	for _, message := range all {
		if message == nil || models.ToolPayloadRemoved(message.Metadata) {
			continue
		}
		if message.PayloadDigest == "" && !models.HasIncrementalShellOutput(message.Metadata) {
			continue
		}
		if err := s.messages.RehydrateMessagePayload(ctx, message); err != nil {
			return fmt.Errorf("rehydrate subagent message %s: %w", message.ID, err)
		}
	}
	return nil
}

func (s *Service) buildSubagentRun(
	ctx context.Context,
	sessionID string,
	sc *models.SubagentContext,
) (SubagentRunDTO, error) {
	run := subagentRunFromContext(sc)
	if s.messages == nil {
		return run, nil
	}
	card, err := s.messages.GetMessageByToolCallID(ctx, sessionID, sc.ToolCallID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return run, nil
		}
		return run, err
	}
	if card != nil && card.TaskSessionID == sessionID {
		applySubagentCard(&run, card)
	}
	return run, nil
}

// publishSubagentUpdated republishes the written launch after a successful write.
// The write already committed; publication is best effort.
func (s *Service) publishSubagentUpdated(ctx context.Context, req RecordSubagentContextRequest) {
	if s.eventBus == nil || s.subagentContexts == nil {
		return
	}
	s.publishSubagentCall(ctx, req.TaskSessionID, req.ToolCallID)
}

// publishSubagentCall publishes the row that represents one launch in the roster.
func (s *Service) publishSubagentCall(ctx context.Context, sessionID, callID string) {
	rows, err := s.subagentContexts.ListSubagentContextsBySession(ctx, sessionID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to load subagent context to publish",
				zap.String("session_id", sessionID),
				zap.String("tool_call_id", callID),
				zap.Error(err))
		}
		return
	}
	for _, row := range selectSubagentRosterRows(rows, -1) {
		if row.ToolCallID == callID {
			s.publishSubagentRun(ctx, row)
			return
		}
	}
}

// publishSubagentRequestChange republishes the launch whose agent sent or
// settled a permission request.
func (s *Service) publishSubagentRequestChange(ctx context.Context, message *models.Message) {
	if s.subagentContexts == nil || message.Type != models.MessageTypePermissionRequest {
		return
	}
	callID := cmp.Or(
		subagentMetadataString(message.Metadata, "parent_tool_call_id"),
		subagentMetadataString(message.Metadata, "tool_call_id"),
	)
	if callID == "" {
		return
	}
	s.publishSubagentCall(ctx, message.TaskSessionID, callID)
}

func (s *Service) publishSubagentRun(ctx context.Context, stored *models.SubagentContext) {
	run, err := s.buildSubagentRun(ctx, stored.TaskSessionID, stored)
	if err != nil && s.logger != nil {
		s.logger.Warn("failed to enrich subagent context for publication",
			zap.String("session_id", stored.TaskSessionID),
			zap.String("tool_call_id", stored.ToolCallID),
			zap.Error(err))
	}
	runs := []SubagentRunDTO{run}
	if err := s.markRunsFromMessages(ctx, stored.TaskSessionID, runs); err != nil && s.logger != nil {
		s.logger.Warn("failed to check subagent messages",
			zap.String("session_id", stored.TaskSessionID),
			zap.String("tool_call_id", stored.ToolCallID),
			zap.Error(err))
	}
	payload := SubagentRunUpdate{SessionID: stored.TaskSessionID, SubagentRunDTO: runs[0]}
	subject := events.BuildSessionSubagentUpdatedSubject(stored.TaskSessionID)
	if err := s.eventBus.Publish(
		ctx, subject, bus.NewEvent(events.SessionSubagentUpdated, "task-service", payload),
	); err != nil && s.logger != nil {
		s.logger.Warn("failed to publish subagent update",
			zap.String("session_id", stored.TaskSessionID),
			zap.String("tool_call_id", stored.ToolCallID),
			zap.Error(err))
	}
}

func selectSubagentRosterRows(rows []*models.SubagentContext, settledLimit int) []*models.SubagentContext {
	latest := make(map[string]*models.SubagentContext, len(rows))
	for _, row := range rows {
		if row == nil || row.ToolCallID == "" {
			continue
		}
		current, exists := latest[row.ToolCallID]
		if !exists || subagentRowSupersedes(row, current) {
			latest[row.ToolCallID] = row
		}
	}
	unsettled := make([]*models.SubagentContext, 0, len(latest))
	settled := make([]*models.SubagentContext, 0, len(latest))
	for _, row := range latest {
		if row.SettledAt == nil {
			unsettled = append(unsettled, row)
		} else {
			settled = append(settled, row)
		}
	}
	sort.Slice(unsettled, func(i, j int) bool {
		return subagentPendingNewestFirst(unsettled[i], unsettled[j])
	})
	sort.Slice(settled, func(i, j int) bool {
		return subagentSettledNewestFirst(settled[i], settled[j])
	})
	if settledLimit >= 0 && len(settled) > settledLimit {
		settled = settled[:settledLimit]
	}
	return append(unsettled, settled...)
}

// A resumed session replays its launches without a status, so such a row never
// replaces one that carries a status or an outcome.
func subagentRowSupersedes(candidate, current *models.SubagentContext) bool {
	if bare := subagentRowIsBare(candidate); bare != subagentRowIsBare(current) {
		return !bare
	}
	return subagentObservationNewer(candidate, current)
}

func subagentRowIsBare(row *models.SubagentContext) bool {
	return row.SettledAt == nil &&
		(row.ToolStatus == nil || *row.ToolStatus == "") &&
		(row.AgentStatus == nil || *row.AgentStatus == "")
}

func subagentObservationNewer(candidate, current *models.SubagentContext) bool {
	if !candidate.UpdatedAt.Equal(current.UpdatedAt) {
		return candidate.UpdatedAt.After(current.UpdatedAt)
	}
	if !candidate.ObservedAt.Equal(current.ObservedAt) {
		return candidate.ObservedAt.After(current.ObservedAt)
	}
	return candidate.AgentExecutionID > current.AgentExecutionID
}

func subagentPendingNewestFirst(a, b *models.SubagentContext) bool {
	if !a.ObservedAt.Equal(b.ObservedAt) {
		return a.ObservedAt.After(b.ObservedAt)
	}
	if a.ToolCallID != b.ToolCallID {
		return a.ToolCallID < b.ToolCallID
	}
	return a.AgentExecutionID < b.AgentExecutionID
}

func subagentSettledNewestFirst(a, b *models.SubagentContext) bool {
	if a.SettledAt != nil && b.SettledAt != nil && !a.SettledAt.Equal(*b.SettledAt) {
		return a.SettledAt.After(*b.SettledAt)
	}
	if !a.UpdatedAt.Equal(b.UpdatedAt) {
		return a.UpdatedAt.After(b.UpdatedAt)
	}
	if a.ToolCallID != b.ToolCallID {
		return a.ToolCallID < b.ToolCallID
	}
	return a.AgentExecutionID < b.AgentExecutionID
}

func subagentRunFromContext(sc *models.SubagentContext) SubagentRunDTO {
	return SubagentRunDTO{
		ToolCallID:       sc.ToolCallID,
		ParentToolCallID: derefString(sc.ParentToolCallID),
		SubagentType:     derefString(sc.SubagentType),
		Model:            derefString(sc.Model),
		TotalTokens:      cloneInt64Ptr(sc.TotalTokens),
		ToolUseCount:     cloneInt64Ptr(sc.ToolUseCount),
		DurationMs:       cloneInt64Ptr(sc.DurationMs),
		AgentID:          derefString(sc.AgentID),
		ChildSessionID:   derefString(sc.ChildSessionID),
		ToolStatus:       derefString(sc.ToolStatus),
		AgentStatus:      derefString(sc.AgentStatus),
		IsAsync:          sc.IsAsync,
		ObservedAt:       sc.ObservedAt,
		SettledAt:        cloneTimePtr(sc.SettledAt),
		UpdatedAt:        sc.UpdatedAt,
	}
}

func applySubagentCard(run *SubagentRunDTO, card *models.Message) {
	if run == nil || card == nil {
		return
	}
	run.SourceMessageID = card.ID
	run.TurnID = card.TurnID
	metadata := card.Metadata
	task := subagentTaskMetadata(metadata)
	description := subagentMetadataString(task, "description")
	run.Title = firstNonEmptyString(
		description,
		subagentMetadataString(metadata, "title"),
		strings.TrimSpace(card.Content),
	)
	resultText := subagentMetadataString(task, "result_text")
	if resultText == "" {
		resultText = subagentMetadataString(metadata, "result")
	}
	run.ResultPreview = subagentResultPreview(resultText)
	prompt := subagentMetadataString(task, "prompt")
	run.HasDetails = strings.TrimSpace(prompt) != "" || strings.TrimSpace(resultText) != ""
}

func subagentTaskMetadata(metadata map[string]any) map[string]any {
	normalized, ok := metadata["normalized"].(map[string]any)
	if !ok {
		return nil
	}
	task, _ := normalized["subagent_task"].(map[string]any)
	return task
}

func subagentMetadataString(metadata map[string]any, key string) string {
	value, _ := metadata[key].(string)
	return value
}

func subagentResultPreview(resultText string) string {
	for _, line := range strings.Split(resultText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		runes := []rune(trimmed)
		if len(runes) > subagentResultPreviewMaxRune {
			return string(runes[:subagentResultPreviewMaxRune])
		}
		return trimmed
	}
	return ""
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func cloneInt64Ptr(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
