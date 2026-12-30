package process

import (
	"context"
	"sync"
)

// deliveryTerminalLock orders a submission's terminal decision with a user
// cancellation. Unlike sync.Mutex, a waiter gives up when its context ends, so a
// cancel request cannot hang behind a terminal that waits on storage. The zero
// value is unlocked.
type deliveryTerminalLock struct {
	once sync.Once
	held chan struct{}
}

func (l *deliveryTerminalLock) acquire(ctx context.Context) error {
	l.once.Do(func() { l.held = make(chan struct{}, 1) })
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.held <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *deliveryTerminalLock) release() {
	<-l.held
}
