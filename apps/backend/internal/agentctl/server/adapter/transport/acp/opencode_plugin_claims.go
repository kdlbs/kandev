package acp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type scheduledTurnOwner struct {
	key        string
	sessionID  string
	generation uint64
	terminal   bool
	gateHeld   bool
	done       chan struct{}
	released   bool
}

// ReserveOpenCodePluginPrompt admits one foreground prompt before the async
// dispatch response. It fails while a scheduled turn owns the connection; the
// returned release must run when the adapter prompt dispatch finishes.
func (a *Adapter) ReserveOpenCodePluginPrompt() (func(), bool) {
	if a == nil {
		return nil, false
	}
	a.promptTurnMu.Lock()
	if a.scheduledTurn != nil && !a.scheduledTurn.released {
		a.promptTurnMu.Unlock()
		return nil, false
	}
	a.pendingPromptAdmissions++
	a.promptTurnMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.promptTurnMu.Lock()
			if a.pendingPromptAdmissions > 0 {
				a.pendingPromptAdmissions--
			}
			a.promptTurnMu.Unlock()
		})
	}, true
}

// OpenCodePluginScheduledTurnActive reports whether an admitted scheduled turn
// currently owns foreground admission.
func (a *Adapter) OpenCodePluginScheduledTurnActive() bool {
	if a == nil {
		return false
	}
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	return a.scheduledTurn != nil && !a.scheduledTurn.released
}

// WaitOpenCodePluginScheduledTurn blocks foreground prompt acceptance until an
// active scheduled run has published its terminal and released ownership.
func (a *Adapter) WaitOpenCodePluginScheduledTurn(ctx context.Context) error {
	if a == nil {
		return nil
	}
	for {
		a.promptTurnMu.Lock()
		owner := a.scheduledTurn
		if owner == nil {
			a.promptTurnMu.Unlock()
			return nil
		}
		done := owner.done
		a.promptTurnMu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		case <-a.lifetimeCtx.Done():
			return context.Cause(a.lifetimeCtx)
		}
	}
}

func releaseScheduledOwnerLocked(a *Adapter, owner *scheduledTurnOwner) {
	if owner == nil || owner.released {
		return
	}
	owner.released = true
	if a.scheduledTurn == owner {
		a.scheduledTurn = nil
	}
	if owner.gateHeld {
		owner.gateHeld = false
		<-a.promptGate
	}
	if owner.done != nil {
		close(owner.done)
		owner.done = nil
	}
}

