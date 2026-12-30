package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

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

type countingResourceUsers struct {
	users []*usermodels.User
}

func (c *countingResourceUsers) ListUsers(context.Context) ([]*usermodels.User, error) {
	return c.users, nil
}

type countingResourceSettings struct {
	calls    int
	disabled map[string]bool
}

func (c *countingResourceSettings) GetUserSettings(_ context.Context, userID string) (*usermodels.UserSettings, error) {
	c.calls++
	off := c.disabled[userID]
	return &usermodels.UserSettings{
		UserID: userID,
		SystemMetricsDisplay: usermodels.SystemMetricsDisplaySettings{
			CollectAllSessions: boolPtr(!off),
		},
	}, nil
}

func boolPtr(value bool) *bool { return &value }

// @covers AC-PLATFORM-RESOURCES-001.6
func TestResourceCollectionPolicyDefaultsAndUnion(t *testing.T) {
	first := executionWithAgentCtl(t, &lifecycle.AgentExecution{ID: "exec-1", SessionID: "session-1"})
	second := executionWithAgentCtl(t, &lifecycle.AgentExecution{ID: "exec-2", SessionID: "session-2"})
	noClient := &lifecycle.AgentExecution{ID: "exec-3", SessionID: "session-3"}
	manager := metricExecutionListStub{executions: []*lifecycle.AgentExecution{first, second, noClient}}
	running := func() []string { return runningResourceSessions(manager) }

	disabled := &resourceCollectionPolicy{
		runningSessions: running,
		users:           fakeResourceUsers{},
		settings:        fakeResourceUsers{settings: map[string]*usermodels.UserSettings{}},
	}
	if got := disabled.BackgroundSessions(context.Background()); len(got) != 2 ||
		got[0] != "session-1" || got[1] != "session-2" {
		t.Fatalf("default background sessions = %v, want both live sessions", got)
	}

	off := &resourceCollectionPolicy{
		runningSessions: running,
		users:           fakeResourceUsers{},
		settings: fakeResourceUsers{settings: map[string]*usermodels.UserSettings{
			"default-user": {UserID: "default-user", SystemMetricsDisplay: usermodels.SystemMetricsDisplaySettings{CollectAllSessions: boolPtr(false)}},
		}},
	}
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
	enforced := &resourceCollectionPolicy{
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
	enforced.Invalidate()
	if got := enforced.BackgroundSessions(context.Background()); len(got) != 1 || got[0] != "session-2" {
		t.Fatalf("off user with on peer = %v, want session-2 from the on user", got)
	}
	users.users = append(users.users, &usermodels.User{
		ID: "user-d", Role: usermodels.RoleMember, Status: usermodels.StatusDisabled,
	})
	users.settings["user-d"] = &usermodels.UserSettings{}
	enforced.Invalidate()
	if got := enforced.BackgroundSessions(context.Background()); len(got) != 1 || got[0] != "session-2" {
		t.Fatalf("disabled user background sessions = %v, want session-2 only", got)
	}
}

// @covers AC-PLATFORM-RESOURCES-001.6
func TestResourceCollectionPolicyCachesQueriesBetweenChanges(t *testing.T) {
	clock := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	users := &usermodels.User{ID: "user-a", Role: usermodels.RoleMember, Status: usermodels.StatusActive}
	directory := &countingResourceUsers{users: []*usermodels.User{
		users, {ID: "user-b"}, {ID: "user-c"}, {ID: "user-d"}, {ID: "user-e"},
	}}
	settings := &countingResourceSettings{}
	running := make([]string, 10)
	for index := range running {
		running[index] = "session-" + string(rune('a'+index))
	}
	authorizeCalls := 0
	policy := &resourceCollectionPolicy{
		runningSessions: func() []string { return running },
		users:           directory,
		settings:        settings,
		authEnforced:    func() bool { return true },
		authorize: func(context.Context, string) error {
			authorizeCalls++
			return errors.New("denied")
		},
		now:             func() time.Time { return clock },
		refreshInterval: time.Minute,
	}

	if got := policy.BackgroundSessions(context.Background()); len(got) != 0 {
		t.Fatalf("denied sessions = %v, want none", got)
	}
	if settings.calls != 5 || authorizeCalls != 50 {
		t.Fatalf("initial policy queries settings=%d authorize=%d, want 5 and 50", settings.calls, authorizeCalls)
	}
	for step := 1; step < 60; step++ {
		clock = clock.Add(time.Second)
		policy.BackgroundSessions(context.Background())
	}
	if settings.calls != 5 || authorizeCalls != 50 {
		t.Fatalf("idle polling queries settings=%d authorize=%d, want unchanged 5 and 50", settings.calls, authorizeCalls)
	}

	clock = clock.Add(time.Second)
	policy.BackgroundSessions(context.Background())
	if settings.calls != 10 || authorizeCalls != 100 {
		t.Fatalf("safety refresh queries settings=%d authorize=%d, want 10 and 100", settings.calls, authorizeCalls)
	}

	policy.Invalidate()
	policy.BackgroundSessions(context.Background())
	if settings.calls != 15 || authorizeCalls != 150 {
		t.Fatalf("invalidated policy queries settings=%d authorize=%d, want 15 and 150", settings.calls, authorizeCalls)
	}

	running = append(running[:9], "session-new")
	policy.BackgroundSessions(context.Background())
	if settings.calls != 20 || authorizeCalls != 200 {
		t.Fatalf("running-set change queries settings=%d authorize=%d, want 20 and 200", settings.calls, authorizeCalls)
	}
}
