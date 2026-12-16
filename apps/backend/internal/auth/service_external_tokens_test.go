package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
)

func allowExternalWorkspace(name string) *ExternalWorkspaceAccess {
	return &ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error { return nil },
		Lookup: func(context.Context, string) (string, bool, error) {
			return name, true, nil
		},
	}
}

func TestExternalAgentTokenMintAndResolve(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(allowExternalWorkspace("Homelab"))
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}

	record, token, err := f.svc.MintExternalAgentToken(ctx, user.ID, "Dot", "ws-1", store.ExternalAgentAccessRead)
	if err != nil {
		t.Fatal(err)
	}
	if !IsExternalAgentTokenFormat(token) || IsPATFormat(token) {
		t.Fatalf("token %q must be external-agent shaped and not a PAT", token)
	}
	if record.Kind != store.APITokenKindExternalAgent || record.Status != store.ExternalAgentStatusActive {
		t.Fatalf("record = %+v", record)
	}
	if record.WorkspaceName != "Homelab" {
		t.Fatalf("workspace name = %q", record.WorkspaceName)
	}
	if record.ExpiresAt == nil || time.Until(*record.ExpiresAt) < 29*24*time.Hour {
		t.Fatalf("expiry = %v, want about 30 days", record.ExpiresAt)
	}

	identity, binding, ok, err := f.svc.ResolveExternalAgentToken(ctx, token)
	if err != nil || !ok {
		t.Fatalf("resolve: ok=%v err=%v", ok, err)
	}
	if identity.UserID != user.ID || identity.Synthetic || identity.TokenID != record.ID {
		t.Fatalf("identity = %+v", identity)
	}
	if binding.WorkspaceID != "ws-1" || binding.Extended || binding.CanCreate() || binding.CanStart() {
		t.Fatalf("binding = %+v", binding)
	}

	// The external token never authenticates on the established PAT path.
	if _, ok, err := f.svc.ResolveBearer(ctx, token); ok || err != nil {
		t.Fatalf("ResolveBearer accepted an external token: ok=%v err=%v", ok, err)
	}
	pat, patToken, err := f.svc.MintToken(ctx, user.ID, "script", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := f.svc.ResolveExternalAgentToken(ctx, patToken); ok || err != nil {
		t.Fatalf("external resolver accepted a PAT: ok=%v err=%v", ok, err)
	}

	if err := f.svc.RevokeToken(ctx, record.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := f.svc.ResolveExternalAgentToken(ctx, token); ok {
		t.Fatal("revoked token must not resolve")
	}
	_ = pat
}

func TestExternalAgentTokenMintRequiresCurrentScopes(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(&ExternalWorkspaceAccess{
		Authorize: func(_ context.Context, _ string, scope authz.Scope) error {
			if scope == authz.ScopeTaskWrite || scope == authz.ScopeSessionPrompt {
				return ErrExternalAgentWorkspaceForbidden
			}
			return nil
		},
		Lookup: func(context.Context, string) (string, bool, error) { return "", true, nil },
	})
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.MintExternalAgentToken(ctx, user.ID, "Dot", "ws-1", store.ExternalAgentAccessRead); err != nil {
		t.Fatalf("read token: %v", err)
	}
	if _, _, err := f.svc.MintExternalAgentToken(ctx, user.ID, "Dot", "ws-1", store.ExternalAgentAccessCreate); !errors.Is(err, ErrExternalAgentWorkspaceForbidden) {
		t.Fatalf("create token error = %v", err)
	}
	if _, _, err := f.svc.MintExternalAgentToken(ctx, user.ID, "Dot", "ws-1", "bogus"); !errors.Is(err, ErrExternalAgentAccessInvalid) {
		t.Fatalf("invalid access error = %v", err)
	}
}

func TestExternalAgentGrantMintAndResolve(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(&ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error { return nil },
		Lookup: func(_ context.Context, workspaceID string) (string, bool, error) {
			return "Name " + workspaceID, true, nil
		},
		List: func(context.Context) ([]ExternalWorkspace, error) {
			return []ExternalWorkspace{{ID: "ws-b", Name: "Name ws-b"}, {ID: "ws-a", Name: "Name ws-a"}}, nil
		},
	})
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	grant := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"ws-b", "ws-a"},
		},
		Access: store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantTasks,
			store.ExternalAgentGrantSessions,
		},
	}
	record, token, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "Manager", grant)
	if err != nil {
		t.Fatal(err)
	}
	if record.WorkspaceID != nil || record.Access == nil || *record.Access != store.ExternalAgentAccessManage {
		t.Fatalf("extended account record = %+v", record)
	}
	if record.WorkspaceScope == nil || record.WorkspaceScope.Mode != store.ExternalAgentWorkspaceModeSelected ||
		len(record.WorkspaceScope.WorkspaceIDs) != 2 || record.WorkspaceScope.WorkspaceIDs[0] != "ws-a" {
		t.Fatalf("record workspace scope = %+v", record.WorkspaceScope)
	}
	if record.CanManage == nil || !*record.CanManage {
		t.Fatalf("record can_manage = %v, want true", record.CanManage)
	}
	identity, binding, ok, err := f.svc.ResolveExternalAgentToken(ctx, token)
	if err != nil || !ok {
		t.Fatalf("resolve: ok=%v err=%v", ok, err)
	}
	if identity.UserID != user.ID || !binding.Extended || !binding.AllowsWorkspace("ws-a") || !binding.AllowsWorkspace("ws-b") ||
		binding.AllowsWorkspace("ws-c") || !binding.AllowsManagement(store.ExternalAgentGrantTasks) ||
		!binding.AllowsManagement(store.ExternalAgentGrantTasks, store.ExternalAgentGrantSessions) ||
		binding.AllowsManagement(store.ExternalAgentGrantTasks, store.ExternalAgentGrantDelete) ||
		!binding.CanCreate() || !binding.CanStart() {
		t.Fatalf("resolved binding = %+v", binding)
	}
	stored, err := f.svc.store.GetAPITokenByHash(ctx, HashToken(token))
	if err != nil {
		t.Fatal(err)
	}
	if stored.WorkspaceID != nil || stored.Access != nil {
		t.Fatalf("extended token populated legacy columns: %+v", stored)
	}
}

