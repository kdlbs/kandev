package remotemachines

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
)

const (
	sendBuffer   = 8
	writeTimeout = 5 * time.Second
)

// Hub holds this process's machine control connections. State changes reach
// it through the event bus, so a decision on any backend process is enforced
// by the process that holds the connection.
type Hub struct {
	svc       *Service
	mu        sync.Mutex
	conns     map[string]*machineConn
	afterFunc func(time.Duration, func()) func() bool
}

func newHub(svc *Service) *Hub {
	return &Hub{svc: svc, conns: map[string]*machineConn{}, afterFunc: func(d time.Duration, fn func()) func() bool {
		return time.AfterFunc(d, fn).Stop
	}}
}

// machineConn is one authenticated connection. Only its writer goroutine
// writes to the socket after the handshake.
type machineConn struct {
	machineID string
	ws        *websocket.Conn
	send      chan wire.Frame
	done      chan struct{}
	closeOnce sync.Once
	closeCode int
	stopTimer func() bool
}

func newMachineConn(machineID string, ws *websocket.Conn) *machineConn {
	return &machineConn{machineID: machineID, ws: ws, send: make(chan wire.Frame, sendBuffer), done: make(chan struct{})}
}

// close asks the writer to send a close frame and release the socket.
func (c *machineConn) close(code int) {
	c.closeOnce.Do(func() {
		c.closeCode = code
		if c.stopTimer != nil {
			c.stopTimer()
		}
		close(c.done)
	})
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

// refresh re-reads a machine and enforces its state on a held connection.
func (h *Hub) refresh(ctx context.Context, machineID string) {
	c := h.current(machineID)
	if c == nil {
		return
	}
	state, err := h.svc.liveState(ctx, machineID)
	if err != nil {
		h.svc.log.Warn("remote machine refresh failed", zap.String("machine_id", machineID), zap.Error(err))
		return
	}
	h.apply(c, state)
}

// apply sends a state to a connection and closes it on a terminal state.
func (h *Hub) apply(c *machineConn, state string) {
	c.enqueue(wire.Frame{Type: wire.FrameState, State: state})
	if wire.IsTerminalState(state) {
		h.detach(c)
		c.close(wire.CloseRejected)
	}
}

// handleStateEvent accepts both the in-process payload and the JSON map that
// a NATS bus delivers.
func (h *Hub) handleStateEvent(ctx context.Context, data any) {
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
	if payload.MachineID != "" {
		h.refresh(ctx, payload.MachineID)
	}
}
