package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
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
		mapped_org_admin, credential_provenance, created_at FROM auth_sso_links WHERE `+where), args...)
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
		mapped_org_admin, credential_provenance, created_at FROM auth_sso_links WHERE user_id = ? ORDER BY created_at, id`), userID)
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
		(id, binding_id, issuer, subject, user_id, mapped_org_admin, credential_provenance, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`), link.ID, link.BindingID, link.Issuer, link.Subject, link.UserID,
		link.MappedOrgAdmin, link.CredentialProvenance, link.CreatedAt)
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
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_audit_events
		(id, operation_id, actor_user_id, kind, binding_id, user_id, outcome, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`), event.ID, event.OperationID, event.ActorUserID, event.Kind,
		event.BindingID, event.UserID, event.Outcome, event.CreatedAt)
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

// HasMappedOrgAdmin returns only the projection for a binding in the
// account's current organization. The caller still enforces the org boundary.
func (s *Store) HasMappedOrgAdmin(ctx context.Context, userID, orgID string) (bool, error) {
	if userID == "" || orgID == "" {
		return false, nil
	}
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
