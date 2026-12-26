package orgunit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/testutil"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSOGrantSources(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			t.Run("sources", func(t *testing.T) { testSSOGrantSources(t, engine) })
			t.Run("authority", func(t *testing.T) { testSSOGrantAuthority(t, engine) })
			t.Run("unit-delete", func(t *testing.T) { testSSOGrantUnitDelete(t, engine) })
			t.Run("migration-replay", func(t *testing.T) { testSSOGrantMigrationReplay(t, engine) })
		})
	}
}

func TestOrdinaryUnitGrantStartupKeepsVersionOne(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			var conn *sqlx.DB
			if engine == "postgres" {
				conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
			} else {
				raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "ordinary-grants.db"))
				if err != nil {
					t.Fatalf("open sqlite: %v", err)
				}
				conn = sqlx.NewDb(raw, "sqlite3")
				t.Cleanup(func() { _ = conn.Close() })
			}
			pool := db.NewPool(conn, conn)
			if _, cleanup, err := userstore.Provide(conn, conn); err != nil {
				t.Fatalf("user store: %v", err)
			} else if cleanup != nil {
				t.Cleanup(func() { _ = cleanup() })
			}
			if _, err := org.NewStore(pool); err != nil {
				t.Fatalf("org store: %v", err)
			}
			auth, err := authstore.New(conn, conn)
			if err != nil {
				t.Fatalf("ordinary auth store: %v", err)
			}
			if auth.SSOSchemaVersion() != 1 {
				t.Fatalf("auth schema = %d, want v1", auth.SSOSchemaVersion())
			}
			units, err := NewStore(pool)
			if err != nil {
				t.Fatalf("ordinary unit store: %v", err)
			}
			if units.SSOGrantSchemaVersion() != 1 {
				t.Fatalf("grant schema = %d, want v1", units.SSOGrantSchemaVersion())
			}
			if exists, err := db.TableExists(conn, "sso_unit_rule_targets"); err != nil || exists {
				t.Fatalf("v1 profile has rule target table: exists=%v err=%v", exists, err)
			}
			columns, err := db.TableColumns(conn, "sso_unit_link_authority")
			if err != nil {
				t.Fatal(err)
			}
			if columns["mapped_org_admin"] {
				t.Fatal("v1 profile gained the v2 mapped_org_admin column")
			}
			replayed, err := NewStore(pool)
			if err != nil {
				t.Fatalf("ordinary grant replay: %v", err)
			}
			if replayed.SSOGrantSchemaVersion() != 1 {
				t.Fatalf("ordinary replay changed grant schema to %d", replayed.SSOGrantSchemaVersion())
			}
			testLegacyMembershipProfiles(t, conn, pool, replayed)

		})
	}
}

func testLegacyMembershipProfiles(t *testing.T, conn *sqlx.DB, pool *db.Pool, units *Store) {
	t.Helper()
	ctx := t.Context()
	env := &grantTestEnv{t: t, ctx: ctx, db: conn, pool: pool, store: units, now: time.Now().UTC()}
	env.seedOrg("org-a", "active")
	env.seedUser("ada", "org-a", "active")
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	unit := env.insertUnit("org-a", root.ID, KindStandard, "", "Shared")
	env.seedBindingRow("binding", "organization", "org-a", 1, true)
	env.seedLink("link", "binding", "ada")
	env.exec(`INSERT INTO sso_unit_grants (binding_id,link_id,rule_id,user_id,org_id,scope_kind,unit_id,role,binding_revision,link_generation)
 VALUES ('binding','link','rule','ada','org-a','organization',?,'maintainer',1,1)`, unit.ID)
	for version := 1; version <= 3; version++ {
		if version > 1 {
			tx, err := conn.BeginTxx(ctx, nil)
			require.NoError(t, err)
			require.NoError(t, authstore.PrepareSSOSchemaInTransaction(ctx, tx, version))
			require.NoError(t, PrepareUnitGrantSchemaInTransaction(ctx, tx, 2))
			require.NoError(t, tx.Commit())
			env.exec("UPDATE auth_sso_links SET last_sequence=7 WHERE id='link'")
		}
		store, err := NewStore(pool)
		require.NoError(t, err)
		store.SetAuthEnabled(true)
		store.SetTenancyEnabled(true)
		require.NoError(t, store.SetMember(ctx, &Member{UnitID: unit.ID, UserID: "ada", Role: "viewer", AddedBy: "operator"}))
		access, err := store.ListUnitMemberAccess(ctx, unit.ID)
		require.NoError(t, err)
		require.Len(t, access, 1)
		require.Equal(t, "viewer", access[0].EffectiveRole)
		require.Equal(t, "manual", access[0].EffectiveSource)
		require.Len(t, access[0].Managed, 1)
		source := access[0].Managed[0]
		require.NotEqual(t, "active", source.Status)
		if version == 1 {
			require.Nil(t, source.LastSequence)
		} else {
			require.NotNil(t, source.LastSequence)
			require.EqualValues(t, 7, *source.LastSequence)
		}
		require.ErrorIs(t, store.Delete(ctx, unit.ID), ErrManagedReferences)
		free := env.insertUnit("org-a", root.ID, KindStandard, "", "Free")
		require.NoError(t, store.Delete(ctx, free.ID))
		if version == 2 {
			target := env.insertUnit("org-a", root.ID, KindStandard, "", "Target")
			env.exec(`INSERT INTO sso_unit_rule_targets (binding_id,rule_id,org_id,scope_kind,unit_id,binding_revision)
 VALUES ('binding','unmatched','org-a','organization',?,1)`, target.ID)
			require.ErrorIs(t, store.Delete(ctx, target.ID), ErrManagedReferences)
		}
	}
}

