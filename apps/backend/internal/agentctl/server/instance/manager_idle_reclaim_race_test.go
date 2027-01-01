package instance

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

type gatedIdleAdmissionManager struct {
	processManager
	entered     chan struct{}
	release     chan struct{}
	closed      chan struct{}
	releaseStop chan struct{}
	enteredOne  sync.Once
	releaseOnce sync.Once
	stopOnce    sync.Once
	stopCalls   atomic.Int32
}

func (m *gatedIdleAdmissionManager) CloseAdmissionIfIdle() bool {
	m.enteredOne.Do(func() {
		close(m.entered)
		<-m.release
	})
	closed := m.processManager.(interface{ CloseAdmissionIfIdle() bool }).CloseAdmissionIfIdle()
	if closed {
		close(m.closed)
		<-m.releaseStop
	}
	return closed
}

func (m *gatedIdleAdmissionManager) StopForTeardown(ctx context.Context) error {
	m.stopCalls.Add(1)
	return m.processManager.StopForTeardown(ctx)
}

func TestIdleReclaimAdmissionRacesNewWorkspaceWork(t *testing.T) {
	mgr := newConcurrencyTestManager(t, 4)
	created, err := mgr.CreateInstance(t.Context(), &CreateRequest{
		ID: "idle-reclaim-race", SessionID: "session", TaskID: "task", WorkspacePath: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	inst, ok := mgr.GetInstance(created.ID)
	if !ok {
		t.Fatal("target instance was not published")
	}
	underlying := inst.manager
	gate := &gatedIdleAdmissionManager{
		processManager: underlying,
		entered:        make(chan struct{}),
		release:        make(chan struct{}),
		closed:         make(chan struct{}),
		releaseStop:    make(chan struct{}),
	}
	openAdmissionGate := func() { gate.releaseOnce.Do(func() { close(gate.release) }) }
	openStopGate := func() { gate.stopOnce.Do(func() { close(gate.releaseStop) }) }
	var releaseOperation func()
	t.Cleanup(func() {
		openAdmissionGate()
		openStopGate()
		if releaseOperation != nil {
			releaseOperation()
		}
	})
	inst.manager = gate

	reclaimDone := make(chan error, 1)
	go func() {
		reclaimDone <- mgr.ReclaimIdleInstanceForOwner(t.Context(), created.ID, "session", "task")
	}()
	if _, ok := receiveWithin(gate.entered); !ok {
		t.Fatal("reclaim did not reach the atomic idle-admission boundary")
	}

	operationManager := underlying.(interface {
		BeginOwnedOperation(context.Context) (context.Context, func(), error)
	})
	operationCtx, release, err := operationManager.BeginOwnedOperation(t.Context())
	if err != nil {
		t.Fatalf("new turn admission before idle close: %v", err)
	}
	releaseOperation = release
	openAdmissionGate()
	if err, ok := receiveWithin(reclaimDone); !ok {
		t.Fatal("reclaim did not finish after releasing the admission barrier")
	} else if err != ErrInstanceBusy {
		t.Fatalf("reclaim error = %v, want ErrInstanceBusy", err)
	}
	if operationCtx.Err() != nil {
		t.Fatalf("newly admitted work was canceled: %v", operationCtx.Err())
	}
	if _, exists := mgr.GetInstance(created.ID); !exists {
		t.Fatal("busy owner was stopped after winning admission")
	}
	if gate.stopCalls.Load() != 0 {
		t.Fatalf("StopForTeardown calls = %d, want 0 for active work", gate.stopCalls.Load())
	}
	releaseOperation()
	releaseOperation = nil

	results := make(chan error, 2)
	go func() {
		results <- mgr.ReclaimIdleInstanceForOwner(t.Context(), created.ID, "session", "task")
	}()
	if _, ok := receiveWithin(gate.closed); !ok {
		t.Fatal("idle reclaim did not close new work admission")
	}
	_, releaseLateOperation, err := operationManager.BeginOwnedOperation(t.Context())
	if err == nil {
		releaseLateOperation()
		t.Fatal("new turn was admitted after idle reclaim closed admission")
	}
	go func() {
		results <- mgr.ReclaimIdleInstanceForOwner(t.Context(), created.ID, "session", "task")
	}()
	openStopGate()
	for range 2 {
		if err, ok := receiveWithin(results); !ok || err != nil {
			t.Fatalf("idle reclaim result = %v, finished = %t; want one successful stop", err, ok)
		}
	}
	if gate.stopCalls.Load() != 1 {
		t.Fatalf("StopForTeardown calls = %d, want exactly one", gate.stopCalls.Load())
	}
	if _, exists := mgr.GetInstance(created.ID); exists {
		t.Fatal("idle owner remained published after reclaim")
	}
}
