package auth

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

type testSSOV2Adapter struct {
	assertion     SSOV2Assertion
	state         string
	startID       string
	states        []string
	finishEntered chan struct{}
	finishRelease chan struct{}
}

func (a *testSSOV2Adapter) Resolve(_ context.Context, binding store.SSOProviderBinding, redirect string) (SSOV2BindingSnapshot, error) {
	return SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (a *testSSOV2Adapter) Start(_ context.Context, _ SSOV2BindingSnapshot, attemptID, state, _ string) (string, error) {
	a.startID, a.state = attemptID, state
	a.states = append(a.states, state)
	return "https://idp.example/authorize", nil
}

func (a *testSSOV2Adapter) Finish(context.Context, SSOV2BindingSnapshot, string, string, string, string) (SSOV2Assertion, error) {
	if a.finishEntered != nil {
		a.finishEntered <- struct{}{}
		<-a.finishRelease
	}
	return a.assertion, nil
}

func (*testSSOV2Adapter) Pin(context.Context, SSOV2BindingSnapshot) (func(), error) {
	return func() {}, nil
}

func TestSSOInstanceScopeIgnoresRetainedTenantAssignmentWhenTenancyIsOff(t *testing.T) {
	binding := store.SSOProviderBinding{ScopeKind: "instance"}
	user := &usermodels.User{ID: "member-1", OrgID: "retained-org", Status: usermodels.StatusActive}

	if !ssoUserInBindingScope(user, binding) {
		t.Fatal("active instance-scoped member with a retained tenant assignment was rejected while tenancy is off")
	}
}

func TestSSOAdminGroupCannotBeTheOnlyAdmissionConstraint(t *testing.T) {
	f := newServiceFixture(t, true)
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	binding := store.SSOProviderBinding{
		ID: "binding-org", ScopeKind: "organization", OrgID: "org-a",
		CanonicalOrigin: "https://kandev.example", GroupClaim: "groups", DefaultRole: usermodels.RoleMember,
		AdmissionGroups: []string{"admins"},
		RoleRules:       []store.SSORoleRule{{Group: "admins", Role: string(usermodels.RoleAdmin)}},
	}
	if err := f.svc.validateSSOBindingScope(context.Background(), binding); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("admin-group-only binding validation = %v, want ErrSSODenied", err)
	}
	binding.AdmissionDomains = []string{"example.com"}
	if err := f.svc.validateSSOBindingScope(context.Background(), binding); err != nil {
		t.Fatalf("domain-constrained admin mapping positive control = %v, want allowed", err)
	}
}

