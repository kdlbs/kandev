package lifecycle

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

// racingSecretStore delivers the value of revision r1, then records a
// concurrent update to r2 before anything else reads the secret.
type racingSecretStore struct {
	secrets.SecretStore
	revision string
}

func (s *racingSecretStore) Get(_ context.Context, id string) (*secrets.Secret, error) {
	return &secrets.Secret{ID: id, Scope: secrets.ScopeGlobal}, nil
}

func (s *racingSecretStore) Reveal(context.Context, string) (string, error) {
	s.revision = "r2"
	return "value-of-r1", nil
}

func (s *racingSecretStore) ValueRevisions(_ context.Context, ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	for _, id := range ids {
		result[id] = s.revision
	}
	return result, nil
}

// A secret updated while a launch resolves its values must still read as
// reset-needed: the record keeps the revision read before delivery.
func TestLaunchRecordReadsSecretRevisionsBeforeResolvingValues(t *testing.T) {
	store := &racingSecretStore{revision: "r1"}
	m := newTestManager(t)
	m.secretStore = store
	m.launchEnvironmentStore = &memoryLaunchEnvironmentStore{records: map[string][]byte{}}
	definition := runtimeenv.Definition{Key: "NPM_TOKEN", SecretID: "s1", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1"}
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		EnvironmentDefinitions: []runtimeenv.Definition{definition},
	}

	env, err := m.resolveStrictEnvironment(context.Background(), "execution-1", req, &testAgent{id: "test-agent", enabled: true}, nil)
	if err != nil {
		t.Fatalf("resolveStrictEnvironment(): %v", err)
	}
	if env["NPM_TOKEN"] != "value-of-r1" || req.launchEnvironmentRecord == nil {
		t.Fatalf("env=%v record=%v", env["NPM_TOKEN"], req.launchEnvironmentRecord)
	}

	current := func(runtimeenv.Definition) string { return store.revision }
	changes := runtimeenv.DiffLaunchRecord(*req.launchEnvironmentRecord, []runtimeenv.Definition{definition}, current)
	if len(changes) != 1 || changes[0].Cause != runtimeenv.CauseSecretValue {
		t.Fatalf("changes = %+v, want NPM_TOKEN changed by its secret value", changes)
	}
}

type rotateAfterDeliveryRuntime struct {
	*countingSlotRuntime
	rotated bool
	rotate  func()
	calls   int
}

func (r *rotateAfterDeliveryRuntime) ResolveWorkspaceValueWithRevision(
	ctx context.Context, use secrets.WorkspaceSecretUse, secretID, workspaceID string,
) (string, string, error) {
	r.calls++
	value, revision, err := r.countingSlotRuntime.ResolveWorkspaceValueWithRevision(ctx, use, secretID, workspaceID)
	if err == nil && !use.ValidateOnly && !r.rotated {
		r.rotated = true
		r.rotate()
	}
	return value, revision, err
}

type legacySlotRuntime struct {
	svc *secrets.Service
}

func (r *legacySlotRuntime) ResolveWorkspaceValue(
	ctx context.Context, use secrets.WorkspaceSecretUse, secretID, workspaceID string,
) (string, error) {
	return r.svc.ResolveWorkspaceValue(ctx, use, secretID, workspaceID)
}

func readStoredLaunchRecord(t *testing.T, f *slotTestFixture) runtimeenv.LaunchRecord {
	t.Helper()
	var record runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &record))
	return record
}

func expectedSlotDigests(
	t *testing.T,
	definitions []runtimeenv.Definition,
	record runtimeenv.LaunchRecord,
	slotKey, workspaceID, targetID, revision string,
) (map[string]string, map[string]string) {
	t.Helper()
	slots := runtimeenv.SlotResolutions{
		{Key: "SWITCH_SLOT", SlotID: slotKey}: {
			WorkspaceID: workspaceID, TargetID: targetID, Revision: revision,
		},
	}
	keys, ok := runtimeenv.FingerprintWithSlots(definitions, nil, slots, record.Salt, true)
	require.True(t, ok)
	defs, ok := runtimeenv.FingerprintWithSlots(definitions, nil, slots, record.Salt, false)
	require.True(t, ok)
	return keys, defs
}

