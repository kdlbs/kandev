package acpv2

import (
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
)

const (
	maxV2CompactionSummaryBytes = 64 << 10

	v2CompactionStatusCompleted  = "completed"
	v2CompactionStatusFailed     = "failed"
	v2CompactionStatusCancelled  = "cancelled"
	v2CompactionStatusInProgress = "in_progress"
)

func (a *Adapter) projectCompaction(
	state *projection, session wire.SessionID, update *wire.CompactionUpdate, event *streams.AgentEvent,
) bool {
	if update == nil || update.CompactionID == "" {
		return false
	}
	if state.compactions == nil {
		state.compactions = make(map[string]*streams.NormalizedPayload)
	}
	id := string(update.CompactionID)
	toolCallID := "compaction:" + string(session) + ":" + id
	payload := state.compactions[toolCallID]
	eventType := streams.EventTypeToolUpdate
	if payload == nil {
		payload = streams.NewContextCompaction(streams.ContextCompactionPayload{
			ID: id, Status: normalizedV2CompactionStatus(""),
		})
		state.compactions[toolCallID] = payload
		eventType = streams.EventTypeToolCall
	}
	compaction := payload.ContextCompaction()
	if update.Status.IsSet() {
		status, ok := update.Status.Get()
		if !ok {
			status = ""
		}
		compaction.Status = normalizedV2CompactionStatus(status)
	}
	if update.Error.IsSet() {
		value, ok := update.Error.Get()
		if !ok {
			compaction.Error = ""
		} else {
			compaction.Error = boundedV2CompactionText(value)
		}
	}
	if update.Summary.IsSet() {
		blocks, ok := update.Summary.Get()
		compaction.Summary = v2CompactionSummary(blocks, ok)
	}
	if update.Meta.IsSet() {
		raw, ok := update.Meta.Get()
		if !ok {
			clearV2CompactionMeta(compaction)
		} else {
			applyV2CompactionMeta(compaction, raw)
		}
	}
	status := v2CompactionToolStatus(compaction.Status)
	snapshot := payload.Snapshot()
	if event != nil {
		event.Type = eventType
		event.ToolCallID = toolCallID
		event.ToolName = "context_compaction"
		event.ToolTitle = "Context compaction"
		event.ToolStatus = status
		event.NormalizedPayload = snapshot
	}
	return true
}

func (a *Adapter) projectCompactionSummary(
	state *projection, session wire.SessionID, chunk *wire.CompactionSummaryChunk, event *streams.AgentEvent,
) bool {
	if chunk == nil || chunk.CompactionID == "" || chunk.Content.Text == nil {
		return false
	}
	id := string(chunk.CompactionID)
	toolCallID := "compaction:" + string(session) + ":" + id
	if state.compactions == nil {
		state.compactions = make(map[string]*streams.NormalizedPayload)
	}
	payload := state.compactions[toolCallID]
	if payload == nil {
		payload = streams.NewContextCompaction(streams.ContextCompactionPayload{
			ID: id, Status: normalizedV2CompactionStatus(""),
		})
		state.compactions[toolCallID] = payload
	}
	compaction := payload.ContextCompaction()
	compaction.Summary = truncateV2CompactionText(compaction.Summary+*chunk.Content.Text, maxV2CompactionSummaryBytes)
	snapshot := payload.Snapshot()
	if event != nil {
		event.Type = streams.EventTypeToolUpdate
		event.ToolCallID = toolCallID
		event.ToolName = "context_compaction"
		event.ToolTitle = "Context compaction"
		event.ToolStatus = v2CompactionToolStatus(compaction.Status)
		event.NormalizedPayload = snapshot
	}
	return true
}

func (a *Adapter) projectNotice(notice *wire.Notice, event *streams.AgentEvent) bool {
	if notice == nil || event == nil || a.cfg == nil || !a.cfg.SessionNotices {
		return false
	}
	startupModel, hasStructuredStartupModel := v2NoticeStartupModel(notice)
	if !hasStructuredStartupModel && a.cfg.AgentID == acpcompat.CodexAgentID {
		if evidence, ok := shared.CodexStartupModelNoticeEvidence(
			notice.Severity, notice.Title, valueOrZero(notice.Description),
		); ok {
			startupModel = &evidence
		}
	}
	normalized, ok := streams.NormalizeSessionNotice(streams.SessionNotice{
		AgentType: a.cfg.AgentID, Severity: notice.Severity, Title: notice.Title,
		Description:  valueOrZero(notice.Description),
		StartupModel: startupModel,
	})
	if !ok {
		return false
	}
	event.Type = streams.EventTypeSessionNotice
	event.SessionNotice = &normalized
	return true
}

