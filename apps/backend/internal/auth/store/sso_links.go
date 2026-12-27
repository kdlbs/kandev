package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

// LookupSSOLink resolves a v2 subject only inside its selected binding.
func (s *Store) LookupSSOLink(ctx context.Context, bindingID, issuer, subject string) (SSOLink, error) {
	return lookupSSOLink(ctx, s.ro, `binding_id = ? AND issuer = ? AND subject = ?`, bindingID, issuer, subject)
}

// LookupUserSSOLink resolves the selected binding's account slot.
func (s *Store) LookupUserSSOLink(ctx context.Context, bindingID, userID string) (SSOLink, error) {
	return lookupSSOLink(ctx, s.ro, `binding_id = ? AND user_id = ?`, bindingID, userID)
}

func lookupSSOLink(ctx context.Context, db sqlx.ExtContext, where string, args ...any) (SSOLink, error) {
	var link SSOLink
	err := sqlx.GetContext(ctx, db, &link, db.Rebind(`SELECT id, binding_id, issuer, subject, user_id,
		mapped_org_admin, credential_provenance, created_at, link_generation, last_sequence
		FROM auth_sso_links WHERE `+where), args...)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOLink{}, ErrNotFound
	}
	return link, err
}

// LookupUserSSOLinks returns every live link used to calculate independent
// password authority.
func (s *Store) LookupUserSSOLinks(ctx context.Context, userID string) ([]SSOLink, error) {
	var links []SSOLink
	err := s.ro.SelectContext(ctx, &links, s.ro.Rebind(`SELECT id, binding_id, issuer, subject, user_id,
		mapped_org_admin, credential_provenance, created_at, link_generation, last_sequence
		FROM auth_sso_links WHERE user_id = ? ORDER BY created_at, id`), userID)
	return links, err
}

// InsertSSOLinkInTransaction binds a verified subject to exactly one account.
func InsertSSOLinkInTransaction(ctx context.Context, tx *sqlx.Tx, link *SSOLink) error {
	if link.ID == "" {
		link.ID = uuid.NewString()
	}
	if link.CreatedAt.IsZero() {
		link.CreatedAt = time.Now().UTC()
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_links
		(id, binding_id, issuer, subject, user_id, mapped_org_admin, credential_provenance, created_at,
		 link_generation, last_sequence)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), link.ID, link.BindingID, link.Issuer, link.Subject, link.UserID,
		link.MappedOrgAdmin, link.CredentialProvenance, link.CreatedAt, link.LinkGeneration, link.LastSequence)
	return err
}

// InsertSSOAuditEventInTransaction records a redacted host outcome atomically
// with its account mutation.
func InsertSSOAuditEventInTransaction(ctx context.Context, tx *sqlx.Tx, event *SSOAuditEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	if event.SourceIDsJSON == "" {
		event.SourceIDsJSON = "[]"
	}
	if event.RoleChangesJSON == "" {
		event.RoleChangesJSON = "{}"
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_audit_events
		(id, operation_id, actor_user_id, kind, binding_id, user_id, outcome, created_at,
		 binding_revision, sequence, tenant_id, reason_code, source_ids_json, role_changes_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), event.ID, event.OperationID, event.ActorUserID, event.Kind,
		event.BindingID, event.UserID, event.Outcome, event.CreatedAt, event.BindingRevision, event.Sequence,
		event.TenantID, event.ReasonCode, event.SourceIDsJSON, event.RoleChangesJSON)
	return err
}

// SSOSuccessOperationExists resolves an uncertain commit after the operator
// has re-established the PostgreSQL maintenance fence.
func (s *Store) SSOSuccessOperationExists(ctx context.Context, operationID string) (bool, error) {
	var exists bool
	err := s.ro.GetContext(ctx, &exists, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_audit_events WHERE operation_id = ? AND outcome = 'success'
	)`), operationID)
	return exists, err
}

// HasLiveSSOLink reports whether an account is linked by any enabled binding.
func (s *Store) HasLiveSSOLink(ctx context.Context, userID string) (bool, error) {
	var exists bool
	err := s.ro.GetContext(ctx, &exists, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links l JOIN auth_sso_bindings b ON b.id = l.binding_id
		WHERE l.user_id = ? AND b.enabled = TRUE
	)`), userID)
	return exists, err
}

