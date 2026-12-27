package orchestrator

import (
	"context"
	"errors"
	"sync"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

// Mid-turn provider failover is the dynamic agent profile opt-in exception to
// the pre-result safety contract of dynamic routing. By default a classified
// provider failure that arrives after the attempt produced output or effects
// never replaces the provider; the session keeps its ordinary recovery
// surface. When the dynamic profile that drives the route enables
// MidTurnFailoverEnabled, a provider-capacity failure instead performs
// the same atomic Try next route action a person would submit, once per
// route generation. The failed prompt and its tools are never replayed: the
// successor receives only the bounded continuation package built from durable
// task state, which tells it to continue the existing work.

const (
	// midTurnFailoverAdmissionAttempts bounds how long the detached worker
	// waits for the failed turn to settle before giving up. The failure
	// handlers complete the turn under the session guard the worker also
	// takes, so in practice the first attempt is admitted.
	midTurnFailoverAdmissionAttempts = 20
	midTurnFailoverAdmissionDelay    = 100 * time.Millisecond
)

// midTurnContinuationPrompt starts an automatic mid-turn successor. The earlier
// request reaches it only as reference data in the continuation package.
const midTurnContinuationPrompt = "A previous agent worked on this task and stopped at a provider limit. " +
	"Continue its unfinished work. First inspect the workspace, the plan and the continuation package, " +
	"which lists the user's requests. Do not repeat work or start jobs that are already done or running."

// midTurnSuccessorPrompt replaces the earlier request but keeps plan mode, so a
// planning session does not start to implement after a handoff.
func midTurnSuccessorPrompt(session *models.TaskSession, previous capturedPrompt) capturedPrompt {
	planMode, _ := session.Metadata[metaKeyPlanMode].(bool)
	return capturedPrompt{text: midTurnContinuationPrompt, planMode: previous.planMode || planMode}
}

var errMidTurnFailoverNotAdmissible = errors.New("mid-turn provider failover is no longer admissible")

// midTurnProviderCapacityFailure reports whether a classified failure is a
// provider-capacity condition another candidate can serve. It includes the
// rate-limit, quota, unavailable, overloaded, and model-capacity codes that
// permit cross-candidate fallback. CodeProviderResourceExhausted is excluded
// because its Cursor classification forbids fallback. Local network and
// agent-transport failures, account restrictions, credential or configuration
// errors, user denials, task/runtime errors, and unclassified failures are
// also excluded.
func midTurnProviderCapacityFailure(classified *routingerr.Error) bool {
	if classified == nil || !classified.FallbackAllowed {
		return false
	}
	switch classified.Code {
	case routingerr.CodeRateLimited, routingerr.CodeQuotaLimited,
		routingerr.CodeProviderUnavailable, routingerr.CodeProviderOverloaded,
		routingerr.CodeModelCapacity:
		return true
	default:
		return false
	}
}

// midTurnEvidence reports current, known evidence that the failed attempt
// produced output or effects. Pre-result-safe failures keep the ordinary
// policy path, and unknown evidence fails closed.
func midTurnEvidence(data watcher.AgentEventData) bool {
	return data.DynamicRouteAttempt && data.EvidenceKnown && data.AgentExecutionID != "" &&
		(data.OutputObserved || data.EffectObserved)
}

// midTurnCurrentAttempt fences the trigger on the live dynamic prompt
// attempt: the execution and prompt generation captured when the prompt
// began must still own the session's evidence record. A late failure of an
// earlier attempt, or one whose evidence was reset, never hands off. A turn
// the agent started itself has no such record and uses its own fence.
func (s *Service) midTurnCurrentAttempt(data watcher.AgentEventData, session *models.TaskSession) bool {
	if isTerminalSessionState(session.State) {
		return false
	}
	if s.agentStartedTurnFailed(data) {
		return true
	}
	return midTurnEvidence(data) && data.PromptGeneration != 0 &&
		s.currentDynamicPromptAttempt(data.SessionID, data.AgentExecutionID, data.PromptGeneration)
}

// agentStartedTurnFailed reports the failure of a turn the agent began by
// itself after its dispatched prompt settled. The lifecycle manager marks such
// a failure only for the live execution. An attempt record means that a newer
// prompt owns the session.
func (s *Service) agentStartedTurnFailed(data watcher.AgentEventData) bool {
	if !data.NativeAsyncFailure || !data.DynamicRouteAttempt || data.AgentExecutionID == "" {
		return false
	}
	_, prompted := s.promptAttemptForSession(data.SessionID)
	return !prompted
}

type midTurnFailoverFailure struct {
	executionProfileID string
	code               routingerr.Code
	turnID             string
}

const midTurnFailoverExecutionHistoryLimit = 64

// midTurnFailoverChain records the consecutive automatic handoffs of one
// session since its last completed turn. failedGeneration is the generation
// whose failure owns the pending or finished handoff; successorGeneration is
// the generation that handoff claimed (zero until it is claimed).
// failedExecutions keeps a bounded recent history so a redelivered failure
// is not charged to the successor's generation.
type midTurnFailoverChain struct {
	failedGeneration     int64
	successorGeneration  int64
	failures             []midTurnFailoverFailure
	failedExecutions     map[string]struct{}
	failedExecutionOrder []string
}

type midTurnFailoverState struct {
	mu     sync.Mutex
	chains map[string]*midTurnFailoverChain
}

// claimMidTurnFailover admits at most one automatic handoff per failed route
// generation and stops a chain that sees the same classified code on the
// same candidate again before any turn completes.
func (st *midTurnFailoverState) claim(
	sessionID string,
	generation int64,
	executionID, executionProfileID string,
	code routingerr.Code,
) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.chains == nil {
		st.chains = make(map[string]*midTurnFailoverChain)
	}
	chain := st.chains[sessionID]
	if chain != nil {
		if _, seen := chain.failedExecutions[executionID]; seen || chain.failedGeneration == generation {
			// A redelivery of a failure that already handed off, or a second
			// failure in a generation that already handed off.
			return false
		}
		if chain.successorGeneration != generation {
			// The route changed by other means since the last automatic
			// handoff, so this failure starts a new chain.
			chain = &midTurnFailoverChain{
				failedExecutions:     chain.failedExecutions,
				failedExecutionOrder: chain.failedExecutionOrder,
			}
		}
	} else {
		chain = &midTurnFailoverChain{}
	}
	chain.recordFailedExecution(executionID)
	for _, failure := range chain.failures {
		if failure.executionProfileID == executionProfileID && failure.code == code {
			// Keep the record so redeliveries of this failure stay declined.
			chain.failedGeneration = generation
			chain.successorGeneration = 0
			st.chains[sessionID] = chain
			return false
		}
	}
	chain.failures = append(chain.failures, midTurnFailoverFailure{executionProfileID: executionProfileID, code: code})
	chain.failedGeneration = generation
	chain.successorGeneration = 0
	st.chains[sessionID] = chain
	return true
}

