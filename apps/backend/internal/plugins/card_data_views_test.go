package plugins

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestCardDataViewsAllowSelectedAgentOnly(t *testing.T) {
	svc, source := newDataTestService(t)
	drafts := newFakeCardDrafts()
	cards := NewCardStore(t.TempDir(), drafts, soloResult(true, false), nil)
	svc.SetChatCards(cards, false)
	author := cardTestAuthor("user-a", "ws-1", false)
	publishCard(t, cards, drafts, author, dataTestPluginID, "My agent", []byte("module-card"), 0)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Claude"))

	router := dataRouterAs(t, svc, dataUser("user-a"))
	rec := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"value":{"agentLabel":"Claude","state":"RUNNING"}}`, rec.Body.String())

	for _, path := range []string{
		dataPath("tasks", "workspace_id=ws-1&workflow_id=wf-1"),
		dataPath("sessions", "workspace_id=ws-1&task_id=chat-1"),
		dataPath("open-target", "workspace_id=ws-1&task_id=chat-1&session_id=session-1"),
	} {
		rec = dataGet(router, path)
		requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	}

	foreign := dataRouterAs(t, svc, dataUser("user-b"))
	rec = dataGet(foreign, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	rec = dataGet(router, dataPath("selected-agent", "workspace_id=ws-2&session_id=session-1"))
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	notCard := "/api/plugins/not-this-card/data/v1/selected-agent?workspace_id=ws-1&session_id=session-1"
	rec = dataGet(router, notCard)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
}

func TestCardDataViewsSyntheticLocalAndPendingBaseline(t *testing.T) {
	svc, source := newDataTestService(t)
	drafts := newFakeCardDrafts()
	cards := NewCardStore(t.TempDir(), drafts, soloResult(true, false), nil)
	svc.SetChatCards(cards, true)
	synthetic := dataSyntheticUser()
	author := cardTestAuthor(synthetic.UserID, "ws-1", true)
	source.addTask(dataOwnedChat("chat-local", "ws-1", synthetic.UserID))
	source.addSession(dataChatSession("session-local", "chat-local", models.TaskSessionStateWaitingForInput, "Mock"))
	router := dataRouterAs(t, svc, synthetic)

	// Pending card before claim: the card id is not served yet.
	pendingCandidate := drafts.add(author, "chat-pending", 1, "Pending", []byte("module-pending"))
	applied := applyCard(t, cards, author, "apply-pending", pendingCandidate.ID, 1, pendingCandidate.Digest, 0)
	pendingPath := "/api/plugins/chat-pending/data/v1/selected-agent?workspace_id=ws-1&session_id=session-local"
	rec := dataGet(router, pendingPath)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	// The claimed trial may read selected status.
	claim, err := cards.Claim(context.Background(), author, "browser-local", applied.Pending.Operation)
	require.NoError(t, err)
	rec = dataGet(router, pendingPath)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"value":{"agentLabel":"Mock","state":"WAITING_FOR_INPUT"}}`, rec.Body.String())

	// The claimed trial may read status only; listing and opening stay denied.
	for _, path := range []string{
		"/api/plugins/chat-pending/data/v1/tasks?workspace_id=ws-1&workflow_id=wf-1",
		"/api/plugins/chat-pending/data/v1/sessions?workspace_id=ws-1&task_id=chat-local",
		"/api/plugins/chat-pending/data/v1/open-target?workspace_id=ws-1&task_id=chat-local&session_id=session-local",
	} {
		rec = dataGet(router, path)
		requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	}

	// Once the trial fails, the pending card id is no longer served.
	_, err = cards.Fail(author, "browser-local", claim.Operation, claim.Handle, "load")
	require.NoError(t, err)
	rec = dataGet(router, pendingPath)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	// A live synthetic card works only while local sign-in-off access is allowed.
	publishCard(t, cards, drafts, author, "chat-live", "Live", []byte("module-live"), 0)
	livePath := "/api/plugins/chat-live/data/v1/selected-agent?workspace_id=ws-1&session_id=session-local"
	rec = dataGet(router, livePath)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	svc.SetChatCards(cards, false)
	rec = dataGet(router, livePath)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
}
