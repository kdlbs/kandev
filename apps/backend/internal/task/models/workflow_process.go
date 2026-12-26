package models

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrWorkflowProcessUnsupported means the execution runtime does not
	// advertise process observation or the optional ticket observer is absent.
	ErrWorkflowProcessUnsupported = errors.New("workflow process observation is unsupported")
	// ErrWorkflowProcessLost means a previously observed handle can no longer
	// be authenticated or retained on the exact instance.
	ErrWorkflowProcessLost = errors.New("workflow process observation is lost")
)

// WorkflowProcessObservation is a bounded, identity-verified view of one
// managed process handle. It contains no raw provider payloads.
type WorkflowProcessObservation struct {
	ProcessID  string
	SessionID  string
	InstanceID string
	Kind       string
	ScriptName string
	Status     string
	ExitCode   *int
	Cursor     string
	ResultRef  string
	LogRef     string
	UpdatedAt  time.Time
}

// Terminal reports whether the process result is final.
func (o WorkflowProcessObservation) Terminal() bool {
	switch strings.ToLower(strings.TrimSpace(o.Status)) {
	case "exited", "failed", "stopped":
		return true
	default:
		return false
	}
}

// WorkflowProcessCursor is the compact change token for one observation.
func WorkflowProcessCursor(status string, exitCode *int) string {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		status = "unknown"
	}
	switch status {
	case "exited", "failed", "stopped":
		if exitCode == nil {
			return status + ":unknown"
		}
		return status + ":" + strconv.Itoa(*exitCode)
	default:
		return status
	}
}

// WorkflowProcessResultRef is the bounded result carried by a settled wait or
// completion receipt. Pending observations have no result reference.
func WorkflowProcessResultRef(observation WorkflowProcessObservation) string {
	if !observation.Terminal() {
		return ""
	}
	return "process:" + WorkflowProcessCursor(observation.Status, observation.ExitCode)
}

// WorkflowProcessResultText renders a compact, bounded result for messages.
func WorkflowProcessResultText(resultRef string) string {
	value := strings.TrimPrefix(strings.TrimSpace(resultRef), "process:")
	if value == "" {
		return "result unavailable"
	}
	parts := strings.SplitN(value, ":", 2)
	status := parts[0]
	if len(parts) == 2 && parts[1] != "" && parts[1] != "unknown" {
		if parts[1] == "0" {
			return fmt.Sprintf("%s (exit code 0)", status)
		}
		return fmt.Sprintf("%s (exit code %s)", status, parts[1])
	}
	return status
}
