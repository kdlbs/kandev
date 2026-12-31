package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

var errDetailPackRowSkip = errors.New("detail pack row skipped")

func detailPackSkipf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errDetailPackRowSkip, fmt.Sprintf(format, args...))
}

func isDetailPackSkipError(err error) bool {
	return errors.Is(err, errDetailPackRowSkip) ||
		errors.Is(err, ErrGitSnapshotFilesInvalid) ||
		errors.Is(err, ErrPackedGitSnapshotCorrupt)
}

type detailPackMessageCandidate struct {
	RowID         int64  `db:"row_id"`
	ID            string `db:"id"`
	Type          string `db:"type"`
	Bytes         int64  `db:"bytes"`
	PayloadDigest string `db:"payload_digest"`
	PayloadSize   int64  `db:"payload_size"`
}

type detailPackMessageRow struct {
	RowID         int64  `db:"row_id"`
	ID            string `db:"id"`
	Type          string `db:"type"`
	Metadata      string `db:"metadata"`
	PayloadDigest string `db:"payload_digest"`
	PayloadSize   int64  `db:"payload_size"`
}

type detailPackMessageOutcome int

const (
	detailPackMessageSkipNoop detailPackMessageOutcome = iota
	detailPackMessageSkipCounted
	detailPackMessageConverted
	detailPackMessageNotDue
)

type detailPackMessagePlan struct {
	outcome     detailPackMessageOutcome
	payload     []byte
	compressed  []byte
	digest      string
	projected   []byte
	incremental bool
	oldBytes    int64
}

type detailPackMessageResult struct {
	outcome  detailPackMessageOutcome
	original int64
	summary  int64
	packed   int64
}

func (r *Repository) processDetailPackMessages(
	ctx context.Context,
	active *detailPackActiveSession,
	state *detailPackBatchState,
) error {
	candidate, found, err := nextDetailPackMessageCandidate(ctx, r.ro, active.session.ID, active.afterMessageRowID)
	if err != nil {
		return err
	}
	if !found {
		return r.completeDetailPackSession(ctx, active, state)
	}
	action := state.admitRow(candidate.Bytes, maxMessagePayloadRehydrateBytes)
	if action == detailPackActionStop {
		state.stop = true
		return nil
	}
	if action == detailPackActionSkip {
		r.markDetailPackMessageVisited(active, candidate.RowID, state, true)
		return nil
	}
	plan, available, err := r.loadDetailPackMessagePlan(ctx, candidate)
	if err != nil {
		return err
	}
	if !available || plan.outcome != detailPackMessageConverted {
		outcome := plan.outcome
		if !available {
			outcome = detailPackMessageSkipCounted
		}
		r.markDetailPackMessageVisited(active, candidate.RowID, state, outcome == detailPackMessageSkipCounted)
		return nil
	}
	return r.convertPlannedDetailPackMessage(ctx, active, candidate, action, plan, state)
}

func (r *Repository) loadDetailPackMessagePlan(
	ctx context.Context,
	candidate detailPackMessageCandidate,
) (detailPackMessagePlan, bool, error) {
	metadataRaw, found, err := loadDetailPackMessageMetadata(ctx, r.ro, candidate.ID)
	if err != nil || !found {
		return detailPackMessagePlan{}, false, err
	}
	row := detailPackMessageRow{
		RowID: candidate.RowID, ID: candidate.ID, Type: candidate.Type,
		Metadata: metadataRaw, PayloadDigest: candidate.PayloadDigest, PayloadSize: candidate.PayloadSize,
	}
	plan, err := planDetailPackMessage(ctx, r.ro, row)
	return plan, true, err
}

