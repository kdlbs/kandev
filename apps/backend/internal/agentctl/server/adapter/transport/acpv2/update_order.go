package acpv2

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"sync"
)

// updateSequencer keeps inbound provider callbacks ordered behind the
// session/update notifications the agent sent before them. The SDK dispatches
// notifications through a sequential worker while request callbacks start
// concurrently, so without this barrier a permission request could arrive
// before the running/requires_action state that establishes its ownership.
type updateSequencer struct {
	mu      sync.Mutex
	cond    *sync.Cond
	read    uint64
	handled uint64
	closed  bool
}

func newUpdateSequencer() *updateSequencer {
	seq := &updateSequencer{}
	seq.cond = sync.NewCond(&seq.mu)
	return seq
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
	s.cond.Broadcast()
	s.mu.Unlock()
}

func (s *updateSequencer) waitHandled() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.read
	for s.handled < target && !s.closed {
		s.cond.Wait()
	}
}

func (s *updateSequencer) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
}

type updateOrderingReader struct {
	reader  *bufio.Reader
	order   *updateSequencer
	pending []byte
	err     error
}

func newUpdateOrderingReader(input io.Reader, order *updateSequencer) io.Reader {
	return &updateOrderingReader{reader: bufio.NewReaderSize(input, 64*1024), order: order}
}

func (r *updateOrderingReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		line, err := r.reader.ReadBytes('\n')
		if len(line) > 0 {
			r.gateLine(line)
			r.pending = line
			r.err = err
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

func (r *updateOrderingReader) gateLine(line []byte) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return
	}
	var frame struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if json.Unmarshal(trimmed, &frame) != nil {
		return
	}
	id := bytes.TrimSpace(frame.ID)
	if len(id) > 0 && id[0] != 'n' && frame.Method != "" {
		r.order.waitHandled()
		return
	}
	if len(id) == 0 && frame.Method == "session/update" {
		r.order.noteRead()
	}
}
