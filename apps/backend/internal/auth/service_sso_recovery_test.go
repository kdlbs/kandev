package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func runRecoveryProfiles(t *testing.T, check func(*testing.T, *serviceFixture)) {
	t.Helper()
	for _, profile := range []struct {
		name         string
		auth, grants int
	}{
		{"ordinary", 1, 1},
		{"expanded", 2, 2},
		{"prepared", 3, 2},
	} {
		t.Run(profile.name, func(t *testing.T) {
			f := newServiceFixture(t, true)
			ctx := context.Background()
			tx, err := f.authDB.BeginTxx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if err := store.PrepareSSOSchemaInTransaction(ctx, tx, profile.auth); err != nil {
				t.Fatal(err)
			}
			if err := orgunit.PrepareUnitGrantSchemaInTransaction(ctx, tx, profile.grants); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			f.svc.store, err = store.New(f.authDB, f.authDB)
			if err != nil {
				t.Fatal(err)
			}
			check(t, f)
			var auth, grants int
			if err := f.authDB.QueryRow(`SELECT a.version,g.version FROM auth_sso_schema_version a
 CROSS JOIN sso_unit_grant_schema_version g WHERE a.id = 1 AND g.id = 1`).Scan(&auth, &grants); err != nil || auth != profile.auth || grants != profile.grants {
				t.Fatalf("recovery profile = %d/%d, want %d/%d, err=%v", auth, grants, profile.auth, profile.grants, err)
			}
		})
	}
}

func TestOfflineRecoveryRotatesOnlySelectedLocalAuthority(t *testing.T) {
	runRecoveryProfiles(t, checkRecoveryRotatesOnlySelectedLocalAuthority)
}