func TestOrdinaryUnitStartupRejectsMissingGrantsAfterAuthExpansion(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, authVersion := range []int{2, 3} {
			t.Run(fmt.Sprintf("%s/auth-v%d", engine, authVersion), func(t *testing.T) {
				var conn *sqlx.DB
				if engine == "postgres" {
					conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
				} else {
					raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "missing-grants.db"))
					if err != nil {
						t.Fatalf("open sqlite: %v", err)
					}
					conn = sqlx.NewDb(raw, "sqlite3")
					t.Cleanup(func() { _ = conn.Close() })
				}
				auth, err := authstore.New(conn, conn)
				if err != nil {
					t.Fatalf("auth store: %v", err)
				}
				tx, err := conn.BeginTxx(context.Background(), nil)
				if err != nil {
					t.Fatalf("begin auth preparation: %v", err)
				}
				if err := authstore.PrepareSSOSchemaInTransaction(context.Background(), tx, authVersion); err != nil {
					_ = tx.Rollback()
					t.Fatalf("prepare auth v%d: %v", authVersion, err)
				}
				if err := tx.Commit(); err != nil {
					t.Fatalf("commit auth v%d: %v", authVersion, err)
				}
				auth, err = authstore.New(conn, conn)
				if err != nil {
					t.Fatalf("reopen auth store: %v", err)
				}
				if auth.SSOSchemaVersion() != authVersion {
					t.Fatalf("auth schema = %d, want v%d", auth.SSOSchemaVersion(), authVersion)
				}

				pool := db.NewPool(conn, conn)
				if _, err := NewStore(pool); err == nil || !strings.Contains(err.Error(), "grants=absent") {
					t.Fatalf("ordinary unit startup error = %v, want mixed-pair refusal", err)
				}
				for _, table := range []string{"sso_unit_grant_schema_version", "sso_unit_grants", "org_units"} {
					exists, err := db.TableExists(conn, table)
					if err != nil || exists {
						t.Fatalf("refusal created %s: exists=%v err=%v", table, exists, err)
					}
				}
			})
		}
	}
}

type grantTestEnv struct {
	t      *testing.T
	ctx    context.Context
	engine string
	db     *sqlx.DB
	pool   *db.Pool
	store  *Store
	now    time.Time
}

func newGrantTestEnv(t *testing.T, engine string) *grantTestEnv {
	t.Helper()
	var conn *sqlx.DB
	if engine == "postgres" {
		conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	} else {
		raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "grants.db"))
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		conn = sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = conn.Close() })
	}
	pool := db.NewPool(conn, conn)
	if _, cleanup, err := userstore.Provide(conn, conn); err != nil {
		t.Fatalf("user store: %v", err)
	} else if cleanup != nil {
		t.Cleanup(func() { _ = cleanup() })
	}
	if _, err := org.NewStore(pool); err != nil {
		t.Fatalf("org store: %v", err)
	}
	if _, err := authstore.NewWithLatestSSOSchema(conn, conn); err != nil {
		t.Fatalf("auth store: %v", err)
	}
	store, err := NewStoreWithLatestSSOGrantSchema(pool)
	if err != nil {
		t.Fatalf("org unit store: %v", err)
	}
	env := &grantTestEnv{
		t: t, ctx: context.Background(), engine: engine, db: conn, pool: pool, store: store,
		now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC),
	}
	env.exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`)
	store.SetAuthEnabled(true)
	store.SetValidatedSSOMode(true)
	store.SetNow(func() time.Time { return env.now })
	return env
}

func (e *grantTestEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.ExecContext(e.ctx, e.db.Rebind(query), args...); err != nil {
		e.t.Fatalf("exec %s: %v", query, err)
	}
}

func (e *grantTestEnv) seedOrg(id, status string) {
	e.t.Helper()
	e.exec(`INSERT INTO orgs (id, name, slug, status, is_default, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, id, id, status, 0, e.now, e.now)
}

func (e *grantTestEnv) seedUser(id, orgID, status string) {
	e.t.Helper()
	e.exec(`INSERT INTO users (id, email, display_name, role, org_id, is_operator, status, settings, settings_revision, created_at, updated_at)
		VALUES (?, ?, ?, 'member', ?, 0, ?, '{}', 0, ?, ?)`, id, id+"@example.test", id, orgID, status, e.now, e.now)
}

