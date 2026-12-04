// Package llmproxy implements the agentctl-side loopback LLM credential proxy.
//
// The proxy listens on a private loopback endpoint, authenticates the agent
// subprocess with a per-process nonce, and forwards only to registered
// provider routes. Credential material stays in this process's memory.
package llmproxy

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

const (
	windowsOS = "windows"
	// EnvBaseURL is the process-local endpoint exposed to the agent. Route
	// prefixes are appended to this base by later provider adapters.
	EnvBaseURL = "KANDEV_LLM_PROXY_URL"
	// EnvToken is the per-process nonce exposed to the agent.
	EnvToken = "KANDEV_LLM_PROXY_TOKEN"

	defaultMaxStreams          = 8
	defaultMaxHeaderBytes      = 32 << 10
	defaultMaxBodyBytes        = 32 << 20
	defaultDialTimeout         = 10 * time.Second
	defaultResponseHeaderLimit = 60 * time.Second
	defaultInactivityLimit     = 2 * time.Minute
)

var (
	// ErrAuthRequired marks a local nonce failure or an authoritative
	// revocation/expiry. It never reaches an upstream.
	ErrAuthRequired = errors.New("llm proxy auth required")
	// ErrBindingConflict marks a stale compare-and-swap install or revoke.
	ErrBindingConflict = errors.New("llm proxy binding generation conflict")
	// ErrStreamLimit marks a session concurrency limit.
	ErrStreamLimit = errors.New("llm proxy stream limit exceeded")
	// ErrHeadersTooLarge marks an oversized inbound header block.
	ErrHeadersTooLarge = errors.New("llm proxy headers too large")
	// ErrBodyTooLarge marks an oversized inbound request body.
	ErrBodyTooLarge = errors.New("llm proxy request body too large")
	// ErrNoTunnel marks an A2 request with no live control tunnel.
	ErrNoTunnel = errors.New("llm proxy control tunnel unavailable")
)

// Limits bounds the local proxy. Tests inject smaller values.
type Limits struct {
	MaxStreams            int
	MaxHeaderBytes        int64
	MaxBodyBytes          int64
	DialTimeout           time.Duration
	TLSHandshakeTimeout   time.Duration
	ResponseHeaderTimeout time.Duration
	InactivityTimeout     time.Duration
}

// DefaultLimits returns the production bounds from the system design.
func DefaultLimits() Limits {
	return Limits{
		MaxStreams:            defaultMaxStreams,
		MaxHeaderBytes:        defaultMaxHeaderBytes,
		MaxBodyBytes:          defaultMaxBodyBytes,
		DialTimeout:           defaultDialTimeout,
		TLSHandshakeTimeout:   defaultDialTimeout,
		ResponseHeaderTimeout: defaultResponseHeaderLimit,
		InactivityTimeout:     defaultInactivityLimit,
	}
}

