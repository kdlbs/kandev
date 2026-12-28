package remotemachines

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

const (
	sendBuffer   = 8
	writeTimeout = 5 * time.Second
	// defaultReconcileEvery bounds how long a held connection can outlive a
	// decision whose event was lost; revocation must close it within five
	// seconds.
	defaultReconcileEvery = 2 * time.Second
)

// Hub holds this process's machine control connections. State events reach it
// through the event bus, so a decision on any backend process is enforced by
// the process that holds the connection; each connection also re-reads its
// machine periodically in case an event is lost.
type Hub struct {
	svc            *Service
	mu             sync.Mutex
	conns          map[string]*machineConn
	reconcileEvery time.Duration
}

func newHub(svc *Service) *Hub {
	return &Hub{svc: svc, conns: map[string]*machineConn{}, reconcileEvery: defaultReconcileEvery}
}

// machineConn is one authenticated connection. Its writer goroutine owns
// socket writes, and its reconciler goroutine owns every state decision.
type machineConn struct {
	machineID string
	sessionID string
	ws        *websocket.Conn
	send      chan wire.Frame
	wake      chan struct{}
	beat      atomic.Bool
	done      chan struct{}
	closeOnce sync.Once
	closeCode int
}

func newMachineConn(machineID string, ws *websocket.Conn) *machineConn {
	return &machineConn{
		machineID: machineID, sessionID: uuid.NewString(), ws: ws,
		send: make(chan wire.Frame, sendBuffer), wake: make(chan struct{}, 1), done: make(chan struct{}),
	}
}

// close asks the writer to send a close frame and release the socket.
func (c *machineConn) close(code int) {
	c.closeOnce.Do(func() {
		c.closeCode = code
		close(c.done)
	})
}

// poke asks the reconciler to re-read the machine; wakes coalesce.
func (c *machineConn) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// heartbeat records a helper heartbeat for the reconciler to persist and answer.
func (c *machineConn) heartbeat() {
	c.beat.Store(true)
	c.poke()
}

// enqueue drops frames for a closing or stalled connection; the helper
// reconciles on reconnect because the server always sends the current state.
func (c *machineConn) enqueue(frame wire.Frame) {
	select {
	case <-c.done:
	case c.send <- frame:
	default:
		c.close(websocket.CloseTryAgainLater)
	}
}

// writeLoop owns socket writes until the connection closes.
func (c *machineConn) writeLoop() {
	for {
		select {
		case frame := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.ws.WriteJSON(frame); err != nil {
				c.close(websocket.CloseAbnormalClosure)
			}
		case <-c.done:
			c.drain()
			message := websocket.FormatCloseMessage(c.closeCode, "")
			_ = c.ws.WriteControl(websocket.CloseMessage, message, time.Now().Add(writeTimeout))
			_ = c.ws.Close()
			return
		}
	}
}

// drain flushes frames queued before the close, such as the terminal state.
func (c *machineConn) drain() {
	for {
		select {
		case frame := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if c.ws.WriteJSON(frame) != nil {
				return
			}
		default:
			return
		}
	}
}

// attach registers a connection, replacing any older one for the machine.
func (h *Hub) attach(c *machineConn) {
	h.mu.Lock()
	old := h.conns[c.machineID]
	h.conns[c.machineID] = c
	h.mu.Unlock()
	if old != nil {
		old.close(wire.CloseReplaced)
	}
}

// detach removes a connection and reports whether it was still current.
func (h *Hub) detach(c *machineConn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[c.machineID] != c {
		return false
	}
	delete(h.conns, c.machineID)
	return true
}

func (h *Hub) current(machineID string) *machineConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[machineID]
}

// CloseAll closes every connection held by this process, as on shutdown.
func (h *Hub) CloseAll() {
	h.mu.Lock()
	conns := h.conns
	h.conns = map[string]*machineConn{}
	h.mu.Unlock()
	for _, c := range conns {
		c.close(websocket.CloseGoingAway)
	}
}

// handleStateEvent accepts both the in-process payload and the JSON map that
// a NATS bus delivers.
func (h *Hub) handleStateEvent(_ context.Context, data any) {
	var payload StatePayload
	switch v := data.(type) {
	case StatePayload:
		payload = v
	default:
		raw, err := json.Marshal(v)
		if err != nil || json.Unmarshal(raw, &payload) != nil {
			return
		}
	}
	if c := h.current(payload.MachineID); c != nil {
		c.poke()
	}
}
