package orgunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

// ManagedBindingApproval identifies the live binding fields needed to confirm
// that persisted managed grants still match the current approved host state.
type ManagedBindingApproval struct {
	BindingID       string
	PluginID        string
	ClientSecretRef string
	PackageDigest   string
	ConfigSHA256    string
	ApprovedDigest  string
	SlotRevision    string
	BindingRevision int64
}

type ManagedBindingApprovalChecker func(context.Context, ManagedBindingApproval) bool

// Store persists the unit tree and its memberships.
type Store struct {
	db *sqlx.DB
	ro *sqlx.DB

	ssoGrantSchemaVersion int
	authSSOSchemaVersion  int
	ssoModeActive         bool

	mu              sync.RWMutex
	authEnabled     bool
	tenancyEnabled  bool
	now             func() time.Time
	bindingApproval ManagedBindingApprovalChecker
}

// SetBindingApprovalChecker installs the live binding approval decision used
// by managed grant and reader projections.
func (s *Store) SetBindingApprovalChecker(check ManagedBindingApprovalChecker) {
	s.mu.Lock()
	s.bindingApproval = check
	s.mu.Unlock()
}

func (s *Store) SetAuthEnabled(enabled bool) {
	s.mu.Lock()
	s.authEnabled = enabled
	s.mu.Unlock()
}

func (s *Store) SetTenancyEnabled(enabled bool) {
	s.mu.Lock()
	s.tenancyEnabled = enabled
	s.mu.Unlock()
}

func (s *Store) SetNow(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	s.mu.Lock()
	s.now = now
	s.mu.Unlock()
}

func (s *Store) authorityState() (authEnabled, tenancyEnabled bool, now time.Time) {
	s.mu.RLock()
	authEnabled, tenancyEnabled = s.authEnabled, s.tenancyEnabled
	clock := s.now
	s.mu.RUnlock()
	if clock == nil {
		clock = time.Now
	}
	return authEnabled, tenancyEnabled, clock().UTC()
}

// NewStore builds the store and creates its schema.
func NewStore(pool *db.Pool) (*Store, error) {
	s := &Store{db: pool.Writer(), ro: pool.Reader(), now: time.Now}
	if err := s.readAuthSSOSchemaVersion(); err != nil {
		return nil, err
	}
	if s.authSSOSchemaVersion >= 2 {
		grantMarkerExists, err := db.TableExists(s.db, "sso_unit_grant_schema_version")
		if err != nil {
			return nil, fmt.Errorf("check SSO unit grant schema before ordinary startup: %w", err)
		}
		if !grantMarkerExists {
			return nil, fmt.Errorf("unsupported SSO schema pair auth=%d grants=absent; stop all hosts and inspect with kandev maintenance auth prepare-sso --home-dir <path>", s.authSSOSchemaVersion)
		}
	}
	if err := s.initSchema(); err != nil {
		return nil, err
	}
	if err := s.initGrantSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

// NewStoreWithLatestSSOGrantSchema is for migration fixtures and isolated SSO
// tests. Running services must use NewStore so ordinary startup cannot advance
// a persisted grant schema.
func NewStoreWithLatestSSOGrantSchema(pool *db.Pool) (*Store, error) {
	s := &Store{db: pool.Writer(), ro: pool.Reader(), now: time.Now}
	if err := s.readAuthSSOSchemaVersion(); err != nil {
		return nil, err
	}
	if err := s.initSchema(); err != nil {
		return nil, err
	}
	if err := s.initGrantSchema(); err != nil {
		return nil, err
	}
	if err := s.prepareLatestUnitGrantSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

// SSOGrantSchemaVersion reports the validated unit grant schema version.
func (s *Store) SSOGrantSchemaVersion() int { return s.ssoGrantSchemaVersion }

// SetAuthSSOSchemaVersion supplies the pair validated by backend startup.
func (s *Store) SetAuthSSOSchemaVersion(version int) {
	s.mu.Lock()
	s.authSSOSchemaVersion = version
	s.mu.Unlock()
}

// SetValidatedSSOMode records the startup-validated durable mode.
func (s *Store) SetValidatedSSOMode(active bool) {
	s.mu.Lock()
	s.ssoModeActive = active
	s.mu.Unlock()
}

func (s *Store) readAuthSSOSchemaVersion() error {
	exists, err := db.TableExists(s.db, "auth_sso_schema_version")
	if err != nil {
		return fmt.Errorf("check auth SSO schema version: %w", err)
	}
	if !exists {
		return nil
	}
	var version int
	if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
		return fmt.Errorf("read auth SSO schema version: %w", err)
	}
	var mode string
	if err := s.db.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return fmt.Errorf("read auth SSO mode: %w", err)
	}
	s.authSSOSchemaVersion = version
	s.ssoModeActive = mode == "active"
	return nil
}