func (l Limits) normalized() Limits {
	defaults := DefaultLimits()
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

// Config configures one per-instance proxy.
type Config struct {
	Logger *logger.Logger
	Limits Limits
	// UnixSocketRoot enables a private 0600 UDS when non-empty. The directory
	// must be a short runtime root; the proxy adds a bounded child name.
	UnixSocketRoot string
	// TLSConfig overrides the direct egress TLS configuration in tests.
	TLSConfig *tlsConfig
	// DialContext overrides direct egress dialing in tests.
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
	// Now overrides the clock in tests.
	Now func() time.Time
}

// tlsConfig is an alias kept separate so tests can inject a *tls.Config
// without exposing a production-only surface.
type tlsConfig = tls.Config

type installedBinding struct {
	binding     llmproxy.Binding
	installedAt time.Time
	expiresAt   *time.Time
}

type activeStream struct {
	owner  llmproxy.Owner
	cancel context.CancelFunc
}

// Server owns one instance's loopback listener, RAM binding, and streams.
type Server struct {
	cfg     Config
	log     *logger.Logger
	limits  Limits
	metrics *Metrics

	mu        sync.Mutex
	listener  net.Listener
	unixPath  string
	unixHTTP  *http.Server
	http      *http.Server
	baseURL   string
	binding   *installedBinding
	revoked   map[llmproxy.Owner]uint64
	nonce     string
	active    map[*activeStream]struct{}
	tunnel    *tunnelState
	closed    bool
	activity  func()
	closeOnce sync.Once
}

// New creates a proxy server; the listener starts on Start or first Install.
func New(cfg Config) *Server {
	log := cfg.Logger
	if log == nil {
		log = logger.Default()
	}
	limits := cfg.Limits.normalized()
	return &Server{
		cfg:     cfg,
		log:     log.WithFields(zap.String("component", "llm-proxy")),
		limits:  limits,
		metrics: NewMetrics(),
		revoked: make(map[llmproxy.Owner]uint64),
		active:  make(map[*activeStream]struct{}),
	}
}

// SetActivityHook wires idle-reaper activity accounting.
func (s *Server) SetActivityHook(hook func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activity = hook
}

// Metrics returns the bounded metric store.
func (s *Server) Metrics() *Metrics {
	return s.metrics
}

// Start binds the loopback listener. Repeated calls are idempotent.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startLocked()
}

func (s *Server) startLocked() error {
	if s.closed {
		return errors.New("llm proxy is closed")
	}
	if s.listener != nil {
		return nil
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("bind llm proxy listener: %w", err)
	}
	s.listener = listener
	s.baseURL = "http://" + listener.Addr().String()
	s.http = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: s.limits.DialTimeout,
		MaxHeaderBytes:    int(s.limits.MaxHeaderBytes),
	}
	go func(srv *http.Server, ln net.Listener) {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.log.Error("llm proxy listener stopped", zap.Error(serveErr))
		}
	}(s.http, listener)

	if root := strings.TrimSpace(s.cfg.UnixSocketRoot); root != "" && runtime.GOOS != windowsOS {
		if err := s.startUnixSocketLocked(root); err != nil {
			fallback := os.TempDir()
			if fallback == root {
				s.log.Warn("llm proxy unix socket unavailable", zap.Error(err))
			} else if fallbackErr := s.startUnixSocketLocked(fallback); fallbackErr != nil {
				s.log.Warn("llm proxy unix socket unavailable",
					zap.String("preferred_root", root), zap.Error(err),
					zap.String("fallback_root", fallback), zap.Error(fallbackErr))
			}
		}
	}
	return nil
}

func (s *Server) startUnixSocketLocked(root string) error {
	dir, err := os.MkdirTemp(root, "kllm-")
	if err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	path := filepath.Join(dir, "p.sock")
	if len(path) >= 100 {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("unix socket path is too long: %d bytes", len(path))
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return err
	}
	srv := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: s.limits.DialTimeout,
		MaxHeaderBytes:    int(s.limits.MaxHeaderBytes),
	}
	s.unixPath = path
	s.unixHTTP = srv
	go func() {
		if serveErr := srv.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.log.Debug("llm proxy unix listener stopped", zap.Error(serveErr))
		}
		_ = os.RemoveAll(dir)
	}()
	return nil
}

// Endpoint returns the loopback base URL once the listener is up.
func (s *Server) Endpoint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.baseURL
}

// UnixSocketPath returns the optional private socket path.
func (s *Server) UnixSocketPath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unixPath
}

// BeginProcess mints a new 32-byte process nonce and returns the process-local
// endpoint environment. The previous nonce stops authorizing immediately.
func (s *Server) BeginProcess() (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(); err != nil {
		return nil, err
	}
	nonce, err := newNonce()
	if err != nil {
		return nil, err
	}
	s.cancelStreamsLocked()
	s.nonce = nonce
	base := strings.TrimSuffix(s.baseURL, "/")
	return map[string]string{
		EnvBaseURL: base,
		EnvToken:   nonce,
	}, nil
}

