package orchestrator

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
)

const workflowEarlyStopDrainShutdownTimeout = 500 * time.Millisecond

// launchWorkflowEarlyStopDrain runs outside the event callback that admitted
// the lifecycle prompt. A turn-completion callback can publish a synchronous
// session-state event while holding this session's cancel-in-flight guard;
// the detached worker waits for that guard, then the shared drain revalidates
// promptability and all queue ownership gates.
func (s *Service) launchWorkflowEarlyStopDrain(identity messagequeue.QueueSessionIdentity) bool {
	if s == nil || identity.SessionID == "" {
		return false
	}
	s.workflowEarlyStopDrainMu.Lock()
	if s.workflowEarlyStopDrainStopped {
		s.workflowEarlyStopDrainMu.Unlock()
		return false
	}
	if s.workflowEarlyStopDrainCtx == nil || s.workflowEarlyStopDrainWorkers == nil {
		s.workflowEarlyStopDrainCtx, s.workflowEarlyStopDrainCancel = context.WithCancel(context.Background())
		s.workflowEarlyStopDrainWorkers = &sync.WaitGroup{}
	}
	workerCtx := s.workflowEarlyStopDrainCtx
	workers := s.workflowEarlyStopDrainWorkers
	workers.Add(1)
	s.workflowEarlyStopDrainMu.Unlock()

	go func() {
		defer workers.Done()
		s.drainLifecyclePrompt(workerCtx, identity)
	}()
	return true
}

func (s *Service) resetWorkflowEarlyStopDrainWorkers() error {
	s.workflowEarlyStopDrainMu.Lock()
	defer s.workflowEarlyStopDrainMu.Unlock()
	if s.workflowEarlyStopDrainDone != nil {
		select {
		case <-s.workflowEarlyStopDrainDone:
		default:
			return errors.New("previous workflow early-stop drains are still stopping")
		}
	}
	if s.workflowEarlyStopDrainCancel != nil {
		s.workflowEarlyStopDrainCancel()
	}
	s.workflowEarlyStopDrainStopped = false
	s.workflowEarlyStopDrainCtx, s.workflowEarlyStopDrainCancel = context.WithCancel(context.Background())
	s.workflowEarlyStopDrainWorkers = &sync.WaitGroup{}
	s.workflowEarlyStopDrainDone = nil
	return nil
}

func (s *Service) stopWorkflowEarlyStopDrainWorkers() {
	s.workflowEarlyStopDrainMu.Lock()
	s.workflowEarlyStopDrainStopped = true
	cancel := s.workflowEarlyStopDrainCancel
	workers := s.workflowEarlyStopDrainWorkers
	done := s.workflowEarlyStopDrainDone
	startWait := workers != nil && done == nil
	if startWait {
		done = make(chan struct{})
		s.workflowEarlyStopDrainDone = done
	}
	s.workflowEarlyStopDrainMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if workers == nil {
		return
	}
	if startWait {
		go func() {
			workers.Wait()
			close(done)
		}()
	}
	select {
	case <-done:
	case <-time.After(workflowEarlyStopDrainShutdownTimeout):
		s.logger.Warn("timed out waiting for workflow early-stop queue drains")
	}
}
