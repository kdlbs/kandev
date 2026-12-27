package orgunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
)

// ErrManagedReferences is the refusal returned when a managed unit grant still
// references the unit or organization being deleted.
var ErrManagedReferences = org.ErrManagedReferences

const maxUnitGrantValidity = 8 * time.Hour

// GrantScope identifies whether a managed grant belongs to the single
// unscoped instance or to one organization.
type GrantScope string

const (
	GrantScopeInstance     GrantScope = "instance"
	GrantScopeOrganization GrantScope = "organization"
)

// UnitGrant is one separately attributable managed source for a unit.
type UnitGrant struct {
	BindingID       string `db:"binding_id"`
	LinkID          string `db:"link_id"`
	RuleID          string `db:"rule_id"`
	UserID          string `db:"user_id"`
	OrgID           string `db:"org_id"`
	ScopeKind       string `db:"scope_kind"`
	UnitID          string `db:"unit_id"`
	Role            string `db:"role"`
	BindingRevision int64  `db:"binding_revision"`
	LinkGeneration  int64  `db:"link_generation"`
}

// UnitLinkAuthority is the validated link snapshot shared by managed reads.
type UnitLinkAuthority struct {
	LinkID          string     `db:"link_id"`
	BindingID       string     `db:"binding_id"`
	BindingRevision int64      `db:"binding_revision"`
	VerifiedAt      time.Time  `db:"verified_at"`
	ValidUntil      *time.Time `db:"valid_until"`
	LinkGeneration  int64      `db:"link_generation"`
	UserGeneration  int64      `db:"user_generation"`
	MappedOrgAdmin  bool       `db:"mapped_org_admin"`
}

// UserGrantGeneration is the explicit user revocation generation for managed
// authority. A missing row makes managed grants ineligible.
type UserGrantGeneration struct {
	UserID     string `db:"user_id"`
	Generation int64  `db:"generation"`
}

// SetUnitLinkAuthorityInTransaction stores or replaces a link's authority
// snapshot using the caller's auth writer transaction.
func SetUnitLinkAuthorityInTransaction(ctx context.Context, tx *sqlx.Tx, authority *UnitLinkAuthority) error {
	if authority == nil || strings.TrimSpace(authority.LinkID) == "" || strings.TrimSpace(authority.BindingID) == "" {
		return errors.New("unit link authority requires link and binding ids")
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO sso_unit_link_authority
		(link_id, binding_id, binding_revision, verified_at, valid_until, link_generation, user_generation, mapped_org_admin)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (link_id) DO UPDATE SET
			binding_id = EXCLUDED.binding_id,
			binding_revision = EXCLUDED.binding_revision,
			verified_at = EXCLUDED.verified_at,
			valid_until = EXCLUDED.valid_until,
			link_generation = EXCLUDED.link_generation,
			user_generation = EXCLUDED.user_generation,
			mapped_org_admin = EXCLUDED.mapped_org_admin`),
		authority.LinkID, authority.BindingID, authority.BindingRevision, authority.VerifiedAt.UTC(),
		nullableTimeValue(authority.ValidUntil), authority.LinkGeneration, authority.UserGeneration,
		authority.MappedOrgAdmin)
	return err
}

// SetUserGrantGenerationInTransaction stores the explicit managed-authority
// generation for one user.
func SetUserGrantGenerationInTransaction(ctx context.Context, tx *sqlx.Tx, userID string, generation int64) error {
	if strings.TrimSpace(userID) == "" {
		return errors.New("user grant generation requires a user id")
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO sso_unit_user_grant_generations (user_id, generation)
		VALUES (?, ?) ON CONFLICT (user_id) DO UPDATE SET generation = EXCLUDED.generation`), userID, generation)
	return err
}

// ReplaceLinkGrantsInTransaction replaces only the grants owned by linkID.
func ReplaceLinkGrantsInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string, grants []UnitGrant) error {
	for index := range grants {
		if grants[index].LinkID != linkID {
			return fmt.Errorf("unit grant link %q does not match replaced link %q", grants[index].LinkID, linkID)
		}
		if err := validateUnitGrantWrite(ctx, tx, &grants[index]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_grants WHERE link_id = ?`), linkID); err != nil {
		return err
	}
	for index := range grants {
		grant := &grants[index]
		if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO sso_unit_grants
			(binding_id, link_id, rule_id, user_id, org_id, scope_kind, unit_id, role, binding_revision, link_generation)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			grant.BindingID, grant.LinkID, grant.RuleID, grant.UserID, grant.OrgID, grant.ScopeKind,
			grant.UnitID, grant.Role, grant.BindingRevision, grant.LinkGeneration); err != nil {
			return err
		}
	}
	return nil
}

// DeleteLinkGrantsInTransaction clears only the grants for one link.
func DeleteLinkGrantsInTransaction(ctx context.Context, tx *sqlx.Tx, linkID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_grants WHERE link_id = ?`), linkID)
	return err
}