func (chain *midTurnFailoverChain) recordFailedExecution(executionID string) {
	if chain.failedExecutions == nil {
		chain.failedExecutions = make(map[string]struct{})
	}
	if _, exists := chain.failedExecutions[executionID]; exists {
		return
	}
	if len(chain.failedExecutionOrder) == midTurnFailoverExecutionHistoryLimit {
		oldest := chain.failedExecutionOrder[0]
		delete(chain.failedExecutions, oldest)
		copy(chain.failedExecutionOrder, chain.failedExecutionOrder[1:])
		last := len(chain.failedExecutionOrder) - 1
		chain.failedExecutionOrder[last] = ""
		chain.failedExecutionOrder = chain.failedExecutionOrder[:last]
	}
	chain.failedExecutions[executionID] = struct{}{}
	chain.failedExecutionOrder = append(chain.failedExecutionOrder, executionID)
}

// pending reports whether the handoff claimed for generation still owns the
// session, i.e. no completed turn reset the chain in the meantime.
func (st *midTurnFailoverState) pending(sessionID string, generation int64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	chain := st.chains[sessionID]
	return chain != nil && chain.failedGeneration == generation && chain.successorGeneration == 0
}

func (st *midTurnFailoverState) recordSuccessor(sessionID string, failedGeneration, successorGeneration int64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	chain := st.chains[sessionID]
	if chain == nil || chain.failedGeneration != failedGeneration {
		return
	}
	chain.successorGeneration = successorGeneration
}