func (s *Store) managedSSOReady(ctx context.Context) (bool, error) {
	s.mu.RLock()
	authVersion := s.authSSOSchemaVersion
	grantVersion := s.ssoGrantSchemaVersion
	authEnabled := s.authEnabled
	modeActive := s.ssoModeActive
	s.mu.RUnlock()
	return authEnabled && authVersion == 3 && grantVersion == 2 && modeActive, nil
}

func (s *Store) initSchema() error {
	ctx := context.Background()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin organization unit schema setup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := PrepareUnitBaseSchemaInTransaction(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit organization unit schema setup: %w", err)
	}
	return nil
}

// PrepareUnitBaseSchemaInTransaction completes the replay-safe base unit
// schema prefix in the caller's transaction without replacing existing rows.
func PrepareUnitBaseSchemaInTransaction(ctx context.Context, tx *sqlx.Tx) error {
	timestamp := "DATETIME"
	if dialect.IsPostgres(tx.DriverName()) {
		timestamp = "TIMESTAMPTZ"
	}
	statements := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS org_units (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			parent_id TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'standard',
			owner_user_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			path TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)`, timestamp, timestamp),
		`CREATE INDEX IF NOT EXISTS idx_org_units_org_parent ON org_units(org_id, parent_id)`,
		// Ancestor lookups are prefix matches on this column, so it carries
		// the only index that the reach query depends on.
		`CREATE INDEX IF NOT EXISTS idx_org_units_path ON org_units(path)`,
		// One root per organization, and one personal unit per user, enforced
		// by the database rather than by a check the caller might skip.
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_org_units_root ON org_units(org_id) WHERE kind = 'root'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_org_units_personal ON org_units(owner_user_id) WHERE kind = 'personal'`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS unit_members (
			unit_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			added_by TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			PRIMARY KEY (unit_id, user_id)
		)`, timestamp),
		`CREATE INDEX IF NOT EXISTS idx_unit_members_user ON unit_members(user_id)`,
	}
	orgUnitsExists, err := db.TableExists(tx, "org_units")
	if err != nil {
		return fmt.Errorf("check organization unit base table: %w", err)
	}
	unitMembersExists, err := db.TableExists(tx, "unit_members")
	if err != nil {
		return fmt.Errorf("check unit membership base table: %w", err)
	}
	if unitMembersExists && !orgUnitsExists {
		return errors.New("unit membership table exists without its organization unit prerequisite")
	}
	if orgUnitsExists {
		if err := validateUnitBaseTable(ctx, tx, "org_units", []unitBaseColumn{
			{name: "id", typeName: "text", primaryKey: 1}, {name: "org_id", typeName: "text"},
			{name: "parent_id", typeName: "text", defaultVal: "''"}, {name: "kind", typeName: "text", defaultVal: "'standard'"},
			{name: "owner_user_id", typeName: "text", defaultVal: "''"}, {name: "name", typeName: "text"},
			{name: "path", typeName: "text", defaultVal: "''"}, {name: "created_at", typeName: "timestamp"},
			{name: "updated_at", typeName: "timestamp"},
		}); err != nil {
			return err
		}
	}
	if unitMembersExists {
		if err := validateUnitBaseTable(ctx, tx, "unit_members", []unitBaseColumn{
			{name: "unit_id", typeName: "text", primaryKey: 1}, {name: "user_id", typeName: "text", primaryKey: 2},
			{name: "role", typeName: "text"}, {name: "added_by", typeName: "text", defaultVal: "''"},
			{name: "created_at", typeName: "timestamp"},
		}); err != nil {
			return err
		}
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("prepare organization unit base schema: %w", err)
		}
	}
	return validateUnitBaseIndexes(ctx, tx)
}

type unitBaseColumn struct {
	name       string
	typeName   string
	primaryKey int
	defaultVal string
}

func validateUnitBaseTable(ctx context.Context, tx *sqlx.Tx, table string, expected []unitBaseColumn) error {
	actual, err := db.TableSchemaContext(ctx, tx, table)
	if err != nil {
		return fmt.Errorf("read organization unit base table %s: %w", table, err)
	}
	if len(actual) != len(expected) {
		return fmt.Errorf("organization unit base table %s has %d columns, want %d", table, len(actual), len(expected))
	}
	for index, want := range expected {
		got := actual[index]
		if got.Name != want.name || normalizeUnitGrantType(got.Type) != want.typeName ||
			(want.primaryKey > 0 && got.PrimaryKeyOrder != want.primaryKey) ||
			(want.primaryKey == 0 && got.Nullable) ||
			normalizeUnitBaseDefault(got.Default) != want.defaultVal {
			return fmt.Errorf("organization unit base table %s column %s has incompatible definition: %+v", table, want.name, got)
		}
	}
	return nil
}

func validateUnitBaseIndexes(ctx context.Context, tx *sqlx.Tx) error {
	for name, wanted := range map[string]struct {
		table, columns string
		unique         bool
		where          string
	}{
		"idx_org_units_org_parent": {table: "org_units", columns: "org_id, parent_id"},
		"idx_org_units_path":       {table: "org_units", columns: "path"},
		"uniq_org_units_root":      {table: "org_units", columns: "org_id", unique: true, where: "kind = 'root'"},
		"uniq_org_units_personal":  {table: "org_units", columns: "owner_user_id", unique: true, where: "kind = 'personal'"},
		"idx_unit_members_user":    {table: "unit_members", columns: "user_id"},
	} {
		definition, err := db.IndexDefinitionContext(ctx, tx, name)
		if err != nil {
			return fmt.Errorf("read organization unit index %s: %w", name, err)
		}
		normalized := normalizeUnitIndexSQL(definition, false)
		compact := strings.NewReplacer(" ", "", "`", "", `"`, "", "using btree", "", "usingbtree", "").Replace(normalized)
		wantedColumns := strings.NewReplacer(" ", "").Replace(wanted.columns)
		if !strings.Contains(compact, wanted.table+"("+wantedColumns+")") || strings.Contains(normalized, " include ") {
			return fmt.Errorf("organization unit index %s has incompatible definition", name)
		}
		if strings.Contains(normalized, "unique") != wanted.unique {
			return fmt.Errorf("organization unit index %s has incompatible uniqueness", name)
		}
		if wanted.where != "" {
			_, predicate, hasPredicate := strings.Cut(normalized, " where ")
			if !hasPredicate || normalizeUnitIndexSQL(predicate, true) != normalizeUnitIndexSQL(wanted.where, true) {
				return fmt.Errorf("organization unit index %s has incompatible predicate", name)
			}
		}
		if wanted.where == "" && strings.Contains(normalized, " where ") {
			return fmt.Errorf("organization unit index %s has an unexpected predicate", name)
		}
	}
	return nil
}

// Preserve literal bytes, including spaces and escaped quotes, while
// normalizing the SQL surrounding them.
func normalizeUnitIndexSQL(value string, compact bool) string {
	parts := strings.Split(value, "'")
	for i := 0; i < len(parts); i += 2 {
		part := strings.ToLower(parts[i])
		if compact {
			part = strings.NewReplacer("::text", "", "(", "", ")", "", "\"", "", "`", "").Replace(part)
			part = strings.Join(strings.Fields(part), "")
		} else {
			part = strings.Join(strings.Fields(part), " ")
		}
		parts[i] = part
	}
	return strings.Join(parts, "'")
}

