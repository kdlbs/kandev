package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

const ownershipLegacyRetirePageSize = 100

func (r *Repository) hasUnownedLegacyUsageObservationsTx(ctx context.Context, tx *sqlx.Tx, scope, source string) (bool, error) {
	var found bool
	err := tx.GetContext(ctx, &found, r.db.Rebind(`SELECT EXISTS(
		SELECT 1 FROM usage_observation_items i
		WHERE i.scope_id=? AND i.source=? AND i.retired=0 AND i.source_table<>'' AND i.observation_id<>'' AND NOT EXISTS(
			SELECT 1 FROM usage_ownership_outputs o WHERE o.scope_id=i.scope_id AND o.collector=i.source AND o.item_id=i.item_id
		)
	)`), scope, source)
	return found, err
}

func (r *Repository) validateUsageOwnershipLegacyInventoryTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) (string, error) {
	found, err := r.hasUnownedLegacyUsageObservationsTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil {
		return "", err
	}
	if !found {
		return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
	}
	if generation.ReconstructLegacy == 0 || generation.LegacyReconstruction == 0 {
		return pluginsdk.UsageOwnershipStatusLegacyReconstructionRequiredV1, nil
	}
	var uncovered int64
	err = tx.GetContext(ctx, &uncovered, r.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items i
		WHERE i.scope_id=? AND i.source=? AND i.retired=0 AND i.source_table<>'' AND i.observation_id<>'' AND NOT EXISTS(
			SELECT 1 FROM usage_ownership_outputs o WHERE o.scope_id=i.scope_id AND o.collector=i.source AND o.item_id=i.item_id
		) AND NOT EXISTS(
			SELECT 1 FROM usage_ownership_manifests m WHERE m.generation_id=? AND m.binding_id=i.binding_id AND m.operation='replace'
		)`), generation.ScopeID, generation.Collector, generation.GenerationID)
	if err != nil {
		return "", err
	}
	if uncovered != 0 {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	coverageComplete, err := r.legacyUsageDaysCoveredTx(ctx, tx, generation)
	if err != nil {
		return "", err
	}
	if !coverageComplete {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

type legacyUsageSourceDay struct {
	BindingID      string `db:"binding_id"`
	SourceDate     string `db:"source_date"`
	SourceTimezone string `db:"source_timezone"`
}

type legacyUsageManifestCoverage struct {
	BindingID     string `db:"binding_id"`
	DailyCoverage string `db:"daily_coverage"`
}

func (r *Repository) legacyUsageDaysCoveredTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) (bool, error) {
	legacyDays, err := r.legacyUsageSourceDaysTx(ctx, tx, generation)
	if err != nil || len(legacyDays) == 0 {
		return len(legacyDays) == 0, err
	}
	manifests, err := r.legacyUsageManifestCoverageTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return false, err
	}
	coverageByBinding := make(map[string][]pluginsdk.UsageOwnershipDayRangeV1, len(manifests))
	for _, manifest := range manifests {
		var ranges []pluginsdk.UsageOwnershipDayRangeV1
		if err := json.Unmarshal([]byte(manifest.DailyCoverage), &ranges); err != nil {
			return false, errors.New("legacy usage coverage could not be decoded")
		}
		coverageByBinding[manifest.BindingID] = ranges
	}
	for _, legacyDay := range legacyDays {
		if _, err := time.Parse(time.DateOnly, legacyDay.SourceDate); err != nil || legacyDay.SourceTimezone == "" {
			return false, nil
		}
		if !legacyUsageDayCovered(legacyDay, coverageByBinding[legacyDay.BindingID]) {
			return false, nil
		}
	}
	return true, nil
}

func (r *Repository) legacyUsageSourceDaysTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) ([]legacyUsageSourceDay, error) {
	var days []legacyUsageSourceDay
	for _, table := range []string{usageMeasurementsTable, usageBucketsTable} {
		query := `SELECT i.binding_id,u.source_date,u.source_timezone FROM usage_observation_items i
			JOIN ` + table + ` u ON u.id=i.observation_id
			WHERE i.scope_id=? AND i.source=? AND i.source_table=? AND i.retired=0
			AND (u.source_date<>'' OR u.coverage_start IS NOT NULL)
			AND NOT EXISTS(SELECT 1 FROM usage_ownership_outputs o WHERE o.scope_id=i.scope_id AND o.collector=i.source AND o.item_id=i.item_id)`
		var current []legacyUsageSourceDay
		if err := tx.SelectContext(ctx, &current, r.db.Rebind(query), generation.ScopeID, generation.Collector, table); err != nil {
			return nil, err
		}
		days = append(days, current...)
	}
	return days, nil
}

func legacyUsageDayCovered(day legacyUsageSourceDay, ranges []pluginsdk.UsageOwnershipDayRangeV1) bool {
	for _, coverage := range ranges {
		if coverage.SourceTimezone == day.SourceTimezone && coverage.StartDay <= day.SourceDate && day.SourceDate <= coverage.EndDay {
			return true
		}
	}
	return false
}

func (r *Repository) legacyUsageManifestCoverageTx(ctx context.Context, tx *sqlx.Tx, generationID string) ([]legacyUsageManifestCoverage, error) {
	var manifests []legacyUsageManifestCoverage
	err := tx.SelectContext(ctx, &manifests, r.db.Rebind(`SELECT binding_id,daily_coverage FROM usage_ownership_manifests
		WHERE generation_id=? AND operation='replace'`), generationID)
	return manifests, err
}

func (r *Repository) retireReconstructedLegacyUsageTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	if generation.LegacyReconstruction == 0 {
		return nil
	}
	var after string
	for {
		var items []observationItem
		err := tx.SelectContext(ctx, &items, r.db.Rebind(`SELECT i.source,i.item_id,i.scope_id,i.subject_id,i.binding_id,i.source_table,
			i.observation_id,i.revision,i.payload_digest,i.retired,i.set_id,i.set_revision
		FROM usage_observation_items i WHERE i.scope_id=? AND i.source=? AND i.retired=0 AND i.source_table<>'' AND i.observation_id<>'' AND i.item_id>?
			AND NOT EXISTS(SELECT 1 FROM usage_ownership_outputs o WHERE o.scope_id=i.scope_id AND o.collector=i.source AND o.item_id=i.item_id)
			ORDER BY i.item_id LIMIT ?`), generation.ScopeID, generation.Collector, after, ownershipLegacyRetirePageSize)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		for _, item := range items {
			if item.Revision == math.MaxInt64 || item.SourceTable == "" || item.ObservationID == "" {
				return errors.New("legacy usage observation cannot be retired")
			}
			tombstone := pluginsdk.UsageObservationTombstoneV1{
				SubjectBinding: item.BindingID, ItemID: item.ItemID, Revision: item.Revision + 1,
			}
			tombstone.PayloadDigest, err = tombstone.ComputePayloadDigestV1()
			if err != nil {
				return err
			}
			if _, err := r.retireObservationItemTx(ctx, tx, item, tombstone.Revision, tombstone.PayloadDigest); err != nil {
				return err
			}
			after = item.ItemID
		}
	}
}

func (r *Repository) rejectLegacyUsageMutationAfterOwnershipTx(ctx context.Context, tx *sqlx.Tx, source string, batch pluginsdk.UsageObservationBatchV1) error {
	bindings := make(map[string]struct{}, len(batch.Observations)+len(batch.Tombstones))
	for _, item := range batch.Observations {
		bindings[item.SubjectBinding] = struct{}{}
	}
	for _, item := range batch.Tombstones {
		bindings[item.SubjectBinding] = struct{}{}
	}
	if batch.CompleteSetRevision != nil {
		bindings[batch.CompleteSetRevision.SubjectBinding] = struct{}{}
	}
	for binding := range bindings {
		var blocked bool
		err := tx.GetContext(ctx, &blocked, r.db.Rebind(`SELECT EXISTS(
			SELECT 1 FROM usage_collection_bindings b JOIN usage_ownership_generations g ON g.scope_id=b.scope_id
			WHERE b.binding_id=? AND g.collector=? AND g.state IN ('staging','sealed','committed')
		)`), binding, source)
		if err != nil {
			return err
		}
		if blocked {
			return ErrUsageNotVisible
		}
	}
	return nil
}