// DeleteUnitGrantInTransaction removes one selected source by its source key.
func DeleteUnitGrantInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID, linkID, ruleID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM sso_unit_grants
		WHERE binding_id = ? AND link_id = ? AND rule_id = ?`), bindingID, linkID, ruleID)
	return err
}

type unitNode struct {
	ID       string `db:"id"`
	OrgID    string `db:"org_id"`
	ParentID string `db:"parent_id"`
	Kind     Kind   `db:"kind"`
	Path     string `db:"path"`
}

func loadUnitNode(ctx context.Context, q db.Queryer, rebind func(string) string, id string) (*unitNode, error) {
	var node unitNode
	if err := sqlx.GetContext(ctx, q, &node, rebind(`SELECT id, org_id, parent_id, kind, path FROM org_units WHERE id = ?`), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &node, nil
}

func loadUnitNodes(ctx context.Context, q db.Queryer, rebind func(string) string, ids []string) (map[string]unitNode, error) {
	ids = uniqueStrings(ids)
	if len(ids) == 0 {
		return map[string]unitNode{}, nil
	}
	query, args, err := sqlx.In(`SELECT id, org_id, parent_id, kind, path FROM org_units WHERE id IN (?)`, ids)
	if err != nil {
		return nil, err
	}
	return queryUnitNodes(ctx, q, rebind(query), args)
}

// queryUnitNodes runs a query returning unit node columns and indexes the rows
// by unit ID.
func queryUnitNodes(ctx context.Context, q db.Queryer, query string, args []any) (map[string]unitNode, error) {
	rows, err := q.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]unitNode{}
	for rows.Next() {
		var node unitNode
		if err := rows.StructScan(&node); err != nil {
			return nil, err
		}
		out[node.ID] = node
	}
	return out, rows.Err()
}

// loadUnitTreeNodes loads the requested units and every ancestor reachable
// through parent_id in one bounded query. The returned map is one consistent
// snapshot used to validate both the destination tree and every grant target.
func (s *Store) loadUnitTreeNodes(ctx context.Context, rootIDs []string) (map[string]unitNode, error) {
	roots := uniqueStrings(rootIDs)
	if len(roots) == 0 {
		return map[string]unitNode{}, nil
	}
	query, args, err := sqlx.In(`WITH RECURSIVE unit_tree AS (
		SELECT id, org_id, parent_id, kind, path FROM org_units WHERE id IN (?)
		UNION
		SELECT parent.id, parent.org_id, parent.parent_id, parent.kind, parent.path
		FROM org_units parent
		JOIN unit_tree child ON parent.id = child.parent_id
		WHERE child.parent_id <> ''
	)
	SELECT id, org_id, parent_id, kind, path FROM unit_tree`, roots)
	if err != nil {
		return nil, err
	}
	return queryUnitNodes(ctx, db.QueryerFor(ctx, s.ro), s.ro.Rebind(query), args)
}

func validUnitTree(unit unitNode, units map[string]unitNode, allowProtected bool) bool {
	ids := AncestorIDs(unit.Path)
	if len(ids) == 0 || ids[len(ids)-1] != unit.ID || unit.Path != "/"+strings.Join(ids, "/")+"/" {
		return false
	}
	if !validUnitAncestors(ids, unit.OrgID, units) {
		return false
	}
	if !allowProtected && unit.Kind != KindStandard {
		return false
	}
	if allowProtected && unit.Kind == KindPersonal {
		return false
	}
	return true
}

func validUnitAncestors(ids []string, orgID string, units map[string]unitNode) bool {
	for index, id := range ids {
		node, ok := units[id]
		if !ok || node.OrgID != orgID {
			return false
		}
		if node.Path != "/"+strings.Join(ids[:index+1], "/")+"/" {
			return false
		}
		if index == 0 {
			if node.ParentID != "" || node.Kind != KindRoot {
				return false
			}
			continue
		}
		if node.Kind != KindStandard || node.ParentID != ids[index-1] {
			return false
		}
	}
	return true
}

type managedGrantCandidate struct {
	BindingID                string         `db:"binding_id"`
	LinkID                   string         `db:"link_id"`
	RuleID                   string         `db:"rule_id"`
	UserID                   string         `db:"user_id"`
	OrgID                    string         `db:"org_id"`
	ScopeKind                string         `db:"scope_kind"`
	UnitID                   string         `db:"unit_id"`
	Role                     string         `db:"role"`
	BindingRevision          int64          `db:"binding_revision"`
	LinkGeneration           int64          `db:"link_generation"`
	CurrentLinkGeneration    int64          `db:"current_link_generation"`
	LinkUserID               string         `db:"link_user_id"`
	LinkBindingID            string         `db:"link_binding_id"`
	AuthorityBindingID       string         `db:"authority_binding_id"`
	AuthorityBindingRevision int64          `db:"authority_binding_revision"`
	VerifiedAt               time.Time      `db:"verified_at"`
	ValidUntil               sql.NullTime   `db:"valid_until"`
	AuthorityLinkGeneration  int64          `db:"authority_link_generation"`
	AuthorityUserGeneration  int64          `db:"authority_user_generation"`
	CurrentBindingRevision   int64          `db:"current_binding_revision"`
	BindingEnabled           bool           `db:"binding_enabled"`
	BindingSuspended         bool           `db:"binding_suspended"`
	BindingOrgID             string         `db:"binding_org_id"`
	BindingScopeKind         string         `db:"binding_scope_kind"`
	BindingPluginID          string         `db:"binding_plugin_id"`
	BindingClientSecretRef   string         `db:"binding_client_secret_ref"`
	BindingPackageDigest     string         `db:"binding_package_digest"`
	ConfigSHA256             string         `db:"config_sha256"`
	ApprovedDigest           string         `db:"approved_digest"`
	CoverageSHA256           string         `db:"coverage_sha256"`
	AdmissionGroupsJSON      string         `db:"admission_groups_json"`
	RoleRulesJSON            string         `db:"role_rules_json"`
	BindingSlotRevision      string         `db:"binding_slot_revision"`
	UserStatus               string         `db:"user_status"`
	UserOrgID                string         `db:"user_org_id"`
	UserGeneration           int64          `db:"user_generation"`
	OrgStatus                sql.NullString `db:"org_status"`
	UnitOrgID                sql.NullString `db:"unit_org_id"`
	UnitKind                 sql.NullString `db:"unit_kind"`
	UnitPath                 sql.NullString `db:"unit_path"`
}

const managedGrantBaseSQL = `SELECT g.binding_id, g.link_id, g.rule_id, g.user_id, g.org_id, g.scope_kind,
	g.unit_id, g.role, g.binding_revision, g.link_generation, l.link_generation AS current_link_generation,
	l.user_id AS link_user_id, l.binding_id AS link_binding_id,
	a.binding_id AS authority_binding_id, a.binding_revision AS authority_binding_revision,
	a.verified_at, a.valid_until, a.link_generation AS authority_link_generation,
	a.user_generation AS authority_user_generation,
	b.revision AS current_binding_revision, b.enabled AS binding_enabled, b.suspended AS binding_suspended,
	b.org_id AS binding_org_id, b.scope_kind AS binding_scope_kind, b.plugin_id AS binding_plugin_id,
	b.client_secret_ref AS binding_client_secret_ref,
	b.package_digest AS binding_package_digest, b.admission_groups_json, b.role_rules_json,
	rev.config_sha256, rev.approved_digest, rev.slot_revision AS binding_slot_revision,
	rev.coverage_sha256,
	u.status AS user_status, u.org_id AS user_org_id,
	ug.generation AS user_generation, o.status AS org_status,
	un.org_id AS unit_org_id, un.kind AS unit_kind, un.path AS unit_path
	FROM sso_unit_grants g
	JOIN auth_sso_links l ON l.id = g.link_id AND l.binding_id = g.binding_id AND l.user_id = g.user_id
	JOIN sso_unit_link_authority a ON a.link_id = g.link_id AND a.binding_id = g.binding_id
	JOIN auth_sso_bindings b ON b.id = g.binding_id
	JOIN auth_sso_binding_revisions rev ON rev.binding_id = b.id AND rev.revision = b.revision
	JOIN users u ON u.id = g.user_id
	JOIN sso_unit_user_grant_generations ug ON ug.user_id = g.user_id
	JOIN auth_sso_mode m ON m.id = 1 AND m.mode = 'active'
	LEFT JOIN orgs o ON o.id = b.org_id
	LEFT JOIN org_units un ON un.id = g.unit_id`

func (s *Store) queryManagedCandidates(ctx context.Context, where string, args ...any) ([]managedGrantCandidate, error) {
	ready, err := s.managedSSOReady(ctx)
	if err != nil || !ready {
		return nil, err
	}
	query := managedGrantBaseSQL + ` WHERE ` + where
	if strings.Contains(where, " IN (?)") {
		query, args, err = sqlx.In(query, args...)
		if err != nil {
			return nil, err
		}
	}
	rows, err := db.QueryerFor(ctx, s.ro).QueryxContext(ctx, s.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []managedGrantCandidate
	for rows.Next() {
		var candidate managedGrantCandidate
		if err := rows.StructScan(&candidate); err != nil {
			return nil, err
		}
		out = append(out, candidate)
	}
	return out, rows.Err()
}

type managedPlacement struct {
	provided       bool
	workspaceOrgID string
	unitID         string
	unitPath       string
}

func (s *Store) eligibleManagedCandidates(
	ctx context.Context, candidates []managedGrantCandidate, now time.Time, tenancyEnabled bool, placement managedPlacement,
) ([]managedGrantCandidate, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	units, err := loadUnitNodes(ctx, db.QueryerFor(ctx, s.ro), s.ro.Rebind, managedCandidateNodeIDs(candidates, placement))
	if err != nil {
		return nil, err
	}
	return s.filterEligibleManagedCandidates(ctx, candidates, now, tenancyEnabled, placement, units), nil
}

func managedCandidateNodeIDs(candidates []managedGrantCandidate, placement managedPlacement) []string {
	ids := make([]string, 0, len(candidates)*2+2)
	for _, candidate := range candidates {
		ids = append(ids, candidate.UnitID)
		ids = append(ids, AncestorIDs(candidate.UnitPath.String)...)
	}
	if placement.provided {
		ids = append(ids, placement.unitID)
		ids = append(ids, AncestorIDs(placement.unitPath)...)
	}
	return uniqueStrings(ids)
}

func (s *Store) filterEligibleManagedCandidates(
	ctx context.Context, candidates []managedGrantCandidate, now time.Time, tenancyEnabled bool,
	placement managedPlacement, units map[string]unitNode,
) []managedGrantCandidate {
	eligible := make([]managedGrantCandidate, 0, len(candidates))
	approvals := make(map[managedBindingApprovalKey]bool)
	for _, candidate := range candidates {
		if s.managedCandidateEligible(ctx, candidate, now, tenancyEnabled, placement, units, approvals) {
			eligible = append(eligible, candidate)
		}
	}
	return eligible
}

type managedBindingApprovalKey struct {
	bindingID       string
	pluginID        string
	clientSecretRef string
	packageDigest   string
	configSHA256    string
	approvedDigest  string
	slotRevision    string
	bindingRevision int64
}

func managedBindingApprovalKeyFor(candidate managedGrantCandidate) managedBindingApprovalKey {
	return managedBindingApprovalKey{
		bindingID: candidate.BindingID, pluginID: candidate.BindingPluginID,
		clientSecretRef: candidate.BindingClientSecretRef, packageDigest: candidate.BindingPackageDigest,
		configSHA256: candidate.ConfigSHA256, approvedDigest: candidate.ApprovedDigest,
		slotRevision: candidate.BindingSlotRevision, bindingRevision: candidate.CurrentBindingRevision,
	}
}

func (s *Store) bindingApprovalCurrent(
	ctx context.Context, candidate managedGrantCandidate, results map[managedBindingApprovalKey]bool,
) bool {
	key := managedBindingApprovalKeyFor(candidate)
	if result, found := results[key]; found {
		return result
	}
	s.mu.RLock()
	check := s.bindingApproval
	s.mu.RUnlock()
	if check == nil {
		return true
	}
	result := check(ctx, ManagedBindingApproval{
		BindingID: candidate.BindingID, PluginID: candidate.BindingPluginID,
		ClientSecretRef: candidate.BindingClientSecretRef,
		PackageDigest:   candidate.BindingPackageDigest, ConfigSHA256: candidate.ConfigSHA256,
		ApprovedDigest: candidate.ApprovedDigest, SlotRevision: candidate.BindingSlotRevision,
		BindingRevision: candidate.CurrentBindingRevision,
	})
	results[key] = result
	return result
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func (s *Store) managedCandidateEligible(
	ctx context.Context, candidate managedGrantCandidate, now time.Time, tenancyEnabled bool,
	placement managedPlacement, units map[string]unitNode, approvals map[managedBindingApprovalKey]bool,
) bool {
	return s.managedCandidateBaseEligible(ctx, candidate, now, tenancyEnabled, units, approvals) &&
		managedCandidatePlacementEligible(candidate, placement, units)
}

func (s *Store) managedCandidateBaseEligible(
	ctx context.Context, candidate managedGrantCandidate, now time.Time, tenancyEnabled bool,
	units map[string]unitNode, approvals map[managedBindingApprovalKey]bool,
) bool {
	if !managedAuthorityCurrent(candidate, now) {
		return false
	}
	if candidate.UserStatus != "active" || candidate.Role == "" || candidate.Role == "owner" {
		return false
	}
	if authz.NormalizeWorkspaceRole(candidate.Role) == authz.WorkspaceRoleNone {
		return false
	}
	unitOrg := candidate.UnitOrgID.String
	if !managedCandidateBindingMatches(candidate, unitOrg, tenancyEnabled) {
		return false
	}
	if !s.bindingApprovalCurrent(ctx, candidate, approvals) {
		return false
	}
	return managedCandidateTargetValid(candidate, unitOrg, units)
}

func managedCandidateBindingMatches(candidate managedGrantCandidate, unitOrg string, tenancyEnabled bool) bool {
	switch candidate.BindingScopeKind {
	case string(GrantScopeOrganization):
		return managedOrganizationBindingMatches(candidate, unitOrg, tenancyEnabled)
	case string(GrantScopeInstance):
		return managedInstanceBindingMatches(candidate, unitOrg, tenancyEnabled)
	default:
		return false
	}
}

func managedCandidateTargetValid(candidate managedGrantCandidate, unitOrg string, units map[string]unitNode) bool {
	if !candidate.UnitKind.Valid || !candidate.UnitPath.Valid {
		return false
	}
	unit, ok := units[candidate.UnitID]
	if !ok || unit.OrgID != unitOrg || string(unit.Kind) != candidate.UnitKind.String || unit.Path != candidate.UnitPath.String {
		return false
	}
	return validUnitTree(unit, units, false)
}

func managedCandidatePlacementEligible(
	candidate managedGrantCandidate, placement managedPlacement, units map[string]unitNode,
) bool {
	if !placement.provided {
		return true
	}
	switch candidate.BindingScopeKind {
	case string(GrantScopeOrganization):
		if placement.workspaceOrgID != candidate.BindingOrgID {
			return false
		}
		return validManagedDestination(candidate.BindingOrgID, candidate.UnitID, placement, units)
	case string(GrantScopeInstance):
		if placement.workspaceOrgID != "" {
			return false
		}
		return validManagedDestination("", candidate.UnitID, placement, units)
	default:
		return false
	}
}

func managedAuthorityCurrent(candidate managedGrantCandidate, now time.Time) bool {
	return managedBindingCurrent(candidate) && managedLinkCurrent(candidate) &&
		managedGenerationsCurrent(candidate) && managedDeadlineCurrent(candidate, now)
}

func managedBindingCurrent(candidate managedGrantCandidate) bool {
	if !candidate.BindingEnabled || candidate.BindingSuspended || candidate.BindingRevision <= 0 ||
		candidate.BindingRevision != candidate.CurrentBindingRevision ||
		candidate.BindingRevision != candidate.AuthorityBindingRevision {
		return false
	}
	if strings.TrimSpace(candidate.ConfigSHA256) == "" || strings.TrimSpace(candidate.ApprovedDigest) == "" {
		return false
	}
	return authstore.SSOCoverageMatchesJSON(candidate.AdmissionGroupsJSON, candidate.RoleRulesJSON,
		candidate.CoverageSHA256)
}

func managedLinkCurrent(candidate managedGrantCandidate) bool {
	return candidate.LinkUserID == candidate.UserID &&
		candidate.LinkBindingID == candidate.BindingID &&
		candidate.AuthorityBindingID == candidate.BindingID
}

func managedGenerationsCurrent(candidate managedGrantCandidate) bool {
	return candidate.LinkGeneration >= 0 &&
		candidate.LinkGeneration == candidate.CurrentLinkGeneration &&
		candidate.LinkGeneration == candidate.AuthorityLinkGeneration &&
		candidate.UserGeneration >= 0 &&
		candidate.UserGeneration == candidate.AuthorityUserGeneration
}

func managedDeadlineCurrent(candidate managedGrantCandidate, now time.Time) bool {
	if !candidate.ValidUntil.Valid {
		return false
	}
	verifiedAt := candidate.VerifiedAt.UTC()
	validUntil := candidate.ValidUntil.Time.UTC()
	if !validUntil.After(verifiedAt) || validUntil.Sub(verifiedAt) > maxUnitGrantValidity {
		return false
	}
	evaluated := now.UTC()
	return !evaluated.Before(verifiedAt) && evaluated.Before(validUntil)
}

func (s *Store) managedRolesForUser(ctx context.Context, userID string, now time.Time, tenancyEnabled bool) ([]managedGrantCandidate, error) {
	if userID == "" {
		return nil, nil
	}
	candidates, err := s.queryManagedCandidates(ctx, `g.user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	return s.eligibleManagedCandidates(ctx, candidates, now, tenancyEnabled, managedPlacement{})
}

