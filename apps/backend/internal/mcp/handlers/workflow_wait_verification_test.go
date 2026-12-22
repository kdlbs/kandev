package handlers

import (
	"testing"

	"github.com/stretchr/testify/require"

	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestWorkflowWaitTrustedVerificationIsExplicitlyUnsupported(t *testing.T) {
	msg := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{})
	response, err := validateWorkflowWaitRegistrationInput(msg, workflowWaitRequest{
		OperationID: "wait-verification-op", Kind: "verification", SourceRef: "waitsrc_verification",
	}, stepCompletionLaunch{})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.Contains(t, string(response.Payload), `"status":"unsupported"`)
	require.Contains(t, string(response.Payload), `"kind":"verification"`)
	require.False(t, workflowWaitDiscoveryKindSupported("verification"))
}
