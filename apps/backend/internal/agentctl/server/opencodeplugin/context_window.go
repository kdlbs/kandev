package opencodeplugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	maxSafeContextCount = int64(1<<53 - 1)
	jsonNullLiteral     = "null"
)

// ContextWindowBinding binds context observations to one root native session
// generation and foreground turn. An empty binding disables the behavior.
type ContextWindowBinding struct {
	NativeSessionID  string `json:"nativeSessionId,omitempty"`
	NativeGeneration uint64 `json:"nativeGeneration,omitempty"`
	TurnID           string `json:"turnId,omitempty"`
}

// Validate rejects partial bindings before they become authority.
func (b ContextWindowBinding) Validate() error {
	emptySession := strings.TrimSpace(b.NativeSessionID) == ""
	emptyTurn := strings.TrimSpace(b.TurnID) == ""
	if emptySession && emptyTurn && b.NativeGeneration == 0 {
		return nil
	}
	if emptySession || emptyTurn || b.NativeGeneration == 0 {
		return errors.New("context window binding requires session, generation and turn")
	}
	if len(b.NativeSessionID) > MaxContextValueBytes*4 || len(b.TurnID) > MaxContextValueBytes {
		return errors.New("context window binding identity is too large")
	}
	return nil
}

// Enabled reports whether the binding authorizes context observations.
func (b ContextWindowBinding) Enabled() bool {
	return strings.TrimSpace(b.NativeSessionID) != "" &&
		b.NativeGeneration > 0 && strings.TrimSpace(b.TurnID) != ""
}

// ContextWindowPayload is the closed context measurement observation shape.
type ContextWindowPayload struct {
	Kind        string `json:"kind"`
	TurnID      string `json:"turnId"`
	StepID      string `json:"stepId"`
	StepOrdinal uint64 `json:"stepOrdinal"`
	ProviderID  string `json:"providerId"`
	ModelID     string `json:"modelId"`
	Size        int64  `json:"size"`
	Used        int64  `json:"used"`
}

// Validate rejects malformed, overflowing or over-limit measurements.
func (p ContextWindowPayload) Validate() error {
	if p.Kind != ContextWindowKind {
		return errors.New("unsupported context window payload kind")
	}
	for name, value := range map[string]string{
		"turnId": p.TurnID, "stepId": p.StepID,
		"providerId": p.ProviderID, "modelId": p.ModelID,
	} {
		if strings.TrimSpace(value) == "" || len(value) > MaxContextValueBytes {
			return fmt.Errorf("context window %s is invalid", name)
		}
	}
	if p.StepOrdinal == 0 || p.StepOrdinal > uint64(maxSafeContextCount) {
		return errors.New("context window step ordinal is invalid")
	}
	if p.Size <= 0 || p.Size > maxSafeContextCount {
		return errors.New("context window size is invalid")
	}
	if p.Used <= 0 || p.Used > maxSafeContextCount || p.Used > p.Size {
		return errors.New("context window usage is invalid")
	}
	return nil
}

type contextWindowState struct {
	Binding         ContextWindowBinding
	LastStepOrdinal uint64
	LastStepID      string
}

// ContextWindowBehavior validates per-step context measurements against the
// bound native session, generation, turn, and native step order.
type ContextWindowBehavior struct{}

func (ContextWindowBehavior) ID() string   { return BehaviorContextWindow }
func (ContextWindowBehavior) Version() int { return ContextWindowVersion }

// DecodeConfig parses one complete context-window binding.
func (ContextWindowBehavior) DecodeConfig(raw json.RawMessage) (any, error) {
	state := &contextWindowState{}
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == jsonNullLiteral {
		return state, nil
	}
	var binding ContextWindowBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return nil, fmt.Errorf("decode context-window config: %w", err)
	}
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	state.Binding = binding
	return state, nil
}

// EncodeConfig emits only the behavior binding, never receiver-only step order.
func (ContextWindowBehavior) EncodeConfig(state any) (json.RawMessage, error) {
	typed, ok := state.(*contextWindowState)
	if !ok {
		return nil, errors.New("context-window config state is invalid")
	}
	if err := typed.Binding.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(typed.Binding)
	if err != nil {
		return nil, fmt.Errorf("encode context-window config: %w", err)
	}
	return raw, nil
}

// MarshalContextWindowConfig encodes one complete binding, where zero disables
// the behavior.
func MarshalContextWindowConfig(binding ContextWindowBinding) (json.RawMessage, error) {
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(binding)
	if err != nil {
		return nil, fmt.Errorf("encode context-window config: %w", err)
	}
	state, err := (ContextWindowBehavior{}).DecodeConfig(raw)
	if err != nil {
		return nil, err
	}
	return (ContextWindowBehavior{}).EncodeConfig(state)
}

// Admit validates one context observation before durable delivery. The host
// fence serializes calls, so Retire updates the accepted step order before the
// next observation can reach Admit.
func (ContextWindowBehavior) Admit(state any, envelope ObservationEnvelope) (Admission, error) {
	current, ok := state.(*contextWindowState)
	if !ok || !current.Binding.Enabled() {
		return Admission{}, errors.New("context-window binding is unavailable")
	}
	if envelope.NativeSessionID != current.Binding.NativeSessionID ||
		envelope.NativeGeneration != current.Binding.NativeGeneration {
		return Admission{}, errors.New("context-window observation does not match the bound native session")
	}
	if len(envelope.Payload) > MaxEventRequestBytes {
		return Admission{}, errors.New("context-window observation payload is too large")
	}
	var payload ContextWindowPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return Admission{}, fmt.Errorf("decode context window payload: %w", err)
	}
	if err := payload.Validate(); err != nil {
		return Admission{}, err
	}
	if payload.TurnID != current.Binding.TurnID {
		return Admission{}, errors.New("context-window observation does not match the bound turn")
	}
	if payload.StepOrdinal <= current.LastStepOrdinal {
		return Admission{}, errors.New("context-window observation is older than the accepted step")
	}
	return Admission{
		EventID:          envelope.EventID,
		BehaviorID:       BehaviorContextWindow,
		NativeSessionID:  envelope.NativeSessionID,
		NativeGeneration: envelope.NativeGeneration,
		Sequence:         envelope.Sequence,
		ContextWindow:    &payload,
	}, nil
}

// Retire records the latest accepted step order for this binding.
func (ContextWindowBehavior) Retire(state any, admission Admission) (any, bool) {
	current, ok := state.(*contextWindowState)
	if !ok || admission.ContextWindow == nil ||
		admission.NativeSessionID != current.Binding.NativeSessionID ||
		admission.NativeGeneration != current.Binding.NativeGeneration ||
		admission.ContextWindow.TurnID != current.Binding.TurnID {
		return state, false
	}
	if admission.ContextWindow.StepOrdinal <= current.LastStepOrdinal {
		return state, false
	}
	current.LastStepOrdinal = admission.ContextWindow.StepOrdinal
	current.LastStepID = admission.ContextWindow.StepID
	return current, true
}
