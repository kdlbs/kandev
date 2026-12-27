package acpv2

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
)

const (
	// maxUpdateOrderLineBytes matches the SDK's JSON-RPC line bound so the
	// ordering reader never buffers more than the transport itself accepts.
	maxUpdateOrderLineBytes = 64 * 1024 * 1024
	updateOrderWaitTimeout  = 5 * time.Second
)

var (
	errUpdateOrderClosed   = errors.New("ACP v2 connection closed before prior session updates were handled")
	errUpdateOrderTimeout  = errors.New("timed out waiting for prior session updates")
	errUpdateOrderLineSize = errors.New("ACP v2 JSON-RPC line exceeds the transport limit")
)

// updateSequencer keeps inbound provider callbacks ordered behind the
// session/update notifications the agent sent before them. The SDK dispatches
// notifications through a sequential worker while request callbacks start
// concurrently, so without this barrier a permission request could arrive
// before the running/requires_action state that establishes its ownership.
type updateSequencer struct {
	mu      sync.Mutex
	read    uint64
	handled uint64
	closed  bool
	wake    chan struct{}
	done    chan struct{}
	timeout time.Duration
}

func newUpdateSequencer() *updateSequencer {
	return &updateSequencer{
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
		timeout: updateOrderWaitTimeout,
	}
}

func (s *updateSequencer) noteRead() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.read++
	s.mu.Unlock()
}

func (s *updateSequencer) noteHandled() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.handled++
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *updateSequencer) waitHandled() error {
	if s == nil {
		return nil
	}
	timeout := s.timeout
	if timeout <= 0 {
		timeout = updateOrderWaitTimeout
	}
	deadline := time.Now().Add(timeout)
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return errUpdateOrderClosed
		}
		if s.handled >= s.read {
			s.mu.Unlock()
			return nil
		}
		s.mu.Unlock()
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errUpdateOrderTimeout
		}
		timer := time.NewTimer(remaining)
		select {
		case <-s.wake:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-s.done:
			timer.Stop()
			return errUpdateOrderClosed
		case <-timer.C:
			return errUpdateOrderTimeout
		}
	}
}

func (s *updateSequencer) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.done)
	s.mu.Unlock()
}

type updateOrderingReader struct {
	reader       *bufio.Reader
	order        *updateSequencer
	maxLineBytes int
	pending      []byte
	err          error
}

func newUpdateOrderingReader(input io.Reader, order *updateSequencer) io.Reader {
	return &updateOrderingReader{
		reader:       bufio.NewReaderSize(input, 64*1024),
		order:        order,
		maxLineBytes: maxUpdateOrderLineBytes,
	}
}

func (r *updateOrderingReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.err != nil {
			err := r.err
			r.err = nil
			return 0, err
		}
		line, err := r.readLine()
		if len(line) > 0 {
			consume, gateErr := r.gateLine(line)
			if gateErr != nil {
				return 0, gateErr
			}
			r.err = err
			if consume {
				continue
			}
			r.pending = line
			break
		}
		if err != nil {
			r.err = err
			return 0, err
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *updateOrderingReader) readLine() ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.reader.ReadSlice('\n')
		line = append(line, chunk...)
		if r.maxLineBytes > 0 && len(line) > r.maxLineBytes {
			return nil, errUpdateOrderLineSize
		}
		switch {
		case err == nil:
			return line, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && len(line) > 0:
			return line, io.EOF
		default:
			return line, err
		}
	}
}

func (r *updateOrderingReader) gateLine(line []byte) (consume bool, err error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return false, nil
	}
	var frame struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if json.Unmarshal(trimmed, &frame) != nil {
		return false, nil
	}
	id := bytes.TrimSpace(frame.ID)
	notification := len(id) == 0 || bytes.Equal(id, []byte("null"))
	if !notification && frame.Method != "" {
		return false, r.order.waitHandled()
	}
	// The v2 SDK lacks the v1 notification allowlist. Only ignore the
	// advisory itself, keeping requests and protocol errors visible.
	if notification && frame.Version == "2.0" && frame.Method == "auth/status_update" {
		var advisory struct {
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(trimmed, &advisory) == nil && advisory.Result == nil && advisory.Error == nil {
			return true, nil
		}
	}
	if notification && frame.Method == "session/update" {
		// Only count notifications the SDK will dispatch to handleUpdate. A
		// rejected notification never increments handled and must not block
		// every later request.
		var note wire.UpdateSessionNotification
		if json.Unmarshal(frame.Params, &note) == nil {
			r.order.noteRead()
		}
	}
	return false, nil
}
