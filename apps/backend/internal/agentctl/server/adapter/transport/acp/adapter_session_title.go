package acp

import (
	"context"
	"errors"
	"fmt"

	acp "github.com/coder/acp-go-sdk"
)

// SetSessionTitle forwards an explicit local label to the connected capable
// agent. It never starts a process and does not emit an echo.
func (a *Adapter) SetSessionTitle(ctx context.Context, title string) (string, error) {
	a.mu.RLock()
	conn := a.acpConn
	sessionID := a.sessionID
	closed := a.closed
	capabilities := a.capabilities
	a.mu.RUnlock()
	if conn == nil || closed {
		return "", errors.New("adapter not initialized")
	}
	if capabilities.SessionCapabilities.Title == nil {
		return "", errors.New("agent does not advertise session.title")
	}
	if sessionID == "" {
		return "", errors.New("no active ACP session")
	}
	reply, err := conn.SetSessionTitle(ctx, acp.SetSessionTitleRequest{
		SessionId: acp.SessionId(sessionID), Title: title,
	})
	if err != nil {
		return "", fmt.Errorf("set session title failed: %w", err)
	}
	return reply.Title, nil
}
