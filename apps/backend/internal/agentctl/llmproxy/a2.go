package llmproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"go.uber.org/zap"
)

const (
	tunnelAcceptBacklog = 64
	tunnelWindowSize    = 1 << 20
	tunnelWriteTimeout  = 15 * time.Second
	tunnelCloseTimeout  = 10 * time.Second
)

type tunnelState struct {
	id         uint64
	owner      llmproxy.Owner
	generation uint64
	session    *yamux.Session
	conn       *websocket.Conn
}

var tunnelSequence atomic.Uint64

// ServeTunnel upgrades an authenticated control request into the Mode A2
// yamux transport.
func (s *Server) ServeTunnel(w http.ResponseWriter, r *http.Request) {
	s.ServeTunnelWithInvalidation(w, r, nil)
}

// ServeTunnelWithInvalidation ties the tunnel lifetime to the accepted control
// credential generation.
func (s *Server) ServeTunnelWithInvalidation(w http.ResponseWriter, r *http.Request, invalidated <-chan struct{}) {
	owner, generation, ok := tunnelBindingFromHeaders(r)
	if !ok || !s.tunnelBindingMatches(owner, generation) {
		writeAuthRequired(w)
		return
	}
	conn, ok := s.upgradeTunnel(w, r)
	if !ok {
		return
	}
	session, err := yamux.Server(&websocketConn{Conn: conn}, tunnelConfig())
	if err != nil {
		_ = conn.Close()
		return
	}
	state := &tunnelState{owner: owner, generation: generation, session: session, conn: conn}
	if previous := s.replaceTunnel(state, invalidated); previous != nil {
		_ = previous.session.Close()
		_ = previous.conn.Close()
	}
	s.runTunnel(state, invalidated)
}

func (s *Server) tunnelBindingMatches(owner llmproxy.Owner, generation uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.binding != nil &&
		s.binding.binding.Mode == llmproxy.ModeA2 &&
		s.binding.binding.Owner == owner &&
		s.binding.binding.Generation == generation
}

func (s *Server) upgradeTunnel(w http.ResponseWriter, r *http.Request) (*websocket.Conn, bool) {
	upgrader := websocket.Upgrader{
		Subprotocols:     []string{llmproxy.TunnelSubprotocol},
		CheckOrigin:      func(*http.Request) bool { return true },
		HandshakeTimeout: s.limits.DialTimeout,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, false
	}
	if conn.Subprotocol() != llmproxy.TunnelSubprotocol {
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseProtocolError, "llm_proxy.v1 subprotocol required"),
			time.Now().Add(time.Second))
		_ = conn.Close()
		return nil, false
	}
	return conn, true
}

func (s *Server) replaceTunnel(state *tunnelState, invalidated <-chan struct{}) *tunnelState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if invalidated != nil {
		select {
		case <-invalidated:
			_ = state.session.Close()
			_ = state.conn.Close()
			return nil
		default:
		}
	}
	if s.binding == nil || s.binding.binding.Mode != llmproxy.ModeA2 ||
		s.binding.binding.Owner != state.owner ||
		s.binding.binding.Generation != state.generation {
		_ = state.session.Close()
		_ = state.conn.Close()
		return nil
	}
	previous := s.tunnel
	state.id = tunnelSequence.Add(1)
	s.tunnel = state
	return previous
}

func (s *Server) runTunnel(state *tunnelState, invalidated <-chan struct{}) {
	stopInvalidation := make(chan struct{})
	if invalidated != nil {
		go func() {
			select {
			case <-invalidated:
				_ = state.session.Close()
				_ = state.conn.Close()
			case <-stopInvalidation:
			}
		}()
	}
	<-state.session.CloseChan()
	close(stopInvalidation)
	s.mu.Lock()
	if s.tunnel == state {
		s.tunnel = nil
	}
	s.mu.Unlock()
	_ = state.conn.Close()
}

func tunnelConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = tunnelAcceptBacklog
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 10 * time.Second
	cfg.ConnectionWriteTimeout = tunnelWriteTimeout
	cfg.StreamCloseTimeout = tunnelCloseTimeout
	cfg.StreamOpenTimeout = tunnelWriteTimeout
	cfg.MaxStreamWindowSize = tunnelWindowSize
	cfg.LogOutput = io.Discard
	return cfg
}

func tunnelBindingFromHeaders(r *http.Request) (llmproxy.Owner, uint64, bool) {
	generation, err := strconv.ParseUint(r.Header.Get(llmproxy.HeaderCredentialGeneration), 10, 64)
	if err != nil || generation == 0 {
		return llmproxy.Owner{}, 0, false
	}
	harness, err := strconv.ParseUint(r.Header.Get(llmproxy.HeaderHarnessGeneration), 10, 64)
	if err != nil || harness == 0 {
		return llmproxy.Owner{}, 0, false
	}
	owner := llmproxy.Owner{
		SessionID:         r.Header.Get(llmproxy.HeaderSessionID),
		ExecutionID:       r.Header.Get(llmproxy.HeaderExecutionID),
		HarnessGeneration: harness,
	}
	if err := owner.Validate(); err != nil {
		return llmproxy.Owner{}, 0, false
	}
	return owner, generation, true
}

