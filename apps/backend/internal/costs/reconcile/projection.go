package reconcile

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/gob"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagecorrection"
)

const maxRetainedProjectionFacts = 200

// applyRetainedProjectionCorrectionTx overlays a reviewed correction on the
// retained native retention copy and the currently published canonical fact
// and contribution rows inside the same transaction. Imported winners and
// collector state are left untouched. When analytics retention is not
// installed this is a no-op. Eligible projections must update completely or
// the transaction fails closed.
func applyRetainedProjectionCorrectionTx(
	ctx context.Context, tx *sqlx.Tx, driver, workspaceID string,
	entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	_ = driver
	installed, err := analyticsProjectionInstalled(ctx, tx)
	if err != nil {
		return err
	}
	if !installed {
		return nil
	}
	if entry.Kind == entryKindAdd {
		return errors.New("retained projection cannot represent an added native contribution; rebuild before repair")
	}
	if entry.Kind == entryKindMove {
		return moveRetainedProjectionTx(ctx, tx, driver, workspaceID, entry)
	}
	if delta == (usagecorrection.Values{}) {
		return nil
	}
	if err := updateRetainedNativeBucketTx(ctx, tx, workspaceID, entry, delta); err != nil {
		return err
	}
	return updatePublishedNativeFactsTx(ctx, tx, workspaceID, entry, delta)
}

func analyticsProjectionInstalled(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	for _, table := range []string{
		"session_usage_buckets", "usage_scopes", "usage_subjects",
		"usage_canonical_facts", "usage_projection_contributions",
	} {
		exists, err := relationExists(ctx, tx, table)
		if err != nil || !exists {
			return false, err
		}
	}
	return true, nil
}

func markProjectionRepairPendingTx(ctx context.Context, tx *sqlx.Tx, workspaceID, taskID, sessionID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE usage_subjects
		   SET work_repair_pending = 1
		 WHERE task_id = ? AND session_id = ?
		   AND scope_id IN (SELECT scope_id FROM usage_scopes WHERE workspace_id = ?)`),
		taskID, sessionID, workspaceID)
	if err != nil && !isMissingRelation(err) {
		return err
	}
	return nil
}

func updateRetainedNativeBucketTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	res, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE session_usage_buckets
		   SET cost_subcents = COALESCE(cost_subcents, 0) + ?,
		       input_tokens = COALESCE(input_tokens, 0) + ?,
		       cache_read_tokens = COALESCE(cache_read_tokens, 0) + ?,
		       cache_write_tokens = COALESCE(cache_write_tokens, 0) + ?,
		       output_tokens = COALESCE(output_tokens, 0) + ?,
		       total_tokens = COALESCE(total_tokens, 0) + ?,
		       revision = revision + 1
		 WHERE source = 'native' AND source_record_id = ?
		   AND scope_id IN (SELECT scope_id FROM usage_scopes WHERE workspace_id = ?)
		   AND task_id = ?`),
		delta.CostSubcents, delta.TokensIn, delta.TokensCachedRead, delta.TokensCachedWrite,
		delta.TokensOut, delta.TokensTotal, entry.TargetEventID, workspaceID, entry.TaskID)
	if err != nil {
		if isMissingRelation(err) {
			return errors.New("retained native bucket store unavailable")
		}
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("retained native bucket missing for %s; refusing a partial repair", opaqueRef("event", entry.TargetEventID))
	}
	return nil
}

