package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestACPFirstNativeResumeProofRejectsTerminalSQLWithActiveJournal(t *testing.T) {
	f := newUnprovenCompletionFixture(t)
	_, err := f.repo.DB().Exec(`UPDATE agent_delivery_submissions SET terminal_sequence = 1 WHERE id = ?`, f.peer.ID)
	require.NoError(t, err)

	_, err = f.manager.acpFirstNativeResumeProof(t.Context(), f.execution, f.execution.agentctl)
	require.ErrorContains(t, err, "terminal history requires verification")
}