func combineManagedRole(roles map[string]string, unitID, role string) {
	if existing, ok := roles[unitID]; ok && authz.WorkspaceRoleRank(authz.WorkspaceRole(existing)) >= authz.WorkspaceRoleRank(authz.WorkspaceRole(role)) {
		return
	}
	roles[unitID] = role
}

func (s *Store) managedMembers(ctx context.Context, unitID string, now time.Time, tenancyEnabled bool) ([]managedGrantCandidate, error) {
	units, err := s.loadUnitTreeNodes(ctx, []string{unitID})
	if err != nil {
		return nil, err
	}
	destination, ok := units[unitID]
	if !ok {
		return nil, nil
	}
	candidates, err := s.queryManagedCandidates(ctx, `g.unit_id = ?`, unitID)
	if err != nil {
		return nil, err
	}
	placement := managedPlacement{provided: true, workspaceOrgID: destination.OrgID, unitID: destination.ID, unitPath: destination.Path}
	return s.filterEligibleManagedCandidates(ctx, candidates, now, tenancyEnabled, placement, units), nil
}

func (s *Store) inheritedRolesForWorkspaces(
	ctx context.Context, userID string, workspaceIDs, unitIDs, workspaceOrgIDs []string,
) (map[string]string, error) {
	out := map[string]string{}
	if userID == "" || len(workspaceIDs) == 0 {
		return out, nil
	}
	authEnabled, tenancyEnabled, now := s.authorityState()
	manual, err := s.manualUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	destinationIDs := uniqueStrings(unitIDs)
	units, err := s.loadUnitTreeNodes(ctx, destinationIDs)
	if err != nil {
		return nil, err
	}
	managedByUnit, err := s.managedCandidatesByUnit(ctx, userID, destinationIDs, units, authEnabled, tenancyEnabled, now)
	if err != nil {
		return nil, err
	}
	for index, workspaceID := range workspaceIDs {
		unit, ok := units[unitIDs[index]]
		if !ok {
			continue
		}
		roles := s.manualWorkspaceRoles(manual, unit.Path)
		if authEnabled && len(managedByUnit) > 0 {
			placement := managedPlacement{provided: true, workspaceOrgID: workspaceOrgIDs[index], unitID: unit.ID, unitPath: unit.Path}
			for _, ancestorID := range AncestorIDs(unit.Path) {
				for _, candidate := range managedByUnit[ancestorID] {
					if managedCandidatePlacementEligible(candidate, placement, units) {
						combineManagedRole(roles, candidate.UnitID, candidate.Role)
					}
				}
			}
		}
		if role := strongest(mapValues(roles)); role != "" {
			out[workspaceID] = role
		}
	}
	return out, nil
}