func (st *midTurnFailoverState) reset(sessionID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.chains, sessionID)
}

// resetMidTurnFailoverChain ends a session's consecutive-failure chain after
// a turn completes, so a later failure is not treated as a repeat.
func (s *Service) resetMidTurnFailoverChain(sessionID string) {
	if sessionID == "" {
		return
	}
	s.midTurnFailovers.reset(sessionID)
}

// profileAllowsMidTurnFailover reads the opt-in of the dynamic profile that
// drives the session's route. Any lookup failure keeps the default (off).
func (s *Service) profileAllowsMidTurnFailover(ctx context.Context, session *models.TaskSession) bool {
	if session == nil || session.AgentProfileID == "" || s.profileExecutionResolver == nil {
		return false
	}
	return s.profileExecutionResolver.MidTurnFailoverEnabled(ctx, session.AgentProfileID)
}

// scheduleMidTurnProviderFailover runs after the ordinary failure route
// declined a classified failure. It never changes that decline: the caller
// still settles the failed turn into its normal recovery state. When the
// failure qualifies, a detached worker then submits one automatic Try next
// for the failed generation once that turn has settled.
func (s *Service) scheduleMidTurnProviderFailover(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	classified *routingerr.Error,
) <-chan bool {
	if session == nil || !midTurnProviderCapacityFailure(classified) || !s.midTurnCurrentAttempt(data, session) ||
		sessionHasWakeupHold(session) || s.isOfficeSession(ctx, session.ID) ||
		!s.profileAllowsMidTurnFailover(ctx, session) {
		return nil
	}
	generation := session.RouteGeneration
	if !s.midTurnFailovers.claim(session.ID, generation, data.AgentExecutionID, session.ExecutionProfileID, classified.Code) {
		s.logger.Info("mid-turn provider failover declined; route left for manual recovery",
			zap.String("session_id", session.ID), zap.Int64("route_generation", generation),
			zap.String("error_code", string(classified.Code)))
		return nil
	}
	s.dynamicSuccessorMu.Lock()
	if s.dynamicSuccessorStopped {
		s.dynamicSuccessorMu.Unlock()
		return nil
	}
	if s.dynamicSuccessorCtx == nil {
		s.dynamicSuccessorCtx, s.dynamicSuccessorCancel = context.WithCancel(context.Background())
	}
	workerCtx := s.dynamicSuccessorCtx
	s.dynamicSuccessorWorkers.Add(1)
	s.dynamicSuccessorMu.Unlock()
	sessionID, executionID := session.ID, data.AgentExecutionID
	failure := midTurnFailoverFailure{
		executionProfileID: session.ExecutionProfileID, code: classified.Code, turnID: data.TurnID,
	}
	// Some routing callers only need the scheduling side effect. Never block the worker on a reader.
	handedOff := make(chan bool, 1)
	go func() {
		defer s.dynamicSuccessorWorkers.Done()
		runCtx, cancel := context.WithTimeout(workerCtx, dynamicSuccessorDetachedTimeout)
		defer cancel()
		handedOff <- s.runMidTurnProviderFailover(runCtx, sessionID, executionID, generation, failure)
	}()
	return handedOff
}