// EndProcess clears authorization for the captured process generation. A
// superseded callback cannot clear a newer nonce.
func (s *Server) EndProcess(nonce string) {
	if nonce == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if subtle.ConstantTimeCompare([]byte(s.nonce), []byte(nonce)) != 1 {
		return
	}
	s.nonce = ""
	s.clearBindingLocked()
	s.cancelStreamsLocked()
}

func newNonce() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate llm proxy nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// Close tears down listeners, sockets, and admitted streams.
func (s *Server) Close(ctx context.Context) error {
	var closeErr error
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.nonce = ""
		s.clearBindingLocked()
		s.cancelStreamsLocked()
		srv := s.http
		unixSrv := s.unixHTTP
		unixPath := s.unixPath
		s.mu.Unlock()
		if unixSrv != nil {
			closeErr = errors.Join(closeErr, unixSrv.Shutdown(ctx))
		}
		if srv != nil {
			closeErr = errors.Join(closeErr, srv.Shutdown(ctx))
		}
		if unixPath != "" {
			_ = os.Remove(unixPath)
			_ = os.Remove(filepath.Dir(unixPath))
		}
	})
	return closeErr
}

// Install applies a compare-and-swap binding snapshot.
func (s *Server) Install(req llmproxy.InstallRequest) (llmproxy.BindingStatus, error) {
	if err := req.Binding.Validate(); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	current := uint64(0)
	if s.binding != nil {
		current = s.binding.binding.Generation
	}
	if req.ExpectedGeneration != current {
		return s.statusLocked(), ErrBindingConflict
	}
	if marker := s.revoked[req.Binding.Owner]; req.Binding.Generation <= marker {
		return s.statusLocked(), ErrBindingConflict
	}
	if s.binding != nil && req.Binding.Generation < s.binding.binding.Generation {
		return s.statusLocked(), ErrBindingConflict
	}
	if s.binding != nil && s.binding.binding.Owner != req.Binding.Owner {
		return s.statusLocked(), ErrBindingConflict
	}
	expiresAt, err := earliestExpiry(req.Binding)
	if err != nil {
		return s.statusLocked(), err
	}
	if expiresAt != nil && !s.now().Before(*expiresAt) {
		return s.statusLocked(), fmt.Errorf("%w: credential already expired", ErrAuthRequired)
	}

	previous := s.binding
	if previous != nil && previous.binding.Mode == llmproxy.ModeA2 {
		s.closeTunnelLocked()
	}
	s.binding = &installedBinding{
		binding:     cloneBinding(req.Binding),
		installedAt: s.now(),
		expiresAt:   expiresAt,
	}
	wipeBinding(previous)
	return s.statusLocked(), nil
}

func cloneBinding(binding llmproxy.Binding) llmproxy.Binding {
	clone := binding
	clone.Routes = append([]llmproxy.Route(nil), binding.Routes...)
	clone.Credentials = make([]llmproxy.RouteCredential, len(binding.Credentials))
	for i, rc := range binding.Credentials {
		clone.Credentials[i] = rc
		clone.Credentials[i].Route = rc.Route
	}
	return clone
}

func wipeBinding(installed *installedBinding) {
	if installed == nil {
		return
	}
	for i := range installed.binding.Credentials {
		installed.binding.Credentials[i].Credential.Value = ""
	}
}

func earliestExpiry(binding llmproxy.Binding) (*time.Time, error) {
	var earliest *time.Time
	for _, rc := range binding.Credentials {
		if rc.Credential.ExpiresAt == nil {
			continue
		}
		expiry := *rc.Credential.ExpiresAt
		if earliest == nil || expiry.Before(*earliest) {
			earliest = &expiry
		}
	}
	return earliest, nil
}

