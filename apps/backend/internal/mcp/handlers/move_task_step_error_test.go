package handlers

import (
	"errors"
	"testing"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
)

func TestTargetStepLookupError(t *testing.T) {
	code, message := targetStepLookupError(wfmodels.ErrWorkflowStepNotFound)
	assert.Equal(t, ws.ErrorCodeValidation, code)
	assert.Equal(t, "target workflow_step_id does not exist", message)

	code, message = targetStepLookupError(errors.New("database is locked"))
	assert.Equal(t, ws.ErrorCodeInternalError, code)
	assert.Equal(t, "failed to validate target workflow step", message)
}
