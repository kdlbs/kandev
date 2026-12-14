package scheduler_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/routing"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"
)

type cleanupFailureRunSessionLauncher struct {
	calls int
	err   error
}

func (f *cleanupFailureRunSessionLauncher) StartRunSession(
	context.Context,
	*runsmodels.Run,
	*officemodels.AgentInstance,
	service.LaunchContext,
	*service.RouteOverride,
) (service.RunSessionLaunch, error) {
	f.calls++
	return service.RunSessionLaunch{}, f.err
}

func TestDispatch_DoesNotFallbackWhenRunSessionSettlementIsUnconfirmed(t *testing.T) {
	repo := newTestRepoSched(t)
	seedRoutingConfig(t, repo, []routing.ProviderID{"claude-acp", "codex-acp"})
	ss := buildScheduler(t, repo, newFakeTaskStarter())
	providerErr := &routingerr.Error{
		Code: routingerr.CodeProviderUnavailable, Class: routingerr.ClassTransient,
		FallbackAllowed: true, ClassifierRule: "test_provider_unavailable",
	}
	launcher := &cleanupFailureRunSessionLauncher{err: errors.Join(
		providerErr,
		fmt.Errorf("%w: runtime stop failed", service.ErrRunSessionSettlementUnconfirmed),
	)}
	ss.SetRunSessionLauncher(launcher)
	run := seedRun(t, repo, `{}`)

	launched, parked, err := ss.DispatchWithRouting(context.Background(), run, makeAgent(), scheduler.LaunchContext{})
	if err == nil || launched || parked {
		t.Fatalf("dispatch = launched %v, parked %v, err %v; want an unsettled launch error", launched, parked, err)
	}
	if launcher.calls != 1 {
		t.Fatalf("launch calls = %d, want one candidate while cleanup is unconfirmed", launcher.calls)
	}
	attempts, err := repo.ListRouteAttempts(context.Background(), run.ID)
	if err != nil || len(attempts) != 1 || attempts[0].Outcome != scheduler.RouteAttemptOutcomeFailedOther {
		t.Fatalf("route attempts = %+v, err %v; want one non-fallback failure", attempts, err)
	}
}
