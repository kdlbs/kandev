package api

import (
	"context"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

type replacementProbeRequest struct {
	SessionID string `json:"session_id"`
}

var probeReplacementBackgroundWorkloads = probe.ProbeProviderBackgroundWorkloads

func (s *Server) handleWSReplacementProbe(_ context.Context, msg *ws.Message) *ws.Message {
	var req replacementProbeRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}
	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}
	if req.SessionID == "" || req.SessionID != s.cfg.SessionID {
		return replacementProbeResponse(msg, probe.ResultUnknown)
	}
	recorder, ok := agentAdapter.(adapter.ProviderSettlementRecorder)
	if !ok {
		return replacementProbeResponse(msg, probe.ResultUnknown)
	}
	start, ok := recorder.RecordedProviderSettlementStart(agentAdapter.GetSessionID())
	if !ok {
		return replacementProbeResponse(msg, probe.ResultUnknown)
	}
	result, err := probeReplacementBackgroundWorkloads(s.procMgr.AgentPID(), start, s.procMgr.ProcessManagerID())
	if err != nil {
		s.logger.Warn("provider replacement background probe failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return replacementProbeResponse(msg, probe.ResultUnknown)
	}
	return replacementProbeResponse(msg, result)
}

func replacementProbeResponse(msg *ws.Message, result probe.Result) *ws.Message {
	resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(result)})
	return resp
}