// HasAnySSOLink reports whether an account holds any retained link row.
func (s *Store) HasAnySSOLink(ctx context.Context, userID string) (bool, error) {
	var exists bool
	err := s.ro.GetContext(ctx, &exists, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links WHERE user_id = ?
	)`), userID)
	return exists, err
}

// HasMappedOrgAdmin returns only the projection for a binding in the
// account's current organization at the current host time.
func (s *Store) HasMappedOrgAdmin(ctx context.Context, userID, orgID string) (bool, error) {
	return s.HasMappedOrgAdminAt(ctx, userID, orgID, time.Now().UTC())
}

// HasMappedOrgAdminAt validates the shared link authority snapshot and its
// binding revision, generations and eight-hour deadline for mapped admin.
func (s *Store) HasMappedOrgAdminAt(ctx context.Context, userID, orgID string, now time.Time) (bool, error) {
	if userID == "" || orgID == "" {
		return false, nil
	}
	ready, err := db.TableExistsContext(ctx, s.ro, "sso_unit_link_authority")
	if err != nil {
		return false, err
	}
	if !ready {
		return s.legacyMappedOrgAdmin(ctx, userID, orgID)
	}
	var authority struct {
		VerifiedAt time.Time `db:"verified_at"`
		ValidUntil time.Time `db:"valid_until"`
	}
	err = s.ro.GetContext(ctx, &authority, s.ro.Rebind(`SELECT a.verified_at, a.valid_until
		FROM auth_sso_links l
		JOIN auth_sso_bindings b ON b.id = l.binding_id
		JOIN sso_unit_link_authority a ON a.link_id = l.id AND a.binding_id = l.binding_id
		JOIN auth_sso_user_watermarks w ON w.user_id = l.user_id
		JOIN auth_sso_mode m ON m.id = 1 AND m.mode = 'active'
		WHERE l.user_id = ? AND l.mapped_org_admin = TRUE AND a.mapped_org_admin = TRUE
		AND b.scope_kind = 'organization' AND b.org_id = ? AND b.enabled = TRUE AND b.suspended = FALSE
		AND b.revision = a.binding_revision AND l.link_generation = a.link_generation
		AND w.generation = a.user_generation AND a.verified_at <= ? AND a.valid_until IS NOT NULL
		AND ? < a.valid_until LIMIT 1`), userID, orgID, now.UTC(), now.UTC())
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return managedAuthorityDeadlineCurrent(authority.VerifiedAt, authority.ValidUntil, now), nil
}

const ssoManagedDeadline = 8 * time.Hour

// ManagedBindingAuthority pairs one current link authority snapshot with its
// persisted binding so callers can apply live approval before using it.
type ManagedBindingAuthority struct {
	Binding        SSOProviderBinding
	VerifiedAt     time.Time
	ValidUntil     time.Time
	MappedOrgAdmin bool
}

// ManagedBindingAuthorities lists every binding whose persisted link authority
// is currently valid for userID in orgID. Callers must still apply live
// configuration approval before exposing managed projections.
func (s *Store) ManagedBindingAuthorities(
	ctx context.Context, userID, orgID string, now time.Time,
) ([]ManagedBindingAuthority, error) {
	if userID == "" || orgID == "" {
		return nil, nil
	}
	var rows []struct {
		BindingID      string    `db:"binding_id"`
		VerifiedAt     time.Time `db:"verified_at"`
		ValidUntil     time.Time `db:"valid_until"`
		MappedOrgAdmin bool      `db:"mapped_org_admin"`
	}
	if err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(`SELECT b.id AS binding_id,
		a.verified_at, a.valid_until, (l.mapped_org_admin AND a.mapped_org_admin) AS mapped_org_admin
		FROM auth_sso_links l
		JOIN auth_sso_bindings b ON b.id = l.binding_id
		JOIN sso_unit_link_authority a ON a.link_id = l.id AND a.binding_id = l.binding_id
		JOIN auth_sso_user_watermarks w ON w.user_id = l.user_id
		JOIN auth_sso_mode m ON m.id = 1 AND m.mode = 'active'
		WHERE l.user_id = ? AND b.enabled = TRUE AND b.suspended = FALSE
		AND b.revision = a.binding_revision AND l.link_generation = a.link_generation
		AND w.generation = a.user_generation AND a.valid_until IS NOT NULL
		AND a.verified_at <= ? AND a.valid_until > ?
		AND ((b.scope_kind = 'organization' AND b.org_id <> '' AND b.org_id = ?)
			OR (b.scope_kind = 'instance' AND b.org_id = ''))
		ORDER BY b.id`), userID, now.UTC(), now.UTC(), orgID); err != nil {
		return nil, err
	}
	out := make([]ManagedBindingAuthority, 0, len(rows))
	for _, row := range rows {
		if !managedAuthorityDeadlineCurrent(row.VerifiedAt, row.ValidUntil, now) {
			continue
		}
		binding, err := getSSOProviderBinding(ctx, s.ro, `b.id = ?`, row.BindingID)
		if err != nil {
			return nil, err
		}
		out = append(out, ManagedBindingAuthority{
			Binding: binding, VerifiedAt: row.VerifiedAt.UTC(), ValidUntil: row.ValidUntil.UTC(),
			MappedOrgAdmin: row.MappedOrgAdmin,
		})
	}
	return out, nil
}

func managedAuthorityDeadlineCurrent(verifiedAt, validUntil, now time.Time) bool {
	verifiedAt, validUntil, now = verifiedAt.UTC(), validUntil.UTC(), now.UTC()
	if !validUntil.After(verifiedAt) || validUntil.Sub(verifiedAt) > ssoManagedDeadline {
		return false
	}
	return !now.Before(verifiedAt) && now.Before(validUntil)
}

func (s *Store) legacyMappedOrgAdmin(ctx context.Context, userID, orgID string) (bool, error) {
	var exists bool
	err := s.ro.GetContext(ctx, &exists, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links l JOIN auth_sso_bindings b ON b.id = l.binding_id
		WHERE l.user_id = ? AND l.mapped_org_admin = TRUE AND b.scope_kind = 'organization'
		AND b.org_id = ? AND b.enabled = TRUE
	)`), userID, orgID)
	return exists, err
}

func LookupSSOLinkBySubjectInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID, issuer, subject string) (SSOLink, error) {
	return lookupSSOLink(ctx, tx, `binding_id = ? AND issuer = ? AND subject = ?`, bindingID, issuer, subject)
}

func LookupSSOLinkByIDInTransaction(ctx context.Context, tx *sqlx.Tx, id string) (SSOLink, error) {
	return lookupSSOLink(ctx, tx, `id = ?`, id)
}

func ListSSOLinksByBindingInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID string) ([]SSOLink, error) {
	var links []SSOLink
	err := tx.SelectContext(ctx, &links, tx.Rebind(`SELECT id, binding_id, issuer, subject, user_id,
		mapped_org_admin, credential_provenance, created_at, link_generation, last_sequence
		FROM auth_sso_links WHERE binding_id = ? ORDER BY id`), bindingID)
	return links, err
}

func LookupSSOLinkByUserInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID, userID string) (SSOLink, error) {
	return lookupSSOLink(ctx, tx, `binding_id = ? AND user_id = ?`, bindingID, userID)
}

func HasAnySSOLinkInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links WHERE user_id = ?
	)`), userID)
	return exists, err
}

func HasLiveSSOLinkInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links l JOIN auth_sso_bindings b ON b.id = l.binding_id
		WHERE l.user_id = ? AND b.enabled = TRUE
	)`), userID)
	return exists, err
}