func (r *Repository) convertPlannedDetailPackMessage(
	ctx context.Context,
	active *detailPackActiveSession,
	candidate detailPackMessageCandidate,
	action detailPackAction,
	plan detailPackMessagePlan,
	state *detailPackBatchState,
) error {
	if !admitDetailPackPlanBytes(plan.oldBytes, state) {
		return nil
	}
	if r.detailPackAfterMessagePlan != nil {
		r.detailPackAfterMessagePlan()
	}
	oversized := plan.oldBytes > state.options.MaxBytes
	result, err := r.convertDetailPackMessageTx(ctx, active, candidate.ID)
	if err != nil {
		return err
	}
	switch result.outcome {
	case detailPackMessageNotDue:
		r.markDetailPackSessionVisited(active.session.ID, state)
	case detailPackMessageConverted:
		active.afterMessageRowID = candidate.RowID
		state.processed++
		state.progressed = true
		state.result.RowsPacked++
		state.result.OriginalBytes += result.original
		state.result.SummaryBytes += result.summary
		state.result.PackedBytes += result.packed
		state.bytes += plan.oldBytes
		if oversized || action == detailPackActionOversized {
			state.batchFull = true
		}
	default:
		r.markDetailPackMessageVisited(active, candidate.RowID, state, result.outcome == detailPackMessageSkipCounted)
	}
	return nil
}

func admitDetailPackPlanBytes(rowBytes int64, state *detailPackBatchState) bool {
	if rowBytes > state.options.MaxBytes {
		if state.processed > 0 || state.bytes > 0 {
			state.stop = true
			return false
		}
		return true
	}
	if state.processed > 0 && state.bytes+rowBytes > state.options.MaxBytes {
		state.stop = true
		return false
	}
	return true
}

func (r *Repository) markDetailPackMessageVisited(
	active *detailPackActiveSession,
	rowID int64,
	state *detailPackBatchState,
	counted bool,
) {
	active.afterMessageRowID = rowID
	state.processed++
	state.progressed = true
	if counted {
		state.result.RowsSkipped++
	}
}

func nextDetailPackMessageCandidate(
	ctx context.Context,
	q detailPackQueryer,
	sessionID string,
	afterRowID int64,
) (detailPackMessageCandidate, bool, error) {
	var candidate detailPackMessageCandidate
	err := sqlx.GetContext(ctx, q, &candidate, q.Rebind(`
		SELECT m.rowid AS row_id, m.id, COALESCE(m.type, '') AS type,
		       COALESCE(LENGTH(CAST(COALESCE(m.metadata, '') AS BLOB)), 0) AS bytes,
		       COALESCE(m.payload_digest, '') AS payload_digest,
		       COALESCE(m.payload_size, 0) AS payload_size
		FROM task_session_messages m
		WHERE m.task_session_id = ? AND m.rowid > ?
		  AND COALESCE(m.payload_digest, '') = ''
		  AND (EXISTS (SELECT 1 FROM task_message_shell_output h WHERE h.message_id = m.id)
		       OR COALESCE(m.metadata, '') LIKE '%shell_exec%'
		       OR COALESCE(m.metadata, '') LIKE '%shell_output_storage%')
		ORDER BY m.rowid LIMIT 1`), sessionID, afterRowID)
	if errors.Is(err, sql.ErrNoRows) {
		return detailPackMessageCandidate{}, false, nil
	}
	if err != nil {
		return detailPackMessageCandidate{}, false, fmt.Errorf("find detail packing message: %w", err)
	}
	return candidate, true, nil
}

func loadDetailPackMessageMetadata(ctx context.Context, q detailPackQueryer, messageID string) (string, bool, error) {
	var raw string
	err := sqlx.GetContext(ctx, q, &raw, q.Rebind(`
		SELECT COALESCE(metadata, '') FROM task_session_messages WHERE id = ?`), messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read detail packing message metadata: %w", err)
	}
	return raw, true, nil
}

func readDetailPackMessageRow(ctx context.Context, tx *sqlx.Tx, sessionID, messageID string) (detailPackMessageRow, bool, error) {
	var row detailPackMessageRow
	err := sqlx.GetContext(ctx, tx, &row, tx.Rebind(`
		SELECT rowid AS row_id, id, COALESCE(type, '') AS type,
		       COALESCE(metadata, '') AS metadata,
		       COALESCE(payload_digest, '') AS payload_digest,
		       COALESCE(payload_size, 0) AS payload_size
		FROM task_session_messages WHERE id = ? AND task_session_id = ?`), messageID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return detailPackMessageRow{}, false, nil
	}
	if err != nil {
		return detailPackMessageRow{}, false, err
	}
	return row, true, nil
}