func TestLaunchRecordSlotSnapshot(t *testing.T) {
	t.Run("binding changes after preflight and after release", func(t *testing.T) {
		f := newSlotTestFixture(t)
		targetA := f.createShared("target-a", "same-value")
		targetB := f.createShared("target-b", "same-value")
		f.bindSlot(f.profile, "SWITCH_SLOT", "slot-switch", "ws-1", "")
		current := targetA
		calls := 0
		f.manager.workspaceProfileSlotResolver = func(_ context.Context, workspaceID, slotID string) (string, error) {
			require.Equal(t, "ws-1", workspaceID)
			require.Equal(t, "slot-switch", slotID)
			calls++
			if calls == 1 {
				return targetA, nil
			}
			return current, nil
		}
		// Preflight resolves A; delivery observes the repointed B.
		current = targetB
		_, env := f.launch("execution-1")
		require.Equal(t, "same-value", env["SWITCH_SLOT"])
		record := readStoredLaunchRecord(t, f)
		require.Equal(t, runtimeenv.LaunchRecordVersion, record.Version)
		require.Equal(t, "execution-1", record.ExecutionID)
		require.Equal(t, "environment-1", record.EnvironmentID)

		revisions, err := f.store.ValueRevisions(context.Background(), []string{targetB})
		require.NoError(t, err)
		defs := executorProfileEnvironmentDefinitionsFromProfile(f.profile)
		expectedKeys, expectedDefs := expectedSlotDigests(t, defs, record, "slot-switch", "ws-1", targetB, revisions[targetB])
		require.Equal(t, expectedKeys, record.Keys)
		require.Equal(t, expectedDefs, record.Definitions)
		raw := string(f.records.records["session-1"])
		require.NotContains(t, raw, targetA)
		require.NotContains(t, raw, targetB)
		require.NotContains(t, raw, "same-value")
		require.NotContains(t, raw, "ws-1")
		require.NotContains(t, raw, "slot-switch")

		require.NoError(t, f.pendingExpectRecorded(f.contextFor("viewer")))
		current = targetA
		changes, recorded, err := f.pending(f.contextFor("viewer"))
		require.NoError(t, err)
		require.True(t, recorded)
		require.Equal(t, []runtimeenv.KeyChange{{Key: "SWITCH_SLOT", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition}}, changes)
	})

	t.Run("rotation after value read is not certified", func(t *testing.T) {
		f := newSlotTestFixture(t)
		target := f.createShared("target", "value-v1")
		f.bindSlot(f.profile, "SWITCH_SLOT", "slot-switch", "ws-1", target)
		revisions, err := f.store.ValueRevisions(context.Background(), []string{target})
		require.NoError(t, err)
		deliveredRevision := revisions[target]
		rotating := &rotateAfterDeliveryRuntime{
			countingSlotRuntime: f.runtime,
			rotate:              func() { f.rotateShared(target, "value-v2") },
		}
		f.manager.SetSecretRuntimeResolver(rotating)
		_, env := f.launch("execution-1")
		require.Equal(t, "value-v1", env["SWITCH_SLOT"])
		require.Equal(t, 1, rotating.calls)
		record := readStoredLaunchRecord(t, f)
		defs := executorProfileEnvironmentDefinitionsFromProfile(f.profile)
		expectedKeys, expectedDefs := expectedSlotDigests(t, defs, record, "slot-switch", "ws-1", target, deliveredRevision)
		require.Equal(t, expectedKeys, record.Keys)
		require.Equal(t, expectedDefs, record.Definitions)

		changes, recorded, err := f.pending(f.contextFor("viewer"))
		require.NoError(t, err)
		require.True(t, recorded)
		require.Equal(t, []runtimeenv.KeyChange{{Key: "SWITCH_SLOT", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}}, changes)
		uses, err := f.store.SharedSecretUsesForTask(context.Background(), "task-1")
		require.NoError(t, err)
		require.Len(t, uses, 1, "capture must not add a second exposure")
	})

	t.Run("unsupported evidence disables recording without affecting delivery", func(t *testing.T) {
		f := newSlotTestFixture(t)
		target := f.createShared("legacy-target", "legacy-value")
		f.profile.EnvVars = append(f.profile.EnvVars, models.ProfileEnvVar{Key: "SWITCH_SLOT", WorkspaceSecretSlotID: "slot-switch"})
		f.setBinding("ws-1", "slot-switch", target)
		f.manager.SetSecretRuntimeResolver(&legacySlotRuntime{svc: f.service})
		req, env := f.launch("execution-1")
		require.Equal(t, "legacy-value", env["SWITCH_SLOT"])
		require.Nil(t, req.launchEnvironmentRecord)
		_, stored := f.records.records["session-1"]
		require.False(t, stored)
	})
}

func TestLaunchRecordPostReadChangeMatrix(t *testing.T) {
	for _, tc := range []struct {
		name   string
		org    bool
		rebind bool
	}{
		{name: "shared rotation"},
		{name: "shared rebind", rebind: true},
		{name: "org rotation", org: true},
		{name: "org rebind", org: true, rebind: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSlotTestFixture(t)
			create, rotate := f.createShared, f.rotateShared
			if tc.org {
				create, rotate = f.createOrg, f.rotateOrg
			}
			targetA, targetB := create("POST_READ_A", "same"), create("POST_READ_B", "same")
			f.bindSlot(f.profile, "CHECK", "slot", "ws-1", targetA)
			expectedCause := runtimeenv.CauseSecretValue
			rotating := &rotateAfterDeliveryRuntime{
				countingSlotRuntime: f.runtime,
				rotate: func() {
					if tc.rebind {
						f.setBinding("ws-1", "slot", targetB)
						expectedCause = runtimeenv.CauseDefinition
						return
					}
					rotate(targetA, "same")
				},
			}
			f.manager.SetSecretRuntimeResolver(rotating)
			_, env := f.launch("execution-1")
			require.Equal(t, "same", env["CHECK"])
			require.Equal(t, 1, rotating.calls)
			record := readStoredLaunchRecord(t, f)
			require.Equal(t, "launcher", record.LaunchUserID)

			f.recreateManager()
			changes, recorded, err := f.pending(f.contextFor("viewer"))
			require.NoError(t, err)
			require.True(t, recorded)
			require.Equal(t, []runtimeenv.KeyChange{
				{Key: "CHECK", Change: runtimeenv.KeyChanged, Cause: expectedCause},
			}, changes)
			require.Equal(t, 1, rotating.calls, "pending comparison must not redeliver the slot")
		})
	}
}
