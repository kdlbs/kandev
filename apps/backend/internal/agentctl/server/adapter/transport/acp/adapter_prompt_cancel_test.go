package acp

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitForPromptRPCAfterCancel_Acknowledged(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	turn := &promptTurnState{rpcDone: make(chan struct{})}
	close(turn.rpcDone)

	if err := a.waitForPromptRPCAfterCancel(turn); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestWaitForPromptRPCAfterCancel_TimesOut(t *testing.T) {
	prev := promptCancelJoinTimeout
	promptCancelJoinTimeout = 20 * time.Millisecond
	t.Cleanup(func() { promptCancelJoinTimeout = prev })

	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	turn := &promptTurnState{rpcDone: make(chan struct{})}
	err := a.waitForPromptRPCAfterCancel(turn)
	if !errors.Is(err, ErrTurnCancelNotAcknowledged) {
		t.Fatalf("expected ErrTurnCancelNotAcknowledged, got %v", err)
	}
}

func TestWaitForPromptRPCAfterUserCancel_AbortReleasesWhenRPCStuck(t *testing.T) {
	prev := promptCancelJoinTimeout
	promptCancelJoinTimeout = 20 * time.Millisecond
	t.Cleanup(func() { promptCancelJoinTimeout = prev })

	a := newTestAdapter()
	turn := &promptTurnState{
		endTurn: func(error) {},
		rpcDone: make(chan struct{}),
		abortCh: make(chan struct{}),
	}
	a.promptTurn = turn
	close(turn.abortCh)

	err := a.waitForPromptRPCAfterUserCancel(turn, "")
	if !errors.Is(err, errPromptAbandonedAfterCancel) {
		t.Fatalf("expected errPromptAbandonedAfterCancel, got %v", err)
	}
}

func TestIsPromptAbandonedAfterCancel(t *testing.T) {
	if !IsPromptAbandonedAfterCancel(errPromptAbandonedAfterCancel) {
		t.Fatal("expected direct sentinel to match")
	}
	if !IsPromptAbandonedAfterCancel(fmt.Errorf("wrapped: %w", errPromptAbandonedAfterCancel)) {
		t.Fatal("expected wrapped sentinel to match")
	}
	if !IsPromptAbandonedAfterCancel(errors.New("prompt failed: prompt abandoned after cancel")) {
		t.Fatal("expected string-wrapped sentinel to match")
	}
	if IsPromptAbandonedAfterCancel(errors.New("different prompt failure")) {
		t.Fatal("unexpected match for unrelated error")
	}
}

func TestWaitForPromptRPCAfterUserCancel_CompletesAfterAbort(t *testing.T) {
	// synctest lets us deterministically exercise the abort path: close abortCh
	// first, run waitForPromptRPCAfterUserCancel in a goroutine, synctest.Wait
	// until it blocks inside the inner select on rpcDone, then close rpcDone.
	// Without synctest there's no way to deterministically distinguish the
	// "outer select picked abort, then inner picked rpcDone" path from the
	// "outer select picked rpcDone directly" path when both channels are ready.
	synctest.Test(t, func(t *testing.T) {
		a := newTestAdapter()
		defer func() { _ = a.Close() }() // drain the update worker before synctest exits
		turn := &promptTurnState{
			endTurn: func(error) {},
			rpcDone: make(chan struct{}),
			abortCh: make(chan struct{}),
		}
		a.promptTurn = turn
		close(turn.abortCh)

		done := make(chan error, 1)
		go func() {
			done <- a.waitForPromptRPCAfterUserCancel(turn, "")
		}()

		// Wait until the goroutine is blocked inside the inner select.
		synctest.Wait()
		close(turn.rpcDone)

		if err := <-done; err != nil {
			t.Fatalf("expected nil after rpc completed, got %v", err)
		}
	})
}

func TestWaitForPromptRPCAfterUserCancelUsesAdapterConfiguration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestAdapter()
		defer func() { _ = a.Close() }()
		a.cancelJoinTimeout = 40 * time.Millisecond
		turn := &promptTurnState{endTurn: func(error) {}, rpcDone: make(chan struct{}), abortCh: make(chan struct{})}
		close(turn.abortCh)

		done := make(chan error, 1)
		go func() {
			done <- a.waitForPromptRPCAfterUserCancel(turn, "")
		}()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("wait returned before configured timeout: %v", err)
		default:
		}

		time.Sleep(39 * time.Millisecond)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("wait returned before configured timeout: %v", err)
		default:
		}

		time.Sleep(time.Millisecond)
		synctest.Wait()
		if err := <-done; !errors.Is(err, errPromptAbandonedAfterCancel) {
			t.Fatalf("expected errPromptAbandonedAfterCancel, got %v", err)
		}
	})
}

