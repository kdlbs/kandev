package lifecycle

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecoverSpriteControllerForResumeCancelsWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		locks := newSpriteControllerLocks()
		firstHealthEntered := make(chan struct{})
		releaseFirstHealth := make(chan struct{})
		var releaseOnce sync.Once
		releaseFirst := func() { releaseOnce.Do(func() { close(releaseFirstHealth) }) }
		t.Cleanup(releaseFirst)

		firstResult := make(chan error, 1)
		go func() {
			firstResult <- recoverSpriteControllerForResume(
				context.Background(), locks, "sprite-a", "managed",
				func(context.Context) (spriteControllerProbeResult, error) {
					return spriteControllerProbeAbsent, nil
				},
				func(context.Context) error { return nil },
				func(context.Context) error {
					close(firstHealthEntered)
					<-releaseFirstHealth
					return nil
				},
			)
		}()
		<-firstHealthEntered

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		secondProbeCalled := make(chan struct{}, 1)
		secondResult := make(chan error, 1)
		go func() {
			secondResult <- recoverSpriteControllerForResume(
				ctx, locks, "sprite-a", "managed",
				func(context.Context) (spriteControllerProbeResult, error) {
					secondProbeCalled <- struct{}{}
					return spriteControllerProbeHealthy, nil
				}, nil, nil,
			)
		}()

		// The waiter is registered while the first recovery remains in health verification.
		synctest.Wait()
		<-ctx.Done()
		synctest.Wait()
		select {
		case err := <-secondResult:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("waiting recovery error = %v, want deadline exceeded", err)
			}
		default:
			releaseFirst()
			synctest.Wait()
			t.Fatal("same-Sprite recovery remained blocked after its deadline")
		}
		select {
		case <-secondProbeCalled:
			t.Fatal("cancelled waiter probed the Sprite after the first owner")
		default:
		}
		select {
		case err := <-firstResult:
			t.Fatalf("first owner left health verification before release: %v", err)
		default:
		}

		if err := recoverSpriteControllerForResume(context.Background(), locks, "sprite-b", "managed",
			func(context.Context) (spriteControllerProbeResult, error) {
				return spriteControllerProbeHealthy, nil
			}, nil, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("independent Sprite recovery: %v", err)
		}

		releaseFirst()
		if err := <-firstResult; err != nil {
			t.Fatalf("first recovery: %v", err)
		}
		if err := recoverSpriteControllerForResume(context.Background(), locks, "sprite-a", "managed",
			func(context.Context) (spriteControllerProbeResult, error) {
				return spriteControllerProbeHealthy, nil
			}, nil, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("same-Sprite recovery after owner release: %v", err)
		}
	})
}

func TestSpriteHealthCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		start := time.Now()
		// An unknown backend rejects the probe locally, leaving the retry timer pending.
		err := (&SpritesExecutor{}).waitForHealth(ctx, nil, "", "")
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 100*time.Millisecond {
			t.Fatalf("health check returned %v after %v", err, time.Since(start))
		}
	})
}