func (e *grantTestEnv) seedBindingRow(id, scopeKind, orgID string, revision int64, enabled bool) {
	e.t.Helper()
	e.exec(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id, group_claim,
		 default_role, admission_domains_json, admission_groups_json, role_rules_json, client_secret_ref,
		 org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES (?, ?, ?, 'https://idp.example', 'https://idp.example/auth', 'https://kandev.example', 'client',
		 'groups', 'member', '["example.test"]', '[]', '[]', 'secret-ref', ?, ?, 'sha256:digest', ?, ?, ?, ?)`,
		id, "plugin-"+id, "provider-"+id, orgID, scopeKind, revision, enabled, e.now, e.now)
}
func (e *grantTestEnv) seedBinding(id, scopeKind, orgID string, revision int64, enabled bool) {
	e.t.Helper()
	e.seedBindingRow(id, scopeKind, orgID, revision, enabled)
	e.exec(`INSERT INTO auth_sso_binding_revisions (binding_id, revision, config_sha256, approved_digest, coverage_sha256, created_at)
		VALUES (?, ?, 'config-digest', 'approved-digest', ?, ?)`, id, revision,
		authstore.SSOCoverageSHA256([]string{}, nil), e.now)
}

func (e *grantTestEnv) seedLink(id, bindingID, userID string) {
	e.t.Helper()
	e.exec(`INSERT INTO auth_sso_links (id, binding_id, issuer, subject, user_id, mapped_org_admin, credential_provenance, created_at)
		VALUES (?, ?, 'https://idp.example', ?, ?, FALSE, 'sso', ?)`, id, bindingID, "subject-"+id, userID, e.now)
}

func (e *grantTestEnv) seedAuthority(linkID, bindingID string, revision, linkGeneration, userGeneration int64, verifiedAt time.Time, validUntil *time.Time) {
	e.t.Helper()
	err := authstore.WithAuthMutation(e.ctx, e.db, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(e.ctx, tx.Rebind(`UPDATE auth_sso_links SET link_generation = ? WHERE id = ?`),
			linkGeneration, linkID); err != nil {
			return err
		}
		return SetUnitLinkAuthorityInTransaction(e.ctx, tx, &UnitLinkAuthority{
			LinkID: linkID, BindingID: bindingID, BindingRevision: revision,
			VerifiedAt: verifiedAt, ValidUntil: validUntil,
			LinkGeneration: linkGeneration, UserGeneration: userGeneration,
		})
	})
	if err != nil {
		e.t.Fatalf("seed authority: %v", err)
	}
}

func (e *grantTestEnv) seedGeneration(userID string, generation int64) {
	e.t.Helper()
	err := authstore.WithAuthMutation(e.ctx, e.db, func(tx *sqlx.Tx) error {
		return SetUserGrantGenerationInTransaction(e.ctx, tx, userID, generation)
	})
	if err != nil {
		e.t.Fatalf("seed generation: %v", err)
	}
}

func (e *grantTestEnv) seedGrants(linkID string, grants ...UnitGrant) {
	e.t.Helper()
	err := authstore.WithAuthMutation(e.ctx, e.db, func(tx *sqlx.Tx) error {
		return ReplaceLinkGrantsInTransaction(e.ctx, tx, linkID, grants)
	})
	if err != nil {
		e.t.Fatalf("seed grants: %v", err)
	}
}

func (e *grantTestEnv) insertUnit(orgID, parentID string, kind Kind, owner, name string) *Unit {
	e.t.Helper()
	unit, err := e.store.Insert(e.ctx, &Unit{OrgID: orgID, ParentID: parentID, Kind: kind, OwnerUserID: owner, Name: name})
	if err != nil {
		e.t.Fatalf("insert unit %s: %v", name, err)
	}
	return unit
}

func (e *grantTestEnv) rowDigest(query string, args ...any) string {
	e.t.Helper()
	rows, err := e.db.Queryx(e.db.Rebind(query), args...)
	if err != nil {
		e.t.Fatalf("digest query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var values [][]any
	for rows.Next() {
		row, scanErr := rows.SliceScan()
		if scanErr != nil {
			e.t.Fatalf("scan digest row: %v", scanErr)
		}
		values = append(values, row)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatalf("digest rows: %v", err)
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		e.t.Fatalf("encode digest: %v", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func (e *grantTestEnv) roleAt(userID, unitID string) string {
	e.t.Helper()
	unit, err := e.store.Get(e.ctx, unitID)
	if err != nil {
		e.t.Fatalf("get unit: %v", err)
	}
	roles, err := e.store.AncestorRoles(e.ctx, userID, unit.Path)
	if err != nil {
		e.t.Fatalf("ancestor roles: %v", err)
	}
	return strongest(roles)
}

func (e *grantTestEnv) memberRole(unitID, userID string) string {
	e.t.Helper()
	members, err := e.store.ListMembers(e.ctx, unitID)
	if err != nil {
		e.t.Fatalf("list members: %v", err)
	}
	for _, member := range members {
		if member.UserID == userID {
			return member.Role
		}
	}
	return ""
}

func (e *grantTestEnv) memberSource(unitID, userID string) string {
	e.t.Helper()
	members, err := e.store.ListMembers(e.ctx, unitID)
	if err != nil {
		e.t.Fatalf("list members: %v", err)
	}
	for _, member := range members {
		if member.UserID == userID {
			return member.Source
		}
	}
	return ""
}

func (e *grantTestEnv) assertReach(userID, unitID, want string) {
	e.t.Helper()
	if got := e.roleAt(userID, unitID); got != want {
		e.t.Fatalf("ancestor role for %s at %s = %q, want %q", userID, unitID, got, want)
	}
	if got := e.memberRole(unitID, userID); got != want {
		e.t.Fatalf("member role for %s at %s = %q, want %q", userID, unitID, got, want)
	}
	roles, err := e.store.UserRoles(e.ctx, userID)
	if err != nil {
		e.t.Fatalf("user roles: %v", err)
	}
	if got := roles[unitID]; got != want {
		e.t.Fatalf("user roles for %s at %s = %q, want %q", userID, unitID, got, want)
	}
	unit, err := e.store.Get(e.ctx, unitID)
	if err != nil {
		e.t.Fatalf("get unit: %v", err)
	}
	readers, err := e.store.AncestorMemberIDs(e.ctx, unit.Path)
	if err != nil {
		e.t.Fatalf("ancestor member ids: %v", err)
	}
	if got := containsString(readers, userID); got != (want != "") {
		e.t.Fatalf("reader membership for %s at %s = %v, want %v", userID, unitID, got, want != "")
	}
}

func testSSOGrantSources(t *testing.T, engine string) {
	env := newGrantTestEnv(t, engine)
	env.store.SetTenancyEnabled(true)
	env.seedOrg("org-a", "active")
	env.seedOrg("org-b", "active")
	env.seedUser("ada", "org-a", "active")
	env.seedUser("grace", "org-a", "active")
	env.seedUser("foreign", "org-b", "active")
	rootA := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	dept := env.insertUnit("org-a", rootA.ID, KindStandard, "", "Dept")
	shared := env.insertUnit("org-a", dept.ID, KindStandard, "", "Shared")
	sibling := env.insertUnit("org-a", rootA.ID, KindStandard, "", "Sibling")
	rootB := env.insertUnit("org-b", "", KindRoot, "", "Org B")
	unitB := env.insertUnit("org-b", rootB.ID, KindStandard, "", "Foreign")
	manualAt := env.now.Add(-3 * time.Hour)
	env.exec(`INSERT INTO unit_members (unit_id, user_id, role, added_by, created_at) VALUES (?, 'ada', 'viewer', 'manual-actor', ?)`, shared.ID, manualAt)
	if err := env.store.SetMember(env.ctx, &Member{UnitID: sibling.ID, UserID: "grace", Role: "viewer", AddedBy: "manual-actor"}); err != nil {
		t.Fatalf("set manual sibling: %v", err)
	}
	env.seedBinding("binding-a", "organization", "org-a", 2, true)
	env.seedBinding("binding-b", "organization", "org-b", 1, true)
	env.seedLink("link-a", "binding-a", "ada")
	env.seedLink("link-grace", "binding-a", "grace")
	env.seedLink("link-b", "binding-b", "foreign")
	verified := env.now.Add(-time.Hour)
	validUntil := env.now.Add(6 * time.Hour)
	env.seedGeneration("ada", 5)
	env.seedGeneration("grace", 1)
	env.seedGeneration("foreign", 1)
	env.seedAuthority("link-a", "binding-a", 2, 3, 5, verified, &validUntil)
	env.seedAuthority("link-grace", "binding-a", 2, 1, 1, verified, &validUntil)
	env.seedAuthority("link-b", "binding-b", 1, 1, 1, verified, &validUntil)
	env.seedGrants("link-a",
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r2", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "collaborator", BindingRevision: 2, LinkGeneration: 3},
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "maintainer", BindingRevision: 2, LinkGeneration: 3},
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "ancestor", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: dept.ID, Role: "viewer", BindingRevision: 2, LinkGeneration: 3},
	)
	env.seedGrants("link-grace", UnitGrant{BindingID: "binding-a", LinkID: "link-grace", RuleID: "grace-rule", UserID: "grace", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "viewer", BindingRevision: 2, LinkGeneration: 1})
	env.seedGrants("link-b", UnitGrant{BindingID: "binding-b", LinkID: "link-b", RuleID: "foreign-rule", UserID: "foreign", OrgID: "org-b", ScopeKind: "organization", UnitID: unitB.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1})

	if got := env.memberRole(shared.ID, "ada"); got != "maintainer" {
		t.Fatalf("effective member role = %q, want maintainer", got)
	}
	if got := env.memberRole(shared.ID, "grace"); got != "viewer" {
		t.Fatalf("independent grace role = %q, want viewer", got)
	}
	if got := env.roleAt("ada", shared.ID); got != "maintainer" {
		t.Fatalf("ancestor role = %q, want maintainer", got)
	}
	if got := env.roleAt("ada", sibling.ID); got != "" {
		t.Fatalf("sibling inherited managed role = %q, want none", got)
	}
	if got := env.roleAt("foreign", shared.ID); got != "" {
		t.Fatalf("foreign tenant reached shared unit: %q", got)
	}
	readers, err := env.store.AncestorMemberIDs(env.ctx, shared.Path)
	if err != nil {
		t.Fatalf("ancestor member ids: %v", err)
	}
	if !containsString(readers, "ada") || !containsString(readers, "grace") || containsString(readers, "foreign") {
		t.Fatalf("readers = %v, want ada/grace without foreign", readers)
	}
	// Keep the manual row byte-equivalent while managed sources are mutated.
	manualBefore := env.rowDigest(`SELECT unit_id, user_id, role, added_by, created_at FROM unit_members WHERE unit_id = ? AND user_id = ?`, shared.ID, "ada")
	independentBefore := env.rowDigest(`SELECT binding_id, link_id, rule_id, user_id, unit_id, role FROM sso_unit_grants WHERE link_id IN (?, ?) ORDER BY binding_id, link_id, rule_id`, "link-grace", "link-b")
	// Remove the strongest source: manual viewer + remaining managed collaborator wins.
	env.seedGrants("link-a",
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r2", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "collaborator", BindingRevision: 2, LinkGeneration: 3},
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "ancestor", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: dept.ID, Role: "viewer", BindingRevision: 2, LinkGeneration: 3},
	)
	if got := env.memberRole(shared.ID, "ada"); got != "collaborator" {
		t.Fatalf("role after strongest removal = %q, want collaborator", got)
	}
	// Remove the remaining current source: the manual viewer survives.
	env.seedGrants("link-a",
		UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "ancestor", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: dept.ID, Role: "viewer", BindingRevision: 2, LinkGeneration: 3},
	)
	if got := env.memberRole(shared.ID, "ada"); got != "viewer" {
		t.Fatalf("role after managed loss = %q, want manual viewer", got)
	}
	if got := env.roleAt("ada", shared.ID); got != "viewer" {
		t.Fatalf("ancestor role after managed loss = %q, want manual viewer", got)
	}
	if after := env.rowDigest(`SELECT unit_id, user_id, role, added_by, created_at FROM unit_members WHERE unit_id = ? AND user_id = ?`, shared.ID, "ada"); after != manualBefore {
		t.Fatal("managed mutation changed manual metadata")
	}
	if after := env.rowDigest(`SELECT binding_id, link_id, rule_id, user_id, unit_id, role FROM sso_unit_grants WHERE link_id IN (?, ?) ORDER BY binding_id, link_id, rule_id`, "link-grace", "link-b"); after != independentBefore {
		t.Fatal("scoped mutation changed independent link/tenant rows")
	}
	// Manual removal leaves a managed right intact.
	env.seedGrants("link-a", UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "tied", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "maintainer", BindingRevision: 2, LinkGeneration: 3})
	if err := env.store.RemoveMember(env.ctx, shared.ID, "ada"); err != nil {
		t.Fatalf("remove manual member: %v", err)
	}
	if got := env.memberRole(shared.ID, "ada"); got != "maintainer" {
		t.Fatalf("managed role after manual removal = %q, want maintainer", got)
	}
	if got := env.memberSource(shared.ID, "ada"); got != MemberSourceManaged {
		t.Fatalf("member source after manual removal = %q, want managed", got)
	}
	// A manual SetMember cannot lower the managed maximum; removing managed exposes manual.
	if err := env.store.SetMember(env.ctx, &Member{UnitID: shared.ID, UserID: "ada", Role: "viewer", AddedBy: "manual-actor"}); err != nil {
		t.Fatalf("restore manual member: %v", err)
	}
	if got := env.memberRole(shared.ID, "ada"); got != "maintainer" {
		t.Fatalf("manual downgrade lowered managed role: %q", got)
	}
	if got := env.memberSource(shared.ID, "ada"); got != MemberSourceManual {
		t.Fatalf("member source with a manual row = %q, want manual", got)
	}
	env.seedGrants("link-a")
	if got := env.memberRole(shared.ID, "ada"); got != "viewer" {
		t.Fatalf("manual role after managed removal = %q, want viewer", got)
	}
	if engine == "sqlite" {
		testManagedWorkspaceBatchQueryBound(t)
	}
	testSSOGrantStalePathAfterMove(t, engine)
}

func testSSOGrantAuthority(t *testing.T, engine string) {
	env := newGrantTestEnv(t, engine)
	env.store.SetTenancyEnabled(true)
	env.seedOrg("org-a", "active")
	env.seedUser("ada", "org-a", "active")
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	shared := env.insertUnit("org-a", root.ID, KindStandard, "", "Shared")
	env.seedBinding("binding-a", "organization", "org-a", 1, true)
	env.seedLink("link-a", "binding-a", "ada")
	env.seedGeneration("ada", 1)
	verified := env.now
	validUntil := verified.Add(8 * time.Hour)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &validUntil)
	env.seedGrants("link-a", UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1})
	env.assertReach("ada", shared.ID, "maintainer")
	env.now = validUntil.Add(-time.Second)
	env.assertReach("ada", shared.ID, "maintainer")
	env.now = validUntil
	env.assertReach("ada", shared.ID, "")
	env.now = validUntil.Add(time.Second)
	env.assertReach("ada", shared.ID, "")
	env.now = verified
	// Malformed deadlines and missing/mismatched authority contribute zero reach.
	badUntil := verified.Add(-time.Second)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &badUntil)
	env.assertReach("ada", shared.ID, "")
	tooLong := verified.Add(8*time.Hour + time.Second)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &tooLong)
	env.assertReach("ada", shared.ID, "")
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &validUntil)
	env.exec(`UPDATE auth_sso_mode SET mode = 'legacy' WHERE id = 1`)
	env.store.SetValidatedSSOMode(false)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`)
	env.store.SetValidatedSSOMode(true)
	env.store.SetAuthEnabled(false)
	env.assertReach("ada", shared.ID, "")
	env.store.SetAuthEnabled(true)
	env.exec(`UPDATE orgs SET status = 'suspended' WHERE id = 'org-a'`)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE orgs SET status = 'active' WHERE id = 'org-a'`)
	env.exec(`UPDATE users SET status = 'disabled' WHERE id = 'ada'`)
	env.assertReach("ada", shared.ID, "")
	// Disabling advances the user generation; re-enabling cannot revive the old snapshot.
	env.seedGeneration("ada", 2)
	env.exec(`UPDATE users SET status = 'active' WHERE id = 'ada'`)
	env.assertReach("ada", shared.ID, "")
	env.seedAuthority("link-a", "binding-a", 1, 1, 2, verified, &validUntil)
	env.assertReach("ada", shared.ID, "maintainer")
	// Disabling a binding with a revision change and re-enabling cannot revive
	// the retained old revision snapshot.
	env.exec(`UPDATE auth_sso_bindings SET enabled = FALSE, revision = 2 WHERE id = 'binding-a'`)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE auth_sso_bindings SET enabled = TRUE WHERE id = 'binding-a'`)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE auth_sso_bindings SET revision = 1 WHERE id = 'binding-a'`)
	env.assertReach("ada", shared.ID, "maintainer")
	// Binding revision mismatch and link generation mismatch are ineligible.
	env.exec(`UPDATE auth_sso_bindings SET revision = 2 WHERE id = 'binding-a'`)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE auth_sso_bindings SET revision = 1 WHERE id = 'binding-a'`)
	env.exec(`UPDATE sso_unit_link_authority SET link_generation = 2 WHERE link_id = 'link-a'`)
	env.assertReach("ada", shared.ID, "")
	env.exec(`UPDATE sso_unit_link_authority SET link_generation = 1 WHERE link_id = 'link-a'`)
	env.exec(`DELETE FROM sso_unit_link_authority WHERE link_id = 'link-a'`)
	env.assertReach("ada", shared.ID, "")
	// Instance scope requires tenancy off and an unscoped unit/workspace.
	instanceRoot := env.insertUnit("", "", KindRoot, "", "Global")
	instanceUnit := env.insertUnit("", instanceRoot.ID, KindStandard, "", "Shared")
	env.seedBinding("binding-i", "instance", "", 1, true)
	env.seedLink("link-i", "binding-i", "ada")
	instanceUntil := verified.Add(time.Hour)
	env.seedAuthority("link-i", "binding-i", 1, 1, 2, verified, &instanceUntil)
	env.seedGrants("link-i", UnitGrant{BindingID: "binding-i", LinkID: "link-i", RuleID: "ri", UserID: "ada", OrgID: "", ScopeKind: "instance", UnitID: instanceUnit.ID, Role: "collaborator", BindingRevision: 1, LinkGeneration: 1})
	env.store.SetTenancyEnabled(false)
	env.assertReach("ada", instanceUnit.ID, "collaborator")
	env.assertReach("ada", shared.ID, "")
	env.store.SetTenancyEnabled(true)
	env.assertReach("ada", instanceUnit.ID, "")
}

