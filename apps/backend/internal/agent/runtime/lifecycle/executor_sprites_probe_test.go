package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

type spritesProbeAPIFixture struct {
	mu              sync.Mutex
	createdName     string
	deleteNames     []string
	operations      []string
	deleteStatus    int
	commandStatus   byte
	blockCommand    bool
	commandStarted  chan struct{}
	releaseCommand  chan struct{}
	commandFinished chan struct{}
	server          *httptest.Server
}

func newSpritesProbeAPIFixture(t *testing.T, commandStatus byte, deleteStatus int, blockCommand bool) *spritesProbeAPIFixture {
	t.Helper()
	fixture := &spritesProbeAPIFixture{
		commandStatus:   commandStatus,
		deleteStatus:    deleteStatus,
		blockCommand:    blockCommand,
		commandStarted:  make(chan struct{}),
		releaseCommand:  make(chan struct{}),
		commandFinished: make(chan struct{}),
	}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/sprites":
			var request struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			fixture.mu.Lock()
			fixture.createdName = request.Name
			fixture.operations = append(fixture.operations, "create")
			fixture.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"name": request.Name, "id": "probe", "status": "running"})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/sprites/") && !strings.HasSuffix(r.URL.Path, "/exec"):
			name := strings.TrimPrefix(r.URL.Path, "/v1/sprites/")
			fixture.mu.Lock()
			fixture.operations = append(fixture.operations, "details")
			fixture.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"name": name, "status": "running", "backend": string(spriteBackendV1)})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/sprites/"):
			name := strings.TrimPrefix(r.URL.Path, "/v1/sprites/")
			fixture.mu.Lock()
			fixture.deleteNames = append(fixture.deleteNames, name)
			fixture.operations = append(fixture.operations, "delete")
			status := fixture.deleteStatus
			fixture.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "private provider failure"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/exec"):
			conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() {
				_ = conn.Close()
				close(fixture.commandFinished)
			}()
			fixture.mu.Lock()
			fixture.operations = append(fixture.operations, "command")
			fixture.mu.Unlock()
			_ = conn.WriteJSON(map[string]any{"type": "session_info", "session_id": "probe", "tty": false})
			select {
			case fixture.commandStarted <- struct{}{}:
			default:
			}
			if fixture.blockCommand {
				<-fixture.releaseCommand
			}
			_ = conn.WriteMessage(websocket.BinaryMessage, append([]byte{byte(sprites.StreamStdout)}, []byte(spritesProbeOutput)...))
			_ = conn.WriteMessage(websocket.BinaryMessage, []byte{byte(sprites.StreamExit), fixture.commandStatus})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *spritesProbeAPIFixture) snapshot() (string, []string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.createdName, append([]string(nil), f.deleteNames...), append([]string(nil), f.operations...)
}

type spritesProbeEvent struct {
	id     string
	state  string
	reason string
}

func runSpritesProbe(t *testing.T, ctx context.Context, fixture *spritesProbeAPIFixture) (string, []spritesProbeEvent, error) {
	t.Helper()
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = fixture.server.URL
	var events []spritesProbeEvent
	name, err := executor.ProbeSpritesToken(ctx, "fixture-token", func(id, state, reason string) {
		events = append(events, spritesProbeEvent{id: id, state: state, reason: reason})
	})
	return name, events, err
}

func TestSpritesProbeRunsCommandAndDeletes(t *testing.T) {
	fixture := newSpritesProbeAPIFixture(t, 0, 0, false)
	name, events, err := runSpritesProbe(t, context.Background(), fixture)
	require.NoError(t, err)
	require.Empty(t, name)
	created, deleted, operations := fixture.snapshot()
	require.True(t, strings.HasPrefix(created, "kandev-test-"))
	require.Equal(t, []string{created}, deleted)
	require.Equal(t, []string{"create", "details", "command", "delete"}, operations)
	require.Equal(t, []spritesProbeEvent{
		{id: "create", state: "running"}, {id: "create", state: "success"},
		{id: "command", state: "running"}, {id: "command", state: "success"},
		{id: "delete", state: "running"}, {id: "delete", state: "success"},
	}, events)
}

func TestSpritesProbeDeletesAfterCommandFailureAndNamesUnremovedSandbox(t *testing.T) {
	t.Run("command failure still deletes", func(t *testing.T) {
		fixture := newSpritesProbeAPIFixture(t, 7, 0, false)
		name, events, err := runSpritesProbe(t, context.Background(), fixture)
		require.Error(t, err)
		require.Empty(t, name)
		created, deleted, _ := fixture.snapshot()
		require.Equal(t, []string{created}, deleted)
		require.Contains(t, events, spritesProbeEvent{id: "command", state: "failure", reason: "command exited with status 7"})
		require.Contains(t, events, spritesProbeEvent{id: "delete", state: "success"})
	})

	t.Run("unconfirmed delete names sandbox", func(t *testing.T) {
		fixture := newSpritesProbeAPIFixture(t, 0, http.StatusInternalServerError, false)
		name, events, err := runSpritesProbe(t, context.Background(), fixture)
		require.Error(t, err)
		created, deleted, _ := fixture.snapshot()
		require.Equal(t, created, name)
		require.Equal(t, []string{created, created, created}, deleted)
		require.Contains(t, events, spritesProbeEvent{id: "delete", state: "failure", reason: "provider returned HTTP 500"})
	})
}

func TestSpritesProbeDeletesAfterCommandCancellation(t *testing.T) {
	fixture := newSpritesProbeAPIFixture(t, 0, 0, true)
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = fixture.server.URL
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := executor.ProbeSpritesToken(ctx, "fixture-token", nil)
		result <- err
	}()
	select {
	case <-fixture.commandStarted:
		cancel()
		close(fixture.releaseCommand)
	case <-time.After(5 * time.Second):
		t.Fatal("probe command did not start")
	}
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("probe did not finish after command cancellation")
	}
	select {
	case <-fixture.commandFinished:
	case <-time.After(5 * time.Second):
		t.Fatal("probe command fixture did not finish after release")
	}
	created, deleted, _ := fixture.snapshot()
	require.Equal(t, []string{created}, deleted)
}
