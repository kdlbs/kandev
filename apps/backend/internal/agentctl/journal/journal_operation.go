package journal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	operationEventTurnStarted     = "turn_started"
	operationEventMessageChunk    = "message_chunk"
	operationEventToolCall        = "tool_call"
	operationEventToolUpdate      = "tool_update"
	operationEventUncertain       = "scheduled_turn_uncertain"
	operationEventComplete        = "complete"
	operationToolStatusOpen       = "open"
	operationToolStatusCompleted  = "completed"
	operationToolStatusFailed     = "failed"
	scheduledOperationPrefix      = "opencode-scheduled:"
	maxTrackedOperationsPerStream = 64
	maxOperationTextParts         = 1024
	maxOperationTools             = 128
	maxOperationToolInputBytes    = 32 << 10
	maxScheduledRecoveryReason    = 4 << 10
)

// OperationToolState is the bounded tool snapshot retained for one operation.
type OperationToolState struct {
	ToolCallID string          `json:"toolCallId"`
	Name       string          `json:"name"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Input      json.RawMessage `json:"input,omitempty"`
}

// OperationEvidence summarizes committed lifecycle evidence for one operation.
// The journal persists this bounded state independently of retained events so
// acknowledgement pruning cannot erase started, uncertainty, terminal or
// recovery-ordering evidence.
type OperationEvidence struct {
	OperationID     string
	NativeSessionID string
	AutomationID    string
	Run             int64
	Started         bool
	Terminal        bool
	Uncertain       bool
	UncertainReason string
	TextOffsets     map[string]int
	Tools           []OperationToolState
	TextBytes       int
}

type storedOperation struct {
	OperationID     string                        `json:"operation_id"`
	NativeSessionID string                        `json:"native_session_id,omitempty"`
	AutomationID    string                        `json:"automation_id,omitempty"`
	Run             int64                         `json:"run,omitempty"`
	Started         bool                          `json:"started,omitempty"`
	Terminal        bool                          `json:"terminal,omitempty"`
	Uncertain       bool                          `json:"uncertain,omitempty"`
	UncertainReason string                        `json:"uncertain_reason,omitempty"`
	TextOffsets     map[string]int                `json:"text_offsets,omitempty"`
	Tools           map[string]OperationToolState `json:"tools,omitempty"`
	TextBytes       int                           `json:"text_bytes,omitempty"`
	CreatedAt       time.Time                     `json:"created_at,omitempty"`
	UpdatedAt       time.Time                     `json:"updated_at,omitempty"`
	LastSequence    uint64                        `json:"last_sequence,omitempty"`
}

// OperationEvidence returns the durable evidence for operationID in streamID.
// Retained events remain a read fallback for journals created before bounded
// operation state existed.
func (j *Journal) OperationEvidence(
	ctx context.Context, streamID, operationID string,
) (OperationEvidence, error) {
	var evidence OperationEvidence
	if j == nil || streamID == "" || operationID == "" {
		return evidence, nil
	}
	evidence.OperationID = operationID
	j.mu.RLock()
	defer j.mu.RUnlock()
	db, err := j.dbLocked()
	if err != nil {
		return OperationEvidence{}, err
	}
	if err := ctx.Err(); err != nil {
		return OperationEvidence{}, err
	}
	err = db.View(func(tx *bolt.Tx) error {
		stream, err := decodeStream(tx.Bucket(bucketStreamMeta).Get([]byte(streamID)))
		if err != nil {
			return err
		}
		if stream.StreamID == "" {
			return nil
		}
		if record, ok, err := loadStoredOperationTx(tx, streamID, operationID); err != nil {
			return err
		} else if ok {
			evidence = operationEvidenceFromStored(record)
			return nil
		}
		record := &storedOperation{OperationID: operationID}
		found := false
		if err := scanRetainedOperationEvents(ctx, tx, streamID, func(event Event, payload operationEventPayload) error {
			if operationEventID(event, payload) != operationID || !operationEventRelevant(event) {
				return nil
			}
			found = true
			applyOperationEvent(record, event, payload)
			return nil
		}); err != nil {
			return err
		}
		if found {
			evidence = operationEvidenceFromStored(record)
		}
		return nil
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return OperationEvidence{}, err
	}
	return evidence, nil
}

// OpenOperations returns every operation in the stream that has committed start
// evidence without terminal evidence. Results are ordered by creation time.
func (j *Journal) OpenOperations(ctx context.Context, streamID string) ([]OperationEvidence, error) {
	if j == nil || streamID == "" {
		return nil, nil
	}
	j.mu.RLock()
	defer j.mu.RUnlock()
	db, err := j.dbLocked()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var open []OperationEvidence
	err = db.View(func(tx *bolt.Tx) error {
		stream, err := decodeStream(tx.Bucket(bucketStreamMeta).Get([]byte(streamID)))
		if err != nil {
			return err
		}
		if stream.StreamID == "" {
			return nil
		}
		records, err := j.readOperationRecords(ctx, tx, streamID, stream)
		if err != nil {
			return err
		}
		open = openOperationEvidence(records)
		return nil
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return open, nil
}

// recoveryScheduledOperationsTx returns bounded lifecycle evidence for the
// most recent scheduled operations in one stream, independently of retained
// event pruning.
func (j *Journal) recoveryScheduledOperationsTx(
	ctx context.Context, tx *bolt.Tx, stream *Stream,
) ([]ScheduledOperationSummary, error) {
	if stream == nil {
		return nil, nil
	}
	records, err := j.readOperationRecords(ctx, tx, stream.StreamID, *stream)
	if err != nil {
		return nil, err
	}
	candidates := make([]*storedOperation, 0, len(records))
	for _, record := range records {
		if record == nil || !record.Started || !strings.HasPrefix(record.OperationID, scheduledOperationPrefix) {
			continue
		}
		candidates = append(candidates, record)
	}
	sort.Slice(candidates, func(i, k int) bool {
		if candidates[i].LastSequence != candidates[k].LastSequence {
			return candidates[i].LastSequence > candidates[k].LastSequence
		}
		return candidates[i].OperationID < candidates[k].OperationID
	})
	if len(candidates) > MaxRecoveryScheduledOperations {
		candidates = candidates[:MaxRecoveryScheduledOperations]
	}
	summaries := make([]ScheduledOperationSummary, 0, len(candidates))
	for _, record := range candidates {
		reason := record.UncertainReason
		if len(reason) > maxScheduledRecoveryReason {
			reason = reason[:maxScheduledRecoveryReason]
		}
		summaries = append(summaries, ScheduledOperationSummary{
			OperationID: record.OperationID, NativeSessionID: record.NativeSessionID,
			Started: record.Started, Terminal: record.Terminal,
			Uncertain: record.Uncertain, UncertainReason: reason,
			LastSequence: record.LastSequence,
		})
	}
	return summaries, nil
}

func loadStoredOperationsTx(
	tx *bolt.Tx, streamID string,
) (map[string]*storedOperation, map[string]bool, error) {
	records := make(map[string]*storedOperation)
	durable := make(map[string]bool)
	operations := tx.Bucket(bucketOperations)
	if operations == nil {
		return records, durable, nil
	}
	bucket := operations.Bucket([]byte(streamID))
	if bucket == nil {
		return records, durable, nil
	}
	err := bucket.ForEach(func(key, raw []byte) error {
		if raw == nil {
			return ErrJournalCorrupt
		}
		var record storedOperation
		if err := json.Unmarshal(raw, &record); err != nil {
			return ErrJournalCorrupt
		}
		if record.OperationID == "" {
			record.OperationID = string(key)
		} else if record.OperationID != string(key) {
			return ErrJournalCorrupt
		}
		copyRecord := record
		records[copyRecord.OperationID] = &copyRecord
		durable[copyRecord.OperationID] = true
		return nil
	})
	return records, durable, err
}

func mergeRetainedOperationRecords(
	ctx context.Context, tx *bolt.Tx, streamID string,
	records map[string]*storedOperation, durable map[string]bool,
) error {
	return scanRetainedOperationEvents(ctx, tx, streamID, func(event Event, payload operationEventPayload) error {
		operationID := operationEventID(event, payload)
		if operationID == "" || durable[operationID] || !operationEventRelevant(event) {
			return nil
		}
		record := records[operationID]
		if record == nil {
			record = &storedOperation{OperationID: operationID}
			records[operationID] = record
		}
		applyOperationEvent(record, event, payload)
		return nil
	})
}

func openOperationEvidence(records map[string]*storedOperation) []OperationEvidence {
	ordered := make([]*storedOperation, 0, len(records))
	for _, record := range records {
		if record.Started && !record.Terminal {
			ordered = append(ordered, record)
		}
	}
	sort.Slice(ordered, func(i, k int) bool {
		if !ordered[i].CreatedAt.Equal(ordered[k].CreatedAt) {
			return ordered[i].CreatedAt.Before(ordered[k].CreatedAt)
		}
		return ordered[i].OperationID < ordered[k].OperationID
	})
	open := make([]OperationEvidence, 0, len(ordered))
	for _, record := range ordered {
		open = append(open, operationEvidenceFromStored(record))
	}
	return open
}

// OperationEvents returns the retained events for one operation in stream
// order. Recovery uses the durable OperationEvidence snapshot instead so
// acknowledged history does not remove ordering evidence.
func (j *Journal) OperationEvents(
	ctx context.Context, streamID, operationID string,
) ([]Event, error) {
	if j == nil || streamID == "" || operationID == "" {
		return nil, nil
	}
	j.mu.RLock()
	defer j.mu.RUnlock()
	db, err := j.dbLocked()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var events []Event
	err = db.View(func(tx *bolt.Tx) error {
		return scanRetainedOperationEvents(ctx, tx, streamID, func(event Event, payload operationEventPayload) error {
			if operationEventID(event, payload) == operationID {
				events = append(events, event)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

func scanRetainedOperationEvents(
	ctx context.Context, tx *bolt.Tx, streamID string, visit func(Event, operationEventPayload) error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	streams := tx.Bucket(bucketEvents)
	if streams == nil {
		return nil
	}
	bucket := streams.Bucket([]byte(streamID))
	if bucket == nil {
		return nil
	}
	err := bucket.ForEach(func(_, value []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var event Event
		if err := json.Unmarshal(value, &event); err != nil {
			return ErrJournalCorrupt
		}
		payload := decodeOperationEventPayload(event.Payload)
		if err := ctx.Err(); err != nil {
			return err
		}
		return visit(event, payload)
	})
	if err != nil {
		return err
	}
	return ctx.Err()
}

func loadStoredOperationTx(
	tx *bolt.Tx, streamID, operationID string,
) (*storedOperation, bool, error) {
	operations := tx.Bucket(bucketOperations)
	if operations == nil {
		return nil, false, nil
	}
	bucket := operations.Bucket([]byte(streamID))
	if bucket == nil {
		return nil, false, nil
	}
	raw := bucket.Get([]byte(operationID))
	if raw == nil {
		return nil, false, nil
	}
	var record storedOperation
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, false, ErrJournalCorrupt
	}
	if record.OperationID == "" {
		record.OperationID = operationID
	}
	return &record, true, nil
}

func operationEvidenceFromStored(record *storedOperation) OperationEvidence {
	evidence := OperationEvidence{
		OperationID: record.OperationID, NativeSessionID: record.NativeSessionID,
		AutomationID: record.AutomationID, Run: record.Run,
		Started: record.Started, Terminal: record.Terminal,
		Uncertain: record.Uncertain, UncertainReason: record.UncertainReason,
		TextBytes: record.TextBytes,
	}
	if len(record.TextOffsets) > 0 {
		evidence.TextOffsets = make(map[string]int, len(record.TextOffsets))
		for part, offset := range record.TextOffsets {
			evidence.TextOffsets[part] = offset
		}
	}
	if len(record.Tools) > 0 {
		ids := make([]string, 0, len(record.Tools))
		for id := range record.Tools {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		evidence.Tools = make([]OperationToolState, 0, len(ids))
		for _, id := range ids {
			tool := record.Tools[id]
			if tool.ToolCallID == "" {
				tool.ToolCallID = id
			}
			tool.Input = append(json.RawMessage(nil), tool.Input...)
			evidence.Tools = append(evidence.Tools, tool)
		}
	}
	return evidence
}

func ensureOperationStateOnOpen(tx *bolt.Tx) error {
	if tx.Bucket(bucketOperations) != nil {
		return nil
	}
	if _, err := tx.CreateBucketIfNotExists(bucketOperations); err != nil {
		return err
	}
	events := tx.Bucket(bucketEvents)
	if events == nil {
		return nil
	}
	operations := tx.Bucket(bucketOperations)
	return events.ForEach(func(streamID, value []byte) error {
		if value != nil {
			return nil
		}
		records := make(map[string]*storedOperation)
		if err := events.Bucket(streamID).ForEach(func(_, raw []byte) error {
			var event Event
			if err := json.Unmarshal(raw, &event); err != nil {
				return ErrJournalCorrupt
			}
			payload := decodeOperationEventPayload(event.Payload)
			operationID := operationEventID(event, payload)
			if operationID == "" || !operationEventRelevant(event) {
				return nil
			}
			record := records[operationID]
			if record == nil {
				record = &storedOperation{OperationID: operationID}
				records[operationID] = record
			}
			applyOperationEvent(record, event, payload)
			return nil
		}); err != nil {
			return err
		}
		if len(records) == 0 {
			return nil
		}
		bucket, err := operations.CreateBucketIfNotExists(append([]byte(nil), streamID...))
		if err != nil {
			return err
		}
		for operationID, record := range records {
			raw, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if err := bucket.Put([]byte(operationID), raw); err != nil {
				return err
			}
		}
		_, err = pruneOperationBucket(bucket)
		return err
	})
}

func updateOperationStateTx(tx *bolt.Tx, event Event) (int64, error) {
	payload := decodeOperationEventPayload(event.Payload)
	operationID := operationEventID(event, payload)
	if operationID == "" || !operationEventRelevant(event) {
		return 0, nil
	}
	operations := tx.Bucket(bucketOperations)
	if operations == nil {
		var err error
		operations, err = tx.CreateBucketIfNotExists(bucketOperations)
		if err != nil {
			return 0, err
		}
	}
	streamBucket := operations.Bucket([]byte(event.StreamID))
	var oldRaw []byte
	if streamBucket != nil {
		oldRaw = streamBucket.Get([]byte(operationID))
	}
	if oldRaw == nil && !operationEventCanCreateRecord(event.Type) {
		return 0, nil
	}
	record := storedOperation{OperationID: operationID}
	if len(oldRaw) > 0 {
		if err := json.Unmarshal(oldRaw, &record); err != nil {
			return 0, ErrJournalCorrupt
		}
	}
	applyOperationEvent(&record, event, payload)
	encoded, err := json.Marshal(&record)
	if err != nil {
		return 0, err
	}
	if streamBucket == nil {
		streamBucket, err = operations.CreateBucketIfNotExists([]byte(event.StreamID))
		if err != nil {
			return 0, err
		}
	}
	oldBytes := int64(len(oldRaw))
	delta := int64(len(encoded)) - oldBytes
	if err := streamBucket.Put([]byte(operationID), encoded); err != nil {
		return 0, err
	}
	pruned, err := pruneOperationBucket(streamBucket)
	if err != nil {
		return 0, err
	}
	return delta + pruned, nil
}

func pruneOperationBucket(bucket *bolt.Bucket) (int64, error) {
	type candidate struct {
		key      []byte
		size     int64
		terminal bool
		updated  time.Time
		sequence uint64
	}
	candidates := make([]candidate, 0, maxTrackedOperationsPerStream+1)
	if err := bucket.ForEach(func(key, raw []byte) error {
		if raw == nil {
			return ErrJournalCorrupt
		}
		var record storedOperation
		if err := json.Unmarshal(raw, &record); err != nil {
			return ErrJournalCorrupt
		}
		candidates = append(candidates, candidate{
			key: append([]byte(nil), key...), size: int64(len(raw)),
			terminal: record.Terminal, updated: record.UpdatedAt,
			sequence: record.LastSequence,
		})
		return nil
	}); err != nil {
		return 0, err
	}
	remove := len(candidates) - maxTrackedOperationsPerStream
	if remove <= 0 {
		return 0, nil
	}
	sort.Slice(candidates, func(i, k int) bool {
		left, right := candidates[i], candidates[k]
		if left.terminal != right.terminal {
			return left.terminal
		}
		if !left.updated.Equal(right.updated) {
			return left.updated.Before(right.updated)
		}
		if left.sequence != right.sequence {
			return left.sequence < right.sequence
		}
		return bytes.Compare(left.key, right.key) < 0
	})
	var delta int64
	for index := 0; index < remove; index++ {
		if err := bucket.Delete(candidates[index].key); err != nil {
			return 0, err
		}
		delta -= candidates[index].size
	}
	return delta, nil
}

func operationEventRelevant(event Event) bool {
	switch event.Type {
	case operationEventTurnStarted, operationEventMessageChunk, operationEventToolCall,
		operationEventToolUpdate, operationEventUncertain, operationEventComplete:
		return true
	default:
		return false
	}
}

func operationEventCanCreateRecord(eventType string) bool {
	switch eventType {
	case operationEventTurnStarted, operationEventUncertain, operationEventComplete:
		return true
	default:
		return false
	}
}

func applyOperationEvent(record *storedOperation, event Event, payload operationEventPayload) {
	if record.OperationID == "" {
		record.OperationID = operationEventID(event, payload)
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = event.CreatedAt
	}
	if record.UpdatedAt.IsZero() || event.CreatedAt.After(record.UpdatedAt) {
		record.UpdatedAt = event.CreatedAt
	}
	record.LastSequence = event.Sequence
	if payload.SessionID != "" {
		record.NativeSessionID = payload.SessionID
	}
	if payload.Data.AutomationID != "" {
		record.AutomationID = payload.Data.AutomationID
	}
	if payload.Data.Run > 0 {
		record.Run = payload.Data.Run
	}
	switch event.Type {
	case operationEventTurnStarted:
		record.Started = true
	case operationEventMessageChunk:
		applyOperationText(record, payload)
	case operationEventToolCall:
		applyOperationToolStart(record, payload)
	case operationEventToolUpdate:
		applyOperationToolUpdate(record, payload)
	case operationEventUncertain:
		record.Uncertain = true
		if payload.Data.Reason != "" {
			record.UncertainReason = payload.Data.Reason
		}
	case operationEventComplete:
		record.Terminal = true
		record.TextOffsets = nil
		record.Tools = nil
		record.TextBytes = 0
	}
}

func applyOperationText(record *storedOperation, payload operationEventPayload) {
	if payload.ProtocolMessageID == "" {
		return
	}
	if record.TextOffsets == nil {
		record.TextOffsets = make(map[string]int)
	}
	partKey := fmt.Sprintf("%s:%d", payload.ProtocolMessageID, payload.Data.AssistantOrdinal)
	offset, exists := record.TextOffsets[partKey]
	if payload.Data.TextOffset != nil {
		offset = *payload.Data.TextOffset
	}
	if !exists && len(record.TextOffsets) >= maxOperationTextParts {
		return
	}
	record.TextOffsets[partKey] = offset + len(payload.Text)
	record.TextBytes += len(payload.Text)
}

func applyOperationToolStart(record *storedOperation, payload operationEventPayload) {
	if payload.ToolCallID == "" {
		return
	}
	if record.Tools == nil {
		record.Tools = make(map[string]OperationToolState)
	}
	if _, exists := record.Tools[payload.ToolCallID]; !exists && len(record.Tools) >= maxOperationTools {
		return
	}
	record.Tools[payload.ToolCallID] = OperationToolState{
		ToolCallID: payload.ToolCallID,
		Name:       payload.ToolName,
		Title:      payload.ToolTitle,
		Status:     operationToolStatusOpen,
		Input:      operationToolInput(payload),
	}
}

func applyOperationToolUpdate(record *storedOperation, payload operationEventPayload) {
	if payload.ToolCallID == "" {
		return
	}
	if record.Tools == nil {
		record.Tools = make(map[string]OperationToolState)
	}
	tool, exists := record.Tools[payload.ToolCallID]
	if !exists {
		if len(record.Tools) >= maxOperationTools {
			return
		}
		tool.ToolCallID = payload.ToolCallID
	}
	if payload.ToolName != "" {
		tool.Name = payload.ToolName
	}
	if payload.ToolTitle != "" {
		tool.Title = payload.ToolTitle
	}
	if payload.ToolStatus == operationToolStatusCompleted ||
		payload.ToolStatus == operationToolStatusFailed {
		tool.Status = payload.ToolStatus
	}
	record.Tools[payload.ToolCallID] = tool
}

func operationToolInput(payload operationEventPayload) json.RawMessage {
	if len(payload.Normalized) == 0 {
		return nil
	}
	var normalized struct {
		Generic *struct {
			Input json.RawMessage `json:"input"`
		} `json:"generic"`
	}
	if json.Unmarshal(payload.Normalized, &normalized) != nil ||
		normalized.Generic == nil || len(normalized.Generic.Input) == 0 {
		return nil
	}
	input := bytes.TrimSpace(normalized.Generic.Input)
	if len(input) == 0 || bytes.Equal(input, []byte("null")) ||
		len(input) > maxOperationToolInputBytes || !json.Valid(input) {
		return nil
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, input); err != nil {
		return nil
	}
	return append(json.RawMessage(nil), compact.Bytes()...)
}

func operationEventID(event Event, payload operationEventPayload) string {
	if event.OperationID != "" {
		return event.OperationID
	}
	return payload.OperationID
}

type operationEventPayload struct {
	OperationID       string          `json:"operation_id"`
	SessionID         string          `json:"session_id"`
	Type              string          `json:"type"`
	Text              string          `json:"text"`
	ProtocolMessageID string          `json:"protocol_message_id"`
	ToolCallID        string          `json:"tool_call_id"`
	ToolName          string          `json:"tool_name"`
	ToolTitle         string          `json:"tool_title"`
	ToolStatus        string          `json:"tool_status"`
	Normalized        json.RawMessage `json:"normalized"`
	Data              struct {
		AutomationID     string `json:"automation_id"`
		Run              int64  `json:"automation_run"`
		Reason           string `json:"reason"`
		AssistantOrdinal int    `json:"assistant_ordinal"`
		TextOffset       *int   `json:"text_offset"`
	} `json:"data"`
}

func decodeOperationEventPayload(raw []byte) operationEventPayload {
	var payload operationEventPayload
	if len(raw) == 0 || json.Unmarshal(raw, &payload) != nil {
		return operationEventPayload{}
	}
	return payload
}