func (s *Service) runMidTurnProviderFailover(
	ctx context.Context,
	sessionID, executionID string,
	generation int64,
	failure midTurnFailoverFailure,
) bool {
	request := RouteActionRequest{
		SessionID: sessionID, Action: RouteActionTryNext, ExpectedGeneration: generation, Automatic: true,
	}
	admit := func(ctx context.Context) bool {
		return s.midTurnFailoverAdmissible(ctx, sessionID, executionID, generation)
	}
	var result *RouteActionResult
	var err error
	for attempt := 0; attempt < midTurnFailoverAdmissionAttempts; attempt++ {
		result, err = s.applyAutomaticRouteAction(ctx, request, admit)
		if !errors.Is(err, ErrRouteActionActiveTurn) {
			break
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(midTurnFailoverAdmissionDelay):
		}
	}
	if err != nil {
		s.logger.Warn("mid-turn provider failover did not run; route left for manual recovery",
			zap.String("session_id", sessionID), zap.Int64("route_generation", generation), zap.Error(err))
		return false
	}
	if result != nil {
		s.midTurnFailovers.recordSuccessor(sessionID, generation, result.RouteGeneration)
		if result.State == dynamicRouteStatusWaiting {
			// No candidate could take over: the route is exhausted, which is
			// where an opted-in automatic failed-route retry applies.
			s.scheduleFailedRouteAutoRetry(ctx, sessionID, dynamicruntime.FailedRouteFailure{
				ExecutionProfileID: failure.executionProfileID, Code: failure.code, TurnID: failure.turnID,
			})
		}
	}
	return result != nil && !failedRouteAutoRetryStatus(result.State)
}

// midTurnFailoverAdmissible confirms, under the route-action lock, that the
// failed generation still owns a settled session: no completed turn reset the
// chain, the route did not move, and no other execution took the session. The
// execution projection is empty once the failed runtime is cleaned up.
func (s *Service) midTurnFailoverAdmissible(ctx context.Context, sessionID, executionID string, generation int64) bool {
	if !s.midTurnFailovers.pending(sessionID, generation) {
		return false
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	return err == nil && session != nil && !sessionHasWakeupHold(session) &&
		session.RouteGeneration == generation &&
		(session.AgentExecutionID == "" || session.AgentExecutionID == executionID) &&
		session.State == models.TaskSessionStateWaitingForInput
}

// applyAutomaticRouteAction is ApplyRouteAction for an unattended caller: it
// takes the same per-session route-action lock and settled-turn check, and
// hands the request to the same backend route-action transaction. There is
// no caller identity to authorize, so the admit callback re-validates the
// trigger under the lock instead.
func (s *Service) applyAutomaticRouteAction(
	ctx context.Context,
	request RouteActionRequest,
	admit func(context.Context) bool,
) (*RouteActionResult, error) {
	if s.routeActionHandler == nil {
		return nil, errors.New("dynamic route actions are not configured")
	}
	releaseRouteAction := s.acquireRouteActionOperationLock(request.SessionID)
	defer releaseRouteAction()
	if err := s.rejectRouteActionDuringActiveTurn(ctx, request.SessionID); err != nil {
		return nil, err
	}
	if admit != nil && !admit(ctx) {
		return nil, errMidTurnFailoverNotAdmissible
	}
	return s.routeActionHandler(withAutomaticRouteAction(ctx, request.ExpectedGeneration), request)
}

type automaticRouteActionContext struct {
	failedGeneration int64
}

type automaticRouteActionKey struct{}

func withAutomaticRouteAction(ctx context.Context, failedGeneration int64) context.Context {
	return context.WithValue(ctx, automaticRouteActionKey{}, automaticRouteActionContext{
		failedGeneration: failedGeneration,
	})
}

func automaticRouteActionFromContext(ctx context.Context) bool {
	_, automatic := automaticRouteActionGenerationFromContext(ctx)
	return automatic
}

func automaticRouteActionGenerationFromContext(ctx context.Context) (int64, bool) {
	automatic, ok := ctx.Value(automaticRouteActionKey{}).(automaticRouteActionContext)
	return automatic.failedGeneration, ok
}