func planDetailPackMessage(
	ctx context.Context,
	q detailPackQueryer,
	row detailPackMessageRow,
) (detailPackMessagePlan, error) {
	if int64(len(row.Metadata)) > maxMessagePayloadRehydrateBytes {
		return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(row.Metadata), &metadata); err != nil {
		return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
	}
	if models.ToolPayloadRemoved(metadata) || row.PayloadDigest != "" || hasNonterminalToolStatus(metadata) {
		return detailPackMessagePlan{outcome: detailPackMessageSkipNoop}, nil
	}
	output, oldBytes, skipOutcome, skip, err := extractDetailPackMessageOutput(ctx, q, row, metadata)
	if err != nil {
		return detailPackMessagePlan{}, err
	}
	if skip {
		return detailPackMessagePlan{outcome: skipOutcome}, nil
	}
	return buildDetailPackMessagePlan(metadata, output, oldBytes)
}

func extractDetailPackMessageOutput(
	ctx context.Context,
	q detailPackQueryer,
	row detailPackMessageRow,
	metadata map[string]any,
) (models.ShellExecOutputSnapshot, int64, detailPackMessageOutcome, bool, error) {
	oldBytes := int64(len(row.Metadata))
	if models.HasIncrementalShellOutput(metadata) {
		return extractIncrementalDetailPackOutput(ctx, q, row, oldBytes)
	}
	extracted, ok := models.ExtractShellExecOutput(metadata)
	if !ok {
		if hasNormalizedShellKind(metadata) {
			return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipCounted, true, nil
		}
		return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipNoop, true, nil
	}
	if len(extracted.Stdout)+len(extracted.Stderr) <= largeMessagePayloadThresholdBytes {
		return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipNoop, true, nil
	}
	return extracted, oldBytes, detailPackMessageSkipNoop, false, nil
}

func extractIncrementalDetailPackOutput(
	ctx context.Context,
	q detailPackQueryer,
	row detailPackMessageRow,
	oldBytes int64,
) (models.ShellExecOutputSnapshot, int64, detailPackMessageOutcome, bool, error) {
	head, err := loadShellOutputHead(ctx, q, row.ID)
	if err != nil {
		return models.ShellExecOutputSnapshot{}, 0, 0, false, fmt.Errorf("load detail packing shell head: %w", err)
	}
	if head == nil {
		return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipCounted, true, nil
	}
	state, err := shellOutputStateTx(ctx, q, row.ID, head)
	if err != nil {
		if errors.Is(err, streams.ErrShellOutputBaseline) || isDetailPackJSONError(err) {
			return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipCounted, true, nil
		}
		return models.ShellExecOutputSnapshot{}, 0, 0, false, fmt.Errorf("read detail packing shell chunks: %w", err)
	}
	if len(state.Output.Stdout)+len(state.Output.Stderr) <= largeMessagePayloadThresholdBytes {
		return models.ShellExecOutputSnapshot{}, oldBytes, detailPackMessageSkipNoop, true, nil
	}
	chunkBytes, err := detailPackShellChunkBytes(ctx, q, row.ID)
	if err != nil {
		return models.ShellExecOutputSnapshot{}, 0, 0, false, err
	}
	output := models.ShellExecOutputSnapshot{
		ExitCode: state.Output.ExitCode, Stdout: state.Output.Stdout,
		Stderr: state.Output.Stderr, Truncated: state.Output.Truncated,
	}
	return output, oldBytes + chunkBytes + int64(len(head.Header)+len(head.Identity)), detailPackMessageSkipNoop, false, nil
}

