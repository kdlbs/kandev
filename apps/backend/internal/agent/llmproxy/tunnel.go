package llmproxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"go.uber.org/zap"
)

const (
	tunnelAcceptBacklog  = 64
	tunnelWindowSize     = 1 << 20
	tunnelWriteTimeout   = 15 * time.Second
	tunnelCloseTimeout   = 10 * time.Second
	tunnelMaxStreams     = 8
	tunnelMaxHeaderBytes = 32 << 10
	tunnelMaxBodyBytes   = 32 << 20
	tunnelDialTimeout    = 10 * time.Second
	tunnelHeaderTimeout  = 60 * time.Second
	tunnelIdleTimeout    = 2 * time.Minute
)

// TunnelDialer opens the authenticated Mode A2 control tunnel on one instance.
type TunnelDialer interface {
	DialLLMProxyTunnel(ctx context.Context, owner llmproxy.Owner, generation uint64) (*websocket.Conn, error)
}

// TunnelLimits bounds Mode A2 streams. Tests inject smaller values.
type TunnelLimits struct {
	MaxStreams            int
	MaxHeaderBytes        int64
	MaxBodyBytes          int64
	DialTimeout           time.Duration
	TLSHandshakeTimeout   time.Duration
	ResponseHeaderTimeout time.Duration
	InactivityTimeout     time.Duration
}

// DefaultTunnelLimits returns the production bounds.
func DefaultTunnelLimits() TunnelLimits {
	return TunnelLimits{
		MaxStreams:            tunnelMaxStreams,
		MaxHeaderBytes:        tunnelMaxHeaderBytes,
		MaxBodyBytes:          tunnelMaxBodyBytes,
		DialTimeout:           tunnelDialTimeout,
		TLSHandshakeTimeout:   tunnelDialTimeout,
		ResponseHeaderTimeout: tunnelHeaderTimeout,
		InactivityTimeout:     tunnelIdleTimeout,
	}
}

func (l TunnelLimits) normalized() TunnelLimits {
	defaults := DefaultTunnelLimits()
	if l.MaxStreams <= 0 {
		l.MaxStreams = defaults.MaxStreams
	}
	if l.MaxHeaderBytes <= 0 {
		l.MaxHeaderBytes = defaults.MaxHeaderBytes
	}
	if l.MaxBodyBytes <= 0 {
		l.MaxBodyBytes = defaults.MaxBodyBytes
	}
	if l.DialTimeout <= 0 {
		l.DialTimeout = defaults.DialTimeout
	}
	if l.TLSHandshakeTimeout <= 0 {
		l.TLSHandshakeTimeout = defaults.TLSHandshakeTimeout
	}
	if l.ResponseHeaderTimeout <= 0 {
		l.ResponseHeaderTimeout = defaults.ResponseHeaderTimeout
	}
	if l.InactivityTimeout <= 0 {
		l.InactivityTimeout = defaults.InactivityTimeout
	}
	return l
}

type brokerTunnel struct {
	owner          llmproxy.Owner
	generation     uint64
	dialer         TunnelDialer
	evidence       PeerEvidence
	stopRequested  atomic.Bool
	instanceID     string
	actorUserID    string
	actorRole      string
	actorSynthetic bool
	session        *yamux.Session
	conn           *websocket.Conn
	limits         TunnelLimits
	metrics        *Metrics

	mu      sync.Mutex
	active  int
	streams map[net.Conn]struct{}
	closed  bool
	cancel  context.CancelFunc
}

func (t *brokerTunnel) admit(stream net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.active >= t.limits.MaxStreams {
		return false
	}
	if t.streams == nil {
		t.streams = make(map[net.Conn]struct{})
	}
	t.active++
	t.streams[stream] = struct{}{}
	return true
}

func (t *brokerTunnel) release(stream net.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.streams[stream]; !ok {
		return
	}
	delete(t.streams, stream)
	t.active--
}

func (t *brokerTunnel) close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	streams := make([]net.Conn, 0, len(t.streams))
	for stream := range t.streams {
		streams = append(streams, stream)
	}
	cancel := t.cancel
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	_ = t.session.Close()
	_ = t.conn.Close()
	for _, stream := range streams {
		_ = stream.Close()
	}
}

// TunnelConfig configures Mode A2 behavior.
type TunnelConfig struct {
	Limits    TunnelLimits
	TLSConfig *tls.Config
}

