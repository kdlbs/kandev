package orgunit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

// ErrTenantDeletionInProgress rejects new managed references once a tenant
// has committed durable deletion intent.
var ErrTenantDeletionInProgress = errors.New("tenant deletion is in progress")

// UnitRuleTarget is one current policy rule target. It exists even when the
// rule currently matches no member, so tenant and unit deletion cannot race a
// future grant insertion.
type UnitRuleTarget struct {
	BindingID       string
	RuleID          string
	OrgID           string
	ScopeKind       string
	UnitID          string
	BindingRevision int64
}

func checkTenantDeletionFenceInTransaction(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	if orgID == "" {
		return nil
	}
	exists, err := db.TableExistsContext(ctx, tx, "org_deletions")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	var deleting bool
	if err := tx.GetContext(ctx, &deleting, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM org_deletions WHERE org_id = ?
	)`), orgID); err != nil {
		return err
	}
	if deleting {
		return ErrTenantDeletionInProgress
	}
	return nil
}

// ValidateRuleTargetsInTransaction checks that every supplied unit rule target
// is a valid standard unit in the binding's scope without registering live
// deletion references. Drafts use this path until approval/enablement.
func ValidateRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, targets []UnitRuleTarget,
) error {
	var scopeKind, orgID string
	var revision int64
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT scope_kind, org_id, revision
		FROM auth_sso_bindings WHERE id = ?`), bindingID).Scan(&scopeKind, &orgID, &revision); err != nil {
		return fmt.Errorf("read binding for rule targets: %w", err)
	}
	return validateScopeRuleTargetsInTransaction(ctx, tx, scopeKind, orgID, revision, targets)
}

// ValidateScopeRuleTargetsInTransaction validates target units for a binding
// shape that has not been inserted yet (draft creation) without writing refs.
func ValidateScopeRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, scopeKind, orgID string, targets []UnitRuleTarget,
) error {
	return validateScopeRuleTargetsInTransaction(ctx, tx, scopeKind, orgID, 1, targets)
}

func validateScopeRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, scopeKind, orgID string, revision int64, targets []UnitRuleTarget,
) error {
	if err := checkTenantDeletionFenceInTransaction(ctx, tx, orgID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for index := range targets {
		target := &targets[index]
		target.ScopeKind = scopeKind
		target.OrgID = orgID
		target.BindingRevision = revision
		if err := validateRuleTargetFields(target, seen); err != nil {
			return err
		}
		seen[target.RuleID] = true
		if err := validateRuleTargetUnit(ctx, tx, target); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceRuleTargetsInTransaction replaces every current unit rule target for
// one binding inside the auth policy transaction.
func ReplaceRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, targets []UnitRuleTarget,
) error {
	if strings.TrimSpace(bindingID) == "" {
		return errors.New("rule targets require a binding id")
	}
	var scopeKind, orgID string
	var revision int64
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT scope_kind, org_id, revision
		FROM auth_sso_bindings WHERE id = ?`), bindingID).Scan(&scopeKind, &orgID, &revision); err != nil {
		return fmt.Errorf("read binding for rule targets: %w", err)
	}
	if err := checkTenantDeletionFenceInTransaction(ctx, tx, orgID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_rule_targets WHERE binding_id = ?`), bindingID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for index := range targets {
		target := &targets[index]
		target.BindingID = bindingID
		target.ScopeKind = scopeKind
		target.OrgID = orgID
		target.BindingRevision = revision
		if err := validateRuleTargetFields(target, seen); err != nil {
			return err
		}
		seen[target.RuleID] = true
		if err := validateRuleTargetUnit(ctx, tx, target); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO sso_unit_rule_targets
			(binding_id, rule_id, org_id, scope_kind, unit_id, binding_revision)
			VALUES (?, ?, ?, ?, ?, ?)`), target.BindingID, target.RuleID, target.OrgID,
			target.ScopeKind, target.UnitID, target.BindingRevision); err != nil {
			return err
		}
	}
	return nil
}

func validateRuleTargetFields(target *UnitRuleTarget, seen map[string]bool) error {
	if target == nil || strings.TrimSpace(target.RuleID) == "" || strings.TrimSpace(target.UnitID) == "" ||
		target.BindingRevision <= 0 {
		return errors.New("rule target requires rule, unit and binding revision")
	}
	if len(target.RuleID) > 128 || strings.ContainsAny(target.RuleID, "\r\n\x00") {
		return errors.New("rule target id is invalid")
	}
	if err := validateGrantScope(target.ScopeKind, target.OrgID); err != nil {
		return err
	}
	if seen[target.RuleID] {
		return fmt.Errorf("duplicate rule target %q", target.RuleID)
	}
	return nil
}

func validateRuleTargetUnit(ctx context.Context, tx *sqlx.Tx, target *UnitRuleTarget) error {
	unit, err := loadUnitNode(ctx, tx, tx.Rebind, target.UnitID)
	if err != nil {
		return err
	}
	if unit == nil {
		return fmt.Errorf("rule target unit %q does not exist", target.UnitID)
	}
	units, err := loadUnitNodes(ctx, tx, tx.Rebind, AncestorIDs(unit.Path))
	if err != nil {
		return err
	}
	if !validUnitTree(*unit, units, false) {
		return fmt.Errorf("rule target unit %q is not a valid standard unit", target.UnitID)
	}
	if target.ScopeKind == string(GrantScopeInstance) && unit.OrgID != "" {
		return fmt.Errorf("instance rule target unit %q belongs to an organization", target.UnitID)
	}
	if target.ScopeKind == string(GrantScopeOrganization) && unit.OrgID != target.OrgID {
		return fmt.Errorf("rule target unit %q belongs to another organization", target.UnitID)
	}
	return nil
}

// DeleteStaleBindingGrantsInTransaction removes retained managed grants for a
// binding whose rule was removed or retargeted, preserving grants for
// unchanged rules and every manual row. It returns the affected rule IDs.
func DeleteStaleBindingGrantsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, targets []UnitRuleTarget,
) ([]string, error) {
	current := make(map[string]string, len(targets))
	for _, target := range targets {
		current[target.RuleID] = target.UnitID
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`SELECT DISTINCT rule_id, unit_id
		FROM sso_unit_grants WHERE binding_id = ?`), bindingID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	removedSet := map[string]bool{}
	for rows.Next() {
		var ruleID, unitID string
		if err := rows.Scan(&ruleID, &unitID); err != nil {
			return nil, err
		}
		if current[ruleID] != unitID {
			removedSet[ruleID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	removed := make([]string, 0, len(removedSet))
	for ruleID := range removedSet {
		removed = append(removed, ruleID)
	}
	sort.Strings(removed)
	for _, ruleID := range removed {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_grants
			WHERE binding_id = ? AND rule_id = ?`), bindingID, ruleID); err != nil {
			return nil, err
		}
	}
	return removed, nil
}

