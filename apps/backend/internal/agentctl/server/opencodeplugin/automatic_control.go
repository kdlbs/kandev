package opencodeplugin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	BehaviorAutomaticControl = "automatic-control"
	controlSupersededResult  = "instance_superseded"
)

type AutomaticControlBinding struct {
	NativeSessionID  string `json:"nativeSessionId"`
	NativeGeneration uint64 `json:"nativeGeneration"`
	Revision         uint64 `json:"revision"`
	Mode             string `json:"mode"`
}

type AutomaticControlPayload struct {
	Kind     string `json:"kind"`
	Result   string `json:"result"`
	Revision uint64 `json:"revision"`
	Ordinal  uint64 `json:"ordinal"`
}

type AutomaticControlBehavior struct{}

func (AutomaticControlBehavior) ID() string   { return BehaviorAutomaticControl }
func (AutomaticControlBehavior) Version() int { return 1 }
func (AutomaticControlBehavior) DecodeConfig(raw json.RawMessage) (any, error) {
	var b AutomaticControlBinding
	if err := decodeStrict(raw, &b); err != nil {
		return nil, err
	}
	const maxSafe = 1<<53 - 1
	if strings.TrimSpace(b.NativeSessionID) == "" || len(b.NativeSessionID) > 256 || b.NativeGeneration == 0 || b.NativeGeneration > maxSafe || b.Revision == 0 || b.Revision > maxSafe {
		return nil, errors.New("invalid automatic control binding")
	}
	switch b.Mode {
	case streams.WakeupEnabled, streams.WakeupPaused, "interrupt", streams.WakeupInspect:
		return b, nil
	default:
		return nil, errors.New("invalid automatic control mode")
	}
}
func (AutomaticControlBehavior) EncodeConfig(state any) (json.RawMessage, error) {
	b, ok := state.(AutomaticControlBinding)
	if !ok {
		return nil, errors.New("missing automatic control binding")
	}
	return json.Marshal(b)
}

func (p AutomaticControlPayload) matches(b AutomaticControlBinding) bool {
	if p.Revision != b.Revision || p.Ordinal == 0 {
		return false
	}
	switch p.Kind {
	case "control.applied":
		return (b.Mode == streams.WakeupPaused || b.Mode == streams.WakeupEnabled) && p.Result == b.Mode
	case "control.status":
		return b.Mode == streams.WakeupInspect && slices.Contains([]string{streams.WakeupPaused, streams.WakeupAvailable, streams.WakeupNone}, p.Result)
	case "control.blocked":
		return (b.Mode == streams.WakeupPaused || b.Mode == streams.WakeupInspect) && slices.Contains([]string{"model", "tool"}, p.Result)
	case "control.interrupt":
		return b.Mode == "interrupt" && slices.Contains([]string{"failed", "interrupted", "idle"}, p.Result)
	}
	return false
}
func (AutomaticControlBehavior) Admit(state any, e ObservationEnvelope) (Admission, error) {
	b, ok := state.(AutomaticControlBinding)
	if !ok || b.NativeSessionID != e.NativeSessionID || b.NativeGeneration != e.NativeGeneration {
		return Admission{}, errors.New("automatic control owner mismatch")
	}
	var p AutomaticControlPayload
	if err := decodeStrict(e.Payload, &p); err != nil {
		return Admission{}, err
	}
	if !p.matches(b) {
		return Admission{}, errors.New("automatic control acknowledgement mismatch")
	}
	return Admission{EventID: e.EventID, BehaviorID: BehaviorAutomaticControl, NativeSessionID: b.NativeSessionID, NativeGeneration: b.NativeGeneration, Sequence: e.Sequence, Control: &p}, nil
}

func (AutomaticControlBehavior) Retire(state any, _ Admission) (any, bool) { return state, false }

// Control sends a lease-local request. A config poll only acknowledges delivery.
// Completion requires the matching hook result under the same binding.
func (h *Host) Control(ctx context.Context, b AutomaticControlBinding) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	select {
	case h.controlGate <- struct{}{}:
		defer func() { <-h.controlGate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if !h.SupportsControl() {
		return "", errors.New("automatic control unavailable")
	}
	b.Revision = h.nextConfigSeq.Add(1)
	raw, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	result := make(chan string, 1)
	h.fence.Lock()
	if !h.controlAvailableLocked() {
		h.fence.Unlock()
		return "", errors.New("automatic control unavailable")
	}
	h.controlWaiter = result
	h.controlRevision = b.Revision
	epoch := h.currentInstanceEpoch()
	h.fence.Unlock()
	defer func() {
		h.fence.Lock()
		h.controlWaiter = nil
		h.fence.Unlock()
	}()
	if !h.setBehaviorConfig(BehaviorAutomaticControl, raw, func() bool {
		return h.currentInstanceEpoch() == epoch
	}) {
		return "", errors.New("automatic control configuration rejected")
	}
	select {
	case value := <-result:
		if value == controlSupersededResult {
			return "", errors.New("automatic control request was superseded")
		}
		if value == "failed" {
			return "", errors.New("automatic interrupt failed")
		}
		return value, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (h *Host) SupportsControl() bool {
	return h != nil && h.Ready() && h.behaviorNegotiated(BehaviorAutomaticControl, 1)
}

func (h *Host) currentInstanceEpoch() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.instanceEpoch
}

func (h *Host) controlAvailableLocked() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ready && h.negotiated[BehaviorAutomaticControl] == 1
}

func (h *Host) failControlWaiterLocked() {
	if h.controlWaiter == nil {
		return
	}
	select {
	case h.controlWaiter <- controlSupersededResult:
	default:
	}
	h.controlWaiter = nil
}

func (h *Host) dropStoredControlRequestLocked() {
	config, ok := h.behaviorConfigs[BehaviorAutomaticControl]
	if !ok {
		return
	}
	binding, ok := config.state.(AutomaticControlBinding)
	if !ok {
		return
	}
	switch binding.Mode {
	case "interrupt", streams.WakeupInspect:
		delete(h.behaviorConfigs, BehaviorAutomaticControl)
	}
}
