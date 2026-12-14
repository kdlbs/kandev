package lifecycle

import (
	"context"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/sshtransport"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"golang.org/x/crypto/ssh"
	"strconv"
)

// schedulerTestStore is a fake sshOrphanSweepExecutorStore +
// sshOrphanSweepStore. executor is returned for every GetExecutor call
// (regardless of id) and never appears in the interval listing, so tests
// exercise only the event-triggered path unless they opt into the interval
// path explicitly.
type schedulerTestStore struct {
	executor       *models.Executor
	getExecutorHit chan string
	profiles       []*models.ExecutorProfile
}

func (s *schedulerTestStore) GetExecutor(_ context.Context, id string) (*models.Executor, error) {
	if s.getExecutorHit != nil {
		select {
		case s.getExecutorHit <- id:
		default:
		}
	}
	return s.executor, nil
}

func (s *schedulerTestStore) ListSSHExecutorsForReachability(context.Context) ([]*models.Executor, error) {
	return nil, nil
}

func (s *schedulerTestStore) GetExecutorReachability(context.Context, string) (*models.ExecutorReachability, error) {
	return nil, models.ErrExecutorReachabilityNotFound
}

func (s *schedulerTestStore) GetTask(context.Context, string) (*models.Task, error) {
	return nil, repoerrors.ErrTaskNotFound
}

func (s *schedulerTestStore) ListTaskSessions(context.Context, string) ([]*models.TaskSession, error) {
	return nil, nil
}

func (s *schedulerTestStore) ListExecutorsRunningByTaskID(context.Context, string) ([]*models.ExecutorRunning, error) {
	return nil, nil
}

func (s *schedulerTestStore) ListExecutorProfiles(context.Context, string) ([]*models.ExecutorProfile, error) {
	return s.profiles, nil
}

// hangingSSHListener accepts TCP connections but never writes an SSH version
// banner, so any dial against it blocks in the transport handshake until its
// context is cancelled. acceptCount lets a test prove how many dial attempts
// actually reached the network, independent of how many times the store's
// GetExecutor was called.
func newHangingSSHListener(t *testing.T) (addr string, acceptCount *int32) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	var count int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&count, 1)
			t.Cleanup(func() { _ = conn.Close() })
			// Never write an SSH version banner back. Keep draining
			// whatever the client sends (its own version string, key
			// exchange bytes, ...) so the connection stays open and the
			// handshake blocks forever, instead of the client reading EOF
			// or a reset the moment it writes anything.
			go func() {
				buf := make([]byte, 4096)
				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}()
		}
	}()
	return listener.Addr().String(), &count
}

// stubSSHAgentSocket points SSH_AUTH_SOCK at a listening unix socket for the
// duration of the test, mirroring the "agent identity connects to the
// socket" fixture in executor_ssh_dial_test.go. buildAuthMethods only needs
// net.Dial("unix", sock) to succeed; it never calls the agent's Signers()
// until a real handshake asks for them.
func stubSSHAgentSocket(t *testing.T) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "agent.sock")
	listener, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv("SSH_AUTH_SOCK", sock)
}

type sweepOpenFunc func(context.Context, string) (*ssh.Client, *sshtransport.SSHTarget, func(), error)

