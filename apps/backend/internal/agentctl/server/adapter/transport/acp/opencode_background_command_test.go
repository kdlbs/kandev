package acp

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestUnverifiedOpenCodeWorkloadSeparatesDescriptionAndCommand(t *testing.T) {
	const (
		command = "timeout 60 npm run build"
		title   = "Build release artifacts"
	)
	payload := streams.NewShellExec(command, "", title, 0, true)
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "shell-1", true, false)

	observation := unverifiedOpenCodeWorkloadObservation(payload, "call-1")
	require.NotNil(t, observation)
	require.Equal(t, title, observation.Title)
	require.Equal(t, command, observation.Command)
}
