package process

import (
	"context"
	"testing"
	"time"
)

// A Stop that arrives while the start hook is still running must still end the child.
func TestInteractiveStopDuringStartHookEndsChild(t *testing.T) {
	runner := NewInteractiveRunner(nil, newTestLogger(t), 1024)
	hookEntered := make(chan struct{})
	releaseHook := make(chan struct{})
	runner.SetProcessStartHook(func(int) error {
		close(hookEntered)
		<-releaseHook
		return nil
	})
	cmd, env := fixtureExec("sleep 30")
	startDone := make(chan error, 1)
	go func() {
		_, err := runner.Start(context.Background(), InteractiveStartRequest{
			SessionID:      "session-stop-during-hook",
			Command:        cmd,
			Env:            env,
			ImmediateStart: true,
		})
		startDone <- err
	}()
	select {
	case <-hookEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("start hook was never called")
	}

	runner.mu.RLock()
	var proc *interactiveProcess
	for _, p := range runner.processes {
		proc = p
	}
	runner.mu.RUnlock()
	if proc == nil {
		t.Fatal("process not registered while start hook runs")
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := runner.Stop(stopCtx, proc.info.ID); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	close(releaseHook)
	if err := <-startDone; err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	select {
	case <-proc.waitDone:
	case <-time.After(10 * time.Second):
		t.Fatal("child still running after Stop during the start hook")
	}
}
