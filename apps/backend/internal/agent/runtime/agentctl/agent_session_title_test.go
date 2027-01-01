package client

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestSetSessionTitle(t *testing.T) {
	c, captured := captureStreamRequest(t, okResponse(map[string]any{"success": true, "title": "my tab"}))

	title, err := c.SetSessionTitle(context.Background(), "native-session", "My tab")

	require.NoError(t, err)
	require.Equal(t, "my tab", title)
	request := captured()
	require.Equal(t, "agent.session.set_title", request.Action)
	var payload map[string]string
	require.NoError(t, request.ParsePayload(&payload))
	require.Equal(t, map[string]string{"session_id": "native-session", "title": "My tab"}, payload)
}

func TestSetSessionTitleReportsRejection(t *testing.T) {
	c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent does not support session titles", nil)
		return resp
	})

	_, err := c.SetSessionTitle(context.Background(), "native-session", "My tab")

	require.ErrorContains(t, err, "agent does not support session titles")
}
