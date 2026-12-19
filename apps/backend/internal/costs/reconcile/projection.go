package reconcile

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/gob"

	"github.com/jmoiron/sqlx"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagecorrection"
)

// applyRetainedProjectionCorrectionTx overlays a reviewed correction on the
// retained native retention copy and the currently published canonical fact
// and contribution rows inside the same transaction. Imported winners and
// collector state are left untouched. When analytics retention is not
// installed this is a no-op.
func applyRetainedProjectionCorrectionTx(
	ctx context.Context, tx *sqlx.Tx, driver, workspaceID string,
	entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	_ = driver
	if delta == (usagecorrection.Values{}) {
		return nil
	}
	var exists int
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT COUNT(*) FROM session_usage_buckets WHERE 1=0`)); err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return err
	}
	if err := updateRetainedNativeBucketTx(ctx, tx, workspaceID, entry, delta); err != nil {
		return err
	}
	if err := updatePublishedNativeFactsTx(ctx, tx, workspaceID, entry, delta); err != nil {
		return err
	}
	// Mark any retained subject dirty so the existing projection worker
	// republishes derived summaries from the corrected retained item.
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE usage_subjects
		   SET work_repair_pending = 1
		 WHERE task_id = ? AND session_id = ?
		   AND scope_id IN (SELECT scope_id FROM usage_scopes WHERE workspace_id = ?)`),
		entry.TaskID, entry.SessionID, workspaceID); err != nil && !isMissingRelation(err) {
		return err
	}
	return nil
}

func updateRetainedNativeBucketTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	if entry.Kind == entryKindAdd {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`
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
	if err != nil && !isMissingRelation(err) {
		return err
	}
	return nil
}

//nolint:cyclop,funlen // Published native facts and contributions update together after gob decoding and verification.
func updatePublishedNativeFactsTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	if entry.Kind == entryKindAdd {
		return nil
	}
	type factRow struct {
		ScopeID string `db:"scope_id"`
		Gen     string `db:"generation"`
		WorkKey string `db:"work_key"`
		BuildID string `db:"build_id"`
		FactKey string `db:"fact_key"`
		Payload string `db:"payload"`
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT f.scope_id, f.generation, f.work_key, f.build_id, f.fact_key, f.payload
		  FROM usage_canonical_facts f
		  JOIN usage_projection_scopes s ON s.scope_id = f.scope_id AND s.active_generation = f.generation
		  JOIN usage_scopes u ON u.scope_id = f.scope_id
		 WHERE u.workspace_id = ? AND f.task_id = ? AND f.session_id = ?
		 LIMIT 200`), workspaceID, entry.TaskID, entry.SessionID)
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
	for _, row := range facts {
		var fact analyticsmodels.UsageCanonicalFact
		raw, decodeErr := base64.StdEncoding.DecodeString(row.Payload)
		if decodeErr != nil || gob.NewDecoder(bytes.NewReader(raw)).Decode(&fact) != nil {
			continue
		}
		if fact.Measurement.Source != "native" || fact.Measurement.SourceRecordID != entry.TargetEventID {
			continue
		}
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
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE usage_projection_contributions
			   SET input_tokens = COALESCE(input_tokens, 0) + ?,
			       output_tokens = COALESCE(output_tokens, 0) + ?,
			       cache_read_tokens = COALESCE(cache_read_tokens, 0) + ?,
			       cache_write_tokens = COALESCE(cache_write_tokens, 0) + ?,
			       total_tokens = COALESCE(total_tokens, 0) + ?,
			       cost_subcents = COALESCE(cost_subcents, 0) + ?
			 WHERE scope_id = ? AND generation = ? AND build_id = ? AND fact_key = ?`),
			delta.TokensIn, delta.TokensOut, delta.TokensCachedRead, delta.TokensCachedWrite,
			delta.TokensTotal, delta.CostSubcents, row.ScopeID, row.Gen, row.BuildID, row.FactKey); err != nil && !isMissingRelation(err) {
			return err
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