//nolint:cyclop,funlen // Projection moves update buckets, facts, contributions, and summaries with fail-closed checks.
func moveRetainedProjectionTx(
	ctx context.Context, tx *sqlx.Tx, driver, workspaceID string, entry usagecorrection.Entry,
) error {
	installed, err := analyticsProjectionInstalled(ctx, tx)
	if err != nil {
		return err
	}
	if !installed {
		return nil
	}
	res, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE session_usage_buckets
		   SET task_id = ?, session_id = ?, revision = revision + 1
		 WHERE source = 'native' AND source_record_id = ?
		   AND scope_id IN (SELECT scope_id FROM usage_scopes WHERE workspace_id = ?)
		   AND task_id = ? AND COALESCE(session_id, '') = ?`),
		entry.TaskID, entry.SessionID, entry.TargetEventID, workspaceID,
		entry.SourceTaskID, entry.SourceSessionID)
	if err != nil {
		if isMissingRelation(err) {
			return errors.New("retained native bucket store unavailable")
		}
		return err
	}
	if affected, err := res.RowsAffected(); err != nil {
		return err
	} else if affected != 1 {
		return fmt.Errorf("retained native bucket missing for move %s", opaqueRef("event", entry.TargetEventID))
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE usage_canonical_facts
		   SET task_id = ?, session_id = ?
		 WHERE scope_id IN (SELECT scope_id FROM usage_scopes WHERE workspace_id = ?)
		   AND task_id = ? AND session_id = ?`),
		entry.TaskID, entry.SessionID, workspaceID, entry.SourceTaskID, entry.SourceSessionID); err != nil && !isMissingRelation(err) {
		return err
	}
	// Repair gob fact payload attribution alongside the indexed columns.
	type movedFact struct {
		ScopeID, Gen, WorkKey, BuildID, FactKey, Payload string
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT f.scope_id, f.generation, f.work_key, f.build_id, f.fact_key, f.payload
		  FROM usage_canonical_facts f
		  JOIN usage_projection_scopes s ON s.scope_id = f.scope_id AND s.active_generation = f.generation
		  JOIN usage_scopes u ON u.scope_id = f.scope_id
		 WHERE u.workspace_id = ? AND f.task_id = ? AND f.session_id = ?`),
		workspaceID, entry.TaskID, entry.SessionID)
	if err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return err
	}
	var facts []movedFact
	for rows.Next() {
		var fact movedFact
		if err := rows.Scan(&fact.ScopeID, &fact.Gen, &fact.WorkKey, &fact.BuildID, &fact.FactKey, &fact.Payload); err != nil {
			_ = rows.Close()
			return err
		}
		facts = append(facts, fact)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, row := range facts {
		var fact analyticsmodels.UsageCanonicalFact
		raw, decodeErr := base64.StdEncoding.DecodeString(row.Payload)
		if decodeErr != nil || gob.NewDecoder(bytes.NewReader(raw)).Decode(&fact) != nil {
			return fmt.Errorf("retained canonical fact decode failed for %s", opaqueRef("event", entry.TargetEventID))
		}
		if fact.Measurement.Source != "native" || fact.Measurement.SourceRecordID != entry.TargetEventID {
			continue
		}
		fact.Measurement.TaskID = entry.TaskID
		fact.Measurement.SessionID = entry.SessionID
		var buffer bytes.Buffer
		if err := gob.NewEncoder(&buffer).Encode(fact); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE usage_canonical_facts SET task_id = ?, session_id = ?, payload = ?
			 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ?`),
			entry.TaskID, entry.SessionID, base64.StdEncoding.EncodeToString(buffer.Bytes()),
			row.ScopeID, row.Gen, row.BuildID, row.FactKey); err != nil {
			return err
		}
	}
	return markProjectionRepairPendingTx(ctx, tx, workspaceID, entry.TaskID, entry.SessionID)
}

