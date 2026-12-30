package backendapp

import (
	"context"
	"sort"

	"github.com/kandev/kandev/internal/auth/authn"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type resourceUserDirectory interface {
	ListUsers(ctx context.Context) ([]*usermodels.User, error)
}

type resourceUserSettings interface {
	GetUserSettings(ctx context.Context, userID string) (*usermodels.UserSettings, error)
}

// resourceCollectionPolicy computes the union of running sessions users with
// collection enabled can access.
type resourceCollectionPolicy struct {
	runningSessions func() []string
	users           resourceUserDirectory
	settings        resourceUserSettings
	authorize       func(ctx context.Context, sessionID string) error
	authEnforced    func() bool
}

func (p resourceCollectionPolicy) BackgroundSessions(ctx context.Context) []string {
	if p.runningSessions == nil {
		return nil
	}
	running := p.runningSessions()
	running = uniqueSortedStrings(running)
	if len(running) == 0 || p.settings == nil {
		return nil
	}
	enforced := p.authEnforced != nil && p.authEnforced()
	if !enforced {
		settings, err := p.settings.GetUserSettings(ctx, userstore.DefaultUserID)
		if err != nil || !settings.SystemMetricsDisplay.WantsAllSessionCollection() {
			return nil
		}
		return running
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
		if user == nil || user.ID == "" || (user.Status != "" && user.Status != usermodels.StatusActive) {
			continue
		}
		settings, err := p.settings.GetUserSettings(ctx, user.ID)
		if err != nil || !settings.SystemMetricsDisplay.WantsAllSessionCollection() {
			continue
		}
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
	out := make([]string, 0, len(selected))
	for sessionID := range selected {
		out = append(out, sessionID)
	}
	sort.Strings(out)
	return out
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
	sort.Strings(out)
	return out
}
