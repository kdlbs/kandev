package shared

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

type scheduledTurnOwner struct {
	key        string
	sessionID  string
	generation uint64
	terminal   bool
	done       chan struct{}
	released   bool
}

// ScheduledTurnOwnership serializes scheduled-turn ownership with foreground
// prompt admission and tracks the bound native session generation.
type ScheduledTurnOwnership struct {
	mu                sync.Mutex
	owner             *scheduledTurnOwner
	activeForeground  int
	pendingForeground int
	bindingSession    string
	bindingGeneration uint64
	closed            bool
}

func NewScheduledTurnOwnership() *ScheduledTurnOwnership {
	return &ScheduledTurnOwnership{}
}

// ReservePrompt admits one foreground prompt before async dispatch. It fails
// while a scheduled turn owns the connection; the returned release must run
// when prompt dispatch finishes.
func (o *ScheduledTurnOwnership) ReservePrompt() (func(), bool) {
	if o == nil {
		return nil, false
	}
	o.mu.Lock()
	if o.owner != nil && !o.owner.released {
		o.mu.Unlock()
		return nil, false
	}
	o.pendingForeground++
	o.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			o.mu.Lock()
			if o.pendingForeground > 0 {
				o.pendingForeground--
			}
			o.mu.Unlock()
		})
	}, true
}

// BeginForeground waits for an active scheduled turn to publish its terminal,
// then marks a foreground prompt in flight until the returned release runs.
func (o *ScheduledTurnOwnership) BeginForeground(ctx context.Context) (func(), error) {
	if o == nil {
		return nil, errors.New("scheduled ownership is unavailable")
	}
	for {
		o.mu.Lock()
		if o.closed {
			o.mu.Unlock()
			return nil, errors.New("scheduled ownership is closed")
		}
		if owner := o.owner; owner != nil && !owner.released {
			done := owner.done
			o.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		o.activeForeground++
		o.mu.Unlock()
		var once sync.Once
		return func() {
			once.Do(func() {
				o.mu.Lock()
				if o.activeForeground > 0 {
					o.activeForeground--
				}
				o.mu.Unlock()
			})
		}, nil
	}
}

func (o *ScheduledTurnOwnership) Active() bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.owner != nil && !o.owner.released
}

