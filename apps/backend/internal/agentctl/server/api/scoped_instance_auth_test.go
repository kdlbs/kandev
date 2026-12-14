package api

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/instanceauth"
	"github.com/stretchr/testify/require"
)

func TestScopedInstanceCredentialsFollowControlRotation(t *testing.T) {
	control := newCredentialState("initial-task-token")
	first := scopedInstanceCredentialSource{credentialState: control, instanceID: "first"}
	second := scopedInstanceCredentialSource{credentialState: control, instanceID: "second"}
	firstToken := instanceauth.Derive(control.Latest(), "first")
	secondToken := instanceauth.Derive(control.Latest(), "second")

	accepted, invalidated := first.AcceptsFullWithInvalidation(firstToken)
	require.True(t, accepted)
	require.False(t, first.AcceptsFull(secondToken))
	require.False(t, second.AcceptsFull(firstToken))
	require.False(t, first.AcceptsFull(control.Latest()))
	require.False(t, control.AcceptsFull(firstToken))
	require.True(t, control.AcceptsFull("initial-task-token"))

	_, replacement, err := control.Rotate("initial-task-token")
	require.NoError(t, err)
	require.False(t, first.AcceptsFull(firstToken))
	require.True(t, first.AcceptsFull(instanceauth.Derive(replacement, "first")))
	require.True(t, second.AcceptsFull(instanceauth.Derive(replacement, "second")))
	select {
	case <-invalidated:
	default:
		t.Fatal("rotation did not invalidate the authenticated stream generation")
	}
}
