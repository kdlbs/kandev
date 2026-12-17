package store

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/user/models"
)

func TestPostgresScopedUserUpdatesSerializeAcrossConnections(t *testing.T) {
	db := testutil.OpenRepeatableReadPostgres(t)
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	repo, cleanup, err := Provide(db, db)
	if err != nil {
		t.Fatalf("provide user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	ctx := context.Background()

	createPostgresTenantUser(t, ctx, repo, "keeper", "org-a", models.RoleAdmin)
	target := createPostgresTenantUser(t, ctx, repo, "target", "org-a", models.RoleMember)
	assertConcurrentPartialUpdates(t, ctx, repo, target)
	assertConcurrentDemotions(t, ctx, repo)
}

func assertConcurrentPartialUpdates(t *testing.T, ctx context.Context, repo *sqliteRepository, target *models.User) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, err := repo.UpdateUserRoleStatusInOrg(ctx, target.ID, "org-a", models.RoleAdmin, "")
		results <- err
	}()
	go func() {
		defer wg.Done()
		<-start
		_, err := repo.UpdateUserRoleStatusInOrg(ctx, target.ID, "org-a", "", models.StatusDisabled)
		results <- err
	}()
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("concurrent partial update: %v", err)
		}
	}
	updated, err := repo.GetUser(ctx, target.ID)
	if err != nil {
		t.Fatalf("get updated target: %v", err)
	}
	if updated.Role != models.RoleAdmin || updated.Status != models.StatusDisabled {
		t.Fatalf("partial updates produced %+v, want admin disabled", updated)
	}
}

func assertConcurrentDemotions(t *testing.T, ctx context.Context, repo *sqliteRepository) {
	t.Helper()
	first := createPostgresTenantUser(t, ctx, repo, "admin-one", "org-b", models.RoleAdmin)
	second := createPostgresTenantUser(t, ctx, repo, "admin-two", "org-b", models.RoleAdmin)

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, target := range []*models.User{first, second} {
		target := target
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := repo.UpdateUserRoleStatusInOrg(ctx, target.ID, "org-b", models.RoleMember, "")
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded, rejected := 0, 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrLastActiveAdmin):
			rejected++
		default:
			t.Fatalf("unexpected demotion error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("demotions succeeded=%d rejected=%d, want one of each", succeeded, rejected)
	}
	users, err := repo.ListUsersByOrg(ctx, "org-b")
	if err != nil {
		t.Fatalf("list org users: %v", err)
	}
	activeAdmins := 0
	for _, user := range users {
		if user.Role == models.RoleAdmin && user.Status == models.StatusActive {
			activeAdmins++
		}
	}
	if activeAdmins != 1 {
		t.Fatalf("active admins after concurrent demotions = %d, want 1", activeAdmins)
	}
}

func createPostgresTenantUser(
	t *testing.T, ctx context.Context, repo *sqliteRepository, id, orgID, role string,
) *models.User {
	t.Helper()
	user := &models.User{
		ID:          id,
		Email:       id + "@postgres.test",
		DisplayName: id,
		Role:        role,
		Status:      models.StatusActive,
		OrgID:       orgID,
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatalf("create user %s: %v", id, err)
	}
	return user
}