func buildDetailPackMessagePlan(
	metadata map[string]any,
	output models.ShellExecOutputSnapshot,
	oldBytes int64,
) (detailPackMessagePlan, error) {
	payloadBytes, err := json.Marshal(output)
	if err != nil {
		return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
	}
	digest := sha256Hex(payloadBytes)
	compressed, err := prepareVerifiedMessagePayload(payloadBytes, digest)
	if err != nil {
		if isDetailPackSkipError(err) {
			return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
		}
		return detailPackMessagePlan{}, err
	}
	projected, err := json.Marshal(models.ProjectMessageMetadata(metadata))
	if err != nil {
		return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
	}
	if int64(len(projected)+len(compressed)) >= oldBytes {
		return detailPackMessagePlan{outcome: detailPackMessageSkipCounted}, nil
	}
	return detailPackMessagePlan{
		outcome: detailPackMessageConverted, payload: payloadBytes, compressed: compressed,
		digest: digest, projected: projected, incremental: models.HasIncrementalShellOutput(metadata),
		oldBytes: oldBytes,
	}, nil
}

func isDetailPackJSONError(err error) bool {
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.As(err, &syntax) || errors.As(err, &typeErr)
}

func hasNormalizedShellKind(metadata map[string]any) bool {
	normalized, ok := metadata["normalized"].(map[string]any)
	if !ok {
		return false
	}
	kind, _ := normalized["kind"].(string)
	return kind == "shell_exec"
}

func hasNonterminalToolStatus(metadata map[string]any) bool {
	raw, exists := metadata["status"]
	if !exists || raw == nil {
		return false
	}
	status, ok := raw.(string)
	if !ok {
		return true
	}
	if status == "" {
		return false
	}
	switch status {
	case shellToolStatusComplete, shellToolStatusCompleted, shellToolStatusSuccess,
		shellToolStatusError, shellToolStatusFailed, shellToolStatusCancelled:
		return false
	default:
		return true
	}
}

func detailPackShellChunkBytes(ctx context.Context, q shellOutputQueryer, messageID string) (int64, error) {
	var total int64
	if err := q.QueryRowContext(ctx, q.Rebind(`
		SELECT COALESCE(SUM(LENGTH(content)), 0) FROM task_message_shell_output_chunks WHERE message_id = ?`), messageID).Scan(&total); err != nil {
		return 0, fmt.Errorf("measure detail packing shell chunks: %w", err)
	}
	return total, nil
}

func prepareVerifiedMessagePayload(payload []byte, digest string) ([]byte, error) {
	if sha256Hex(payload) != digest {
		return nil, detailPackSkipf("payload digest mismatch")
	}
	compressed, err := gzipCompress(payload)
	if err != nil {
		return nil, detailPackSkipf("compress payload: %v", err)
	}
	decoded, err := gzipDecompressExpectedSize(compressed, maxMessagePayloadRehydrateBytes, int64(len(payload)))
	if err != nil {
		return nil, detailPackSkipf("decompress written payload: %v", err)
	}
	if !bytes.Equal(decoded, payload) || sha256Hex(decoded) != digest {
		return nil, detailPackSkipf("written payload verification failed")
	}
	return compressed, nil
}

func storeVerifiedMessagePayloadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	digest string,
	payload, compressed []byte,
) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO task_message_payloads (digest, compressed_content, uncompressed_size, compressed_size, created_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (digest) DO NOTHING`), digest, compressed, len(payload), len(compressed)); err != nil {
		return fmt.Errorf("store detail packing payload: %w", err)
	}
	var stored []byte
	var uncompressedSize, compressedSize int64
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT compressed_content, uncompressed_size, compressed_size
		FROM task_message_payloads WHERE digest = ?`), digest).Scan(&stored, &uncompressedSize, &compressedSize); err != nil {
		return fmt.Errorf("verify stored detail packing payload: %w", err)
	}
	if int64(len(stored)) != compressedSize || uncompressedSize != int64(len(payload)) || compressedSize < 0 {
		return detailPackSkipf("stored payload sizes do not match")
	}
	decoded, err := gzipDecompressExpectedSize(stored, maxMessagePayloadRehydrateBytes, uncompressedSize)
	if err != nil {
		return detailPackSkipf("stored payload decompression failed: %v", err)
	}
	if !bytes.Equal(decoded, payload) || sha256Hex(decoded) != digest {
		return detailPackSkipf("stored payload digest mismatch")
	}
	return nil
}