func (s *Server) closeTunnelLocked() {
	if s.tunnel == nil {
		return
	}
	state := s.tunnel
	s.tunnel = nil
	_ = state.session.Close()
	_ = state.conn.Close()
}

// serveHairpin forwards one local request through the current tunnel.
func (s *Server) serveHairpin(w http.ResponseWriter, r *http.Request, route llmproxy.Route, clientCtx context.Context) {
	tunnel := s.currentTunnel()
	if tunnel == nil {
		writeRetryableUnavailable(w)
		return
	}
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	lastActivity := &atomic.Int64{}
	lastActivity.Store(s.now().UnixNano())
	stopWatchdog := s.watchActivity(ctx, cancel, lastActivity)
	defer stopWatchdog()

	response, err := roundTripTunnel(ctx, tunnel, r, s.limits, lastActivity, s.now)
	if err != nil {
		s.writeHairpinRoundTripError(w, clientCtx, ctx, err)
		return
	}
	defer func() { _ = response.Body.Close() }()
	if ctx.Err() != nil {
		s.writeHairpinRoundTripError(w, clientCtx, ctx, ctx.Err())
		return
	}
	if response.StatusCode == http.StatusSwitchingProtocols {
		s.serveHairpinUpgrade(w, response, route.Provider, lastActivity, s.now)
		return
	}
	response.Body = &countingReadCloser{
		ReadCloser: response.Body,
		provider:   route.Provider,
		direction:  DirectionResponse,
		activity:   lastActivity,
		now:        s.now,
	}
	copyResponse(w, response, route.Provider, s.metrics)
}

func (s *Server) writeHairpinRoundTripError(w http.ResponseWriter, clientCtx, requestCtx context.Context, err error) {
	if clientCtx.Err() != nil {
		return
	}
	if errors.Is(context.Cause(requestCtx), errProxyWatchdog) {
		http.Error(w, "upstream timeout", http.StatusGatewayTimeout)
		return
	}
	if requestCtx.Err() != nil || errors.Is(err, context.Canceled) {
		writeAuthRequired(w)
		return
	}
	s.log.Debug("llm proxy hairpin request failed", zap.Error(err))
	writeRetryableUnavailable(w)
}

func (s *Server) currentTunnel() *tunnelState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.binding == nil || s.binding.binding.Mode != llmproxy.ModeA2 {
		return nil
	}
	return s.tunnel
}

func roundTripTunnel(
	ctx context.Context,
	tunnel *tunnelState,
	r *http.Request,
	limits Limits,
	lastActivity *atomic.Int64,
	now func() time.Time,
) (*http.Response, error) {
	stream, err := openTunnelStream(tunnel.session, limits.DialTimeout)
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = stream.Close() })
	request := r.Clone(ctx)
	stripInboundProxyHeaders(request.Header)
	if request.Body != nil {
		request.Body = &activityReadCloser{ReadCloser: request.Body, activity: lastActivity, now: now}
	}
	request.RequestURI = ""
	request.URL.Scheme = "http"
	request.URL.Host = "llm-proxy"
	request.Host = "llm-proxy"
	request.Close = true
	if err := request.Write(&writeDeadlineConn{Conn: stream, timeout: limits.InactivityTimeout}); err != nil {
		_ = stream.Close()
		return nil, fmt.Errorf("write tunnel request: %w", err)
	}
	reader := bufio.NewReader(stream)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		_ = stream.Close()
		return nil, fmt.Errorf("read tunnel response: %w", err)
	}
	if response.StatusCode == http.StatusSwitchingProtocols {
		response.Body = &tunnelResponseBody{Reader: reader, stream: stream, response: response, timeout: limits.InactivityTimeout}
	} else {
		response.Body = &streamClosingBody{ReadCloser: response.Body, stream: stream, deadline: limits.InactivityTimeout}
	}
	return response, nil
}

// writeDeadlineConn refreshes the write deadline for every chunk so a slow but
// active upload is not bounded by a single absolute deadline for the request.
type writeDeadlineConn struct {
	net.Conn
	timeout time.Duration
}

func (c *writeDeadlineConn) Write(data []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(c.timeout))
	return c.Conn.Write(data)
}

