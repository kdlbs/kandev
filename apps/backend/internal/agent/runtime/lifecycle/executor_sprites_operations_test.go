package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func TestRemoteContinuitySpritesReclaimsOnlyStoppedJournalOwner(t *testing.T) {
	for _, tc := range []struct {
		name, owner, status, instanceStatus string
		absent, blocked                     bool
		allowReclaim                        bool
		wantAttempt                         bool
	}{
		{name: "retry after listener closed", owner: "session", instanceStatus: "stopping", allowReclaim: true, wantAttempt: true},
		{name: "matching stopped owner", owner: "session", status: "stopped", allowReclaim: true, wantAttempt: true},
		{name: "matching running idle owner", owner: "session", status: "running", allowReclaim: true, wantAttempt: true},
		{name: "different owner", owner: "sibling", status: "stopped", blocked: true},
		{name: "running active owner", owner: "session", status: "running", blocked: true, wantAttempt: true},
		{name: "unknown status", owner: "session", blocked: true},
		{name: "confirmed absent", absent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reclaimed atomic.Bool
			var reclaimAttempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/instances/previous":
					if tc.absent {
						w.WriteHeader(http.StatusNotFound)
						_ = json.NewEncoder(w).Encode(map[string]string{"error": "instance not found"})
						return
					}
					_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
						ID: "previous", Status: tc.instanceStatus, SessionID: tc.owner, TaskID: "task", Port: 41001,
					})
				case "POST /api/v1/instances/previous/reclaim-owner":
					reclaimAttempts.Add(1)
					var owner struct {
						SessionID string `json:"session_id"`
						TaskID    string `json:"task_id"`
					}
					require.NoError(t, json.NewDecoder(r.Body).Decode(&owner))
					require.Equal(t, "session", owner.SessionID)
					require.Equal(t, "task", owner.TaskID)
					if !tc.allowReclaim {
						w.WriteHeader(http.StatusConflict)
						_ = json.NewEncoder(w).Encode(map[string]string{"error": "instance has workspace work"})
						return
					}
					reclaimed.Store(true)
					w.WriteHeader(http.StatusNoContent)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			address := server.Listener.Addr().(*net.TCPAddr)
			control := agentctl.NewControlClient(address.IP.String(), address.Port, newTestLogger())
			defer control.Close()
			ctx := WithResumeAttemptID(t.Context(), "resume-attempt")
			err := reclaimStoppedSpriteJournalOwner(ctx, control, &ExecutorCreateRequest{
				TaskID: "task", SessionID: "session", PreviousExecutionID: "previous",
			}, func(_ context.Context, port int) (string, error) {
				require.NotEqual(t, "stopping", tc.instanceStatus, "listener already closed")
				require.Equal(t, 41001, port)
				return tc.status, nil
			})
			if tc.blocked {
				require.ErrorIs(t, err, errReconnectOwnerBlocked)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, !tc.blocked && !tc.absent, reclaimed.Load())
			require.EqualValues(t, tc.wantAttempt, reclaimAttempts.Load() == 1,
				"owner-scoped reclaim must be attempted only for a verified stopped or running candidate")
		})
	}
}

func TestSpriteJournalOwnerReclaimRequiresResumeAttempt(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "unexpected control request", http.StatusInternalServerError)
	}))
	defer server.Close()
	address := server.Listener.Addr().(*net.TCPAddr)
	control := agentctl.NewControlClient(address.IP.String(), address.Port, newTestLogger())
	defer control.Close()

	req := &ExecutorCreateRequest{TaskID: "task", SessionID: "session", PreviousExecutionID: "previous"}
	readStatus := func(context.Context, int) (string, error) {
		t.Fatal("status must not be read outside an active Resume attempt")
		return "", nil
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{name: "missing attempt", ctx: t.Context()},
		{name: "canceled attempt", ctx: canceledResumeAttempt(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := reclaimStoppedSpriteJournalOwner(tc.ctx, control, req, readStatus)
			require.ErrorIs(t, err, errReconnectOwnerBlocked)
		})
	}
	require.Zero(t, requests.Load(), "unauthorized recovery must not reach agentctl")
}

func canceledResumeAttempt(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(WithResumeAttemptID(t.Context(), "resume-attempt"))
	cancel()
	return ctx
}

func TestCleanSpriteSkillFilePathRejectsTraversal(t *testing.T) {
	for _, input := range []string{"..", "../x", "a/../..", "a/.."} {
		t.Run(input, func(t *testing.T) {
			if got, ok := cleanSpriteSkillFilePath(input); ok {
				t.Fatalf("cleanSpriteSkillFilePath(%q) = %q, true; want reject", input, got)
			}
		})
	}
}

