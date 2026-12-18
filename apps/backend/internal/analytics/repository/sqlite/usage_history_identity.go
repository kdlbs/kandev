package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (r *Repository) registerNativeWorkIdentitiesTx(ctx context.Context, tx *sqlx.Tx, native usagehistory.NativeUsage, m models.SessionUsageMeasurement) error {
	aliases := []struct{ authority, id string }{{"", native.UsageEventID}}
	if native.ProviderResponseID != "" {
		aliases = append(aliases, struct{ authority, id string }{native.Provider, native.ProviderResponseID})
	}
	for _, alias := range aliases {
		_, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_work_identities (scope_id, subject_id, scheme, authority, external_id, event_id)
			VALUES (?, ?, 'provider_event', ?, ?, ?) ON CONFLICT(scope_id, subject_id, scheme, authority, external_id)
			DO UPDATE SET event_id = CASE WHEN usage_work_identities.event_id = excluded.event_id THEN excluded.event_id ELSE '' END`), m.ScopeID, m.SubjectID, alias.authority, alias.id, native.UsageEventID)
		if err != nil {
			return err
		}
	}
	return r.enqueueUsageSubjectRepairTx(ctx, tx, m.ScopeID, m.SubjectID, transcriptUsageWork(m.ScopeID, m.SubjectID, m.TranscriptID))
}

func (r *Repository) resolveContractWorkIdentityTx(ctx context.Context, tx *sqlx.Tx, target retainedTarget, source string, identity *pluginsdk.UsageWorkIdentityV1, internalOwnership bool) (string, string, string, error) {
	work, status := contractWorkIdentityWithProvenance(target, source, identity, internalOwnership)
	if identity == nil || identity.Scheme != "provider_event" {
		return work, status, "", nil
	}
	var event string
	err := tx.GetContext(ctx, &event, r.db.Rebind(`SELECT event_id FROM usage_work_identities WHERE scope_id = ? AND subject_id = ? AND scheme = ? AND authority = ? AND external_id = ?`), target.ScopeID, target.SubjectID, identity.Scheme, stringValue(identity.Authority), identity.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return work, usageIdentityUnproven, "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	if event == "" {
		return work, "ambiguous", "", nil
	}
	var proven string
	err = tx.GetContext(ctx, &proven, r.db.Rebind(`SELECT selection_partition FROM session_usage_buckets WHERE scope_id = ? AND subject_id = ? AND source = 'native' AND source_record_id = ? AND retired = 0`), target.ScopeID, target.SubjectID, event)
	if errors.Is(err, sql.ErrNoRows) {
		return work, usageIdentityUnproven, "", nil
	}
	return proven, usageIdentityProven, event, err
}

func (r *Repository) isRetainedUsageOwnershipOutputTx(ctx context.Context, tx *sqlx.Tx, row indexedObservation, input pluginsdk.UsageObservationV1) (bool, error) {
	if input.WorkIdentity == nil || input.WorkIdentity.Scheme != "ownership_key" || input.WorkIdentity.Authority == nil {
		return false, nil
	}
	var output struct {
		IdentityKey     string `db:"identity_key"`
		SourceHandle    string `db:"source_handle"`
		BindingID       string `db:"binding_id"`
		SourceOrdinal   int64  `db:"source_ordinal"`
		ReaderSemantics string `db:"reader_semantics_version"`
		KeyPresent      int    `db:"key_present"`
		KeyDigest       string `db:"key_digest"`
		PayloadDigest   string `db:"payload_digest"`
	}
	err := tx.GetContext(ctx, &output, r.db.Rebind(`SELECT o.identity_key,o.source_handle,o.binding_id,o.source_ordinal,o.reader_semantics_version,o.key_present,o.key_digest,o.payload_digest
		FROM usage_ownership_outputs o JOIN usage_observation_items i
		ON i.scope_id=o.scope_id AND i.source=o.collector AND i.item_id=o.item_id AND i.binding_id=o.binding_id AND i.retired=0
		WHERE o.scope_id=? AND o.collector=? AND o.item_id=? AND o.binding_id=? AND i.payload_digest=o.payload_digest`),
		row.Measurement.ScopeID, row.Measurement.Source, row.ItemID, input.SubjectBinding)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if output.PayloadDigest != input.PayloadDigest {
		return false, nil
	}
	if output.ReaderSemantics == ownershipAggregateSemantics {
		return retainedOwnershipAggregateOutputIdentity(output.IdentityKey, output.KeyPresent, output.KeyDigest, input.WorkIdentity), nil
	}
	if output.IdentityKey != ownershipOutputIdentityKey(output.ReaderSemantics, output.SourceHandle, output.KeyPresent, output.KeyDigest, output.SourceOrdinal) {
		return false, nil
	}
	authority, workID := output.ReaderSemantics, output.KeyDigest
	if output.KeyPresent == 0 {
		authority = "keyless:" + output.ReaderSemantics
		workID = output.SourceHandle + ":" + strconv.FormatInt(output.SourceOrdinal, 10)
	}
	return *input.WorkIdentity.Authority == authority && input.WorkIdentity.ID == workID, nil
}

func retainedOwnershipAggregateOutputIdentity(identityKey string, keyPresent int, keyDigest string, identity *pluginsdk.UsageWorkIdentityV1) bool {
	if keyPresent != 1 || len(identityKey) < 3 || identityKey[:2] != "g:" || keyDigest != identityKey[2:] {
		return false
	}
	return *identity.Authority == ownershipAggregateSemantics && identity.ID == identityKey
}
