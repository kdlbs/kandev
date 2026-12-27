package backendapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func TestSSOUnitGrantWorkspaceAccess(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			t.Run("workspace-entry-points", func(t *testing.T) { testSSOUnitGrantWorkspaceEntryPoints(t, engine) })
			t.Run("tenant-delete", func(t *testing.T) { testSSOUnitGrantTenantDelete(t, engine) })
		})
	}
}

type unitGrantHostFixture struct {
	t       *testing.T
	ctx     context.Context
	engine  string
	db      *sqlx.DB
	pool    *db.Pool
	harness bootStateTestHarness
	orgs    *org.Store
	units   *orgunit.Service
	now     time.Time
}

func newUnitGrantHostFixture(t *testing.T, engine string, tenancy bool) *unitGrantHostFixture {
	t.Helper()
	var harness bootStateTestHarness
	if engine == "postgres" {
		database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		harness = newBootStateTestHarnessWithDB(t, database)
	} else {
		harness = newBootStateTestHarness(t)
	}
	ctx := context.Background()
	pool := db.NewPool(harness.db, harness.db)
	orgs, err := org.NewStore(pool)
	if err != nil {
		t.Fatalf("org store: %v", err)
	}
	if _, err := authstore.NewWithLatestSSOSchema(harness.db, harness.db); err != nil {
		t.Fatalf("auth store: %v", err)
	}
	unitStore, err := orgunit.NewStoreWithLatestSSOGrantSchema(pool)
	if err != nil {
		t.Fatalf("org unit store: %v", err)
	}
	fixture := &unitGrantHostFixture{
		t: t, ctx: ctx, engine: engine, db: harness.db, pool: pool, harness: harness, orgs: orgs,
		units: orgunit.NewService(unitStore, nil),
		now:   time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC),
	}
	fixture.units.SetWorkspaceCounter(harness.taskRepo)
	fixture.units.SetAuthEnabled(true)
	fixture.units.SetTenancyEnabled(tenancy)
	fixture.units.SetNow(func() time.Time { return fixture.now })
	harness.taskSvc.SetUnitPlacer(fixture.units)
	harness.taskSvc.SetUnitReach(fixture.units)
	harness.taskSvc.SetUserDirectory(newUserDirectoryAdapter(harness.accountRepo))
	harness.taskSvc.SetUserOrgResolver(func(ctx context.Context, userID string) (string, error) {
		user, err := harness.accountRepo.GetUser(ctx, userID)
		if err != nil {
			return "", err
		}
		return user.OrgID, nil
	})
	taskservice.SetTenancyEnforced(tenancy)
	t.Cleanup(func() { taskservice.SetTenancyEnforced(false) })
	fixture.exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`)
	unitStore.SetValidatedSSOMode(true)
	return fixture
}

func (f *unitGrantHostFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.ctx, f.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("exec %s: %v", query, err)
	}
}

func (f *unitGrantHostFixture) createOrg(id, status string) *org.Org {
	f.t.Helper()
	f.exec(`INSERT INTO orgs (id, name, slug, status, is_default, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, id, id, id, status, f.now, f.now)
	orgRow, err := f.orgs.Get(f.ctx, id)
	if err != nil {
		f.t.Fatalf("get org %s: %v", id, err)
	}
	return orgRow
}

func (f *unitGrantHostFixture) createUser(id, orgID, role, status string) {
	f.t.Helper()
	user := &usermodels.User{
		ID: id, Email: id + "@example.test", DisplayName: id, Role: role, Status: status, OrgID: orgID,
	}
	if err := f.harness.accountRepo.CreateUser(f.ctx, user); err != nil {
		f.t.Fatalf("create user %s: %v", id, err)
	}
}

func (f *unitGrantHostFixture) createUnit(orgID, parentID string, kind orgunit.Kind, owner, name string) *orgunit.Unit {
	f.t.Helper()
	unit, err := f.units.Store().Insert(f.ctx, &orgunit.Unit{
		OrgID: orgID, ParentID: parentID, Kind: kind, OwnerUserID: owner, Name: name,
	})
	if err != nil {
		f.t.Fatalf("create unit %s: %v", name, err)
	}
	return unit
}

