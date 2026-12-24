package orchestrator

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const acceptedLaunchShutdownTimeout = 10 * time.Second

var errLaunchServiceStopping = errors.New("session launch refused: service is stopping")

// acceptedLaunchWorkers owns starts that can outlive their session.launch
// response. Stop cancels them and waits for their outcome to be recorded.
type acceptedLaunchWorkers struct {
	mu      sync.Mutex
	stopped bool
	nextID  uint64
	cancels map[uint64]context.CancelFunc
	pending map[string]struct{}
	workers sync.WaitGroup
}

// begin registers one worker. The caller must call done when the worker ends.
func (w *acceptedLaunchWorkers) begin(ctx context.Context) (workerCtx context.Context, done func(), ok bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped {
		return nil, nil, false
	}
	workerCtx, cancel := context.WithCancel(ctx)
	if w.cancels == nil {
		w.cancels = make(map[uint64]context.CancelFunc)
	}
	id := w.nextID
	w.nextID++
	w.cancels[id] = cancel
	w.workers.Add(1)
	return workerCtx, func() {
		cancel()
		w.mu.Lock()
		delete(w.cancels, id)
		w.mu.Unlock()
		w.workers.Done()
	}, true
}

func (w *acceptedLaunchWorkers) markPending(sessionID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending == nil {
		w.pending = make(map[string]struct{})
	}
	w.pending[sessionID] = struct{}{}
}

func (w *acceptedLaunchWorkers) clearPending(sessionID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.pending, sessionID)
}

func (w *acceptedLaunchWorkers) isPending(sessionID string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, ok := w.pending[sessionID]
	return ok
}

func (w *acceptedLaunchWorkers) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = false
}

// stop refuses new workers, cancels the current ones, and reports whether they
// all ended within the timeout.
func (w *acceptedLaunchWorkers) stop(timeout time.Duration) bool {
	w.mu.Lock()
	w.stopped = true
	for _, cancel := range w.cancels {
		cancel()
	}
	w.mu.Unlock()
	drained := make(chan struct{})
	go func() {
		w.workers.Wait()
		close(drained)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-drained:
		return true
	case <-timer.C:
		return false
	}
}

func (s *Service) stopAcceptedLaunches() {
	if !s.acceptedLaunches.stop(acceptedLaunchShutdownTimeout) {
		s.logger.Warn("timed out waiting for accepted session launches during shutdown")
	}
}

// IsAcceptedLaunchPending reports whether an accepted start still owns the
// first agent process of the session.
func (s *Service) IsAcceptedLaunchPending(sessionID string) bool {
	return s.acceptedLaunches.isPending(sessionID)
}

type launchOutcome struct {
	response *LaunchSessionResponse
	err      error
}

// launchStartUntilAccepted returns when the start is accepted, or with its
// outcome when it ends first. An accepted start continues in a service-owned
// worker, which records any later failure on the session.
func (s *Service) launchStartUntilAccepted(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	workerCtx, done, ok := s.acceptedLaunches.begin(ctx)
	if !ok {
		return nil, errLaunchServiceStopping
	}
	if req.Prompt != "" || len(req.Attachments) > 0 {
		workerCtx = withInitialPromptPreview(workerCtx, models.NewInitialPromptPreview(req.Prompt, req.Attachments))
	}
	accepted := make(chan *LaunchSessionResponse, 1)
	finished := make(chan launchOutcome, 1)
	acceptedSessionID := ""
	workerReq := *req
	workerReq.onStartAccepted = func(sessionID, agentProfileID string) {
		acceptedSessionID = sessionID
		s.acceptedLaunches.markPending(sessionID)
		accepted <- &LaunchSessionResponse{
			Success:        true,
			TaskID:         workerReq.TaskID,
			SessionID:      sessionID,
			AgentProfileID: agentProfileID,
			State:          string(models.TaskSessionStateCreated),
		}
	}
	go func() {
		defer done()
		response, err := s.launchStart(workerCtx, &workerReq)
		if acceptedSessionID == "" {
			finished <- launchOutcome{response: response, err: err}
			return
		}
		s.acceptedLaunches.clearPending(acceptedSessionID)
		if err != nil {
			s.logAcceptedLaunchFailure(workerReq.TaskID, acceptedSessionID, err)
		}
	}()

	select {
	case response := <-accepted:
		return response, nil
	case outcome := <-finished:
		return outcome.response, outcome.err
	}
}

func (s *Service) logAcceptedLaunchFailure(taskID, sessionID string, err error) {
	fields := []zap.Field{zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err)}
	if IsBenignLaunchTeardownErr(err) {
		s.logger.Warn("accepted session launch ended early", fields...)
		return
	}
	s.logger.Error("accepted session launch failed", fields...)
}
