package orgunit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	sqlite3 "github.com/mattn/go-sqlite3"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func testSSOGrantStalePathAfterMove(t *testing.T, engine string) {
	t.Helper()
	env := newGrantTestEnv(t, engine)
	env.store.SetTenancyEnabled(true)
	env.seedOrg("org-a", "active")
	for _, userID := range []string{"stale", "parent", "self", "manual"} {
		env.seedUser(userID, "org-a", "active")
	}
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	branchA := env.insertUnit("org-a", root.ID, KindStandard, "", "A")
	branchB := env.insertUnit("org-a", root.ID, KindStandard, "", "B")
	dest := env.insertUnit("org-a", branchA.ID, KindStandard, "", "Destination")
	stalePath := dest.Path
	if err := env.store.SetMember(env.ctx, &Member{
		UnitID: dest.ID, UserID: "manual", Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("seed manual viewer: %v", err)
	}
	env.seedBinding("binding-a", "organization", "org-a", 1, true)
	verified := env.now.Add(-time.Hour)
	validUntil := env.now.Add(6 * time.Hour)
	specs := []struct {
		userID string
		linkID string
		unitID string
		role   string
	}{
		{userID: "stale", linkID: "link-stale", unitID: branchA.ID, role: "maintainer"},
		{userID: "parent", linkID: "link-parent", unitID: branchB.ID, role: "maintainer"},
		{userID: "self", linkID: "link-self", unitID: dest.ID, role: "maintainer"},
	}
	for _, spec := range specs {
		env.seedLink(spec.linkID, "binding-a", spec.userID)
		env.seedGeneration(spec.userID, 1)
		env.seedAuthority(spec.linkID, "binding-a", 1, 1, 1, verified, &validUntil)
		env.seedGrants(spec.linkID, UnitGrant{
			BindingID: "binding-a", LinkID: spec.linkID, RuleID: "rule", UserID: spec.userID,
			OrgID: "org-a", ScopeKind: "organization", UnitID: spec.unitID, Role: spec.role,
			BindingRevision: 1, LinkGeneration: 1,
		})
	}
	svc := NewService(env.store, nil)
	if err := svc.Move(env.ctx, dest.ID, branchB.ID); err != nil {
		t.Fatalf("move destination: %v", err)
	}
	moved, err := env.store.Get(env.ctx, dest.ID)
	if err != nil || moved.Path == stalePath {
		t.Fatalf("destination after move = %+v err=%v, stale path %q", moved, err, stalePath)
	}

	assertDirect := func(userID, want string) {
		t.Helper()
		rolesA, errA := env.store.ancestorRolesForPlacement(env.ctx, userID, stalePath, "org-a")
		rolesB, errB := env.store.AncestorRoles(env.ctx, userID, stalePath)
		for _, roles := range [][]string{mustRoles(t, rolesA, errA), mustRoles(t, rolesB, errB)} {
			if got := strongest(roles); got != want {
				t.Fatalf("direct stale-path role for %s = %q, want %q", userID, got, want)
			}
		}
		if got, err := svc.InheritedRoleForWorkspace(env.ctx, userID, dest.ID, "org-a"); err != nil || got != want {
			t.Fatalf("service direct role for %s = %q err=%v, want %q", userID, got, err, want)
		}
	}
	assertDirect("stale", "")
	assertDirect("manual", "viewer")
	assertDirect("parent", "maintainer")
	assertDirect("self", "maintainer")

	assertBulk := func(userID, want string) {
		t.Helper()
		roles, err := svc.InheritedRolesForWorkspaces(env.ctx, userID,
			[]string{"ws-" + userID}, []string{dest.ID}, []string{"org-a"})
		if err != nil {
			t.Fatalf("bulk roles for %s: %v", userID, err)
		}
		if got := roles["ws-"+userID]; got != want {
			t.Fatalf("bulk role for %s = %q, want %q", userID, got, want)
		}
	}
	assertBulk("stale", "")
	assertBulk("manual", "viewer")
	assertBulk("parent", "maintainer")
	assertBulk("self", "maintainer")

	wantReaders := map[string]bool{"manual": true, "parent": true, "self": true}
	staleReaders, staleErr := env.store.ancestorMemberIDsForPlacement(env.ctx, stalePath, "org-a")
	legacyReaders, legacyErr := env.store.AncestorMemberIDs(env.ctx, stalePath)
	serviceReaders, serviceErr := svc.UnitReadersForWorkspace(env.ctx, dest.ID, "org-a")
	for label, readers := range map[string][]string{
		"stale-path": mustReaderIDs(t, staleReaders, staleErr),
		"legacy":     mustReaderIDs(t, legacyReaders, legacyErr),
		"service":    mustReaderIDs(t, serviceReaders, serviceErr),
	} {
		if len(readers) != len(wantReaders) {
			t.Fatalf("%s readers = %v, want %v", label, readers, wantReaders)
		}
		for _, reader := range readers {
			if !wantReaders[reader] {
				t.Fatalf("%s readers = %v, unexpected %s", label, readers, reader)
			}
		}
	}

	units, err := env.store.loadUnitTreeNodes(env.ctx, []string{dest.ID})
	if err != nil {
		t.Fatalf("load destination tree: %v", err)
	}
	current := managedPlacement{provided: true, workspaceOrgID: "org-a", unitID: dest.ID, unitPath: moved.Path}
	if !validManagedDestination("org-a", dest.ID, current, units) {
		t.Fatal("current placement rejected self target")
	}
	if !validManagedDestination("org-a", branchB.ID, current, units) {
		t.Fatal("current placement rejected parent target")
	}
	if validManagedDestination("org-a", branchA.ID, current, units) {
		t.Fatal("current placement admitted old-parent target")
	}
	stalePlacement := current
	stalePlacement.unitPath = stalePath
	if validManagedDestination("org-a", branchA.ID, stalePlacement, units) ||
		validManagedDestination("org-a", dest.ID, stalePlacement, units) {
		t.Fatal("stale placement path was accepted")
	}
	malformed := current
	malformed.unitPath = ""
	if validManagedDestination("org-a", dest.ID, malformed, units) {
		t.Fatal("empty placement path was accepted")
	}
	unknownUnits := make(map[string]unitNode, len(units))
	for id, node := range units {
		unknownUnits[id] = node
	}
	bad := unknownUnits[dest.ID]
	bad.Kind = Kind("unknown")
	unknownUnits[dest.ID] = bad
	if validManagedDestination("org-a", dest.ID, current, unknownUnits) {
		t.Fatal("unknown unit kind was accepted")
	}
}

func mustRoles(t *testing.T, roles []string, err error) []string {
	t.Helper()
	if err != nil {
		t.Fatalf("roles: %v", err)
	}
	return roles
}

func mustReaderIDs(t *testing.T, readers []string, err error) []string {
	t.Helper()
	if err != nil {
		t.Fatalf("readers: %v", err)
	}
	return readers
}

type grantQueryCounter struct {
	queries atomic.Int64
}

func (c *grantQueryCounter) reset() { c.queries.Store(0) }

type grantCountingConnector struct {
	dsn    string
	counts *grantQueryCounter
}

func (c grantCountingConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := (&sqlite3.SQLiteDriver{}).Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &grantCountingConn{Conn: conn, counts: c.counts}, nil
}

func (c grantCountingConnector) Driver() driver.Driver { return &sqlite3.SQLiteDriver{} }

type grantCountingConn struct {
	driver.Conn
	counts *grantQueryCounter
}

func (c *grantCountingConn) QueryContext(
	ctx context.Context, query string, args []driver.NamedValue,
) (driver.Rows, error) {
	c.counts.queries.Add(1)
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, fmt.Errorf("counting SQLite connection lacks QueryContext")
	}
	return queryer.QueryContext(ctx, query, args)
}