func TestPromptCancelTimeoutUsesAdapterConfiguration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestAdapter()
		defer func() { _ = a.Close() }()
		a.cancelJoinTimeout = 40 * time.Millisecond
		turn := &promptTurnState{rpcDone: make(chan struct{})}

		done := make(chan error, 1)
		go func() {
			done <- a.waitForPromptRPCAfterCancel(turn)
		}()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("wait returned before configured timeout: %v", err)
		default:
		}

		time.Sleep(39 * time.Millisecond)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("wait returned before configured timeout: %v", err)
		default:
		}

		time.Sleep(time.Millisecond)
		synctest.Wait()
		if err := <-done; !errors.Is(err, ErrTurnCancelNotAcknowledged) {
			t.Fatalf("expected ErrTurnCancelNotAcknowledged, got %v", err)
		}
	})
}

func TestRegisterPromptTurn_CancelCause(t *testing.T) {
	a := newTestAdapter()
	ctx, turn := a.registerPromptTurn(context.Background(), 0)
	defer a.clearPromptTurn(turn)

	turn.endTurn(ErrTurnCancelNotAcknowledged)
	if !errors.Is(context.Cause(ctx), ErrTurnCancelNotAcknowledged) {
		t.Fatalf("expected cancel cause on prompt ctx, got %v", context.Cause(ctx))
	}
}

// signalPromptTurnAbort must only wake the waiter via abortCh — it must NOT
// cancel promptCtx, because a compliant agent will close session/prompt
// naturally after receiving session/cancel and we don't want to race that
// response with a context.Canceled. promptCtx is cancelled only on the
// timeout branches of the waiters.
func TestSignalPromptTurnAbort_DoesNotCancelPromptCtx(t *testing.T) {
	a := newTestAdapter()
	ctx, turn := a.registerPromptTurn(context.Background(), 0)
	defer a.clearPromptTurn(turn)

	turn.rpcDone = make(chan struct{})
	turn.abortCh = make(chan struct{})

	got := a.signalPromptTurnAbort()
	if got != turn {
		t.Fatalf("expected signalPromptTurnAbort to return current turn")
	}
	select {
	case <-turn.abortCh:
	default:
		t.Fatalf("expected abortCh to be closed")
	}
	if context.Cause(ctx) != nil {
		t.Fatalf("expected promptCtx to be alive, got cause %v", context.Cause(ctx))
	}
}

func TestWaitForPromptRPCAfterUserCancel_CancelsPromptCtxOnTimeout(t *testing.T) {
	prev := promptCancelJoinTimeout
	promptCancelJoinTimeout = 20 * time.Millisecond
	t.Cleanup(func() { promptCancelJoinTimeout = prev })

	a := newTestAdapter()
	ctx, turn := a.registerPromptTurn(context.Background(), 0)
	defer a.clearPromptTurn(turn)
	turn.rpcDone = make(chan struct{})
	turn.abortCh = make(chan struct{})

	close(turn.abortCh)
	if err := a.waitForPromptRPCAfterUserCancel(turn, ""); !errors.Is(err, errPromptAbandonedAfterCancel) {
		t.Fatalf("expected errPromptAbandonedAfterCancel, got %v", err)
	}
	if !errors.Is(context.Cause(ctx), ErrTurnCancelNotAcknowledged) {
		t.Fatalf("expected promptCtx cancelled with ErrTurnCancelNotAcknowledged on timeout, got %v",
			context.Cause(ctx))
	}
}