// updatePublishedNativeFactsTx updates every active native fact and
// contribution matching the corrected event. More than the bounded page size
// or any undecodable/missing projection fails closed instead of partially
// applying a repair.
//
//nolint:cyclop,gocognit,funlen // Published native facts and contributions update together after verification.
func updatePublishedNativeFactsTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	type factRow struct {
		ScopeID string `db:"scope_id"`
		Gen     string `db:"generation"`
		WorkKey string `db:"work_key"`
		BuildID string `db:"build_id"`
		FactKey string `db:"fact_key"`
		Payload string `db:"payload"`
	}
	var eligible int
	if err := tx.GetContext(ctx, &eligible, tx.Rebind(`
		SELECT COUNT(*)
		  FROM usage_canonical_facts f
		  JOIN usage_projection_scopes s ON s.scope_id = f.scope_id AND s.active_generation = f.generation
		  JOIN usage_scopes u ON u.scope_id = f.scope_id
		 WHERE u.workspace_id = ? AND f.task_id = ? AND f.session_id = ?`),
		workspaceID, entry.TaskID, entry.SessionID); err != nil {
		if isMissingRelation(err) {
			return errors.New("published native fact store unavailable")
		}
		return err
	}
	if eligible > maxRetainedProjectionFacts {
		return fmt.Errorf("published native facts for session exceed bounded repair cap (%d)", maxRetainedProjectionFacts)
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT f.scope_id, f.generation, f.work_key, f.build_id, f.fact_key, f.payload
		  FROM usage_canonical_facts f
		  JOIN usage_projection_scopes s ON s.scope_id = f.scope_id AND s.active_generation = f.generation
		  JOIN usage_scopes u ON u.scope_id = f.scope_id
		 WHERE u.workspace_id = ? AND f.task_id = ? AND f.session_id = ?
		 ORDER BY f.scope_id, f.generation, f.build_id, f.fact_key`),
		workspaceID, entry.TaskID, entry.SessionID)
	if err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return err
	}
	var facts []factRow
	for rows.Next() {
		var row factRow
		if err := rows.Scan(&row.ScopeID, &row.Gen, &row.WorkKey, &row.BuildID, &row.FactKey, &row.Payload); err != nil {
			_ = rows.Close()
			return err
		}
		facts = append(facts, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	matched := 0
	for _, row := range facts {
		var fact analyticsmodels.UsageCanonicalFact
		raw, decodeErr := base64.StdEncoding.DecodeString(row.Payload)
		if decodeErr != nil {
			return fmt.Errorf("published native fact payload decode failed for %s", opaqueRef("event", entry.TargetEventID))
		}
		if gob.NewDecoder(bytes.NewReader(raw)).Decode(&fact) != nil {
			return fmt.Errorf("published native fact payload gob decode failed for %s", opaqueRef("event", entry.TargetEventID))
		}
		if fact.Measurement.Source != "native" || fact.Measurement.SourceRecordID != entry.TargetEventID {
			continue
		}
		matched++
		adjustNullableInt(&fact.Measurement.InputTokens, delta.TokensIn)
		adjustNullableInt(&fact.Measurement.OutputTokens, delta.TokensOut)
		adjustNullableInt(&fact.Measurement.CacheReadTokens, delta.TokensCachedRead)
		adjustNullableInt(&fact.Measurement.CacheWriteTokens, delta.TokensCachedWrite)
		adjustNullableInt(&fact.Measurement.TotalTokens, delta.TokensTotal)
		adjustNullableInt(&fact.Measurement.CostSubcents, delta.CostSubcents)
		fact.Measurement.Revision++
		var buffer bytes.Buffer
		if err := gob.NewEncoder(&buffer).Encode(fact); err != nil {
			return err
		}
		updated := base64.StdEncoding.EncodeToString(buffer.Bytes())
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE usage_canonical_facts SET payload = ?
			 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ?`),
			updated, row.ScopeID, row.Gen, row.BuildID, row.FactKey); err != nil {
			return err
		}
		costResult, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE usage_projection_contributions
			   SET cost_subcents = COALESCE(cost_subcents, 0) + ?,
			       rate_tokens = CASE WHEN rate_tokens IS NULL THEN NULL ELSE COALESCE(rate_tokens, 0) + ? END
			 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ? AND metric_kind = 'cost'`),
			delta.CostSubcents, delta.TokensTotal, row.ScopeID, row.Gen, row.BuildID, row.FactKey)
		if err != nil {
			if isMissingRelation(err) {
				return errors.New("published native contribution store unavailable")
			}
			return err
		}
		tokensResult, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE usage_projection_contributions
			   SET input_tokens = COALESCE(input_tokens, 0) + ?,
			       output_tokens = COALESCE(output_tokens, 0) + ?,
			       cache_read_tokens = COALESCE(cache_read_tokens, 0) + ?,
			       cache_write_tokens = COALESCE(cache_write_tokens, 0) + ?,
			       total_tokens = COALESCE(total_tokens, 0) + ?,
			       source_total_tokens = CASE WHEN source_total_tokens IS NULL THEN NULL ELSE COALESCE(source_total_tokens, 0) + ? END
			 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ? AND metric_kind = 'tokens'`),
			delta.TokensIn, delta.TokensOut, delta.TokensCachedRead, delta.TokensCachedWrite,
			delta.TokensTotal, delta.TokensTotal, row.ScopeID, row.Gen, row.BuildID, row.FactKey)
		if err != nil {
			if isMissingRelation(err) {
				return errors.New("published native contribution store unavailable")
			}
			return err
		}
		costAffected, err := costResult.RowsAffected()
		if err != nil {
			return err
		}
		tokensAffected, err := tokensResult.RowsAffected()
		if err != nil {
			return err
		}
		if costAffected == 0 || tokensAffected == 0 {
			return fmt.Errorf("published native contribution missing for %s", opaqueRef("event", entry.TargetEventID))
		}
		if err := updateRetainedProjectionSummariesTx(ctx, tx, row.ScopeID, row.Gen, row.BuildID, row.FactKey, delta); err != nil {
			return err
		}
	}
	if eligible > 0 && matched == 0 {
		return fmt.Errorf("published native fact missing for %s; refusing a partial repair", opaqueRef("event", entry.TargetEventID))
	}
	return nil
}