// SetTunnelConfig replaces the Mode A2 tunnel configuration before use.
func (b *Broker) SetTunnelConfig(cfg TunnelConfig) {
	b.tunnelsMu.Lock()
	defer b.tunnelsMu.Unlock()
	b.tunnelLimits = cfg.Limits.normalized()
	b.tunnelTLS = cfg.TLSConfig
}

// StartTunnel reauthorizes the owner, opens the dedicated WebSocket, and
// serves logical streams until the transport closes or the owner is revoked.
func (b *Broker) StartTunnel(
	ctx context.Context,
	evidence PeerEvidence,
	dialer TunnelDialer,
) error {
	if dialer == nil {
		return fmt.Errorf("%w: tunnel dialer is unavailable", ErrUnavailable)
	}
	_, _, record, err := b.loadAuthorizedRecord(ctx, evidence, false)
	if err != nil {
		return err
	}
	if !record.Installed || record.Mode != llmproxy.ModeA2 || record.Owner != evidence.Owner {
		return fmt.Errorf("%w: mode a2 binding is not installed", ErrAuthRequired)
	}
	if record.RevokedThrough >= record.Generation {
		return fmt.Errorf("%w: binding is revoked", ErrAuthRequired)
	}
	conn, err := dialer.DialLLMProxyTunnel(ctx, evidence.Owner, record.Generation)
	if err != nil {
		return fmt.Errorf("%w: dial control tunnel: %v", ErrUnavailable, err)
	}
	if conn.Subprotocol() != llmproxy.TunnelSubprotocol {
		_ = conn.Close()
		return fmt.Errorf("%w: control tunnel subprotocol is missing", ErrUnavailable)
	}
	session, err := yamux.Client(&websocketConn{Conn: conn}, tunnelYamuxConfig())
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("%w: start control multiplexer: %v", ErrUnavailable, err)
	}
	tunnelCtx, cancel := context.WithCancel(context.Background())
	tunnel := &brokerTunnel{
		owner:          evidence.Owner,
		generation:     record.Generation,
		instanceID:     evidence.InstanceID,
		actorUserID:    evidence.ActorUserID,
		actorRole:      evidence.ActorRole,
		actorSynthetic: evidence.ActorSynthetic,
		session:        session,
		conn:           conn,
		limits:         b.tunnelLimits,
		metrics:        b.metrics,
		cancel:         cancel,
	}

	tunnel.dialer = dialer
	tunnel.evidence = evidence
	b.tunnelsMu.Lock()
	if previous := b.tunnels[evidence.Owner]; previous != nil {
		previous.stopRequested.Store(true)
		previous.close()
	}
	b.tunnels[evidence.Owner] = tunnel
	b.tunnelsMu.Unlock()

	go b.acceptTunnelStreams(tunnelCtx, tunnel)
	return nil
}

