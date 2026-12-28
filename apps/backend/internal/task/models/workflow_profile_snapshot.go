package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrInvalidWorkflowProfileSnapshot identifies a snapshot built from
	// incomplete routing data.
	ErrInvalidWorkflowProfileSnapshot = errors.New("invalid workflow profile snapshot")
	// ErrMalformedWorkflowProfileSnapshot identifies a persisted value that no
	// longer conforms to the task routing record.
	ErrMalformedWorkflowProfileSnapshot = errors.New("malformed workflow profile snapshot")
)

const (
	WorkflowProfilePinningEligible = "eligible"
	WorkflowProfilePinningLive     = "live"
)

// WorkflowProfileSnapshotStep records the profile captured for one step that
// does not target another session. An empty ProfileID inherits the captured
// workflow default.
type WorkflowProfileSnapshotStep struct {
	StepID    string `json:"step_id"`
	ProfileID string `json:"profile_id"`
}

// WorkflowProfileSnapshot is the task-owned record of the workflow profiles
// captured at its first admitted agent start.
type WorkflowProfileSnapshot struct {
	WorkflowID       string                        `json:"workflow_id"`
	DefaultProfileID string                        `json:"default_profile_id"`
	Steps            []WorkflowProfileSnapshotStep `json:"steps"`
}

// StepProfile returns the recorded profile for a step. The boolean reports
// whether the step was recorded at all, so an empty recorded profile stays
// distinguishable from a step added after capture.
func (s *WorkflowProfileSnapshot) StepProfile(stepID string) (string, bool) {
	if s == nil {
		return "", false
	}
	for _, step := range s.Steps {
		if step.StepID == stepID {
			return step.ProfileID, true
		}
	}
	return "", false
}

// Validate trims and checks a snapshot. Empty profile IDs are valid and mean
// inheritance; empty step IDs and duplicate steps are not.
func (s *WorkflowProfileSnapshot) Validate() error {
	if s == nil {
		return nil
	}
	s.WorkflowID = strings.TrimSpace(s.WorkflowID)
	s.DefaultProfileID = strings.TrimSpace(s.DefaultProfileID)
	if s.WorkflowID == "" {
		return fmt.Errorf("%w: workflow_id is required", ErrMalformedWorkflowProfileSnapshot)
	}
	seen := make(map[string]struct{}, len(s.Steps))
	for i := range s.Steps {
		step := &s.Steps[i]
		step.StepID = strings.TrimSpace(step.StepID)
		step.ProfileID = strings.TrimSpace(step.ProfileID)
		if step.StepID == "" {
			return fmt.Errorf("%w: step %d requires step_id", ErrMalformedWorkflowProfileSnapshot, i)
		}
		if _, exists := seen[step.StepID]; exists {
			return fmt.Errorf("%w: duplicate step_id %q", ErrMalformedWorkflowProfileSnapshot, step.StepID)
		}
		seen[step.StepID] = struct{}{}
	}
	return nil
}

// EncodeWorkflowProfileSnapshot returns the nullable database representation.
func EncodeWorkflowProfileSnapshot(snapshot *WorkflowProfileSnapshot) (string, error) {
	if snapshot == nil {
		return "", nil
	}
	if err := snapshot.Validate(); err != nil {
		return "", err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return "", fmt.Errorf("encode workflow profile snapshot: %w", err)
	}
	return string(data), nil
}

// DecodeWorkflowProfileSnapshot reads the nullable database representation.
func DecodeWorkflowProfileSnapshot(raw string) (*WorkflowProfileSnapshot, error) {
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "null" {
		return nil, nil
	}
	var snapshot WorkflowProfileSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformedWorkflowProfileSnapshot, err)
	}
	if err := snapshot.Validate(); err != nil {
		return nil, err
	}
	return &snapshot, nil
}
