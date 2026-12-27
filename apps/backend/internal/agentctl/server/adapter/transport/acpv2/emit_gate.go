package acpv2

import (
	"context"
	"sync"
)

// emitGate serializes exclusive delivery-fence admission against concurrent
// update emitters. Unlike sync.RWMutex, waiting for exclusive admission can be
// cancelled by the caller or adapter shutdown.
type emitGate struct {
	mu             sync.Mutex
	readers        int
	writer         bool
	waitingWriters int
	changed        chan struct{}
}

func (g *emitGate) changedLocked() chan struct{} {
	if g.changed == nil {
		g.changed = make(chan struct{})
	}
	return g.changed
}

func (g *emitGate) notifyLocked() {
	if g.changed != nil {
		close(g.changed)
	}
	g.changed = make(chan struct{})
}

func (g *emitGate) TryLock() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.writer || g.readers > 0 {
		return false
	}
	g.writer = true
	return true
}

func (g *emitGate) Lock() {
	g.mu.Lock()
	g.waitingWriters++
	for g.writer || g.readers > 0 {
		wait := g.changedLocked()
		g.mu.Unlock()
		<-wait
		g.mu.Lock()
	}
	g.waitingWriters--
	g.writer = true
	g.mu.Unlock()
}

func (g *emitGate) lockCancellable(ctx, stop context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := stop.Err(); err != nil {
		return err
	}
	g.mu.Lock()
	if g.writer || g.readers > 0 {
		g.waitingWriters++
		for g.writer || g.readers > 0 {
			wait := g.changedLocked()
			g.mu.Unlock()
			select {
			case <-wait:
			case <-ctx.Done():
				g.cancelWaitingWriter()
				return ctx.Err()
			case <-stop.Done():
				g.cancelWaitingWriter()
				return stop.Err()
			}
			g.mu.Lock()
		}
		g.waitingWriters--
		if g.waitingWriters == 0 {
			g.notifyLocked()
		}
	}
	g.writer = true
	g.mu.Unlock()
	return nil
}

func (g *emitGate) cancelWaitingWriter() {
	g.mu.Lock()
	g.waitingWriters--
	if g.waitingWriters == 0 {
		g.notifyLocked()
	}
	g.mu.Unlock()
}

func (g *emitGate) Unlock() {
	g.mu.Lock()
	if !g.writer {
		g.mu.Unlock()
		panic("acpv2: unlock of unheld emit gate")
	}
	g.writer = false
	g.notifyLocked()
	g.mu.Unlock()
}

func (g *emitGate) RLock() {
	g.mu.Lock()
	for g.writer || g.waitingWriters > 0 {
		wait := g.changedLocked()
		g.mu.Unlock()
		<-wait
		g.mu.Lock()
	}
	g.readers++
	g.mu.Unlock()
}

func (g *emitGate) RUnlock() {
	g.mu.Lock()
	if g.readers <= 0 {
		g.mu.Unlock()
		panic("acpv2: runlock of unheld emit gate")
	}
	g.readers--
	if g.readers == 0 {
		g.notifyLocked()
	}
	g.mu.Unlock()
}
