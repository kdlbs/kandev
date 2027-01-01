package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

const (
	routedDynamicProfile  = "dynamic-profile"
	routedConcreteProfile = "second-account-profile"
	routedNative          = "native-of-second-account"
)

// routedSuccessorFixture seeds a session whose first conversation is committed
// and whose current execution was launched for another concrete profile.
func routedSuccessorFixture(
	t *testing.T, dynamicProfile, concreteProfile string, routeGeneration int64,
) (*Service, *sqliterepo.Repository, watcher.ACPSessionEventData) {
	t.Helper()
	svc, repo, event := freshStartCommitFixture(t)
	session, err := repo.GetTaskSession(t.Context(), event.SessionID)
	require.NoError(t, err)
	session.AgentProfileID = dynamicProfile
	session.ExecutionProfileID = concreteProfile
	session.RouteGeneration = routeGeneration
	require.NoError(t, repo.UpdateTaskSession(t.Context(), session))
	event.ACPSessionID = routedNative
	event.AdapterVersion = ""
	event.DeliveryHarnessGeneration = 1
	event.DeliveryStreamID = event.DeliveryIncarnationID + ":g1"
	event.DeliveryReplacesNativeConversation = false
	return svc, repo, event
}

func requireRoutedNative(
	t *testing.T, repo *sqliterepo.Repository, event watcher.ACPSessionEventData, native string, history int,
) {
	t.Helper()
	current, err := repo.GetCurrentHarnessSessionGeneration(t.Context(), event.SessionID, event.DeliveryIncarnationID)
	require.NoError(t, err)
	require.EqualValues(t, 1, current.Generation)
	require.Equal(t, native, current.NativeSessionID)
	var count int
	require.NoError(t, repo.DB().QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM harness_native_session_rebinds WHERE session_id = ?`, event.SessionID).Scan(&count))
	require.Equal(t, history, count)
}

func TestDynamicSuccessorRebindsCommittedGeneration(t *testing.T) {
	svc, repo, event := routedSuccessorFixture(t, routedDynamicProfile, routedConcreteProfile, 2)

	svc.handleACPSessionCreated(t.Context(), event)
	requireRoutedNative(t, repo, event, routedNative, 1)
	running, err := repo.GetExecutorRunningBySessionID(t.Context(), event.SessionID)
	require.NoError(t, err)
	require.Equal(t, routedNative, running.ResumeToken)

	svc.handleACPSessionCreated(t.Context(), event)
	requireRoutedNative(t, repo, event, routedNative, 1)
}

func TestSessionCreatedKeepsCommittedGenerationWithoutRoutedSuccessor(t *testing.T) {
	cases := map[string]struct {
		dynamicProfile, concreteProfile string
		routeGeneration                 int64
		change                          func(*watcher.ACPSessionEventData)
	}{
		"static profile": {routedConcreteProfile, routedConcreteProfile, 0, nil},
		"foreign execution": {routedDynamicProfile, routedConcreteProfile, 2, func(e *watcher.ACPSessionEventData) {
			e.AgentExecutionID = "foreign-execution"
		}},
		"other generation": {routedDynamicProfile, routedConcreteProfile, 2, func(e *watcher.ACPSessionEventData) {
			e.DeliveryHarnessGeneration = 2
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, repo, event := routedSuccessorFixture(t, tc.dynamicProfile, tc.concreteProfile, tc.routeGeneration)
			if tc.change != nil {
				tc.change(&event)
			}
			svc.handleACPSessionCreated(t.Context(), event)
			requireRoutedNative(t, repo, event, "previous-native", 0)
		})
	}
}

func TestDynamicSuccessorKeepsGenerationDuringPendingRestore(t *testing.T) {
	svc, repo, event := routedSuccessorFixture(t, routedDynamicProfile, routedConcreteProfile, 2)
	require.NoError(t, repo.CreateRestoreAttempt(t.Context(), &models.RestoreAttempt{
		SessionID: event.SessionID, IncarnationID: event.DeliveryIncarnationID, ExpectedGeneration: 1,
		Action: "silent_restart_restore", Outcome: "pending",
	}))
	svc.handleACPSessionCreated(t.Context(), event)
	requireRoutedNative(t, repo, event, "previous-native", 0)
}
