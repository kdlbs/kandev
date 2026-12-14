package executor

import (
	"context"
	"errors"
	"strings"
	"testing"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// @covers AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.1, AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3
func TestBuildBootstrapLastAgentErrorClassifiesUnwrappedFreshStart(t *testing.T) {
	errorValue := (&Executor{}).buildBootstrapLastAgentError(
		context.Background(), "task-1", "session-1", "execution-1", errors.New("admission failed"), false,
	)
	if len(errorValue.Causes) != 1 {
		t.Fatalf("causes = %#v, want one fresh-start cause", errorValue.Causes)
	}
	cause := errorValue.Causes[0]
	if cause.Operation != models.AgentErrorCauseOperationStart ||
		cause.Code != models.AgentErrorCauseCodeUnknown ||
		cause.Reason != "unclassified" {
		t.Fatalf("cause = %#v, want an unclassified start cause", cause)
	}
	if !strings.Contains(errorValue.Details, "cause=unclassified") {
		t.Fatalf("details = %q, want the fresh-start class", errorValue.Details)
	}
	loaded, found := models.LoadLastAgentError(map[string]interface{}{
		models.SessionMetaKeyLastAgentError: errorValue,
	})
	if !found || len(loaded.Causes) != 1 || loaded.Causes[0].Reason != "unclassified" {
		t.Fatalf("loaded error = %#v, found=%v, want persisted class reason", loaded, found)
	}
}

// @covers AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3
func TestBuildBootstrapLastAgentErrorKeepsTypedClassReason(t *testing.T) {
	errorValue := (&Executor{}).buildBootstrapLastAgentError(
		context.Background(), "task-1", "session-1", "execution-1",
		&agentruntime.BootstrapFailure{
			Operation: models.AgentErrorCauseOperationResume,
			Code:      models.AgentErrorCauseCodeUnknown,
			Class:     "agentctl_unreachable",
		}, true,
	)
	if len(errorValue.Causes) != 1 || errorValue.Causes[0].Reason != "agentctl_unreachable" {
		t.Fatalf("causes = %#v, want the bounded class in reason", errorValue.Causes)
	}
	if !strings.Contains(errorValue.Details, "cause=agentctl_unreachable") {
		t.Fatalf("details = %q, want the bounded class", errorValue.Details)
	}
}

func TestBootstrapFailureCauseProcessExitStatus(t *testing.T) {
	exitCode := 1
	causes, safeReason := bootstrapFailureCause(&agentruntime.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationResume,
		Code:      models.AgentErrorCauseCodeProcessExited,
		Reason:    models.AgentErrorCauseReasonMiseConfigUntrusted,
		ExitCode:  &exitCode,
	}, true)
	if safeReason != models.AgentErrorCauseCodeProcessExited || len(causes) != 1 {
		t.Fatalf("causes = %#v, safeReason = %q", causes, safeReason)
	}
	cause := causes[0]
	if cause.ExitCode == nil || *cause.ExitCode != 1 ||
		cause.Reason != models.AgentErrorCauseReasonMiseConfigUntrusted ||
		cause.Detail != models.AgentErrorCauseProcessExitedDetail {
		t.Fatalf("process exit cause = %#v", cause)
	}
}

func TestBootstrapFailureCauseDoesNotTrustProcessDetail(t *testing.T) {
	exitCode := 2
	causes, _ := bootstrapFailureCause(&agentruntime.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationStart,
		Code:      models.AgentErrorCauseCodeProcessExited,
		Reason:    "private_reason",
		Detail:    "raw /private/workspace/mise.toml",
		ExitCode:  &exitCode,
	}, false)
	if len(causes) != 1 {
		t.Fatalf("causes = %#v", causes)
	}
	cause := causes[0]
	if cause.Detail != models.AgentErrorCauseProcessExitedDetail ||
		cause.Reason != models.AgentErrorCauseReasonUnclassified {
		t.Fatalf("cause = %#v, want fixed detail and unclassified reason", cause)
	}
}

func TestBuildBootstrapLastAgentErrorDisablesPolicyRetry(t *testing.T) {
	got := (&Executor{}).buildBootstrapLastAgentError(t.Context(), "task", "session", "execution", policy.ErrHostDisabled, false)
	if got.Code != policy.ErrorCode(policy.ErrHostDisabled) || len(got.RecoveryActions) != 0 {
		t.Fatalf("unexpected recovery: %+v", got)
	}
}