func normalizeUnitBaseDefault(value string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "::text"))
}

const unitColumns = `id, org_id, parent_id, kind, owner_user_id, name, path, created_at, updated_at`

func scanUnit(row interface{ Scan(...any) error }) (*Unit, error) {
	u := &Unit{}
	if err := row.Scan(&u.ID, &u.OrgID, &u.ParentID, &u.Kind, &u.OwnerUserID,
		&u.Name, &u.Path, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, err
	}
	return u, nil
}

// Insert writes a unit, deriving its path from its parent. The caller has
// already validated the tree invariants; this is the only writer of `path`.
func (s *Store) Insert(ctx context.Context, unit *Unit) (*Unit, error) {
	if unit.ID == "" {
		unit.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	unit.CreatedAt, unit.UpdatedAt = now, now

	parentPath := ""
	if unit.ParentID != "" {
		parent, err := s.Get(ctx, unit.ParentID)
		if err != nil {
			return nil, err
		}
		parentPath = parent.Path
	}
	unit.Path = strings.TrimSuffix(parentPath, "/") + "/" + unit.ID + "/"

	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO org_units (`+unitColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		unit.ID, unit.OrgID, unit.ParentID, string(unit.Kind), unit.OwnerUserID,
		unit.Name, unit.Path, unit.CreatedAt, unit.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert unit: %w", err)
	}
	return unit, nil
}

// Get returns one unit.
func (s *Store) Get(ctx context.Context, id string) (*Unit, error) {
	row := db.QueryerFor(ctx, s.ro).QueryRowxContext(ctx, s.ro.Rebind(
		`SELECT `+unitColumns+` FROM org_units WHERE id = ?`), id)
	unit, err := scanUnit(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnitNotFound
	}
	return unit, err
}

// Root returns an organization's root unit.
func (s *Store) Root(ctx context.Context, orgID string) (*Unit, error) {
	row := s.ro.QueryRowxContext(ctx, s.ro.Rebind(
		`SELECT `+unitColumns+` FROM org_units WHERE org_id = ? AND kind = 'root'`), orgID)
	unit, err := scanUnit(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnitNotFound
	}
	return unit, err
}

// Personal returns a user's personal unit.
func (s *Store) Personal(ctx context.Context, userID string) (*Unit, error) {
	row := s.ro.QueryRowxContext(ctx, s.ro.Rebind(
		`SELECT `+unitColumns+` FROM org_units WHERE owner_user_id = ? AND kind = 'personal'`), userID)
	unit, err := scanUnit(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnitNotFound
	}
	return unit, err
}

// ListByOrg returns every unit in an organization, ordered by path so a caller
// receives parents before their children.
func (s *Store) ListByOrg(ctx context.Context, orgID string) ([]*Unit, error) {
	rows, err := s.ro.QueryxContext(ctx, s.ro.Rebind(
		`SELECT `+unitColumns+` FROM org_units WHERE org_id = ? ORDER BY path`), orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []*Unit
	for rows.Next() {
		unit, err := scanUnit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, unit)
	}
	return out, rows.Err()
}

// Rename updates a unit's display name.
func (s *Store) Rename(ctx context.Context, id, name string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(
		`UPDATE org_units SET name = ?, updated_at = ? WHERE id = ?`),
		name, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrUnitNotFound
	}
	return nil
}

// Reparent moves a unit and rewrites the path of the unit and every
// descendant in one transaction. Doing it in two statements would leave the
// subtree pointing at an ancestor chain that no longer exists.
func (s *Store) Reparent(ctx context.Context, unit *Unit, newParent *Unit) error {
	oldPrefix := unit.Path
	newPath := strings.TrimSuffix(newParent.Path, "/") + "/" + unit.ID + "/"

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, tx.Rebind(
		`UPDATE org_units SET parent_id = ?, path = ?, updated_at = ? WHERE id = ?`),
		newParent.ID, newPath, time.Now().UTC(), unit.ID); err != nil {
		return err
	}
	// Every descendant keeps its own tail and gets the new head.
	if _, err := tx.ExecContext(ctx, tx.Rebind(
		`UPDATE org_units
		    SET path = ? || SUBSTR(path, ?),
		        updated_at = ?
		  WHERE path LIKE ? AND id <> ?`),
		newPath, len(oldPrefix)+1, time.Now().UTC(), oldPrefix+"%", unit.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete removes a unit. The caller has already established that it is empty.
func (s *Store) Delete(ctx context.Context, id string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	referenced, err := s.hasUnitGrantReferences(ctx, tx, id)
	if err != nil {
		return err
	}
	if referenced {
		return ErrManagedReferences
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM unit_members WHERE unit_id = ?`), id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM org_units WHERE id = ?`), id)
	if err != nil {
		if db.IsForeignKeyViolation(err) {
			return ErrManagedReferences
		}
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrUnitNotFound
	}
	return tx.Commit()
}

// ChildCount reports how many child units a unit still holds.
func (s *Store) ChildCount(ctx context.Context, id string) (int, error) {
	var count int
	err := s.ro.QueryRowxContext(ctx, s.ro.Rebind(
		`SELECT COUNT(*) FROM org_units WHERE parent_id = ?`), id).Scan(&count)
	return count, err
}

// SetMember adds or re-roles a member.
func (s *Store) SetMember(ctx context.Context, m *Member) error {
	m.CreatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO unit_members (unit_id, user_id, role, added_by, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (unit_id, user_id) DO UPDATE SET role = EXCLUDED.role`),
		m.UnitID, m.UserID, m.Role, m.AddedBy, m.CreatedAt)
	return err
}