func (s *Store) managedCandidatesByUnit(
	ctx context.Context, userID string, destinationIDs []string, units map[string]unitNode,
	authEnabled, tenancyEnabled bool, now time.Time,
) (map[string][]managedGrantCandidate, error) {
	if !authEnabled {
		return nil, nil
	}
	ancestorSet := map[string]bool{}
	for _, unitID := range destinationIDs {
		if unit, ok := units[unitID]; ok {
			for _, id := range AncestorIDs(unit.Path) {
				ancestorSet[id] = true
			}
		}
	}
	ancestorIDs := make([]string, 0, len(ancestorSet))
	for id := range ancestorSet {
		ancestorIDs = append(ancestorIDs, id)
	}
	sort.Strings(ancestorIDs)
	if len(ancestorIDs) == 0 {
		return nil, nil
	}
	candidates, err := s.queryManagedCandidates(ctx, `g.user_id = ? AND g.unit_id IN (?)`, userID, ancestorIDs)
	if err != nil {
		return nil, err
	}
	eligible := s.filterEligibleManagedCandidates(ctx, candidates, now, tenancyEnabled, managedPlacement{}, units)
	byUnit := make(map[string][]managedGrantCandidate, len(ancestorIDs))
	for _, candidate := range eligible {
		byUnit[candidate.UnitID] = append(byUnit[candidate.UnitID], candidate)
	}
	return byUnit, nil
}