// DeleteRuleTargetsForBindingInTransaction clears only the selected binding's
// current rule targets.
func DeleteRuleTargetsForBindingInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_rule_targets WHERE binding_id = ?`), bindingID)
	return err
}

// DeleteLinkGrantsAndAuthorityInTransaction removes only the selected link's
// managed sources and shared authority snapshot, preserving manual rows.
func DeleteLinkGrantsAndAuthorityInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) error {
	if err := DeleteLinkGrantsInTransaction(ctx, tx, linkID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_link_authority WHERE link_id = ?`), linkID)
	return err
}

// DeleteBindingManagedReferencesInTransaction clears only the selected
// binding's rule targets, grants and authority snapshots for retirement.
func DeleteBindingManagedReferencesInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID string) error {
	if err := DeleteRuleTargetsForBindingInTransaction(ctx, tx, bindingID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_link_authority WHERE binding_id = ?`), bindingID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_grants WHERE binding_id = ?`), bindingID)
	return err
}

// ValidateBindingRuleTargetsInTransaction verifies that every current
// unit-grant rule on a binding has the exact restricted reference row at the
// locked binding revision. A mismatch makes managed refresh ineligible.
func ValidateBindingRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID, scopeKind, orgID string, revision int64,
	expected map[string]string,
) error {
	exists, err := db.TableExistsContext(ctx, tx, "sso_unit_rule_targets")
	if err != nil {
		return err
	}
	if !exists {
		if len(expected) == 0 {
			return nil
		}
		return errors.New("rule target table is missing")
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`SELECT rule_id, org_id, scope_kind, unit_id, binding_revision
		FROM sso_unit_rule_targets WHERE binding_id = ?`), bindingID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	seen := map[string]bool{}
	for rows.Next() {
		var ruleID, rowOrg, rowScope, unitID string
		var rowRevision int64
		if err := rows.Scan(&ruleID, &rowOrg, &rowScope, &unitID, &rowRevision); err != nil {
			return err
		}
		unit, ok := expected[ruleID]
		if !ok || unit != unitID || rowOrg != orgID || rowScope != scopeKind || rowRevision != revision {
			return errors.New("rule target does not match the binding revision")
		}
		seen[ruleID] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(seen) != len(expected) {
		return errors.New("rule target set is incomplete")
	}
	return nil
}

// UpdateBindingRuleTargetRevisionInTransaction keeps current restricted
// references aligned with a non-policy binding revision advance (suspension or
// reapproval) without changing their targets.
func UpdateBindingRuleTargetRevisionInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, revision int64,
) error {
	exists, err := db.TableExistsContext(ctx, tx, "sso_unit_rule_targets")
	if err != nil || !exists {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE sso_unit_rule_targets
		SET binding_revision = ? WHERE binding_id = ?`), revision, bindingID)
	return err
}
