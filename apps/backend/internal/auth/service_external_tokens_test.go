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
	if binding.WorkspaceID != "ws-1" || binding.CanCreate() || binding.CanStart() {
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
		if err := f.svc.store.CreateAPIToken(ctx, record); err != nil {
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