func TestSpriteControllerProbeScriptCompiles(t *testing.T) {
	command := exec.CommandContext(t.Context(), "python3", "-c", "import sys; compile(sys.stdin.read(), '<sprite-controller-probe>', 'exec')")
	command.Stdin = strings.NewReader(spriteControllerProbeScript(spritesAgentctlPort))
	output, err := command.CombinedOutput()
	require.NoError(t, err, "controller probe syntax: %s", output)
}

type localSpriteJournalRunner struct{}

func (localSpriteJournalRunner) RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

type failingSpriteJournalRunner struct {
	err error
}

func (r failingSpriteJournalRunner) RunCommandOutput(context.Context, string, ...string) ([]byte, error) {
	return nil, r.err
}

func writeSpriteDirtyFixture(t *testing.T) (string, map[string]string) {
	t.Helper()
	workspace := t.TempDir()
	tracked := filepath.Join(workspace, "tracked.txt")
	untracked := filepath.Join(workspace, "new-file.txt")
	require.NoError(t, os.WriteFile(tracked, []byte("baseline\n"), 0o644))
	require.NoError(t, os.WriteFile(tracked, []byte("modified tracked content\n"), 0o644))
	require.NoError(t, os.WriteFile(untracked, []byte("untracked work\n"), 0o644))
	return workspace, spriteFileHashes(t, workspace)
}

func spriteFileHashes(t *testing.T, workspace string) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	for _, name := range []string{"tracked.txt", "new-file.txt"} {
		content, err := os.ReadFile(filepath.Join(workspace, name))
		require.NoError(t, err)
		sum := sha256.Sum256(content)
		hashes[name] = hex.EncodeToString(sum[:])
	}
	return hashes
}

func spriteJournalRequest(home, owner string, reconnect bool) *ExecutorCreateRequest {
	metadata := map[string]interface{}{
		MetadataKeyRemoteAuthHome: home,
		MetadataKeySpriteName:     "kandev-sprite-journal",
	}
	req := &ExecutorCreateRequest{
		InstanceID:            "execution-" + owner,
		TaskID:                "task-" + owner,
		SessionID:             "session-" + owner,
		TaskEnvironmentID:     "environment-" + owner,
		DurableJournalOwnerID: owner,
		Metadata:              metadata,
	}
	if reconnect {
		req.PreviousExecutionID = "previous-" + owner
	}
	return req
}

