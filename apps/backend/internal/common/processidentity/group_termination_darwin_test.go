//go:build darwin

package processidentity

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOriginalOwnerPreservesDarwinRuntimeOnlyProof(t *testing.T) {
	runtime, err := Capture(os.Getpid())
	require.NoError(t, err)
	owner := runtime.WithAgentGroup(darwinIsolatedProcess(t))
	terminated, err := OriginalOwnerTerminated(owner)
	require.NoError(t, err, "a live agent group preserves the known runtime result")
	require.False(t, terminated)

	owner.BirthToken = ""
	terminated, err = OriginalOwnerTerminated(owner)
	require.ErrorIs(t, err, ErrUnverifiableIdentity)
	require.False(t, terminated, "a live agent group never hides an invalid runtime")
}