func TestAllAccessibleWorkspaceManagementGrantNeedsNoExistingWorkspace(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(&ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error {
			return ErrExternalAgentWorkspaceForbidden
		},
		List: func(context.Context) ([]ExternalWorkspace, error) {
			return []ExternalWorkspace{}, nil
		},
		AuthorizeOrganization: func(context.Context, authz.Scope) error {
			return ErrExternalAgentWorkspaceForbidden
		},
	})
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	grant := store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	}
	record, token, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "Workspace creator", grant)
	if err != nil {
		t.Fatalf("mint all-accessible workspace manager: %v", err)
	}
	if record.CanManage == nil || !*record.CanManage {
		t.Fatalf("record can_manage = %v, want true", record.CanManage)
	}
	identity, binding, ok, err := f.svc.ResolveExternalAgentToken(ctx, token)
	if err != nil || !ok {
		t.Fatalf("resolve: ok=%v err=%v", ok, err)
	}
	if identity.UserID != user.ID || !binding.AllowsManagement(store.ExternalAgentGrantWorkspaces) {
		t.Fatalf("resolved binding = %+v", binding)
	}
	listed, err := f.svc.ListTokens(ctx, user.ID)
	if err != nil {
		t.Fatalf("list after mint: %v", err)
	}
	listedRecord := findTokenByID(t, listed, record.ID)
	if listedRecord.CanManage == nil || !*listedRecord.CanManage {
		t.Fatalf("listed record can_manage = %v, want true", listedRecord.CanManage)
	}
}

func TestExternalAgentGrantRejectsInvalidOptIns(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(allowExternalWorkspace("Homelab"))
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	base := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"ws-1"}},
		Access:         store.ExternalAgentAccessManage,
	}
	for _, grants := range [][]string{
		{}, {store.ExternalAgentGrantConfigureExecution}, {store.ExternalAgentGrantDelete},
	} {
		grant := base
		grant.ManagementGrants = grants
		if _, _, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "Invalid", grant); !errors.Is(err, ErrExternalAgentGrantInvalid) {
			t.Errorf("grants %v error = %v, want ErrExternalAgentGrantInvalid", grants, err)
		}
	}
}

