package process

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementRecoveryDoesNotForgetClosedAdmission(t *testing.T) {
	for _, phase := range []journal.ProviderReplacementPhase{journal.ProviderReplacementPrepared, journal.ProviderReplacementRetiring} {
		t.Run(string(phase), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "journal.bbolt")
			storage, err := journal.Open(journal.Config{Path: path})
			require.NoError(t, err)
			receipt, err := storage.CreateProviderReplacement(context.Background(), journal.ProviderReplacementReceipt{OperationID: "retained", SessionID: "session", ExecutionID: "execution", HelperID: "previous-helper", SourceProcessGeneration: 1, SourceHarnessGeneration: 1, SourceStreamID: "source-stream", SourceTaskID: "task", RequestHash: strings.Repeat("a", 64), Phase: journal.ProviderReplacementPrepared, ExpiresAt: time.Now().Add(-time.Minute)})
			require.NoError(t, err)
			if phase == journal.ProviderReplacementRetiring {
				receipt.Phase = phase
				_, err = storage.UpdateProviderReplacement(context.Background(), receipt.Version, receipt)
				require.NoError(t, err)
			}
			require.NoError(t, storage.Close())
			cfg := persistentRestartConfig(t.TempDir())
			cfg.InstanceID = "execution"
			cfg.SessionID = "session"
			cfg.TaskID = "task"
			cfg.DeliveryHarnessGeneration = 1
			cfg.DeliveryStreamID = "source-stream"
			cfg.DurableJournalPath = path
			mgr := newRestartManager(t, cfg)
			t.Cleanup(func() { _ = mgr.StopForTeardown(context.Background()) })
			require.Equal(t, phase == journal.ProviderReplacementRetiring, mgr.ProviderMCPProtocolRequired())
			_, err = mgr.BeginProviderOperation("")
			require.Error(t, err, "helper recovery must not reopen an uncertain source or forget a retired scope")
			_, release, err := mgr.BeginOwnedOperation(context.Background())
			require.NoError(t, err)
			release()
		})
	}
}

func TestProviderReplacementRecoveryRequiresFreshAuthenticatedOwner(t *testing.T) {
	for _, scenario := range []string{"fresh", "same-generation", "same-stream", "foreign-session", "foreign-task", "missing-profile"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "journal.bbolt")
			storage, err := journal.Open(journal.Config{Path: path})
			require.NoError(t, err)
			receipt, err := storage.CreateProviderReplacement(context.Background(), journal.ProviderReplacementReceipt{OperationID: "previous", SessionID: "session", ExecutionID: "execution", HelperID: "previous-helper", SourceProcessGeneration: 1, SourceHarnessGeneration: 1, SourceStreamID: "source-stream", SourceTaskID: "task", RequestHash: strings.Repeat("a", 64), Phase: journal.ProviderReplacementPrepared, ExpiresAt: time.Now().Add(time.Minute)})
			require.NoError(t, err)
			receipt.Phase = journal.ProviderReplacementRetiring
			_, err = storage.UpdateProviderReplacement(context.Background(), receipt.Version, receipt)
			require.NoError(t, err)
			require.NoError(t, storage.Close())
			cfg := persistentRestartConfig(root)
			cfg.TaskID = "task"
			cfg.SessionID = "session"
			cfg.InstanceID = "new-execution"
			cfg.DurableJournalPath = path
			cfg.DeliveryHarnessGeneration = 2
			cfg.DeliveryStreamID = "new-owner"
			profile := p.New(p.SurfaceKanbanTask, nil, nil)
			profile.BuiltinPackages = &p.BuiltinManifest{Version: 1, CatalogVersion: 1, WorkspaceID: "workspace", TaskID: "task", Surface: profile.Surface, Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"}}
			cfg.McpProfile = &profile
			switch scenario {
			case "same-generation":
				cfg.DeliveryHarnessGeneration = 1
			case "same-stream":
				cfg.DeliveryStreamID = "source-stream"
			case "foreign-session":
				cfg.SessionID = "other-session"
			case "foreign-task":
				cfg.TaskID = "other-task"
			case "missing-profile":
				cfg.McpProfile = nil
			}
			mgr := newRestartManager(t, cfg)
			t.Cleanup(func() { _ = mgr.StopForTeardown(context.Background()) })
			release, err := mgr.BeginProviderOperation("")
			if scenario == "fresh" {
				require.NoError(t, err)
				release()
			} else {
				require.Error(t, err)
			}
			require.True(t, mgr.ProviderMCPProtocolRequired(), "even a fresh owner must keep older backend readers out")
		})
	}
}