func (s *Store) manualWorkspaceRoles(manual map[string]string, path string) map[string]string {
	roles := map[string]string{}
	for _, ancestor := range AncestorIDs(path) {
		if role, found := manual[ancestor]; found {
			combineManagedRole(roles, ancestor, role)
		}
	}
	return roles
}

func ancestorSetContains(path, unitID string) bool {
	return slices.Contains(AncestorIDs(path), unitID)
}

func mapValues(values map[string]string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func (s *Store) manualUserRoles(ctx context.Context, userID string) (map[string]string, error) {
	rows, err := db.QueryerFor(ctx, s.ro).QueryxContext(ctx, s.ro.Rebind(
		`SELECT unit_id, role FROM unit_members WHERE user_id = ?`), userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var unitID, role string
		if err := rows.Scan(&unitID, &role); err != nil {
			return nil, err
		}
		out[unitID] = role
	}
	return out, rows.Err()
}

func (s *Store) hasUnitGrantReferences(ctx context.Context, tx *sqlx.Tx, unitID string) (bool, error) {
	var exists bool
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_grants WHERE unit_id = ?
	)`), unitID); err != nil {
		return false, err
	}
	if exists {
		return true, nil
	}
	if s.ssoGrantSchemaVersion < 2 {
		return false, nil
	}
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_rule_targets WHERE unit_id = ?
	)`), unitID); err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Store) HasOrgManagedReferences(ctx context.Context, orgID string) (bool, error) {
	var exists bool
	err := db.QueryerFor(ctx, s.ro).QueryRowxContext(ctx, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_grants g
		LEFT JOIN org_units u ON u.id = g.unit_id
		WHERE g.org_id = ? OR u.org_id = ?
	)`), orgID, orgID).Scan(&exists)
	if err != nil || exists {
		return exists, err
	}
	if s.ssoGrantSchemaVersion < 2 {
		return false, nil
	}
	err = db.QueryerFor(ctx, s.ro).QueryRowxContext(ctx, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_rule_targets t
		LEFT JOIN org_units u ON u.id = t.unit_id
		WHERE t.org_id = ? OR u.org_id = ?
	)`), orgID, orgID).Scan(&exists)
	return exists, err
}

