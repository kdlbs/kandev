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
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func TestSpritesUploadAgentctlFilesystemPutAndExecutableCheck(t *testing.T) {
	writeAgentctlFixture := func(t *testing.T) *AgentctlResolver {
		t.Helper()
		bundleDir := t.TempDir()
		platform := SSHRemotePlatform{GOOS: sshRemoteGOOSLinux, GOARCH: sshRemoteGOARCHAMD64}
		binaryPath := filepath.Join(bundleDir, "bin", agentctlBinaryName(platform))
		require.NoError(t, os.MkdirAll(filepath.Dir(binaryPath), 0o755))
		require.NoError(t, os.WriteFile(binaryPath, []byte("agentctl fixture binary"), 0o755))
		return NewAgentctlResolverWithOptions(newTestLogger(), AgentctlResolverOptions{BundleDir: bundleDir})
	}

	t.Run("terminal upload failure prevents executable check", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.mu.Lock()
		api.fileStatus = http.StatusBadRequest
		api.fileError = "permission denied"
		api.mu.Unlock()

		executor := newTestSpritesExecutor(nil)
		executor.agentctlResolver = writeAgentctlFixture(t)
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := executor.uploadAgentctl(ctx, ctx, client.Sprite("kandev-abc"), nil)
		require.ErrorContains(t, err, "failed to upload agentctl")
		require.ErrorContains(t, err, "permission denied")

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Equal(t, []spritesFileWrite{{
			path:    "/usr/local/bin/agentctl",
			mode:    "0755",
			content: []byte("agentctl fixture binary"),
		}}, api.fileWrites)
		require.Equal(t, []string{"write"}, api.operations)
		require.Empty(t, api.execCommands)
	})

	t.Run("successful upload checks the installed executable", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.mu.Lock()
		api.fileStatus = http.StatusCreated
		api.execHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
				Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			// The SDK writes stdin EOF asynchronously. The remote command
			// must consume it before exit triggers connection teardown.
			if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Error(err)
				return
			}
			kind, data, err := conn.ReadMessage()
			if err != nil || kind != websocket.BinaryMessage || len(data) != 1 || data[0] != byte(sprites.StreamStdinEOF) {
				t.Errorf("expected stdin EOF, got frame %d %x: %v", kind, data, err)
				return
			}
			if err := conn.WriteJSON(map[string]any{"type": "exit", "exit_code": 0}); err != nil {
				t.Error(err)
			}
		})
		api.mu.Unlock()

		executor := newTestSpritesExecutor(nil)
		executor.agentctlResolver = writeAgentctlFixture(t)
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		require.NoError(t, executor.uploadAgentctl(ctx, ctx, client.Sprite("kandev-abc"), nil))

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Equal(t, []spritesFileWrite{{
			path:    "/usr/local/bin/agentctl",
			mode:    "0755",
			content: []byte("agentctl fixture binary"),
		}}, api.fileWrites)
		require.Equal(t, []string{"write", "exec"}, api.operations)
		require.Equal(t, [][]string{{"test", "-x", "/usr/local/bin/agentctl"}}, api.execCommands)
	})
}

func TestRemoteContinuitySpritesReclaimsOnlyStoppedJournalOwner(t *testing.T) {
	for _, tc := range []struct {
		name, owner, status string
		absent, blocked     bool
	}{
		{name: "matching stopped owner", owner: "session", status: "stopped"},
		{name: "different owner", owner: "sibling", status: "stopped", blocked: true},
		{name: "still running", owner: "session", status: "running", blocked: true},
		{name: "unknown status", owner: "session", blocked: true},
		{name: "confirmed absent", absent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reclaimed atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/instances/previous":
					if tc.absent {
						w.WriteHeader(http.StatusNotFound)
						_ = json.NewEncoder(w).Encode(map[string]string{"error": "instance not found"})
						return
					}
					_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
						ID: "previous", SessionID: tc.owner, TaskID: "task", Port: 41001,
					})
				case "POST /api/v1/instances/previous/reclaim":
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
			err := reclaimStoppedSpriteJournalOwner(t.Context(), control, &ExecutorCreateRequest{
				TaskID: "task", SessionID: "session", PreviousExecutionID: "previous",
			}, func(_ context.Context, port int) (string, error) {
				require.Equal(t, 41001, port)
				return tc.status, nil
			})
			if tc.blocked {
				require.ErrorIs(t, err, errReconnectOwnerBlocked)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, !tc.blocked && !tc.absent, reclaimed.Load())
		})
	}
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
