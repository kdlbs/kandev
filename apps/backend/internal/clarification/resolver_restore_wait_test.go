package clarification

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type restoreWaitTestResumer struct {
	waitFn      func(context.Context, string, string) error
	waitCalls   atomic.Int32
	resumeCalls atomic.Int32
}

func (r *restoreWaitTestResumer) WaitForDetachedClarification(ctx context.Context, taskID, sessionID string) error {
	r.waitCalls.Add(1)
	if r.waitFn != nil {
		return r.waitFn(ctx, taskID, sessionID)
	}
	return nil
}

func (r *restoreWaitTestResumer) ResumeDetachedClarification(context.Context, DetachedClarificationResume) error {
	r.resumeCalls.Add(1)
	return nil
}

func newRestoreWaitResolver(
	pendingID string,
	store *Store,
	resumer *restoreWaitTestResumer,
) (*Resolver, *stubMessageStore, *resolverDeliveryMessageCreator) {
	repo := &stubMessageStore{messages: map[string][]*taskmodels.Message{
		pendingID: {resolverDeliveryMessage(pendingID, "message-"+pendingID, "turn-1")},
	}}
	creator := &resolverDeliveryMessageCreator{repo: repo}
	return NewResolver(store, repo, creator, &stubAuthorizer{}, resumer, &stubEventBus{}, nil, logger.Default()), repo, creator
}