func (s *Store) orgHasManagedReferencesTx(ctx context.Context, tx *sqlx.Tx, orgID string) (bool, error) {
	var exists bool
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_grants g
		LEFT JOIN org_units u ON u.id = g.unit_id
		WHERE g.org_id = ? OR u.org_id = ?
	)`), orgID, orgID); err != nil {
		return false, err
	}
	if exists {
		return true, nil
	}
	if s.ssoGrantSchemaVersion < 2 {
		return false, nil
	}
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM sso_unit_rule_targets t
		LEFT JOIN org_units u ON u.id = t.unit_id
		WHERE t.org_id = ? OR u.org_id = ?
	)`), orgID, orgID); err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Store) resolveManagedPath(
	ctx context.Context, requestedPath, workspaceOrgID string, hasWorkspaceOrg bool,
) (string, managedPlacement, map[string]unitNode, error) {
	ids := AncestorIDs(requestedPath)
	if len(ids) == 0 {
		return requestedPath, managedPlacement{}, map[string]unitNode{}, nil
	}
	destinationID := ids[len(ids)-1]
	units, err := s.loadUnitTreeNodes(ctx, []string{destinationID})
	if err != nil {
		return "", managedPlacement{}, nil, err
	}
	destination, ok := units[destinationID]
	if !ok {
		return requestedPath, managedPlacement{}, units, nil
	}
	trustedPath := destination.Path
	if trustedPath == "" {
		trustedPath = requestedPath
	}
	orgID := destination.OrgID
	if hasWorkspaceOrg {
		orgID = workspaceOrgID
	}
	placement := managedPlacement{
		provided: true, workspaceOrgID: orgID, unitID: destination.ID, unitPath: destination.Path,
	}
	return trustedPath, placement, units, nil
}