func tunnelYamuxConfig() *yamux.Config {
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

func (b *Broker) acceptTunnelStreams(ctx context.Context, tunnel *brokerTunnel) {
	for {
		stream, err := tunnel.session.AcceptStream()
		if err != nil {
			break
		}
		go b.serveTunnelStream(ctx, tunnel, stream)
	}
	tunnel.close()
	b.tunnelsMu.Lock()
	if b.tunnels[tunnel.owner] == tunnel {
		delete(b.tunnels, tunnel.owner)
	}
	b.tunnelsMu.Unlock()
	if !tunnel.stopRequested.Load() {
		go b.reconnectTunnel(tunnel)
	}
}

func (b *Broker) reconnectTunnel(tunnel *brokerTunnel) {
	backoff := time.Second
	for attempt := 0; attempt < 6; attempt++ {
		if tunnel.stopRequested.Load() {
			return
		}
		time.Sleep(backoff)
		err := b.StartTunnel(context.Background(), tunnel.evidence, tunnel.dialer)
		if err == nil {
			return
		}
		if errors.Is(err, ErrAuthRequired) || errors.Is(err, ErrDenied) {
			return
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

// StopTunnel closes the current Mode A2 transport for an exact owner. A
// replacement tunnel is fenced by pointer identity.
func (b *Broker) StopTunnel(owner llmproxy.Owner) {
	b.closeTunnel(owner)
}

func (b *Broker) closeTunnel(owner llmproxy.Owner) {
	b.tunnelsMu.Lock()
	tunnel := b.tunnels[owner]
	delete(b.tunnels, owner)
	b.tunnelsMu.Unlock()
	if tunnel != nil {
		tunnel.stopRequested.Store(true)
		tunnel.close()
	}
}

func (b *Broker) serveTunnelStream(ctx context.Context, tunnel *brokerTunnel, stream net.Conn) {
	if !tunnel.admit(stream) {
		writeTunnelError(stream, http.StatusTooManyRequests, "limited")
		_ = stream.Close()
		return
	}
	defer tunnel.release(stream)
	defer func() { _ = stream.Close() }()

	request, reader, ok := b.readTunnelRequest(stream, tunnel.limits)
	if !ok {
		return
	}
	defer func() { _ = request.Body.Close() }()
	resolved, ok := b.authorizeTunnelRequest(ctx, stream, tunnel, request)
	if !ok {
		return
	}
	target, ok := tunnelTarget(resolved, request)
	if !ok {
		writeTunnelError(stream, http.StatusNotFound, "denied")
		return
	}
	b.proxyTunnelRequest(ctx, tunnel, stream, request, resolved, target, reader)
}

var errTunnelHeaderTooLarge = errors.New("llm proxy tunnel headers too large")

func (b *Broker) readTunnelRequest(stream net.Conn, limits TunnelLimits) (*http.Request, *bufio.Reader, bool) {
	_ = stream.SetReadDeadline(time.Now().Add(limits.ResponseHeaderTimeout))
	headerConn := &headerLimitedConn{Conn: stream, limit: limits.MaxHeaderBytes}
	headerConn.active.Store(true)
	reader := bufio.NewReader(headerConn)
	request, err := http.ReadRequest(reader)
	if err != nil {
		if errors.Is(err, errTunnelHeaderTooLarge) {
			writeTunnelError(stream, http.StatusRequestHeaderFieldsTooLarge, "limited")
		}
		return nil, nil, false
	}
	headerConn.active.Store(false)
	_ = stream.SetReadDeadline(time.Time{})
	if int64(headerBytes(request.Header)) > limits.MaxHeaderBytes {
		writeTunnelError(stream, http.StatusRequestHeaderFieldsTooLarge, "limited")
		return nil, nil, false
	}
	if request.ContentLength > limits.MaxBodyBytes {
		writeTunnelError(stream, http.StatusRequestEntityTooLarge, "limited")
		return nil, nil, false
	}
	if request.Body != nil {
		request.Body = &limitedReadCloser{ReadCloser: request.Body, remaining: limits.MaxBodyBytes}
	}
	return request, reader, true
}

func (b *Broker) authorizeTunnelRequest(
	ctx context.Context,
	stream net.Conn,
	tunnel *brokerTunnel,
	request *http.Request,
) (*StreamRoute, bool) {
	if err := llmproxy.RejectCredentialQuery(request.URL.RawQuery); err != nil {
		writeTunnelError(stream, http.StatusBadRequest, "denied")
		return nil, false
	}
	if err := llmproxy.ValidateEncodedPath(request.URL.EscapedPath()); err != nil {
		writeTunnelError(stream, http.StatusNotFound, "denied")
		return nil, false
	}
	route, _, ok := b.routes.MatchPath(request.URL.Path)
	if !ok {
		writeTunnelError(stream, http.StatusNotFound, "denied")
		return nil, false
	}
	resolved, err := b.ResolveStream(ctx, PeerEvidence{
		Authenticated:  true,
		InstanceID:     tunnel.instanceID,
		Owner:          tunnel.owner,
		ActorUserID:    tunnel.actorUserID,
		ActorRole:      tunnel.actorRole,
		ActorSynthetic: tunnel.actorSynthetic,
	}, route.Entry.ID)
	if err != nil {
		writeTunnelResolveError(stream, err)
		return nil, false
	}
	if resolved.Generation != tunnel.generation {
		writeTunnelError(stream, http.StatusUnauthorized, "auth_required")
		return nil, false
	}
	return resolved, true
}

func writeTunnelResolveError(stream net.Conn, err error) {
	status := http.StatusForbidden
	code := "denied"
	if errors.Is(err, ErrAuthRequired) {
		status = http.StatusUnauthorized
		code = "auth_required"
	} else if errors.Is(err, ErrUnavailable) {
		status = http.StatusServiceUnavailable
		code = "unavailable"
	}
	writeTunnelError(stream, status, code)
}

func tunnelTarget(resolved *StreamRoute, request *http.Request) (*url.URL, bool) {
	routeID := resolved.Route.Entry.ID
	if request.URL.Path != routeID && !strings.HasPrefix(request.URL.Path, routeID+"/") {
		return nil, false
	}
	suffix := strings.TrimPrefix(request.URL.Path, routeID)
	if suffix == "" {
		suffix = "/"
	}
	target, err := llmproxy.JoinUpstreamURL(resolved.Route.Upstream, suffix)
	if err != nil {
		return nil, false
	}
	target.RawQuery = request.URL.RawQuery
	return target, true
}

func (b *Broker) proxyTunnelRequest(
	ctx context.Context,
	tunnel *brokerTunnel,
	stream net.Conn,
	request *http.Request,
	resolved *StreamRoute,
	target *url.URL,
	reader *bufio.Reader,
) {
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	context.AfterFunc(requestCtx, func() { _ = stream.Close() })
	if request.ContentLength == 0 && request.Header.Get("Upgrade") == "" &&
		(request.Method == http.MethodGet || request.Method == http.MethodHead) {
		go monitorTunnelStreamClose(requestCtx, reader, cancel)
	}
	activity := &atomic.Int64{}
	activity.Store(b.now().UnixNano())
	stopWatchdog := watchTunnelActivity(requestCtx, cancel, activity, tunnel.limits.InactivityTimeout, b.now)
	defer stopWatchdog()
	request = request.WithContext(requestCtx)
	request.RequestURI = ""
	request.URL = target
	request.Host = target.Host
	stripUpstreamAuthHeaders(request.Header)
	request.Header.Set(resolved.AuthKind.HeaderName(), resolved.AuthKind.FormatValue(resolved.Credential.Value))
	b.metrics.StreamOpened(resolved.Route.Entry.Provider)
	defer b.metrics.StreamClosed(resolved.Route.Entry.Provider)
	if request.Body != nil {
		request.Body = &meteredReadCloser{
			ReadCloser: request.Body, metrics: b.metrics, provider: resolved.Route.Entry.Provider,
			direction: DirectionRequest, activity: activity, now: b.now,
		}
	}
	transport := b.egressTransport(target, resolved.Route.Entry.AllowPrivateDestination, resolved.Route.Entry.PinnedAddresses)
	defer transport.CloseIdleConnections()
	response, err := transport.RoundTrip(request)
	if err != nil {
		b.metrics.Request(resolved.Route.Entry.Provider, llmproxy.ModeA2, "upstream_error")
		b.writeTunnelRoundTripError(ctx, stream, err)
		return
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 300 && response.StatusCode < 400 && response.Header.Get("Location") != "" {
		b.metrics.Request(resolved.Route.Entry.Provider, llmproxy.ModeA2, "upstream_error")
		writeTunnelError(stream, http.StatusBadGateway, "upstream_error")
		return
	}
	b.writeTunnelResponse(stream, request, response, resolved.Route.Entry.Provider, activity)
}

func monitorTunnelStreamClose(ctx context.Context, reader *bufio.Reader, cancel context.CancelFunc) {
	if reader == nil {
		return
	}
	select {
	case <-ctx.Done():
		return
	default:
	}
	var buffer [1]byte
	if _, err := reader.Read(buffer[:]); err != nil {
		cancel()
	}
}

func (b *Broker) writeTunnelRoundTripError(ctx context.Context, stream net.Conn, err error) {
	if errors.Is(err, errBodyTooLarge) {
		writeTunnelError(stream, http.StatusRequestEntityTooLarge, "limited")
		return
	}
	if ctx.Err() != nil {
		return
	}
	b.log.Debug("llm proxy upstream request failed", zap.Error(err))
	writeTunnelError(stream, http.StatusServiceUnavailable, "upstream_error")
}

func stripUpstreamAuthHeaders(header http.Header) {
	header.Del("Authorization")
	header.Del("X-Api-Key")
	header.Del("X-Goog-Api-Key")
	header.Del("Proxy-Authorization")
	header.Del("Forwarded")
	header.Del("X-Real-Ip")
	header.Del("Via")
	for key := range header {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "x-kandev-") {
			header.Del(key)
		}
	}
}

func (b *Broker) writeTunnelResponse(
	stream net.Conn,
	request *http.Request,
	response *http.Response,
	provider llmproxy.Provider,
	activity *atomic.Int64,
) {
	response.Header.Del("Location")
	if response.StatusCode != http.StatusSwitchingProtocols {
		response.Body = &meteredReadCloser{
			ReadCloser: response.Body, metrics: b.metrics, provider: provider,
			direction: DirectionResponse, activity: activity, now: b.now,
		}
		if err := response.Write(stream); err != nil {
			b.log.Debug("llm proxy response write failed", zap.Error(err))
		}
		return
	}
	if _, err := fmt.Fprintf(stream, "HTTP/1.1 101 Switching Protocols\r\n"); err != nil {
		return
	}
	for key, values := range response.Header {
		for _, value := range values {
			if _, err := fmt.Fprintf(stream, "%s: %s\r\n", key, value); err != nil {
				return
			}
		}
	}
	if _, err := stream.Write([]byte("\r\n")); err != nil {
		return
	}
	upstream, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		return
	}
	pipeTunnelUpgrade(stream, upstream, b.metrics, provider, activity, b.now)
}

func (b *Broker) egressTransport(target *url.URL, allowPrivate bool, pinned []string) *http.Transport {
	limits := b.tunnelLimits
	dialer := &net.Dialer{Timeout: limits.DialTimeout, KeepAlive: 30 * time.Second}
	tlsConfig := b.tunnelTLS
	if tlsConfig == nil {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialContext(dialer, allowPrivate, pinned),
		ForceAttemptHTTP2:     false,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   limits.TLSHandshakeTimeout,
		ResponseHeaderTimeout: limits.ResponseHeaderTimeout,
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true,
	}
}

func safeDialContext(dialer *net.Dialer, allowPrivate bool, pinned []string) func(context.Context, string, string) (net.Conn, error) {
	pinnedAddresses := append([]string(nil), pinned...)
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		allowed := make(map[string]struct{}, len(pinnedAddresses))
		for _, pinnedAddress := range pinnedAddresses {
			if ip := net.ParseIP(pinnedAddress); ip != nil {
				allowed[ip.String()] = struct{}{}
			}
		}
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		if allowPrivate && len(allowed) == 0 {
			if literal := net.ParseIP(host); literal != nil {
				allowed[literal.String()] = struct{}{}
			}
		}
		for _, candidate := range addresses {
			_, pinnedAddress := allowed[candidate.IP.String()]
			if forbiddenDestination(candidate.IP) && (!allowPrivate || !pinnedAddress) {
				lastErr = fmt.Errorf("destination %s is not permitted", candidate.IP)
				continue
			}
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr == nil {
			lastErr = errors.New("no permitted destination address")
		}
		return nil, lastErr
	}
}

func forbiddenDestination(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsPrivate() {
		return true
	}
	ip4 := ip.To4()
	return ip4 != nil && forbiddenIPv4(ip4)
}

var forbiddenIPv4Ranges = []struct {
	low  [4]byte
	high [4]byte
}{
	{low: [4]byte{100, 64, 0, 0}, high: [4]byte{100, 127, 255, 255}},
	{low: [4]byte{192, 0, 0, 0}, high: [4]byte{192, 0, 0, 255}},
	{low: [4]byte{198, 18, 0, 0}, high: [4]byte{198, 19, 255, 255}},
	{low: [4]byte{198, 51, 100, 0}, high: [4]byte{198, 51, 100, 255}},
	{low: [4]byte{203, 0, 113, 0}, high: [4]byte{203, 0, 113, 255}},
	{low: [4]byte{240, 0, 0, 0}, high: [4]byte{255, 255, 255, 255}},
}

func forbiddenIPv4(ip4 net.IP) bool {
	for _, candidate := range forbiddenIPv4Ranges {
		if bytes.Compare(ip4, candidate.low[:]) >= 0 && bytes.Compare(ip4, candidate.high[:]) <= 0 {
			return true
		}
	}
	return false
}

func writeTunnelError(stream net.Conn, status int, code string) {
	body := fmt.Sprintf(`{"code":%q}`, code)
	_, _ = fmt.Fprintf(
		stream,
		"HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		status,
		http.StatusText(status),
		len(body),
		body,
	)
}

func pipeTunnelUpgrade(
	stream net.Conn,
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
		_, _ = io.Copy(&metricWriter{Writer: upstream, metrics: metrics, provider: provider, direction: DirectionRequest, activity: activity, now: now}, stream)
		_ = upstream.Close()
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&metricWriter{Writer: stream, metrics: metrics, provider: provider, direction: DirectionResponse, activity: activity, now: now}, upstream)
		_ = stream.Close()
	}()
	wg.Wait()
}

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