type detailPackMessageTxState struct {
	row  detailPackMessageRow
	plan detailPackMessagePlan
}

func (r *Repository) convertDetailPackMessageTx(
	ctx context.Context,
	active *detailPackActiveSession,
	messageID string,
) (detailPackMessageResult, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return detailPackMessageResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	prepared, outcome, err := prepareDetailPackMessageTx(ctx, tx, active, messageID)
	if err != nil {
		return detailPackMessageResult{}, err
	}
	if outcome != detailPackMessageConverted {
		return detailPackMessageResult{outcome: outcome}, nil
	}
	applied, err := r.writeDetailPackMessageTx(ctx, tx, prepared)
	if err != nil {
		if isDetailPackSkipError(err) {
			return detailPackMessageResult{outcome: detailPackMessageSkipCounted}, nil
		}
		return detailPackMessageResult{}, err
	}
	if !applied {
		return detailPackMessageResult{outcome: detailPackMessageSkipNoop}, nil
	}
	if err := r.maybeFailDetailPacking("before_commit"); err != nil {
		return detailPackMessageResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return detailPackMessageResult{}, err
	}
	if err := r.maybeFailDetailPacking("after_commit"); err != nil {
		return detailPackMessageResult{}, err
	}
	return detailPackMessageResult{
		outcome: detailPackMessageConverted, original: prepared.plan.oldBytes,
		summary: int64(len(prepared.plan.projected)), packed: int64(len(prepared.plan.compressed)),
	}, nil
}

func prepareDetailPackMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	active *detailPackActiveSession,
	messageID string,
) (detailPackMessageTxState, detailPackMessageOutcome, error) {
	unchanged, err := detailPackFenceHolds(ctx, tx, active)
	if err != nil {
		return detailPackMessageTxState{}, 0, err
	}
	if !unchanged {
		return detailPackMessageTxState{}, detailPackMessageNotDue, nil
	}
	row, found, err := readDetailPackMessageRow(ctx, tx, active.session.ID, messageID)
	if err != nil {
		return detailPackMessageTxState{}, 0, err
	}
	if !found {
		return detailPackMessageTxState{}, detailPackMessageSkipNoop, nil
	}
	plan, err := planDetailPackMessage(ctx, tx, row)
	if err != nil {
		if isDetailPackSkipError(err) {
			return detailPackMessageTxState{}, detailPackMessageSkipCounted, nil
		}
		return detailPackMessageTxState{}, 0, err
	}
	if plan.outcome != detailPackMessageConverted {
		return detailPackMessageTxState{}, plan.outcome, nil
	}
	return detailPackMessageTxState{row: row, plan: plan}, detailPackMessageConverted, nil
}

func (r *Repository) writeDetailPackMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	prepared detailPackMessageTxState,
) (bool, error) {
	if err := storeVerifiedMessagePayloadTx(ctx, tx, prepared.plan.digest, prepared.plan.payload, prepared.plan.compressed); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_session_messages
		SET metadata = ?, payload_digest = ?, payload_size = ?
		WHERE id = ? AND metadata = ? AND COALESCE(payload_digest, '') = ''`),
		string(prepared.plan.projected), prepared.plan.digest, len(prepared.plan.payload),
		prepared.row.ID, prepared.row.Metadata)
	if err != nil {
		return false, fmt.Errorf("store projected detail message: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		return false, err
	}
	if prepared.plan.incremental {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_message_shell_output_chunks WHERE message_id = ?`), prepared.row.ID); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_message_shell_output WHERE message_id = ?`), prepared.row.ID); err != nil {
			return false, err
		}
	}
	return true, nil
}
