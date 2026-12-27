package orgunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/org"
)

const currentSSOUnitGrantSchemaVersion = 2

func nullableTimeValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return utc
}

func validateGrantScope(scopeKind, orgID string) error {
	switch GrantScope(scopeKind) {
	case GrantScopeInstance:
		if orgID != "" {
			return errors.New("instance unit grant must not carry an organization")
		}
	case GrantScopeOrganization:
		if strings.TrimSpace(orgID) == "" {
			return errors.New("organization unit grant requires an organization")
		}
	default:
		return fmt.Errorf("invalid unit grant scope %q", scopeKind)
	}
	return nil
}

func managedOrganizationBindingMatches(candidate managedGrantCandidate, unitOrg string, tenancyEnabled bool) bool {
	return tenancyEnabled &&
		candidate.BindingScopeKind == string(GrantScopeOrganization) &&
		candidate.ScopeKind == string(GrantScopeOrganization) &&
		candidate.BindingOrgID != "" &&
		candidate.OrgID == candidate.BindingOrgID &&
		candidate.UserOrgID == candidate.BindingOrgID &&
		unitOrg == candidate.BindingOrgID &&
		candidate.OrgStatus.Valid &&
		org.NormalizeStatus(candidate.OrgStatus.String) == org.StatusActive
}

func managedInstanceBindingMatches(candidate managedGrantCandidate, unitOrg string, tenancyEnabled bool) bool {
	return !tenancyEnabled &&
		candidate.BindingScopeKind == string(GrantScopeInstance) &&
		candidate.ScopeKind == string(GrantScopeInstance) &&
		candidate.BindingOrgID == "" &&
		candidate.OrgID == "" &&
		unitOrg == ""
}

func validManagedDestination(expectedOrg, targetUnitID string, placement managedPlacement, units map[string]unitNode) bool {
	if !placement.provided || placement.unitID == "" || placement.unitPath == "" || targetUnitID == "" {
		return false
	}
	destination, ok := units[placement.unitID]
	if !ok || destination.OrgID != expectedOrg || placement.workspaceOrgID != expectedOrg {
		return false
	}
	if destination.Path != placement.unitPath {
		return false
	}
	if !validUnitTree(destination, units, true) {
		return false
	}
	return ancestorSetContains(destination.Path, targetUnitID)
}

func validateUnitGrantWrite(ctx context.Context, tx *sqlx.Tx, grant *UnitGrant) error {
	if err := validateUnitGrantFields(grant); err != nil {
		return err
	}
	if err := validateGrantScope(grant.ScopeKind, grant.OrgID); err != nil {
		return err
	}
	if err := checkTenantDeletionFenceInTransaction(ctx, tx, grant.OrgID); err != nil {
		return err
	}
	if err := validateGrantBinding(ctx, tx, grant); err != nil {
		return err
	}
	if err := validateGrantLinkAndUser(ctx, tx, grant); err != nil {
		return err
	}
	return validateGrantTarget(ctx, tx, grant)
}

func validateUnitGrantFields(grant *UnitGrant) error {
	if grant == nil || strings.TrimSpace(grant.BindingID) == "" || strings.TrimSpace(grant.LinkID) == "" ||
		strings.TrimSpace(grant.RuleID) == "" || strings.TrimSpace(grant.UserID) == "" || strings.TrimSpace(grant.UnitID) == "" {
		return errors.New("unit grant requires binding, link, rule, user and unit ids")
	}
	if authz.NormalizeWorkspaceRole(grant.Role) == authz.WorkspaceRoleNone || grant.Role == string(authz.WorkspaceRoleOwner) {
		return fmt.Errorf("invalid managed unit role %q", grant.Role)
	}
	return nil
}

func validateGrantBinding(ctx context.Context, tx *sqlx.Tx, grant *UnitGrant) error {
	var bindingOK bool
	if err := tx.GetContext(ctx, &bindingOK, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_bindings WHERE id = ? AND scope_kind = ? AND org_id = ?
		AND revision = ? AND enabled = TRUE AND suspended = FALSE
	)`), grant.BindingID, grant.ScopeKind, grant.OrgID, grant.BindingRevision); err != nil {
		return err
	}
	if !bindingOK {
		return fmt.Errorf("unit grant binding %q is missing or out of scope", grant.BindingID)
	}
	return nil
}

func validateGrantLinkAndUser(ctx context.Context, tx *sqlx.Tx, grant *UnitGrant) error {
	var linkOK bool
	if err := tx.GetContext(ctx, &linkOK, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_links WHERE id = ? AND binding_id = ? AND user_id = ?
	)`), grant.LinkID, grant.BindingID, grant.UserID); err != nil {
		return err
	}
	if !linkOK {
		return fmt.Errorf("unit grant link %q does not match binding and account", grant.LinkID)
	}
	var userOK bool
	if err := tx.GetContext(ctx, &userOK, tx.Rebind(`SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)`), grant.UserID); err != nil {
		return err
	}
	if !userOK {
		return fmt.Errorf("unit grant account %q does not exist", grant.UserID)
	}
	return nil
}

