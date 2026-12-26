package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

type failingUsageStore struct {
	*sqliteStore
	failInsert bool
}

type countingTaskUseStore struct {
	*sqliteStore
	taskUseReads int
}

func (s *countingTaskUseStore) SharedSecretUsesForTask(ctx context.Context, taskID string) ([]*SharedSecretUse, error) {
	s.taskUseReads++
	return s.sqliteStore.SharedSecretUsesForTask(ctx, taskID)
}

func TestAuthorizeTaskSecretUseReadsHistoryOnceAndKeepsBothPolicies(t *testing.T) {
	raw := newTestSQLiteStore(t)
	store := &countingTaskUseStore{sqliteStore: raw}
	svc := NewService(store, nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(func(ctx context.Context, _ string, userID string) (authz.Decision, error) {
		if userID == "" {
			if identity, ok := authn.IdentityFromContext(ctx); ok {
				userID = identity.UserID
			}
		}
		role := authz.WorkspaceRoleCollaborator
		if userID == "owner" {
			role = authz.WorkspaceRoleOwner
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	ownerCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "tenant"})
	shared, err := svc.Create(ownerCtx, &CreateSecretRequest{
		Name: "TEAM_TOKEN", Value: "synthetic", Scope: ScopeWorkspace, WorkspaceID: "workspace-1",
		OwnerKind: OwnerKindWorkspace, UsePolicy: UsePolicyOwner,
	})
	if err != nil {
		t.Fatal(err)
	}
	org, err := svc.Create(ownerCtx, &CreateSecretRequest{
		Name: "ORG_TOKEN", Value: "synthetic", OwnerKind: OwnerKindOrg,
		AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"workspace-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.InsertSharedSecretUse(ownerCtx, &SharedSecretUse{
		OwnerKind: OwnerKindWorkspace, SecretID: shared.ID, WorkspaceID: "workspace-1", TaskID: "task-1", ActorUserID: "owner",
	}); err != nil {
		t.Fatal(err)
	}
	if err = store.InsertSharedSecretUse(ownerCtx, &SharedSecretUse{
		OwnerKind: OwnerKindOrg, OrgID: "tenant", SecretID: org.ID, WorkspaceID: "workspace-1", TaskID: "task-1", ActorUserID: "owner",
	}); err != nil {
		t.Fatal(err)
	}

	if err = svc.AuthorizeTaskSecretUse(ownerCtx, "task-1", "owner", "workspace-1"); err != nil {
		t.Fatalf("owner admission: %v", err)
	}
	if store.taskUseReads != 1 {
		t.Fatalf("task-use reads = %d, want one", store.taskUseReads)
	}
	collaboratorCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collab", Role: authn.RoleMember, OrgID: "tenant"})
	if err = svc.AuthorizeTaskSecretUse(collaboratorCtx, "task-1", "collab", "workspace-1"); !errors.Is(err, ErrSharedSecretNotPermitted) {
		t.Fatalf("owner-only Shared policy admission = %v, want denial", err)
	}
	if store.taskUseReads != 2 {
		t.Fatalf("task-use reads after collaborator check = %d, want two total", store.taskUseReads)
	}
	adminsOnly := AccessPolicyAdminsOnly
	if _, err = svc.UpdateOrgSecret(ownerCtx, org.ID, &UpdateSecretRequest{AccessPolicy: &adminsOnly}); err != nil {
		t.Fatalf("narrow Org policy: %v", err)
	}
	workspaceOwnerCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner", Role: authn.RoleMember, OrgID: "tenant"})
	if err = svc.AuthorizeTaskSecretUse(workspaceOwnerCtx, "task-1", "owner", "workspace-1"); !errors.Is(err, ErrOrgSecretNotPermitted) {
		t.Fatalf("Org policy denial after Shared admission = %v", err)
	}
	if store.taskUseReads != 3 {
		t.Fatalf("task-use reads after Org policy check = %d, want three total", store.taskUseReads)
	}
}

func (s *failingUsageStore) InsertSharedSecretUse(ctx context.Context, use *SharedSecretUse) error {
	if s.failInsert {
		return errors.New("usage store unavailable")
	}
	return s.sqliteStore.InsertSharedSecretUse(ctx, use)
}

func usageCount(t *testing.T, store *sqliteStore, secretID string) int {
	t.Helper()
	var count int
	if err := store.db.GetContext(context.Background(), &count,
		`SELECT COUNT(*) FROM shared_secret_uses WHERE secret_id = ?`, secretID); err != nil {
		t.Fatalf("count uses: %v", err)
	}
	return count
}

func TestResolveSharedSecretPolicyMatrix(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner":  authz.WorkspaceRoleOwner,
		"collab": authz.WorkspaceRoleCollaborator,
		"viewer": authz.WorkspaceRoleViewer,
	}
	for _, tc := range []struct {
		name    string
		policy  SharedSecretUsePolicy
		allowed map[string]bool
	}{
		{"owner only", UsePolicyOwner, map[string]bool{"owner": true}},
		{"collaborators", UsePolicyCollaborators, map[string]bool{"owner": true, "collab": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newSharedTestService(t, roles)
			item, err := svc.Create(sharedTestContext("owner"), &CreateSecretRequest{
				Name: "TEAM_KEY", Value: "team-value", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
				OwnerKind: OwnerKindWorkspace, UsePolicy: tc.policy,
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			for userID, allowed := range map[string]bool{
				"owner": tc.allowed["owner"], "collab": tc.allowed["collab"],
				"viewer": false, "removed": false,
			} {
				value, err := svc.ResolveWorkspaceValue(sharedTestContext(userID), WorkspaceSecretUse{
					TaskID: "task-1", SessionID: "session-1", EnvKey: "TEAM_KEY", ActorUserID: userID,
				}, item.ID, "ws-1")
				if allowed {
					if err != nil || value != "team-value" {
						t.Fatalf("%s resolve = %q, %v", userID, value, err)
					}
				} else if !errors.Is(err, ErrSharedSecretNotPermitted) || value != "" {
					t.Fatalf("%s resolve = %q, %v, want not permitted", userID, value, err)
				}
			}
			if got := usageCount(t, store, item.ID); got != 2 && tc.policy == UsePolicyCollaborators {
				t.Fatalf("usage rows = %d, want 2", got)
			}
		})
	}
}

func TestUsageWriteFailureBlocksRelease(t *testing.T) {
	store := newTestSQLiteStore(t)
	svc := NewService(&failingUsageStore{sqliteStore: store, failInsert: true}, nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner}))
	item, err := svc.Create(sharedTestContext("owner"), &CreateSecretRequest{
		Name: "TEAM_KEY", Value: "team-value", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
		OwnerKind: OwnerKindWorkspace,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	value, err := svc.ResolveWorkspaceValue(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "TEAM_KEY", ActorUserID: "owner",
	}, item.ID, "ws-1")
	if err == nil || value != "" {
		t.Fatalf("resolve = %q, %v, want failure", value, err)
	}
	if got := usageCount(t, store, item.ID); got != 0 {
		t.Fatalf("usage rows = %d, want 0", got)
	}
}

func TestDeletedSharedSecretAdmissionIsOwnerOnly(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner":  authz.WorkspaceRoleOwner,
		"collab": authz.WorkspaceRoleCollaborator,
		"viewer": authz.WorkspaceRoleViewer,
	}
	svc, store := newSharedTestService(t, roles)
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", UsePolicyOwner)
	if err := store.InsertSharedSecretUse(context.Background(), &SharedSecretUse{
		SecretID: item.ID, WorkspaceID: "ws-1", TaskID: "task-1", ActorUserID: "collab", EnvKey: "TEAM_KEY",
	}); err != nil {
		t.Fatalf("insert use: %v", err)
	}
	if err := svc.DeleteWorkspaceSecret(sharedTestContext("owner"), item.ID, "ws-1", true); err != nil {
		t.Fatalf("delete shared: %v", err)
	}
	if got := usageCount(t, store, item.ID); got != 1 {
		t.Fatalf("usage rows after delete = %d, want 1", got)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("collab"), "task-1", "collab"); !errors.Is(err, ErrSharedSecretNotPermitted) {
		t.Fatalf("collaborator admission = %v, want denied", err)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("viewer"), "task-1", "viewer"); !errors.Is(err, ErrSharedSecretNotPermitted) {
		t.Fatalf("viewer admission = %v, want denied", err)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("owner"), "task-1", "owner"); err != nil {
		t.Fatalf("owner admission = %v, want allowed", err)
	}
}

type policySnapshotStore struct {
	*sqliteStore
	snapshotPolicy SharedSecretUsePolicy
}

func (s *policySnapshotStore) RevealSharedSnapshot(ctx context.Context, id, workspaceID string) (*Secret, string, string, error) {
	secret, err := s.GetShared(ctx, id, workspaceID)
	if err != nil {
		return nil, "", "", err
	}
	secret.UsePolicy = s.snapshotPolicy
	return secret, "value", "snapshot-revision", nil
}

func TestResolveUsesPolicySnapshotForReveal(t *testing.T) {
	store := newTestSQLiteStore(t)
	wrapped := &policySnapshotStore{sqliteStore: store, snapshotPolicy: UsePolicyCollaborators}
	svc := NewService(wrapped, nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}))
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", UsePolicyCollaborators)
	wrapped.snapshotPolicy = UsePolicyOwner
	value, err := svc.ResolveWorkspaceValue(sharedTestContext("collab"), WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "TEAM_KEY", ActorUserID: "collab",
	}, item.ID, "ws-1")
	if !errors.Is(err, ErrSharedSecretNotPermitted) || value != "" {
		t.Fatalf("resolve = %q, %v, want denied from owner-only snapshot", value, err)
	}
	if got := usageCount(t, store, item.ID); got != 0 {
		t.Fatalf("usage rows = %d, want 0", got)
	}
}