// Symmetric to TestWaitForPromptRPCAfterUserCancel_CancelsPromptCtxOnTimeout —
// guards against future edits dropping the endTurn call from
// waitForPromptRPCAfterCancel's timeout branch (the Cancel() caller-side path).
func TestWaitForPromptRPCAfterCancel_CancelsPromptCtxOnTimeout(t *testing.T) {
	prev := promptCancelJoinTimeout
	promptCancelJoinTimeout = 20 * time.Millisecond
	t.Cleanup(func() { promptCancelJoinTimeout = prev })

	a := newTestAdapter()
	ctx, turn := a.registerPromptTurn(context.Background(), 0)
	defer a.clearPromptTurn(turn)
	turn.rpcDone = make(chan struct{})

	if err := a.waitForPromptRPCAfterCancel(turn); !errors.Is(err, ErrTurnCancelNotAcknowledged) {
		t.Fatalf("expected ErrTurnCancelNotAcknowledged, got %v", err)
	}
	if !errors.Is(context.Cause(ctx), ErrTurnCancelNotAcknowledged) {
		t.Fatalf("expected promptCtx cancelled with ErrTurnCancelNotAcknowledged on timeout, got %v",
			context.Cause(ctx))
	}
}

func TestNormalizePromptErrorAfterCancel_MapsTimeoutCanceledRPCToAbandonedPrompt(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(ErrTurnCancelNotAcknowledged)

	err := normalizePromptErrorAfterCancel(ctx, context.Canceled)
	if !errors.Is(err, errPromptAbandonedAfterCancel) {
		t.Fatalf("expected errPromptAbandonedAfterCancel, got %v", err)
	}
}

func TestSerializedPromptOwnsCancelAndReleasesGate(t *testing.T) {
	a := newTestAdapter()
	a.agentID = claudeAgentID
	t.Cleanup(func() { _ = a.Close() })

	_, first := newPromptTurnState(context.Background(), 1)
	if err := a.acquirePromptTurn(context.Background(), first); err != nil {
		t.Fatalf("acquire first prompt: %v", err)
	}
	_, second := newPromptTurnState(context.Background(), 2)
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- a.acquirePromptTurn(context.Background(), second)
	}()
	select {
	case err := <-secondDone:
		t.Fatalf("second prompt acquired before first released: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	cancelled := a.signalPromptTurnAbort()
	if cancelled != first {
		t.Fatalf("cancel targeted %p, want active first prompt %p", cancelled, first)
	}
	select {
	case <-first.abortCh:
	default:
		t.Fatal("active prompt did not receive cancel signal")
	}
	select {
	case <-second.abortCh:
		t.Fatal("queued prompt received cancel signal meant for the active prompt")
	default:
	}

	a.finishPromptTurn(first)
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("second prompt acquire: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued prompt did not acquire after first released")
	}
	a.finishPromptTurn(second)
	_, synthetic := newPromptTurnState(context.Background(), 0)
	acquireCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := a.acquirePromptTurn(acquireCtx, synthetic); err != nil {
		t.Fatalf("synthetic prompt remained blocked after cleanup: %v", err)
	}
	a.finishPromptTurn(synthetic)
}

func TestQueuedPromptOwnershipWaiterUnblocksOnAdapterClose(t *testing.T) {
	a := newTestAdapter()

	_, owner := newPromptTurnState(
		context.Background(), 1,
	)
	if err := a.acquirePromptTurn(
		context.Background(), owner,
	); err != nil {
		t.Fatalf("acquire owner: %v", err)
	}

	waiterDone := make(chan error, 1)
	go func() {
		_, waiter := newPromptTurnState(
			context.Background(), 2,
		)
		waiterDone <- a.acquirePromptTurn(
			context.Background(), waiter,
		)
	}()

	if err := a.Close(); err != nil {
		t.Fatalf("close adapter: %v", err)
	}
	select {
	case err := <-waiterDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued waiter error = %v, want context canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("adapter close leaked queued prompt ownership waiter")
	}
	a.finishPromptTurn(owner)
}

func TestOpenCodeAutomaticCancel(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	a.agentID = openCodeAgentID
	a.sessionID = "native"
	a.nativeGeneration = 1
	started := make(chan string, 1)
	result := make(chan string)
	a.SetAutomaticControl(func(ctx context.Context, id string, generation uint64, mode string) (string, error) {
		if id != "native" || generation != 1 || mode != "interrupt" {
			return "", fmt.Errorf("wrong target")
		}
		started <- mode
		select {
		case r := <-result:
			return r, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	done := make(chan error, 1)
	go func() { done <- a.Cancel(t.Context()) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("returned without proof: %v", err)
	}
	select {
	case err := <-done:
		t.Fatalf("early success: %v", err)
	default:
	}
	result <- "interrupted"
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.Cancel(ctx); err == nil {
		t.Fatal("unconfirmed interrupt accepted")
	}
}
