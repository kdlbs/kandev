package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// EnsureSSOUserWatermarkInTransaction creates the explicit managed-authority
// generation row for an account when it first participates in v2 authority.
func EnsureSSOUserWatermarkInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) (SSOUserWatermark, error) {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_user_watermarks
		(user_id, generation, last_sequence) VALUES (?, 0, 0) ON CONFLICT (user_id) DO NOTHING`), userID); err != nil {
		return SSOUserWatermark{}, err
	}
	return GetSSOUserWatermarkInTransaction(ctx, tx, userID)
}

func GetSSOUserWatermarkInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) (SSOUserWatermark, error) {
	var watermark SSOUserWatermark
	err := tx.GetContext(ctx, &watermark, tx.Rebind(`SELECT user_id, generation, last_sequence
		FROM auth_sso_user_watermarks WHERE user_id = ?`), userID)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOUserWatermark{UserID: userID}, nil
	}
	return watermark, err
}

// AdvanceSSOUserWatermarkInTransaction advances an account revocation fence.
// The generation invalidates all retained authority snapshots and the sequence
// invalidates in-flight attempts that started before this mutation.
func AdvanceSSOUserWatermarkInTransaction(
	ctx context.Context, tx *sqlx.Tx, userID string, now time.Time,
) (SSOUserWatermark, error) {
	sequence, err := AllocateSSOSequenceInTransaction(ctx, tx)
	if err != nil {
		return SSOUserWatermark{}, err
	}
	watermark, err := EnsureSSOUserWatermarkInTransaction(ctx, tx, userID)
	if err != nil {
		return SSOUserWatermark{}, err
	}
	watermark.Generation++
	if sequence > watermark.LastSequence {
		watermark.LastSequence = sequence
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_user_watermarks
		SET generation = ?, last_sequence = ? WHERE user_id = ?`),
		watermark.Generation, watermark.LastSequence, userID)
	return watermark, err
}

// UpdateSSOLinkRefreshInTransaction records a committed sign-in ordering
// watermark and mapped-admin projection on the selected link.
func UpdateSSOLinkRefreshInTransaction(
	ctx context.Context, tx *sqlx.Tx, linkID string, mappedAdmin bool, sequence int64,
) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_links
		SET mapped_org_admin = ?, last_sequence = CASE WHEN last_sequence < ? THEN ? ELSE last_sequence END
		WHERE id = ?`), mappedAdmin, sequence, sequence, linkID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrNotFound
	}
	return nil
}

// RevokeSSOLinkInTransaction advances one link's generation and ordering
// watermark without deleting its retained managed grant rows.
func RevokeSSOLinkInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) (SSOLink, int64, error) {
	sequence, err := AllocateSSOSequenceInTransaction(ctx, tx)
	if err != nil {
		return SSOLink{}, 0, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_links
		SET link_generation = link_generation + 1,
			last_sequence = CASE WHEN last_sequence < ? THEN ? ELSE last_sequence END
		WHERE id = ?`), sequence, sequence, linkID); err != nil {
		return SSOLink{}, 0, err
	}
	link, err := lookupSSOLink(ctx, tx, `id = ?`, linkID)
	return link, sequence, err
}

// RetireSSOLinkInTransaction deletes a link row and records a subject
// tombstone so the same subject cannot be reprovisioned through sign-in.
func RetireSSOLinkInTransaction(ctx context.Context, tx *sqlx.Tx, link SSOLink, now time.Time) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_retired_subjects
		(binding_id, issuer, subject, retired_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (binding_id, issuer, subject) DO UPDATE SET retired_at = EXCLUDED.retired_at`),
		link.BindingID, link.Issuer, link.Subject, now.UTC()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sso_links WHERE id = ?`), link.ID)
	return err
}

func SSOSubjectRetiredInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID, issuer, subject string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_retired_subjects
		WHERE binding_id = ? AND issuer = ? AND subject = ?
	)`), bindingID, issuer, subject)
	return exists, err
}

func ListSSOAuditEventsForUser(ctx context.Context, conn sqlx.ExtContext, userID string) ([]SSOAuditEvent, error) {
	rows, err := conn.QueryxContext(ctx, conn.Rebind(`SELECT id, operation_id, actor_user_id, kind, binding_id,
		user_id, outcome, created_at, binding_revision, sequence, tenant_id, reason_code, source_ids_json,
		role_changes_json FROM auth_sso_audit_events WHERE user_id = ? ORDER BY sequence, created_at, id`), userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var events []SSOAuditEvent
	for rows.Next() {
		var event SSOAuditEvent
		if err := rows.Scan(&event.ID, &event.OperationID, &event.ActorUserID, &event.Kind, &event.BindingID,
			&event.UserID, &event.Outcome, &event.CreatedAt, &event.BindingRevision, &event.Sequence,
			&event.TenantID, &event.ReasonCode, &event.SourceIDsJSON, &event.RoleChangesJSON); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

// GetSessionByID resolves one persisted session by stable ID for socket
// revalidation without re-reading a raw cookie.
func (s *Store) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	var session Session
	if err := s.ro.GetContext(ctx, &session, s.ro.Rebind(`SELECT * FROM auth_sessions WHERE id = ?`), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &session, nil
}

// GetAPITokenByID resolves one token record for revalidation of an existing
// WebSocket credential after a delayed or missed revocation notification.
func (s *Store) GetAPITokenByID(ctx context.Context, id string) (*APIToken, error) {
	var token APIToken
	err := s.ro.GetContext(ctx, &token, s.ro.Rebind(`SELECT id, user_id, name, prefix, token_sha256,
		created_at, last_used_at, expires_at FROM auth_api_tokens WHERE id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &token, nil
}

// SuspendSSOBindingInTransaction commits durable suspension, an advanced
// binding revision and the pending write identity before any bound config or
// vault write may begin.
func SuspendSSOBindingInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID, writeID string, now time.Time,
) (SSOProviderBinding, bool, error) {
	current, err := GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	if errors.Is(err, ErrNotFound) || (err == nil && !current.Enabled) {
		return SSOProviderBinding{}, false, nil
	}
	if err != nil {
		return SSOProviderBinding{}, false, err
	}
	if current.Revision <= 0 || current.Revision == math.MaxInt64 || writeID == "" {
		return SSOProviderBinding{}, false, ErrSSOProviderBindingChanged
	}
	if current.Suspended || current.PendingWriteID != "" {
		return SSOProviderBinding{}, false, ErrSSOProviderBindingChanged
	}
	nextRevision := current.Revision + 1
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET revision = ?, suspended = TRUE, pending_write_id = ?, pending_write_revision = ?, updated_at = ?
		WHERE id = ? AND revision = ?`), nextRevision, writeID, nextRevision, now.UTC(), bindingID, current.Revision)
	if err != nil {
		return SSOProviderBinding{}, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return SSOProviderBinding{}, false, err
	}
	if rows != 1 {
		return SSOProviderBinding{}, false, ErrSSOProviderBindingChanged
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?)`), bindingID, nextRevision, current.ConfigSHA256, current.ApprovedDigest,
		current.SlotRevision, now.UTC()); err != nil {
		return SSOProviderBinding{}, false, err
	}
	updated, err := GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	return updated, true, err
}

// CompleteSSOBindingPluginWriteInTransaction clears the pending marker only
// for the exact write identity and revision that committed suspension. The
// binding stays suspended until a separate fresh local reapproval.
func CompleteSSOBindingPluginWriteInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, revision int64, writeID,
	configSHA256, packageDigest, slotRevision string, now time.Time,
) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET pending_write_id = '', updated_at = ?
		WHERE id = ? AND revision = ? AND pending_write_id = ? AND suspended = TRUE`),
		now.UTC(), bindingID, revision, writeID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrSSOProviderBindingChanged
	}
	if configSHA256 == "" || packageDigest == "" || slotRevision == "" {
		return nil
	}
	return updateSuspendedSSOBindingLiveInputsInTransaction(ctx, tx, bindingID, revision,
		configSHA256, packageDigest, slotRevision, now)
}

// RecoverSSOBindingWriteInTransaction clears an abandoned pending write only
// under verified exclusive recovery, still leaving the binding suspended.
func RecoverSSOBindingWriteInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, expectedRevision int64,
	configSHA256, packageDigest, slotRevision string, now time.Time,
) (SSOProviderBinding, error) {
	current, err := GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if !current.Suspended || current.Revision != expectedRevision {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET pending_write_id = '', pending_write_revision = 0, updated_at = ?
		WHERE id = ? AND revision = ? AND suspended = TRUE`),
		now.UTC(), bindingID, expectedRevision)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if rows != 1 {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	if configSHA256 != "" && packageDigest != "" && slotRevision != "" {
		if err := updateSuspendedSSOBindingLiveInputsInTransaction(ctx, tx, bindingID, expectedRevision,
			configSHA256, packageDigest, slotRevision, now); err != nil {
			return SSOProviderBinding{}, err
		}
	}
	return GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
}

func updateSuspendedSSOBindingLiveInputsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, revision int64,
	configSHA256, packageDigest, slotRevision string, now time.Time,
) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET package_digest = ?, updated_at = ?
		WHERE id = ? AND revision = ? AND suspended = TRUE`),
		packageDigest, now.UTC(), bindingID, revision)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		if err != nil {
			return err
		}
		return ErrSSOProviderBindingChanged
	}
	result, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_binding_revisions
		SET config_sha256 = ?, approved_digest = ?, slot_revision = ?
		WHERE binding_id = ? AND revision = ?`),
		configSHA256, packageDigest, slotRevision, bindingID, revision)
	if err != nil {
		return err
	}
	rows, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrSSOProviderBindingChanged
	}
	return nil
}

// ReapproveSSOBindingInTransaction records fresh live approval after durable
// suspension. The caller has already verified fresh local authority and live
// config and secret slot readback outside this transaction.
func ReapproveSSOBindingInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, expectedRevision int64,
	configSHA256, approvedDigest, slotRevision, coverageSHA256 string, now time.Time,
) (SSOProviderBinding, error) {
	current, err := GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if current.Revision != expectedRevision || current.PendingWriteID != "" ||
		current.Revision <= 0 || current.Revision == math.MaxInt64 ||
		configSHA256 == "" || approvedDigest == "" || slotRevision == "" || coverageSHA256 == "" ||
		coverageSHA256 != SSOCoverageSHA256(current.AdmissionGroups, current.RoleRules) {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	nextRevision := current.Revision + 1
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET revision = ?, suspended = FALSE, pending_write_id = '', pending_write_revision = 0, updated_at = ?
		WHERE id = ? AND revision = ?`), nextRevision, now.UTC(), bindingID, current.Revision)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if rows != 1 {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), bindingID, nextRevision, configSHA256, approvedDigest, slotRevision,
		coverageSHA256, now.UTC()); err != nil {
		return SSOProviderBinding{}, err
	}
	return GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
}

// RetireSSOBindingInTransaction disables a binding, advances its revision and
// invalidates every link snapshot while retaining rows for audit/cleanup.
func RetireSSOBindingInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, expectedRevision int64, now time.Time,
) (SSOProviderBinding, error) {
	current, err := GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if current.Revision != expectedRevision || current.Revision <= 0 || current.Revision == math.MaxInt64 ||
		current.PendingWriteID != "" {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	nextRevision := current.Revision + 1
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings
		SET enabled = FALSE, suspended = FALSE, revision = ?, updated_at = ? WHERE id = ? AND revision = ?`),
		nextRevision, now.UTC(), bindingID, current.Revision)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if rows != 1 {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?)`), bindingID, nextRevision, current.ConfigSHA256, current.ApprovedDigest,
		current.SlotRevision, now.UTC()); err != nil {
		return SSOProviderBinding{}, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_links
		SET link_generation = link_generation + 1 WHERE binding_id = ?`), bindingID); err != nil {
		return SSOProviderBinding{}, err
	}
	return GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
}

// NewAuditOperationID returns a stable operation identifier for non-attempt
// mutations without exposing any caller-supplied content.
func NewAuditOperationID() string { return uuid.NewString() }