func validateGrantTarget(ctx context.Context, tx *sqlx.Tx, grant *UnitGrant) error {
	unit, err := loadUnitNode(ctx, tx, tx.Rebind, grant.UnitID)
	if err != nil {
		return err
	}
	if unit == nil {
		return fmt.Errorf("unit grant target %q does not exist", grant.UnitID)
	}
	units, err := loadUnitNodes(ctx, tx, tx.Rebind, AncestorIDs(unit.Path))
	if err != nil {
		return err
	}
	if !validUnitTree(*unit, units, false) {
		return fmt.Errorf("unit grant target %q is not a valid standard unit", grant.UnitID)
	}
	if grant.ScopeKind == string(GrantScopeInstance) && unit.OrgID != "" {
		return fmt.Errorf("instance unit grant target %q belongs to an organization", grant.UnitID)
	}
	if grant.ScopeKind == string(GrantScopeOrganization) && unit.OrgID != grant.OrgID {
		return fmt.Errorf("unit grant target %q belongs to another organization", grant.UnitID)
	}
	return nil
}

// Distinct from the auth schema advisory lock so the two migrations can never
// interleave while both are being applied to the same PostgreSQL database.
const ssoUnitGrantSchemaLockKey int64 = 0x4b616e6465765355

type unitGrantSchemaQuerier interface {
	db.ContextSchemaQuerier
	GetContext(context.Context, any, string, ...any) error
}

func (s *Store) initGrantSchema() error {
	ctx := context.Background()
	version, exists, err := readExistingUnitGrantSchemaVersion(ctx, s.db)
	if err != nil {
		return err
	}
	if exists {
		if err := validateUnitGrantSchemaVersion(ctx, s.db, version); err != nil {
			return err
		}
		s.ssoGrantSchemaVersion = version
		return nil
	}
	if err := rejectPartialUnitGrantSchema(ctx, s.db); err != nil {
		return err
	}
	if err := s.prepareUnitGrantSchema(ctx, 1); err != nil {
		return err
	}
	s.ssoGrantSchemaVersion = 1
	return nil
}

func readExistingUnitGrantSchemaVersion(ctx context.Context, conn *sqlx.DB) (int, bool, error) {
	exists, err := db.TableExists(conn, "sso_unit_grant_schema_version")
	if err != nil {
		return 0, false, fmt.Errorf("check SSO unit grant schema version table: %w", err)
	}
	if !exists {
		return 0, false, nil
	}
	version, err := readUnitGrantSchemaVersion(ctx, conn)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("SSO unit grant schema marker has no id 1 row")
	}
	if err != nil {
		return 0, false, err
	}
	var markerRows int
	if err := conn.GetContext(ctx, &markerRows, `SELECT COUNT(*) FROM sso_unit_grant_schema_version`); err != nil {
		return 0, false, fmt.Errorf("read SSO unit grant schema marker: %w", err)
	}
	if markerRows != 1 {
		return 0, false, fmt.Errorf("SSO unit grant schema marker row count is %d, want one", markerRows)
	}
	if version < 1 || version > currentSSOUnitGrantSchemaVersion {
		return 0, false, fmt.Errorf("unsupported SSO unit grant schema version %d", version)
	}
	return version, true, nil
}

func rejectPartialUnitGrantSchema(ctx context.Context, conn db.ContextSchemaQuerier) error {
	for _, table := range []string{"sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations", "sso_unit_rule_targets"} {
		exists, err := db.TableExistsContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("check partial SSO unit grant table %s: %w", table, err)
		}
		if exists {
			return fmt.Errorf("SSO unit grant schema marker is missing while table %s exists", table)
		}
	}
	return nil
}

func (s *Store) prepareLatestUnitGrantSchema() error {
	return s.prepareUnitGrantSchema(context.Background(), currentSSOUnitGrantSchemaVersion)
}

