package lifecycle

import (
	"context"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestPluginExecutorInspectionProvesAgentStopped(t *testing.T) {
	cases := []struct {
		state, reason string
		want          bool
	}{
		{"suspended", "", true},
		{"suspended", "suspended", true},
		{"suspended", "idle", true},
		{"suspended", "paused", true},
		{"suspended", "hibernated", true},
		{"suspended", "parked", true},
		{"Suspended", " Stopped ", true},
		{"suspended", "parking", false},
		{"suspended", "starting", false},
		{"suspended", "stopping", false},
		{"suspended", "resuming", false},
		{"running", "parked", false},
		{"unknown", "stopped", false},
	}
	for _, tc := range cases {
		inspection := &pluginsdk.InspectExecutorEnvironmentResponse{State: tc.state, Reason: tc.reason}
		if got := pluginExecutorInspectionProvesAgentStopped(inspection); got != tc.want {
			t.Errorf("state=%q reason=%q: got %v, want %v", tc.state, tc.reason, got, tc.want)
		}
	}
}

func TestPluginExecutorRecoverInstancesDetailedClassifiesParkedEnvironment(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		want   RecoveryCandidateOutcome
	}{
		{name: "parked", reason: "parked", want: RecoveryOutcomeAgentStopped},
		{name: "stopped", reason: "stopped", want: RecoveryOutcomeAgentStopped},
		{name: "parking stays guarded", reason: "parking", want: RecoveryOutcomeUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resource := &pluginsdk.ExecutorResourceDescriptor{
				ResourceHandle: "resource-recovery", StateJson: `{"resource":"one"}`, Platform: "linux-amd64", StateVersion: 1,
			}
			operations := &pluginExecutorOperationsFake{
				inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{
					{State: "suspended", Reason: tc.reason, ExpiresAt: "2026-09-27T14:00:00Z"},
				},
			}
			loader := &pluginExecutorRecoveryProfileLoaderFake{profile: models.ExecutorProviderLaunchProfile{
				Provider: testPluginExecutorLaunchProvider(), ProfileID: "profile-plugin-recovery",
			}}
			store := &pluginExecutorInventoryStoreFake{record: pluginExecutorRecoveryRecord(t, "ready", resource)}
			runtime := NewPluginRemoteExecutor(operations, newTestLogger())
			runtime.SetRecoveryDependencies(loader, store)

			instances, outcomes, err := runtime.RecoverInstancesDetailed(context.Background(), []*models.ExecutorRunning{store.record})
			if err != nil {
				t.Fatalf("RecoverInstancesDetailed(): %v", err)
			}
			if len(instances) != 0 {
				t.Fatalf("recovered instances = %#v, want none", instances)
			}
			if got := outcomes[store.record.SessionID]; got != tc.want {
				t.Fatalf("outcome = %q, want %q", got, tc.want)
			}
			if tc.want == RecoveryOutcomeAgentStopped && operations.attachRequest != nil {
				t.Fatalf("parked environment was attached during recovery: %#v", operations.attachRequest)
			}
		})
	}
}

func TestRemoteRecoveryAgentStoppedOutcomeProvesPluginAbsence(t *testing.T) {
	plugin := agentruntime.RuntimePluginRemote
	if !remoteRecoveryOutcomeProvesAbsence(plugin, RecoveryOutcomeAgentStopped) ||
		!remoteRecoveryOutcomeProvesStopped(plugin, RecoveryOutcomeAgentStopped) {
		t.Fatal("parked plugin environment must prove absence and a stopped agent")
	}
	if remoteRecoveryOutcomeProvesAbsence(plugin, RecoveryOutcomeUnknown) ||
		remoteRecoveryOutcomeProvesStopped(plugin, RecoveryOutcomeUnknown) {
		t.Fatal("unknown plugin outcome must stay guarded")
	}
	docker := agentruntime.RuntimeRemoteDocker
	if remoteRecoveryOutcomeProvesAbsence(docker, RecoveryOutcomeAgentStopped) {
		t.Fatal("agent-stopped outcome applies to plugin environments only")
	}

	snapshot := &RemoteRecoverySnapshot{Runtime: string(plugin), SessionState: models.TaskSessionStateFailed}
	if remoteRecoveryAbsenceNeedsStoppedAgentProof(snapshot, RecoveryOutcomeAgentStopped) {
		t.Fatal("a parked plugin environment already proves the agent stopped")
	}
	if !remoteRecoveryAbsenceNeedsStoppedAgentProof(snapshot, RecoveryOutcomeUnknown) {
		t.Fatal("an unknown plugin outcome must still require stopped-agent proof")
	}

	record := &models.ExecutorRunning{SessionID: "s-1", Runtime: plugin}
	waitingEntry := &remoteRecoveryRetry{
		record:   record,
		snapshot: &RemoteRecoverySnapshot{Runtime: string(plugin), SessionState: models.TaskSessionStateWaitingForInput},
	}
	if !remoteRecoveryAbsenceEligible(waitingEntry, RecoveryOutcomeAgentStopped) {
		t.Fatal("waiting plugin session with no pending delivery source must be eligible for parked settlement")
	}
	runningEntry := &remoteRecoveryRetry{
		record:   record,
		snapshot: &RemoteRecoverySnapshot{Runtime: string(plugin), SessionState: models.TaskSessionStateRunning},
	}
	if remoteRecoveryAbsenceEligible(runningEntry, RecoveryOutcomeAgentStopped) {
		t.Fatal("running plugin session must not skip active-turn reconciliation via absence settlement")
	}
	pendingDeliveryEntry := &remoteRecoveryRetry{
		record: record,
		snapshot: &RemoteRecoverySnapshot{
			Runtime:               string(plugin),
			SessionState:          models.TaskSessionStateWaitingForInput,
			RecoverySourcePresent: true,
			RecoveryPhase:         models.AgentDeliveryRecoveryReconnecting,
		},
	}
	if remoteRecoveryAbsenceEligible(pendingDeliveryEntry, RecoveryOutcomeAgentStopped) {
		t.Fatal("plugin session with unresolved durable delivery must not skip replay via absence settlement")
	}
}