func TestGrantAuthorizedUseAllowsCreatorAdmission(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner":  authz.WorkspaceRoleOwner,
		"collab": authz.WorkspaceRoleCollaborator,
		"other":  authz.WorkspaceRoleCollaborator,
	}
	svc, store := newSharedTestService(t, roles)
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", UsePolicyOwner)
	if err := store.InsertSharedSecretUse(context.Background(), &SharedSecretUse{
		SecretID: item.ID, WorkspaceID: "ws-1", TaskID: "task-grant", ActorUserID: "collab",
		AutomationRunID: "run-1", EnvKey: "TEAM_KEY", GrantAuthorized: true,
	}); err != nil {
		t.Fatalf("insert granted use: %v", err)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("collab"), "task-grant", "collab"); err != nil {
		t.Fatalf("grant creator admission = %v, want allowed", err)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("other"), "task-grant", "other"); !errors.Is(err, ErrSharedSecretNotPermitted) {
		t.Fatalf("other collaborator admission = %v, want denied", err)
	}
	if err := svc.AuthorizeSharedSecretTaskUse(sharedTestContext("owner"), "task-grant", "owner"); err != nil {
		t.Fatalf("owner admission = %v, want allowed", err)
	}
}

func TestRecordSharedSecretUseWritesRow(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", UsePolicyOwner)
	if err := svc.RecordSharedSecretUse(sharedTestContext("creator"), WorkspaceSecretUse{
		TaskID: "task-grant", AutomationRunID: "run-1", EnvKey: "TEAM_KEY", ActorUserID: "creator",
	}, item.ID, "ws-1"); err != nil {
		t.Fatalf("record: %v", err)
	}
	if got := usageCount(t, store, item.ID); got != 1 {
		t.Fatalf("usage rows = %d, want 1", got)
	}
	uses, err := store.ListSharedSecretUses(context.Background(), item.ID, "ws-1", 10)
	if err != nil || len(uses) != 1 || uses[0].TaskID != "task-grant" ||
		uses[0].AutomationRunID != "run-1" || uses[0].ActorUserID != "creator" || uses[0].EnvKey != "TEAM_KEY" {
		t.Fatalf("uses = %+v, %v", uses, err)
	}

	personal := &SecretWithValue{
		Secret: Secret{Name: "PERSONAL_KEY", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "personal-value",
	}
	if err := store.Create(sharedTestContext("owner"), personal); err != nil {
		t.Fatalf("create personal: %v", err)
	}
	if err := svc.RecordSharedSecretUse(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-personal", EnvKey: "PERSONAL_KEY", ActorUserID: "owner",
	}, personal.ID, "ws-1"); err != nil {
		t.Fatalf("record personal: %v", err)
	}
	if got := usageCount(t, store, personal.ID); got != 0 {
		t.Fatalf("personal usage rows = %d, want 0", got)
	}
}

