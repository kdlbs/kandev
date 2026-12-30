package journal

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"sync"

	bolt "go.etcd.io/bbolt"
)

var (
	eventPayloadField = []byte(`,"payload":`)
	eventTypeField    = []byte(`,"type":"`)
)

// The journal writer puts the type directly before the base64 payload. Unescaped
// quotes cannot occur inside a JSON string, so matching the raw field names is
// exact. Any other envelope is unknown and needs retained-event reconstruction.
func retainedEventType(raw []byte) ([]byte, bool) {
	const maxHeader = 2048
	header := raw[:min(len(raw), maxHeader)]
	end := bytes.Index(header, eventPayloadField)
	if end <= 0 || header[0] != '{' || header[end-1] != '"' {
		return nil, false
	}
	start := bytes.LastIndex(header[:end], eventTypeField)
	if start < 0 {
		return nil, false
	}
	start += len(eventTypeField)
	if start >= end-1 {
		return nil, false
	}
	eventType := header[start : end-1]
	return eventType, bytes.IndexByte(eventType, '"') < 0 && bytes.IndexByte(eventType, '\\') < 0
}

// operationCoverage remembers, per stream, the last retained event that the
// operation index does not cover. Only a writer that predates the index can
// leave one, and it cannot run while this handle is open, so one check per
// handle is enough: every later append updates the index atomically.
type operationCoverage struct {
	mu         sync.Mutex
	unverified map[string]uint64
}

func (c *operationCoverage) lastUnverified(ctx context.Context, tx *bolt.Tx, streamID string) (uint64, error) {
	c.mu.Lock()
	sequence, known := c.unverified[streamID]
	c.mu.Unlock()
	if known {
		return sequence, nil
	}
	sequence, err := findUnverifiedOperation(ctx, tx, streamID)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unverified == nil {
		c.unverified = make(map[string]uint64)
	}
	c.unverified[streamID] = sequence
	return sequence, nil
}

func findUnverifiedOperation(ctx context.Context, tx *bolt.Tx, streamID string) (uint64, error) {
	streams := tx.Bucket(bucketEvents)
	if streams == nil {
		return 0, nil
	}
	bucket := streams.Bucket([]byte(streamID))
	if bucket == nil {
		return 0, nil
	}
	cursor := bucket.Cursor()
	for key, raw := cursor.Last(); key != nil; key, raw = cursor.Prev() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if len(key) != 8 {
			return 0, ErrJournalCorrupt
		}
		sequence := binary.BigEndian.Uint64(key)
		eventType, known := retainedEventType(raw)
		if known && string(eventType) != operationEventTurnStarted {
			continue
		}
		if !known || !hasIndexedStart(tx, streamID, sequence, raw) {
			return sequence, nil
		}
	}
	return 0, nil
}

func hasIndexedStart(tx *bolt.Tx, streamID string, sequence uint64, raw []byte) bool {
	var event Event
	if err := json.Unmarshal(raw, &event); err != nil {
		return false
	}
	operationID := event.OperationID
	if operationID == "" {
		operationID = operationEventID(event, decodeOperationEventPayload(event.Payload))
	}
	if operationID == "" {
		return true
	}
	record, found, err := loadStoredOperationTx(tx, streamID, operationID)
	return err == nil && found && record.Started && record.LastSequence >= sequence
}

// readOperationRecords returns the stored records alone when they cover every
// retained start, and otherwise merges them with the retained events.
func (j *Journal) readOperationRecords(
	ctx context.Context, tx *bolt.Tx, streamID string, stream Stream,
) (map[string]*storedOperation, error) {
	records, durable, err := loadStoredOperationsTx(tx, streamID)
	if err != nil {
		return nil, err
	}
	if stream.HighWater == stream.Acknowledged {
		return records, ctx.Err()
	}
	// Eviction only happens at the limit, so a full index proves nothing.
	if len(records) < maxTrackedOperationsPerStream {
		unverified, err := j.coverage.lastUnverified(ctx, tx, streamID)
		if err != nil {
			return nil, err
		}
		if unverified <= stream.Acknowledged {
			return records, ctx.Err()
		}
	}
	if err := mergeRetainedOperationRecords(ctx, tx, streamID, records, durable); err != nil {
		return nil, err
	}
	return records, nil
}
