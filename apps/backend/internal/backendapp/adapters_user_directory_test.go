package backendapp

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/user/models"
)

type stubAccounts struct{ users []*models.User }

func (s stubAccounts) ListUsers(context.Context) ([]*models.User, error) { return s.users, nil }

func (s stubAccounts) GetUser(_ context.Context, id string) (*models.User, error) {
	for _, u := range s.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, nil
}

// The member picker is the one place a person's name is shown to someone who
// has no other relationship with them. Listing it unscoped makes every account
// on the instance enumerable from any tenant, which is the cross-tenant leak
// this filter exists to close.
func TestDirectoryIsScopedToTheCallersOrg(t *testing.T) {
	adapter := &userDirectoryAdapter{accounts: stubAccounts{users: []*models.User{
		{ID: "ada", DisplayName: "Ada", OrgID: "org-a", Status: "active"},
		{ID: "grace", DisplayName: "Grace", OrgID: "org-a", Status: "active"},
		{ID: "eve", DisplayName: "Eve", OrgID: "org-b", Status: "active"},
		{ID: "gone", DisplayName: "Gone", OrgID: "org-a", Status: "disabled"},
	}}}

	got, err := adapter.ListDirectory(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("list directory: %v", err)
	}
	ids := map[string]bool{}
	for _, u := range got {
		ids[u.ID] = true
	}
	if !ids["ada"] || !ids["grace"] {
		t.Fatalf("own organization missing from the directory: %+v", got)
	}
	if ids["eve"] {
		t.Fatal("another organization's account is enumerable through the directory")
	}
	if ids["gone"] {
		t.Fatal("a disabled account is pickable")
	}
}

// With organizations off every account carries an empty org, so the same code
// path must return the whole instance rather than nothing.
func TestDirectoryReturnsEveryoneWhenOrgsAreOff(t *testing.T) {
	adapter := &userDirectoryAdapter{accounts: stubAccounts{users: []*models.User{
		{ID: "ada", DisplayName: "Ada", Status: "active"},
		{ID: "grace", DisplayName: "Grace", Status: "active"},
	}}}

	got, err := adapter.ListDirectory(context.Background(), "")
	if err != nil {
		t.Fatalf("list directory: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("directory = %+v, want both accounts on a single-org instance", got)
	}
}

func TestLookupStatusesReturnsRequestedAccountState(t *testing.T) {
	adapter := &userDirectoryAdapter{accounts: stubAccounts{users: []*models.User{
		{ID: "ada", Role: "admin", OrgID: "org-a", Status: "active"},
		{ID: "gone", Role: "member", OrgID: "org-a", Status: "disabled"},
		{ID: "eve", Role: "member", OrgID: "org-b", Status: "active"},
	}}}

	got, err := adapter.LookupStatuses(context.Background(), []string{"ada", "gone", "missing"})
	if err != nil {
		t.Fatalf("lookup statuses: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("statuses = %+v, want only requested existing accounts", got)
	}
	if got["ada"] != (service.UserAccountStatus{Status: "active", Role: "admin", OrgID: "org-a"}) {
		t.Fatalf("ada status = %+v", got["ada"])
	}
	if got["gone"].Status != "disabled" || got["gone"].OrgID != "org-a" {
		t.Fatalf("gone status = %+v", got["gone"])
	}
	if _, ok := got["eve"]; ok {
		t.Fatal("unrequested account returned")
	}
	if _, ok := got["missing"]; ok {
		t.Fatal("missing account returned")
	}
}

type lookupAccounts struct {
	user *models.User
	err  error
}

func (s lookupAccounts) ListUsers(context.Context) ([]*models.User, error) { return nil, nil }

func (s lookupAccounts) GetUser(context.Context, string) (*models.User, error) { return s.user, s.err }

// A read failure must not be reported as a missing account: the caller turns a
// missing account into "user not found" and would hide a database outage.
func TestLookupAccountSeparatesMissingFromReadFailure(t *testing.T) {
	ctx := context.Background()

	found := &userDirectoryAdapter{accounts: lookupAccounts{user: &models.User{ID: "ada", Role: "member", OrgID: "org-a", Status: "active"}}}
	account, ok, err := found.LookupAccount(ctx, "ada")
	if err != nil || !ok || account.OrgID != "org-a" {
		t.Fatalf("found account = %+v ok=%v err=%v", account, ok, err)
	}

	missing := &userDirectoryAdapter{accounts: lookupAccounts{err: sql.ErrNoRows}}
	if _, ok, err := missing.LookupAccount(ctx, "ghost"); err != nil || ok {
		t.Fatalf("missing account ok=%v err=%v, want ok=false and no error", ok, err)
	}

	broken := &userDirectoryAdapter{accounts: lookupAccounts{err: errors.New("database is locked")}}
	if _, ok, err := broken.LookupAccount(ctx, "ada"); err == nil || ok {
		t.Fatalf("read failure ok=%v err=%v, want the error returned", ok, err)
	}
}
