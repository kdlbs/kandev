package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementRecoversCatalogOnSameCandidate(t *testing.T) {
	if !shared.ProviderWorkloadProbeSupported() {
		t.Skip("provider workload evidence is unavailable on this platform")
	}
	s, root := newNativeProviderReplacementServer(t)
	source, err := s.procMgr.ProviderReplacementSource()
	require.NoError(t, err)
	req := types.ProviderReplacementRequest{Action: "prepare", OperationID: "recover-catalog", Source: source}
	prepared := replacementControlRequest(t, s, req, http.StatusOK)
	req.Action, req.ExpectedVersion = "retire", prepared.Version
	retired := replacementControlRequest(t, s, req, http.StatusOK)

	profile := s.mcpServer.Profile()
	digest, err := p.BuiltinBindingDigest(profile)
	require.NoError(t, err)
	req.Action, req.ExpectedVersion = "activate", retired.Version
	req.Profile, req.TargetStreamID = profile, source.StreamID
	req.Scope = p.ProviderMCPScope{
		BindingID: "recover-catalog-binding", ExecutionID: source.ExecutionID, HelperID: source.HelperID,
		ProcessGeneration: source.ProcessGeneration + 1, HarnessGeneration: source.HarnessGeneration, ProfileDigest: digest,
	}

	fault := filepath.Join(root, "fault")
	require.NoError(t, os.WriteFile(fault, []byte("catalog-unavailable"), 0600))
	waiting := replacementControlRequest(t, s, req, http.StatusOK)
	require.Equal(t, "starting", waiting.Phase)
	require.Equal(t, source.NativeSessionID, s.procMgr.GetSessionID())
	_, err = s.procMgr.BeginProviderOperation("")
	require.Error(t, err, "catalog recovery must retain closed prompt admission")
	candidatePID := s.procMgr.AgentPID()

	require.NoError(t, os.Remove(fault))
	started := replacementControlRequest(t, s, req, http.StatusOK)
	require.Equal(t, "started", started.Phase)
	require.Equal(t, candidatePID, s.procMgr.AgentPID())
	require.True(t, started.NativeResumeConfirmed)
	require.Contains(t, started.Catalog, "kandev-diagnostics")
	req.Action, req.ExpectedVersion = "accept", started.Version
	require.Equal(t, "accepted", replacementControlRequest(t, s, req, http.StatusOK).Phase)
	require.Equal(t, source.NativeSessionID, s.procMgr.GetSessionID())
	starts, err := os.ReadFile(filepath.Join(root, "starts"))
	require.NoError(t, err)
	require.Equal(t, "1\n1\n", string(starts), "recovery must reuse the started replacement")
	_, err = os.Stat(filepath.Join(root, "turns"))
	require.ErrorIs(t, err, os.ErrNotExist, "recovery must not replay a turn")
}