func TestRemoteContinuitySprites(t *testing.T) {
	t.Run("controller-loss", func(t *testing.T) {
		workspace, before := writeSpriteDirtyFixture(t)
		request := spriteJournalRequest(t.TempDir(), "session-resume", false)
		request.PreviousExecutionID = "execution-before"
		request.Metadata[MetadataKeySpriteName] = "kandev-retained"
		journalPath, err := resolveSpriteDeliveryJournal(t.Context(), request, localSpriteJournalRunner{}, false)
		require.NoError(t, err)
		stream := continuityReplayStream("session-resume", "incarnation-resume", "stream-resume", "native-resume", 1, 1, false)
		retainedJournal, err := journal.Open(journal.Config{Path: journalPath})
		require.NoError(t, err)
		t.Cleanup(func() { _ = retainedJournal.Close() })
		_, err = retainedJournal.AppendBatch(t.Context(), continuityReplayEvents(t, stream, 1, false))
		require.NoError(t, err)
		require.NoError(t, retainedJournal.Close())
		journalBefore, err := os.ReadFile(journalPath)
		require.NoError(t, err)
		startCommand, managed := managedSpritesControllerStart(request, spritesAgentctlPort)
		require.True(t, managed, "the default retained Sprite setup must identify Kandev's managed controller launch")
		require.NotEmpty(t, startCommand)
		require.Contains(t, startCommand, "--port 8765")
		require.Contains(t, startCommand, "--workdir '/workspace'")
		require.Contains(t, startCommand, ">> /tmp/agentctl.log", "controller recovery must preserve prior logs")
		require.NotContains(t, startCommand, " > /tmp/agentctl.log", "controller recovery must not truncate prior logs")

		var starts, healthChecks atomic.Int32
		state := spriteControllerProbeAbsent
		err = recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-retained", startCommand,
			func(context.Context) (spriteControllerProbeResult, error) {
				if starts.Load() > 0 {
					return spriteControllerProbeHealthy, nil
				}
				return state, nil
			},
			func(context.Context) error {
				starts.Add(1)
				state = spriteControllerProbeHealthy
				return nil
			},
			func(context.Context) error {
				healthChecks.Add(1)
				return nil
			})
		require.NoError(t, err)
		require.EqualValues(t, 1, starts.Load(), "explicit Resume starts the missing controller once")
		require.EqualValues(t, 1, healthChecks.Load(), "controller startup continues through normal health verification")
		require.Equal(t, before, spriteFileHashes(t, workspace), "controller repair must preserve tracked and untracked workspace files")
		journalAfter, err := os.ReadFile(journalPath)
		require.NoError(t, err)
		require.Equal(t, journalBefore, journalAfter, "controller repair must preserve the retained conversation journal")
	})

	t.Run("siblings", func(t *testing.T) {
		journalHome := t.TempDir()
		firstOwner := spriteJournalRequest(journalHome, "session-first", false)
		siblingOwner := spriteJournalRequest(journalHome, "session-sibling", false)
		firstJournal, err := resolveSpriteDeliveryJournal(t.Context(), firstOwner, localSpriteJournalRunner{}, false)
		require.NoError(t, err)
		siblingJournal, err := resolveSpriteDeliveryJournal(t.Context(), siblingOwner, localSpriteJournalRunner{}, false)
		require.NoError(t, err)
		require.NotEqual(t, firstJournal, siblingJournal, "sharing a controller must not merge session journals")
		firstOwnerMarker, err := os.ReadFile(filepath.Join(filepath.Dir(firstJournal), ".owner"))
		require.NoError(t, err)
		siblingOwnerMarker, err := os.ReadFile(filepath.Join(filepath.Dir(siblingJournal), ".owner"))
		require.NoError(t, err)
		require.Equal(t, "session-first\n", string(firstOwnerMarker))
		require.Equal(t, "session-sibling\n", string(siblingOwnerMarker))

		locks := newSpriteControllerLocks()
		var probes, starts atomic.Int32
		startEntered := make(chan struct{})
		releaseStart := make(chan struct{})
		firstDone := make(chan error, 1)
		secondDone := make(chan error, 1)
		probe := func(context.Context) (spriteControllerProbeResult, error) {
			if probes.Add(1) == 1 {
				return spriteControllerProbeAbsent, nil
			}
			return spriteControllerProbeHealthy, nil
		}
		start := func(context.Context) error {
			starts.Add(1)
			close(startEntered)
			<-releaseStart
			return nil
		}
		wait := func(context.Context) error { return nil }

		go func() {
			firstDone <- recoverSpriteControllerForResume(t.Context(), locks, "kandev-shared", "managed start", probe, start, wait)
		}()
		<-startEntered
		secondEntered := make(chan struct{})
		go func() {
			close(secondEntered)
			secondDone <- recoverSpriteControllerForResume(t.Context(), locks, "kandev-shared", "managed start", probe, start, wait)
		}()
		<-secondEntered
		require.EqualValues(t, 1, probes.Load(), "the sibling must recheck only after the first start reaches health")
		close(releaseStart)
		require.NoError(t, <-firstDone)
		require.NoError(t, <-secondDone)
		require.EqualValues(t, 1, starts.Load(), "two session owners share one repaired controller")
		require.EqualValues(t, 2, probes.Load(), "the second session verifies the resulting healthy controller")
	})

	t.Run("uncertain", func(t *testing.T) {
		for _, result := range []spriteControllerProbeResult{
			spriteControllerProbeOccupied,
			spriteControllerProbeRunning,
			spriteControllerProbeUnknown,
			spriteControllerProbeUnmanaged,
			spriteControllerProbeWorkspaceMissing,
		} {
			t.Run(string(result), func(t *testing.T) {
				var starts atomic.Int32
				err := recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-uncertain", "managed start",
					func(context.Context) (spriteControllerProbeResult, error) { return result, nil },
					func(context.Context) error { starts.Add(1); return nil },
					func(context.Context) error { return nil })
				require.Error(t, err, "ambiguous or occupied controller state must stay blocked")
				require.Zero(t, starts.Load(), "uncertain evidence never starts another controller")
			})
		}

		request := &ExecutorCreateRequest{Metadata: map[string]interface{}{
			MetadataKeySetupScript: "custom controller setup",
		}}
		startCommand, managed := managedSpritesControllerStart(request, spritesAgentctlPort)
		require.False(t, managed, "custom controller launches are not recoverable by inference")
		require.Empty(t, startCommand)
		var starts atomic.Int32
		err := recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-custom", startCommand,
			func(context.Context) (spriteControllerProbeResult, error) { return spriteControllerProbeAbsent, nil },
			func(context.Context) error { starts.Add(1); return nil },
			func(context.Context) error { return nil })
		require.Error(t, err, "absence without a verified managed launch must stay blocked")
		require.Zero(t, starts.Load())
	})

	t.Run("explicit recovery intent", func(t *testing.T) {
		req := &ExecutorCreateRequest{PreviousExecutionID: "execution-before"}
		require.True(t, spritesShouldRecoverController(req, true))
		require.False(t, spritesShouldRecoverController(&ExecutorCreateRequest{}, true), "passive Sprite inventory has no explicit resume intent")
		require.False(t, spritesShouldRecoverController(req, false), "fresh setup must not enter retained recovery")
	})

	t.Run("probe failure and cancellation stay blocked", func(t *testing.T) {
		var starts atomic.Int32
		err := recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-timeout", "managed start",
			func(context.Context) (spriteControllerProbeResult, error) {
				return spriteControllerProbeUnknown, context.DeadlineExceeded
			},
			func(context.Context) error { starts.Add(1); return nil },
			func(context.Context) error { return nil })
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Zero(t, starts.Load(), "a probe timeout cannot be inferred as absence")

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		probeCalled := atomic.Bool{}
		err = recoverSpriteControllerForResume(ctx, newSpriteControllerLocks(), "kandev-canceled", "managed start",
			func(context.Context) (spriteControllerProbeResult, error) {
				probeCalled.Store(true)
				return spriteControllerProbeAbsent, nil
			},
			func(context.Context) error { starts.Add(1); return nil },
			func(context.Context) error { return nil })
		require.ErrorIs(t, err, context.Canceled)
		require.False(t, probeCalled.Load(), "a canceled recovery does not inspect or launch")
		require.Zero(t, starts.Load())
	})

	t.Run("lost start acknowledgement is not retried blindly", func(t *testing.T) {
		var starts atomic.Int32
		state := spriteControllerProbeAbsent
		probe := func(context.Context) (spriteControllerProbeResult, error) { return state, nil }
		firstErr := recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-start-ack", "managed start", probe,
			func(context.Context) error {
				starts.Add(1)
				state = spriteControllerProbeRunning
				return context.DeadlineExceeded
			},
			func(context.Context) error { return nil })
		require.ErrorIs(t, firstErr, context.DeadlineExceeded)

		secondErr := recoverSpriteControllerForResume(t.Context(), newSpriteControllerLocks(), "kandev-start-ack", "managed start", probe,
			func(context.Context) error { starts.Add(1); return nil },
			func(context.Context) error { return nil })
		require.ErrorContains(t, secondErr, "still running")
		require.EqualValues(t, 1, starts.Load(), "a later attempt must reprobe before another start")
	})

	t.Run("retained Sprite identity mismatch stays blocked", func(t *testing.T) {
		exec := &SpritesExecutor{agentctlPort: spritesAgentctlPort}
		retained := sprites.New("fixture-token").Sprite("different-sprite")
		req := &ExecutorCreateRequest{Metadata: map[string]interface{}{MetadataKeySpriteName: "kandev-retained"}}
		err := exec.recoverSpriteController(t.Context(), "fixture-token", retained, spriteBackendV1, req)
		require.ErrorContains(t, err, "identity could not be verified")
	})

	t.Run("new sibling on existing Sprite receives its own journal", func(t *testing.T) {
		ctx := context.Background()
		home := t.TempDir()
		first := spriteJournalRequest(home, "first", false)
		sibling := spriteJournalRequest(home, "sibling", false)
		firstPath, err := resolveSpriteDeliveryJournal(ctx, first, localSpriteJournalRunner{}, false)
		require.NoError(t, err)
		siblingPath, err := resolveSpriteDeliveryJournal(ctx, sibling, localSpriteJournalRunner{}, true)
		require.NoError(t, err)
		require.NotEmpty(t, siblingPath)
		require.NotEqual(t, firstPath, siblingPath)
		require.True(t, journal.FreshOwnerPrepared(siblingPath))
		require.Equal(t, DeliveryRetentionJournaled, getMetadataString(sibling.Metadata, MetadataKeyDeliveryRetention))
	})

	t.Run("sprites-recovery", func(t *testing.T) {
		home := t.TempDir()
		workspace, before := writeSpriteDirtyFixture(t)
		req := spriteJournalRequest(home, "session-fresh-journal", false)
		ctx := context.Background()
		journalPath, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
		require.NoError(t, err)
		expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-fresh-journal", "delivery.bbolt")
		require.Equal(t, expected, journalPath)
		require.Equal(t, expected, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		require.Equal(t, "session-fresh-journal", getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
		require.Equal(t, DeliveryRetentionJournaled, getMetadataString(req.Metadata, MetadataKeyDeliveryRetention))
		agentctlPath, err := spritesAgentctlJournalPath(req)
		require.NoError(t, err)
		require.Equal(t, expected, agentctlPath)
		ownerMarker, err := os.ReadFile(filepath.Join(filepath.Dir(expected), ".owner"))
		require.NoError(t, err)
		require.Equal(t, "session-fresh-journal\n", string(ownerMarker))
		require.Equal(t, before, spriteFileHashes(t, workspace), "journal preparation must not touch workspace files")

		stream := journal.Stream{
			SessionID: req.SessionID, IncarnationID: "incarnation-sprites", HarnessGeneration: 2,
			StreamID: "incarnation-sprites:g2", HighWater: 3, FirstRetained: 1,
		}
		events := continuityReplayEvents(t, stream, 3, false)
		j, err := journal.Open(journal.Config{Path: journalPath})
		require.NoError(t, err)
		_, err = j.AppendBatch(ctx, events)
		require.NoError(t, err)
		require.NoError(t, j.Close())
		journalBytes, err := os.ReadFile(journalPath)
		require.NoError(t, err)
		journalHash := sha256.Sum256(journalBytes)

		// Replace the helper: the existing retained journal is verified and reopened in place.
		reconnected, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
		require.NoError(t, err)
		require.Equal(t, journalPath, reconnected)
		require.Equal(t, expected, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		reconnectedBytes, err := os.ReadFile(journalPath)
		require.NoError(t, err)
		require.Equal(t, journalHash, sha256.Sum256(reconnectedBytes),
			"helper replacement must reopen existing storage rather than initialize over it")
		reopened, err := journal.Open(journal.Config{Path: journalPath})
		require.NoError(t, err)
		replayed, _, err := reopened.Replay(ctx, stream.StreamID, 0, 10)
		require.NoError(t, err)
		require.Len(t, replayed, 3)
		for index, event := range replayed {
			require.EqualValues(t, index+1, event.Sequence)
		}
		require.NoError(t, reopened.Close())
		require.Equal(t, before, spriteFileHashes(t, workspace), "dirty tracked and untracked files must stay intact")

		// A legacy owner with no durable binding stays limited and is never initialized.
		legacyHome := t.TempDir()
		legacyWorkspace, legacyBefore := writeSpriteDirtyFixture(t)
		legacy := spriteJournalRequest(legacyHome, "session-legacy-sprites", true)
		legacyPath, err := resolveSpriteDeliveryJournal(ctx, legacy, localSpriteJournalRunner{}, true)
		require.NoError(t, err)
		require.Empty(t, legacyPath)
		require.Equal(t, DeliveryRetentionLimited, getMetadataString(legacy.Metadata, MetadataKeyDeliveryRetention))
		require.Empty(t, getMetadataString(legacy.Metadata, MetadataKeyDurableJournalPath))
		require.False(t, recordRequiresDurableDelivery(legacy.Metadata))
		legacyAgentctlPath, err := spritesAgentctlJournalPath(legacy)
		require.NoError(t, err)
		require.Empty(t, legacyAgentctlPath)
		_, statErr := os.Stat(filepath.Join(legacyHome, ".kandev"))
		require.ErrorIs(t, statErr, os.ErrNotExist, "legacy sessions must not initialize a journal directory")
		require.Equal(t, legacyBefore, spriteFileHashes(t, legacyWorkspace))
	})

	t.Run("sprites-failure", func(t *testing.T) {
		ctx := context.Background()
		t.Run("unwritable-write-probe", func(t *testing.T) {
			home := t.TempDir()
			ownerDir := filepath.Join(home, ".kandev", "agentctl-journals", "session-unwritable")
			require.NoError(t, os.MkdirAll(filepath.Join(ownerDir, ".write-probe"), 0o700))
			req := spriteJournalRequest(home, "session-unwritable", false)
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			require.Empty(t, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		})
		t.Run("full-storage", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-full", false)
			_, err := resolveSpriteDeliveryJournal(ctx, req, failingSpriteJournalRunner{err: errors.New("no space left on device")}, false)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			require.Empty(t, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		})
		t.Run("missing-expected-state", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-missing", true)
			expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-missing", "delivery.bbolt")
			req.Metadata[MetadataKeyDurableJournalPath] = expected
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-missing"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			require.Equal(t, expected, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath),
				"failed recovery must preserve the original binding")
			_, statErr := os.Stat(expected)
			require.ErrorIs(t, statErr, os.ErrNotExist, "missing expected state must never be created over")
			agentctlPath, pathErr := spritesAgentctlJournalPath(req)
			require.NoError(t, pathErr)
			require.Equal(t, expected, agentctlPath)
		})
		t.Run("journaled-without-path", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-no-path", true)
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			_, pathErr := spritesAgentctlJournalPath(req)
			require.ErrorIs(t, pathErr, errSpritesJournalUnavailable,
				"unsafe dispatch must stay blocked without a recorded journal path")
		})
		t.Run("symlink-path", func(t *testing.T) {
			home := t.TempDir()
			ownerDir := filepath.Join(home, ".kandev", "agentctl-journals", "session-symlink")
			require.NoError(t, os.MkdirAll(filepath.Dir(ownerDir), 0o700))
			target := t.TempDir()
			require.NoError(t, os.Symlink(target, ownerDir))
			req := spriteJournalRequest(home, "session-symlink", false)
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			entries, readDirErr := os.ReadDir(target)
			require.NoError(t, readDirErr)
			require.Empty(t, entries, "symlink target must not receive journal state")
		})
		t.Run("foreign-owner", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-owner", true)
			expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-owner", "delivery.bbolt")
			require.NoError(t, os.MkdirAll(filepath.Dir(expected), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".owner"), []byte("foreign-owner\n"), 0o600))
			require.NoError(t, os.WriteFile(expected, []byte("retained"), 0o600))
			req.Metadata[MetadataKeyDurableJournalPath] = expected
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-owner"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			require.Equal(t, expected, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		})
		t.Run("never-initialize-over-existing-owner", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-existing", false)
			expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-existing", "delivery.bbolt")
			require.NoError(t, os.MkdirAll(filepath.Dir(expected), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".owner"), []byte("session-existing\n"), 0o600))
			require.NoError(t, os.WriteFile(expected, []byte("existing journal"), 0o600))
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			content, readErr := os.ReadFile(expected)
			require.NoError(t, readErr)
			require.Equal(t, []byte("existing journal"), content)
			require.Empty(t, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
		})
		t.Run("truncated-retained-journal", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-truncated", false)
			journalPath, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.NoError(t, err)
			store, err := journal.Open(journal.Config{Path: journalPath})
			require.NoError(t, err)
			_, err = store.Append(ctx, journal.Event{
				SessionID: "session-truncated", IncarnationID: "incarnation", HarnessGeneration: 1,
				StreamID: "incarnation:g1", Type: "message", Payload: []byte("retained"),
			})
			require.NoError(t, err)
			require.NoError(t, store.Close())
			require.NoError(t, os.Truncate(journalPath, 0))
			req.Metadata[MetadataKeyDurableJournalPath] = journalPath
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-truncated"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			req.PreviousExecutionID = "previous-session-truncated"

			_, err = resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			require.Equal(t, journalPath, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath),
				"failed reconnect must preserve the recorded binding")
			info, statErr := os.Stat(journalPath)
			require.NoError(t, statErr)
			require.Zero(t, info.Size(), "reconnect must not initialize over a truncated retained journal")
			opened, openErr := journal.Open(journal.Config{Path: journalPath})
			require.ErrorIs(t, openErr, journal.ErrJournalCorrupt)
			require.Nil(t, opened)
			info, statErr = os.Stat(journalPath)
			require.NoError(t, statErr)
			require.Zero(t, info.Size(), "journal open must not replace a truncated retained journal")
		})
		t.Run("retained-journal-removed-after-preflight", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-disappeared", false)
			journalPath, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.NoError(t, err)
			store, err := journal.Open(journal.Config{Path: journalPath})
			require.NoError(t, err)
			_, err = store.Append(ctx, journal.Event{
				SessionID: "session-disappeared", IncarnationID: "incarnation", HarnessGeneration: 1,
				StreamID: "incarnation:g1", Type: "message", Payload: []byte("retained"),
			})
			require.NoError(t, err)
			require.NoError(t, store.Close())
			req.Metadata[MetadataKeyDurableJournalPath] = journalPath
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-disappeared"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			req.PreviousExecutionID = "previous-session-disappeared"
			_, err = resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.NoError(t, err)
			require.NoError(t, os.Remove(journalPath))

			opened, openErr := journal.Open(journal.Config{Path: journalPath})
			require.ErrorIs(t, openErr, journal.ErrJournalCorrupt)
			require.Nil(t, opened)
			_, statErr := os.Stat(journalPath)
			require.ErrorIs(t, statErr, os.ErrNotExist, "disappeared retained journal must not be reinitialized")
		})
		t.Run("retained-journal-directory-removed-after-preflight", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-directory-gone", false)
			journalPath, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, false)
			require.NoError(t, err)
			store, err := journal.Open(journal.Config{Path: journalPath})
			require.NoError(t, err)
			_, err = store.Append(ctx, journal.Event{
				SessionID: "session-directory-gone", IncarnationID: "incarnation", HarnessGeneration: 1,
				StreamID: "incarnation:g1", Type: "message", Payload: []byte("retained"),
			})
			require.NoError(t, err)
			require.NoError(t, store.Close())
			req.Metadata[MetadataKeyDurableJournalPath] = journalPath
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-directory-gone"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			req.PreviousExecutionID = "previous-session-directory-gone"
			_, err = resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.NoError(t, err)
			require.NoError(t, os.RemoveAll(filepath.Dir(journalPath)))

			opened, openErr := journal.Open(journal.Config{Path: journalPath})
			require.ErrorIs(t, openErr, journal.ErrJournalCorrupt)
			require.Nil(t, opened)
			_, statErr := os.Stat(journalPath)
			require.ErrorIs(t, statErr, os.ErrNotExist, "disappeared retained directory must not be reinitialized")
		})
		t.Run("corrupt-retained-journal", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-corrupt", true)
			expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-corrupt", "delivery.bbolt")
			require.NoError(t, os.MkdirAll(filepath.Dir(expected), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".owner"), []byte("session-corrupt\n"), 0o600))
			require.NoError(t, os.WriteFile(expected, []byte("not a bbolt database"), 0o600))
			req.Metadata[MetadataKeyDurableJournalPath] = expected
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-corrupt"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled

			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
			content, readErr := os.ReadFile(expected)
			require.NoError(t, readErr)
			require.Equal(t, []byte("not a bbolt database"), content)
		})
		t.Run("lost-tombstone", func(t *testing.T) {
			home := t.TempDir()
			req := spriteJournalRequest(home, "session-lost", true)
			expected := filepath.Join(home, ".kandev", "agentctl-journals", "session-lost", "delivery.bbolt")
			require.NoError(t, os.MkdirAll(filepath.Dir(expected), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".owner"), []byte("session-lost\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".lost"), []byte("lost\n"), 0o600))
			require.NoError(t, os.WriteFile(expected, []byte("retained"), 0o600))
			req.Metadata[MetadataKeyDurableJournalPath] = expected
			req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-lost"
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			_, err := resolveSpriteDeliveryJournal(ctx, req, localSpriteJournalRunner{}, true)
			require.ErrorIs(t, err, errSpritesJournalUnavailable)
		})
		t.Run("timeout-is-unknown-and-destruction-is-confirmed-without-provisioning", func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.mu.Lock()
			api.getStatus = http.StatusInternalServerError
			api.mu.Unlock()
			exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-token": "api-token"}})
			exec.setSpritesClientFactory(func(token string) *sprites.Client {
				return sprites.New(token, sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
			})
			record := &models.ExecutorRunning{
				ID: "session-provider", SessionID: "session-provider", TaskID: "task-provider",
				AgentExecutionID: "execution-provider", Runtime: agentruntime.RuntimeSprites,
				Metadata: map[string]interface{}{
					MetadataKeySpriteName:             "kandev-provider",
					MetadataKeyDurableJournalPath:     "/tmp/retained/delivery.bbolt",
					MetadataKeyDeliveryRetention:      DeliveryRetentionJournaled,
					"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
				},
			}
			instances, outcomes, err := exec.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
			require.NoError(t, err)
			require.Empty(t, instances)
			require.Equal(t, RecoveryOutcomeUnknown, outcomes["session-provider"],
				"provider timeout must remain retryable unknown")
			api.mu.Lock()
			api.getStatus = http.StatusNotFound
			api.mu.Unlock()
			instances, outcomes, err = exec.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
			require.NoError(t, err)
			require.Empty(t, instances)
			require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes["session-provider"],
				"only confirmed absence proves the retained Sprite is gone")
			api.mu.Lock()
			created := append([]string(nil), api.created...)
			api.mu.Unlock()
			require.Empty(t, created, "recovery must never provision a replacement Sprite")
		})
	})
}