func (f sweepOpenFunc) OpenExecutor(ctx context.Context, id string) (*ssh.Client, *sshtransport.SSHTarget, func(), error) {
	return f(ctx, id)
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.13
func TestOrphanSweepSchedulerCoalescesConcurrentTriggersForSameExecutor(t *testing.T) {
	addr, acceptCount := newHangingSSHListener(t)
	executor := &models.Executor{ID: "executor-1", Type: models.ExecutorTypeSSH, Config: map[string]string{
		MetadataKeySSHConnectionID: "saved-connection",
	}}
	store := &schedulerTestStore{executor: executor}
	host, rawPort, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	target := &SSHTarget{
		Host: host, Port: port, User: "kandev", PinnedFingerprint: "SHA256:deadbeef",
		IdentitySource: SSHIdentitySourceFile, IdentityFile: writeTestIdentityFile(t),
	}
	opener := sweepOpenFunc(func(ctx context.Context, _ string) (*ssh.Client, *sshtransport.SSHTarget, func(), error) {
		client, err := DialSSH(ctx, target)
		return client, target, func() {
			if client != nil {
				_ = client.Close()
			}
		}, err
	})

	eventBus := bus.NewMemoryEventBus(logger.Default())
	scheduler := NewOrphanSweepScheduler(store, store, 3600, logger.Default(), nil, opener)
	scheduler.Start(context.Background(), eventBus)
	defer scheduler.Stop()

	publishReachable := func() {
		event := bus.NewEvent(events.ExecutorReachabilityChanged, "test",
			sshOrphanReachabilityEvent{ExecutorID: executor.ID, State: "reachable"})
		if err := eventBus.Publish(context.Background(), events.ExecutorReachabilityChanged, event); err != nil {
			t.Fatalf("publish: %v", err)
		}
	}

	publishReachable()

	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(acceptCount) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the first sweep to reach the network")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// A second trigger for the same executor while the first sweep is still
	// blocked in its SSH dial must be dropped, not queued — AC.13's "one
	// sweep per executor at a time; a trigger that arrives during a sweep is
	// coalesced." A single flat sleep before one assertion only proves the
	// count hadn't reached 2 at that one instant (TS-002); poll across a
	// generous bounded window instead, failing the moment a second dial
	// attempt lands rather than only if one happened to already be there at
	// the end of an arbitrary fixed wait.
	publishReachable()

	pollDeadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(pollDeadline) {
		if got := atomic.LoadInt32(acceptCount); got >= 2 {
			t.Fatalf("dial attempts observed by the listener = %d, want exactly 1 (coalesced)", got)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if got := atomic.LoadInt32(acceptCount); got != 1 {
		t.Fatalf("dial attempts observed by the listener = %d, want exactly 1 (coalesced)", got)
	}
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.13
func TestOrphanSweepSchedulerIgnoresNonReachableState(t *testing.T) {
	store := &schedulerTestStore{
		executor:       &models.Executor{ID: "executor-1", Type: models.ExecutorTypeSSH},
		getExecutorHit: make(chan string, 1),
	}
	eventBus := bus.NewMemoryEventBus(logger.Default())
	scheduler := NewOrphanSweepScheduler(store, store, 3600, logger.Default(), nil, nil)
	scheduler.Start(context.Background(), eventBus)
	defer scheduler.Stop()

	for _, state := range []string{"unreachable", "unknown", ""} {
		event := bus.NewEvent(events.ExecutorReachabilityChanged, "test",
			sshOrphanReachabilityEvent{ExecutorID: "executor-1", State: state})
		if err := eventBus.Publish(context.Background(), events.ExecutorReachabilityChanged, event); err != nil {
			t.Fatalf("publish: %v", err)
		}
	}

	select {
	case id := <-store.getExecutorHit:
		t.Fatalf("GetExecutor was called for id %q on a non-reachable state event", id)
	case <-time.After(100 * time.Millisecond):
	}
}

// TestOrphanSweepSchedulerHandlesNATSDecodedEventPayload proves
// handleReachabilityChanged accepts the shape a NATS subscriber actually
// receives: event.Data JSON-decoded generically into map[string]interface{},
// not the exact sshOrphanReachabilityEvent Go value bus.NewEvent was handed
// (apps/backend/CLAUDE.md: "event.Data.(*T) succeeds on the in-memory bus and
// matches nothing on NATS, which delivers a JSON-decoded map"). The other
// scheduler tests in this file publish the typed struct directly, which
// exercises only the MemoryEventBus shape.
//
// @covers AC-EXECUTORS-SSH-EXECUTOR-001.13
func TestOrphanSweepSchedulerHandlesNATSDecodedEventPayload(t *testing.T) {
	store := &schedulerTestStore{
		executor:       &models.Executor{ID: "executor-1", Type: models.ExecutorTypeSSH},
		getExecutorHit: make(chan string, 1),
	}
	eventBus := bus.NewMemoryEventBus(logger.Default())
	scheduler := NewOrphanSweepScheduler(store, store, 3600, logger.Default(), nil, nil)
	scheduler.Start(context.Background(), eventBus)
	defer scheduler.Stop()

	event := bus.NewEvent(events.ExecutorReachabilityChanged, "test",
		map[string]interface{}{"executor_id": "executor-1", "state": "reachable"})
	if err := eventBus.Publish(context.Background(), events.ExecutorReachabilityChanged, event); err != nil {
		t.Fatalf("publish: %v", err)
	}

	select {
	case id := <-store.getExecutorHit:
		if id != "executor-1" {
			t.Fatalf("GetExecutor called for %q, want executor-1", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the NATS-decoded event payload to trigger a sweep")
	}
}

// TestDecodeSSHOrphanReachabilityEventRejectsUnrepresentablePayload proves
// the decode fallback fails closed (ok=false) rather than panicking or
// silently zero-valuing a payload that cannot represent the event, so a
// malformed or unrelated event.Data value is dropped instead of matched.
func TestDecodeSSHOrphanReachabilityEventRejectsUnrepresentablePayload(t *testing.T) {
	if _, ok := decodeSSHOrphanReachabilityEvent(42); ok {
		t.Fatalf("decode succeeded for a JSON scalar that cannot represent the event")
	}
}