func TestAgentProfilesGrantSupportsOfficeWorkspaceManagersAndLiveOrgManagers(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	workspaceManage := true
	officeWorkspace := true
	orgConfigManage := false
	f.svc.SetExternalWorkspaceAccess(&ExternalWorkspaceAccess{
		Authorize: func(_ context.Context, workspaceID string, scope authz.Scope) error {
			if workspaceID == "ws-a" && scope == authz.ScopeWorkspaceRead {
				return nil
			}
			if workspaceID == "ws-a" && scope == authz.ScopeWorkspaceManage && workspaceManage {
				return nil
			}
			return ErrExternalAgentWorkspaceForbidden
		},
		Lookup: func(context.Context, string) (string, bool, error) { return "Office", true, nil },
		OfficeWorkspace: func(_ context.Context, workspaceID string) (bool, error) {
			return workspaceID == "ws-a" && officeWorkspace, nil
		},
		AuthorizeOrganization: func(context.Context, authz.Scope) error {
			if orgConfigManage {
				return nil
			}
			return ErrExternalAgentWorkspaceForbidden
		},
	})
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	grant := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"ws-a"},
		},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantAgentProfiles},
	}

	officeRecord, _, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "Office profile manager", grant)
	if err != nil {
		t.Fatalf("mint for workspace manager: %v", err)
	}
	if officeRecord.CanManage == nil || !*officeRecord.CanManage {
		t.Fatalf("workspace manager token can_manage = %v, want true", officeRecord.CanManage)
	}

	officeWorkspace = false
	listed, err := f.svc.ListTokens(ctx, user.ID)
	if err != nil {
		t.Fatalf("list after Office workflow removal: %v", err)
	}
	listedOffice := findTokenByID(t, listed, officeRecord.ID)
	if listedOffice.CanManage == nil || *listedOffice.CanManage {
		t.Fatalf("Kanban-only manager token can_manage = %v, want false", listedOffice.CanManage)
	}
	if _, _, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "Kanban-only profile manager", grant); !errors.Is(err, ErrExternalAgentWorkspaceForbidden) {
		t.Fatalf("mint for Kanban-only workspace manager = %v, want forbidden", err)
	}

	workspaceManage = false
	orgConfigManage = true
	listed, err = f.svc.ListTokens(ctx, user.ID)
	if err != nil {
		t.Fatalf("list after organization role change: %v", err)
	}
	listedOffice = findTokenByID(t, listed, officeRecord.ID)
	if listedOffice.CanManage == nil || !*listedOffice.CanManage {
		t.Fatalf("token after organization scope gain can_manage = %v, want true", listedOffice.CanManage)
	}

	orgConfigManage = false
	listed, err = f.svc.ListTokens(ctx, user.ID)
	if err != nil {
		t.Fatalf("list after both scopes are removed: %v", err)
	}
	listedOffice = findTokenByID(t, listed, officeRecord.ID)
	if listedOffice.CanManage == nil || *listedOffice.CanManage {
		t.Fatalf("token after authority loss can_manage = %v, want false", listedOffice.CanManage)
	}

	workspaceManage = false
	officeWorkspace = false
	orgConfigManage = false
	if _, _, err := f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, "No profile authority", grant); !errors.Is(err, ErrExternalAgentWorkspaceForbidden) {
		t.Fatalf("mint without Office or organization authority = %v, want forbidden", err)
	}
}

func findTokenByID(t *testing.T, tokens []*store.APIToken, id string) *store.APIToken {
	t.Helper()
	for _, token := range tokens {
		if token.ID == id {
			return token
		}
	}
	t.Fatalf("token %q was not returned", id)
	return nil
}