func TestSpritesRetainedMissingSpriteRequiresExplicitFreshStart(t *testing.T) {
	req := spriteJournalRequest(t.TempDir(), "session-retained", true)
	req.Metadata[MetadataKeyDurableJournalPath] = "/tmp/retained/delivery.bbolt"
	req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
	require.False(t, spritesMayAutoProvisionFreshOnMissing(req))
	legacy := spriteJournalRequest(t.TempDir(), "session-legacy", true)
	legacy.TaskEnvironmentID = ""
	require.True(t, spritesMayAutoProvisionFreshOnMissing(legacy),
		"unbound legacy sessions keep existing reconnect behavior")
	taskEnv := spriteJournalRequest(t.TempDir(), "session-task-env", true)
	taskEnv.TaskEnvironmentID = "environment-retained"
	require.False(t, spritesMayAutoProvisionFreshOnMissing(taskEnv),
		"a retained task environment must not be silently replaced")
}

func spriteEnvironmentValues(entries []string) map[string]string {
	values := make(map[string]string, len(entries))
	for _, entry := range entries {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

func requireGoBuildProfileValues(t *testing.T, got, want map[string]string) {
	t.Helper()
	for key, value := range want {
		require.Equal(t, value, got[key], "%s must reach the launched process", key)
	}
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-002.1
func TestSpritesBuildEnvironment(t *testing.T) {
	goProfile := map[string]string{
		"GOMEMLIMIT": "4GiB",
		"GOMAXPROCS": "2",
		"GOGC":       "50",
	}
	profileEnv := cloneStringMap(goProfile)
	profileEnv["GITHUB_TOKEN"] = "setup-token"
	profileEnv["GH_TOKEN"] = "setup-token-alias"
	profileEnv[envKeyGitHubCredentialLease] = "setup-lease"
	executor := &SpritesExecutor{}
	request := &ExecutorCreateRequest{Env: profileEnv, Metadata: map[string]interface{}{}}

	setupEnv := executor.buildSpriteEnv(request.Env, request.AgentctlStartupConfig)
	requireGoBuildProfileValues(t, spriteEnvironmentValues(setupEnv), goProfile)
	command := exec.CommandContext(t.Context(), "/bin/sh", "-c", `printf '%s\n' "$GOMEMLIMIT" "$GOMAXPROCS" "$GOGC"`)
	command.Env = setupEnv
	output, err := command.CombinedOutput()
	require.NoError(t, err, "setup child process must start")
	require.Equal(t, "4GiB\n2\n50\n", string(output), "a setup child process inherits the selected Go profile")

	agentRequest := agentctlInstanceRequest(request, spritesWorkspacePath)
	requireGoBuildProfileValues(t, agentRequest.Env, goProfile)
	controllerEnv := func(req *ExecutorCreateRequest) map[string]string {
		t.Helper()
		env, err := executor.spriteControllerLaunchEnv(req)
		require.NoError(t, err)
		return spriteEnvironmentValues(env)
	}
	requireGoBuildProfileValues(t, controllerEnv(request), goProfile)

	overrides := map[string]string{"GOMEMLIMIT": "7GiB", "GOMAXPROCS": "4", "GOGC": "80"}
	overrideRequest := &ExecutorCreateRequest{Env: cloneStringMap(overrides), Metadata: map[string]interface{}{}}
	requireGoBuildProfileValues(t, spriteEnvironmentValues(executor.buildSpriteEnv(overrideRequest.Env)), overrides)
	requireGoBuildProfileValues(t, agentctlInstanceRequest(overrideRequest, spritesWorkspacePath).Env, overrides)
	requireGoBuildProfileValues(t, controllerEnv(overrideRequest), overrides)

	sibling := &ExecutorCreateRequest{Env: map[string]string{"SIBLING_MARKER": "independent"}, Metadata: map[string]interface{}{}}
	for _, env := range []map[string]string{
		spriteEnvironmentValues(executor.buildSpriteEnv(sibling.Env)),
		agentctlInstanceRequest(sibling, spritesWorkspacePath).Env,
		controllerEnv(sibling),
	} {
		for key := range goProfile {
			require.NotContains(t, env, key, "an unconfigured sibling receives no Go defaults")
		}
	}
	dockerRequest := buildReconnectCreateInstanceRequest(sibling, "sibling-execution")
	require.Equal(t, "independent", dockerRequest.Env["SIBLING_MARKER"])
	for key := range goProfile {
		require.NotContains(t, dockerRequest.Env, key, "an unrelated Docker request receives no Sprite profile defaults")
	}

	forkRequest := &ExecutorCreateRequest{
		Env: cloneStringMap(profileEnv),
		Metadata: map[string]interface{}{
			metadataCheckoutRef: "refs/pull/42/head",
		},
	}
	forkAgentEnv := agentctlInstanceRequest(forkRequest, spritesWorkspacePath).Env
	requireGoBuildProfileValues(t, forkAgentEnv, goProfile)
	require.NotContains(t, forkAgentEnv, "GITHUB_TOKEN")
	require.NotContains(t, forkAgentEnv, "GH_TOKEN")
	require.NotContains(t, forkAgentEnv, envKeyGitHubCredentialLease)
}