func (s *Store) prepareUnitGrantSchema(ctx context.Context, targetVersion int) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin SSO unit grant schema preparation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := PrepareUnitGrantSchemaInTransaction(ctx, tx, targetVersion); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit SSO unit grant schema preparation: %w", err)
	}
	s.ssoGrantSchemaVersion = targetVersion
	return nil
}

// PrepareUnitGrantSchemaInTransaction applies the exact unit grant expansion
// to the requested version inside the caller's transaction.
func PrepareUnitGrantSchemaInTransaction(ctx context.Context, tx *sqlx.Tx, targetVersion int) error {
	if targetVersion < 1 || targetVersion > currentSSOUnitGrantSchemaVersion {
		return fmt.Errorf("unsupported SSO unit grant schema version %d", targetVersion)
	}
	if err := PrepareUnitBaseSchemaInTransaction(ctx, tx); err != nil {
		return err
	}
	if err := LockUnitGrantSchemaPreparationInTransaction(ctx, tx); err != nil {
		return err
	}
	versionTableExists, err := db.TableExists(tx, "sso_unit_grant_schema_version")
	if err != nil {
		return fmt.Errorf("check SSO unit grant schema version table: %w", err)
	}
	markerCreated := !versionTableExists
	if markerCreated {
		if err := rejectPartialUnitGrantSchema(ctx, tx); err != nil {
			return err
		}
		if err := createUnitGrantVersionTable(ctx, tx); err != nil {
			return err
		}
	}
	version, err := readUnitGrantSchemaVersion(ctx, tx)
	if err != nil {
		return err
	}
	if version > targetVersion {
		return fmt.Errorf("unsupported SSO unit grant schema version %d", version)
	}
	if version == targetVersion {
		return validateUnitGrantSchemaVersion(ctx, tx, version)
	}
	return expandUnitGrantSchema(ctx, tx, version, targetVersion, markerCreated)
}

func expandUnitGrantSchema(ctx context.Context, tx *sqlx.Tx, version, targetVersion int, markerCreated bool) error {
	if version == 0 {
		if !markerCreated {
			return fmt.Errorf("persisted SSO unit grant schema version 0 is invalid")
		}
		if err := applyUnitGrantSchemaV1(ctx, tx); err != nil {
			return err
		}
		version = 1
	}
	if targetVersion >= 2 && version < 2 {
		if err := applyUnitGrantSchemaV2(ctx, tx); err != nil {
			return err
		}
		version = 2
	}
	if version != targetVersion {
		return fmt.Errorf("unsupported SSO unit grant schema version %d", version)
	}
	if err := writeUnitGrantSchemaVersion(ctx, tx, targetVersion); err != nil {
		return err
	}
	if err := validateUnitGrantSchemaVersion(ctx, tx, targetVersion); err != nil {
		return err
	}
	return nil
}

// LockUnitGrantSchemaPreparationInTransaction takes the grant lock after the
// auth SSO preparation lock and before maintenance locks affected tables.
func LockUnitGrantSchemaPreparationInTransaction(ctx context.Context, tx *sqlx.Tx) error {
	if !dialect.IsPostgres(tx.DriverName()) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`SELECT pg_advisory_xact_lock(?)`), ssoUnitGrantSchemaLockKey); err != nil {
		return fmt.Errorf("lock SSO unit grant schema preparation: %w", err)
	}
	return nil
}

// ValidateUnitGrantSchemaInTransaction verifies one exact persisted grant
// schema version without applying or recording a migration.
func ValidateUnitGrantSchemaInTransaction(ctx context.Context, conn interface {
	db.ContextSchemaQuerier
	GetContext(context.Context, any, string, ...any) error
}, version int) error {
	return validateUnitGrantSchemaVersion(ctx, conn, version)
}

func createUnitGrantVersionTable(ctx context.Context, tx *sqlx.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS sso_unit_grant_schema_version (
		id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("create SSO unit grant schema version table: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sso_unit_grant_schema_version (id, version)
		VALUES (1, 0) ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("initialize SSO unit grant schema version: %w", err)
	}
	return nil
}

func readUnitGrantSchemaVersion(ctx context.Context, conn unitGrantSchemaQuerier) (int, error) {
	var version int
	if err := conn.GetContext(ctx, &version, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`); err != nil {
		return 0, fmt.Errorf("read SSO unit grant schema version: %w", err)
	}
	return version, nil
}

func writeUnitGrantSchemaVersion(ctx context.Context, tx *sqlx.Tx, version int) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE sso_unit_grant_schema_version SET version = ? WHERE id = 1`), version)
	if err != nil {
		return fmt.Errorf("record SSO unit grant schema version: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		return fmt.Errorf("record SSO unit grant schema version: affected %d rows", affected)
	}
	return nil
}

func applyUnitGrantSchemaV1(ctx context.Context, tx *sqlx.Tx) error {
	timestampType := "DATETIME"
	if dialect.IsPostgres(tx.DriverName()) {
		timestampType = "TIMESTAMPTZ"
	}
	for _, statement := range unitGrantSchemaV1Statements(timestampType) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply SSO unit grant schema version 1: %w", err)
		}
	}
	return nil
}

