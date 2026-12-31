package sqlite

import (
	"context"
	"errors"
	"math"
	"sort"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (r *Repository) publishUsageOwnershipAggregatesTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, publishedGeneration int64, groups map[string]*ownershipUsageAggregate, delta bool) error {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	activeKeys := make(map[string]struct{}, len(groups))
	batch := ownershipUsageAggregateBatch{
		observations: pluginsdk.UsageObservationBatchV1{SchemaVersion: pluginsdk.UsageObservationSchemaVersionV2},
		outputs:      make([]ownershipPublishOutput, 0, ownershipPublishPageSize),
	}
	for _, key := range keys {
		group := groups[key]
		if err := finalizeOwnershipAggregateCost(group); err != nil {
			return err
		}
		activeKeys[key] = struct{}{}
		output, observation, changed, err := r.prepareUsageOwnershipAggregateOutputTx(ctx, tx, generation, publishedGeneration, key, group)
		if err != nil {
			return err
		}
		if !changed {
			continue
		}
		batch.observations.Observations = append(batch.observations.Observations, observation)
		batch.outputs = append(batch.outputs, output)
		if len(batch.observations.Observations) >= ownershipPublishPageSize {
			if err := r.flushUsageOwnershipAggregateBatchTx(ctx, tx, generation, &batch); err != nil {
				return err
			}
		}
	}
	if err := r.flushUsageOwnershipAggregateBatchTx(ctx, tx, generation, &batch); err != nil {
		return err
	}
	if delta {
		return r.retireAffectedUsageOwnershipOutputsTx(ctx, tx, generation, publishedGeneration, activeKeys)
	}
	return r.retireUnownedUsageOwnershipOutputsTx(ctx, tx, generation, publishedGeneration, activeKeys)
}

func (r *Repository) retireAffectedUsageOwnershipOutputsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, publishedGeneration int64, activeKeys map[string]struct{}) error {
	query := `SELECT o.identity_key,o.source_handle,o.binding_id,o.source_ordinal,o.source_revision,o.item_id,o.payload_digest,o.generation_id
		FROM usage_ownership_outputs o
		JOIN usage_ownership_publish_affected_keys k ON k.identity_key = o.identity_key
		WHERE o.scope_id = ? AND o.collector = ?
		ORDER BY o.identity_key`
	var outputs []ownershipPublishOutput
	if err := tx.SelectContext(ctx, &outputs, r.db.Rebind(query), generation.ScopeID, generation.Collector); err != nil {
		return err
	}
	for _, output := range outputs {
		if _, present := activeKeys[output.IdentityKey]; present {
			continue
		}
		if err := r.retireUsageOwnershipOutputTx(ctx, tx, generation.Collector, generation.ScopeID, output, publishedGeneration); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_ownership_outputs
			WHERE scope_id = ? AND collector = ? AND identity_key = ?`), generation.ScopeID, generation.Collector, output.IdentityKey); err != nil {
			return err
		}
	}
	return nil
}

type ownershipUsageAggregateBatch struct {
	observations pluginsdk.UsageObservationBatchV1
	outputs      []ownershipPublishOutput
}

func (r *Repository) prepareUsageOwnershipAggregateOutputTx(
	ctx context.Context,
	tx *sqlx.Tx,
	generation usageOwnershipGenerationRow,
	publishedGeneration int64,
	key string,
	group *ownershipUsageAggregate,
) (ownershipPublishOutput, pluginsdk.UsageObservationV1, bool, error) {
	existing, found, err := r.usageOwnershipOutputByIdentityTx(ctx, tx, generation.ScopeID, generation.Collector, key)
	if err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
	}
	itemID, revision, err := r.ownershipAggregateOutputRevisionTx(ctx, tx, generation, publishedGeneration, group, existing, found, key)
	if err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
	}
	observation := cloneOwnershipObservation(group.Observation)
	observation.ItemID, observation.SourceRecordID, observation.Revision = itemID, itemID, revision
	if isSessionCostTranscriptAggregate(generation.Collector, observation.WorkIdentity) {
		observation.Segment, err = ownershipAggregateSegment(observation)
		if err != nil {
			return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
		}
	}
	digest, err := observation.ComputePayloadDigestV1()
	if err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
	}
	if found && existing.PayloadDigest == digest {
		if err := r.replaceUsageOwnershipAggregateSplitsTx(ctx, tx, generation, group, observation.ItemID, observation.Revision); err != nil {
			return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
		}
		return ownershipPublishOutput{}, observation, false, nil
	}
	if found {
		if revision == math.MaxInt64 {
			return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, errors.New("usage ownership aggregate revision exhausted")
		}
		observation.Revision = max(publishedGeneration, revision+1)
		digest, err = observation.ComputePayloadDigestV1()
		if err != nil {
			return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
		}
	}
	observation.PayloadDigest = digest
	if err := r.replaceUsageOwnershipAggregateSplitsTx(ctx, tx, generation, group, observation.ItemID, observation.Revision); err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
	}
	handle, err := parseOwnershipHandle(group.SourceHandle)
	if err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, errors.New("usage ownership aggregate source is unavailable")
	}
	if err := r.validateUsageOwnershipOutputTargetTx(ctx, tx, generation, group.BindingID, handle); err != nil {
		return ownershipPublishOutput{}, pluginsdk.UsageObservationV1{}, false, err
	}
	return ownershipPublishOutput{
		IdentityKey: key, SourceHandle: group.SourceHandle, BindingID: group.BindingID,
		SourceRevision: observation.Revision, ItemID: itemID, PayloadDigest: digest, GenerationID: generation.GenerationID,
	}, observation, true, nil
}

func (r *Repository) ownershipAggregateOutputRevisionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	generation usageOwnershipGenerationRow,
	publishedGeneration int64,
	group *ownershipUsageAggregate,
	existing ownershipPublishOutput,
	found bool,
	key string,
) (string, int64, error) {
	itemID := ownershipOutputItemID(generation.GenerationID, key, "", group.BindingID, 0)
	if !found {
		return itemID, publishedGeneration, nil
	}
	itemID = existing.ItemID
	item, err := r.findObservationItemTx(ctx, tx, generation.Collector, itemID)
	if err != nil || item.ScopeID != generation.ScopeID || item.BindingID != group.BindingID || item.Retired != 0 {
		return "", 0, errors.New("published ownership aggregate reference is unavailable")
	}
	return itemID, item.Revision, nil
}

func (r *Repository) flushUsageOwnershipAggregateBatchTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, batch *ownershipUsageAggregateBatch) error {
	if len(batch.observations.Observations) == 0 && len(batch.outputs) == 0 {
		return nil
	}
	if err := r.applyUsageOwnershipOutputObservationsTx(ctx, tx, generation.Collector, batch.observations); err != nil {
		return err
	}
	for _, output := range batch.outputs {
		if err := r.insertOrUpdateOwnershipAggregateOutputTx(ctx, tx, generation.ScopeID, generation.Collector, output); err != nil {
			return err
		}
	}
	batch.observations = pluginsdk.UsageObservationBatchV1{SchemaVersion: pluginsdk.UsageObservationSchemaVersionV2}
	batch.outputs = batch.outputs[:0]
	return nil
}