func TestValidCanonicalSSOOriginRejectsEmptyValue(t *testing.T) {
	for _, origin := range []string{"", " ", "https://kandev.example"} {
		want := origin == "https://kandev.example"
		if got := validCanonicalSSOOrigin(origin); got != want {
			t.Errorf("validCanonicalSSOOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
}

func TestSSOV2BindingCurrentRequiresActiveModeAndEnabledAuth(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	binding := seedSSOV2TestBinding(t, f, "binding-current", "instance", "", []string{"example.com"})
	adapter := &testSSOV2Adapter{}
	snapshot, err := adapter.Resolve(ctx, binding, ssoRedirectURI(binding.CanonicalOrigin, binding.ID))
	if err != nil {
		t.Fatalf("resolve binding snapshot: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded test mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	if !f.svc.SSOV2BindingCurrent(ctx, snapshot) {
		t.Fatal("current binding rejected while v2 mode and auth are enabled")
	}

	f.svc.cfg.Features.Auth = false
	if err := f.svc.refreshMode(ctx); err != nil {
		t.Fatalf("refresh disabled auth mode: %v", err)
	}
	if f.svc.SSOV2BindingCurrent(ctx, snapshot) {
		t.Fatal("current binding accepted while auth is disabled")
	}
	f.svc.cfg.Features.Auth = true
	if err := f.svc.refreshMode(ctx); err != nil {
		t.Fatalf("refresh enabled auth mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeLegacy)
	if f.svc.SSOV2BindingCurrent(ctx, snapshot) {
		t.Fatal("current binding accepted while durable SSO mode is legacy")
	}
}

func TestSSOInstanceBindingIsRejectedAtCommitWhenTenancyIsEnabled(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	binding := store.SSOProviderBinding{ScopeKind: "instance"}
	err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return f.svc.validateSSOBindingScopeInTransaction(ctx, tx, binding)
	})
	if !errors.Is(err, ErrSSODenied) {
		t.Fatalf("instance binding with tenancy enabled at commit = %v, want ErrSSODenied", err)
	}
}

func TestSSOConnectCredentialStoreFailureRemainsRetryable(t *testing.T) {
	f := newServiceFixture(t, true)
	setupEnabled(t, f)
	if _, err := f.authDB.Exec(`DROP TABLE auth_identities`); err != nil {
		t.Fatalf("remove credential table: %v", err)
	}
	identity := authn.Identity{
		UserID: "local-member", SessionID: "local-session", Role: authn.RoleMember,
		CredentialProvenance: store.CredentialProvenanceLocalPassword,
	}
	_, err := f.svc.StartSSOV2Connect(context.Background(), "binding-1", "", "password", identity)
	if !errors.Is(err, ErrCredentialLookupUnavailable) {
		t.Fatalf("connect credential lookup error = %v, want retryable credential lookup failure", err)
	}
}

func TestSSOAttemptStoreFailureRemainsRetryable(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	binding := seedSSOV2TestBinding(t, f, "binding-instance", "instance", "", []string{"example.com"})
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded test mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	adapter := &testSSOV2Adapter{}
	f.svc.SetSSOV2Adapter(adapter)
	started, err := f.svc.StartSSOV2(ctx, binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start sign-in: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, `DROP TABLE auth_sso_attempts`); err != nil {
		t.Fatalf("remove attempt table: %v", err)
	}
	_, err = f.svc.FinishSSOV2(ctx, binding.ID, adapter.state, "provider-code", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{})
	if err == nil || errors.Is(err, ErrSSOAttemptInvalid) {
		t.Fatalf("attempt storage failure = %v, want a retryable storage error distinct from an invalid attempt", err)
	}
}

func TestSSOProvisioningRejectsNormalizedEmailCollisionAcrossTenants(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	foreign := &usermodels.User{
		ID: "foreign-owner", Email: " Collision@Example.com ", Role: usermodels.RoleMember,
		Status: usermodels.StatusActive, OrgID: "org-b",
	}
	if err := f.users.CreateUser(ctx, foreign); err != nil {
		t.Fatalf("create foreign owner: %v", err)
	}
	binding := seedSSOV2TestBinding(t, f, "binding-org-a", "organization", "org-a", []string{"example.com"})
	var provisioned *usermodels.User
	err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		var err error
		provisioned, _, err = f.svc.resolveOrProvisionSSOUser(ctx, tx, binding, SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "new-subject", Email: "collision@example.com",
			EmailVerified: true,
		}, time.Now().UTC())
		return err
	})
	if !errors.Is(err, ErrSSODenied) {
		t.Fatalf("provisioning with a normalized foreign-tenant collision = %v, want ErrSSODenied", err)
	}
	if provisioned != nil {
		t.Fatalf("provisioning returned account %+v despite the collision", provisioned)
	}
}

func TestSSOConnectDefersMappedAuthorityUntilAdmittedSignIn(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	now := time.Now().UTC()
	user := &usermodels.User{
		ID: "connect-member", Email: "member@example.com", Role: usermodels.RoleMember,
		Status: usermodels.StatusActive, OrgID: "org-a",
	}
	if err := f.users.CreateUser(ctx, user); err != nil {
		t.Fatalf("create member: %v", err)
	}
	passwordHash, err := HashPassword("member-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := f.svc.store.CreateIdentity(ctx, &store.LoginIdentity{
		UserID: user.ID, Provider: store.ProviderLocal, PasswordHash: passwordHash,
	}); err != nil {
		t.Fatalf("create local identity: %v", err)
	}
	identity, err := f.svc.store.GetLocalIdentity(ctx, user.ID)
	if err != nil {
		t.Fatalf("read local identity: %v", err)
	}
	session := &store.Session{
		ID: "connect-session", UserID: user.ID, TokenHash: HashToken("connect-session-token"),
		CredentialProvenance: store.CredentialProvenanceLocalPassword, CreatedAt: now,
		ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}
	if err := f.svc.store.CreateSession(ctx, session); err != nil {
		t.Fatalf("create local session: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES ('binding-connect', 'plugin-1', 'provider-1', 'https://idp.example', 'https://idp.example/auth',
		 'https://kandev.example', 'client-1', 'groups', 'member', '[]', '[]',
			 '[{"group":"admins","role":"admin"}]', 'secret-ref', 'org-a', 'organization', 'digest', 1, TRUE, ?, ?)`), now, now); err != nil {
		t.Fatalf("seed binding: %v", err)
	}
	current := authn.Identity{
		UserID: user.ID, SessionID: session.ID, Role: authn.RoleMember,
		CredentialProvenance: store.CredentialProvenanceLocalPassword,
	}
	attempt := store.SSOAttempt{
		ID: "connect-attempt", Intent: store.SSOAttemptConnect,
		BrowserSHA256: HashToken("browser-owner"), PredecessorSessionID: session.ID,
		PredecessorUserID: user.ID, CredentialRevision: identity.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	binding := store.SSOProviderBinding{
		ID: "binding-connect", ScopeKind: "organization", OrgID: "org-a",
		RoleRules: []store.SSORoleRule{{Group: "admins", Role: string(usermodels.RoleAdmin)}},
	}
	var result SSOV2FinishResult
	err = f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return f.svc.commitSSOConnect(ctx, tx, binding, attempt, SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "subject-1", Email: user.Email,
			EmailVerified: true, Groups: []string{"admins"},
		}, current, now, attempt.ID, &result)
	})
	if err != nil {
		t.Fatalf("commit connect: %v", err)
	}
	link, err := f.svc.store.LookupSSOLink(ctx, binding.ID, "https://idp.example", "subject-1")
	if err != nil {
		t.Fatalf("read linked identity: %v", err)
	}
	if link.MappedOrgAdmin {
		t.Fatal("connect granted mapped administration before a fresh admitted sign-in")
	}
}

func TestSSOConnectRejectsPrivilegedUserAtCommitEvenWithMemberProjection(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	now := time.Now().UTC()
	localAdmin := &usermodels.User{
		ID: "local-admin", Email: "admin@example.com", Role: usermodels.RoleAdmin,
		Status: usermodels.StatusActive, OrgID: "org-a",
	}
	recoveryAdmin := &usermodels.User{
		ID: "recovery-admin", Email: "recovery@example.com", Role: usermodels.RoleAdmin,
		Status: usermodels.StatusActive, OrgID: "org-a", IsOperator: true,
	}
	for _, user := range []*usermodels.User{localAdmin, recoveryAdmin} {
		if err := f.users.CreateUser(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.ID, err)
		}
		passwordHash, err := HashPassword(user.ID + "-password")
		if err != nil {
			t.Fatalf("hash %s password: %v", user.ID, err)
		}
		if err := f.svc.store.CreateIdentity(ctx, &store.LoginIdentity{
			UserID: user.ID, Provider: store.ProviderLocal, Subject: user.ID, PasswordHash: passwordHash,
		}); err != nil {
			t.Fatalf("create %s local identity: %v", user.ID, err)
		}
	}
	session := &store.Session{
		ID: "privileged-connect-session", UserID: localAdmin.ID, TokenHash: HashToken("privileged-session-token"),
		CredentialProvenance: store.CredentialProvenanceLocalPassword, CreatedAt: now,
		ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}
	if err := f.svc.store.CreateSession(ctx, session); err != nil {
		t.Fatalf("create local admin session: %v", err)
	}
	current := authn.Identity{
		UserID: localAdmin.ID, SessionID: session.ID, Role: authn.RoleMember,
		CredentialProvenance: store.CredentialProvenanceLocalPassword,
	}
	attempt := store.SSOAttempt{
		ID: "privileged-connect-attempt", Intent: store.SSOAttemptConnect,
		BrowserSHA256: HashToken("privileged-browser-owner"), PredecessorSessionID: session.ID,
		PredecessorUserID: localAdmin.ID,
	}
	binding := store.SSOProviderBinding{
		ID: "binding-connect", Issuer: "https://idp.example", ScopeKind: "organization", OrgID: "org-a",
	}
	var result SSOV2FinishResult
	err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return f.svc.commitSSOConnect(ctx, tx, binding, attempt, SSOV2Assertion{
			Issuer: binding.Issuer, Subject: "privileged-subject", Email: localAdmin.Email, EmailVerified: true,
		}, current, now, attempt.ID, &result)
	})
	if !errors.Is(err, ErrSSODenied) {
		t.Fatalf("connect for persisted admin with member projection = %v, want ErrSSODenied", err)
	}
	if _, err := f.svc.store.LookupSSOLink(ctx, binding.ID, binding.Issuer, "privileged-subject"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("privileged user link lookup error = %v, want ErrNotFound", err)
	}
	storedSession, err := f.svc.store.GetSessionByTokenHash(ctx, session.TokenHash)
	if err != nil || storedSession.SSOGeneration != 0 {
		t.Fatalf("denied connect changed local session: %+v, %v", storedSession, err)
	}
	storedRecoveryAdmin, err := f.users.GetUser(ctx, recoveryAdmin.ID)
	if err != nil || !storedRecoveryAdmin.IsOperator || storedRecoveryAdmin.Role != usermodels.RoleAdmin {
		t.Fatalf("independent recovery admin changed: %+v, %v", storedRecoveryAdmin, err)
	}
}

func TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail(t *testing.T) {
	f := newServiceFixture(t, true)
	setupEnabled(t, f)
	binding := seedSSOV2TestBinding(t, f, "binding-instance", "instance", "", []string{"example.com"})
	if _, err := f.authDB.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded test mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	adapter := &testSSOV2Adapter{assertion: SSOV2Assertion{
		Issuer: binding.Issuer, Subject: "opaque-subject", Email: "first@example.com",
		EmailVerified: true, DisplayName: "First Name",
	}}
	f.svc.SetSSOV2Adapter(adapter)

	firstStart, err := f.svc.StartSSOV2(context.Background(), binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start first sign-in: %v", err)
	}
	first, err := f.svc.FinishSSOV2(context.Background(), binding.ID, adapter.state, "provider-code-1",
		firstStart.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
	if err != nil {
		t.Fatalf("finish first sign-in: %v", err)
	}
	if first.User == nil || first.User.Email != "first@example.com" || first.User.Role != usermodels.RoleMember {
		t.Fatalf("provisioned account = %+v, want an active member with normalized email", first.User)
	}
	if _, err := f.svc.store.GetLocalIdentity(context.Background(), first.User.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SSO-only account local identity error = %v, want ErrNotFound", err)
	}
	link, err := f.svc.store.LookupSSOLink(context.Background(), binding.ID, binding.Issuer, "opaque-subject")
	if err != nil || link.UserID != first.User.ID {
		t.Fatalf("provisioned link = %+v err=%v, want account %s", link, err, first.User.ID)
	}
	session, err := f.svc.store.GetSessionByTokenHash(context.Background(), HashToken(first.SessionToken))
	if err != nil || session.CredentialProvenance != store.CredentialProvenanceSSO {
		t.Fatalf("provisioned session = %+v err=%v, want SSO provenance", session, err)
	}
	current, ok, err := f.svc.ResolveSessionToken(context.Background(), first.SessionToken, "")
	if err != nil || !ok || current.CredentialProvenance != store.CredentialProvenanceSSO {
		t.Fatalf("resolved SSO session = %+v ok=%v err=%v", current, ok, err)
	}

	adapter.assertion.Email = "changed@example.com"
	_, err = f.svc.StartSSOV2(context.Background(), binding.ID, firstStart.BrowserSecret, current)
	if err != nil {
		t.Fatalf("start known-subject sign-in: %v", err)
	}
	second, err := f.svc.FinishSSOV2(context.Background(), binding.ID, adapter.state, "provider-code-2",
		firstStart.BrowserSecret, "test", "127.0.0.1", current)
	if err != nil {
		t.Fatalf("finish known-subject sign-in: %v", err)
	}
	if second.User.ID != first.User.ID || second.User.Email != "first@example.com" {
		t.Fatalf("known subject changed account identity: first=%+v second=%+v", first.User, second.User)
	}
}

func seedSSOV2TestBinding(t *testing.T, f *serviceFixture, id, scope, orgID string, domains []string) store.SSOProviderBinding {
	t.Helper()
	ctx := context.Background()
	domainJSON, err := json.Marshal(domains)
	if err != nil {
		t.Fatalf("encode admission domains: %v", err)
	}
	groupsJSON, _ := json.Marshal([]string{})
	rulesJSON, _ := json.Marshal([]store.SSORoleRule{})
	coverage := store.SSOCoverageSHA256([]string{}, []store.SSORoleRule{})
	now := time.Now().UTC()
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES (?, 'plugin-1', 'provider-1', 'https://idp.example', 'https://idp.example/auth',
		 'https://kandev.example', 'client-1', 'groups', 'member', ?, ?, ?, 'secret-ref', ?, ?,
		 'package-digest', 1, TRUE, ?, ?)`), id, string(domainJSON), string(groupsJSON), string(rulesJSON), orgID, scope, now, now); err != nil {
		t.Fatalf("seed SSO binding: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, 1, 'config-digest', 'approved-digest', 'slot-1', ?, ?)`), id, coverage, now); err != nil {
		t.Fatalf("seed SSO binding revision: %v", err)
	}
	binding, err := f.svc.store.GetSSOProviderBinding(ctx, id)
	if err != nil {
		t.Fatalf("read SSO binding: %v", err)
	}
	return binding
}