func TestExternalAgentTokenListMarksStatus(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	active := "ws-active"
	missing := "ws-missing"
	expiredWorkspace := "ws-expired"
	access := store.ExternalAgentAccessRead
	f.svc.SetExternalWorkspaceAccess(&ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error { return nil },
		Lookup: func(_ context.Context, workspaceID string) (string, bool, error) {
			if workspaceID == active {
				return "Active", true, nil
			}
			return "", false, nil
		},
	})
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Hour)
	future := time.Now().UTC().Add(time.Hour)
	records := []*store.APIToken{
		{UserID: user.ID, Name: "active", Prefix: "p1", TokenHash: "h1", WorkspaceID: &active, Access: &access, ExpiresAt: &future},
		{UserID: user.ID, Name: "missing", Prefix: "p2", TokenHash: "h2", WorkspaceID: &missing, Access: &access, ExpiresAt: &future},
		{UserID: user.ID, Name: "expired", Prefix: "p3", TokenHash: "h3", WorkspaceID: &expiredWorkspace, Access: &access, ExpiresAt: &past},
	}
	for _, record := range records {
		grant := store.ExternalAgentGrant{
			WorkspaceScope: store.ExternalAgentWorkspaceScope{
				Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{*record.WorkspaceID},
			},
			Access: *record.Access, LegacyBinding: true,
		}
		if err := f.svc.store.CreateAPITokenWithExternalGrant(ctx, record, grant); err != nil {
			t.Fatal(err)
		}
	}
	pat, _, err := f.svc.MintToken(ctx, user.ID, "pat", 0)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := f.svc.ListTokens(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*store.APIToken{}
	for _, token := range tokens {
		byName[token.Name] = token
	}
	if byName["active"].Status != store.ExternalAgentStatusActive || byName["active"].WorkspaceName != "Active" {
		t.Fatalf("active = %+v", byName["active"])
	}
	if byName["missing"].Status != store.ExternalAgentStatusWorkspaceUnavailable || byName["missing"].WorkspaceName != "" {
		t.Fatalf("missing = %+v", byName["missing"])
	}
	if byName["expired"].Status != store.ExternalAgentStatusExpired {
		t.Fatalf("expired = %+v", byName["expired"])
	}
	if byName["pat"].Kind != store.APITokenKindPersonalAccess {
		t.Fatalf("pat = %+v", byName["pat"])
	}
	_ = pat
}

func TestTokenNameLengthIsBounded(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(allowExternalWorkspace("Homelab"))
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("a", MaxTokenNameBytes+1)
	if _, _, err := f.svc.MintToken(ctx, user.ID, long, 0); !errors.Is(err, ErrValidation) {
		t.Fatalf("personal token name error = %v", err)
	}
	if _, _, err := f.svc.MintExternalAgentToken(ctx, user.ID, long, "ws-1", store.ExternalAgentAccessRead); !errors.Is(err, ErrValidation) {
		t.Fatalf("external token name error = %v", err)
	}
}

// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2
// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8
func TestExternalTokenExpiration(t *testing.T) {
	f := newServiceFixture(t, false)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.SetExternalWorkspaceAccess(allowExternalWorkspace("Homelab"))
	user, _, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	intPtr := func(value int) *int { return &value }
	extendedGrant := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"ws-1"},
		},
		Access: store.ExternalAgentAccessRead,
	}
	paths := []struct {
		name string
		mint func(name string, ttlHours ...*int) (*store.APIToken, string, error)
	}{
		{
			name: "single-workspace",
			mint: func(name string, ttlHours ...*int) (*store.APIToken, string, error) {
				return f.svc.MintExternalAgentToken(ctx, user.ID, name, "ws-1", store.ExternalAgentAccessRead, ttlHours...)
			},
		},
		{
			name: "extended",
			mint: func(name string, ttlHours ...*int) (*store.APIToken, string, error) {
				return f.svc.MintExternalAgentTokenWithGrant(ctx, user.ID, name, extendedGrant, ttlHours...)
			},
		},
	}
	cases := []struct {
		name        string
		ttlHours    []*int
		wantHours   int
		unlimited   bool
		wantInvalid bool
	}{
		{name: "omitted", ttlHours: nil, wantHours: 720},
		{name: "null", ttlHours: []*int{nil}, wantHours: 720},
		{name: "zero", ttlHours: []*int{intPtr(0)}, unlimited: true},
		{name: "one-hour", ttlHours: []*int{intPtr(1)}, wantHours: 1},
		{name: "max-hours", ttlHours: []*int{intPtr(8760)}, wantHours: 8760},
		{name: "negative", ttlHours: []*int{intPtr(-1)}, wantInvalid: true},
		{name: "over-max", ttlHours: []*int{intPtr(8761)}, wantInvalid: true},
	}
	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					beforeList, err := f.svc.ListTokens(ctx, user.ID)
					if err != nil {
						t.Fatal(err)
					}
					tokenName := path.name + "-" + tc.name
					before := time.Now().UTC()
					record, rawToken, err := path.mint(tokenName, tc.ttlHours...)
					after := time.Now().UTC()
					if tc.wantInvalid {
						if !errors.Is(err, ErrExternalAgentTokenTTLInvalid) {
							t.Fatalf("error = %v, want ErrExternalAgentTokenTTLInvalid", err)
						}
						if record != nil || rawToken != "" {
							t.Fatalf("invalid lifetime returned a credential")
						}
						afterList, listErr := f.svc.ListTokens(ctx, user.ID)
						if listErr != nil {
							t.Fatal(listErr)
						}
						if len(afterList) != len(beforeList) {
							t.Fatalf("token count = %d, want unchanged %d", len(afterList), len(beforeList))
						}
						return
					}
					if err != nil {
						t.Fatalf("mint: %v", err)
					}
					if record == nil || !IsExternalAgentTokenFormat(rawToken) {
						t.Fatal("mint must return a record and external token")
					}
					if tc.unlimited {
						if record.ExpiresAt != nil {
							t.Fatalf("expires_at = %v, want null", record.ExpiresAt)
						}
					} else {
						want := time.Duration(tc.wantHours) * time.Hour
						if record.ExpiresAt == nil {
							t.Fatal("expires_at = nil, want finite timestamp")
						}
						if record.ExpiresAt.Before(before.Add(want)) || record.ExpiresAt.After(after.Add(want)) {
							t.Fatalf("expires_at outside expected %s window: got %v", want, *record.ExpiresAt)
						}
					}
					identity, binding, ok, resolveErr := f.svc.ResolveExternalAgentToken(ctx, rawToken)
					if resolveErr != nil || !ok {
						t.Fatalf("resolve active token: ok=%v err=%v", ok, resolveErr)
					}
					if identity.UserID != user.ID || binding.Extended != (path.name == "extended") {
						t.Fatalf("resolved identity/binding mismatch for %s", path.name)
					}
					listed, listErr := f.svc.ListTokens(ctx, user.ID)
					if listErr != nil {
						t.Fatal(listErr)
					}
					stored := findTokenByID(t, listed, record.ID)
					if stored.Status != store.ExternalAgentStatusActive {
						t.Fatalf("listed status = %q, want active", stored.Status)
					}
					if tc.unlimited {
						if stored.ExpiresAt != nil {
							t.Fatalf("listed expires_at = %v, want null", stored.ExpiresAt)
						}
					} else if stored.ExpiresAt == nil || !stored.ExpiresAt.Equal(*record.ExpiresAt) {
						t.Fatal("listed expiration does not match minted expiration")
					}
				})
			}
		})
	}

	t.Run("expiry and revocation apply to both grant shapes", func(t *testing.T) {
		for _, path := range paths {
			t.Run(path.name, func(t *testing.T) {
				unlimitedName := path.name + "-unlimited"
				unlimited, unlimitedToken, err := path.mint(unlimitedName, intPtr(0))
				if err != nil {
					t.Fatalf("mint unlimited: %v", err)
				}
				if _, _, ok, resolveErr := f.svc.ResolveExternalAgentToken(ctx, unlimitedToken); resolveErr != nil || !ok {
					t.Fatalf("unlimited token must resolve before revocation: ok=%v err=%v", ok, resolveErr)
				}
				if err := f.svc.RevokeToken(ctx, unlimited.ID, user.ID); err != nil {
					t.Fatal(err)
				}
				if _, _, ok, resolveErr := f.svc.ResolveExternalAgentToken(ctx, unlimitedToken); resolveErr != nil || ok {
					t.Fatalf("revoked unlimited token resolved: ok=%v err=%v", ok, resolveErr)
				}

				rawToken, prefix, hash, err := GenerateExternalAgentToken()
				if err != nil {
					t.Fatal(err)
				}
				past := time.Now().UTC().Add(-time.Minute)
				expired := &store.APIToken{
					UserID: user.ID, Name: path.name + "-expired", Prefix: prefix,
					TokenHash: hash, ExpiresAt: &past,
				}
				grant := extendedGrant
				grant.LegacyBinding = path.name == "single-workspace"
				if err := f.svc.store.CreateAPITokenWithExternalGrant(ctx, expired, grant); err != nil {
					t.Fatal(err)
				}
				if _, _, ok, resolveErr := f.svc.ResolveExternalAgentToken(ctx, rawToken); resolveErr != nil || ok {
					t.Fatalf("expired token resolved: ok=%v err=%v", ok, resolveErr)
				}
				listed, err := f.svc.ListTokens(ctx, user.ID)
				if err != nil {
					t.Fatal(err)
				}
				expiredListed := findTokenByID(t, listed, expired.ID)
				if expiredListed.Status != store.ExternalAgentStatusExpired {
					t.Fatalf("expired token list status = %q, want expired", expiredListed.Status)
				}
			})
		}
	})
}