// OpenCodePluginScheduledBinding returns the root native session generation
// for scheduled-turn observations. The binding is empty until ACP setup binds
// a session and changes with every replacement generation.
func (a *Adapter) OpenCodePluginScheduledBinding() (opencodeplugin.ScheduledTurnBinding, bool) {
	if a == nil {
		return opencodeplugin.ScheduledTurnBinding{}, false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.agentID != openCodeAgentID || a.sessionID == "" || a.nativeGeneration == 0 {
		return opencodeplugin.ScheduledTurnBinding{}, false
	}
	return opencodeplugin.ScheduledTurnBinding{
		NativeSessionID:  a.sessionID,
		NativeGeneration: a.nativeGeneration,
	}, true
}

// OpenCodePluginClaims returns the immutable launch bindings confirmed for the
// current native session. The process manager enriches submission attribution
// and publishes them to the launch host.
func (a *Adapter) OpenCodePluginClaims() []opencodeplugin.Claim {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.agentID != openCodeAgentID || len(a.openCodePluginClaims) == 0 {
		return nil
	}
	claims := make([]opencodeplugin.Claim, 0, len(a.openCodePluginClaims))
	for _, claim := range a.openCodePluginClaims {
		claims = append(claims, claim)
	}
	sort.Slice(claims, func(i, j int) bool { return claims[i].ShellID < claims[j].ShellID })
	return claims
}

// recordOpenCodePluginClaim retains one confirmed launch outside active tool
// calls. Only OpenCode sessions with shared background work enabled produce a
// claim; every other provider and configuration stays unchanged.
func (a *Adapter) recordOpenCodePluginClaimLocked(toolCallID string, promptGeneration uint64, payload *streams.NormalizedPayload, result any) {
	if a == nil || a.agentID != openCodeAgentID || !a.backgroundWorkEnabled || toolCallID == "" || payload == nil {
		return
	}
	shell := payload.ShellExec()
	launch, ok := recognizeOpenCodeBackgroundLaunch(result)
	if !ok || shell == nil || shell.Command == "" {
		return
	}
	work := payload.BackgroundWork()
	candidate := work == nil || work.WorkID == ""
	title := shell.Description
	if !candidate {
		if work.WorkID != launch.ShellID || !work.Unverified || !work.Detached {
			return
		}
		title = cmp.Or(shell.Description, shell.Command)
	}
	if !a.canRecordOpenCodePluginClaimLocked(launch.ShellID) {
		return
	}
	a.openCodePluginClaims[launch.ShellID] = opencodeplugin.Claim{
		Candidate: candidate, WaitVersion: 1,
		ShellID:          launch.ShellID,
		NativeSessionID:  a.sessionID,
		NativeGeneration: a.nativeGeneration,
		WorkID:           launch.ShellID,
		RunID:            launch.ShellID,
		SourceCallID:     toolCallID,
		Title:            title,
		PromptGeneration: promptGeneration,
	}
}

func (a *Adapter) canRecordOpenCodePluginClaimLocked(shellID string) bool {
	_, exists := a.openCodePluginClaims[shellID]
	return !exists && a.sessionID != "" && a.nativeGeneration != 0 && len(a.openCodePluginClaims) < opencodeplugin.MaxClaims
}

// ValidateOpenCodePluginAdmission fences a plugin observation against the
// current native session generation. Shell claims add their own exact claim
// check; scheduled observations require the active foreground owner.
func (a *Adapter) ValidateOpenCodePluginAdmission(admission opencodeplugin.Admission) bool {
	if a == nil {
		return false
	}
	if admission.BehaviorID == opencodeplugin.BehaviorContextWindow {
		return a.contextWindowOwnership.ValidateAdmission(admission)
	}
	if admission.BehaviorID == opencodeplugin.BehaviorScheduledTurns {
		a.promptTurnMu.Lock()
		defer a.promptTurnMu.Unlock()
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.validateScheduledAdmissionLocked(admission)
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.agentID != openCodeAgentID || a.sessionID == "" || a.nativeGeneration == 0 {
		return false
	}
	if admission.NativeSessionID != a.sessionID || admission.NativeGeneration != a.nativeGeneration {
		return false
	}
	if admission.BehaviorID != opencodeplugin.BehaviorShellOutcomes {
		return true
	}
	claim, ok := a.openCodePluginClaims[admission.ClaimKey]
	return ok &&
		claim.NativeSessionID == admission.NativeSessionID &&
		claim.NativeGeneration == admission.NativeGeneration &&
		matchesCommandClaim(claim, admission)
}

// BeginOpenCodePluginAdmission holds the native-session read fence until the
// returned release function runs. A new session, load, resume, or reset needs
// the write side, so it cannot revoke ownership while the plugin observation is
// being committed.
func (a *Adapter) BeginOpenCodePluginAdmission(admission opencodeplugin.Admission) (func(), bool) {
	if a == nil {
		return nil, false
	}
	if admission.BehaviorID == opencodeplugin.BehaviorContextWindow {
		return a.contextWindowOwnership.BeginAdmission(admission)
	}
	if admission.BehaviorID == opencodeplugin.BehaviorScheduledTurns {
		a.promptTurnMu.Lock()
		a.mu.RLock()
		if !a.validateScheduledAdmissionLocked(admission) {
			a.mu.RUnlock()
			a.promptTurnMu.Unlock()
			return nil, false
		}
		return func() {
			a.mu.RUnlock()
			a.promptTurnMu.Unlock()
		}, true
	}
	a.mu.RLock()
	if a.agentID != openCodeAgentID || a.sessionID == "" || a.nativeGeneration == 0 ||
		admission.NativeSessionID != a.sessionID || admission.NativeGeneration != a.nativeGeneration {
		a.mu.RUnlock()
		return nil, false
	}
	if admission.BehaviorID == opencodeplugin.BehaviorShellOutcomes {
		claim, ok := a.openCodePluginClaims[admission.ClaimKey]
		if !ok || claim.NativeSessionID != admission.NativeSessionID ||
			claim.NativeGeneration != admission.NativeGeneration || !matchesCommandClaim(claim, admission) {
			a.mu.RUnlock()
			return nil, false
		}
	}
	return a.mu.RUnlock, true
}

func (a *Adapter) validateScheduledAdmissionLocked(admission opencodeplugin.Admission) bool {
	if a.agentID != openCodeAgentID || a.sessionID == "" || a.nativeGeneration == 0 ||
		admission.NativeSessionID != a.sessionID || admission.NativeGeneration != a.nativeGeneration ||
		a.scheduledTurn == nil || a.scheduledTurn.terminal {
		return false
	}
	key := scheduledAdmissionKey(admission)
	return key != "" && a.scheduledTurn.key == key &&
		a.scheduledTurn.sessionID == admission.NativeSessionID &&
		a.scheduledTurn.generation == admission.NativeGeneration
}

func scheduledAdmissionKey(admission opencodeplugin.Admission) string {
	if key := strings.TrimSpace(admission.ClaimKey); key != "" {
		return key
	}
	if admission.Scheduled == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d", admission.Scheduled.AutomationID, admission.Scheduled.Run)
}

type scheduledAdmissionGate struct {
	adapter  *Adapter
	unlocked bool
}

func (g *scheduledAdmissionGate) unlock() {
	if g.unlocked {
		return
	}
	g.unlocked = true
	g.adapter.mu.RUnlock()
	g.adapter.promptTurnMu.Unlock()
}

func (g *scheduledAdmissionGate) abortOwner(owner *scheduledTurnOwner) {
	if g.unlocked {
		return
	}
	g.unlocked = true
	releaseScheduledOwnerLocked(g.adapter, owner)
	g.adapter.mu.RUnlock()
	g.adapter.promptTurnMu.Unlock()
}

// BeginOpenCodePluginScheduledObservation atomically serializes one scheduled
// observation with foreground prompt admission. The returned callbacks must run
// exactly once: onAbort on a failed durable commit, onCommit after the durable
// commit, and onPublished after terminal publication releases foreground
// ownership.
func (a *Adapter) BeginOpenCodePluginScheduledObservation(
	admission opencodeplugin.Admission,
) (func(), func(), func(), error) {
	if a == nil || admission.BehaviorID != opencodeplugin.BehaviorScheduledTurns ||
		admission.Scheduled == nil {
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	key := scheduledAdmissionKey(admission)
	if key == "" {
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	a.promptTurnMu.Lock()
	a.mu.RLock()
	if !a.scheduledAdmissionValidLocked(admission) {
		a.mu.RUnlock()
		a.promptTurnMu.Unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	gate := &scheduledAdmissionGate{adapter: a}
	if admission.Scheduled.Kind == "scheduled.turn.started" {
		return a.beginScheduledTurnLocked(admission, key, gate)
	}
	return a.continueScheduledTurnLocked(admission, key, gate)
}

func (a *Adapter) scheduledAdmissionValidLocked(admission opencodeplugin.Admission) bool {
	return !a.closed && a.agentID == openCodeAgentID && a.sessionID != "" &&
		a.nativeGeneration != 0 &&
		admission.NativeSessionID == a.sessionID &&
		admission.NativeGeneration == a.nativeGeneration
}

func (a *Adapter) beginScheduledTurnLocked(
	admission opencodeplugin.Admission, key string, gate *scheduledAdmissionGate,
) (func(), func(), func(), error) {
	if owner := a.scheduledTurn; owner != nil {
		if owner.key == key && !owner.terminal &&
			owner.sessionID == admission.NativeSessionID &&
			owner.generation == admission.NativeGeneration {
			// A retried or replayed start for the owning run is idempotent.
			return gate.unlock, gate.unlock, func() {}, nil
		}
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	if a.promptTurn != nil || a.pendingPromptAdmissions > 0 {
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	select {
	case a.promptGate <- struct{}{}:
	default:
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	owner := &scheduledTurnOwner{
		key: key, sessionID: admission.NativeSessionID,
		generation: admission.NativeGeneration, gateHeld: true,
		done: make(chan struct{}),
	}
	a.scheduledTurn = owner
	return gate.unlock, func() { gate.abortOwner(owner) }, func() {}, nil
}

func (a *Adapter) continueScheduledTurnLocked(
	admission opencodeplugin.Admission, key string, gate *scheduledAdmissionGate,
) (func(), func(), func(), error) {
	owner := a.scheduledTurn
	if owner == nil || owner.terminal || owner.key != key ||
		owner.sessionID != admission.NativeSessionID ||
		owner.generation != admission.NativeGeneration {
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	terminal := admission.Scheduled.Kind == "scheduled.turn.completed" ||
		admission.Scheduled.Kind == "scheduled.turn.failed" ||
		admission.Scheduled.Kind == "scheduled.turn.interrupted"
	onCommit := func() {
		if terminal {
			owner.terminal = true
		}
		gate.unlock()
	}
	onPublished := func() {
		if !terminal {
			return
		}
		a.promptTurnMu.Lock()
		if a.scheduledTurn == owner {
			releaseScheduledOwnerLocked(a, owner)
		}
		a.promptTurnMu.Unlock()
	}
	return onCommit, gate.unlock, onPublished, nil
}

// invalidateScheduledTurnOwnership releases a scheduled turn token when its
// native session generation is replaced or the adapter closes. The old lease
// can no longer settle a successor even if a late terminal arrives.
func (a *Adapter) invalidateScheduledTurnOwnership() {
	if a == nil {
		return
	}
	a.promptTurnMu.Lock()
	releaseScheduledOwnerLocked(a, a.scheduledTurn)
	a.promptTurnMu.Unlock()
}

// RetireOpenCodePluginClaim removes an exactly matching accepted claim. A
// stale acknowledgement cannot remove a replacement claim.
func (a *Adapter) RetireOpenCodePluginClaim(admission opencodeplugin.Admission) {
	if a == nil || admission.BehaviorID != opencodeplugin.BehaviorShellOutcomes || admission.PendingShell() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	claim, ok := a.openCodePluginClaims[admission.ClaimKey]
	if !ok || claim.NativeSessionID != admission.NativeSessionID ||
		claim.NativeGeneration != admission.NativeGeneration || !matchesCommandClaim(claim, admission) {
		return
	}
	delete(a.openCodePluginClaims, admission.ClaimKey)
}

// withNativeGenerationTransition serializes a native-session generation
// replacement with the notification worker. The mutate callback runs while
// both locks are held; it must not call back into notification draining.
func (a *Adapter) withNativeGenerationTransition(
	replacementSessionID string, mutate func(),
) []AgentEvent {
	a.openCodeChildDispatchMu.Lock()
	defer a.openCodeChildDispatchMu.Unlock()
	var retired []AgentEvent
	func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		retired = a.advanceNativeGenerationLocked(replacementSessionID)
		if mutate != nil {
			mutate()
		}
	}()
	return retired
}

// advanceNativeGenerationLocked starts a new native conversation identity and
// removes every claim from the superseded one. Running Cursor watches become
// unknown because their native session can no longer report a terminal state.
// Callers hold a.mu and publish the returned events after installing the binding.
func (a *Adapter) advanceNativeGenerationLocked(replacementSessionID string) []AgentEvent {
	retiredWatches := make([]AgentEvent, 0, len(a.cursorShellWatches))
	for callID, watch := range a.cursorShellWatches {
		if watch.sessionID != a.sessionID || watch.nativeGeneration != a.nativeGeneration ||
			watch.state != streams.RunStateRunning {
			continue
		}
		watch.state = streams.RunStateUnknown
		a.cursorShellWatches[callID] = watch
		if event := cursorShellWatchEvent(callID, watch); event != nil {
			event.SessionID = replacementSessionID
			retiredWatches = append(retiredWatches, *event)
		}
	}
	for _, child := range a.cursorChildren {
		if child.reported == streams.RunStateRunning {
			event := child.event(child.call, a.sessionID, streams.RunStateUnknown)
			event.SessionID = replacementSessionID
			retiredWatches = append(retiredWatches, event)
		}
	}
	clear(a.retiredCursorChildren)
	clear(a.cursorChildLaunches)
	clear(a.cursorChildren)
	retiredWatches = append(retiredWatches, a.retireOpenCodeChildrenLocked(replacementSessionID)...)
	a.clearOpenCodeChildrenLocked()
	a.clearGrokChildrenLocked(replacementSessionID)
	for _, claim := range a.openCodePluginClaims {
		obs := streams.WorkloadRunObservation{WorkID: claim.WorkID, RunID: claim.RunID, Kind: streams.WorkloadKindShell, SourceCallID: claim.SourceCallID, State: streams.RunStateUnknown, CommandWait: "reset", CommandGeneration: claim.NativeGeneration}
		retiredWatches = append(retiredWatches, AgentEvent{Type: streams.EventTypeBackgroundWorkUpdated, SessionID: replacementSessionID, PromptGeneration: claim.PromptGeneration, BackgroundWork: &obs})
	}
	a.nativeGeneration++
	clear(a.retiredToolCalls)
	clear(a.retiredToolGenerations)
	clear(a.openCodePluginClaims)
	clear(a.cursorShellWatches)
	clear(a.copilotShells)
	if a.contextWindowOwnership != nil {
		a.contextWindowOwnership.DetachSession()
	}
	if a.pendingCopilotWarningEcho != nil &&
		a.pendingCopilotWarningEcho.SessionID != replacementSessionID {
		a.clearCopilotSkillBudgetWarningEchoLocked()
	}
	return retiredWatches
}

func (a *Adapter) ControlWakeups(ctx context.Context, b opencodeplugin.ScheduledTurnBinding, req streams.BackgroundWorkActionRequest) (string, error) {
	select {
	case a.promptGate <- struct{}{}:
		defer func() { <-a.promptGate }()
	default:
		return "", errors.New("OpenCode prompt or scheduled turn owns admission")
	}
	a.promptTurnMu.Lock()
	pending := a.pendingPromptAdmissions > 0
	a.promptTurnMu.Unlock()
	if pending {
		return "", errors.New("OpenCode foreground admission is pending")
	}
	if req.RunID == "" {
		return a.ControlSessionWakeups(ctx, b, req.Data)
	}
	return a.AutomaticControl.ControlWakeups(ctx, b, req)
}

func matchesCommandClaim(claim opencodeplugin.Claim, a opencodeplugin.Admission) bool {
	return claim.WorkID == a.Observation.WorkID && (a.Observation.CommandWait == "" || claim.SourceCallID == a.Observation.SourceCallID)
}