// Revoke advances the revocation marker for an exact owner.
func (s *Server) Revoke(req llmproxy.RevokeRequest) (llmproxy.BindingStatus, error) {
	if err := req.Owner.Validate(); err != nil {
		return llmproxy.BindingStatus{}, err
	}
	if req.Generation == 0 {
		return llmproxy.BindingStatus{}, errors.New("revocation generation is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	installed := uint64(0)
	if s.binding != nil && s.binding.binding.Owner == req.Owner {
		installed = s.binding.binding.Generation
	}
	marker := s.revoked[req.Owner]
	if req.Generation < marker || req.Generation < installed {
		return s.statusLocked(), ErrBindingConflict
	}
	if req.Generation == marker && installed == 0 {
		return s.statusForOwnerLocked(req.Owner), nil
	}
	if s.binding != nil && s.binding.binding.Owner == req.Owner {
		if s.binding.binding.Mode == llmproxy.ModeA2 {
			s.closeTunnelLocked()
		}
		wipeBinding(s.binding)
		s.binding = nil
		s.cancelStreamsLocked()
	}
	s.revoked[req.Owner] = req.Generation
	return s.statusForOwnerLocked(req.Owner), nil
}

// Probe returns the non-secret status for an exact owner.
func (s *Server) Probe(owner llmproxy.Owner) llmproxy.BindingStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusForOwnerLocked(owner)
}

func (s *Server) statusForOwnerLocked(owner llmproxy.Owner) llmproxy.BindingStatus {
	status := llmproxy.BindingStatus{
		Installed:  false,
		Generation: s.revoked[owner],
	}
	if s.binding == nil || s.binding.binding.Owner != owner {
		return status
	}
	return s.statusLocked()
}

func (s *Server) statusLocked() llmproxy.BindingStatus {
	if s.binding == nil {
		return llmproxy.BindingStatus{}
	}
	status := llmproxy.BindingStatus{
		Installed:   true,
		Mode:        s.binding.binding.Mode,
		Owner:       s.binding.binding.Owner,
		Generation:  s.binding.binding.Generation,
		InstalledAt: timePtr(s.binding.installedAt),
		ExpiresAt:   s.binding.expiresAt,
	}
	for _, route := range s.binding.binding.Routes {
		status.Routes = append(status.Routes, llmproxy.RouteStatus{
			ID:       route.ID,
			Provider: route.Provider,
			AuthKind: route.AuthKind,
		})
	}
	return status
}

func timePtr(value time.Time) *time.Time { return &value }

func (s *Server) now() time.Time {
	if s.cfg.Now != nil {
		return s.cfg.Now()
	}
	return time.Now()
}

func (s *Server) clearBindingLocked() {
	wipeBinding(s.binding)
	s.binding = nil
	s.closeTunnelLocked()
}

func (s *Server) cancelStreamsLocked() {
	for stream := range s.active {
		stream.cancel()
	}
}

// ServeHTTP authenticates Hop 1 and dispatches one local request. Nonce,
// binding, credential snapshot, and stream admission are captured under one
// lock so revoke/rotation cannot zero data an admitted request is using.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.nonceValid(r) {
		writeAuthRequired(w)
		return
	}
	if int64(headerBytes(r.Header)) > s.limits.MaxHeaderBytes {
		http.Error(w, "request headers too large", http.StatusRequestHeaderFieldsTooLarge)
		return
	}
	if r.ContentLength > s.limits.MaxBodyBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err := llmproxy.RejectCredentialQuery(r.URL.RawQuery); err != nil {
		http.Error(w, "credential query parameters are not allowed", http.StatusBadRequest)
		return
	}
	if err := llmproxy.ValidateEncodedPath(r.URL.EscapedPath()); err != nil {
		http.NotFound(w, r)
		return
	}
	binding, installedAt, route, suffix, streamCtx, release, status := s.beginRequest(r)
	if status != 0 {
		switch status {
		case http.StatusUnauthorized:
			writeAuthRequired(w)
		case http.StatusTooManyRequests:
			http.Error(w, "too many active proxy streams", http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
		return
	}
	defer release()
	r = r.WithContext(streamCtx)

	s.metrics.StreamOpened(route.Provider)
	defer s.metrics.StreamClosed(route.Provider)

	r.Body = http.MaxBytesReader(w, r.Body, s.limits.MaxBodyBytes)
	if binding.Mode == llmproxy.ModeA2 {
		s.serveHairpin(w, r, route)
		return
	}
	s.serveDirect(w, r, route, suffix, binding, installedAt)
}

func (s *Server) beginRequest(r *http.Request) (
	llmproxy.Binding,
	time.Time,
	llmproxy.Route,
	string,
	context.Context,
	func(),
	int,
) {
	s.mu.Lock()
	if !s.authenticateLocked(r) || s.binding == nil {
		s.mu.Unlock()
		return llmproxy.Binding{}, time.Time{}, llmproxy.Route{}, "", nil, nil, http.StatusUnauthorized
	}
	if s.binding.expiresAt != nil && !s.now().Before(*s.binding.expiresAt) {
		expiredOwner := s.binding.binding.Owner
		expiredGeneration := s.binding.binding.Generation
		if expiredGeneration > s.revoked[expiredOwner] {
			s.revoked[expiredOwner] = expiredGeneration
		}
		s.clearBindingLocked()
		s.cancelStreamsLocked()
		s.mu.Unlock()
		return llmproxy.Binding{}, time.Time{}, llmproxy.Route{}, "", nil, nil, http.StatusUnauthorized
	}
	binding := cloneBinding(s.binding.binding)
	installedAt := s.binding.installedAt
	route, suffix, ok := llmproxy.MatchRoute(r.URL.Path, binding.Routes)
	if !ok {
		s.mu.Unlock()
		return llmproxy.Binding{}, time.Time{}, llmproxy.Route{}, "", nil, nil, http.StatusNotFound
	}
	if len(s.active) >= s.limits.MaxStreams {
		s.mu.Unlock()
		return llmproxy.Binding{}, time.Time{}, llmproxy.Route{}, "", nil, nil, http.StatusTooManyRequests
	}
	streamCtx, cancel := context.WithCancel(r.Context())
	stream := &activeStream{owner: binding.Owner, cancel: cancel}
	s.active[stream] = struct{}{}
	activity := s.activity
	interval := s.limits.InactivityTimeout
	if interval > time.Minute {
		interval = time.Minute
	}
	if interval < time.Second {
		interval = time.Second
	}
	s.mu.Unlock()
	if activity != nil {
		activity()
	}

	go keepProxyActivity(streamCtx, activity, interval)
	release := func() {
		s.mu.Lock()
		delete(s.active, stream)
		s.mu.Unlock()
		cancel()
	}
	return binding, installedAt, route, suffix, streamCtx, release, 0
}

func keepProxyActivity(ctx context.Context, activity func(), interval time.Duration) {
	if activity == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			activity()
		}
	}
}

func (s *Server) nonceValid(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authenticateLocked(r)
}

func (s *Server) authenticateLocked(r *http.Request) bool {
	values := make([]string, 0, 3)
	if value := strings.TrimSpace(r.Header.Get("Authorization")); value != "" {
		if !strings.HasPrefix(value, "Bearer ") {
			return false
		}
		values = append(values, strings.TrimPrefix(value, "Bearer "))
	}
	if value := strings.TrimSpace(r.Header.Get("X-Api-Key")); value != "" {
		values = append(values, value)
	}
	if value := strings.TrimSpace(r.Header.Get("X-Goog-Api-Key")); value != "" {
		values = append(values, value)
	}
	if len(values) != 1 || len(s.nonce) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(values[0]), []byte(s.nonce)) == 1
}

func writeAuthRequired(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(llmproxy.AuthRequiredBody))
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