func TestResolverWaitsForRestoreBeforeClaim(t *testing.T) {
	const pendingID = "pending-restore-before-claim"
	store := NewStore(time.Minute)
	releaseFirst := make(chan struct{})
	releaseDuplicate := make(chan struct{})
	entered := make(chan int32, 2)
	var waitNumber atomic.Int32
	resumer := &restoreWaitTestResumer{waitFn: func(ctx context.Context, _, _ string) error {
		n := waitNumber.Add(1)
		entered <- n
		if n == 1 {
			select {
			case <-releaseFirst:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		select {
		case <-releaseDuplicate:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	resolver, repo, _ := newRestoreWaitResolver(pendingID, store, resumer)
	type result struct {
		claimed bool
		err     error
	}
	firstDone := make(chan result, 1)
	duplicateDone := make(chan result, 1)
	go func() {
		_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
		firstDone <- result{claimed: claimed, err: err}
	}()
	if got := <-entered; got != 1 {
		t.Fatalf("first restore wait number = %d, want 1", got)
	}
	go func() {
		_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
		duplicateDone <- result{claimed: claimed, err: err}
	}()
	if got := <-entered; got != 2 {
		t.Fatalf("duplicate restore wait number = %d, want 2", got)
	}
	if got := stringFromMetadata(repo.messages[pendingID][0].Metadata, metaStatusKey); got != string(StatusPending) {
		t.Fatalf("status while restore wait is held = %q, want pending", got)
	}

	close(releaseFirst)
	first := <-firstDone
	if first.err != nil || !first.claimed {
		t.Fatalf("first response = claimed %v, error %v; want one successful claim", first.claimed, first.err)
	}
	if got := resumer.resumeCalls.Load(); got != 1 {
		t.Fatalf("resume calls after winning response = %d, want 1", got)
	}
	close(releaseDuplicate)
	duplicate := <-duplicateDone
	if duplicate.err != nil || duplicate.claimed {
		t.Fatalf("duplicate response = claimed %v, error %v; want reconstructed winner", duplicate.claimed, duplicate.err)
	}
	if got := resumer.resumeCalls.Load(); got != 1 {
		t.Fatalf("resume calls after duplicate = %d, want 1", got)
	}
}

func TestResolverRestoreNotReadyLeavesBundlePending(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{name: "recovery required", err: ErrClarificationSessionRecoveryRequired, want: ErrClarificationSessionRecoveryRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const pendingID = "pending-restore-not-ready"
			store := NewStore(time.Minute)
			resumer := &restoreWaitTestResumer{waitFn: func(context.Context, string, string) error { return tc.err }}
			resolver, repo, _ := newRestoreWaitResolver(pendingID, store, resumer)
			_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
			if claimed || err != tc.want {
				t.Fatalf("response claimed=%v error=%v, want unclaimed %v", claimed, err, tc.want)
			}
			if got := stringFromMetadata(repo.messages[pendingID][0].Metadata, metaStatusKey); got != string(StatusPending) {
				t.Fatalf("status after not-ready response = %q, want pending", got)
			}
			if got := resumer.resumeCalls.Load(); got != 0 {
				t.Fatalf("resume calls = %d, want 0", got)
			}
		})
	}
}

func TestResolverRestoreWaitTimeoutLeavesBundlePending(t *testing.T) {
	previous := clarificationRestoreWaitTimeout
	clarificationRestoreWaitTimeout = 10 * time.Millisecond
	t.Cleanup(func() { clarificationRestoreWaitTimeout = previous })
	const pendingID = "pending-restore-wait-timeout"
	store := NewStore(time.Minute)
	resumer := &restoreWaitTestResumer{waitFn: func(ctx context.Context, _, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	resolver, repo, _ := newRestoreWaitResolver(pendingID, store, resumer)
	_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
	if claimed || err != ErrClarificationSessionResuming {
		t.Fatalf("response claimed=%v error=%v, want unclaimed session-resuming", claimed, err)
	}
	if got := stringFromMetadata(repo.messages[pendingID][0].Metadata, metaStatusKey); got != string(StatusPending) {
		t.Fatalf("status after wait timeout = %q, want pending", got)
	}
}

func TestResolverRestoreWaitParentCancellationLeavesBundlePending(t *testing.T) {
	const pendingID = "pending-restore-wait-parent-cancel"
	store := NewStore(time.Minute)
	waitEntered := make(chan struct{})
	resumer := &restoreWaitTestResumer{waitFn: func(ctx context.Context, _, _ string) error {
		close(waitEntered)
		<-ctx.Done()
		return ctx.Err()
	}}
	resolver, repo, _ := newRestoreWaitResolver(pendingID, store, resumer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct {
		claimed bool
		err     error
	}, 1)
	go func() {
		_, claimed, err := resolver.ResolveBundle(ctx, pendingID, resolverAnswer())
		done <- struct {
			claimed bool
			err     error
		}{claimed: claimed, err: err}
	}()
	<-waitEntered
	cancel()
	result := <-done
	if result.claimed || !errors.Is(result.err, context.Canceled) {
		t.Fatalf("response claimed=%v error=%v, want unclaimed context cancellation", result.claimed, result.err)
	}
	if got := stringFromMetadata(repo.messages[pendingID][0].Metadata, metaStatusKey); got != string(StatusPending) {
		t.Fatalf("status after parent cancellation = %q, want pending", got)
	}
	if got := resumer.resumeCalls.Load(); got != 0 {
		t.Fatalf("resume calls after parent cancellation = %d, want 0", got)
	}
}

func TestResolverSkipsRestoreWaitForRejectionAndLiveWaiter(t *testing.T) {
	t.Run("rejection", func(t *testing.T) {
		const pendingID = "pending-rejection-skips-restore-wait"
		store := NewStore(time.Minute)
		resumer := &restoreWaitTestResumer{}
		resolver, _, _ := newRestoreWaitResolver(pendingID, store, resumer)
		_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, Outcome{Rejected: true, RejectReason: "stop"})
		if err != nil || !claimed {
			t.Fatalf("rejection claimed=%v error=%v, want successful claim", claimed, err)
		}
		if got := resumer.waitCalls.Load(); got != 0 {
			t.Fatalf("rejection wait calls = %d, want 0", got)
		}
	})

	t.Run("live waiter", func(t *testing.T) {
		const pendingID = "pending-live-waiter-skips-restore-wait"
		store := NewStore(time.Minute)
		store.CreateRequest(&Request{
			PendingID: pendingID, SessionID: "session-1", TaskID: "task-1",
			Questions: []Question{{ID: "q1", Prompt: "Continue?", Options: []Option{{ID: "yes", Label: "Yes"}}}},
		})
		resumer := &restoreWaitTestResumer{}
		resolver, _, _ := newRestoreWaitResolver(pendingID, store, resumer)
		waitEntered := make(chan struct{})
		store.SetOnWaitEntered(func(string) { close(waitEntered) })
		waitDone := make(chan error, 1)
		go func() {
			_, err := store.WaitForResponse(context.Background(), pendingID)
			waitDone <- err
		}()
		<-waitEntered
		_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
		if err != nil || !claimed {
			t.Fatalf("live response claimed=%v error=%v, want successful claim", claimed, err)
		}
		if got := resumer.waitCalls.Load(); got != 0 {
			t.Fatalf("live waiter wait calls = %d, want 0", got)
		}
		if err := <-waitDone; err != nil {
			t.Fatalf("live waiter response error: %v", err)
		}
	})
}

func TestClarificationPreClaimBudgetExcludesRestoreWait(t *testing.T) {
	const pendingID = "pending-restore-wait-excluded-from-budget"
	store := NewStore(time.Minute)
	resumer := &restoreWaitTestResumer{waitFn: func(context.Context, string, string) error {
		time.Sleep(20 * time.Millisecond)
		return nil
	}}
	resolver, _, creator := newRestoreWaitResolver(pendingID, store, resumer)
	previous := clarificationPreClaimTimeout
	clarificationPreClaimTimeout = 50 * time.Millisecond
	t.Cleanup(func() { clarificationPreClaimTimeout = previous })
	_, claimed, err := resolver.ResolveBundle(context.Background(), pendingID, resolverAnswer())
	if err != nil || !claimed {
		t.Fatalf("response claimed=%v error=%v, want successful claim after excluded wait", claimed, err)
	}
	if creator.claimContextErr != nil {
		t.Fatalf("claim context error = %v, want active remaining budget", creator.claimContextErr)
	}
}