func newGrantCountingEnv(t *testing.T) (*grantTestEnv, *grantQueryCounter) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "grant-count.db")
	writerRaw, err := db.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open sqlite writer: %v", err)
	}
	writer := sqlx.NewDb(writerRaw, "sqlite3")
	counts := &grantQueryCounter{}
	readerDSN := fmt.Sprintf("file:%s?_foreign_keys=on&mode=ro&_busy_timeout=5000", path)
	readerRaw := sql.OpenDB(grantCountingConnector{dsn: readerDSN, counts: counts})
	readerRaw.SetMaxOpenConns(1)
	readerRaw.SetMaxIdleConns(1)
	reader := sqlx.NewDb(readerRaw, "sqlite3")
	t.Cleanup(func() {
		_ = readerRaw.Close()
		_ = writerRaw.Close()
	})
	pool := db.NewPool(writer, reader)
	if _, cleanup, err := userstore.Provide(writer, writer); err != nil {
		t.Fatalf("user store: %v", err)
	} else if cleanup != nil {
		t.Cleanup(func() { _ = cleanup() })
	}
	if _, err := org.NewStore(pool); err != nil {
		t.Fatalf("org store: %v", err)
	}
	if _, err := authstore.NewWithLatestSSOSchema(writer, writer); err != nil {
		t.Fatalf("auth store: %v", err)
	}
	store, err := NewStoreWithLatestSSOGrantSchema(pool)
	if err != nil {
		t.Fatalf("org unit store: %v", err)
	}
	env := &grantTestEnv{
		t: t, ctx: context.Background(), engine: "sqlite", db: writer, pool: pool, store: store,
		now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC),
	}
	env.exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`)
	store.SetAuthEnabled(true)
	store.SetValidatedSSOMode(true)
	store.SetNow(func() time.Time { return env.now })
	return env, counts
}

func testManagedWorkspaceBatchQueryBound(t *testing.T) {
	t.Helper()
	env, counts := newGrantCountingEnv(t)
	env.store.SetTenancyEnabled(true)
	env.seedOrg("org-a", "active")
	env.seedUser("ada", "org-a", "active")
	root := env.insertUnit("org-a", "", KindRoot, "", "Org A")
	branch := env.insertUnit("org-a", root.ID, KindStandard, "", "Branch")
	env.seedBinding("binding-a", "organization", "org-a", 1, true)
	env.seedLink("link-a", "binding-a", "ada")
	env.seedGeneration("ada", 1)
	verified := env.now.Add(-time.Hour)
	validUntil := env.now.Add(6 * time.Hour)
	env.seedAuthority("link-a", "binding-a", 1, 1, 1, verified, &validUntil)
	env.seedGrants("link-a", UnitGrant{
		BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "ada",
		OrgID: "org-a", ScopeKind: "organization", UnitID: branch.ID, Role: "maintainer",
		BindingRevision: 1, LinkGeneration: 1,
	})
	units := make([]*Unit, 0, 24)
	for index := range 24 {
		units = append(units, env.insertUnit("org-a", branch.ID, KindStandard, "", fmt.Sprintf("Child %d", index)))
	}
	query := func(ids []string) (map[string]string, int64) {
		t.Helper()
		workspaces := make([]string, len(ids))
		workspaceOrgs := make([]string, len(ids))
		for index := range ids {
			workspaces[index] = fmt.Sprintf("ws-%d", index)
			workspaceOrgs[index] = "org-a"
		}
		counts.reset()
		roles, err := env.store.inheritedRolesForWorkspaces(env.ctx, "ada", workspaces, ids, workspaceOrgs)
		if err != nil {
			t.Fatalf("inherited roles: %v", err)
		}
		for workspaceID, role := range roles {
			if role != "maintainer" {
				t.Fatalf("workspace %s role = %q, want maintainer", workspaceID, role)
			}
		}
		if len(roles) != len(ids) {
			t.Fatalf("roles = %v, want %d entries", roles, len(ids))
		}
		return roles, counts.queries.Load()
	}
	_, oneQueries := query([]string{units[0].ID})
	manyIDs := make([]string, len(units))
	for index, unit := range units {
		manyIDs[index] = unit.ID
	}
	_, manyQueries := query(manyIDs)
	if oneQueries != manyQueries {
		t.Fatalf("bulk managed queries = %d for one workspace, %d for %d workspaces", oneQueries, manyQueries, len(units))
	}
	if manyQueries > 3 {
		t.Fatalf("bulk managed queries = %d, want at most 3", manyQueries)
	}
}