func (o *ScheduledTurnOwnership) Wait(ctx context.Context) error {
	if o == nil {
		return nil
	}
	for {
		o.mu.Lock()
		if o.owner == nil || o.owner.released {
			o.mu.Unlock()
			return nil
		}
		done := o.owner.done
		o.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (o *ScheduledTurnOwnership) Binding() (string, uint64, bool) {
	if o == nil {
		return "", 0, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || o.bindingSession == "" || o.bindingGeneration == 0 {
		return "", 0, false
	}
	return o.bindingSession, o.bindingGeneration, true
}

// DetachSession clears authority for the previous native session before a
// replacement session is committed.
func (o *ScheduledTurnOwnership) DetachSession() {
	if o == nil {
		return
	}
	o.mu.Lock()
	releaseScheduledOwnerLocked(o, o.owner)
	o.bindingSession = ""
	o.mu.Unlock()
}

// BindSession advances the native generation and binds the replacement root
// conversation for scheduled observations.
func (o *ScheduledTurnOwnership) BindSession(sessionID string) {
	if o == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return
	}
	releaseScheduledOwnerLocked(o, o.owner)
	o.bindingSession = sessionID
	o.bindingGeneration++
}

func (o *ScheduledTurnOwnership) Invalidate() {
	if o == nil {
		return
	}
	o.mu.Lock()
	releaseScheduledOwnerLocked(o, o.owner)
	o.mu.Unlock()
}

func (o *ScheduledTurnOwnership) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.closed = true
	releaseScheduledOwnerLocked(o, o.owner)
	o.bindingSession = ""
	o.mu.Unlock()
}

func (o *ScheduledTurnOwnership) Validate(admission opencodeplugin.Admission) bool {
	if o == nil || admission.BehaviorID != opencodeplugin.BehaviorScheduledTurns {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.validateScheduledAdmissionLocked(admission)
}

func (o *ScheduledTurnOwnership) BeginAdmission(admission opencodeplugin.Admission) (func(), bool) {
	if o == nil || admission.BehaviorID != opencodeplugin.BehaviorScheduledTurns {
		return nil, false
	}
	o.mu.Lock()
	if !o.validateScheduledAdmissionLocked(admission) {
		o.mu.Unlock()
		return nil, false
	}
	return o.mu.Unlock, true
}

func (o *ScheduledTurnOwnership) validateBindingLocked(admission opencodeplugin.Admission) bool {
	return !o.closed && o.bindingSession != "" && o.bindingGeneration != 0 &&
		admission.NativeSessionID == o.bindingSession &&
		admission.NativeGeneration == o.bindingGeneration
}

func (o *ScheduledTurnOwnership) validateScheduledAdmissionLocked(
	admission opencodeplugin.Admission,
) bool {
	if !o.validateBindingLocked(admission) || o.owner == nil || o.owner.terminal {
		return false
	}
	key := scheduledAdmissionKey(admission)
	return key != "" && o.owner.key == key &&
		o.owner.sessionID == admission.NativeSessionID &&
		o.owner.generation == admission.NativeGeneration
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
	ownership *ScheduledTurnOwnership
	unlocked  bool
}

func (g *scheduledAdmissionGate) unlock() {
	if g.unlocked {
		return
	}
	g.unlocked = true
	g.ownership.mu.Unlock()
}

func (g *scheduledAdmissionGate) abortOwner(owner *scheduledTurnOwner) {
	if g.unlocked {
		return
	}
	g.unlocked = true
	releaseScheduledOwnerLocked(g.ownership, owner)
	g.ownership.mu.Unlock()
}

func releaseScheduledOwnerLocked(o *ScheduledTurnOwnership, owner *scheduledTurnOwner) {
	if owner == nil || owner.released {
		return
	}
	owner.released = true
	if o.owner == owner {
		o.owner = nil
	}
	if owner.done != nil {
		close(owner.done)
		owner.done = nil
	}
}

// BeginScheduledObservation atomically claims or continues ownership for one
// scheduled observation. Callbacks must run once: onAbort on failed commit,
// onCommit after durable commit, and onPublished after terminal publication.
func (o *ScheduledTurnOwnership) BeginScheduledObservation(
	admission opencodeplugin.Admission,
) (func(), func(), func(), error) {
	if o == nil || admission.BehaviorID != opencodeplugin.BehaviorScheduledTurns ||
		admission.Scheduled == nil {
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	key := scheduledAdmissionKey(admission)
	if key == "" {
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	o.mu.Lock()
	if !o.validateBindingLocked(admission) {
		o.mu.Unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	gate := &scheduledAdmissionGate{ownership: o}
	if admission.Scheduled.Kind == "scheduled.turn.started" {
		return o.beginScheduledTurnLocked(admission, key, gate)
	}
	return o.continueScheduledTurnLocked(admission, key, gate)
}

func (o *ScheduledTurnOwnership) beginScheduledTurnLocked(
	admission opencodeplugin.Admission, key string, gate *scheduledAdmissionGate,
) (func(), func(), func(), error) {
	if owner := o.owner; owner != nil {
		if matchesScheduledOwner(owner, admission, key) {
			return gate.unlock, gate.unlock, func() {}, nil
		}
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	if o.activeForeground > 0 || o.pendingForeground > 0 {
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	owner := &scheduledTurnOwner{
		key: key, sessionID: admission.NativeSessionID,
		generation: admission.NativeGeneration, done: make(chan struct{}),
	}
	o.owner = owner
	return gate.unlock, func() { gate.abortOwner(owner) }, func() {}, nil
}

func (o *ScheduledTurnOwnership) continueScheduledTurnLocked(
	admission opencodeplugin.Admission, key string, gate *scheduledAdmissionGate,
) (func(), func(), func(), error) {
	owner := o.owner
	if owner == nil || !matchesScheduledOwner(owner, admission, key) {
		gate.unlock()
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	terminal := isScheduledTerminalKind(admission.Scheduled.Kind)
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
		o.mu.Lock()
		if o.owner == owner {
			releaseScheduledOwnerLocked(o, owner)
		}
		o.mu.Unlock()
	}
	return onCommit, gate.unlock, onPublished, nil
}

func matchesScheduledOwner(
	owner *scheduledTurnOwner, admission opencodeplugin.Admission, key string,
) bool {
	return owner.key == key && !owner.terminal &&
		owner.sessionID == admission.NativeSessionID &&
		owner.generation == admission.NativeGeneration
}

func isScheduledTerminalKind(kind string) bool {
	switch kind {
	case "scheduled.turn.completed", "scheduled.turn.failed", "scheduled.turn.interrupted":
		return true
	default:
		return false
	}
}
