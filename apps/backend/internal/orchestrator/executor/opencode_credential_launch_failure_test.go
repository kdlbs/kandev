package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-EXECUTORS-OPENCODE-AUTH-001.3
func TestOpenCodeCredentialBootstrapFailureProjectsSafeCause(t *testing.T) {
	const secret = "synthetic-secret-credential-value"
	err := &lifecycle.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationStart,
		Code:      models.AgentErrorCauseCodeUnknown,
		Class:     lifecycle.BootstrapClassOpenCodeCredentialInspectionFailed,
		Detail:    "OpenCode credentials could not be inspected on the remote sandbox. Verify the destination OpenCode installation, then retry setup.",
		Cause:     errors.New(secret),
	}
	errorValue := (&Executor{}).buildLastAgentError(context.Background(), "task-1", "", err)
	require.NotEmpty(t, errorValue.Causes)
	require.Equal(t, models.AgentErrorCauseCodeUnknown, errorValue.Causes[0].Code)
	require.Equal(t, models.AgentErrorCauseReasonOpenCodeCredentialInspectionFailed, errorValue.Causes[0].Reason)
	require.Contains(t, errorValue.Causes[0].Detail, "OpenCode credentials could not be inspected")
	require.NotContains(t, errorValue.Causes[0].Detail, secret)
	require.NotContains(t, errorValue.Details, secret)
}