// RemoveMember drops a membership row.
func (s *Store) RemoveMember(ctx context.Context, unitID, userID string) error {
	_, err := s.db.ExecContext(ctx, s.db.Rebind(
		`DELETE FROM unit_members WHERE unit_id = ? AND user_id = ?`), unitID, userID)
	return err
}

// ListMembers returns a unit's own effective members, combining manual rows
// with eligible managed grants on the unit.
func (s *Store) ListMembers(ctx context.Context, unitID string) ([]*Member, error) {
	rows, err := s.ro.QueryxContext(ctx, s.ro.Rebind(`
		SELECT unit_id, user_id, role, added_by, created_at
		  FROM unit_members WHERE unit_id = ? ORDER BY created_at`), unitID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []*Member
	byUser := map[string]*Member{}
	for rows.Next() {
		m := &Member{}
		if err := rows.Scan(&m.UnitID, &m.UserID, &m.Role, &m.AddedBy, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Source = MemberSourceManual
		out = append(out, m)
		byUser[m.UserID] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	authEnabled, tenancyEnabled, now := s.authorityState()
	if !authEnabled {
		return out, nil
	}
	managed, err := s.managedMembers(ctx, unitID, now, tenancyEnabled)
	if err != nil {
		return nil, err
	}
	sort.Slice(managed, func(i, j int) bool { return managed[i].UserID < managed[j].UserID })
	for _, candidate := range managed {
		if existing, ok := byUser[candidate.UserID]; ok {
			existing.Role = strongest([]string{existing.Role, candidate.Role})
			continue
		}
		member := &Member{
			UnitID: unitID, UserID: candidate.UserID, Role: candidate.Role,
			CreatedAt: candidate.VerifiedAt.UTC(), Source: MemberSourceManaged,
		}
		out = append(out, member)
		byUser[member.UserID] = member
	}
	return out, nil
}

// AncestorRoles returns the roles a user holds on the given unit and on every
// ancestor of it. This is the query the reach resolver runs, so it takes the
// path rather than walking the tree row by row.
func (s *Store) AncestorRoles(ctx context.Context, userID, path string) ([]string, error) {
	return s.ancestorRoles(ctx, userID, path, "", false)
}

// AncestorIDs splits a materialized path into its unit ids, nearest last.
func AncestorIDs(path string) []string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// UserRoles returns every unit role a user holds, keyed by unit id. It is one
// query, so a caller resolving many workspaces does not issue one per row.
func (s *Store) UserRoles(ctx context.Context, userID string) (map[string]string, error) {
	out, err := s.manualUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	authEnabled, tenancyEnabled, now := s.authorityState()
	if !authEnabled {
		return out, nil
	}
	managed, err := s.managedRolesForUser(ctx, userID, now, tenancyEnabled)
	if err != nil {
		return nil, err
	}
	for _, candidate := range managed {
		combineManagedRole(out, candidate.UnitID, candidate.Role)
	}
	return out, nil
}

// PathsByID returns the materialized path of each requested unit.
func (s *Store) PathsByID(ctx context.Context, unitIDs []string) (map[string]string, error) {
	if len(unitIDs) == 0 {
		return map[string]string{}, nil
	}
	query, args, err := sqlx.In(`SELECT id, path FROM org_units WHERE id IN (?)`, unitIDs)
	if err != nil {
		return nil, err
	}
	rows, err := s.ro.QueryxContext(ctx, s.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		out[id] = path
	}
	return out, rows.Err()
}

// AncestorMemberIDs returns every user holding a membership on a unit or any
// of its ancestors. It answers "who reaches a workspace here", which is what
// decides who a workspace-scoped event fans out to.
func (s *Store) AncestorMemberIDs(ctx context.Context, path string) ([]string, error) {
	return s.ancestorMemberIDs(ctx, path, "", false)
}

// DeleteByOrg removes every unit in an organization and their memberships. It
// is the deletion path for a whole tenant: without it, deleting an
// organization leaves its tree behind with nothing pointing at it.
func (s *Store) DeleteByOrg(ctx context.Context, orgID string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	referenced, err := s.orgHasManagedReferencesTx(ctx, tx, orgID)
	if err != nil {
		return err
	}
	if referenced {
		return ErrManagedReferences
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(
		`DELETE FROM unit_members WHERE unit_id IN (SELECT id FROM org_units WHERE org_id = ?)`),
		orgID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(
		`DELETE FROM org_units WHERE org_id = ?`), orgID); err != nil {
		if db.IsForeignKeyViolation(err) {
			return ErrManagedReferences
		}
		return err
	}
	return tx.Commit()
}
