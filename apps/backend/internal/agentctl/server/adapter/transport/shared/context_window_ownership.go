package shared

import (
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

// ContextWindowOwnership fences plugin context measurements to the current
// native session generation and bound foreground turn. It also serializes a
// durable observation commit against native ACP takeover and turn teardown.
type ContextWindowOwnership struct {
	mu              sync.Mutex
	closed          bool
	sessionID       string
	generation      uint64
	turnID          string
	turnToken       uint64
	nextTurnToken   uint64
	nativeTakenOver bool
	observer        func()
}

func NewContextWindowOwnership() *ContextWindowOwnership {
	return &ContextWindowOwnership{}
}

// SetObserver installs a callback invoked when foreground turn ownership or
// native precedence changes so the launch host can publish or revoke the
// context binding without waiting for the next adapter event. The callback
// runs without the ownership lock.
func (o *ContextWindowOwnership) SetObserver(observer func()) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.observer = observer
	o.mu.Unlock()
}

func (o *ContextWindowOwnership) finish(notify func()) {
	if notify != nil {
		notify()
	}
}

// BindSession establishes authority for a newly attached native session. Every
// new, load, resume, or reset binding advances the generation.
func (o *ContextWindowOwnership) BindSession(sessionID string) {
	if o == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.sessionID = sessionID
	o.generation++
	o.turnID = ""
	o.turnToken = 0
	o.nativeTakenOver = false
	o.mu.Unlock()
}

// DetachSession removes authority before a session is replaced or detached.
func (o *ContextWindowOwnership) DetachSession() {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.sessionID = ""
	o.turnID = ""
	o.turnToken = 0
	o.nativeTakenOver = false
	o.mu.Unlock()
}

// Close revokes all current and future authority for this adapter lifetime.
func (o *ContextWindowOwnership) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.closed = true
	o.sessionID = ""
	o.turnID = ""
	o.turnToken = 0
	o.nativeTakenOver = false
	o.mu.Unlock()
}

// BeginTurn binds a foreground prompt generation for context sampling. The
// returned nonzero token must be passed to EndTurn when that prompt ends. A
// second owner for the same turn gets a new token while preserving a native
// takeover boundary from the original turn.
func (o *ContextWindowOwnership) BeginTurn(sessionID, turnID string) uint64 {
	if o == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(turnID) == "" {
		return 0
	}
	o.mu.Lock()
	if o.closed || o.sessionID == "" || o.sessionID != sessionID || o.generation == 0 {
		o.mu.Unlock()
		return 0
	}
	o.nextTurnToken++
	o.turnToken = o.nextTurnToken
	if o.turnID != turnID {
		o.turnID = turnID
		o.nativeTakenOver = false
	}
	token := o.turnToken
	notify := o.observer
	o.mu.Unlock()
	o.finish(notify)
	return token
}

// EndTurn clears sampling authority for the owner token that began it. A stale
// owner cannot clear a successor turn.
func (o *ContextWindowOwnership) EndTurn(token uint64) {
	if o == nil || token == 0 {
		return
	}
	o.mu.Lock()
	if o.turnToken != token {
		o.mu.Unlock()
		return
	}
	o.turnID = ""
	o.turnToken = 0
	o.nativeTakenOver = false
	notify := o.observer
	o.mu.Unlock()
	o.finish(notify)
}

// EndTurnForPrompt clears sampling when a terminal event is delivered before
// the prompt owner unwinds. The turn ID match keeps a late predecessor terminal
// from clearing a successor turn.
func (o *ContextWindowOwnership) EndTurnForPrompt(sessionID, turnID string) {
	if o == nil || turnID == "" {
		return
	}
	o.mu.Lock()
	if o.sessionID != sessionID || o.turnID != turnID {
		o.mu.Unlock()
		return
	}
	o.turnID = ""
	o.turnToken = 0
	o.nativeTakenOver = false
	notify := o.observer
	o.mu.Unlock()
	o.finish(notify)
}

// MarkNativeReading records that a valid native ACP context report took
// precedence for the active turn. Plugin sampling and admission stay closed
// for the remainder of that turn.
func (o *ContextWindowOwnership) MarkNativeReading(sessionID, turnID string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.closed || o.sessionID != sessionID || o.turnID == "" ||
		(turnID != "" && o.turnID != turnID) {
		o.mu.Unlock()
		return
	}
	changed := !o.nativeTakenOver
	o.nativeTakenOver = true
	notify := o.observer
	o.mu.Unlock()
	if changed {
		o.finish(notify)
	}
}

// Binding reports the active foreground binding when plugin sampling is
// allowed. Native takeover, turn end, detach, and close revoke it.
func (o *ContextWindowOwnership) Binding() (opencodeplugin.ContextWindowBinding, bool) {
	if o == nil {
		return opencodeplugin.ContextWindowBinding{}, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || o.sessionID == "" || o.generation == 0 || o.turnID == "" || o.nativeTakenOver {
		return opencodeplugin.ContextWindowBinding{}, false
	}
	return opencodeplugin.ContextWindowBinding{
		NativeSessionID: o.sessionID, NativeGeneration: o.generation, TurnID: o.turnID,
	}, true
}

// ValidateAdmission checks the bound session, generation, turn, and native
// precedence rule without holding a fence across durable delivery.
func (o *ContextWindowOwnership) ValidateAdmission(admission opencodeplugin.Admission) bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.validateAdmissionLocked(admission)
}

// BeginAdmission holds the ownership fence across durable admission so a
// native takeover or turn teardown cannot interleave between validation and
// the journal write. The returned release must always run.
func (o *ContextWindowOwnership) BeginAdmission(admission opencodeplugin.Admission) (func(), bool) {
	if o == nil {
		return nil, false
	}
	o.mu.Lock()
	if !o.validateAdmissionLocked(admission) {
		o.mu.Unlock()
		return nil, false
	}
	return o.mu.Unlock, true
}

func (o *ContextWindowOwnership) validateAdmissionLocked(admission opencodeplugin.Admission) bool {
	if o.closed || o.sessionID == "" || o.generation == 0 || o.turnID == "" || o.nativeTakenOver {
		return false
	}
	if admission.BehaviorID != opencodeplugin.BehaviorContextWindow || admission.ContextWindow == nil {
		return false
	}
	return admission.NativeSessionID == o.sessionID &&
		admission.NativeGeneration == o.generation &&
		admission.ContextWindow.TurnID == o.turnID
}