func updateRetainedProjectionSummariesTx(
	ctx context.Context, tx *sqlx.Tx, scopeID, generation, buildID, factKey string, delta usagecorrection.Values,
) error {
	summaryPredicate := `summary_key IN (
		SELECT DISTINCT summary_key FROM usage_projection_contributions
		 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ?)`
	argsBase := []interface{}{scopeID, generation, scopeID, generation, buildID, factKey}
	for _, table := range []string{"usage_daily_summaries", "usage_lifetime_summaries"} {
		if delta.CostSubcents != 0 {
			if _, err := tx.ExecContext(ctx, tx.Rebind(`
				UPDATE `+table+`
				   SET cost_subcents = COALESCE(cost_subcents, 0) + ?,
				       rate_tokens = CASE WHEN rate_tokens IS NULL THEN NULL ELSE COALESCE(rate_tokens, 0) + ? END
				 WHERE scope_id = ? AND generation = ? AND metric_kind = 'cost' AND `+summaryPredicate),
				append([]interface{}{delta.CostSubcents, delta.TokensTotal}, argsBase...)...); err != nil && !isMissingRelation(err) {
				return err
			}
		}
		if delta.TokensIn != 0 || delta.TokensOut != 0 || delta.TokensCachedRead != 0 ||
			delta.TokensCachedWrite != 0 || delta.TokensTotal != 0 {
			if _, err := tx.ExecContext(ctx, tx.Rebind(`
				UPDATE `+table+`
				   SET input_tokens = COALESCE(input_tokens, 0) + ?,
				       output_tokens = COALESCE(output_tokens, 0) + ?,
				       cache_read_tokens = COALESCE(cache_read_tokens, 0) + ?,
				       cache_write_tokens = COALESCE(cache_write_tokens, 0) + ?,
				       total_tokens = COALESCE(total_tokens, 0) + ?,
				       source_total_tokens = CASE WHEN source_total_tokens IS NULL THEN NULL ELSE COALESCE(source_total_tokens, 0) + ? END
				 WHERE scope_id = ? AND generation = ? AND metric_kind = 'tokens' AND `+summaryPredicate),
				append([]interface{}{delta.TokensIn, delta.TokensOut, delta.TokensCachedRead,
					delta.TokensCachedWrite, delta.TokensTotal, delta.TokensTotal}, argsBase...)...); err != nil && !isMissingRelation(err) {
				return err
			}
		}
	}
	return nil
}

func adjustNullableInt(target **int64, delta int64) {
	if delta == 0 {
		return
	}
	if *target == nil {
		zero := int64(0)
		*target = &zero
	}
	**target += delta
}
