package process

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/ptyoutput"
)

const passthroughNoticeQueueSize = 8

// SubscribeTerminal keeps a session connection across deliberate PTY replacement.
func (o *PassthroughOwner) SubscribeTerminal(target types.PassthroughTarget) (<-chan []byte, func(), error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.validateTargetLocked(target); err != nil {
		return nil, nil, err
	}
	if len(o.terminalOutputs) >= 8 {
		return nil, nil, errors.New("remote terminal connection limit reached")
	}
	replay, queue, detach, err := o.runner.SubscribeOutput(target.ProcessID)
	if err != nil {
		return nil, nil, err
	}
	id := uuid.NewString()
	terminal := &passthroughTerminalOutput{
		data:    make(chan []byte),
		notices: make(chan []byte, passthroughNoticeQueueSize),
	}
	o.terminalOutputs[id] = terminal
	ctx, cancel := context.WithCancel(o.manager.lifetimeCtx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		o.followTerminal(ctx, id, target, replay, queue, detach, terminal)
	}()
	var once sync.Once
	release := func() {
		once.Do(func() {
			cancel()
			<-done
			o.mu.Lock()
			defer o.mu.Unlock()
			o.closeTerminalLocked(id)
		})
	}
	return terminal.data, release, nil
}

func startTerminalQueueReader(
	ctx context.Context,
	queue *ptyoutput.Queue,
) (<-chan []byte, context.CancelFunc, <-chan struct{}) {
	readerCtx, cancel := context.WithCancel(ctx)
	data := make(chan []byte)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(data)
		for {
			chunk, err := queue.Next(readerCtx)
			if err != nil {
				return
			}
			select {
			case data <- chunk:
			case <-readerCtx.Done():
				return
			}
		}
	}()
	return data, cancel, done
}

func (o *PassthroughOwner) followTerminal(
	ctx context.Context,
	id string,
	target types.PassthroughTarget,
	replay []byte,
	source *ptyoutput.Queue,
	detach func(),
	terminal *passthroughTerminalOutput,
) {
	sourceData, cancelSource, sourceDone := startTerminalQueueReader(ctx, source)
	defer func() {
		cancelSource()
		<-sourceDone
		detach()
		o.mu.Lock()
		o.closeTerminalLocked(id)
		o.mu.Unlock()
	}()
	pendingReplay := replay

	for {
		o.mu.Lock()
		current, wake := o.current.PassthroughTarget, o.wake
		o.mu.Unlock()
		if current != target {
			cancelSource()
			<-sourceDone
			detach()
			target = current
			var next *ptyoutput.Queue
			var release func()
			var err error
			pendingReplay, next, release, err = o.runner.SubscribeOutput(current.ProcessID)
			if err != nil {
				pendingReplay = nil
				sourceData = nil
				cancelSource = func() {}
				sourceDone = closedChannel()
				detach = func() {}
			} else {
				sourceData, cancelSource, sourceDone = startTerminalQueueReader(ctx, next)
				detach = release
			}
			continue
		}
		if len(pendingReplay) > 0 {
			replayData := ptyoutput.StripReplay(pendingReplay)
			pendingReplay = nil
			if len(replayData) > 0 && !sendTerminalData(ctx, terminal, replayData) {
				return
			}
			continue
		}

		select {
		case notice := <-terminal.notices:
			if !sendTerminalNotice(ctx, terminal, notice) {
				return
			}
		default:
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
			continue
		case notice := <-terminal.notices:
			if !sendTerminalNotice(ctx, terminal, notice) {
				return
			}
		case data, ok := <-sourceData:
			if !ok {
				sourceData = nil
				continue
			}
			if !sendTerminalData(ctx, terminal, data) {
				return
			}
		}
	}
}

func closedChannel() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}

func sendTerminalNotice(ctx context.Context, terminal *passthroughTerminalOutput, data []byte) bool {
	select {
	case terminal.data <- data:
		return true
	case <-ctx.Done():
		return false
	}
}

func sendTerminalData(ctx context.Context, terminal *passthroughTerminalOutput, data []byte) bool {
	for {
		select {
		case notice := <-terminal.notices:
			if !sendTerminalNotice(ctx, terminal, notice) {
				return false
			}
		default:
		}
		select {
		case terminal.data <- data:
			return true
		case notice := <-terminal.notices:
			if !sendTerminalNotice(ctx, terminal, notice) {
				return false
			}
		case <-ctx.Done():
			return false
		}
	}
}

func (o *PassthroughOwner) closeTerminalLocked(id string) {
	if terminal, ok := o.terminalOutputs[id]; ok {
		delete(o.terminalOutputs, id)
		close(terminal.data)
	}
}

func (o *PassthroughOwner) TerminalNotice(target types.PassthroughTarget, data []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.validateTargetLocked(target); err != nil {
		return err
	}
	if len(data) > 4096 {
		return errors.New("terminal notice is too long")
	}
	for _, terminal := range o.terminalOutputs {
		select {
		case terminal.notices <- append([]byte(nil), data...):
		default:
		}
	}
	return nil
}
