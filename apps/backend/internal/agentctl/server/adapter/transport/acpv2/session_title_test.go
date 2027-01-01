package acpv2

import (
	"testing"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func sessionInfo(fields map[string]any) map[string]any {
	fields["sessionUpdate"] = "session_info_update"
	return fields
}

func TestSessionInfoSkipsMetadataOnlyUpdate(t *testing.T) {
	f := newAccountingFixture(t, codexACPAgentID, "2.18.0")
	f.update(fixtureSession, sessionInfo(map[string]any{"_meta": map[string]any{"codex": map[string]any{}}}))
	f.update(fixtureSession, sessionInfo(map[string]any{"title": "Repair login"}))
	event := f.event(streams.EventTypeSessionInfo)
	require.Equal(t, "Repair login", event.SessionTitle)
	require.False(t, event.TaskTitleCandidate, "Codex titles are not qualified to name a task")
}

func TestSetSessionTitle(t *testing.T) {
	f := newAccountingFixture(t, claudeShellAgentID, "0.120.1")
	f.update(fixtureSession, sessionInfo(map[string]any{"title": "Repair login"}))
	require.True(t, f.event(streams.EventTypeSessionInfo).TaskTitleCandidate)

	_, err := f.adapter.SetSessionTitle(f.ctx, fixtureSession, "My tab")
	require.ErrorContains(t, err, "does not advertise session.title")

	f.adapter.mu.Lock()
	f.adapter.info.Capabilities.Session.Title = &wire.Capability{}
	f.adapter.mu.Unlock()
	_, err = f.adapter.SetSessionTitle(f.ctx, "other-session", "My tab")
	require.ErrorContains(t, err, "session changed")
	f.update(fixtureSession, sessionInfo(map[string]any{"title": "Repair the login"}))
	require.True(t, f.event(streams.EventTypeSessionInfo).TaskTitleCandidate, "an unsent rename changes nothing")

	var accepted string
	done := asyncCall(func() (err error) {
		accepted, err = f.adapter.SetSessionTitle(f.ctx, fixtureSession, "My tab")
		return err
	})
	request := f.read("session/set_title")
	require.Equal(t, map[string]any{"sessionId": fixtureSession, "title": "My tab"}, request.Params)
	f.reply(request, map[string]any{"title": "my tab"})
	require.NoError(t, f.wait(done))
	require.Equal(t, "my tab", accepted)

	f.update(fixtureSession, sessionInfo(map[string]any{"title": "my tab"}))
	require.False(t, f.event(streams.EventTypeSessionInfo).TaskTitleCandidate, "a rename echo must not name the task")
}