func testSSOGrantUnitDelete(t *testing.T, engine string) {
	env := newGrantTestEnv(t, engine)
	env.store.SetTenancyEnabled(true)
	svc := NewService(env.store, nil)
	svc.SetWorkspaceCounter(stubCounter{counts: map[string]int{}})
	env.seedOrg("org-a", "active")
	env.seedOrg("org-b", "active")
	env.seedUser("ada", "org-a", "active")
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	unit := env.insertUnit("org-a", root.ID, KindStandard, "", "Referenced")
	other := env.insertUnit("org-a", root.ID, KindStandard, "", "Unrelated")
	rootB := env.insertUnit("org-b", "", KindRoot, "", "Org B")
	env.insertUnit("org-b", rootB.ID, KindStandard, "", "Foreign")
	if err := env.store.SetMember(env.ctx, &Member{UnitID: unit.ID, UserID: "ada", Role: "viewer", AddedBy: "manual"}); err != nil {
		t.Fatalf("set manual: %v", err)
	}
	env.seedBinding("binding-a", "organization", "org-a", 1, true)
	env.seedLink("link-a", "binding-a", "ada")
	env.seedGeneration("ada", 1)
	expired := env.now.Add(-time.Hour)
	verified := env.now.Add(-2 * time.Hour)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &expired)
	env.seedGrants("link-a", UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: unit.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1})
	if err := svc.Delete(env.ctx, unit.ID); !errors.Is(err, ErrManagedReferences) {
		t.Fatalf("delete referenced unit error = %v, want ErrManagedReferences", err)
	}
	if got := env.memberRole(unit.ID, "ada"); got != "viewer" {
		t.Fatalf("manual row after refused delete = %q, want viewer", got)
	}
	if _, err := env.store.Get(env.ctx, unit.ID); err != nil {
		t.Fatalf("referenced unit was removed: %v", err)
	}
	if err := svc.Delete(env.ctx, other.ID); err != nil {
		t.Fatalf("delete unrelated unit: %v", err)
	}
	if err := env.store.DeleteByOrg(env.ctx, "org-a"); !errors.Is(err, ErrManagedReferences) {
		t.Fatalf("delete referenced org error = %v, want ErrManagedReferences", err)
	}
	if got := env.memberRole(unit.ID, "ada"); got != "viewer" {
		t.Fatalf("manual row after refused org delete = %q, want viewer", got)
	}
	if err := env.store.DeleteByOrg(env.ctx, "org-b"); err != nil {
		t.Fatalf("delete unreferenced org: %v", err)
	}
	// Clear only the selected managed reference, then deletion succeeds.
	if err := authstore.WithAuthMutation(env.ctx, env.db, func(tx *sqlx.Tx) error {
		return DeleteLinkGrantsInTransaction(env.ctx, tx, "link-a")
	}); err != nil {
		t.Fatalf("clear managed reference: %v", err)
	}
	if err := svc.Delete(env.ctx, unit.ID); err != nil {
		t.Fatalf("delete after clearing reference: %v", err)
	}
	// Independent race: a concurrent insert either keeps the target or fails once it is gone.
	raceUnit := env.insertUnit("org-a", root.ID, KindStandard, "", "Race")
	start := make(chan struct{})
	insertErr := make(chan error, 1)
	deleteErr := make(chan error, 1)
	go func() {
		<-start
		insertErr <- authstore.WithAuthMutation(env.ctx, env.db, func(tx *sqlx.Tx) error {
			_, err := tx.ExecContext(env.ctx, tx.Rebind(`INSERT INTO sso_unit_grants
				(binding_id, link_id, rule_id, user_id, org_id, scope_kind, unit_id, role, binding_revision, link_generation)
				VALUES (?, ?, 'race', ?, ?, 'organization', ?, 'viewer', 1, 1)`),
				"binding-a", "link-a", "ada", "org-a", raceUnit.ID)
			return err
		})
	}()
	go func() {
		<-start
		deleteErr <- svc.Delete(env.ctx, raceUnit.ID)
	}()
	close(start)
	insertResult, deleteResult := <-insertErr, <-deleteErr
	unitExists := true
	if _, err := env.store.Get(env.ctx, raceUnit.ID); err != nil {
		unitExists = false
	}
	if insertResult == nil && deleteResult == nil {
		t.Fatalf("race allowed both insert and delete: unitExists=%v", unitExists)
	}
	if insertResult == nil && !unitExists {
		t.Fatal("successful insert did not retain its target")
	}
	if deleteResult == nil && unitExists {
		t.Fatal("successful delete did not remove its target")
	}
	if deleteResult == nil && insertResult == nil {
		t.Fatal("race had two winners")
	}
	if deleteResult != nil && !errors.Is(deleteResult, ErrManagedReferences) && unitExists {
		t.Fatalf("delete lost race with unexpected error: %v", deleteResult)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func testSSOGrantMigrationReplay(t *testing.T, engine string) {
	env := newGrantTestEnv(t, engine)
	env.seedOrg("org-a", "active")
	env.seedUser("ada", "org-a", "active")
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	shared := env.insertUnit("org-a", root.ID, KindStandard, "", "Shared")
	env.seedBinding("binding-a", "organization", "org-a", 1, true)
	env.seedLink("link-a", "binding-a", "ada")
	env.seedGeneration("ada", 1)
	validUntil := env.now.Add(time.Hour)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, env.now, &validUntil)
	env.seedGrants("link-a", UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "ada", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1})
	var version int
	if err := env.db.Get(&version, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`); err != nil || version != currentSSOUnitGrantSchemaVersion {
		t.Fatalf("schema marker = %d err=%v, want %d", version, err, currentSSOUnitGrantSchemaVersion)
	}
	for _, table := range []string{"sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations"} {
		exists, err := db.TableExists(env.db, table)
		if err != nil || !exists {
			t.Fatalf("missing table %s exists=%v err=%v", table, exists, err)
		}
	}
	// Replay validates and preserves the committed rows.
	replayed, err := NewStore(env.pool)
	if err != nil {
		t.Fatalf("replay store: %v", err)
	}
	if grants, err := replayed.ListManagedGrants(env.ctx, "link-a"); err != nil || len(grants) != 1 {
		t.Fatalf("replayed grants = %+v err=%v, want one", grants, err)
	}
	if err := env.db.Get(&version, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`); err != nil || version != currentSSOUnitGrantSchemaVersion {
		t.Fatalf("replay marker = %d err=%v, want %d", version, err, currentSSOUnitGrantSchemaVersion)
	}
	// Unknown version is refused.
	env.exec(`UPDATE sso_unit_grant_schema_version SET version = 99 WHERE id = 1`)
	if _, err := NewStore(env.pool); err == nil {
		t.Fatal("unsupported schema version was accepted")
	}
	env.exec(`UPDATE sso_unit_grant_schema_version SET version = 2 WHERE id = 1`)
	// A broken index is refused without repair.
	env.exec(`DROP INDEX idx_sso_unit_grants_user`)
	env.exec(`CREATE INDEX idx_sso_unit_grants_user ON sso_unit_grants(unit_id)`)
	if _, err := NewStore(env.pool); err == nil {
		t.Fatal("incompatible index was accepted")
	}
	env.exec(`DROP INDEX idx_sso_unit_grants_user`)
	env.exec(`CREATE INDEX idx_sso_unit_grants_user ON sso_unit_grants(user_id)`)
	// A mismatched grant table/FK is refused without advancing the marker.
	env.exec(`DROP TABLE sso_unit_grants`)
	env.exec(`CREATE TABLE sso_unit_grants (binding_id TEXT NOT NULL, link_id TEXT NOT NULL, rule_id TEXT NOT NULL,
		user_id TEXT NOT NULL, org_id TEXT NOT NULL, scope_kind TEXT NOT NULL, unit_id TEXT NOT NULL, role TEXT NOT NULL,
		binding_revision BIGINT NOT NULL, link_generation BIGINT NOT NULL, PRIMARY KEY (binding_id, link_id, rule_id))`)
	if _, err := NewStore(env.pool); err == nil {
		t.Fatal("mismatched grant table without references was accepted")
	}
	env.exec(`DROP TABLE sso_unit_grants`)
	env.exec(`CREATE TABLE sso_unit_grants (binding_id TEXT NOT NULL, link_id TEXT NOT NULL, rule_id TEXT NOT NULL,
		user_id TEXT NOT NULL, org_id TEXT NOT NULL, scope_kind TEXT NOT NULL, unit_id TEXT NOT NULL, role TEXT NOT NULL,
		binding_revision BIGINT NOT NULL, link_generation BIGINT NOT NULL, PRIMARY KEY (binding_id, link_id, rule_id),
		FOREIGN KEY (binding_id) REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
		FOREIGN KEY (link_id) REFERENCES auth_sso_links(id) ON DELETE CASCADE,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
		FOREIGN KEY (unit_id) REFERENCES org_units(id) ON DELETE RESTRICT)`)
	if _, err := NewStore(env.pool); err == nil {
		t.Fatal("mismatched grant table without indexes was accepted")
	}
	// A precommit version constraint failure rolls back all grant DDL.
	faultEnv := newGrantTestEnv(t, engine)
	faultEnv.exec(`DROP TABLE sso_unit_grants`)
	faultEnv.exec(`DROP TABLE sso_unit_link_authority`)
	faultEnv.exec(`DROP TABLE sso_unit_user_grant_generations`)
	faultEnv.exec(`DROP TABLE sso_unit_grant_schema_version`)
	faultEnv.exec(`CREATE TABLE sso_unit_grant_schema_version (id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL CHECK (version = 0))`)
	faultEnv.exec(`INSERT INTO sso_unit_grant_schema_version (id, version) VALUES (1, 0)`)
	if _, err := NewStore(faultEnv.pool); err == nil {
		t.Fatal("precommit version failure did not abort migration")
	}
	if exists, err := db.TableExists(faultEnv.db, "sso_unit_grants"); err != nil || exists {
		t.Fatalf("precommit rollback retained grant table exists=%v err=%v", exists, err)
	}
	if err := faultEnv.db.Get(&version, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`); err != nil || version != 0 {
		t.Fatalf("precommit marker = %d err=%v, want 0", version, err)
	}
	testSSOGrantMissingCheckConstraint(t, engine)
}

func TestUnitGrantIndexMatches(t *testing.T) {
	cases := []struct {
		name, definition, table, column string
		want                            bool
	}{
		{"sqlite", "CREATE INDEX idx_sso_unit_grants_user ON sso_unit_grants(user_id)", "sso_unit_grants", "user_id", true},
		{"sqlite-if-not-exists", "CREATE INDEX IF NOT EXISTS idx_sso_unit_grants_user ON sso_unit_grants (user_id)", "sso_unit_grants", "user_id", true},
		{"sqlite-quoted", `CREATE INDEX "idx_sso_unit_grants_user" ON "sso_unit_grants" ("user_id")`, "sso_unit_grants", "user_id", true},
		{"sqlite-bracket", "CREATE INDEX [idx_sso_unit_grants_user] ON [sso_unit_grants] ([user_id])", "sso_unit_grants", "user_id", true},
		{"sqlite-schema", "CREATE INDEX idx ON tenant_one.sso_unit_grants(user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-public", "CREATE INDEX idx_sso_unit_grants_user ON public.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-non-public", "CREATE INDEX idx_sso_unit_grants_user ON tenant_one.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-quoted", `CREATE INDEX "idx_sso_unit_grants_user" ON "tenant_one"."sso_unit_grants" USING btree ("user_id")`, "sso_unit_grants", "user_id", true},
		{"postgres-uppercase", "CREATE INDEX IDX ON PUBLIC.SSO_UNIT_GRANTS USING BTREE (USER_ID)", "sso_unit_grants", "user_id", true},
		{"postgres-token-schema", `CREATE INDEX idx ON "usingbtree"."sso_unit_grants" USING btree (user_id)`, "sso_unit_grants", "user_id", true},
		{"wrong-column", "CREATE INDEX idx ON public.sso_unit_grants USING btree (unit_id)", "sso_unit_grants", "user_id", false},
		{"quoted-uppercase-column", `CREATE INDEX idx ON "public"."sso_unit_grants" USING btree ("USER_ID")`, "sso_unit_grants", "user_id", false},
		{"wrong-table", "CREATE INDEX idx ON public.sso_unit_grants_archive USING btree (user_id)", "sso_unit_grants", "user_id", false},
		{"expression", "CREATE INDEX idx ON public.sso_unit_grants USING btree (lower(user_id))", "sso_unit_grants", "user_id", false},
		{"extra-key", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id, unit_id)", "sso_unit_grants", "user_id", false},
		{"include", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id) INCLUDE (unit_id)", "sso_unit_grants", "user_id", false},
		{"sqlite-include", "CREATE INDEX idx ON sso_unit_grants(user_id) INCLUDE (unit_id)", "sso_unit_grants", "user_id", false},
		{"unique", "CREATE UNIQUE INDEX idx ON public.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", false},
		{"partial", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id) WHERE user_id IS NOT NULL", "sso_unit_grants", "user_id", false},
		{"non-btree", "CREATE INDEX idx ON public.sso_unit_grants USING hash (user_id)", "sso_unit_grants", "user_id", false},
		{"descending", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id DESC)", "sso_unit_grants", "user_id", false},
		{"collate", `CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id COLLATE "C")`, "sso_unit_grants", "user_id", false},
		{"trailing-modifier", "CREATE INDEX idx ON sso_unit_grants(user_id) DESC", "sso_unit_grants", "user_id", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unitGrantIndexMatches(tc.definition, tc.table, tc.column); got != tc.want {
				t.Fatalf("unitGrantIndexMatches(%q, %q, %q) = %v, want %v", tc.definition, tc.table, tc.column, got, tc.want)
			}
		})
	}
	expected := map[string]string{
		"idx_sso_unit_grants_user": "user_id",
		"idx_sso_unit_grants_unit": "unit_id",
	}
	actual := unitGrantSchemaExpectations["sso_unit_grants"].Indexes
	if len(actual) != len(expected) {
		t.Fatalf("grant indexes = %v, want %v", actual, expected)
	}
	for name, column := range expected {
		if actual[name] != column {
			t.Fatalf("grant index %s = %q, want %q", name, actual[name], column)
		}
		for _, definition := range []string{
			"CREATE INDEX " + name + " ON sso_unit_grants(" + column + ")",
			"CREATE INDEX " + name + " ON public.sso_unit_grants USING btree (" + column + ")",
			`CREATE INDEX "` + name + `" ON "tenant_one"."sso_unit_grants" USING btree ("` + column + `")`,
		} {
			if !unitGrantIndexMatches(definition, "sso_unit_grants", column) {
				t.Fatalf("grant index %s definition rejected: %q", name, definition)
			}
		}
	}
}
