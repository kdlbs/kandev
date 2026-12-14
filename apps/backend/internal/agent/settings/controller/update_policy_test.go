package controller

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
)

type blockedVersionLookup struct {
	fakeRuntimeUpdater
	started chan struct{}
}

func (u *blockedVersionLookup) ResolveVersions(ctx context.Context, _ string) (RuntimeVersionMetadata, error) {
	close(u.started)
	<-ctx.Done()
	return RuntimeVersionMetadata{}, ctx.Err()
}

type testPolicySettings struct{ autoMemorySettings }

func (s *testPolicySettings) GetConsistent(ctx context.Context, key string) ([]byte, bool, error) {
	return s.Get(ctx, key)
}

func (s *testPolicySettings) CompareAndSwap(ctx context.Context, key string, _, value []byte) (bool, error) {
	return true, s.Save(ctx, key, value)
}

func TestPolicyDisableCancelsUpdateTargetValidation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	p, err := policy.Load(ctx, &testPolicySettings{}, "")
	if err != nil {
		t.Fatal(err)
	}
	updater := &blockedVersionLookup{started: make(chan struct{})}
	ctrl := &Controller{runtimeUpdater: updater, executionPolicy: p}
	done := make(chan error, 1)
	go func() { done <- ctrl.validateAgentUpdateTarget(ctx, managedRuntimeSpec(), "1.1.0") }()
	select {
	case <-updater.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err = p.Save(ctx, policy.Settings{Disabled: []string{"local"}}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err == nil || ctx.Err() != nil {
			t.Fatalf("expected policy cancellation, got %v", err)
		}
	case <-ctx.Done():
		t.Fatal("validation survived policy save")
	}
	if err = ctrl.validateAgentUpdateTarget(ctx, managedRuntimeSpec(), "1.1.0"); !errors.Is(err, policy.ErrHostDisabled) {
		t.Fatalf("unexpected validation: %v", err)
	}
}