func v2NoticeStartupModel(notice *wire.Notice) (*streams.SessionNoticeStartupModel, bool) {
	if notice == nil || len(notice.Meta) == 0 {
		return nil, false
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(notice.Meta, &meta) != nil {
		return nil, true
	}
	if meta == nil {
		return nil, true
	}
	raw, present := meta["startup_model"]
	if !present {
		return nil, false
	}
	var evidence map[string]json.RawMessage
	if json.Unmarshal(raw, &evidence) != nil || evidence == nil {
		return nil, true
	}
	var recorded, starting string
	if json.Unmarshal(evidence["recorded_model"], &recorded) != nil ||
		json.Unmarshal(evidence["starting_model"], &starting) != nil {
		return nil, true
	}
	model := streams.SessionNoticeStartupModel{RecordedModel: recorded, StartingModel: starting}
	if !streams.ValidSessionNoticeStartupModel(model) || notice.Severity != streams.SessionNoticeWarning ||
		(notice.Description != nil && *notice.Description != "") {
		return nil, true
	}
	return &model, true
}

func normalizedV2CompactionStatus(status string) string {
	switch status {
	case v2CompactionStatusCompleted, v2CompactionStatusFailed, v2CompactionStatusCancelled,
		v2CompactionStatusInProgress:
		return status
	default:
		return v2CompactionStatusInProgress
	}
}

func v2CompactionToolStatus(status string) string {
	switch status {
	case v2CompactionStatusCompleted:
		return "complete"
	case v2CompactionStatusFailed:
		return "error"
	case v2CompactionStatusCancelled:
		return "cancelled"
	default:
		return "in_progress"
	}
}

func v2CompactionSummary(blocks []wire.ContentBlock, ok bool) string {
	if !ok || len(blocks) == 0 {
		return ""
	}
	var summary strings.Builder
	for _, block := range blocks {
		if block.Text == nil {
			continue
		}
		if summary.Len() > 0 {
			summary.WriteByte('\n')
		}
		remaining := maxV2CompactionSummaryBytes - summary.Len()
		if remaining <= 0 {
			break
		}
		summary.WriteString(truncateV2CompactionText(*block.Text, remaining))
	}
	return boundedV2CompactionText(summary.String())
}

func boundedV2CompactionText(text string) string {
	return truncateV2CompactionText(text, maxV2CompactionSummaryBytes)
}

func truncateV2CompactionText(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func applyV2CompactionMeta(payload *streams.ContextCompactionPayload, raw json.RawMessage) {
	var meta map[string]any
	if err := json.Unmarshal(raw, &meta); err != nil {
		return
	}
	contextValue, exists := meta["contextCompaction"]
	if !exists {
		return
	}
	if contextValue == nil {
		clearV2CompactionMeta(payload)
		return
	}
	contextMeta, ok := contextValue.(map[string]any)
	if !ok {
		return
	}
	if value, exists := contextMeta["trigger"]; exists {
		if value == nil {
			payload.Trigger = ""
		} else if trigger, ok := value.(string); ok {
			payload.Trigger = boundedV2CompactionText(trigger)
		}
	}
	applyV2CompactionCount(contextMeta, &payload.PreTokens, "pre_tokens", "preTokens")
	applyV2CompactionCount(contextMeta, &payload.PostTokens, "post_tokens", "postTokens")
	applyV2CompactionCount(contextMeta, &payload.DurationMs, "duration_ms", "durationMs")
}

func applyV2CompactionCount(meta map[string]any, target **int64, keys ...string) {
	for _, key := range keys {
		value, exists := meta[key]
		if !exists {
			continue
		}
		if value == nil {
			*target = nil
			return
		}
		if count, ok := v2CompactionInt64(value); ok {
			*target = &count
		}
		return
	}
}

func clearV2CompactionMeta(payload *streams.ContextCompactionPayload) {
	payload.Trigger = ""
	payload.PreTokens = nil
	payload.PostTokens = nil
	payload.DurationMs = nil
}

func v2CompactionInt64(value any) (int64, bool) {
	switch number := value.(type) {
	case int:
		return int64(number), true
	case int32:
		return int64(number), true
	case int64:
		return number, true
	case uint:
		return v2CompactionUint64(uint64(number))
	case uint64:
		return v2CompactionUint64(number)
	case float64:
		return v2CompactionFloat64(number)
	case json.Number:
		parsed, err := number.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func v2CompactionUint64(number uint64) (int64, bool) {
	if number > math.MaxInt64 {
		return 0, false
	}
	return int64(number), true
}

func v2CompactionFloat64(number float64) (int64, bool) {
	if math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) ||
		number < 0 || number > math.MaxInt64 {
		return 0, false
	}
	return int64(number), true
}
