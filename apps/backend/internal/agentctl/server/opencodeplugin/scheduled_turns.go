package opencodeplugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// ScheduledRecoveredTool is one bounded tool state committed before a restart.
type ScheduledRecoveredTool struct {
	ToolCallID string          `json:"toolCallId"`
	Name       string          `json:"name"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Input      json.RawMessage `json:"input,omitempty"`
}

// ScheduledRecoveredRun reconstructs one durable open run when the behavior
// binds after losing its in-memory state. It carries only committed ordering
// evidence, never native prompt or permission authority.
type ScheduledRecoveredRun struct {
	AutomationID    string                   `json:"automationId"`
	Run             int64                    `json:"run"`
	TextOffsets     map[string]int           `json:"textOffsets,omitempty"`
	Tools           []ScheduledRecoveredTool `json:"tools,omitempty"`
	TextBytes       int                      `json:"textBytes,omitempty"`
	Uncertain       bool                     `json:"uncertain,omitempty"`
	UncertainReason string                   `json:"uncertainReason,omitempty"`
}

// ScheduledTurnBinding binds scheduled observations to one root ACP session
// generation. An absent binding disables the behavior without affecting shell
// outcomes or ordinary chat.
type ScheduledTurnBinding struct {
	NativeSessionID  string                  `json:"nativeSessionId,omitempty"`
	NativeGeneration uint64                  `json:"nativeGeneration,omitempty"`
	RecoveredRuns    []ScheduledRecoveredRun `json:"recoveredRuns,omitempty"`
}

// Validate rejects partial or malformed bindings before they become authority.
func (b ScheduledTurnBinding) Validate() error {
	if strings.TrimSpace(b.NativeSessionID) == "" && b.NativeGeneration == 0 {
		if len(b.RecoveredRuns) > 0 {
			return errors.New("recovered runs require a scheduled turn binding")
		}
		return nil
	}
	if strings.TrimSpace(b.NativeSessionID) == "" || b.NativeGeneration == 0 {
		return errors.New("scheduled turn binding requires a session and generation")
	}
	return validateScheduledRecoveredRuns(b.RecoveredRuns)
}

func validateScheduledRecoveredRuns(runs []ScheduledRecoveredRun) error {
	if len(runs) > MaxScheduledRecoveredRuns {
		return errors.New("too many recovered scheduled runs")
	}
	seen := make(map[string]bool, len(runs))
	for _, run := range runs {
		if err := validateScheduledRecoveredRun(run, seen); err != nil {
			return err
		}
	}
	return nil
}

func validateScheduledRecoveredRun(run ScheduledRecoveredRun, seen map[string]bool) error {
	if strings.TrimSpace(run.AutomationID) == "" || len(run.AutomationID) > MaxScheduledValueBytes {
		return errors.New("recovered scheduled run automation id is invalid")
	}
	if run.Run <= 0 {
		return errors.New("recovered scheduled run identity is invalid")
	}
	key := fmt.Sprintf("%s:%d", run.AutomationID, run.Run)
	if seen[key] {
		return errors.New("recovered scheduled run is duplicated")
	}
	seen[key] = true
	if err := validateScheduledRecoveredText(run); err != nil {
		return err
	}
	if len(run.Tools) > MaxScheduledOpenTools {
		return errors.New("recovered scheduled tool state is too large")
	}
	if err := validateScheduledRecoveredTools(run.Tools); err != nil {
		return err
	}
	if len(run.UncertainReason) > MaxScheduledErrorBytes {
		return errors.New("recovered scheduled uncertainty reason is too large")
	}
	return nil
}

func validateScheduledRecoveredText(run ScheduledRecoveredRun) error {
	if run.TextBytes < 0 || run.TextBytes > MaxScheduledRecoveredTextBytes ||
		len(run.TextOffsets) > MaxScheduledRecoveredTextParts {
		return errors.New("recovered scheduled text state is invalid")
	}
	for part, offset := range run.TextOffsets {
		if part == "" || len(part) > 2*MaxScheduledValueBytes+32 ||
			offset < 0 || offset > MaxScheduledRecoveredTextBytes {
			return errors.New("recovered scheduled text part is invalid")
		}
	}
	return nil
}

func validateScheduledRecoveredTools(tools []ScheduledRecoveredTool) error {
	seen := make(map[string]bool, len(tools))
	for _, tool := range tools {
		if tool.ToolCallID == "" || len(tool.ToolCallID) > MaxScheduledValueBytes ||
			seen[tool.ToolCallID] || tool.Name == "" || len(tool.Name) > MaxScheduledValueBytes ||
			tool.Title == "" || len(tool.Title) > MaxScheduledValueBytes {
			return errors.New("recovered scheduled tool identity is invalid")
		}
		if tool.Status != scheduledToolStatusOpen &&
			tool.Status != scheduledToolStatusCompleted &&
			tool.Status != scheduledToolStatusFailed {
			return errors.New("recovered scheduled tool status is invalid")
		}
		if len(tool.Input) > MaxScheduledToolInputBytes ||
			(len(tool.Input) > 0 && !json.Valid(tool.Input)) {
			return errors.New("recovered scheduled tool input is invalid")
		}
		seen[tool.ToolCallID] = true
	}
	return nil
}

// Enabled reports whether the binding authorizes scheduled observations.
func (b ScheduledTurnBinding) Enabled() bool {
	return strings.TrimSpace(b.NativeSessionID) != "" && b.NativeGeneration > 0
}

// ScheduledTurnPayload is the closed set of typed scheduled observations. The
// Kind discriminator selects which fields apply.
type ScheduledTurnPayload struct {
	Kind               string          `json:"kind"`
	AutomationID       string          `json:"automationId,omitempty"`
	Run                int64           `json:"run,omitempty"`
	InboxID            string          `json:"inboxId,omitempty"`
	AssistantMessageID string          `json:"assistantMessageId,omitempty"`
	Ordinal            int             `json:"ordinal,omitempty"`
	Offset             int             `json:"offset,omitempty"`
	Delta              string          `json:"delta,omitempty"`
	ToolCallID         string          `json:"toolCallId,omitempty"`
	ToolName           string          `json:"name,omitempty"`
	ToolTitle          string          `json:"title,omitempty"`
	Input              json.RawMessage `json:"input,omitempty"`
	Status             string          `json:"status,omitempty"`
	Output             string          `json:"output,omitempty"`
	Error              string          `json:"error,omitempty"`
	StopReason         string          `json:"stopReason,omitempty"`
	Reason             string          `json:"reason,omitempty"`
}

const (
	scheduledTurnStarted         = "scheduled.turn.started"
	scheduledTurnCompleted       = "scheduled.turn.completed"
	scheduledTurnFailed          = "scheduled.turn.failed"
	scheduledTurnInterrupted     = "scheduled.turn.interrupted"
	scheduledTextDelta           = "scheduled.text.delta"
	scheduledToolStarted         = "scheduled.tool.started"
	scheduledToolCompleted       = "scheduled.tool.completed"
	scheduledToolFailed          = "scheduled.tool.failed"
	scheduledToolStatusOpen      = "open"
	scheduledToolStatusCompleted = "completed"
	scheduledToolStatusFailed    = "failed"
)

var errScheduledGap = errors.New("scheduled observation gap")

type scheduledToolState struct {
	Name   string
	Title  string
	Status string
	Input  json.RawMessage
}

type scheduledRunState struct {
	AutomationID    string
	Run             int64
	TextOffsets     map[string]int
	EndedParts      map[string]bool
	Tools           map[string]scheduledToolState
	TextBytes       int
	Uncertain       bool
	UncertainReason string
}

type scheduledTurnsState struct {
	Binding      ScheduledTurnBinding
	LastSequence uint64
	Active       *scheduledRunState
	Recovered    []*scheduledRunState
}

// ScheduledTurnsBehavior validates attributed native scheduled runs before
// durable delivery. It never grants prompts, permissions, or process control.
type ScheduledTurnsBehavior struct{}

func (ScheduledTurnsBehavior) ID() string   { return BehaviorScheduledTurns }
func (ScheduledTurnsBehavior) Version() int { return ScheduledTurnsVersion }

// DecodeConfig parses the complete binding configuration.
func (ScheduledTurnsBehavior) DecodeConfig(raw json.RawMessage) (any, error) {
	state := &scheduledTurnsState{}
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == jsonNullLiteral {
		return state, nil
	}
	var binding ScheduledTurnBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return nil, fmt.Errorf("decode scheduled-turns config: %w", err)
	}
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	for _, recovered := range binding.RecoveredRuns {
		state.Recovered = append(state.Recovered, recoveredRunState(recovered))
	}
	binding.RecoveredRuns = nil
	state.Binding = binding
	return state, nil
}

func recoveredRunState(snapshot ScheduledRecoveredRun) *scheduledRunState {
	run := &scheduledRunState{
		AutomationID:    snapshot.AutomationID,
		Run:             snapshot.Run,
		TextOffsets:     make(map[string]int, len(snapshot.TextOffsets)),
		EndedParts:      make(map[string]bool),
		Tools:           make(map[string]scheduledToolState, len(snapshot.Tools)),
		TextBytes:       snapshot.TextBytes,
		Uncertain:       snapshot.Uncertain,
		UncertainReason: snapshot.UncertainReason,
	}
	for part, offset := range snapshot.TextOffsets {
		run.TextOffsets[part] = offset
	}
	for _, tool := range snapshot.Tools {
		run.Tools[tool.ToolCallID] = scheduledToolState{
			Name: tool.Name, Title: tool.Title, Status: tool.Status,
			Input: append(json.RawMessage(nil), tool.Input...),
		}
	}
	return run
}

// EncodeConfig emits only the public binding and durable recovery snapshots,
// never live in-memory run tracking.
func (ScheduledTurnsBehavior) EncodeConfig(state any) (json.RawMessage, error) {
	typed, ok := state.(*scheduledTurnsState)
	if !ok {
		return nil, errors.New("scheduled-turns config state is invalid")
	}
	binding := typed.Binding
	binding.RecoveredRuns = encodeRecoveredRuns(typed.Recovered)
	raw, err := json.Marshal(binding)
	if err != nil {
		return nil, fmt.Errorf("encode scheduled-turns config: %w", err)
	}
	return raw, nil
}

func encodeRecoveredRuns(runs []*scheduledRunState) []ScheduledRecoveredRun {
	if len(runs) == 0 {
		return nil
	}
	encoded := make([]ScheduledRecoveredRun, 0, len(runs))
	for _, run := range runs {
		snapshot := ScheduledRecoveredRun{
			AutomationID: run.AutomationID, Run: run.Run,
			TextBytes: run.TextBytes, Uncertain: run.Uncertain,
			UncertainReason: run.UncertainReason,
		}
		if len(run.TextOffsets) > 0 {
			snapshot.TextOffsets = make(map[string]int, len(run.TextOffsets))
			for part, offset := range run.TextOffsets {
				snapshot.TextOffsets[part] = offset
			}
		}
		if len(run.Tools) > 0 {
			ids := make([]string, 0, len(run.Tools))
			for id := range run.Tools {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				tool := run.Tools[id]
				snapshot.Tools = append(snapshot.Tools, ScheduledRecoveredTool{
					ToolCallID: id, Name: tool.Name, Title: tool.Title,
					Status: tool.Status, Input: append(json.RawMessage(nil), tool.Input...),
				})
			}
		}
		encoded = append(encoded, snapshot)
	}
	return encoded
}

// MarshalScheduledConfig encodes one complete binding, where zero disables the
// behavior.
func MarshalScheduledConfig(binding ScheduledTurnBinding) (json.RawMessage, error) {
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(binding)
	if err != nil {
		return nil, fmt.Errorf("encode scheduled-turns config: %w", err)
	}
	state, err := (ScheduledTurnsBehavior{}).DecodeConfig(raw)
	if err != nil {
		return nil, err
	}
	return (ScheduledTurnsBehavior{}).EncodeConfig(state)
}

// Admit validates one typed scheduled observation against the bound session,
// active or durably recovered run, ordered part offsets, and open tool
// identities.
func (ScheduledTurnsBehavior) Admit(state any, envelope ObservationEnvelope) (Admission, error) {
	current, ok := state.(*scheduledTurnsState)
	if !ok || !current.Binding.Enabled() {
		return Admission{}, errors.New("scheduled-turns binding is unavailable")
	}
	if err := current.validateObservationEnvelope(envelope); err != nil {
		return Admission{}, err
	}
	var payload ScheduledTurnPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return Admission{}, fmt.Errorf("decode scheduled turn payload: %w", err)
	}
	target, recovered := scheduledAdmissionTarget(current, payload)
	if target.Active == nil && !recovered && len(current.Recovered) == 0 &&
		isScheduledTerminalKind(payload.Kind) {
		if err := validateScheduledIdentity(payload); err != nil {
			return Admission{}, err
		}
		if err := validateScheduledTerminalMetadata(payload); err != nil {
			return Admission{}, err
		}
		return Admission{
			EventID:          envelope.EventID,
			BehaviorID:       BehaviorScheduledTurns,
			NativeSessionID:  envelope.NativeSessionID,
			NativeGeneration: envelope.NativeGeneration,
			Sequence:         envelope.Sequence,
			Scheduled:        &payload,
			ClaimKey:         fmt.Sprintf("%s:%d", payload.AutomationID, payload.Run),
			Uncertain:        true,
			UncertainReason:  ScheduledLostOwnershipReason,
		}, nil
	}
	validationErr := validateScheduledPayload(target, payload)
	if validationErr != nil {
		return admitScheduledGap(target, envelope, validationErr)
	}
	uncertain, uncertainReason := scheduledTurnUncertainty(target, payload.Kind)
	if recovered && isScheduledTerminalKind(payload.Kind) && !uncertain {
		uncertain = true
		uncertainReason = ScheduledLostOwnershipReason
	}
	enrichScheduledToolTerminal(target, &payload)
	return Admission{
		EventID:          envelope.EventID,
		BehaviorID:       BehaviorScheduledTurns,
		NativeSessionID:  envelope.NativeSessionID,
		NativeGeneration: envelope.NativeGeneration,
		Sequence:         envelope.Sequence,
		Scheduled:        &payload,
		ClaimKey:         fmt.Sprintf("%s:%d", payload.AutomationID, payload.Run),
		Uncertain:        uncertain,
		UncertainReason:  uncertainReason,
	}, nil
}

func scheduledAdmissionTarget(
	current *scheduledTurnsState, payload ScheduledTurnPayload,
) (*scheduledTurnsState, bool) {
	if current.Active != nil {
		return current, false
	}
	if payload.Kind == scheduledTurnStarted {
		return current, false
	}
	for _, run := range current.Recovered {
		if run.AutomationID == payload.AutomationID && run.Run == payload.Run {
			return &scheduledTurnsState{Binding: current.Binding, Active: run}, true
		}
	}
	return current, false
}

func (s *scheduledTurnsState) validateObservationEnvelope(envelope ObservationEnvelope) error {
	if envelope.NativeSessionID != s.Binding.NativeSessionID ||
		envelope.NativeGeneration != s.Binding.NativeGeneration {
		return errors.New("scheduled observation does not match the bound native session")
	}
	if envelope.Sequence > 0 && s.LastSequence > 0 && envelope.Sequence <= s.LastSequence {
		return errors.New("scheduled observation sequence is stale")
	}
	if len(envelope.Payload) > MaxEventRequestBytes {
		return errors.New("scheduled observation payload is too large")
	}
	return nil
}

func admitScheduledGap(
	current *scheduledTurnsState, envelope ObservationEnvelope, err error,
) (Admission, error) {
	if current.Active == nil || !errors.Is(err, errScheduledGap) || current.Active.Uncertain {
		return Admission{}, err
	}
	reason := err.Error()
	if len(reason) > MaxScheduledErrorBytes {
		reason = reason[:MaxScheduledErrorBytes]
	}
	uncertain := ScheduledTurnPayload{
		Kind:         ScheduledTurnKindUncertain,
		AutomationID: current.Active.AutomationID,
		Run:          current.Active.Run,
		Reason:       reason,
	}
	return Admission{
		EventID:          envelope.EventID,
		BehaviorID:       BehaviorScheduledTurns,
		NativeSessionID:  envelope.NativeSessionID,
		NativeGeneration: envelope.NativeGeneration,
		Sequence:         envelope.Sequence,
		Scheduled:        &uncertain,
		ClaimKey:         fmt.Sprintf("%s:%d", current.Active.AutomationID, current.Active.Run),
	}, nil
}

func scheduledTurnUncertainty(state *scheduledTurnsState, kind string) (bool, string) {
	if state.Active == nil || !state.Active.Uncertain || !isScheduledTerminalKind(kind) {
		return false, ""
	}
	return true, state.Active.UncertainReason
}

func enrichScheduledToolTerminal(state *scheduledTurnsState, payload *ScheduledTurnPayload) {
	if payload.Kind != scheduledToolCompleted && payload.Kind != scheduledToolFailed {
		return
	}
	if state.Active == nil {
		return
	}
	tool, ok := state.Active.Tools[payload.ToolCallID]
	if !ok {
		return
	}
	payload.ToolName = tool.Name
	payload.ToolTitle = tool.Title
	payload.Input = append(json.RawMessage(nil), tool.Input...)
}

func isScheduledTerminalKind(kind string) bool {
	switch kind {
	case scheduledTurnCompleted, scheduledTurnFailed, scheduledTurnInterrupted:
		return true
	default:
		return false
	}
}

func validateScheduledPayload(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := validateScheduledIdentity(payload); err != nil {
		return err
	}
	if state.Active != nil && state.Active.Uncertain {
		switch payload.Kind {
		case scheduledTurnCompleted, scheduledTurnFailed, scheduledTurnInterrupted:
			return validateScheduledTerminal(state, payload)
		default:
			return errors.New("scheduled run is uncertain")
		}
	}
	switch payload.Kind {
	case scheduledTurnStarted:
		return validateScheduledStart(state, payload)
	case scheduledTurnCompleted, scheduledTurnFailed, scheduledTurnInterrupted:
		return validateScheduledTerminal(state, payload)
	case scheduledTextDelta:
		return validateScheduledText(state, payload)
	case scheduledToolStarted:
		return validateScheduledToolStart(state, payload)
	case scheduledToolCompleted, scheduledToolFailed:
		return validateScheduledToolTerminal(state, payload)
	case ScheduledTurnKindUncertain:
		return validateScheduledUncertain(state, payload)
	default:
		return errors.New("unsupported scheduled turn payload kind")
	}
}

func validateScheduledUncertain(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := requireActiveScheduledRun(state, payload); err != nil {
		return err
	}
	if strings.TrimSpace(payload.Reason) == "" || len(payload.Reason) > MaxScheduledErrorBytes {
		return errors.New("scheduled uncertainty is missing its reason")
	}
	if state.Active.Uncertain {
		return errors.New("scheduled run is already uncertain")
	}
	return nil
}

func validateScheduledIdentity(payload ScheduledTurnPayload) error {
	if payload.AutomationID == "" || len(payload.AutomationID) > MaxScheduledValueBytes {
		return errors.New("scheduled observation automation id is missing or too large")
	}
	if payload.Run <= 0 {
		return errors.New("scheduled observation automation run is required")
	}
	if payload.InboxID != "" && len(payload.InboxID) > MaxScheduledValueBytes {
		return errors.New("scheduled observation inbox id is too large")
	}
	return nil
}

func validateScheduledStart(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if state.Active != nil {
		return errors.New("another scheduled run is already active")
	}
	if payload.InboxID == "" {
		return errors.New("scheduled run start is missing its inbox identity")
	}
	return nil
}

func validateScheduledTerminal(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := requireActiveScheduledRun(state, payload); err != nil {
		return err
	}
	return validateScheduledTerminalMetadata(payload)
}

func validateScheduledTerminalMetadata(payload ScheduledTurnPayload) error {
	if len(payload.Error) > MaxScheduledErrorBytes || len(payload.Reason) > MaxScheduledValueBytes ||
		len(payload.StopReason) > MaxScheduledValueBytes {
		return errors.New("scheduled terminal metadata is too large")
	}
	switch payload.Kind {
	case scheduledTurnFailed:
		if strings.TrimSpace(payload.Error) == "" {
			return errors.New("scheduled failure is missing its error")
		}
	case scheduledTurnCompleted:
		if payload.StopReason == "" {
			return errors.New("scheduled completion is missing its stop reason")
		}
	case scheduledTurnInterrupted:
		if payload.Reason == "" {
			return errors.New("scheduled interruption is missing its reason")
		}
	}
	return nil
}

func validateScheduledText(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := requireActiveScheduledRun(state, payload); err != nil {
		return err
	}
	if payload.AssistantMessageID == "" || len(payload.AssistantMessageID) > MaxScheduledValueBytes {
		return errors.New("scheduled text is missing its message identity")
	}
	if payload.Ordinal < 0 || payload.Offset < 0 {
		return errors.New("scheduled text offsets must be non-negative")
	}
	if payload.Delta == "" || len(payload.Delta) > MaxScheduledTextBytes ||
		!utf8.ValidString(payload.Delta) {
		return errors.New("scheduled text delta is invalid or too large")
	}
	if state.Active.TextBytes+len(payload.Delta) > 8<<20 {
		return errors.New("scheduled run text exceeds the transcript budget")
	}
	partKey := scheduledTextPartKey(payload.AssistantMessageID, payload.Ordinal)
	if state.Active.EndedParts[partKey] {
		return errors.New("scheduled text part already ended")
	}
	if expected := state.Active.TextOffsets[partKey]; payload.Offset != expected {
		return fmt.Errorf("%w: text offset %d, expected %d", errScheduledGap, payload.Offset, expected)
	}
	return nil
}

func validateScheduledToolStart(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := requireActiveScheduledRun(state, payload); err != nil {
		return err
	}
	if payload.ToolCallID == "" || len(payload.ToolCallID) > MaxScheduledValueBytes {
		return errors.New("scheduled tool is missing its call identity")
	}
	if payload.ToolName == "" || len(payload.ToolName) > MaxScheduledValueBytes ||
		payload.ToolTitle == "" || len(payload.ToolTitle) > MaxScheduledValueBytes {
		return errors.New("scheduled tool identity is invalid")
	}
	if len(payload.Input) > MaxScheduledToolInputBytes {
		return errors.New("scheduled tool input is too large")
	}
	if _, exists := state.Active.Tools[payload.ToolCallID]; exists {
		return errors.New("scheduled tool call already exists in this run")
	}
	if len(state.Active.Tools) >= MaxScheduledOpenTools {
		return errors.New("scheduled run tool capacity reached")
	}
	return nil
}

func validateScheduledToolTerminal(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if err := requireActiveScheduledRun(state, payload); err != nil {
		return err
	}
	tool, ok := state.Active.Tools[payload.ToolCallID]
	if !ok || tool.Status != scheduledToolStatusOpen {
		return fmt.Errorf("%w: tool terminal has no matching open call", errScheduledGap)
	}
	wantStatus := scheduledToolStatusCompleted
	if payload.Kind == scheduledToolFailed {
		wantStatus = scheduledToolStatusFailed
	}
	if payload.Status != wantStatus {
		return errors.New("scheduled tool terminal status does not match its kind")
	}
	if len(payload.Output) > MaxScheduledToolOutputBytes && wantStatus == scheduledToolStatusCompleted {
		return errors.New("scheduled tool output is too large")
	}
	if len(payload.Error) > MaxScheduledErrorBytes {
		return errors.New("scheduled tool error is too large")
	}
	return nil
}

func requireActiveScheduledRun(state *scheduledTurnsState, payload ScheduledTurnPayload) error {
	if state.Active == nil {
		return errors.New("scheduled observation has no active run")
	}
	if state.Active.AutomationID != payload.AutomationID || state.Active.Run != payload.Run {
		return errors.New("scheduled observation does not match the active run")
	}
	return nil
}

// Retire persists accepted ordering and lifecycle state without changing the
// public binding configuration.
func (ScheduledTurnsBehavior) Retire(state any, admission Admission) (any, bool) {
	current, ok := state.(*scheduledTurnsState)
	if !ok || admission.Scheduled == nil {
		return state, false
	}
	payload := *admission.Scheduled
	next := cloneScheduledState(current)
	next.LastSequence = admission.Sequence
	switch {
	case next.Active != nil:
		applyScheduledRetire(next, payload)
	case payload.Kind == scheduledTurnStarted:
		next.Recovered = nil
		applyScheduledRetire(next, payload)
	default:
		index := recoveredRunIndex(next, payload.AutomationID, payload.Run)
		if index < 0 {
			return next, true
		}
		view := &scheduledTurnsState{Active: next.Recovered[index]}
		applyScheduledRetire(view, payload)
		if isScheduledTerminalKind(payload.Kind) {
			next.Recovered = append(next.Recovered[:index], next.Recovered[index+1:]...)
		}
	}
	return next, true
}

func recoveredRunIndex(state *scheduledTurnsState, automationID string, run int64) int {
	for index, candidate := range state.Recovered {
		if candidate.AutomationID == automationID && candidate.Run == run {
			return index
		}
	}
	return -1
}

func applyScheduledRetire(state *scheduledTurnsState, payload ScheduledTurnPayload) {
	switch payload.Kind {
	case scheduledTurnStarted:
		state.Active = &scheduledRunState{
			AutomationID: payload.AutomationID,
			Run:          payload.Run,
			TextOffsets:  map[string]int{},
			EndedParts:   map[string]bool{},
			Tools:        map[string]scheduledToolState{},
		}
	case scheduledTurnCompleted, scheduledTurnFailed, scheduledTurnInterrupted:
		state.Active = nil
	case ScheduledTurnKindUncertain:
		if state.Active == nil {
			return
		}
		state.Active.Uncertain = true
		state.Active.UncertainReason = payload.Reason
	case scheduledTextDelta:
		if state.Active == nil {
			return
		}
		partKey := scheduledTextPartKey(payload.AssistantMessageID, payload.Ordinal)
		state.Active.TextOffsets[partKey] = payload.Offset + len(payload.Delta)
		state.Active.TextBytes += len(payload.Delta)
	case scheduledToolStarted:
		if state.Active == nil {
			return
		}
		state.Active.Tools[payload.ToolCallID] = scheduledToolState{
			Name: payload.ToolName, Title: payload.ToolTitle, Status: scheduledToolStatusOpen,
			Input: append(json.RawMessage(nil), payload.Input...),
		}
	case scheduledToolCompleted, scheduledToolFailed:
		if state.Active == nil {
			return
		}
		tool := state.Active.Tools[payload.ToolCallID]
		tool.Status = payload.Status
		state.Active.Tools[payload.ToolCallID] = tool
	}
}

func cloneScheduledState(state *scheduledTurnsState) *scheduledTurnsState {
	next := &scheduledTurnsState{
		Binding: state.Binding, LastSequence: state.LastSequence,
	}
	if state.Active != nil {
		next.Active = cloneScheduledRunState(state.Active)
	}
	for _, run := range state.Recovered {
		next.Recovered = append(next.Recovered, cloneScheduledRunState(run))
	}
	return next
}

func cloneScheduledRunState(run *scheduledRunState) *scheduledRunState {
	cloned := &scheduledRunState{
		AutomationID:    run.AutomationID,
		Run:             run.Run,
		TextOffsets:     make(map[string]int, len(run.TextOffsets)),
		EndedParts:      make(map[string]bool, len(run.EndedParts)),
		Tools:           make(map[string]scheduledToolState, len(run.Tools)),
		TextBytes:       run.TextBytes,
		Uncertain:       run.Uncertain,
		UncertainReason: run.UncertainReason,
	}
	for key, value := range run.TextOffsets {
		cloned.TextOffsets[key] = value
	}
	for key, value := range run.EndedParts {
		cloned.EndedParts[key] = value
	}
	for key, value := range run.Tools {
		value.Input = append(json.RawMessage(nil), value.Input...)
		cloned.Tools[key] = value
	}
	return cloned
}

func scheduledTextPartKey(messageID string, ordinal int) string {
	return fmt.Sprintf("%s:%d", messageID, ordinal)
}
