package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/api"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
)

const (
	backlogStream    = "incarnation:g1"
	backlogBatchSize = 60
)

// backlogPeer serves a real journal with unacknowledged output through the
// real delivery API. The journal is cold, as after an agentctl restart.
type backlogPeer struct {
	journal   *journal.Journal
	client    *agentctl.Client
	projected uint64
	acks      atomic.Int32
}

func newBacklogPeer(t *testing.T) *backlogPeer {
	t.Helper()
	batches := 1
	if os.Getenv("KANDEV_TEST_LARGE_BACKLOG") == "1" {
		batches = 138
	}
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	writer, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]any{
		"type": "message_chunk", "session_id": "native", "text": strings.Repeat("x", 52_000),
	})
	require.NoError(t, err)
	event := journal.Event{SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: backlogStream, Type: "message_chunk", Payload: payload}
	batch := make([]journal.Event, backlogBatchSize)
	for range batches {
		for i := range batch {
			batch[i] = event
		}
		_, err := writer.AppendBatch(t.Context(), batch)
		require.NoError(t, err)
	}
	unprojected, err := writer.Append(t.Context(), event)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	cfg := &config.InstanceConfig{WorkDir: t.TempDir(), SessionID: "session", DeliveryIncarnationID: "incarnation",
		DeliveryHarnessGeneration: 1, DeliveryStreamID: backlogStream, DurableJournalPath: path}
	manager := process.NewManager(cfg, newTestLogger())
	t.Cleanup(func() { require.NoError(t, manager.StopForTeardown(context.Background())) })
	peer := &backlogPeer{projected: unprojected.Sequence - 1}
	peer.journal, err = manager.DeliveryJournal()
	require.NoError(t, err)
	router := api.NewServer(cfg, manager, nil, nil, newTestLogger()).Router()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/ack") && peer.acks.Add(1) == 1 {
			// The journal commits, but the caller never sees the response.
			router.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	peer.client = agentctl.NewClient(address.Hostname(), port, newTestLogger())
	return peer
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.2
func TestDeliveryAckBacklogConverges(t *testing.T) {
	peer := newBacklogPeer(t)
	execution := &AgentExecution{ID: "execution", SessionID: "session", DeliveryMode: DurableDeliveryV1,
		DeliveryStreamID: backlogStream, DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 1,
		agentctl: peer.client}
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	defer sm.Wait()

	started := time.Now()
	sm.scheduleDurableDeliveryAck(execution, peer.client,
		agentctl.AgentEvent{DeliveryStreamID: backlogStream, DeliverySequence: peer.projected})
	require.Eventually(t, func() bool {
		sm.ackMu.Lock()
		worker := sm.ackWorkers[backlogStream]
		sm.ackMu.Unlock()
		worker.mu.Lock()
		defer worker.mu.Unlock()
		return worker.acknowledged == peer.projected
	}, 20*time.Second, 10*time.Millisecond, "one projected cursor must drain a quiet backlog")
	t.Logf("backlog of %d events acknowledged in %s", peer.projected, time.Since(started))

	events, stream, err := peer.journal.Replay(t.Context(), backlogStream, peer.projected, 2)
	require.NoError(t, err)
	require.Equal(t, peer.projected, stream.Acknowledged)
	require.Len(t, events, 1, "unprojected output must survive the acknowledgment")
	require.Equal(t, int32(1), peer.acks.Load(), "a lost response is settled by the cursor, not a second release")
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.6
func TestBacklogStandaloneDiscovery(t *testing.T) {
	peer := newBacklogPeer(t)
	runtime := &StandaloneExecutor{logger: newTestLogger(), peerCapabilitiesSet: true,
		peerCapabilities: []string{durableDeliveryCapabilityName}, recoveryReadTimeout: defaultRecoveryReadTimeout}
	for _, name := range []string{"cold", "warm"} {
		started := time.Now()
		status, legacy, err := runtime.discoverDeliveryStatus(t.Context(), peer.client)
		require.NoError(t, err, "%s discovery must finish within one read attempt", name)
		t.Logf("%s discovery of %d retained events: %s (limit %s)", name, peer.projected+1, time.Since(started), defaultRecoveryReadTimeout)
		require.False(t, legacy)
		require.Equal(t, "session", status.SessionID)
		require.Equal(t, backlogStream, status.StreamID)
		require.Equal(t, peer.projected+1, status.Stream.HighWater)
	}
}