func openTunnelStream(session *yamux.Session, timeout time.Duration) (net.Conn, error) {
	type result struct {
		stream net.Conn
		err    error
	}
	resultCh := make(chan result, 1)
	go func() {
		stream, err := session.OpenStream()
		resultCh <- result{stream: stream, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	drain := func() {
		result := <-resultCh
		if stream, ok := result.stream.(*yamux.Stream); ok {
			if stream != nil {
				_ = stream.Close()
			}
			return
		}
		if result.stream != nil {
			_ = result.stream.Close()
		}
	}
	select {
	case <-session.CloseChan():
		go drain()
		return nil, ErrNoTunnel
	case result := <-resultCh:
		return result.stream, result.err
	case <-timer.C:
		go drain()
		return nil, fmt.Errorf("open tunnel stream: %w", context.DeadlineExceeded)
	}
}

type activityReadCloser struct {
	io.ReadCloser
	activity *atomic.Int64
	now      func() time.Time
}

func (r *activityReadCloser) Read(data []byte) (int, error) {
	n, err := r.ReadCloser.Read(data)
	if n > 0 && r.activity != nil && r.now != nil {
		r.activity.Store(r.now().UnixNano())
	}
	return n, err
}

type streamClosingBody struct {
	io.ReadCloser
	stream   net.Conn
	deadline time.Duration
}

func (b *streamClosingBody) Read(data []byte) (int, error) {
	if b.deadline > 0 {
		_ = b.stream.SetReadDeadline(time.Now().Add(b.deadline))
	}
	return b.ReadCloser.Read(data)
}

func (b *streamClosingBody) Close() error {
	return errors.Join(b.ReadCloser.Close(), b.stream.Close())
}

type tunnelResponseBody struct {
	Reader   *bufio.Reader
	stream   net.Conn
	response *http.Response
	timeout  time.Duration
	once     sync.Once
}

func (b *tunnelResponseBody) Read(data []byte) (int, error) {
	if b.stream != nil {
		_ = b.stream.SetReadDeadline(time.Now().Add(b.timeout))
	}
	n, err := b.Reader.Read(data)
	if err != nil && errors.Is(err, io.EOF) {
		_ = b.Close()
	}
	return n, err
}

func (b *tunnelResponseBody) Write(data []byte) (int, error) {
	if b.stream == nil {
		return 0, io.ErrClosedPipe
	}
	_ = b.stream.SetWriteDeadline(time.Now().Add(b.timeout))
	return b.stream.Write(data)
}

func (b *tunnelResponseBody) Close() error {
	var err error
	b.once.Do(func() {
		if b.stream != nil {
			err = b.stream.Close()
		}
	})
	return err
}

func copyResponse(w http.ResponseWriter, response *http.Response, provider llmproxy.Provider, metrics *Metrics) {
	for key, values := range response.Header {
		if isHopByHop(key) {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	controller := http.NewResponseController(w)
	buffer := make([]byte, 32<<10)
	for {
		n, err := response.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
				return
			}
			_ = controller.Flush()
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				panic(http.ErrAbortHandler)
			}
			return
		}
	}
}

func (s *Server) serveHairpinUpgrade(
	w http.ResponseWriter,
	response *http.Response,
	provider llmproxy.Provider,
	activity *atomic.Int64,
	now func() time.Time,
) {
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "upgrade unavailable", http.StatusInternalServerError)
		return
	}
	localConn, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = localConn.Close() }()
	if _, err := fmt.Fprintf(buffered, "HTTP/1.1 101 Switching Protocols\r\n"); err != nil {
		return
	}
	for key, values := range response.Header {
		for _, value := range values {
			if _, err := fmt.Fprintf(buffered, "%s: %s\r\n", key, value); err != nil {
				return
			}
		}
	}
	if _, err := buffered.WriteString("\r\n"); err != nil {
		return
	}
	if err := buffered.Flush(); err != nil {
		return
	}
	upstream, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		return
	}
	pipeBidirectional(localConn, upstream, s.metrics, provider, activity, now)
}

func pipeBidirectional(
	local net.Conn,
	upstream io.ReadWriteCloser,
	metrics *Metrics,
	provider llmproxy.Provider,
	activity *atomic.Int64,
	now func() time.Time,
) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		copyTunnelDirection(upstream, local, metrics, provider, DirectionRequest, activity, now)
		_ = upstream.Close()
	}()
	go func() {
		defer wg.Done()
		copyTunnelDirection(local, upstream, metrics, provider, DirectionResponse, activity, now)
		_ = local.Close()
	}()
	wg.Wait()
}

func copyTunnelDirection(
	dst io.Writer,
	src io.Reader,
	metrics *Metrics,
	provider llmproxy.Provider,
	direction Direction,
	activity *atomic.Int64,
	now func() time.Time,
) {
	buffer := make([]byte, 32<<10)
	for {
		n, err := src.Read(buffer)
		if n > 0 {
			if activity != nil {
				activity.Store(now().UnixNano())
			}
			metrics.AddBytes(provider, direction, n)
			if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func writeRetryableUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, `{"code":"unavailable"}`)
}

func isHopByHop(header string) bool {
	switch http.CanonicalHeaderKey(header) {
	case "Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	default:
		return false
	}
}

// websocketConn adapts a gorilla websocket to net.Conn for yamux.
type websocketConn struct {
	*websocket.Conn
	reader io.Reader
}

func (c *websocketConn) Read(data []byte) (int, error) {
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
		if n == 0 {
			return c.Read(data)
		}
	}
	return n, err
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
