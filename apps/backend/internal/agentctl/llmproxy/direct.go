package llmproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"go.uber.org/zap"
)

var errUpstreamRedirect = errors.New("upstream redirect is not allowed")

func defaultAuthKind(provider llmproxy.Provider) llmproxy.AuthKind {
	switch provider {
	case llmproxy.ProviderAnthropic:
		return llmproxy.AuthXAPIKey
	case llmproxy.ProviderGemini:
		return llmproxy.AuthGoogleAPIKey
	default:
		return llmproxy.AuthBearer
	}
}

func credentialForRoute(binding llmproxy.Binding, routeID string) (llmproxy.RouteCredential, bool) {
	for _, rc := range binding.Credentials {
		if rc.Route.ID == routeID {
			return rc, true
		}
	}
	return llmproxy.RouteCredential{}, false
}

func (s *Server) directTransport(activity *atomic.Int64, provider llmproxy.Provider, countConn, allowPrivate bool, pinned []string) *http.Transport {
	dialer := &net.Dialer{Timeout: s.limits.DialTimeout, KeepAlive: 30 * time.Second}
	dial := s.cfg.DialContext
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDirectDialContext(dialer, allowPrivate, pinned, dial),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   s.limits.TLSHandshakeTimeout,
		ResponseHeaderTimeout: s.limits.ResponseHeaderTimeout,
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true,
	}
	transport.TLSClientConfig = s.tlsConfig()
	baseDial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := baseDial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &meteredConn{Conn: conn, activity: activity, metrics: s.metrics, provider: provider, count: countConn}, nil
	}
	return transport
}

func (s *Server) tlsConfig() *tls.Config {
	if s.cfg.TLSConfig != nil {
		return s.cfg.TLSConfig
	}
	return &tls.Config{MinVersion: tls.VersionTLS12}
}

