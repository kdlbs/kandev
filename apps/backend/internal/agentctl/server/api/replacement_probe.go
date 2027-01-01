package api

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

type replacementProbeRequest struct {
	SessionID string `json:"session_id"`
}

const (
	// The adapter releases a finished prompt shortly after it reports
	// completion, so one busy reading is not proof of running work.
	replacementReadyTimeout  = 500 * time.Millisecond
	replacementReadyInterval = 25 * time.Millisecond
)

var probeReplacementBackgroundWorkloads = (*process.Manager).ProviderBackgroundWorkloads

func (s *Server) handleWSReplacementProbe(ctx context.Context, msg *ws.Message) *ws.Message {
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
	if replacer, ok := agentAdapter.(adapter.ProviderMCPReplacer); ok && !providerIsIdle(ctx, replacer) {
		return replacementProbeResponse(msg, probe.ResultLive)
	}
	result, err := probeReplacementBackgroundWorkloads(s.procMgr, start)
	if err != nil {
		s.logger.Warn("provider replacement background probe failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return replacementProbeResponse(msg, probe.ResultUnknown)
	}
	return replacementProbeResponse(msg, result)
}

// providerIsIdle reports whether the adapter has no active prompt, scheduled
// wakeup, or unresolved background work. Those can exist without a process.
func providerIsIdle(ctx context.Context, replacer adapter.ProviderMCPReplacer) bool {
	ctx, cancel := context.WithTimeout(ctx, replacementReadyTimeout)
	defer cancel()
	for {
		if replacer.ProviderMCPReplacementReady(ctx) == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(replacementReadyInterval):
		}
	}
}

func replacementProbeResponse(msg *ws.Message, result probe.Result) *ws.Message {
	resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(result)})
	return resp
}
