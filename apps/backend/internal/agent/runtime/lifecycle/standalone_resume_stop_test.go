package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

func TestStandaloneResumeStopConfirmation(t *testing.T) {
	for _, test := range []struct {
		name         string
		secondStatus int
		lease        uint64
		want         error
	}{
		{name: "late absence", secondStatus: http.StatusNotFound, lease: 6},
		{name: "replacement lease", secondStatus: http.StatusOK, lease: 7, want: agentctl.ErrRuntimeStopUnconfirmed},
		{name: "still stopping", secondStatus: http.StatusOK, lease: 6, want: ErrResumeWorkspaceStopping},
		{name: "ambiguous response", secondStatus: http.StatusBadGateway, lease: 6, want: agentctl.ErrRuntimeStopUnconfirmed},
	} {
		t.Run(test.name, func(t *testing.T) {
			var reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/instances/instance" {
					t.Errorf("unexpected stop confirmation request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				reads.Add(1)
				w.WriteHeader(test.secondStatus)
				if test.secondStatus == http.StatusNotFound {
					_, _ = w.Write([]byte(`{"error":"instance not found"}`))
					return
				}
				_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
					ID: "instance", TaskID: "task", SessionID: "session", Port: 9090,
					LeaseGeneration: test.lease, Status: "stopping",
				})
			}))
			t.Cleanup(server.Close)
			runtime := newTestResumeStopRuntime(t, server)
			ctx := context.Background()
			control, bound, release, lease, err := runtime.acquireControl(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			target := &ExecutorInstance{TaskID: "task", SessionID: "session", StandaloneInstanceID: "instance", StandalonePort: 9090}
			pending := &standaloneResumeStop{
				epoch: lease.Epoch(), instanceID: "instance", port: 9090, generation: 6,
				started: time.Now().Add(-standaloneResumeStopTimeout),
			}
			err = runtime.confirmLateWorkspaceStop(bound, control, target, pending)
			if !errors.Is(err, test.want) {
				t.Fatalf("stop confirmation = %v, want %v", err, test.want)
			}
			wantReads := int32(1)
			if test.want == nil {
				wantReads = 2
			}
			if got := reads.Load(); got != wantReads {
				t.Fatalf("confirmed with %d reads, want %d", got, wantReads)
			}
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.1
func TestStandaloneResumeStopExpiresDuringProbe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	runtime := newTestResumeStopRuntime(t, server)
	control, bound, release, lease, err := runtime.acquireControl(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	target := &ExecutorInstance{TaskID: "task", SessionID: "session", StandaloneInstanceID: "instance", StandalonePort: 9090}
	pending := &standaloneResumeStop{
		epoch: lease.Epoch(), instanceID: "instance", port: 9090, generation: 6, started: time.Now(),
	}
	err = runtime.confirmLateWorkspaceStop(bound, control, target, pending)
	if !errors.Is(err, ErrResumeWorkspaceStopping) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired confirmation = %v, want a pending stop", err)
	}
}

func newTestResumeStopRuntime(t *testing.T, server *httptest.Server) *StandaloneExecutor {
	t.Helper()
	host, portText := "127.0.0.1", server.URL[len("http://127.0.0.1:"):]
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	logger := newTestLogger()
	owner := agentctl.NewRuntimeOwner(nil, logger, "resume-stop-test")
	t.Cleanup(owner.Stop)
	candidate, err := owner.PrepareBinding()
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Configure(host, port, "test-credential", os.Getpid(), nil); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Commit(); err != nil {
		t.Fatal(err)
	}
	return &StandaloneExecutor{runtimeOwner: owner, logger: logger}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.1
func TestResumeAfterSlowWorkspaceStop(t *testing.T) {
	var deletes atomic.Int32
	var stopping, gone atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			deletes.Add(1)
			stopping.Store(true)
			<-r.Context().Done()
		case gone.Load():
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"instance not found"}`))
		default:
			status := "running"
			if stopping.Load() {
				status = "stopping"
			}
			_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
				ID: "instance", TaskID: "task", SessionID: "session", Port: 9090, LeaseGeneration: 6, Status: status,
			})
		}
	}))
	t.Cleanup(server.Close)
	runtime := newTestResumeStopRuntime(t, server)
	_, _, release, lease, err := runtime.acquireControl(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
	var pending *standaloneResumeStop
	target := &ExecutorInstance{
		TaskID: "task", SessionID: "session", StandaloneInstanceID: "instance", StandalonePort: 9090,
		Client:              agentctl.NewClient("127.0.0.1", 9090, newTestLogger(), agentctl.WithRuntimeLease(lease)),
		resumeWorkspaceStop: &pending,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := runtime.stopWorkspaceForResume(ctx, target); !errors.Is(err, ErrResumeWorkspaceStopping) {
		t.Fatalf("first try = %v, want a pending stop", err)
	}
	if pending == nil {
		t.Fatal("first try lost the pending stop")
	}
	gone.Store(true)
	if err := runtime.stopWorkspaceForResume(context.Background(), target); err != nil {
		t.Fatalf("retry after the workspace stopped: %v", err)
	}
	if pending != nil || deletes.Load() != 1 {
		t.Fatalf("pending = %v, deletes = %d; want one confirmed stop", pending, deletes.Load())
	}
}

// An instance still present after the stop window, whether the request never
// reached the owner or its teardown failed, gets the stop sent again.
func TestResumeRepeatsExpiredWorkspaceStop(t *testing.T) {
	for status, want := range map[string]error{
		"running":  agentctl.ErrRuntimeStopUnconfirmed,
		"stopping": ErrResumeWorkspaceStopping,
	} {
		t.Run(status, func(t *testing.T) {
			var deletes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					deletes.Add(1)
					w.WriteHeader(http.StatusOK)
					return
				}
				_ = json.NewEncoder(w).Encode(agentctl.InstanceInfo{
					ID: "instance", TaskID: "task", SessionID: "session", Port: 9090, LeaseGeneration: 6, Status: status,
				})
			}))
			t.Cleanup(server.Close)
			runtime := newTestResumeStopRuntime(t, server)
			_, _, release, lease, err := runtime.acquireControl(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			release()
			pending := &standaloneResumeStop{
				epoch: lease.Epoch(), instanceID: "instance", port: 9090, generation: 6,
				started: time.Now().Add(-standaloneResumeStopTimeout),
			}
			target := &ExecutorInstance{
				TaskID: "task", SessionID: "session", StandaloneInstanceID: "instance", StandalonePort: 9090,
				Client:              agentctl.NewClient("127.0.0.1", 9090, newTestLogger(), agentctl.WithRuntimeLease(lease)),
				resumeWorkspaceStop: &pending,
			}

			if err := runtime.stopWorkspaceForResume(context.Background(), target); !errors.Is(err, want) {
				t.Fatalf("expired stop = %v, want %v", err, want)
			}
			if err := runtime.stopWorkspaceForResume(context.Background(), target); err != nil {
				t.Fatalf("next Resume = %v", err)
			}
			if deletes.Load() != 1 {
				t.Fatalf("deletes = %d, want the stop sent again", deletes.Load())
			}
		})
	}
}
