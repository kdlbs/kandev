package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/kandev/kandev/internal/agent/settings/models"
)

// MigrateDynamicTierActivations settles the persisted activation decision for
// dynamic profiles that predate the convergence of ordered tiers into dynamic
// routing. priorKnown is false when the retired tiers setting could not be
// recovered; those profiles keep the flat traversal and are marked for review.
// The migration only writes the activation column: saved selection documents
// and unknown metadata are preserved byte-for-byte, and active chains are
// never rewritten.
func (r *sqliteRepository) MigrateDynamicTierActivations(ctx context.Context, priorEnabled, priorKnown bool) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var pending []string
	if err := tx.SelectContext(ctx, &pending, tx.Rebind(`
		SELECT profile_id FROM dynamic_agent_profiles
		WHERE tiers_activation IS NULL OR tiers_activation = ''
	`)); err != nil {
		return err
	}
	for _, profileID := range pending {
		hasTiers, err := profileHasTierMetadataTx(ctx, tx, profileID)
		if err != nil {
			return err
		}
		activation := models.TiersActivationLegacy
		if hasTiers {
			switch {
			case !priorKnown:
				activation = models.TiersActivationUnknown
			case priorEnabled:
				activation = models.TiersActivationActive
			default:
				activation = models.TiersActivationDormant
			}
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE dynamic_agent_profiles SET tiers_activation = ? WHERE profile_id = ?
		`), activation, profileID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func profileHasTierMetadataTx(ctx context.Context, tx interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	Rebind(string) string
}, profileID string) (bool, error) {
	rows, err := tx.QueryContext(ctx, tx.Rebind(`
		SELECT COALESCE(rules_json, '') FROM dynamic_agent_routes
		WHERE dynamic_profile_id = ? ORDER BY position ASC
	`), profileID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		if rulesHaveTierMetadata(raw) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func rulesHaveTierMetadata(raw string) bool {
	if raw == "" {
		return false
	}
	var document struct {
		Selection json.RawMessage `json:"selection"`
	}
	if err := json.Unmarshal([]byte(raw), &document); err != nil || len(document.Selection) == 0 {
		return false
	}
	var selection map[string]json.RawMessage
	if err := json.Unmarshal(document.Selection, &selection); err != nil || selection == nil {
		return false
	}
	_, joined := selection["join_previous"]
	_, tier := selection["tier"]
	return joined || tier
}
