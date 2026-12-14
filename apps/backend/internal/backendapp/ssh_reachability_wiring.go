package backendapp

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/startup"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	reachabilitypkg "github.com/kdlbs/kandev/apps/backend/internal/executors/reachability"
)

// startSSHReachabilityPoller launches the SSH executor reachability poller
// and registers its Stop on addCleanup, mirroring the third-party
// integration poller wiring alongside it in startAgentInfrastructure.
func startSSHReachabilityPoller(
	ctx context.Context,
	repo reachabilitypkg.Repository,
	intervalSeconds int,
	log *logger.Logger,
	publisher *reachabilitypkg.Publisher,
	addCleanup func(func() error) func() error,
	managed ...reachabilitypkg.ManagedProbe,
) *reachabilitypkg.Poller {
	poller := reachabilitypkg.New(repo, intervalSeconds, log)
	poller.SetPublisher(publisher)
	if len(managed) > 0 {
		poller.SetManagedProbe(managed[0])
	}
	startup.AfterReady(ctx, func() { poller.Start(ctx) })
	addCleanup(func() error { poller.Stop(); return nil })
	return poller
}