func TestValidateOnlyRecordsNoUsage(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	if _, err := svc.ResolveWorkspaceValue(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "TEAM_KEY", ActorUserID: "owner", ValidateOnly: true,
	}, item.ID, "ws-1"); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got := usageCount(t, store, item.ID); got != 0 {
		t.Fatalf("usage rows = %d, want 0", got)
	}
}

func TestListSharedSecretUsesEnrichesAndLimits(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}
	svc, store := newSharedTestService(t, roles)
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	for i := 0; i < 3; i++ {
		if err := store.InsertSharedSecretUse(context.Background(), &SharedSecretUse{
			SecretID: item.ID, WorkspaceID: "ws-1", TaskID: "task-" + string(rune('a'+i)), ActorUserID: "collab", EnvKey: "TEAM_KEY",
		}); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	names := map[string]string{"collab": "Bruno Lima"}
	titles := map[string]string{"task-a": "Nightly triage"}
	svc.SetSharedSecretUsageEnrichers(
		func(_ context.Context, userID string) (string, error) { return names[userID], nil },
		func(_ context.Context, taskID string) (string, error) { return titles[taskID], nil },
	)
	uses, err := svc.ListSharedSecretUses(sharedTestContext("owner"), item.ID, "ws-1", 50)
	if err != nil || len(uses) != 3 {
		t.Fatalf("uses = %+v, %v", uses, err)
	}
	for _, use := range uses {
		if use.ActorName != "Bruno Lima" {
			t.Fatalf("actor name = %q", use.ActorName)
		}
	}
	if uses[2].TaskTitle != "Nightly triage" {
		t.Fatalf("task title = %q", uses[2].TaskTitle)
	}
	if _, err := svc.ListSharedSecretUses(sharedTestContext("collab"), item.ID, "ws-1", 50); !errors.Is(err, ErrForbidden) {
		t.Fatalf("collaborator uses = %v, want ErrForbidden", err)
	}
}
