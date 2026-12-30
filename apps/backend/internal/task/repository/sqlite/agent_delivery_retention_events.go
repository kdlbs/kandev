package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// expireAgentDeliveryStreams removes proven replay-expired receipts and moves
// each stream checkpoint past the removed and retained positions.
func (r *Repository) expireAgentDeliveryStreams(
	ctx context.Context,
	tx *sqlx.Tx,
	candidates []agentDeliveryRetentionCandidate,
	now time.Time,
	window agentDeliveryExpiryWindow,
	result *models.AgentDeliveryRetentionBatchResult,
) error {
	for _, group := range retentionCandidateStreamGroups(candidates) {
		if err := ctx.Err(); err != nil {
			return err
		}
		plan := planAgentDeliveryStreamExpiry(group, window)
		if !plan.advances(group[0].retiredSequence) {
			continue
		}
		if err := r.expireAgentDeliveryStream(ctx, tx, &group[0], plan, now, result); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) expireAgentDeliveryStream(
	ctx context.Context,
	tx *sqlx.Tx,
	owner *agentDeliveryRetentionCandidate,
	plan agentDeliveryStreamExpiry,
	now time.Time,
	result *models.AgentDeliveryRetentionBatchResult,
) error {
	if len(plan.removed) > 0 {
		if err := r.deleteAgentDeliveryReceipts(ctx, tx, owner.event.StreamID, plan.removed); err != nil {
			return err
		}
	}
	if err := r.failAgentDeliveryRetention("before_retired_cursor"); err != nil {
		return err
	}
	updated, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE agent_delivery_cursors SET retired_sequence = ?, updated_at = ?
		WHERE stream_id = ? AND retired_sequence = ?`),
		plan.checkpoint, now, owner.event.StreamID, owner.retiredSequence)
	if err != nil {
		return fmt.Errorf("advance retired delivery cursor: %w", err)
	}
	rows, err := updated.RowsAffected()
	if err != nil || rows != 1 {
		if err == nil {
			err = errors.New("retired delivery cursor changed during retention")
		}
		return err
	}
	result.EventRowsRetired += len(plan.removed)
	result.EventRowsRetained.Add(plan.retained)
	return r.failAgentDeliveryRetention("after_retired_cursor")
}

// retentionCandidateStreamGroups splits ordered candidates into one subslice for
// each stream. The groups share storage with the input.
func retentionCandidateStreamGroups(candidates []agentDeliveryRetentionCandidate) [][]agentDeliveryRetentionCandidate {
	var groups [][]agentDeliveryRetentionCandidate
	start := 0
	for index := 1; index <= len(candidates); index++ {
		if index == len(candidates) || candidates[index].event.StreamID != candidates[start].event.StreamID {
			groups = append(groups, candidates[start:index])
			start = index
		}
	}
	return groups
}

func (r *Repository) deleteAgentDeliveryReceipts(
	ctx context.Context,
	tx *sqlx.Tx,
	streamID string,
	removed []*agentDeliveryRetentionCandidate,
) error {
	if err := r.failAgentDeliveryRetention("before_generic_effect"); err != nil {
		return err
	}
	expected := int64(len(removed))
	query, args := agentDeliveryReceiptEffectDelete(streamID, removed)
	deleted, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return fmt.Errorf("delete completed agent delivery event effects: %w", err)
	}
	if err := requireAgentDeliveryRetentionRows(deleted, expected); err != nil {
		return err
	}
	if err := r.failAgentDeliveryRetention("after_generic_effect"); err != nil {
		return err
	}
	query, args = agentDeliveryReceiptDelete(streamID, removed)
	receipts, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return fmt.Errorf("delete retired agent delivery events: %w", err)
	}
	return requireAgentDeliveryRetentionRows(receipts, expected)
}

func agentDeliveryReceiptSequences(removed []*agentDeliveryRetentionCandidate) (string, []any) {
	args := make([]any, 0, len(removed))
	for _, candidate := range removed {
		args = append(args, candidate.event.Sequence)
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(removed)), ","), args
}

func agentDeliveryReceiptEffectDelete(streamID string, removed []*agentDeliveryRetentionCandidate) (string, []any) {
	placeholders, sequences := agentDeliveryReceiptSequences(removed)
	return `
		DELETE FROM agent_delivery_effects
		WHERE stream_id = ? AND sequence IN (` + placeholders + `)
		  AND effect_key = 'agent_delivery.event:' || stream_id || ':' || CAST(sequence AS TEXT)
		  AND effect_type = 'agent_delivery.event'
		  AND state = 'completed' AND completed_at IS NOT NULL`, append([]any{streamID}, sequences...)
}

// Only the exact raw keys validated in this batch can bypass persistent
// compaction. Other receipts keep the compact-hash guards.
func agentDeliveryReceiptDelete(streamID string, removed []*agentDeliveryRetentionCandidate) (string, []any) {
	placeholders, sequences := agentDeliveryReceiptSequences(removed)
	args := append([]any{streamID}, sequences...)
	args = append(args, agentDeliveryPayloadHashVersion)
	query := `
		DELETE FROM agent_delivery_inbox
		WHERE stream_id = ? AND sequence IN (` + placeholders + `)
		  AND ((payload_pruned_at IS NOT NULL AND content_hash <> '' AND hash_version = ?)`
	var direct []*agentDeliveryRetentionCandidate
	for _, candidate := range removed {
		if candidate.directRetirement {
			direct = append(direct, candidate)
		}
	}
	if len(direct) > 0 {
		directPlaceholders, directSequences := agentDeliveryReceiptSequences(direct)
		query += ` OR (payload_pruned_at IS NULL AND sequence IN (` + directPlaceholders + `))`
		args = append(args, directSequences...)
	}
	return query + ")", args
}

func requireAgentDeliveryRetentionRows(result sql.Result, expected int64) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != expected {
		return repoerrors.ErrAgentDeliveryReceiptCorrupt
	}
	return nil
}

func (r *Repository) compactAgentDeliveryCandidates(
	ctx context.Context,
	tx *sqlx.Tx,
	candidates []agentDeliveryRetentionCandidate,
	now time.Time,
	window agentDeliveryExpiryWindow,
	result *models.AgentDeliveryRetentionBatchResult,
) error {
	compact, err := agentDeliveryCandidatesForCompaction(ctx, candidates, window.maxPayloadBytes, result)
	if err != nil || len(compact) == 0 {
		return err
	}
	compact, err = r.verifiedAgentDeliveryCompactionCandidates(ctx, tx, compact, result)
	if err != nil || len(compact) == 0 {
		return err
	}
	for _, candidate := range compact {
		candidate.event.HashVersion = agentDeliveryPayloadHashVersion
		candidate.event.PayloadBytes = int64(len(candidate.event.Payload))
		candidate.payloadPrunedAt = sql.NullTime{Time: now, Valid: true}
		candidate.event.PayloadPrunedAt = &candidate.payloadPrunedAt.Time
	}
	markAgentDeliveryDirectRetirements(candidates, compact, window)
	var retained []*agentDeliveryRetentionCandidate
	for _, candidate := range compact {
		if !candidate.directRetirement {
			retained = append(retained, candidate)
		}
	}
	if err := r.writeAgentDeliveryPayloadCompaction(ctx, tx, retained, now); err != nil {
		return err
	}
	for _, candidate := range compact {
		candidate.event.Payload = []byte{}
		result.EventPayloadsPruned++
		result.PayloadBytesPruned += candidate.event.PayloadBytes
	}
	return nil
}

// markAgentDeliveryDirectRetirements selects the raw rows that this batch also
// deletes, so their payload is not rewritten first.
func markAgentDeliveryDirectRetirements(
	candidates []agentDeliveryRetentionCandidate,
	compact []*agentDeliveryRetentionCandidate,
	window agentDeliveryExpiryWindow,
) {
	raw := make(map[*agentDeliveryRetentionCandidate]struct{}, len(compact))
	for _, candidate := range compact {
		raw[candidate] = struct{}{}
	}
	for _, group := range retentionCandidateStreamGroups(candidates) {
		for _, candidate := range planAgentDeliveryStreamExpiry(group, window).removed {
			if _, ok := raw[candidate]; ok {
				candidate.directRetirement = true
			}
		}
	}
}

func agentDeliveryCandidatesForCompaction(
	ctx context.Context,
	candidates []agentDeliveryRetentionCandidate,
	byteLimit int64,
	result *models.AgentDeliveryRetentionBatchResult,
) ([]*agentDeliveryRetentionCandidate, error) {
	var compact []*agentDeliveryRetentionCandidate
	for index := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidate := &candidates[index]
		if candidate.payloadLoaded {
			result.PayloadBytesRead += int64(len(candidate.event.Payload))
		}
		hash, eligible, err := agentDeliveryCompactionHash(candidate, byteLimit)
		if err != nil {
			return nil, err
		}
		if !eligible {
			continue
		}
		candidate.event.ContentHash = hash
		compact = append(compact, candidate)
	}
	return compact, nil
}

func (r *Repository) verifiedAgentDeliveryCompactionCandidates(
	ctx context.Context,
	tx *sqlx.Tx,
	compact []*agentDeliveryRetentionCandidate,
	result *models.AgentDeliveryRetentionBatchResult,
) ([]*agentDeliveryRetentionCandidate, error) {
	verified := make([]*agentDeliveryRetentionCandidate, 0, len(compact))
	for _, candidate := range compact {
		proven, err := r.agentDeliveryPayloadAccountingProven(
			ctx, tx, candidate.event.EventType, candidate.event.SessionID, candidate.event.Payload,
		)
		if err != nil {
			return nil, err
		}
		if !proven {
			candidate.accountingProtected = true
			result.ProtectedAccountingSkips++
			continue
		}
		verified = append(verified, candidate)
	}
	return verified, nil
}

func (r *Repository) writeAgentDeliveryPayloadCompaction(
	ctx context.Context,
	tx *sqlx.Tx,
	compact []*agentDeliveryRetentionCandidate,
	now time.Time,
) error {
	_, args := agentDeliveryCompactionValues(compact)
	if err := r.failAgentDeliveryRetention("before_hash"); err != nil {
		return err
	}
	if err := r.executeAgentDeliveryCompaction(ctx, tx, args, len(compact), false); err != nil {
		return err
	}
	if err := r.failAgentDeliveryRetention("after_hash"); err != nil {
		return err
	}
	if err := r.failAgentDeliveryRetention("before_payload"); err != nil {
		return err
	}
	args = append(args, []byte{}, now)
	if err := r.executeAgentDeliveryCompaction(ctx, tx, args, len(compact), true); err != nil {
		return err
	}
	if err := r.failAgentDeliveryRetention("after_payload"); err != nil {
		return err
	}
	return nil
}

func (r *Repository) executeAgentDeliveryCompaction(ctx context.Context, tx *sqlx.Tx, args []any, count int, payload bool) error {
	if count == 0 {
		return nil
	}
	hashes, payloads, err := r.agentDeliveryCompactionStatements()
	if err != nil {
		return err
	}
	statement, operation := hashes, "backfill agent delivery event hashes"
	if payload {
		statement, operation = payloads, "prune agent delivery event payloads"
	}
	bound := tx.StmtxContext(ctx, statement)
	defer func() { _ = bound.Close() }()
	updated, err := bound.ExecContext(ctx, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return requireAgentDeliveryRetentionRows(updated, int64(count))
}

func agentDeliveryCompactionHash(candidate *agentDeliveryRetentionCandidate, byteLimit int64) (string, bool, error) {
	if !candidate.cursorIdentityValid || !candidate.canPrune || !candidate.payloadLoaded ||
		candidate.payloadLength < 0 || candidate.payloadLength > byteLimit {
		return "", false, nil
	}
	var wire streams.AgentEvent
	if json.Unmarshal(candidate.event.Payload, &wire) != nil || wire.Type != candidate.event.EventType ||
		wire.Role == authorKindUser || !retentionEventPayloadSupported(wire.Type, candidate.event.Terminal) {
		return "", false, nil
	}
	mode, content := normalizeDecodedAgentDeliveryPayload(&wire, candidate.event.Payload)
	hash := agentDeliveryEventHashNormalized(&candidate.event, mode, content)
	err := validateAgentDeliveryRetentionHash(&candidate.event, hash)
	return hash, err == nil, err
}

func validateAgentDeliveryRetentionHash(event *models.AgentDeliveryEvent, wantHash string) error {
	actualBytes := int64(len(event.Payload))
	switch {
	case event.HashVersion == 0 && event.ContentHash == "":
	case event.HashVersion == agentDeliveryPayloadHashVersion && event.ContentHash == wantHash:
	case event.HashVersion != 0 && event.HashVersion != agentDeliveryPayloadHashVersion:
		return fmt.Errorf("agent delivery event %s/%d: %w", event.StreamID, event.Sequence, repoerrors.ErrAgentDeliveryHashVersion)
	default:
		return fmt.Errorf("agent delivery event %s/%d: %w", event.StreamID, event.Sequence, repoerrors.ErrAgentDeliveryReceiptCorrupt)
	}
	if event.PayloadBytes != 0 && event.PayloadBytes != actualBytes {
		return fmt.Errorf("agent delivery event %s/%d payload byte count: %w", event.StreamID, event.Sequence, repoerrors.ErrAgentDeliveryReceiptCorrupt)
	}
	return nil
}

var agentDeliveryCompactionRowValues = strings.TrimSuffix(strings.Repeat(
	"(CAST(? AS TEXT), CAST(? AS BIGINT), CAST(? AS TEXT), CAST(? AS BIGINT)),",
	agentDeliveryRetentionCandidateLimit,
), ",")

func agentDeliveryCompactionValues(candidates []*agentDeliveryRetentionCandidate) (string, []any) {
	args := make([]any, 0, agentDeliveryRetentionCandidateLimit*4+2)
	for _, candidate := range candidates {
		args = append(args, candidate.event.StreamID, candidate.event.Sequence, candidate.event.ContentHash, int64(len(candidate.event.Payload)))
	}
	for slot := len(candidates); slot < agentDeliveryRetentionCandidateLimit; slot++ {
		args = append(args, nil, nil, nil, nil)
	}
	return agentDeliveryCompactionRowValues, args
}

const agentDeliveryCompactHashesSQL = `
 WITH compaction(stream_id, sequence, content_hash, payload_bytes) AS (VALUES /* values */)
 UPDATE agent_delivery_inbox AS inbox
 SET content_hash=compaction.content_hash, hash_version=1, payload_bytes=compaction.payload_bytes
 FROM compaction
 WHERE (inbox.stream_id, inbox.sequence) IN (SELECT stream_id, sequence FROM compaction)
  AND inbox.stream_id=compaction.stream_id AND inbox.sequence=compaction.sequence
  AND inbox.payload_pruned_at IS NULL`

const agentDeliveryCompactPayloadsSQL = `
 WITH compaction(stream_id, sequence, content_hash, payload_bytes) AS (VALUES /* values */)
 UPDATE agent_delivery_inbox AS inbox
 SET payload=?, payload_pruned_at=?
 FROM compaction
 WHERE (inbox.stream_id, inbox.sequence) IN (SELECT stream_id, sequence FROM compaction)
  AND inbox.stream_id=compaction.stream_id AND inbox.sequence=compaction.sequence
  AND inbox.content_hash=compaction.content_hash AND inbox.hash_version=1
  AND inbox.payload_pruned_at IS NULL`

var agentDeliveryFixedCompactHashesSQL = fixedAgentDeliveryCompactionSQL(agentDeliveryCompactHashesSQL)
var agentDeliveryFixedCompactPayloadsSQL = fixedAgentDeliveryCompactionSQL(agentDeliveryCompactPayloadsSQL)

func fixedAgentDeliveryCompactionSQL(query string) string {
	values, _ := agentDeliveryCompactionValues(nil)
	return strings.Replace(query, "/* values */", values, 1)
}
