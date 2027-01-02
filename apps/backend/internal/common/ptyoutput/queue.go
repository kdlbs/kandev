package ptyoutput

import (
	"context"
	"io"
	"sync"
)

const (
	maxBacklogBytes          = 4 << 20
	retainAfterOverflowBytes = 2 << 20
	maxReadBytes             = 64 << 10
	// maxResumeScanBytes limits the output given up for a clean starting point.
	maxResumeScanBytes = 64 << 10
)

var overflowReset = []byte{0x18, 0x1b, '[', '0', 'm'}

// Queue bounds pending PTY output for one viewer without slowing its producer.
type Queue struct {
	// OnDrop reports the bytes lost by each overflow. Set it before the first Push.
	OnDrop func(bytes int)

	mu     sync.Mutex
	ready  chan struct{}
	buffer []byte
	closed bool
}

func NewQueue() *Queue {
	return &Queue{ready: make(chan struct{}, 1)}
}

// Push copies output into the queue. On overflow, it keeps a recent suffix
// beginning at a terminal-safe boundary and signals a terminal reset first.
func (q *Queue) Push(data []byte) {
	if len(data) == 0 {
		return
	}

	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	if len(q.buffer)+len(data) <= maxBacklogBytes {
		q.buffer = append(q.buffer, data...)
		q.mu.Unlock()
		q.signal()
		return
	}

	retained := make([]byte, 0, retainAfterOverflowBytes)
	if len(data) >= retainAfterOverflowBytes {
		retained = append(retained, data[len(data)-retainAfterOverflowBytes:]...)
	} else {
		keep := retainAfterOverflowBytes - len(data)
		if keep > len(q.buffer) {
			keep = len(q.buffer)
		}
		retained = append(retained, q.buffer[len(q.buffer)-keep:]...)
		retained = append(retained, data...)
	}

	start := safeResumeOffset(retained)
	dropped := len(q.buffer) + len(data) - len(retained) + start
	q.buffer = append(q.buffer[:0], overflowReset...)
	q.buffer = append(q.buffer, retained[start:]...)
	q.mu.Unlock()
	q.signal()
	if q.OnDrop != nil {
		q.OnDrop(dropped)
	}
}

// Next returns up to 64 KiB, joining queued writes when possible. Closing a
// queue drains its pending bytes before Next returns io.EOF.
func (q *Queue) Next(ctx context.Context) ([]byte, error) {
	for {
		q.mu.Lock()
		if len(q.buffer) > 0 {
			size := min(len(q.buffer), maxReadBytes)
			data := append([]byte(nil), q.buffer[:size]...)
			q.buffer = q.buffer[size:]
			if len(q.buffer) == 0 {
				q.buffer = nil
			}
			q.mu.Unlock()
			return data, nil
		}
		if q.closed {
			q.mu.Unlock()
			return nil, io.EOF
		}
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-q.ready:
		}
	}
}

func (q *Queue) Close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.mu.Unlock()
	q.signal()
}

func (q *Queue) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

func safeResumeOffset(data []byte) int {
	scan := data[:min(len(data), maxResumeScanBytes)]
	for i, value := range scan {
		if value == '\n' {
			return i + 1
		}
		if value == '\r' {
			if i+1 < len(data) && data[i+1] == '\n' {
				return i + 2
			}
			return i + 1
		}
	}
	for i, value := range scan {
		if value == 0x1b {
			return i
		}
	}
	for i, value := range scan {
		if value&0xc0 != 0x80 {
			return i
		}
	}
	return 0
}
