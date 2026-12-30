package backendapp

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const resourcePolicyRefreshInterval = time.Minute

type resourceUserDirectory interface {
	ListUsers(ctx context.Context) ([]*usermodels.User, error)
}

type resourceUserSettings interface {
	GetUserSettings(ctx context.Context, userID string) (*usermodels.UserSettings, error)
}

// resourceCollectionPolicy computes the union of running sessions users with
// collection enabled can access. Results are cached while the in-memory
// running set is unchanged and refreshed on invalidation or a slow safety
// interval, so idle polling does not query the database.
type resourceCollectionPolicy struct {
	runningSessions func() []string
	users           resourceUserDirectory
	settings        resourceUserSettings
	authorize       func(ctx context.Context, sessionID string) error
	authEnforced    func() bool
	now             func() time.Time
	refreshInterval time.Duration

	mu             sync.Mutex
	cachedRunning  []string
	cachedSessions []string
	cachedAt       time.Time
	valid          bool
}

// Invalidate marks the cached policy stale so the next refresh recomputes it.
func (p *resourceCollectionPolicy) Invalidate() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.valid = false
	p.mu.Unlock()
}

func (p *resourceCollectionPolicy) BackgroundSessions(ctx context.Context) []string {
	if p == nil || p.runningSessions == nil {
		return nil
	}
	running := uniqueSortedStrings(p.runningSessions())
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.now != nil {
		now = p.now()
	}
	interval := p.refreshInterval
	if interval <= 0 {
		interval = resourcePolicyRefreshInterval
	}
	if p.valid && now.Sub(p.cachedAt) < interval && slices.Equal(running, p.cachedRunning) {
		return slices.Clone(p.cachedSessions)
	}
	selected := p.compute(ctx, running)
	p.cachedRunning = slices.Clone(running)
	p.cachedSessions = slices.Clone(selected)
	p.cachedAt = now
	p.valid = true
	return selected
}

func (p *resourceCollectionPolicy) compute(ctx context.Context, running []string) []string {
	if len(running) == 0 || p.settings == nil {
		return nil
	}
	if p.authEnforced == nil || !p.authEnforced() {
		return p.defaultUserSessions(ctx, running)
	}
	if p.users == nil {
		return nil
	}
	users, err := p.users.ListUsers(ctx)
	if err != nil {
		return nil
	}
	selected := make(map[string]bool)
	for _, user := range users {
		if !activeResourceUser(user) {
			continue
		}
		settings, err := p.settings.GetUserSettings(ctx, user.ID)
		if err != nil || !settings.SystemMetricsDisplay.WantsAllSessionCollection() {
			continue
		}
		p.selectUserSessions(ctx, user, running, selected)
	}
	out := make([]string, 0, len(selected))
	for sessionID := range selected {
		out = append(out, sessionID)
	}
	slices.Sort(out)
	return out
}

func (p *resourceCollectionPolicy) defaultUserSessions(ctx context.Context, running []string) []string {
	settings, err := p.settings.GetUserSettings(ctx, userstore.DefaultUserID)
	if err != nil || !settings.SystemMetricsDisplay.WantsAllSessionCollection() {
		return nil
	}
	return slices.Clone(running)
}

func (p *resourceCollectionPolicy) selectUserSessions(
	ctx context.Context,
	user *usermodels.User,
	running []string,
	selected map[string]bool,
) {
	userCtx := authn.WithIdentity(ctx, authn.Identity{
		UserID: user.ID,
		Role:   authn.Role(user.Role),
		OrgID:  user.OrgID,
	})
	for _, sessionID := range running {
		if selected[sessionID] || p.authorize == nil {
			selected[sessionID] = true
			continue
		}
		if p.authorize(userCtx, sessionID) == nil {
			selected[sessionID] = true
		}
	}
}

func activeResourceUser(user *usermodels.User) bool {
	return user != nil && user.ID != "" &&
		(user.Status == "" || user.Status == usermodels.StatusActive)
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}