func (s *Server) serveDirect(
	w http.ResponseWriter,
	r *http.Request,
	route llmproxy.Route,
	suffix string,
	binding llmproxy.Binding,
	installedAt time.Time,
	clientCtx context.Context,
) {
	credential, ok := credentialForRoute(binding, route.ID)
	if !ok {
		writeAuthRequired(w)
		return
	}
	if s.credentialExpired(credential, binding.Owner, binding.Generation, installedAt) {
		writeAuthRequired(w)
		return
	}
	upstream, err := url.Parse(route.UpstreamURL)
	if err != nil {
		s.log.Warn("registered llm proxy upstream is invalid", zap.Error(err))
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	target, err := llmproxy.JoinUpstreamURL(upstream, suffix)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	authKind := route.AuthKind
	if authKind == "" {
		authKind = defaultAuthKind(route.Provider)
	}

	lastActivity := &atomic.Int64{}
	lastActivity.Store(s.now().UnixNano())
	upgrade := isUpgradeRequest(r)
	transport := s.directTransport(lastActivity, route.Provider, upgrade, route.AllowPrivateDestination, route.PinnedAddresses)
	defer transport.CloseIdleConnections()
	tracker := &responseTracker{ResponseWriter: w}
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	proxy := s.buildDirectProxy(tracker, target, route, authKind, credential, lastActivity, transport, upgrade, clientCtx, ctx)
	if r.Body != nil && !upgrade {
		r.Body = &countingReadCloser{
			ReadCloser: r.Body,
			metrics:    s.metrics,
			provider:   route.Provider,
			direction:  DirectionRequest,
			activity:   lastActivity,
			now:        s.now,
		}
	}
	if credential.Credential.ExpiresAt != nil {
		delay := time.Until(*credential.Credential.ExpiresAt)
		if delay <= 0 {
			s.expireBindingSnapshot(binding.Owner, binding.Generation, installedAt)
			cancel(nil)
		} else {
			timer := time.AfterFunc(delay, func() {
				s.expireBindingSnapshot(binding.Owner, binding.Generation, installedAt)
				cancel(nil)
			})
			defer timer.Stop()
		}
	}
	stopWatchdog := s.watchActivity(ctx, cancel, lastActivity)
	defer stopWatchdog()
	proxy.ServeHTTP(tracker, r.WithContext(ctx))
}

func (s *Server) expireBindingSnapshot(owner llmproxy.Owner, generation uint64, installedAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.binding != nil && s.binding.binding.Generation == generation &&
		s.binding.binding.Owner == owner && s.binding.installedAt.Equal(installedAt) {
		wipeBinding(s.binding)
		s.binding = nil
	}
}

func (s *Server) credentialExpired(
	credential llmproxy.RouteCredential,
	owner llmproxy.Owner,
	generation uint64,
	installedAt time.Time,
) bool {
	if credential.Credential.ExpiresAt == nil || s.now().Before(*credential.Credential.ExpiresAt) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.binding != nil && s.binding.binding.Generation == generation &&
		s.binding.binding.Owner == owner && s.binding.installedAt.Equal(installedAt) {
		wipeBinding(s.binding)
		s.binding = nil
	}
	return true
}

func (s *Server) buildDirectProxy(
	tracker *responseTracker,
	target *url.URL,
	route llmproxy.Route,
	authKind llmproxy.AuthKind,
	credential llmproxy.RouteCredential,
	lastActivity *atomic.Int64,
	transport *http.Transport,
	upgrade bool,
	clientCtx context.Context,
	requestCtx context.Context,
) *httputil.ReverseProxy {
	secret := credential.Credential.Value
	return &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host
			pr.Out.URL.Path = target.Path
			pr.Out.URL.RawPath = ""
			pr.Out.Host = target.Host
			stripInboundProxyHeaders(pr.Out.Header)
			pr.Out.Header.Set(authKind.HeaderName(), authKind.FormatValue(secret))
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "" {
				return errUpstreamRedirect
			}
			if resp.Body != nil && !upgrade {
				resp.Body = &countingReadCloser{
					ReadCloser: resp.Body,
					metrics:    s.metrics,
					provider:   route.Provider,
					direction:  DirectionResponse,
					activity:   lastActivity,
					now:        s.now,
				}
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, proxyErr error) {
			if clientCtx.Err() != nil {
				return
			}
			if errors.Is(context.Cause(requestCtx), errProxyWatchdog) {
				if !tracker.started {
					rw.Header().Set("Content-Type", "application/json")
					rw.WriteHeader(http.StatusGatewayTimeout)
					_, _ = io.WriteString(rw, `{"code":"upstream_timeout"}`)
				}
				return
			}
			if errors.Is(proxyErr, context.Canceled) {
				if !tracker.started {
					writeAuthRequired(rw)
				}
				return
			}
			s.log.Debug("llm proxy upstream request failed", zap.Error(proxyErr))
			if tracker.started {
				panic(http.ErrAbortHandler)
			}
			if errors.Is(proxyErr, context.DeadlineExceeded) {
				rw.Header().Set("Content-Type", "application/json")
				rw.WriteHeader(http.StatusGatewayTimeout)
				_, _ = io.WriteString(rw, `{"code":"upstream_timeout"}`)
				return
			}
			var maxBytesErr *http.MaxBytesError
			if errors.As(proxyErr, &maxBytesErr) {
				http.Error(rw, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			rw.Header().Set("Content-Type", "application/json")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(rw, `{"code":"upstream_error"}`)
		},
	}
}

var errProxyWatchdog = errors.New("llm proxy inactivity timeout")

func (s *Server) watchActivity(ctx context.Context, cancel context.CancelCauseFunc, lastActivity *atomic.Int64) func() {
	if lastActivity == nil {
		return func() {}
	}
	interval := s.limits.InactivityTimeout / 4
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
				last := time.Unix(0, lastActivity.Load())
				if s.now().Sub(last) >= s.limits.InactivityTimeout {
					cancel(errProxyWatchdog)
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

func isUpgradeRequest(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

func safeDirectDialContext(
	dialer *net.Dialer,
	allowPrivate bool,
	pinned []string,
	dial func(context.Context, string, string) (net.Conn, error),
) func(context.Context, string, string) (net.Conn, error) {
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
		if allowPrivate && len(pinnedAddresses) == 0 {
			if literal := net.ParseIP(host); literal != nil {
				allowed[literal.String()] = struct{}{}
			}
		}
		for _, candidate := range addresses {
			_, pinnedAddress := allowed[candidate.IP.String()]
			if privateDirectDestination(candidate.IP) && (!allowPrivate || !pinnedAddress) {
				continue
			}
			var conn net.Conn
			var dialErr error
			if dial != nil {
				conn, dialErr = dial(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
			} else {
				conn, dialErr = dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
			}
			if dialErr == nil {
				return conn, nil
			}
		}
		return nil, fmt.Errorf("no permitted destination address for %s", host)
	}
}

func privateDirectDestination(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsPrivate() {
		return true
	}
	return false
}

func stripInboundProxyHeaders(header http.Header) {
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
	header.Del("Accept-Encoding")
}

type responseTracker struct {
	http.ResponseWriter
	started bool
}

func (t *responseTracker) WriteHeader(status int) {
	t.started = true
	t.ResponseWriter.WriteHeader(status)
}

func (t *responseTracker) Write(data []byte) (int, error) {
	t.started = true
	return t.ResponseWriter.Write(data)
}

func (t *responseTracker) Flush() {
	if flusher, ok := t.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (t *responseTracker) Unwrap() http.ResponseWriter { return t.ResponseWriter }

type countingReadCloser struct {
	io.ReadCloser
	metrics   *Metrics
	provider  llmproxy.Provider
	direction Direction
	activity  *atomic.Int64
	now       func() time.Time
}

func (c *countingReadCloser) Read(data []byte) (int, error) {
	n, err := c.ReadCloser.Read(data)
	if n > 0 {
		if c.activity != nil {
			c.activity.Store(c.now().UnixNano())
		}
		if c.metrics != nil {
			c.metrics.AddBytes(c.provider, c.direction, n)
		}
	}
	return n, err
}

type meteredConn struct {
	net.Conn
	activity *atomic.Int64
	metrics  *Metrics
	provider llmproxy.Provider
	count    bool
}

func (c *meteredConn) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	if n > 0 {
		if c.activity != nil {
			c.activity.Store(time.Now().UnixNano())
		}
		if c.count && c.metrics != nil {
			c.metrics.AddBytes(c.provider, DirectionResponse, n)
		}
	}
	return n, err
}

func (c *meteredConn) Write(data []byte) (int, error) {
	n, err := c.Conn.Write(data)
	if n > 0 {
		if c.activity != nil {
			c.activity.Store(time.Now().UnixNano())
		}
		if c.count && c.metrics != nil {
			c.metrics.AddBytes(c.provider, DirectionRequest, n)
		}
	}
	return n, err
}
