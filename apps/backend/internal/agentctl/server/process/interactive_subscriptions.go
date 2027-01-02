package process

import (
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/ptyoutput"
	"go.uber.org/zap"
)

// SubscribeOutput captures replay and subscribes under the same output lock.
func (r *InteractiveRunner) SubscribeOutput(processID string) ([]byte, *ptyoutput.Queue, func(), error) {
	proc, ok := r.get(processID)
	if !ok {
		return nil, nil, nil, fmt.Errorf("process not found")
	}
	queue := ptyoutput.NewQueue()
	queue.OnDrop = func(bytes int) {
		r.logger.Debug("terminal viewer fell behind, dropped oldest output",
			zap.String("process_id", processID), zap.Int("bytes", bytes))
	}
	proc.outputMu.Lock()
	var replay []byte
	for _, chunk := range proc.buffer.snapshot() {
		replay = append(replay, chunk.Data...)
	}
	id := uuid.NewString()
	select {
	case <-proc.outputDone:
		queue.Close()
	default:
		proc.outputSubscribers[id] = queue
	}
	proc.outputMu.Unlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			proc.outputMu.Lock()
			if subscribed, ok := proc.outputSubscribers[id]; ok {
				delete(proc.outputSubscribers, id)
				subscribed.Close()
			}
			proc.outputMu.Unlock()
		})
	}
	return replay, queue, release, nil
}

func (r *InteractiveRunner) HasOutputSubscribers(processID string) bool {
	proc, ok := r.get(processID)
	if !ok {
		return false
	}
	proc.outputMu.Lock()
	defer proc.outputMu.Unlock()
	return len(proc.outputSubscribers) > 0
}

func (r *InteractiveRunner) bufferAndPublishOutput(proc *interactiveProcess, chunk ProcessOutputChunk, data []byte) {
	proc.outputMu.Lock()
	defer proc.outputMu.Unlock()
	proc.buffer.append(chunk)
	for _, queue := range proc.outputSubscribers {
		queue.Push(data)
	}
}

func (r *InteractiveRunner) closeOutputSubscriptions(proc *interactiveProcess) {
	proc.outputMu.Lock()
	defer proc.outputMu.Unlock()
	for id, queue := range proc.outputSubscribers {
		delete(proc.outputSubscribers, id)
		queue.Close()
	}
}

func (r *InteractiveRunner) outputFinished(processID string) bool {
	proc, ok := r.get(processID)
	if !ok {
		return true
	}
	select {
	case <-proc.outputDone:
		return true
	default:
		return false
	}
}
