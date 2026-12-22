package auth

import (
	"sort"

	"github.com/kandev/kandev/internal/orgunit"
)

type ssoManagedSnapshot struct {
	AccessChanged    bool
	AuditSourceIDs   []string
	AuditRoleChanges ssoAuditRoleChanges
}

// ssoAuditRoleChanges preserves the existing mapped_admin and rule_ids keys
// while adding the redacted old-to-new source delta. Only stable rule, unit
// and role identifiers are recorded; group names and raw claims never enter it.
type ssoAuditRoleChanges struct {
	MappedAdmin         bool                 `json:"mapped_admin"`
	RuleIDs             []string             `json:"rule_ids"`
	PreviousMappedAdmin bool                 `json:"previous_mapped_admin"`
	MappedAdminChanged  bool                 `json:"mapped_admin_changed"`
	AddedRuleIDs        []string             `json:"added_rule_ids"`
	RevokedRuleIDs      []string             `json:"revoked_rule_ids"`
	RoleChanges         []ssoAuditRoleChange `json:"role_changes"`
}

type ssoAuditRoleChange struct {
	RuleID     string `json:"rule_id"`
	FromRole   string `json:"from_role,omitempty"`
	ToRole     string `json:"to_role,omitempty"`
	FromUnitID string `json:"from_unit_id,omitempty"`
	ToUnitID   string `json:"to_unit_id,omitempty"`
}

func buildSSOAuditDelta(
	oldMapped bool, oldGrants []orgunit.UnitGrant, mapped bool, grants []orgunit.UnitGrant,
) ([]string, ssoAuditRoleChanges) {
	oldByID := make(map[string]orgunit.UnitGrant, len(oldGrants))
	for _, grant := range oldGrants {
		oldByID[grant.RuleID] = grant
	}
	newByID := make(map[string]orgunit.UnitGrant, len(grants))
	for _, grant := range grants {
		newByID[grant.RuleID] = grant
	}
	union := make(map[string]struct{}, len(oldByID)+len(newByID))
	for id := range oldByID {
		union[id] = struct{}{}
	}
	for id := range newByID {
		union[id] = struct{}{}
	}
	sourceIDs := make([]string, 0, len(union))
	for id := range union {
		sourceIDs = append(sourceIDs, id)
	}
	sort.Strings(sourceIDs)

	added := make([]string, 0)
	revoked := make([]string, 0)
	roleChanges := make([]ssoAuditRoleChange, 0)
	for _, id := range sourceIDs {
		oldGrant, hadOld := oldByID[id]
		newGrant, hasNew := newByID[id]
		switch {
		case !hadOld && hasNew:
			added = append(added, id)
			roleChanges = append(roleChanges, ssoAuditRoleChange{
				RuleID: id, ToRole: newGrant.Role, ToUnitID: newGrant.UnitID,
			})
		case hadOld && !hasNew:
			revoked = append(revoked, id)
			roleChanges = append(roleChanges, ssoAuditRoleChange{
				RuleID: id, FromRole: oldGrant.Role, FromUnitID: oldGrant.UnitID,
			})
		case hadOld && hasNew && (oldGrant.Role != newGrant.Role || oldGrant.UnitID != newGrant.UnitID):
			roleChanges = append(roleChanges, ssoAuditRoleChange{
				RuleID: id, FromRole: oldGrant.Role, ToRole: newGrant.Role,
				FromUnitID: oldGrant.UnitID, ToUnitID: newGrant.UnitID,
			})
		}
	}
	return sourceIDs, ssoAuditRoleChanges{
		MappedAdmin:         mapped,
		RuleIDs:             grantRuleIDs(grants),
		PreviousMappedAdmin: oldMapped,
		MappedAdminChanged:  oldMapped != mapped,
		AddedRuleIDs:        added,
		RevokedRuleIDs:      revoked,
		RoleChanges:         roleChanges,
	}
}

func grantRuleIDs(grants []orgunit.UnitGrant) []string {
	ids := make([]string, 0, len(grants))
	for _, grant := range grants {
		ids = append(ids, grant.RuleID)
	}
	sort.Strings(ids)
	return ids
}
