package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/auth/authn"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

type fakeResourceUsers struct {
	users    []*usermodels.User
	settings map[string]*usermodels.UserSettings
}

func (f fakeResourceUsers) ListUsers(context.Context) ([]*usermodels.User, error) {
	return f.users, nil
}

func (f fakeResourceUsers) GetUserSettings(_ context.Context, userID string) (*usermodels.UserSettings, error) {
	if settings, ok := f.settings[userID]; ok {
		return settings, nil
	}
	return &usermodels.UserSettings{UserID: userID}, nil
}

func boolPtr(value bool) *bool { return &value }

// @covers AC-PLATFORM-RESOURCES-001.6
func TestResourceCollectionPolicyDefaultsAndUnion(t *testing.T) {
	first := executionWithAgentCtl(t, &lifecycle.AgentExecution{ID: "exec-1", SessionID: "session-1"})
	second := executionWithAgentCtl(t, &lifecycle.AgentExecution{ID: "exec-2", SessionID: "session-2"})
	noClient := &lifecycle.AgentExecution{ID: "exec-3", SessionID: "session-3"}
	manager := metricExecutionListStub{executions: []*lifecycle.AgentExecution{first, second, noClient}}
	running := func() []string { return runningResourceSessions(manager) }

	disabled := resourceCollectionPolicy{
		runningSessions: running,
		users:           fakeResourceUsers{},
		settings:        fakeResourceUsers{settings: map[string]*usermodels.UserSettings{}},
	}
	if got := disabled.BackgroundSessions(context.Background()); len(got) != 2 ||
		got[0] != "session-1" || got[1] != "session-2" {
		t.Fatalf("default background sessions = %v, want both live sessions", got)
	}

	off := disabled
	off.settings = fakeResourceUsers{settings: map[string]*usermodels.UserSettings{
		"default-user": {UserID: "default-user", SystemMetricsDisplay: usermodels.SystemMetricsDisplaySettings{CollectAllSessions: boolPtr(false)}},
	}}
	if got := off.BackgroundSessions(context.Background()); len(got) != 0 {
		t.Fatalf("off background sessions = %v, want none", got)
	}

	users := fakeResourceUsers{
		users: []*usermodels.User{
			{ID: "user-a", Role: usermodels.RoleMember, Status: usermodels.StatusActive},
			{ID: "user-b", Role: usermodels.RoleMember, Status: usermodels.StatusActive},
			{ID: "user-c", Role: usermodels.RoleMember, Status: usermodels.StatusActive},
		},
		settings: map[string]*usermodels.UserSettings{
			"user-a": {SystemMetricsDisplay: usermodels.SystemMetricsDisplaySettings{CollectAllSessions: boolPtr(false)}},
			"user-b": {},
			"user-c": {},
		},
	}
	enforced := resourceCollectionPolicy{
		runningSessions: running,
		users:           users,
		settings:        users,
		authEnforced:    func() bool { return true },
		authorize: func(ctx context.Context, sessionID string) error {
			identity, _ := authn.IdentityFromContext(ctx)
			if identity.UserID == "user-b" && sessionID == "session-1" {
				return nil
			}
			return errors.New("denied")
		},
	}
	if got := enforced.BackgroundSessions(context.Background()); len(got) != 1 || got[0] != "session-1" {
		t.Fatalf("union background sessions = %v, want user-b accessible session-1", got)
	}
	users.settings["user-b"] = &usermodels.UserSettings{
		SystemMetricsDisplay: usermodels.SystemMetricsDisplaySettings{CollectAllSessions: boolPtr(false)},
	}
	users.settings["user-c"] = &usermodels.UserSettings{}
	enforced.authorize = func(ctx context.Context, sessionID string) error {
		identity, _ := authn.IdentityFromContext(ctx)
		if identity.UserID == "user-c" && sessionID == "session-2" {
			return nil
		}
		return errors.New("denied")
	}
	if got := enforced.BackgroundSessions(context.Background()); len(got) != 1 || got[0] != "session-2" {
		t.Fatalf("off user with on peer = %v, want session-2 from the on user", got)
	}
	users.users = append(users.users, &usermodels.User{
		ID: "user-d", Role: usermodels.RoleMember, Status: usermodels.StatusDisabled,
	})
	users.settings["user-d"] = &usermodels.UserSettings{}
	if got := enforced.BackgroundSessions(context.Background()); len(got) != 1 || got[0] != "session-2" {
		t.Fatalf("disabled user background sessions = %v, want session-2 only", got)
	}
}