func (f *unitGrantHostFixture) seedBinding(id, scopeKind, orgID string, revision int64) {
	f.t.Helper()
	f.exec(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id, group_claim,
		 default_role, admission_domains_json, admission_groups_json, role_rules_json, client_secret_ref,
		 org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES (?, ?, ?, 'https://idp.example', 'https://idp.example/auth', 'https://kandev.example', 'client',
		 'groups', 'member', '["example.test"]', '[]', '[]', 'secret-ref', ?, ?, 'sha256:digest', ?, TRUE, ?, ?)`,
		id, "plugin-"+id, "provider-"+id, orgID, scopeKind, revision, f.now, f.now)
	f.exec(`INSERT INTO auth_sso_binding_revisions (binding_id, revision, config_sha256, approved_digest, coverage_sha256, created_at)
		VALUES (?, ?, 'config-digest', 'approved-digest', ?, ?)`, id, revision, authstore.SSOCoverageSHA256(nil, nil), f.now)
}

func (f *unitGrantHostFixture) seedLink(id, bindingID, userID string) {
	f.t.Helper()
	f.exec(`INSERT INTO auth_sso_links (id, binding_id, issuer, subject, user_id, mapped_org_admin, credential_provenance, created_at)
		VALUES (?, ?, 'https://idp.example', ?, ?, FALSE, 'sso', ?)`, id, bindingID, "subject-"+id, userID, f.now)
}

func (f *unitGrantHostFixture) seedManaged(bindingID, linkID, userID, orgID, scopeKind string, revision, linkGen, userGen int64, verifiedAt time.Time, validUntil *time.Time, grants ...orgunit.UnitGrant) {
	f.t.Helper()
	err := authstore.WithAuthMutation(f.ctx, f.db, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(f.ctx, tx.Rebind(`UPDATE auth_sso_links SET link_generation = ? WHERE id = ?`),
			linkGen, linkID); err != nil {
			return err
		}
		if err := orgunit.SetUserGrantGenerationInTransaction(f.ctx, tx, userID, userGen); err != nil {
			return err
		}
		if err := orgunit.SetUnitLinkAuthorityInTransaction(f.ctx, tx, &orgunit.UnitLinkAuthority{
			LinkID: linkID, BindingID: bindingID, BindingRevision: revision,
			VerifiedAt: verifiedAt, ValidUntil: validUntil, LinkGeneration: linkGen, UserGeneration: userGen,
		}); err != nil {
			return err
		}
		return orgunit.ReplaceLinkGrantsInTransaction(f.ctx, tx, linkID, grants)
	})
	if err != nil {
		f.t.Fatalf("seed managed authority: %v", err)
	}
}

func (f *unitGrantHostFixture) createWorkspace(id, ownerID, orgID, unitID string) *taskmodels.Workspace {
	f.t.Helper()
	workspace := &taskmodels.Workspace{ID: id, Name: id, OwnerID: ownerID, OrgID: orgID, UnitID: unitID}
	if err := f.harness.taskRepo.CreateWorkspace(f.ctx, workspace); err != nil {
		f.t.Fatalf("create workspace %s: %v", id, err)
	}
	return workspace
}

func (f *unitGrantHostFixture) identityCtx(userID, orgID, role string, mappedAdmin bool) context.Context {
	return authn.WithIdentity(f.ctx, authn.Identity{
		UserID: userID, Role: authn.Role(role), OrgID: orgID, MappedOrgAdmin: mappedAdmin,
	})
}

func (f *unitGrantHostFixture) mustNotRead(ctx context.Context, workspaceID string) {
	f.t.Helper()
	if _, err := f.harness.taskSvc.GetWorkspace(ctx, workspaceID); !errors.Is(err, taskrepo.ErrWorkspaceNotFound) {
		f.t.Fatalf("GetWorkspace(%s) = %v, want ErrWorkspaceNotFound", workspaceID, err)
	}
}

func testSSOUnitGrantWorkspaceEntryPoints(t *testing.T, engine string) {
	fixture := newUnitGrantHostFixture(t, engine, true)
	fixture.createOrg("org-a", "active")
	fixture.createOrg("org-b", "suspended")
	fixture.createOrg("org-c", "suspended")
	fixture.createUser("owner", "org-a", usermodels.RoleAdmin, usermodels.StatusActive)
	fixture.createUser("maint", "org-a", usermodels.RoleMember, usermodels.StatusActive)
	fixture.createUser("direct", "org-a", usermodels.RoleMember, usermodels.StatusActive)
	fixture.createUser("org-admin", "org-a", usermodels.RoleAdmin, usermodels.StatusActive)
	fixture.createUser("disabled", "org-a", usermodels.RoleMember, usermodels.StatusDisabled)
	fixture.createUser("foreign", "org-b", usermodels.RoleMember, usermodels.StatusActive)
	fixture.createUser("suspended", "org-c", usermodels.RoleMember, usermodels.StatusActive)
	rootA := fixture.createUnit("org-a", "", orgunit.KindRoot, "", "Org A")
	shared := fixture.createUnit("org-a", rootA.ID, orgunit.KindStandard, "", "Shared")
	child := fixture.createUnit("org-a", shared.ID, orgunit.KindStandard, "", "Child")
	sibling := fixture.createUnit("org-a", rootA.ID, orgunit.KindStandard, "", "Sibling")
	personal := fixture.createUnit("org-a", rootA.ID, orgunit.KindPersonal, "owner", "Owner personal")
	personalChild := fixture.createUnit("org-a", personal.ID, orgunit.KindStandard, "", "Under personal")
	rootB := fixture.createUnit("org-b", "", orgunit.KindRoot, "", "Org B")
	foreignUnit := fixture.createUnit("org-b", rootB.ID, orgunit.KindStandard, "", "Foreign")
	rootC := fixture.createUnit("org-c", "", orgunit.KindRoot, "", "Org C")
	suspendedUnit := fixture.createUnit("org-c", rootC.ID, orgunit.KindStandard, "", "Suspended")
	wsRoot := fixture.createWorkspace("ws-root", "owner", "org-a", rootA.ID)
	wsShared := fixture.createWorkspace("ws-shared", "owner", "org-a", shared.ID)
	wsChild := fixture.createWorkspace("ws-child", "owner", "org-a", child.ID)
	wsSibling := fixture.createWorkspace("ws-sibling", "owner", "org-a", sibling.ID)
	wsPersonal := fixture.createWorkspace("ws-personal", "owner", "org-a", personal.ID)
	wsPersonalChild := fixture.createWorkspace("ws-personal-child", "owner", "org-a", personalChild.ID)
	wsForeign := fixture.createWorkspace("ws-foreign", "foreign", "org-b", foreignUnit.ID)
	wsSuspended := fixture.createWorkspace("ws-suspended", "owner", "org-c", suspendedUnit.ID)
	forged := fixture.createWorkspace("ws-forged", "owner", "org-a", foreignUnit.ID)
	if err := fixture.harness.taskRepo.UpsertWorkspaceMember(fixture.ctx, &taskmodels.WorkspaceMember{
		WorkspaceID: wsShared.ID, UserID: "direct", Role: "collaborator", AddedBy: "owner",
	}); err != nil {
		t.Fatalf("seed direct collaborator: %v", err)
	}
	if err := fixture.units.Store().SetMember(fixture.ctx, &orgunit.Member{
		UnitID: shared.ID, UserID: "maint", Role: "viewer", AddedBy: "manual-actor",
	}); err != nil {
		t.Fatalf("seed manual viewer: %v", err)
	}
	fixture.seedBinding("binding-a", "organization", "org-a", 1)
	fixture.seedBinding("binding-c", "organization", "org-c", 1)
	fixture.seedLink("link-a", "binding-a", "maint")
	fixture.seedLink("link-c", "binding-c", "suspended")
	validUntil := fixture.now.Add(7 * time.Hour)
	fixture.seedManaged("binding-a", "link-a", "maint", "org-a", "organization", 1, 1, 1,
		fixture.now.Add(-time.Hour), &validUntil,
		orgunit.UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "rule-1", UserID: "maint", OrgID: "org-a", ScopeKind: "organization", UnitID: shared.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1},
	)
	fixture.seedManaged("binding-c", "link-c", "suspended", "org-c", "organization", 1, 1, 1,
		fixture.now.Add(-time.Hour), &validUntil,
		orgunit.UnitGrant{BindingID: "binding-c", LinkID: "link-c", RuleID: "rule-c", UserID: "suspended", OrgID: "org-c", ScopeKind: "organization", UnitID: suspendedUnit.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1},
	)
	maintCtx := fixture.identityCtx("maint", "org-a", string(authn.RoleMember), false)
	ownerCtx := fixture.identityCtx("owner", "org-a", string(authn.RoleAdmin), false)
	adminOnlyCtx := fixture.identityCtx("org-admin", "org-a", string(authn.RoleAdmin), true)
	directCtx := fixture.identityCtx("direct", "org-a", string(authn.RoleMember), false)
	foreignCtx := fixture.identityCtx("foreign", "org-b", string(authn.RoleMember), false)
	suspendedCtx := fixture.identityCtx("suspended", "org-c", string(authn.RoleMember), false)

	if _, err := fixture.harness.taskSvc.GetWorkspace(maintCtx, wsShared.ID); err != nil {
		t.Fatalf("managed workspace detail: %v", err)
	}
	if _, err := fixture.harness.taskSvc.GetWorkspace(maintCtx, wsChild.ID); err != nil {
		t.Fatalf("managed child detail: %v", err)
	}
	fixture.mustNotRead(maintCtx, wsRoot.ID)
	fixture.mustNotRead(maintCtx, wsSibling.ID)
	fixture.mustNotRead(maintCtx, wsPersonal.ID)
	fixture.mustNotRead(maintCtx, wsPersonalChild.ID)
	fixture.mustNotRead(maintCtx, wsForeign.ID)
	fixture.mustNotRead(maintCtx, wsSuspended.ID)
	fixture.mustNotRead(maintCtx, forged.ID)
	fixture.mustNotRead(foreignCtx, wsShared.ID)
	fixture.mustNotRead(suspendedCtx, wsSuspended.ID)
	fixture.mustNotRead(suspendedCtx, wsShared.ID)
	if got, err := fixture.units.InheritedRoleForWorkspace(maintCtx, "maint", shared.ID, "org-b"); err != nil || got != "viewer" {
		t.Fatalf("mismatched workspace placement role = %q err=%v, want only the independent manual viewer", got, err)
	}
	if got, err := fixture.units.InheritedRoleForWorkspace(maintCtx, "maint", shared.ID, "org-a"); err != nil || got != "maintainer" {
		t.Fatalf("matching workspace placement role = %q err=%v, want maintainer", got, err)
	}
	visible, err := fixture.harness.taskSvc.ListWorkspaces(maintCtx)
	if err != nil {
		t.Fatalf("list managed workspaces: %v", err)
	}
	visibleIDs := map[string]bool{}
	for _, workspace := range visible {
		visibleIDs[workspace.ID] = true
	}
	if !visibleIDs[wsShared.ID] || !visibleIDs[wsChild.ID] || visibleIDs[wsRoot.ID] || visibleIDs[wsSibling.ID] || visibleIDs[wsPersonal.ID] || visibleIDs[wsPersonalChild.ID] || visibleIDs[wsForeign.ID] || visibleIDs[wsSuspended.ID] || visibleIDs[forged.ID] {
		t.Fatalf("managed workspace list = %v", visibleIDs)
	}
	projection := fixture.harness.taskSvc.ProjectWorkspaceAccess(maintCtx, []*taskmodels.Workspace{wsShared, wsChild, wsSibling, wsPersonal})
	for _, id := range []string{wsShared.ID, wsChild.ID} {
		decision := projection.Decision(id)
		if decision.Role != authz.WorkspaceRoleMaintainer || !decision.Has(authz.ScopeWorkspaceConfigure) || decision.Has(authz.ScopeWorkspaceManage) || decision.Has(authz.ScopeSecretManage) || decision.Has(authz.ScopeMemberManage) {
			t.Fatalf("managed projection for %s = %+v", id, decision)
		}
	}
	if projection.Decision(wsSibling.ID).CanRead() || projection.Decision(wsPersonal.ID).CanRead() {
		t.Fatal("managed projection leaked sibling or personal workspace")
	}
	members, err := fixture.units.Store().ListMembers(fixture.ctx, shared.ID)
	if err != nil {
		t.Fatalf("unit list members: %v", err)
	}
	foundManualMetadata := false
	for _, member := range members {
		if member.UserID == "maint" {
			if member.Role != "maintainer" || member.AddedBy != "manual-actor" {
				t.Fatalf("effective unit member = %+v", member)
			}
			foundManualMetadata = true
		}
	}
	if !foundManualMetadata {
		t.Fatalf("managed member missing from unit list: %+v", members)
	}
	assignees, err := fixture.harness.taskSvc.ListTaskAssignees(ownerCtx, wsShared.ID)
	if err != nil {
		t.Fatalf("eligible assignees: %v", err)
	}
	if !directoryHas(assignees, "maint") || directoryHas(assignees, "disabled") || directoryHas(assignees, "foreign") || directoryHas(assignees, "suspended") {
		t.Fatalf("eligible assignees = %+v, want maint without disabled/foreign/suspended", assignees)
	}
	siblingAssignees, err := fixture.harness.taskSvc.ListTaskAssignees(ownerCtx, wsSibling.ID)
	if err != nil {
		t.Fatalf("sibling assignees: %v", err)
	}
	if directoryHas(siblingAssignees, "maint") {
		t.Fatalf("sibling assignees leaked maint: %+v", siblingAssignees)
	}
	readers, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsShared.ID)
	if err != nil {
		t.Fatalf("workspace readers: %v", err)
	}
	if !stringSetHas(readers, "maint") || !stringSetHas(readers, "direct") || stringSetHas(readers, "foreign") || stringSetHas(readers, "suspended") {
		t.Fatalf("workspace readers = %v, want maint and direct without foreign/suspended", readers)
	}
	siblingReaders, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsSibling.ID)
	if err != nil {
		t.Fatalf("sibling readers: %v", err)
	}
	if stringSetHas(siblingReaders, "maint") {
		t.Fatalf("sibling readers leaked maint: %v", siblingReaders)
	}
	suspendedReaders, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsSuspended.ID)
	if err != nil {
		t.Fatalf("suspended readers: %v", err)
	}
	if stringSetHas(suspendedReaders, "suspended") {
		t.Fatalf("suspended tenant readers leaked managed authority: %v", suspendedReaders)
	}
	// Author a team workflow as the managed maintainer, then deny owner-only actions.
	if _, err := fixture.harness.taskSvc.CreateWorkflow(maintCtx, &taskservice.CreateWorkflowRequest{
		WorkspaceID: wsShared.ID, Name: "Managed team workflow",
	}); err != nil {
		t.Fatalf("managed workflow authoring: %v", err)
	}
	if err := fixture.harness.taskSvc.DeleteWorkspace(maintCtx, wsShared.ID); !taskservice.IsForbidden(err) {
		t.Fatalf("managed delete workspace = %v, want forbidden", err)
	}
	if err := fixture.harness.taskSvc.TransferWorkspaceOwnership(maintCtx, wsShared.ID, "direct"); !taskservice.IsForbidden(err) {
		t.Fatalf("managed transfer ownership = %v, want forbidden", err)
	}
	if _, err := fixture.harness.taskSvc.UpdateWorkspace(maintCtx, wsShared.ID, &taskservice.UpdateWorkspaceRequest{UnitID: &sibling.ID}); !taskservice.IsForbidden(err) {
		t.Fatalf("managed workspace move = %v, want forbidden", err)
	}
	if workspace, err := fixture.harness.taskRepo.GetWorkspace(fixture.ctx, wsShared.ID); err != nil || workspace.OwnerID != "owner" || workspace.UnitID != shared.ID {
		t.Fatalf("protected write changed workspace: %+v err=%v", workspace, err)
	}
	// Org admin alone supplies no workspace reach.
	fixture.mustNotRead(adminOnlyCtx, wsShared.ID)
	adminVisible, err := fixture.harness.taskSvc.ListWorkspaces(adminOnlyCtx)
	if err != nil {
		t.Fatalf("admin workspace list: %v", err)
	}
	for _, workspace := range adminVisible {
		if workspace.ID == wsShared.ID || workspace.ID == wsChild.ID {
			t.Fatalf("org admin reached workspace %s", workspace.ID)
		}
	}
	// Future descendants inherit the managed maintainer role.
	future := fixture.createUnit("org-a", shared.ID, orgunit.KindStandard, "", "Future")
	wsFuture := fixture.createWorkspace("ws-future", "owner", "org-a", future.ID)
	if _, err := fixture.harness.taskSvc.GetWorkspace(maintCtx, wsFuture.ID); err != nil {
		t.Fatalf("future descendant detail: %v", err)
	}
	if readers, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsFuture.ID); err != nil || !stringSetHas(readers, "maint") {
		t.Fatalf("future descendant readers = %v err=%v", readers, err)
	}
	// Moving a workspace and a subtree out removes the inherited managed path.
	if _, err := fixture.harness.taskSvc.UpdateWorkspace(ownerCtx, wsChild.ID, &taskservice.UpdateWorkspaceRequest{UnitID: &sibling.ID}); err != nil {
		t.Fatalf("owner move workspace: %v", err)
	}
	fixture.mustNotRead(maintCtx, wsChild.ID)
	if readers, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsChild.ID); err != nil || stringSetHas(readers, "maint") {
		t.Fatalf("moved workspace readers = %v err=%v", readers, err)
	}
	branch := fixture.createUnit("org-a", shared.ID, orgunit.KindStandard, "", "Branch")
	leaf := fixture.createUnit("org-a", branch.ID, orgunit.KindStandard, "", "Leaf")
	wsLeaf := fixture.createWorkspace("ws-leaf", "owner", "org-a", leaf.ID)
	if _, err := fixture.harness.taskSvc.GetWorkspace(maintCtx, wsLeaf.ID); err != nil {
		t.Fatalf("leaf detail before move: %v", err)
	}
	if err := fixture.units.Move(fixture.ctx, branch.ID, sibling.ID); err != nil {
		t.Fatalf("move subtree: %v", err)
	}
	fixture.mustNotRead(maintCtx, wsLeaf.ID)
	if readers, err := fixture.harness.taskSvc.WorkspaceReaderIDs(fixture.ctx, wsLeaf.ID); err != nil || stringSetHas(readers, "maint") {
		t.Fatalf("moved subtree readers = %v err=%v", readers, err)
	}
	// Source loss exposes the independent manual viewer and preserves the direct collaborator.
	if err := authstore.WithAuthMutation(fixture.ctx, fixture.db, func(tx *sqlx.Tx) error {
		return orgunit.DeleteLinkGrantsInTransaction(fixture.ctx, tx, "link-a")
	}); err != nil {
		t.Fatalf("remove managed source: %v", err)
	}
	if _, err := fixture.harness.taskSvc.GetWorkspace(maintCtx, wsShared.ID); err != nil {
		t.Fatalf("manual viewer lost workspace after managed loss: %v", err)
	}
	projection = fixture.harness.taskSvc.ProjectWorkspaceAccess(maintCtx, []*taskmodels.Workspace{wsShared})
	if got := projection.Decision(wsShared.ID).Role; got != authz.WorkspaceRoleViewer {
		t.Fatalf("role after managed loss = %q, want viewer", got)
	}
	if _, err := fixture.harness.taskSvc.CreateWorkflow(maintCtx, &taskservice.CreateWorkflowRequest{WorkspaceID: wsShared.ID, Name: "Denied after loss"}); !taskservice.IsForbidden(err) {
		t.Fatalf("viewer workflow authoring = %v, want forbidden", err)
	}
	if _, err := fixture.harness.taskSvc.GetWorkspace(directCtx, wsShared.ID); err != nil {
		t.Fatalf("direct collaborator lost workspace: %v", err)
	}
	directProjection := fixture.harness.taskSvc.ProjectWorkspaceAccess(directCtx, []*taskmodels.Workspace{wsShared})
	if got := directProjection.Decision(wsShared.ID).Role; got != authz.WorkspaceRoleCollaborator {
		t.Fatalf("direct collaborator role = %q, want collaborator", got)
	}
	testSSOUnitGrantInstanceWorkspaceScope(t, engine)
}

func testSSOUnitGrantInstanceWorkspaceScope(t *testing.T, engine string) {
	fixture := newUnitGrantHostFixture(t, engine, false)
	fixture.createOrg("org-a", "active")
	fixture.createUser("owner", "org-a", usermodels.RoleAdmin, usermodels.StatusActive)
	fixture.createUser("maint", "org-a", usermodels.RoleMember, usermodels.StatusActive)
	root := fixture.createUnit("", "", orgunit.KindRoot, "", "Global")
	shared := fixture.createUnit("", root.ID, orgunit.KindStandard, "", "Shared")
	tenantRoot := fixture.createUnit("org-a", "", orgunit.KindRoot, "", "Org A")
	tenantShared := fixture.createUnit("org-a", tenantRoot.ID, orgunit.KindStandard, "", "Tenant shared")
	wsShared := fixture.createWorkspace("ws-instance", "owner", "", shared.ID)
	wsTenant := fixture.createWorkspace("ws-tenant", "owner", "org-a", tenantShared.ID)
	fixture.seedBinding("binding-i", "instance", "", 1)
	fixture.seedLink("link-i", "binding-i", "maint")
	validUntil := fixture.now.Add(time.Hour)
	fixture.seedManaged("binding-i", "link-i", "maint", "", "instance", 1, 1, 1,
		fixture.now, &validUntil,
		orgunit.UnitGrant{BindingID: "binding-i", LinkID: "link-i", RuleID: "ri", UserID: "maint", OrgID: "", ScopeKind: "instance", UnitID: shared.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1},
	)
	ctx := fixture.identityCtx("maint", "org-a", string(authn.RoleMember), false)
	if _, err := fixture.harness.taskSvc.GetWorkspace(ctx, wsShared.ID); err != nil {
		t.Fatalf("instance scope workspace detail: %v", err)
	}
	fixture.mustNotRead(ctx, wsTenant.ID)
	visible, err := fixture.harness.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		t.Fatalf("instance scope list: %v", err)
	}
	for _, workspace := range visible {
		if workspace.ID == wsTenant.ID {
			t.Fatal("instance scope leaked into tenant tree")
		}
	}
	if got := fixture.harness.taskSvc.ProjectWorkspaceAccess(ctx, []*taskmodels.Workspace{wsShared}).Decision(wsShared.ID).Role; got != authz.WorkspaceRoleMaintainer {
		t.Fatalf("instance scope role = %q, want maintainer", got)
	}
}

func directoryHas(users []taskservice.DirectoryUser, id string) bool {
	for _, user := range users {
		if user.ID == id {
			return true
		}
	}
	return false
}

func stringSetHas(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func testSSOUnitGrantTenantDelete(t *testing.T, engine string) {
	fixture := newUnitGrantHostFixture(t, engine, true)
	orgA := fixture.createOrg("org-a", "active")
	fixture.createOrg("org-b", "active")
	orgC := fixture.createOrg("org-c", "active")
	fixture.createUser("maint", "org-a", usermodels.RoleMember, usermodels.StatusActive)
	fixture.createUser("other", "org-b", usermodels.RoleMember, usermodels.StatusActive)
	rootA := fixture.createUnit("org-a", "", orgunit.KindRoot, "", "Org A")
	unitA := fixture.createUnit("org-a", rootA.ID, orgunit.KindStandard, "", "Referenced")
	workspaceUnit := fixture.createUnit("org-a", rootA.ID, orgunit.KindStandard, "", "Workspace host")
	rootB := fixture.createUnit("org-b", "", orgunit.KindRoot, "", "Org B")
	fixture.createUnit("org-b", rootB.ID, orgunit.KindStandard, "", "Other")
	rootC := fixture.createUnit("org-c", "", orgunit.KindRoot, "", "Org C")
	fixture.createUnit("org-c", rootC.ID, orgunit.KindStandard, "", "Delete me")
	if err := fixture.units.Store().SetMember(fixture.ctx, &orgunit.Member{
		UnitID: unitA.ID, UserID: "maint", Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("seed manual member: %v", err)
	}
	fixture.seedBinding("binding-a", "organization", "org-a", 1)
	fixture.seedLink("link-a", "binding-a", "maint")
	expired := fixture.now.Add(-time.Hour)
	fixture.seedManaged("binding-a", "link-a", "maint", "org-a", "organization", 1, 1, 1,
		fixture.now.Add(-2*time.Hour), &expired,
		orgunit.UnitGrant{BindingID: "binding-a", LinkID: "link-a", RuleID: "r1", UserID: "maint", OrgID: "org-a", ScopeKind: "organization", UnitID: unitA.ID, Role: "maintainer", BindingRevision: 1, LinkGeneration: 1},
	)
	workspaceA := fixture.createWorkspace("ws-a", "other", "org-a", workspaceUnit.ID)
	data := &tenantDeleteDataRecorder{}
	secrets := &tenantDeleteSecretRecorder{}
	orgSvc := org.NewService(fixture.orgs, orgAccountAdapter{accounts: fixture.harness.accountRepo}, data, true, newTestLogger())
	orgSvc.SetSecretLifecycle(secrets)
	orgSvc.SetUnitDeleter(fixture.units)
	if err := orgSvc.Delete(fixture.ctx, orgA.ID, orgA.Slug); !errors.Is(err, org.ErrManagedReferences) {
		t.Fatalf("referenced tenant delete = %v, want ErrManagedReferences", err)
	}
	if data.deleted || secrets.deleted {
		t.Fatal("tenant cleanup ran despite managed reference")
	}
	if _, err := fixture.harness.taskRepo.GetWorkspace(fixture.ctx, workspaceA.ID); err != nil {
		t.Fatalf("workspace removed despite refusal: %v", err)
	}
	if _, err := fixture.harness.accountRepo.GetUser(fixture.ctx, "maint"); err != nil {
		t.Fatalf("account removed despite refusal: %v", err)
	}
	members, err := fixture.units.Store().ListMembers(fixture.ctx, unitA.ID)
	if err != nil || len(members) == 0 {
		t.Fatalf("manual rows changed after refusal: %+v err=%v", members, err)
	}
	// HTTP refusal has the scoped cleanup message.
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		callerOrg := c.GetHeader("X-Test-Org")
		if callerOrg == "" {
			callerOrg = orgA.ID
		}
		authn.SetOnGin(c, authn.Identity{UserID: "operator", Role: authn.RoleAdmin, OrgID: callerOrg, Instance: true})
		c.Next()
	})
	orgunit.NewController(fixture.units, newTestLogger()).RegisterRoutes(router)
	org.NewController(orgSvc, newTestLogger()).RegisterRoutes(router)
	unitDelete := httptest.NewRequest(http.MethodDelete, "/api/v1/units/"+unitA.ID, nil)
	unitDelete.Header.Set("X-Test-Org", orgA.ID)
	unitResponse := httptest.NewRecorder()
	router.ServeHTTP(unitResponse, unitDelete)
	if unitResponse.Code != http.StatusConflict || !strings.Contains(unitResponse.Body.String(), "managed_references_present") {
		t.Fatalf("unit delete HTTP = %d body=%s, want 409 cleanup guidance", unitResponse.Code, unitResponse.Body.String())
	}
	orgResponse := httptest.NewRecorder()
	orgDeleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/instance/orgs/"+orgA.ID, strings.NewReader(`{"slug":"`+orgA.Slug+`"}`))
	orgDeleteRequest.Header.Set("Content-Type", "application/json")
	orgDeleteRequest.Header.Set("X-Test-Org", "org-b")
	router.ServeHTTP(orgResponse, orgDeleteRequest)
	if orgResponse.Code != http.StatusConflict || !strings.Contains(orgResponse.Body.String(), "managed_references_present") {
		t.Fatalf("org delete HTTP = %d body=%s, want 409 cleanup guidance", orgResponse.Code, orgResponse.Body.String())
	}
	// Scoped cleanup clears only the matching reference; retry succeeds.
	if err := authstore.WithAuthMutation(fixture.ctx, fixture.db, func(tx *sqlx.Tx) error {
		return orgunit.DeleteLinkGrantsInTransaction(fixture.ctx, tx, "link-a")
	}); err != nil {
		t.Fatalf("clear managed references: %v", err)
	}
	if err := orgSvc.Delete(fixture.ctx, orgA.ID, orgA.Slug); err != nil {
		t.Fatalf("delete after scoped cleanup: %v", err)
	}
	if !data.deleted || !secrets.deleted {
		t.Fatal("successful tenant deletion did not run cleanup")
	}
	if _, err := fixture.orgs.Get(fixture.ctx, orgA.ID); !errors.Is(err, org.ErrOrgNotFound) {
		t.Fatalf("deleted org still present: %v", err)
	}
	if err := orgSvc.Delete(fixture.ctx, orgC.ID, orgC.Slug); err != nil {
		t.Fatalf("delete unreferenced tenant: %v", err)
	}
}

type tenantDeleteDataRecorder struct {
	deleted bool
}

func (r *tenantDeleteDataRecorder) AssignWorkspacesWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *tenantDeleteDataRecorder) DropCrossOrgWorkspaceMembers(context.Context) (int64, error) {
	return 0, nil
}
func (r *tenantDeleteDataRecorder) DeleteOrgData(context.Context, string) error {
	r.deleted = true
	return nil
}

type tenantDeleteSecretRecorder struct{ deleted bool }

func (r *tenantDeleteSecretRecorder) AssignOrgSecretsWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *tenantDeleteSecretRecorder) DeleteOrgSecrets(context.Context, string) error {
	r.deleted = true
	return nil
}
