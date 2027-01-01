package main

import (
	"context"
	"os"

	acp "github.com/coder/acp-go-sdk"
)

func (a *mockAgent) emitSessionNoticeFixture(ctx context.Context, sessionID acp.SessionId) error {
	if os.Getenv("E2E_MOCK_SESSION_NOTICES") != "true" {
		return nil
	}
	a.mu.Lock()
	supported := a.clientSupportsSessionNotices
	a.mu.Unlock()
	if !supported {
		return nil
	}
	fallback := acp.UpdateNotice(acp.NoticeSeverityWarning, "Model fallback")
	fallback.Notice.Description = acp.Ptr("Claude continued with another model. The provider includes <notice> as plain text and this sentence wraps on a phone.")
	for _, update := range []acp.SessionUpdate{
		fallback, fallback, acp.UpdateNotice(acp.NoticeSeverityError, "Provider advisory"),
	} {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: sessionID, Update: update}); err != nil {
			return err
		}
	}
	return nil
}