func (s *Store) manualRolesAtPath(ctx context.Context, userID, path string) ([]string, error) {
	ids := AncestorIDs(path)
	if len(ids) == 0 || userID == "" {
		return nil, nil
	}
	query, args, err := sqlx.In(
		`SELECT role FROM unit_members WHERE user_id = ? AND unit_id IN (?)`, userID, ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryerFor(ctx, s.ro).QueryxContext(ctx, s.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}

// managedRead carries the trusted placement and authority state shared by the
// ancestor reads, so each one filters managed candidates the same way.
type managedRead struct {
	path      string
	authOn    bool
	tenancy   bool
	now       time.Time
	placement managedPlacement
	units     map[string]unitNode
}

func (s *Store) beginManagedRead(ctx context.Context, path, workspaceOrgID string, hasWorkspaceOrg bool) (managedRead, error) {
	authEnabled, tenancyEnabled, now := s.authorityState()
	read := managedRead{path: path, authOn: authEnabled, tenancy: tenancyEnabled, now: now}
	if !authEnabled {
		return read, nil
	}
	var err error
	read.path, read.placement, read.units, err = s.resolveManagedPath(ctx, path, workspaceOrgID, hasWorkspaceOrg)
	return read, err
}

// managed reports whether managed grants can contribute to this read.
func (r managedRead) managed() bool { return r.authOn && r.placement.provided }

func (r managedRead) eligible(ctx context.Context, s *Store, candidates []managedGrantCandidate) []managedGrantCandidate {
	return s.filterEligibleManagedCandidates(ctx, candidates, r.now, r.tenancy, r.placement, r.units)
}

func (s *Store) ancestorRoles(
	ctx context.Context, userID, path, workspaceOrgID string, hasWorkspaceOrg bool,
) ([]string, error) {
	if userID == "" {
		return nil, nil
	}
	read, err := s.beginManagedRead(ctx, path, workspaceOrgID, hasWorkspaceOrg)
	if err != nil {
		return nil, err
	}
	out, err := s.manualRolesAtPath(ctx, userID, read.path)
	if err != nil {
		return nil, err
	}
	ids := AncestorIDs(read.path)
	if !read.managed() || len(ids) == 0 {
		return out, nil
	}
	candidates, err := s.queryManagedCandidates(ctx, `g.user_id = ? AND g.unit_id IN (?)`, userID, ids)
	if err != nil {
		return nil, err
	}
	for _, candidate := range read.eligible(ctx, s, candidates) {
		out = append(out, candidate.Role)
	}
	return out, nil
}

func (s *Store) ancestorRolesForPlacement(ctx context.Context, userID, path, workspaceOrgID string) ([]string, error) {
	return s.ancestorRoles(ctx, userID, path, workspaceOrgID, true)
}

func (s *Store) manualMemberIDs(ctx context.Context, ids []string) ([]string, map[string]bool, error) {
	out := []string{}
	seen := map[string]bool{}
	if len(ids) == 0 {
		return out, seen, nil
	}
	query, args, err := sqlx.In(`SELECT DISTINCT user_id FROM unit_members WHERE unit_id IN (?)`, ids)
	if err != nil {
		return nil, nil, err
	}
	rows, err := db.QueryerFor(ctx, s.ro).QueryxContext(ctx, s.ro.Rebind(query), args...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, nil, err
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, seen, rows.Err()
}

func (s *Store) ancestorMemberIDs(
	ctx context.Context, path, workspaceOrgID string, hasWorkspaceOrg bool,
) ([]string, error) {
	read, err := s.beginManagedRead(ctx, path, workspaceOrgID, hasWorkspaceOrg)
	if err != nil {
		return nil, err
	}
	ids := AncestorIDs(read.path)
	out, seen, err := s.manualMemberIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if !read.managed() || len(ids) == 0 {
		return out, nil
	}
	candidates, err := s.queryManagedCandidates(ctx, `g.unit_id IN (?)`, ids)
	if err != nil {
		return nil, err
	}
	for _, candidate := range read.eligible(ctx, s, candidates) {
		if !seen[candidate.UserID] {
			seen[candidate.UserID] = true
			out = append(out, candidate.UserID)
		}
	}
	return out, nil
}

func (s *Store) ancestorMemberIDsForPlacement(ctx context.Context, path, workspaceOrgID string) ([]string, error) {
	return s.ancestorMemberIDs(ctx, path, workspaceOrgID, true)
}

// ListManagedGrants returns the raw managed grant rows for a link, for
// scoped fixture readback and later order 04 reconciliation.
func (s *Store) ListManagedGrants(ctx context.Context, linkID string) ([]UnitGrant, error) {
	var grants []UnitGrant
	err := s.ro.SelectContext(ctx, &grants, s.ro.Rebind(`SELECT binding_id, link_id, rule_id,
		user_id, org_id, scope_kind, unit_id, role, binding_revision, link_generation
		FROM sso_unit_grants WHERE link_id = ? ORDER BY binding_id, link_id, rule_id`), linkID)
	return grants, err
}