func TestProviderResumeAfterAppliedUpdate(t *testing.T) {
	for _, scenario := range []string{"resume", "uncertain", "same-execution", "foreign-incarnation", "foreign-stream", "foreign-workspace", "active", "foreign-session", "old-generation", "missing-profile", "foreign-task", "stale-scope"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			cfg := persistentRestartConfig(root)
			cfg.TaskID = "task"
			cfg.SessionID = "session"
			cfg.InstanceID = "new-execution"
			cfg.DeliveryIncarnationID = "owner"
			cfg.DeliveryStreamID = "owner:g2"
			cfg.DeliveryHarnessGeneration = 2
			cfg.DurableJournalPath = filepath.Join(root, "journal.bbolt")
			profile := p.New(p.SurfaceKanbanTask, nil, nil)
			profile.BuiltinPackages = &p.BuiltinManifest{Version: 1, CatalogVersion: 1, WorkspaceID: "workspace", TaskID: "task", Surface: profile.Surface, Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"}}
			cfg.McpProfile = &profile
			seedAcceptedProviderReceipt(t, cfg.DurableJournalPath, profile, scenario)
			switch scenario {
			case "same-execution":
				cfg.InstanceID = "old-execution"
			case "foreign-incarnation":
				cfg.DeliveryIncarnationID = "different"
			case "foreign-stream":
				cfg.DeliveryStreamID = "other:g2"
			case "foreign-workspace":
				profile.BuiltinPackages.WorkspaceID = "other"
			case "foreign-session":
				cfg.SessionID = "other"
			case "old-generation":
				cfg.DeliveryHarnessGeneration = 1
			case "missing-profile":
				cfg.McpProfile = nil
			case "foreign-task":
				cfg.TaskID = "other"
			case "stale-scope":
				cfg.ProviderMCP = &config.ProviderMCPConfig{}
			case "resume", "uncertain":
				profile.BuiltinPackages.Packages = append(profile.BuiltinPackages.Packages, p.PackageDiagnostics)
				profile.BuiltinPackages.Origins[p.PackageDiagnostics] = "task"
			}
			mgr := newRestartManager(t, cfg)
			t.Cleanup(func() { _ = mgr.StopForTeardown(context.Background()) })
			require.True(t, mgr.ProviderMCPProtocolRequired())
			release, err := mgr.BeginProviderOperation("")
			if scenario != "resume" && scenario != "uncertain" {
				require.ErrorIs(t, err, ErrProviderReplacementPending)
				return
			}
			require.NoError(t, err)
			release()
			require.Nil(t, cfg.ProviderMCP)
			require.Contains(t, cfg.McpProfile.BuiltinPackages.Packages, p.PackageDiagnostics)
			if scenario == "uncertain" {
				_, err = mgr.DispatchDeliverySubmission(t.Context(), queuedBeforeResume().ID, func(context.Context) error {
					t.Fatal("uncertain submission was sent twice")
					return nil
				})
				require.ErrorIs(t, err, ErrSubmissionUncertain)
				return
			}
			checkResumedSubmission(t, mgr)
		})
	}
}

