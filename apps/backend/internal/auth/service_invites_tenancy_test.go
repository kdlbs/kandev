package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
)

func TestInvitesAreScopedToCallerOrganization(t *testing.T) {
	f := newTenancyFixture(t)
	inviteA, _, err := f.svc.CreateInvite(f.ctxA, f.adminA.ID, "invite-a@x.dev", "member", 0)
	if err != nil {
		t.Fatalf("create org A invite: %v", err)
	}
	inviteB, tokenB, err := f.svc.CreateInvite(f.ctxB, f.adminB.ID, "invite-b@x.dev", "member", 0)
	if err != nil {
		t.Fatalf("create org B invite: %v", err)
	}
	if inviteA.OrgID != "org-a" || inviteB.OrgID != "org-b" {
		t.Fatalf("invite orgs = %q/%q, want org-a/org-b", inviteA.OrgID, inviteB.OrgID)
	}

	assertInviteIDs(t, listInviteIDs(t, f, f.ctxA), inviteA.ID)
	assertInviteIDs(t, listInviteIDs(t, f, f.ctxB), inviteB.ID)

	if err := f.svc.DeleteInvite(f.ctxA, inviteB.ID); !errors.Is(err, ErrInviteNotFound) {
		t.Fatalf("delete foreign invite: %v, want ErrInviteNotFound", err)
	}
	if _, err := f.svc.InspectInvite(context.Background(), tokenB); err != nil {
		t.Fatalf("foreign rejection revoked the other organization's invite: %v", err)
	}
	assertInviteIDs(t, listInviteIDs(t, f, f.ctxB), inviteB.ID)

	if err := f.svc.DeleteInvite(f.ctxA, inviteA.ID); err != nil {
		t.Fatalf("delete own invite: %v", err)
	}
	assertInviteIDs(t, listInviteIDs(t, f, f.ctxA))
}

func TestInvitesKeepSingleTeamPathWhenOrganizationsAreOff(t *testing.T) {
	f := newTenancyFixture(t)
	f.svc.cfg.Features.MultiTenancy = false
	_, _, err := f.svc.CreateInvite(f.ctxA, f.adminA.ID, "off-a@x.dev", "member", 0)
	if err != nil {
		t.Fatalf("create org A invite: %v", err)
	}
	inviteB, _, err := f.svc.CreateInvite(f.ctxB, f.adminB.ID, "off-b@x.dev", "member", 0)
	if err != nil {
		t.Fatalf("create org B invite: %v", err)
	}

	listA := listInviteIDs(t, f, f.ctxA)
	if len(listA) != 2 {
		t.Fatalf("tenancy off list = %d invites, want 2", len(listA))
	}
	if err := f.svc.DeleteInvite(f.ctxA, inviteB.ID); err != nil {
		t.Fatalf("tenancy off must allow the previous unscoped delete: %v", err)
	}
}

func TestInviteAdministrationRejectsMissingOrganizationScope(t *testing.T) {
	f := newTenancyFixture(t)
	unscoped := authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "operator-without-org", Role: authn.RoleAdmin, Instance: true,
	})
	if _, err := f.svc.ListInvites(unscoped); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("ListInvites without scope: %v, want ErrOrganizationScopeRequired", err)
	}
	if err := f.svc.DeleteInvite(unscoped, "missing"); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("DeleteInvite without scope: %v, want ErrOrganizationScopeRequired", err)
	}
	if _, _, err := f.svc.CreateInvite(unscoped, "operator-without-org", "x@x.dev", "member", 0); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("CreateInvite without scope: %v, want ErrOrganizationScopeRequired", err)
	}
}

func listInviteIDs(t *testing.T, f *tenancyFixture, ctx context.Context) []string {
	t.Helper()
	invites, err := f.svc.ListInvites(ctx)
	if err != nil {
		t.Fatalf("ListInvites: %v", err)
	}
	ids := make([]string, 0, len(invites))
	for _, invite := range invites {
		ids = append(ids, invite.ID)
	}
	return ids
}

func assertInviteIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("invites = %v, want %v", got, want)
	}
	for _, id := range want {
		found := false
		for _, candidate := range got {
			if candidate == id {
				found = true
			}
		}
		if !found {
			t.Fatalf("invite %s missing from %v", id, got)
		}
	}
}
