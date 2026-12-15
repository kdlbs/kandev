// Package move contains the transport-neutral contract for a one-shot
// workflow-step move. It deliberately has no task, persistence, or
// orchestrator dependencies so every move entry point can share the same
// normalization and validation rules.
package move

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// EntryOptions are one-shot options applied when a task enters a workflow
// step. They do not modify the target step's durable configuration.
//
// The pointer to EntryOptions is the optional nested entry_options value on a
// move request. NormalizeEntryOptions returns nil when the value is empty.
type EntryOptions struct {
	ResetContext bool   `json:"reset_context,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	// SkipStepPrompt suppresses the destination step's configured prompt (and
	// its task-description fallback) for this one entry. With instructions, the
	// agent auto-starts a turn carrying only those instructions; without
	// instructions, no turn starts and the task lands idle.
	SkipStepPrompt bool `json:"skip_step_prompt,omitempty"`

	// Session overrides replace the destination step's session settings for
	// this one entry. They are accepted only from human move surfaces.

	// AgentProfileID routes this entry to the given profile ahead of the task's
	// workflow agent replacement, the step profile, and its session target.
	AgentProfileID string `json:"agent_profile_id,omitempty"`
	// Model and ConfigOptions are applied to the recipient session before the
	// entry prompt and persist as its durable runtime overrides.
	Model         string            `json:"model,omitempty"`
	ConfigOptions map[string]string `json:"config_options,omitempty"`
	// SessionMode replaces the step's set_session_mode action for this entry.
	SessionMode string `json:"session_mode,omitempty"`
	// PlanMode and AutoStart are tri-state: nil keeps the step default, and an
	// explicit false suppresses the step's action.
	PlanMode  *bool `json:"plan_mode,omitempty"`
	AutoStart *bool `json:"auto_start,omitempty"`
	// SetAsOriginal makes Model and ConfigOptions the task's recorded original
	// session configuration, which later restore_original rules return to.
	SetAsOriginal bool `json:"set_as_original,omitempty"`
}

// UnmarshalJSON keeps all request transports fail-closed when a caller sends
// a misspelled or otherwise unsupported option. Without a typed decoder,
// encoding/json silently drops unknown fields and the move would be accepted
// while applying a different contract than the caller requested.
func (o *EntryOptions) UnmarshalJSON(data []byte) error {
	type entryOptions EntryOptions
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var decoded entryOptions
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	*o = EntryOptions(decoded)
	return nil
}

// StepEntryOptions is the explicit workflow-step vocabulary for the nested
// entry_options value. It is an alias so transports do not need duplicate
// shapes while callers can use the name that matches their boundary.
type StepEntryOptions = EntryOptions

// Options is a short vocabulary alias for callers that refer to the nested
// value as move options.
type Options = EntryOptions

// MoveChange describes whether a move changes the workflow step or only its
// position metadata. Entry options are meaningful only for Step changes.
type MoveChange string

const (
	MoveChangeNone         MoveChange = "none"
	MoveChangePositionOnly MoveChange = "position_only"
	MoveChangeStep         MoveChange = "step"
)

// HasOverrides reports whether options contain at least one effective value.
// Whitespace-only strings are treated as absent, matching normalization.
func HasOverrides(options *EntryOptions) bool {
	return normalizedCopy(options) != nil
}

// HasOverrides reports whether this value contains at least one effective
// entry option.
func (o *EntryOptions) HasOverrides() bool {
	return HasOverrides(o)
}

// DecodeEntryOptionsJSON decodes a persisted entry payload strictly. Unknown
// fields and trailing JSON are rejected so corrupted or newer payloads cannot
// be silently treated as an option-less move.
func DecodeEntryOptionsJSON(encoded []byte) (*EntryOptions, error) {
	trimmed := bytes.TrimSpace(encoded)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) {
		return nil, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("workflow move entry options must be a JSON object")
	}
	for _, field := range []string{"reset_context", "instructions", "skip_step_prompt"} {
		if raw, ok := fields[field]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil, fmt.Errorf("workflow move entry option %s cannot be null", field)
		}
	}
	var options EntryOptions
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&options); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("multiple JSON values")
		}
		return nil, err
	}
	if !options.HasOverrides() {
		return nil, nil
	}
	return &options, nil
}

// EncodeEntryOptionsJSON encodes one-shot move options for the pending marker.
// It round-trips with DecodeEntryOptionsJSON: option-less input encodes to the
// empty object, which decode treats as an ordinary move.
func EncodeEntryOptionsJSON(options *EntryOptions) (json.RawMessage, error) {
	normalized := normalizedCopy(options)
	if normalized == nil {
		return json.RawMessage("{}"), nil
	}
	return json.Marshal(normalized)
}

func normalizedCopy(options *EntryOptions) *EntryOptions {
	if options == nil {
		return nil
	}
	copy := *options
	copy.Instructions = strings.TrimSpace(copy.Instructions)
	copy.AgentProfileID = strings.TrimSpace(copy.AgentProfileID)
	copy.Model = strings.TrimSpace(copy.Model)
	copy.SessionMode = strings.TrimSpace(copy.SessionMode)
	copy.ConfigOptions = cleanConfigOptions(copy.ConfigOptions)
	if copy.isEmpty() {
		return nil
	}
	return &copy
}

// cleanConfigOptions trims keys and values and drops blank entries and the
// reserved model and mode keys, which travel only through their own fields.
func cleanConfigOptions(options map[string]string) map[string]string {
	clean := make(map[string]string, len(options))
	for key, value := range options {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" || key == "model" || key == "mode" {
			continue
		}
		clean[key] = value
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

func (o EntryOptions) isEmpty() bool {
	return !o.ResetContext && o.Instructions == "" && !o.SkipStepPrompt && !o.HasSessionOverrides()
}

// HasSessionOverrides reports whether any human-only session override is set.
func (o EntryOptions) HasSessionOverrides() bool {
	return len(HumanOnlyFields(&o)) > 0
}

// HumanOnlyFields returns, in a stable order, the JSON names of the session
// override fields that are set. Agent move surfaces reject these fields.
func HumanOnlyFields(options *EntryOptions) []string {
	if options == nil {
		return nil
	}
	var fields []string
	add := func(set bool, name string) {
		if set {
			fields = append(fields, name)
		}
	}
	add(strings.TrimSpace(options.AgentProfileID) != "", "agent_profile_id")
	add(strings.TrimSpace(options.Model) != "", "model")
	add(len(cleanConfigOptions(options.ConfigOptions)) > 0, "config_options")
	add(strings.TrimSpace(options.SessionMode) != "", "session_mode")
	add(options.PlanMode != nil, "plan_mode")
	add(options.AutoStart != nil, "auto_start")
	add(options.SetAsOriginal, "set_as_original")
	return fields
}
