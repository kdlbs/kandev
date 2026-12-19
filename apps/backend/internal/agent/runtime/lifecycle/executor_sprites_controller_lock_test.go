package lifecycle

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestRecoverSpriteControllerForResumeCancelsWhileWaiting(t *testing.T) {
	locks := newSpriteControllerLocks()
	releaseRaw, err := locks.lock(context.Background(), "sprite-a")
	if err != nil {
		t.Fatal(err)
	}
	var releaseOnce sync.Once
	releaseOwner := func() { releaseOnce.Do(releaseRaw) }
	t.Cleanup(releaseOwner)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		result <- recoverSpriteControllerForResume(ctx, locks, "sprite-a", "managed",
			func(context.Context) (spriteControllerProbeResult, error) {
				return spriteControllerProbeAbsent, nil
			}, nil, nil)
	}()
	<-started
	<-ctx.Done()

	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("waiting recovery error = %v, want deadline exceeded", err)
		}
	case <-time.After(150 * time.Millisecond):
		releaseOwner()
		t.Fatalf("same-Sprite recovery remained blocked after its deadline; released owner result: %v", <-result)
	}

	if err := recoverSpriteControllerForResume(context.Background(), locks, "sprite-b", "managed",
		func(context.Context) (spriteControllerProbeResult, error) {
			return spriteControllerProbeHealthy, nil
		}, nil, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("independent Sprite recovery: %v", err)
	}
	releaseOwner()
	if err := recoverSpriteControllerForResume(context.Background(), locks, "sprite-a", "managed",
		func(context.Context) (spriteControllerProbeResult, error) {
			return spriteControllerProbeHealthy, nil
		}, nil, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("same-Sprite recovery after owner release: %v", err)
	}
}