func applyUnitGrantSchemaV2(ctx context.Context, tx *sqlx.Tx) error {
	columns, err := db.TableColumns(tx, "sso_unit_link_authority")
	if err != nil {
		return fmt.Errorf("read SSO unit link authority columns: %w", err)
	}
	if !columns["mapped_org_admin"] {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE sso_unit_link_authority
			ADD COLUMN mapped_org_admin BOOLEAN NOT NULL DEFAULT FALSE`); err != nil {
			return fmt.Errorf("add SSO unit link authority mapped_org_admin: %w", err)
		}
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS sso_unit_rule_targets (
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			rule_id TEXT NOT NULL,
			org_id TEXT NOT NULL,
			scope_kind TEXT NOT NULL CHECK (scope_kind IN ('instance', 'organization')),
			unit_id TEXT NOT NULL REFERENCES org_units(id) ON DELETE RESTRICT,
			binding_revision BIGINT NOT NULL,
			PRIMARY KEY (binding_id, rule_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sso_unit_rule_targets_unit ON sso_unit_rule_targets(unit_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sso_unit_rule_targets_org ON sso_unit_rule_targets(org_id)`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply SSO unit grant schema version 2: %w", err)
		}
	}
	return nil
}

func unitGrantSchemaV1Statements(timestampType string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS sso_unit_grants (
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			link_id TEXT NOT NULL REFERENCES auth_sso_links(id) ON DELETE CASCADE,
			rule_id TEXT NOT NULL,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			org_id TEXT NOT NULL,
			scope_kind TEXT NOT NULL CHECK (scope_kind IN ('instance', 'organization')),
			unit_id TEXT NOT NULL REFERENCES org_units(id) ON DELETE RESTRICT,
			role TEXT NOT NULL CHECK (role IN ('viewer', 'collaborator', 'maintainer')),
			binding_revision BIGINT NOT NULL,
			link_generation BIGINT NOT NULL,
			PRIMARY KEY (binding_id, link_id, rule_id)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS sso_unit_link_authority (
			link_id TEXT NOT NULL PRIMARY KEY REFERENCES auth_sso_links(id) ON DELETE CASCADE,
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			binding_revision BIGINT NOT NULL,
			verified_at %s NOT NULL,
			valid_until %s,
			link_generation BIGINT NOT NULL,
			user_generation BIGINT NOT NULL
		)`, timestampType, timestampType),
		`CREATE TABLE IF NOT EXISTS sso_unit_user_grant_generations (
			user_id TEXT NOT NULL PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			generation BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sso_unit_grants_user ON sso_unit_grants(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sso_unit_grants_unit ON sso_unit_grants(unit_id)`,
	}
}

type unitGrantColumnExpectation struct {
	Name            string
	Type            string
	Nullable        bool
	PrimaryKeyOrder int
	Default         string
}

type unitGrantTableExpectation struct {
	Columns []unitGrantColumnExpectation
	Foreign []db.ForeignKeySchema
	Indexes map[string]string
}

var unitGrantSchemaExpectations = map[string]unitGrantTableExpectation{
	"sso_unit_grant_schema_version": {
		Columns: []unitGrantColumnExpectation{
			{Name: "id", Type: "integer", PrimaryKeyOrder: 1},
			{Name: "version", Type: "integer"},
		},
	},
	"sso_unit_grants": {
		Columns: []unitGrantColumnExpectation{
			{Name: "binding_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "link_id", Type: "text", PrimaryKeyOrder: 2},
			{Name: "rule_id", Type: "text", PrimaryKeyOrder: 3},
			{Name: "user_id", Type: "text"},
			{Name: "org_id", Type: "text"},
			{Name: "scope_kind", Type: "text"},
			{Name: "unit_id", Type: "text"},
			{Name: "role", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
			{Name: "link_generation", Type: "bigint"},
		},
		Foreign: []db.ForeignKeySchema{
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"link_id"}, ReferencedTable: "auth_sso_links", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"user_id"}, ReferencedTable: "users", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"unit_id"}, ReferencedTable: "org_units", ReferencedColumns: []string{"id"}, OnDelete: "RESTRICT"},
		},
		Indexes: map[string]string{
			"idx_sso_unit_grants_user": "user_id",
			"idx_sso_unit_grants_unit": "unit_id",
		},
	},
	"sso_unit_link_authority": {
		Columns: []unitGrantColumnExpectation{
			{Name: "link_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "binding_id", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
			{Name: "verified_at", Type: "timestamp"},
			{Name: "valid_until", Type: "timestamp", Nullable: true},
			{Name: "link_generation", Type: "bigint"},
			{Name: "user_generation", Type: "bigint"},
			{Name: "mapped_org_admin", Type: "boolean", Default: "false"},
		},
		Foreign: []db.ForeignKeySchema{
			{Columns: []string{"link_id"}, ReferencedTable: "auth_sso_links", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
		},
	},
	"sso_unit_user_grant_generations": {
		Columns: []unitGrantColumnExpectation{
			{Name: "user_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "generation", Type: "bigint"},
		},
		Foreign: []db.ForeignKeySchema{
			{Columns: []string{"user_id"}, ReferencedTable: "users", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
		},
	},
	"sso_unit_rule_targets": {
		Columns: []unitGrantColumnExpectation{
			{Name: "binding_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "rule_id", Type: "text", PrimaryKeyOrder: 2},
			{Name: "org_id", Type: "text"},
			{Name: "scope_kind", Type: "text"},
			{Name: "unit_id", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
		},
		Foreign: []db.ForeignKeySchema{
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"unit_id"}, ReferencedTable: "org_units", ReferencedColumns: []string{"id"}, OnDelete: "RESTRICT"},
		},
		Indexes: map[string]string{
			"idx_sso_unit_rule_targets_unit": "unit_id",
			"idx_sso_unit_rule_targets_org":  "org_id",
		},
	},
}

func validateUnitGrantSchemaVersion(ctx context.Context, conn unitGrantSchemaQuerier, version int) error {
	if version < 1 || version > currentSSOUnitGrantSchemaVersion {
		return fmt.Errorf("unsupported SSO unit grant schema version %d", version)
	}
	expectations := make(map[string]unitGrantTableExpectation, len(unitGrantSchemaExpectations))
	for name, expectation := range unitGrantSchemaExpectations {
		expectations[name] = expectation
	}
	if version == 1 {
		delete(expectations, "sso_unit_rule_targets")
		linkAuthority := expectations["sso_unit_link_authority"]
		linkAuthority.Columns = append([]unitGrantColumnExpectation(nil), linkAuthority.Columns[:len(linkAuthority.Columns)-1]...)
		expectations["sso_unit_link_authority"] = linkAuthority
	}
	names := make([]string, 0, len(expectations))
	for name := range expectations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, table := range names {
		expected := expectations[table]
		if err := validateUnitGrantTable(ctx, conn, table, expected); err != nil {
			return err
		}
	}
	if version == 1 {
		exists, err := db.TableExists(conn, "sso_unit_rule_targets")
		if err != nil {
			return fmt.Errorf("check SSO unit rule target table: %w", err)
		}
		if exists {
			return fmt.Errorf("SSO unit grant schema version 1 has later table sso_unit_rule_targets")
		}
	}
	return nil
}

func validateUnitGrantTable(ctx context.Context, conn unitGrantSchemaQuerier, table string, expected unitGrantTableExpectation) error {
	columns, err := db.TableSchemaContext(ctx, conn, table)
	if err != nil {
		return fmt.Errorf("read SSO unit grant table %s: %w", table, err)
	}
	if len(columns) != len(expected.Columns) {
		return fmt.Errorf("SSO unit grant table %s has %d columns, want %d", table, len(columns), len(expected.Columns))
	}
	for index, want := range expected.Columns {
		got := columns[index]
		if got.Name != want.Name || normalizeUnitGrantType(got.Type) != want.Type ||
			got.Nullable != want.Nullable || got.PrimaryKeyOrder != want.PrimaryKeyOrder ||
			strings.ToLower(strings.TrimSpace(got.Default)) != want.Default {
			return fmt.Errorf("SSO unit grant table %s column %s has incompatible definition: %+v", table, want.Name, got)
		}
	}
	foreignKeys, err := db.ForeignKeysContext(ctx, conn, table)
	if err != nil {
		return fmt.Errorf("read SSO unit grant foreign keys %s: %w", table, err)
	}
	if err := validateUnitGrantForeignKeys(table, foreignKeys, expected.Foreign); err != nil {
		return err
	}
	if err := validateUnitGrantChecks(ctx, conn, table, unitGrantChecks[table]); err != nil {
		return err
	}
	for index, column := range expected.Indexes {
		definition, err := db.IndexDefinitionContext(ctx, conn, index)
		if err != nil {
			return fmt.Errorf("validate SSO unit grant index %s: %w", index, err)
		}
		if !unitGrantIndexMatches(definition, table, column) {
			return fmt.Errorf("SSO unit grant index %s has incompatible definition", index)
		}
	}
	return nil
}

func validateUnitGrantForeignKeys(table string, got []db.ForeignKeySchema, want []db.ForeignKeySchema) error {
	key := func(key db.ForeignKeySchema) string {
		return strings.Join(key.Columns, ",") + "->" + key.ReferencedTable + "(" +
			strings.Join(key.ReferencedColumns, ",") + "):" + strings.ToUpper(key.OnDelete)
	}
	gotSet := make(map[string]bool, len(got))
	for _, keyValue := range got {
		gotSet[key(keyValue)] = true
	}
	wantSet := make(map[string]bool, len(want))
	for _, keyValue := range want {
		wantSet[key(keyValue)] = true
		if !gotSet[key(keyValue)] {
			return fmt.Errorf("SSO unit grant table %s is missing foreign key %s", table, key(keyValue))
		}
	}
	for keyValue := range gotSet {
		if !wantSet[keyValue] {
			return fmt.Errorf("SSO unit grant table %s has unexpected foreign key %s", table, keyValue)
		}
	}
	return nil
}

func normalizeUnitGrantType(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch {
	case strings.Contains(normalized, "timestamp") || normalized == "datetime" || normalized == "timestamptz":
		return "timestamp"
	case normalized == "bigint" || normalized == "int8":
		return "bigint"
	case normalized == "integer" || normalized == "int" || normalized == "int4":
		return "integer"
	case normalized == "text" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "character varying"):
		return "text"
	case normalized == "boolean" || normalized == "bool":
		return "boolean"
	default:
		return normalized
	}
}

const unitGrantIndexIdentifierPattern = `(?:"(?:[^"]|"")*"|` + "`(?:[^`]|``)*`" + `|\[[^\]]*\]|[A-Za-z_][A-Za-z0-9_$]*)`

var unitGrantIndexDefinitionPattern = regexp.MustCompile(
	`(?is)^\s*CREATE\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?` +
		unitGrantIndexIdentifierPattern + `\s+ON\s+(?:` +
		unitGrantIndexIdentifierPattern + `\s*\.\s*)?(?P<table>` +
		unitGrantIndexIdentifierPattern + `)(?:\s+USING\s+(?P<using>` +
		unitGrantIndexIdentifierPattern + `))?\s*\(\s*(?P<column>` +
		unitGrantIndexIdentifierPattern + `)\s*\)\s*;?\s*$`,
)

func unitGrantIndexMatches(definition, table, column string) bool {
	match := unitGrantIndexDefinitionPattern.FindStringSubmatch(definition)
	if match == nil {
		return false
	}
	using := match[unitGrantIndexDefinitionPattern.SubexpIndex("using")]
	if using != "" && !unitGrantIndexIdentifierEqual(using, "btree") {
		return false
	}
	return unitGrantIndexIdentifierEqual(match[unitGrantIndexDefinitionPattern.SubexpIndex("table")], table) &&
		unitGrantIndexIdentifierEqual(match[unitGrantIndexDefinitionPattern.SubexpIndex("column")], column)
}

func unitGrantIndexIdentifierEqual(raw, want string) bool {
	switch {
	case len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"':
		return strings.ReplaceAll(raw[1:len(raw)-1], `""`, `"`) == want
	case len(raw) >= 2 && raw[0] == '`' && raw[len(raw)-1] == '`':
		return strings.ReplaceAll(raw[1:len(raw)-1], "``", "`") == want
	case len(raw) >= 2 && raw[0] == '[' && raw[len(raw)-1] == ']':
		return raw[1:len(raw)-1] == want
	default:
		return strings.EqualFold(raw, want)
	}
}
