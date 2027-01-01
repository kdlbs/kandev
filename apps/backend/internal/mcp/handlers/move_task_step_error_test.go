package handlers

import (
	"errors"
	"fmt"
	"testing"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
)

func TestTargetStepLookupError(t *testing.T) {
	code, message := targetStepLookupError(wfmodels.ErrWorkflowStepNotFound)
	assert.Equal(t, ws.ErrorCodeValidation, code)
	assert.Equal(t, "target workflow_step_id does not exist", message)

	for _, err := range []error{
		workflowservice.ErrNotVisible,
		fmt.Errorf("lookup: %w", wfmodels.ErrWorkflowStepNotFound),
	} {
		code, message = targetStepLookupError(err)
		assert.Equal(t, ws.ErrorCodeValidation, code)
		assert.Equal(t, "target workflow_step_id does not exist", message)
	}

	code, message = targetStepLookupError(errors.New("database is locked"))
	assert.Equal(t, ws.ErrorCodeInternalError, code)
	assert.Equal(t, "failed to validate target workflow step", message)
}
