package orgunit

import (
	"context"
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"
)

// UnitManualMembership is the editable manual source row for one account.
type UnitManualMembership struct {
	Role      string    `json:"role"`
	AddedBy   string    `json:"added_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// UnitManagedMembership is one retained managed source row, including expired
// and revoked snapshots kept for inspection and cleanup.
type UnitManagedMembership struct {
	BindingID    string     `json:"binding_id"`
	ProviderID   string     `json:"provider_id"`
	LinkID       string     `json:"link_id"`
	RuleID       string     `json:"rule_id"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	VerifiedAt   *time.Time `json:"verified_at,omitempty"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	LastSequence *int64     `json:"last_sequence,omitempty"`
}

// UnitMemberAccess groups one account's independent manual and managed unit
// sources and reports the server-evaluated effective role at this unit.
type UnitMemberAccess struct {
	UserID          string                  `json:"user_id"`
	Manual          *UnitManualMembership   `json:"manual"`
	Managed         []UnitManagedMembership `json:"managed"`
	EffectiveRole   string                  `json:"effective_role"`
	EffectiveSource string                  `json:"effective_source"`
}

type unitGrantInspectionRow struct {
	UserID       string       `db:"user_id"`
	BindingID    string       `db:"binding_id"`
	LinkID       string       `db:"link_id"`
	RuleID       string       `db:"rule_id"`
	Role         string       `db:"role"`
	ProviderID   string       `db:"provider_id"`
	LastSequence *int64       `db:"last_sequence"`
	VerifiedAt   sql.NullTime `db:"verified_at"`
	ValidUntil   sql.NullTime `db:"valid_until"`
}

// ListUnitMemberAccess returns the unit-manager source projection while
// leaving ListMembers and its effective-row contract unchanged.
func (s *Store) ListUnitMemberAccess(ctx context.Context, unitID string) ([]UnitMemberAccess, error) {
	manualRows, err := s.ro.QueryxContext(ctx, s.ro.Rebind(`SELECT user_id, role, added_by, created_at
		FROM unit_members WHERE unit_id = ? ORDER BY created_at, user_id`), unitID)
	if err != nil {
		return nil, err
	}
	byUser, order, err := scanUnitManualRows(manualRows)
	_ = manualRows.Close()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	version := s.authSSOSchemaVersion
	s.mu.RUnlock()
	authEnabled, tenancyEnabled, now := s.authorityState()
	if authEnabled && version > 0 {
		if err := s.appendUnitManagedAccess(ctx, unitID, byUser, &order, now, tenancyEnabled, version); err != nil {
			return nil, err
		}
	}
	applyUnitEffectiveAccess(byUser, order)
	return finalizeUnitMemberAccess(byUser, order), nil
}

func scanUnitManualRows(rows *sqlx.Rows) (
	map[string]*UnitMemberAccess, []string, error,
) {
	byUser := map[string]*UnitMemberAccess{}
	order := make([]string, 0)
	accessFor := func(userID string) *UnitMemberAccess {
		if existing, ok := byUser[userID]; ok {
			return existing
		}
		row := &UnitMemberAccess{UserID: userID, Managed: []UnitManagedMembership{}}
		byUser[userID] = row
		order = append(order, userID)
		return row
	}
	for rows.Next() {
		var userID, role, addedBy string
		var createdAt time.Time
		if err := rows.Scan(&userID, &role, &addedBy, &createdAt); err != nil {
			return nil, nil, err
		}
		accessFor(userID).Manual = &UnitManualMembership{
			Role: role, AddedBy: addedBy, CreatedAt: createdAt.UTC(),
		}
	}
	return byUser, order, rows.Err()
}

func (s *Store) appendUnitManagedAccess(
	ctx context.Context, unitID string, byUser map[string]*UnitMemberAccess, order *[]string,
	now time.Time, tenancyEnabled bool, version int,
) error {
	active, err := s.unitActiveManagedKeys(ctx, unitID, now, tenancyEnabled)
	if err != nil {
		return err
	}
	// Retained sources remain inspectable even when they confer no access.
	sequence := "NULL AS last_sequence"
	if version >= 2 {
		sequence = "l.last_sequence"
	}
	rows, err := s.ro.QueryxContext(ctx, s.ro.Rebind(`SELECT g.user_id, g.binding_id, g.link_id,
		g.rule_id, g.role, b.provider_id, `+sequence+`, a.verified_at, a.valid_until
		FROM sso_unit_grants g
		JOIN auth_sso_links l ON l.id = g.link_id AND l.binding_id = g.binding_id
		JOIN auth_sso_bindings b ON b.id = g.binding_id
		LEFT JOIN sso_unit_link_authority a ON a.link_id = g.link_id AND a.binding_id = g.binding_id
		WHERE g.unit_id = ? ORDER BY g.user_id, g.binding_id, g.link_id, g.rule_id`), unitID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var row unitGrantInspectionRow
		if err := rows.StructScan(&row); err != nil {
			return err
		}
		managed := unitManagedMembershipFromRow(row, active, now)
		container, ok := byUser[row.UserID]
		if !ok {
			container = &UnitMemberAccess{UserID: row.UserID, Managed: []UnitManagedMembership{}}
			byUser[row.UserID] = container
			*order = append(*order, row.UserID)
		}
		container.Managed = append(container.Managed, managed)
	}
	return rows.Err()
}

func (s *Store) unitActiveManagedKeys(
	ctx context.Context, unitID string, now time.Time, tenancyEnabled bool,
) (map[string]bool, error) {
	candidates, err := s.queryManagedCandidates(ctx, `g.unit_id = ?`, unitID)
	if err != nil {
		return nil, err
	}
	units, err := s.loadUnitTreeNodes(ctx, []string{unitID})
	if err != nil {
		return nil, err
	}
	active := make(map[string]bool, len(candidates))
	for _, candidate := range s.filterEligibleManagedCandidates(
		ctx, candidates, now, tenancyEnabled, managedPlacement{}, units) {
		active[managedGrantKey(candidate.BindingID, candidate.LinkID, candidate.RuleID)] = true
	}
	return active, nil
}

func managedGrantKey(bindingID, linkID, ruleID string) string {
	return bindingID + "/" + linkID + "/" + ruleID
}

func unitManagedMembershipFromRow(
	row unitGrantInspectionRow, active map[string]bool, now time.Time,
) UnitManagedMembership {
	status := "revoked"
	if active[managedGrantKey(row.BindingID, row.LinkID, row.RuleID)] {
		status = "active"
	} else if row.ValidUntil.Valid && row.VerifiedAt.Valid &&
		!row.ValidUntil.Time.UTC().After(now.UTC()) {
		status = "expired"
	}
	managed := UnitManagedMembership{
		BindingID: row.BindingID, ProviderID: row.ProviderID, LinkID: row.LinkID,
		RuleID: row.RuleID, Role: row.Role, Status: status, LastSequence: row.LastSequence,
	}
	if row.VerifiedAt.Valid {
		value := row.VerifiedAt.Time.UTC()
		managed.VerifiedAt = &value
	}
	if row.ValidUntil.Valid {
		value := row.ValidUntil.Time.UTC()
		managed.ValidUntil = &value
	}
	return managed
}

func applyUnitEffectiveAccess(byUser map[string]*UnitMemberAccess, order []string) {
	for _, key := range order {
		row := byUser[key]
		roles := make([]string, 0, 1+len(row.Managed))
		if row.Manual != nil {
			roles = append(roles, row.Manual.Role)
		}
		for _, managed := range row.Managed {
			if managed.Status == "active" {
				roles = append(roles, managed.Role)
			}
		}
		row.EffectiveRole = strongest(roles)
		switch {
		case row.EffectiveRole == "":
			row.EffectiveSource = "none"
		case row.Manual != nil && row.Manual.Role == row.EffectiveRole:
			row.EffectiveSource = "manual"
		default:
			row.EffectiveSource = "managed"
		}
	}
}

func finalizeUnitMemberAccess(byUser map[string]*UnitMemberAccess, order []string) []UnitMemberAccess {
	out := make([]UnitMemberAccess, 0, len(order))
	for _, userID := range order {
		out = append(out, *byUser[userID])
	}
	return out
}
