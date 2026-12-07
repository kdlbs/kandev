package credentialrefresh

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoordinatorCoalescesConcurrentCallers(t *testing.T) {
	coordinator := New(nil)
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	fn := func(ctx context.Context) (any, error) {
		calls.Add(1)
		close(started)
		select {
		case <-release:
			return "committed", nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	type result struct {
		value any
		err   error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			value, err := coordinator.Do(context.Background(), "grant", fn)
			results <- result{value: value, err: err}
		}()
	}
	<-started
	// Give the second caller time to join the flight.
	time.Sleep(20 * time.Millisecond)
	close(release)
	for range 2 {
		got := <-results
		if got.err != nil || got.value != "committed" {
			t.Fatalf("Do() = %v, %v", got.value, got.err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("operation calls = %d, want 1", calls.Load())
	}
}

func TestCoordinatorCallerCancellationDoesNotCancelSharedOperation(t *testing.T) {
	coordinator := New(nil)
	started := make(chan struct{})
	release := make(chan struct{})
	committed := make(chan struct{})
	go func() {
		_, _ = coordinator.Do(context.Background(), "grant", func(ctx context.Context) (any, error) {
			close(started)
			select {
			case <-release:
				close(committed)
				return "committed", nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := coordinator.Do(ctx, "grant", func(context.Context) (any, error) {
			t.Error("waiter started a second operation")
			return nil, nil
		})
		done <- err
	}()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiter error = %v, want context.Canceled", err)
	}
	close(release)
	select {
	case <-committed:
	case <-time.After(5 * time.Second):
		t.Fatal("shared operation did not finish after caller cancellation")
	}
}

func TestCoordinatorDistinctKeysProgressIndependently(t *testing.T) {
	coordinator := New(nil)
	blocked := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_, _ = coordinator.Do(context.Background(), "blocked", func(context.Context) (any, error) {
			close(blocked)
			<-release
			return "slow", nil
		})
	}()
	<-blocked
	done := make(chan struct{})
	go func() {
		defer close(done)
		value, err := coordinator.Do(context.Background(), "independent", func(context.Context) (any, error) {
			return "fast", nil
		})
		if err != nil || value != "fast" {
			t.Errorf("independent Do() = %v, %v", value, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("independent key was blocked by another flight")
	}
	close(release)
}

func TestCoordinatorRecordsOnlyWhenAsked(t *testing.T) {
	recorder := &countingRecorder{}
	coordinator := New(recorder)
	if _, err := coordinator.Do(context.Background(), "grant", func(context.Context) (any, error) {
		return "value", nil
	}); err != nil {
		t.Fatal(err)
	}
	if recorder.count() != 0 {
		t.Fatalf("automatic recordings = %d, want 0", recorder.count())
	}
	coordinator.Record(ProviderGitHub, OutcomeOK)
	if recorder.count() != 1 || recorder.lastProvider != ProviderGitHub || recorder.lastOutcome != OutcomeOK {
		t.Fatalf("recorded = %d, %s, %s", recorder.count(), recorder.lastProvider, recorder.lastOutcome)
	}
}

type countingRecorder struct {
	mu           sync.Mutex
	recordings   int
	lastProvider string
	lastOutcome  string
}

func (r *countingRecorder) RecordRefresh(provider, outcome string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recordings++
	r.lastProvider = provider
	r.lastOutcome = outcome
}

func (r *countingRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.recordings
}
