package llmproxy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

// headerLimitedConn bounds header parsing before http.ReadRequest can buffer an
// attacker-controlled header block. The limit is disabled once headers parse.
type headerLimitedConn struct {
	net.Conn
	limit  int64
	total  atomic.Int64
	active atomic.Bool
}

func (c *headerLimitedConn) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	if n > 0 && c.active.Load() {
		if c.total.Add(int64(n)) > c.limit {
			return n, errTunnelHeaderTooLarge
		}
	}
	return n, err
}

// websocketConn adapts a gorilla websocket to net.Conn for yamux.
type websocketConn struct {
	*websocket.Conn
	reader io.Reader
}

func (c *websocketConn) Read(data []byte) (int, error) {
	for {
		if c.reader == nil {
			_, reader, err := c.NextReader()
			if err != nil {
				return 0, err
			}
			c.reader = reader
		}
		n, err := c.reader.Read(data)
		if errors.Is(err, io.EOF) {
			c.reader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (c *websocketConn) Write(data []byte) (int, error) {
	if err := c.WriteMessage(websocket.BinaryMessage, data); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (c *websocketConn) Close() error { return c.Conn.Close() }

func (c *websocketConn) LocalAddr() net.Addr  { return c.Conn.LocalAddr() }
func (c *websocketConn) RemoteAddr() net.Addr { return c.Conn.RemoteAddr() }
func (c *websocketConn) SetDeadline(t time.Time) error {
	if err := c.Conn.SetReadDeadline(t); err != nil {
		return err
	}
	return c.Conn.SetWriteDeadline(t)
}
func (c *websocketConn) SetReadDeadline(t time.Time) error  { return c.Conn.SetReadDeadline(t) }
func (c *websocketConn) SetWriteDeadline(t time.Time) error { return c.Conn.SetWriteDeadline(t) }

type metricWriter struct {
	io.Writer
	metrics   *Metrics
	provider  llmproxy.Provider
	direction Direction
	activity  *atomic.Int64
	now       func() time.Time
}

func (w *metricWriter) Write(data []byte) (int, error) {
	n, err := w.Writer.Write(data)
	if n > 0 {
		if w.activity != nil && w.now != nil {
			w.activity.Store(w.now().UnixNano())
		}
		if w.metrics != nil {
			w.metrics.AddBytes(w.provider, w.direction, n)
		}
	}
	return n, err
}

type meteredReadCloser struct {
	io.ReadCloser
	metrics   *Metrics
	provider  llmproxy.Provider
	direction Direction
	activity  *atomic.Int64
	now       func() time.Time
}

func (r *meteredReadCloser) Read(data []byte) (int, error) {
	n, err := r.ReadCloser.Read(data)
	if n > 0 {
		if r.activity != nil && r.now != nil {
			r.activity.Store(r.now().UnixNano())
		}
		if r.metrics != nil {
			r.metrics.AddBytes(r.provider, r.direction, n)
		}
	}
	return n, err
}

func watchTunnelActivity(
	ctx context.Context,
	cancel context.CancelFunc,
	activity *atomic.Int64,
	timeout time.Duration,
	now func() time.Time,
) func() {
	interval := timeout / 4
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				if now().Sub(time.Unix(0, activity.Load())) >= timeout {
					cancel()
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

var errBodyTooLarge = errors.New("llm proxy request body too large")

type limitedReadCloser struct {
	io.ReadCloser
	remaining int64
}

func (r *limitedReadCloser) Read(data []byte) (int, error) {
	if r.remaining < 0 {
		return 0, errBodyTooLarge
	}
	if int64(len(data)) > r.remaining+1 {
		data = data[:r.remaining+1]
	}
	n, err := r.ReadCloser.Read(data)
	r.remaining -= int64(n)
	if r.remaining < 0 {
		return n, errBodyTooLarge
	}
	if err == io.EOF && r.remaining < 0 {
		return n, errBodyTooLarge
	}
	return n, err
}

func headerBytes(header http.Header) int {
	total := 0
	for key, values := range header {
		for _, value := range values {
			total += len(key) + len(value) + 4
		}
	}
	return total
}