func checkRecoveryRotatesOnlySelectedLocalAuthority(t *testing.T, f *serviceFixture) {
	ctx := context.Background()
	setupEnabled(t, f)
	seedOfflineRecoveryFeatures(t, f, true, false)
	target, targetCookie, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login recovery target: %v", err)
	}
	other, err := f.svc.AdminCreateUser(ctx, "member@x.dev", "memberpass123", "Member", usermodels.RoleMember)
	if err != nil {
		t.Fatalf("create unrelated member: %v", err)
	}
	other, otherCookie, err := f.svc.Login(ctx, other.Email, "memberpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login unrelated member: %v", err)
	}
	_, targetPATValue, err := f.svc.MintToken(ctx, target.ID, "target", 0)
	if err != nil {
		t.Fatalf("mint target PAT: %v", err)
	}
	_, otherPATValue, err := f.svc.MintToken(ctx, other.ID, "other", 0)
	if err != nil {
		t.Fatalf("mint unrelated PAT: %v", err)
	}
	targetGrant := createRecoveryTestExternalToken(t, f, target.ID, "target-agent")
	otherGrant := createRecoveryTestExternalToken(t, f, other.ID, "other-agent")
	passwordHash, err := HashPassword("recovered-password")
	if err != nil {
		t.Fatalf("hash recovery password: %v", err)
	}
	tx, err := f.authDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin recovery transaction: %v", err)
	}
	err = ResetLocalAccountCredentialInTransaction(ctx, tx, target.ID, passwordHash, "recovery-operation", OfflineRecoveryFeatures{AuthValue: true})
	if err == nil {
		err = tx.Commit()
	} else {
		_ = tx.Rollback()
	}
	if err != nil {
		t.Fatalf("reset selected local credential: %v", err)
	}
	if _, _, err := f.svc.Login(ctx, target.Email, "adminpass123", "test", "127.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password login = %v, want invalid credentials", err)
	}
	if _, token, err := f.svc.Login(ctx, target.Email, "recovered-password", "test", "127.0.0.1"); err != nil || token == "" {
		t.Fatalf("recovered password login token=%q err=%v", token, err)
	}
	if _, ok, err := f.svc.ResolveSessionToken(ctx, targetCookie, "127.0.0.1"); err != nil || ok {
		t.Fatalf("target's old browser credential ok=%v err=%v, want revoked", ok, err)
	}
	if _, ok, err := f.svc.ResolveSessionToken(ctx, otherCookie, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("unrelated browser credential ok=%v err=%v, want preserved", ok, err)
	}
	if _, ok, err := f.svc.ResolveBearer(ctx, targetPATValue); err != nil || ok {
		t.Fatalf("target PAT resolution ok=%v err=%v, want revoked", ok, err)
	}
	if _, ok, err := f.svc.ResolveBearer(ctx, otherPATValue); err != nil || !ok {
		t.Fatalf("unrelated PAT resolution ok=%v err=%v, want preserved", ok, err)
	}
	var targetTokenCount, otherTokenCount, targetGrantCount, otherGrantCount int
	if err := f.authDB.GetContext(ctx, &targetTokenCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_api_tokens WHERE user_id = ?`), target.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &otherTokenCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_api_tokens WHERE user_id = ?`), other.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &targetGrantCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_external_agent_grants WHERE token_id = ?`), targetGrant.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &otherGrantCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_external_agent_grants WHERE token_id = ?`), otherGrant.ID); err != nil {
		t.Fatal(err)
	}
	if targetTokenCount != 0 || otherTokenCount != 2 || targetGrantCount != 0 || otherGrantCount != 1 {
		t.Fatalf("tokens target=%d other=%d grants target=%d other=%d, want 0/2/0/1", targetTokenCount, otherTokenCount, targetGrantCount, otherGrantCount)
	}
	unchanged, err := f.users.GetUser(ctx, target.ID)
	if err != nil || unchanged.Role != usermodels.RoleAdmin || unchanged.Status != usermodels.StatusActive || unchanged.Email != target.Email {
		t.Fatalf("target authority after recovery = %+v err=%v, want unchanged active admin", unchanged, err)
	}
	var auditCount int
	if err := f.authDB.GetContext(ctx, &auditCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'offline_recovery' AND operation_id = 'recovery-operation' AND actor_user_id = user_id AND binding_id = '' AND user_id = ? AND outcome = 'success'`), target.ID); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("redacted recovery audit events = %d, want 1", auditCount)
	}
}

func TestOfflineRecoveryAuditFailureRollsBackCredentialAndRevocations(t *testing.T) {
	runRecoveryProfiles(t, checkRecoveryAuditFailureRollsBackCredentialAndRevocations)
}

func checkRecoveryAuditFailureRollsBackCredentialAndRevocations(t *testing.T, f *serviceFixture) {
	ctx := context.Background()
	setupEnabled(t, f)
	seedOfflineRecoveryFeatures(t, f, true, false)
	user, cookie, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login recovery target: %v", err)
	}
	_, pat, err := f.svc.MintToken(ctx, user.ID, "target", 0)
	if err != nil {
		t.Fatalf("mint target PAT: %v", err)
	}
	if f.engine == "postgres" {
		for _, statement := range []string{
			`CREATE FUNCTION reject_recovery_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
				IF NEW.kind = 'offline_recovery' THEN RAISE EXCEPTION 'audit unavailable'; END IF;
				RETURN NEW;
			END $$`,
			`CREATE TRIGGER reject_recovery_audit BEFORE INSERT ON auth_sso_audit_events
				FOR EACH ROW EXECUTE FUNCTION reject_recovery_audit()`,
		} {
			if _, err := f.authDB.ExecContext(ctx, statement); err != nil {
				t.Fatalf("install audit failure trigger: %v", err)
			}
		}
	} else if _, err := f.authDB.ExecContext(ctx, `CREATE TRIGGER reject_recovery_audit BEFORE INSERT ON auth_sso_audit_events
		WHEN NEW.kind = 'offline_recovery' BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`); err != nil {
		t.Fatalf("install audit failure trigger: %v", err)
	}
	passwordHash, err := HashPassword("recovered-password")
	if err != nil {
		t.Fatalf("hash recovery password: %v", err)
	}
	tx, err := f.authDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin recovery transaction: %v", err)
	}
	err = ResetLocalAccountCredentialInTransaction(ctx, tx, user.ID, passwordHash, "recovery-audit-failure", OfflineRecoveryFeatures{AuthValue: true})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		_ = tx.Rollback()
		t.Fatalf("want audit trigger failure, got %v", err)
	}
	if rollbackErr := tx.Rollback(); rollbackErr != nil {
		t.Fatalf("rollback failed recovery: %v", rollbackErr)
	}
	if _, _, err := f.svc.Login(ctx, user.Email, "adminpass123", "test", "127.0.0.1"); err != nil {
		t.Fatalf("old password login after failed reset: %v", err)
	}
	if _, _, err := f.svc.Login(ctx, user.Email, "recovered-password", "test", "127.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("new password login after failed reset = %v, want invalid credentials", err)
	}
	if _, ok, err := f.svc.ResolveSessionToken(ctx, cookie, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("target session after failed reset ok=%v err=%v, want preserved", ok, err)
	}
	if _, ok, err := f.svc.ResolveBearer(ctx, pat); err != nil || !ok {
		t.Fatalf("target PAT after failed reset ok=%v err=%v, want preserved", ok, err)
	}
	var auditCount int
	if err := f.authDB.GetContext(ctx, &auditCount, `SELECT COUNT(*) FROM auth_sso_audit_events WHERE operation_id = 'recovery-audit-failure'`); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("failed reset audit events = %d, want 0", auditCount)
	}
}

func TestOfflineRecoveryRequiresLocalRecoveryAuthorityInBoundScope(t *testing.T) {
	f := newPreparedSSOFixture(t)
	ctx := context.Background()
	setupEnabled(t, f)
	seedOfflineRecoveryFeatures(t, f, true, true)
	orgs := newOfflineRecoveryOrganizationStore(t, f)
	homeOrg := createOfflineRecoveryOrganization(t, ctx, orgs, "Home", "home-org", true)
	boundOrg := createOfflineRecoveryOrganization(t, ctx, orgs, "Bound", "bound-org", false)
	if homeOrg.ID == boundOrg.ID {
		t.Fatal("home and bound organizations share an ID")
	}
	operator, err := f.users.GetUser(ctx, "default-user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE users SET org_id = ?, is_operator = 1 WHERE id = ?`), homeOrg.ID, operator.ID); err != nil {
		t.Fatalf("set home operator: %v", err)
	}
	boundAdmin, err := f.svc.AdminCreateUser(ctx, "bound-admin@x.dev", "bound-admin-pass", "Bound admin", usermodels.RoleAdmin)
	if err != nil {
		t.Fatalf("create bound admin: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE users SET org_id = ? WHERE id = ?`), boundOrg.ID, boundAdmin.ID); err != nil {
		t.Fatalf("place bound admin: %v", err)
	}
	seedSSOV2TestBinding(t, f, "offline-bound-binding", "organization", boundOrg.ID, []string{"x.dev"})
	features := OfflineRecoveryFeatures{AuthValue: true, OrganizationsValue: true}
	passwordHash, err := HashPassword("recovered-password")
	if err != nil {
		t.Fatalf("hash recovery password: %v", err)
	}
	recover := func(userID, operation string) error {
		tx, err := f.authDB.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		err = ResetLocalAccountCredentialInTransaction(ctx, tx, userID, passwordHash, operation, features)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
	if err := recover(operator.ID, "operator-recovery"); err != nil {
		t.Fatalf("independent home operator recovery: %v", err)
	}
	if err := recover(boundAdmin.ID, "bound-admin-recovery"); !errors.Is(err, ErrOfflineRecoveryDenied) {
		t.Fatalf("bound admin recovery = %v, want independent instance authority denial", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`DELETE FROM auth_identities WHERE user_id = ? AND provider = 'local'`), boundAdmin.ID); err != nil {
		t.Fatalf("remove bound local recovery path: %v", err)
	}
	if err := recover(operator.ID, "missing-bound-recovery-path"); !errors.Is(err, ErrOfflineRecoveryDenied) {
		t.Fatalf("operator recovery without bound-scope local authority = %v, want denial", err)
	}
	if _, _, err := f.svc.Login(ctx, operator.Email, "recovered-password", "test", "127.0.0.1"); err != nil {
		t.Fatalf("successful recovery password after denied retry: %v", err)
	}
}

func TestOfflineRecoveryPreflightRejectsIneligibleTargets(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*testing.T, *serviceFixture, *usermodels.User)
		userID string
	}{
		{
			name:   "missing",
			userID: "missing-recovery-target",
		},
		{
			name: "disabled",
			mutate: func(t *testing.T, f *serviceFixture, user *usermodels.User) {
				t.Helper()
				if _, err := f.authDB.Exec(f.authDB.Rebind(`UPDATE users SET status = 'disabled' WHERE id = ?`), user.ID); err != nil {
					t.Fatalf("disable target: %v", err)
				}
			},
		},
		{
			name: "foreign-operator",
			mutate: func(t *testing.T, f *serviceFixture, user *usermodels.User) {
				t.Helper()
				orgs := newOfflineRecoveryOrganizationStore(t, f)
				foreignOrg := createOfflineRecoveryOrganization(t, context.Background(), orgs, "Foreign", "foreign-org", false)
				if _, err := f.authDB.Exec(f.authDB.Rebind(`UPDATE users SET org_id = ?, is_operator = 1 WHERE id = ?`), foreignOrg.ID, user.ID); err != nil {
					t.Fatalf("place operator in foreign tenant: %v", err)
				}
			},
		},
		{
			name: "linked",
			mutate: func(t *testing.T, f *serviceFixture, user *usermodels.User) {
				t.Helper()
				binding := seedSSOV2TestBinding(t, f, "offline-linked-binding", "instance", "", []string{"x.dev"})
				tx, err := f.authDB.BeginTxx(context.Background(), nil)
				if err != nil {
					t.Fatalf("begin link fixture: %v", err)
				}
				err = store.InsertSSOLinkInTransaction(context.Background(), tx, &store.SSOLink{
					BindingID: binding.ID, Issuer: binding.Issuer, Subject: "offline-linked-subject", UserID: user.ID,
					CredentialProvenance: store.CredentialProvenanceLocalPassword,
				})
				if err != nil {
					_ = tx.Rollback()
					t.Fatalf("insert linked target: %v", err)
				}
				if err := tx.Commit(); err != nil {
					t.Fatalf("commit linked target: %v", err)
				}
			},
		},
		{
			name: "non-local-identity",
			mutate: func(t *testing.T, f *serviceFixture, user *usermodels.User) {
				t.Helper()
				if _, err := f.authDB.Exec(f.authDB.Rebind(`UPDATE auth_identities SET provider = 'legacy-test' WHERE user_id = ? AND provider = 'local'`), user.ID); err != nil {
					t.Fatalf("change identity provider: %v", err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPreparedSSOFixture(t)
			ctx := context.Background()
			setupEnabled(t, f)
			seedOfflineRecoveryFeatures(t, f, true, tc.name == "foreign-operator")
			user, err := f.users.GetUser(ctx, "default-user")
			if err != nil {
				t.Fatalf("read recovery target: %v", err)
			}
			if tc.mutate != nil {
				tc.mutate(t, f, user)
			}
			userID := tc.userID
			if userID == "" {
				userID = user.ID
			}
			tx, err := f.authDB.BeginTxx(ctx, nil)
			if err != nil {
				t.Fatalf("begin recovery preflight: %v", err)
			}
			err = ValidateOfflineRecoveryTargetInTransaction(ctx, tx, userID, OfflineRecoveryFeatures{
				AuthValue: true, OrganizationsValue: tc.name == "foreign-operator",
			})
			_ = tx.Rollback()
			if !errors.Is(err, ErrOfflineRecoveryDenied) {
				t.Fatalf("preflight for %s = %v, want ErrOfflineRecoveryDenied", tc.name, err)
			}
		})
	}
}

func TestOfflineRecoveryAllowsTenancyLocalOperatorMember(t *testing.T) {
	f := newPreparedSSOFixture(t)
	ctx := context.Background()
	setupEnabled(t, f)
	seedOfflineRecoveryFeatures(t, f, true, true)
	orgs := newOfflineRecoveryOrganizationStore(t, f)
	home := createOfflineRecoveryOrganization(t, ctx, orgs, "Home", "home", true)
	operatorMember, err := f.svc.AdminCreateUser(ctx, "op-member@x.dev", "operatorpass1", "Operator Member", usermodels.RoleMember)
	if err != nil {
		t.Fatalf("create operator member: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE users SET org_id = ?, is_operator = 1 WHERE id = ?`), home.ID, operatorMember.ID); err != nil {
		t.Fatalf("promote home operator member: %v", err)
	}
	nonOperatorMember, err := f.svc.AdminCreateUser(ctx, "plain-member@x.dev", "memberpass123", "Plain Member", usermodels.RoleMember)
	if err != nil {
		t.Fatalf("create plain member: %v", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE users SET org_id = ? WHERE id = ?`), home.ID, nonOperatorMember.ID); err != nil {
		t.Fatalf("assign plain member org: %v", err)
	}
	// Remove the initial admin's operator flag so the local member-role operator
	// is the sole instance-scope recovery authority in the active default org.
	if _, err := f.authDB.ExecContext(ctx, `UPDATE users SET is_operator = 0 WHERE email = 'admin@x.dev'`); err != nil {
		t.Fatalf("clear admin operator flag: %v", err)
	}
	seedSSOV2TestBinding(t, f, "binding-op-member", ssoScopeInstance, "", []string{"example.com"})
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate sso mode: %v", err)
	}
	passwordHash, err := HashPassword("recovered-op-password")
	if err != nil {
		t.Fatalf("hash recovery password: %v", err)
	}
	tx, err := f.authDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin denied preflight tx: %v", err)
	}
	if err := ValidateOfflineRecoveryTargetInTransaction(ctx, tx, nonOperatorMember.ID, OfflineRecoveryFeatures{AuthValue: true, OrganizationsValue: true}); !errors.Is(err, ErrOfflineRecoveryDenied) {
		_ = tx.Rollback()
		t.Fatalf("non-operator member preflight = %v, want ErrOfflineRecoveryDenied", err)
	}
	_ = tx.Rollback()

	tx, err = f.authDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin recovery tx: %v", err)
	}
	err = ResetLocalAccountCredentialInTransaction(ctx, tx, operatorMember.ID, passwordHash, "recovery-op-member", OfflineRecoveryFeatures{
		AuthValue: true, OrganizationsValue: true,
	})
	if err == nil {
		err = tx.Commit()
	} else {
		_ = tx.Rollback()
	}
	if err != nil {
		t.Fatalf("reset member-role home operator credential: %v", err)
	}
	if _, token, err := f.svc.Login(ctx, operatorMember.Email, "recovered-op-password", "test", "127.0.0.1"); err != nil || token == "" {
		t.Fatalf("login with recovered operator password token=%q err=%v", token, err)
	}
}

func newOfflineRecoveryOrganizationStore(t *testing.T, f *serviceFixture) *org.Store {
	t.Helper()
	store, err := org.NewStore(db.NewPool(f.authDB, f.authDB))
	if err != nil {
		t.Fatalf("create organization store: %v", err)
	}
	return store
}

func createOfflineRecoveryOrganization(
	t *testing.T, ctx context.Context, store *org.Store, name, slug string, isDefault bool,
) *org.Org {
	t.Helper()
	created, err := store.Create(ctx, name, slug, isDefault)
	if err != nil {
		t.Fatalf("create organization %s: %v", slug, err)
	}
	return created
}

func seedOfflineRecoveryFeatures(t *testing.T, f *serviceFixture, authEnabled, organizationsEnabled bool) {
	t.Helper()
	if _, err := f.authDB.Exec(`CREATE TABLE runtime_flag_overrides (key TEXT PRIMARY KEY, value INTEGER NOT NULL)`); err != nil {
		t.Fatalf("create runtime flag override fixture: %v", err)
	}
	for key, value := range map[string]bool{"features.auth": authEnabled, "features.multiTenancy": organizationsEnabled} {
		flag := 0
		if value {
			flag = 1
		}
		if _, err := f.authDB.Exec(f.authDB.Rebind(`INSERT INTO runtime_flag_overrides (key, value) VALUES (?, ?)`), key, flag); err != nil {
			t.Fatalf("seed runtime flag %s: %v", key, err)
		}
	}
}

func createRecoveryTestExternalToken(t *testing.T, f *serviceFixture, userID, name string) *store.APIToken {
	t.Helper()
	token := &store.APIToken{
		UserID: userID, Name: name, Prefix: "test", TokenHash: HashToken("test-" + name),
		Kind: store.APITokenKindExternalAgent,
	}
	if err := f.svc.store.CreateAPITokenWithExternalGrant(context.Background(), token, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"workspace-1"}},
		Access:         store.ExternalAgentAccessRead,
	}); err != nil {
		t.Fatalf("create external token %s: %v", name, err)
	}
	return token
}
