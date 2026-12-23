package auth

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	usermodels "github.com/kandev/kandev/internal/user/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-AUTH-SSO-002.1, AC-AUTH-SSO-002.3
func TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	if _, err := f.authDB.ExecContext(ctx, `UPDATE users SET org_id = 'org-a' WHERE id = 'default-user'`); err != nil {
		t.Fatalf("assign local admin home tenant: %v", err)
	}
	localAdmin, err := f.users.GetUser(ctx, "default-user")
	if err != nil {
		t.Fatalf("read local admin: %v", err)
	}
	f.authDB.SetMaxOpenConns(1)
	tasks, cleanupTasks, err := taskrepository.Provide(f.authDB, f.authDB, nil)
	if err != nil {
		t.Fatalf("create workspace history repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanupTasks() })
	workspace := &taskmodels.Workspace{ID: "local-admin-workspace", Name: "Local admin workspace", OwnerID: localAdmin.ID, OrgID: "org-a"}
	if err := tasks.CreateWorkspace(ctx, workspace); err != nil {
		t.Fatalf("create owned workspace: %v", err)
	}
	workflow := &taskmodels.Workflow{ID: "local-admin-workflow", WorkspaceID: workspace.ID, Name: "History"}
	if err := tasks.CreateWorkflow(ctx, workflow); err != nil {
		t.Fatalf("create workspace history workflow: %v", err)
	}
	workspaceTask := &taskmodels.Task{
		ID: "local-admin-history", WorkspaceID: workspace.ID, WorkflowID: workflow.ID,
		WorkflowStepID: "history-step", Title: "Existing workspace history", State: v1.TaskStateTODO,
	}
	if err := tasks.CreateTask(ctx, workspaceTask); err != nil {
		t.Fatalf("create workspace history task: %v", err)
	}
	recoveryAdmin := &usermodels.User{
		ID: "recovery-operator", Email: "recovery@example.com", Role: usermodels.RoleAdmin,
		Status: usermodels.StatusActive, OrgID: "org-a", IsOperator: true,
	}
	if err := f.users.CreateUser(ctx, recoveryAdmin); err != nil {
		t.Fatalf("create independent recovery admin: %v", err)
	}
	recoveryHash, err := HashPassword("recovery-password")
	if err != nil {
		t.Fatalf("hash recovery password: %v", err)
	}
	if err := f.svc.store.CreateIdentity(ctx, &store.LoginIdentity{
		UserID: recoveryAdmin.ID, Provider: store.ProviderLocal, Subject: recoveryAdmin.Email, PasswordHash: recoveryHash,
	}); err != nil {
		t.Fatalf("create recovery credential: %v", err)
	}
	binding := seedSSOV2TestBinding(t, f, "binding-admin-link", "organization", "org-a", []string{"x.dev"})
	rules, err := json.Marshal([]store.SSORoleRule{{Group: "admins", Role: string(usermodels.RoleAdmin)}})
	if err != nil {
		t.Fatalf("encode mapped role rule: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE auth_sso_bindings SET role_rules_json = ? WHERE id = ?`), string(rules), binding.ID); err != nil {
		t.Fatalf("set mapped role rule: %v", err)
	}
	coverage := store.SSOCoverageSHA256(nil, []store.SSORoleRule{{Group: "admins", Role: string(usermodels.RoleAdmin)}})
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE auth_sso_binding_revisions SET coverage_sha256 = ? WHERE binding_id = ? AND revision = 1`), coverage, binding.ID); err != nil {
		t.Fatalf("approve mapped role coverage: %v", err)
	}
	binding, err = f.svc.store.GetSSOProviderBinding(ctx, binding.ID)
	if err != nil {
		t.Fatalf("read organization binding: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active SSO fixture: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	adapter := &testSSOV2Adapter{assertion: SSOV2Assertion{
		Issuer: binding.Issuer, Subject: "local-admin-subject", Email: localAdmin.Email,
		EmailVerified: true, Groups: []string{"admins"},
	}}
	f.svc.SetSSOV2Adapter(adapter)
	localIdentity, localToken, browserSecret := loginLocalWithBrowser(t, f, localAdmin.Email, "adminpass123")
	if _, err := f.svc.StartSSOV2Connect(ctx, binding.ID, browserSecret, "adminpass123", localIdentity); err != ErrSSODenied {
		t.Fatalf("direct linking for persisted admin = %v, want ErrSSODenied", err)
	}
	if _, err := f.svc.store.LookupSSOLink(ctx, binding.ID, binding.Issuer, "local-admin-subject"); err != store.ErrNotFound {
		t.Fatalf("direct linking created a link: lookup error = %v, want ErrNotFound", err)
	}
	demoteCtx := authn.WithIdentity(ctx, localIdentity)
	demoted, err := f.svc.AdminSetRoleStatus(demoteCtx, localAdmin.ID, string(usermodels.RoleMember), "")
	if err != nil || demoted.Role != usermodels.RoleMember {
		t.Fatalf("ordinary admin demotion = %+v, %v; want member", demoted, err)
	}
	localIdentity, ok, err := f.svc.ResolveSessionToken(ctx, localToken, "127.0.0.1")
	if err != nil || !ok || localIdentity.Role != authn.RoleMember {
		t.Fatalf("resolve demoted local session: identity=%+v ok=%v err=%v", localIdentity, ok, err)
	}
	connected := startAndFinishSSOConnect(t, f, binding.ID, browserSecret, "adminpass123", localIdentity, "connect-code")
	if !connected.Connected || connected.SessionToken != "" || connected.User == nil || connected.User.ID != localAdmin.ID {
		t.Fatalf("explicit connect result = %+v, want link-only result", connected)
	}
	linkedUser, err := f.users.GetUser(ctx, localAdmin.ID)
	if err != nil || linkedUser.Email != localAdmin.Email || linkedUser.OrgID != "org-a" || linkedUser.Role != usermodels.RoleMember ||
		!linkedUser.CreatedAt.Equal(localAdmin.CreatedAt) {
		t.Fatalf("linked account identity changed: before=%+v after=%+v err=%v", localAdmin, linkedUser, err)
	}
	linkedWorkspace, err := tasks.GetWorkspace(ctx, workspace.ID)
	if err != nil || linkedWorkspace.OwnerID != localAdmin.ID || linkedWorkspace.OrgID != "org-a" || linkedWorkspace.Name != workspace.Name {
		t.Fatalf("explicit connection changed workspace ownership: before=%+v after=%+v err=%v", workspace, linkedWorkspace, err)
	}
	linkedHistory, err := tasks.GetTask(ctx, workspaceTask.ID)
	if err != nil || linkedHistory.WorkspaceID != workspace.ID || linkedHistory.Title != workspaceTask.Title {
		t.Fatalf("explicit connection changed workspace history: before=%+v after=%+v err=%v", workspaceTask, linkedHistory, err)
	}
	signedIn := startAndFinishSSO(t, f, binding.ID, browserSecret, localIdentity, "signin-code")
	if signedIn.User.ID != localAdmin.ID || signedIn.User.Role != usermodels.RoleMember {
		t.Fatalf("fresh mapped sign-in changed manual account: %+v", signedIn.User)
	}
	currentSSOIdentity, ok, err := f.svc.ResolveSessionToken(ctx, signedIn.SessionToken, "127.0.0.1")
	if err != nil || !ok || !currentSSOIdentity.MappedOrgAdmin || currentSSOIdentity.Role != authn.RoleMember {
		t.Fatalf("fresh sign-in projection = %+v ok=%v err=%v, want mapped org admin with stored member role", currentSSOIdentity, ok, err)
	}
	finalWorkspace, err := tasks.GetWorkspace(ctx, workspace.ID)
	if err != nil || finalWorkspace.OwnerID != localAdmin.ID || finalWorkspace.OrgID != "org-a" || finalWorkspace.Name != workspace.Name {
		t.Fatalf("fresh mapped sign-in changed workspace ownership: before=%+v after=%+v err=%v", workspace, finalWorkspace, err)
	}
	finalHistory, err := tasks.GetTask(ctx, workspaceTask.ID)
	if err != nil || finalHistory.WorkspaceID != workspace.ID || finalHistory.Title != workspaceTask.Title {
		t.Fatalf("fresh mapped sign-in changed workspace history: before=%+v after=%+v err=%v", workspaceTask, finalHistory, err)
	}
	link, err := f.svc.store.LookupSSOLink(ctx, binding.ID, binding.Issuer, "local-admin-subject")
	if err != nil || !link.MappedOrgAdmin || link.UserID != localAdmin.ID {
		t.Fatalf("mapped link = %+v err=%v, want mapped authority on the original account", link, err)
	}
	f.svc.SetSSOV2Adapter(nil)
	recoveryIdentity, recoveryToken, err := f.svc.Login(ctx, recoveryAdmin.Email, "recovery-password", "test", "127.0.0.1")
	if err != nil || recoveryToken == "" || recoveryIdentity.ID != recoveryAdmin.ID {
		t.Fatalf("local recovery admin login with IdP unavailable: user=%+v tokenPresent=%v err=%v", recoveryIdentity, recoveryToken != "", err)
	}
	resolvedRecovery, ok, err := f.svc.ResolveSessionToken(ctx, recoveryToken, "127.0.0.1")
	if err != nil || !ok || resolvedRecovery.UserID != recoveryAdmin.ID || !resolvedRecovery.Instance ||
		resolvedRecovery.Role != authn.RoleAdmin || resolvedRecovery.CredentialProvenance != store.CredentialProvenanceLocalPassword {
		t.Fatalf("independent recovery authority no longer resolves locally: identity=%+v ok=%v err=%v", resolvedRecovery, ok, err)
	}
	storedRecovery, err := f.users.GetUser(ctx, recoveryAdmin.ID)
	if err != nil || storedRecovery.Role != usermodels.RoleAdmin || !storedRecovery.IsOperator || storedRecovery.OrgID != "org-a" {
		t.Fatalf("independent recovery admin changed: %+v err=%v", storedRecovery, err)
	}
	if err := VerifyPassword("recovery-password", recoveryHash); err != nil {
		t.Fatalf("independent recovery credential changed: %v", err)
	}
}

func loginLocalWithBrowser(t *testing.T, f *serviceFixture, email, password string) (authn.Identity, string, string) {
	t.Helper()
	user, token, browserSecret, _, err := f.svc.LoginWithBrowser(context.Background(), email, password, "test", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("local login for %s: %v", email, err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(context.Background(), token, "127.0.0.1")
	if err != nil || !ok || identity.UserID != user.ID {
		t.Fatalf("resolve local login for %s: identity=%+v ok=%v err=%v", email, identity, ok, err)
	}
	return identity, token, browserSecret
}

func startAndFinishSSO(
	t *testing.T, f *serviceFixture, bindingID, browserSecret string, current authn.Identity, code string,
) SSOV2FinishResult {
	t.Helper()
	started, err := f.svc.StartSSOV2(context.Background(), bindingID, browserSecret, current)
	if err != nil {
		t.Fatalf("start SSO %s: %v", code, err)
	}
	adapter, ok := f.svc.ssoAdapter.(*testSSOV2Adapter)
	if !ok || adapter.state == "" {
		t.Fatal("SSO adapter did not capture sign-in state")
	}
	finished, err := f.svc.FinishSSOV2(context.Background(), bindingID, adapter.state, code,
		started.BrowserSecret, "test", "127.0.0.1", current)
	if err != nil {
		t.Fatalf("finish SSO %s: %v", code, err)
	}
	return finished
}

func startAndFinishSSOConnect(
	t *testing.T, f *serviceFixture, bindingID, browserSecret, password string, current authn.Identity, code string,
) SSOV2FinishResult {
	t.Helper()
	started, err := f.svc.StartSSOV2Connect(context.Background(), bindingID, browserSecret, password, current)
	if err != nil {
		t.Fatalf("start SSO connect %s: %v", code, err)
	}
	adapter, ok := f.svc.ssoAdapter.(*testSSOV2Adapter)
	if !ok || adapter.state == "" {
		t.Fatal("SSO adapter did not capture connect state")
	}
	finished, err := f.svc.FinishSSOV2(context.Background(), bindingID, adapter.state, code,
		started.BrowserSecret, "test", "127.0.0.1", current)
	if err != nil {
		t.Fatalf("finish SSO connect %s: %v", code, err)
	}
	return finished
}
