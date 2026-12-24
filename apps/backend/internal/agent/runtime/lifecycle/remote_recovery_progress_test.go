package lifecycle

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRemoteProofReason(t *testing.T) {
	for message, want := range map[string]string{
		"historical settled delivery evidence no longer matches the retained owner":        RemoteRecoveryReasonRecoveryBlocked,
		"authenticated remote delivery descriptor omits the pinned interrupted submission": RemoteRecoveryReasonMissingSubmission,
		"history gap":      RemoteRecoveryReasonReplayGap,
		"identity changed": RemoteRecoveryReasonOwnerMismatch,
		"unauthorized":     RemoteRecoveryReasonProviderAuth,
	} {
		require.Equal(t, want, classifyRemoteRecoveryReason(errors.New(message), remoteRecoveryStageProofOrRegistration), message)
	}
}
