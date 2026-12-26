package acp

import (
	"context"
	"errors"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"
)

// restoreSessionState uses advertised session/resume to restore the provider
// conversation without transferring history that Kandev already stores.
func (a *Adapter) restoreSessionState(
	ctx context.Context,
	conn *acp.ClientSideConnection,
	capabilities acp.AgentCapabilities,
	req acp.LoadSessionRequest,
) (acp.LoadSessionResponse, bool, error) {
	if capabilities.SessionCapabilities.Resume == nil {
		resp, err := a.loadSessionWithReplay(ctx, conn, req)
		return resp, true, err
	}
	a.logger.Info("resuming session without history replay", zap.String("session_id", string(req.SessionId)))
	resumeCtx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.agentID, "session.resume")
	span.SetAttributes(attribute.String("session_id", string(req.SessionId)))
	resp, err := conn.ResumeSession(resumeCtx, acp.ResumeSessionRequest{
		SessionId:             req.SessionId,
		Cwd:                   req.Cwd,
		McpServers:            req.McpServers,
		AdditionalDirectories: req.AdditionalDirectories,
		Meta:                  req.Meta,
	})
	if err != nil {
		span.RecordError(err)
	}
	span.End()
	var requestErr *acp.RequestError
	if ctx.Err() == nil && capabilities.LoadSession && errors.As(err, &requestErr) && requestErr.Code == -32601 {
		a.logger.Warn("advertised session/resume unsupported, loading session history",
			zap.String("session_id", string(req.SessionId)))
		// Live notifications from the failed resume can still be queued. Drain
		// them before replay suppression changes how the worker interprets them.
		if !a.syncNotifQueue() {
			barrierErr := ctx.Err()
			if barrierErr == nil {
				barrierErr = context.Canceled
			}
			return acp.LoadSessionResponse{}, false, barrierErr
		}
		resp, err := a.loadSessionWithReplay(ctx, conn, req)
		return resp, true, err
	}
	return acp.LoadSessionResponse(resp), false, err
}

// loadSessionWithReplay traces the history transfer separately from a preceding resume attempt.
func (a *Adapter) loadSessionWithReplay(
	ctx context.Context,
	conn *acp.ClientSideConnection,
	req acp.LoadSessionRequest,
) (acp.LoadSessionResponse, error) {
	// Updates queued before the load are live, so the worker must handle them
	// before it starts to treat updates as replayed history.
	if !a.syncNotifQueueThen(func() {
		a.mu.Lock()
		a.isLoadingSession = true
		a.loadingSessionID = string(req.SessionId)
		a.loadReplayPlan = nil
		a.mu.Unlock()
	}) {
		return acp.LoadSessionResponse{}, context.Canceled
	}
	ctx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.agentID, "session.load")
	defer span.End()
	span.SetAttributes(attribute.String("session_id", string(req.SessionId)))
	resp, err := conn.LoadSession(ctx, req)
	if err != nil {
		span.RecordError(err)
	}
	return resp, err
}
