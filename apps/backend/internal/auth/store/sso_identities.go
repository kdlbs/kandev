package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// SSOIdentity binds a v2 adapter subject to one account. It is disjoint from
// password credentials and v1 provider rows.
type SSOIdentity struct {
	ID         string    `db:"id"`
	UserID     string    `db:"user_id"`
	PluginID   string    `db:"plugin_id"`
	ProviderID string    `db:"provider_id"`
	Issuer     string    `db:"issuer"`
	Subject    string    `db:"subject"`
	CreatedAt  time.Time `db:"created_at"`
}

// Insert uses the caller's transaction so credential mutations can fail as a unit.
func (i *SSOIdentity) Insert(ctx context.Context, tx sqlx.ExtContext) error {
	if i.ID == "" {
		i.ID = uuid.NewString()
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_identities
		(id, user_id, plugin_id, provider_id, issuer, subject, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), i.ID, i.UserID, i.PluginID, i.ProviderID, i.Issuer, i.Subject, i.CreatedAt)
	return err
}

// GetSSOIdentity only resolves a subject in its host-selected adapter namespace.
func GetSSOIdentity(ctx context.Context, tx sqlx.ExtContext, plugin, provider, subject string) (SSOIdentity, error) {
	var i SSOIdentity
	err := sqlx.GetContext(ctx, tx, &i, tx.Rebind(`SELECT id, user_id, plugin_id, provider_id, issuer, subject, created_at
		FROM auth_sso_identities WHERE plugin_id = ? AND provider_id = ? AND subject = ?`), plugin, provider, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOIdentity{}, ErrNotFound
	}
	return i, err
}

func (s *Store) LookupSSOIdentity(ctx context.Context, plugin, provider, subject string) (SSOIdentity, error) {
	return GetSSOIdentity(ctx, s.ro, plugin, provider, subject)
}

// DeleteSSOProviderIdentities removes v2 links only within the selected pair.
func DeleteSSOProviderIdentities(ctx context.Context, tx sqlx.ExtContext, plugin, provider string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sso_identities WHERE plugin_id = ? AND provider_id = ?`), plugin, provider)
	return err
}