func seedAcceptedProviderReceipt(t *testing.T, path string, profile p.Context, scenario string) {
	t.Helper()
	ctx := t.Context()
	storage, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	defer func() { require.NoError(t, storage.Close()) }()
	r, err := storage.CreateProviderReplacement(ctx, journal.ProviderReplacementReceipt{
		OperationID: "saved", SessionID: "session", ExecutionID: "old-execution", HelperID: "old-helper", SourceProcessGeneration: 1, SourceHarnessGeneration: 2, SourceStreamID: "owner:g2", SourceIncarnationID: "owner", NativeSessionID: "native", SourceTaskID: "task", RequestHash: strings.Repeat("a", 64), Phase: journal.ProviderReplacementPrepared, ExpiresAt: time.Now().Add(time.Minute)})
	require.NoError(t, err)
	advance := func(phase journal.ProviderReplacementPhase) {
		r.Phase = phase
		r, err = storage.UpdateProviderReplacement(ctx, r.Version, r)
		require.NoError(t, err)
	}
	advance(journal.ProviderReplacementRetiring)
	r.SourceTerminated = true
	advance(journal.ProviderReplacementRetired)
	r.TargetProfile, err = p.MarshalBuiltinBinding(profile)
	require.NoError(t, err)
	digest, err := p.BuiltinBindingDigest(profile)
	require.NoError(t, err)
	r.TargetScope = p.ProviderMCPScope{BindingID: "saved", ExecutionID: r.ExecutionID, HelperID: r.HelperID, ProcessGeneration: 2, HarnessGeneration: 2, ProfileDigest: digest}
	r.TargetStreamID = r.SourceStreamID
	r.TargetCredential = strings.Repeat("c", 64)
	r.ActivationHash = strings.Repeat("b", 64)
	advance(journal.ProviderReplacementStarting)
	r.NativeResumeConfirmed = true
	r.Catalog = map[string][]string{"kandev": {"test"}}
	advance(journal.ProviderReplacementStarted)
	advance(journal.ProviderReplacementAccepted)
	if scenario == "resume" || scenario == "uncertain" {
		_, err = (&SubmissionDelivery{Journal: storage}).Admit(ctx, queuedBeforeResume())
		require.NoError(t, err)
	}
	if scenario == "uncertain" {
		_, err = storage.TransitionSubmission(ctx, queuedBeforeResume().ID, journal.SubmissionDispatching, time.Now())
		require.NoError(t, err)
	}
	if scenario == "active" {
		_, err = storage.CreateProviderReplacement(ctx, journal.ProviderReplacementReceipt{OperationID: "next", SessionID: r.SessionID, ExecutionID: r.ExecutionID, HelperID: r.HelperID, SourceProcessGeneration: 2, SourceHarnessGeneration: 2, SourceStreamID: r.SourceStreamID, SourceTaskID: r.SourceTaskID, RequestHash: strings.Repeat("d", 64), Phase: journal.ProviderReplacementPrepared, ExpiresAt: r.ExpiresAt})
		require.NoError(t, err)
	}
}

func checkResumedSubmission(t *testing.T, mgr *Manager) {
	t.Helper()
	ctx := t.Context()
	store, err := mgr.DeliveryJournal()
	require.NoError(t, err)
	queued := queuedBeforeResume()
	calls := 0
	for range 2 {
		got, err := mgr.DispatchDeliverySubmission(ctx, queued.ID, func(ctx context.Context) error {
			calls++
			_, err := store.Append(ctx, journal.Event{SessionID: queued.SessionID, IncarnationID: queued.IncarnationID,
				HarnessGeneration: queued.HarnessGeneration, StreamID: queued.StreamID, SubmissionID: queued.ID,
				Type: "complete", Terminal: true, Payload: []byte("done")})
			return err
		})
		require.NoError(t, err)
		require.Equal(t, journal.SubmissionCompleted, got.State)
	}
	require.Equal(t, 1, calls)
}

func queuedBeforeResume() journal.Submission {
	return journal.Submission{ID: "queued", SessionID: "session", IncarnationID: "owner", StreamID: "owner:g2", HarnessGeneration: 2, Hash: "hash", Payload: []byte("queued message")}
}
