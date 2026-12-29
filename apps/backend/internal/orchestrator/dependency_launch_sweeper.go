package orchestrator

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

const dependencyLaunchRetryInterval = 20 * time.Second

type dependencyLaunchSweeper struct {
	mu       sync.Mutex
	cancel   context.CancelFunc
	workers  sync.WaitGroup
	started  bool
	interval time.Duration
}

func newDependencyLaunchSweeper() *dependencyLaunchSweeper {
	return &dependencyLaunchSweeper{interval: dependencyLaunchRetryInterval}
}

func (s *dependencyLaunchSweeper) start(parent context.Context, retry func(context.Context)) bool {
	if s == nil || retry == nil {
		return false
	}
	if parent == nil {
		parent = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return false
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.started = true
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				retry(ctx)
			}
		}
	}()
	return true
}

func (s *dependencyLaunchSweeper) stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.workers.Wait()
	s.mu.Lock()
	s.cancel = nil
	s.started = false
	s.mu.Unlock()
}

func (s *Service) startDependencyLaunchSweeper(ctx context.Context) {
	if s.dependencyLaunchSweeper.start(ctx, s.reconcilePendingDependencyLaunches) {
		s.logger.Info("dependency launch recovery started",
			zap.Duration("interval", s.dependencyLaunchSweeper.interval))
	}
}

func (s *Service) stopDependencyLaunchSweeper() {
	s.dependencyLaunchSweeper.stop()
}
