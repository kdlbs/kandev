// Package agentctl provides a client for communicating with agentctl running inside containers
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/mcp/plugintools"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// ErrMCPCatalogRefreshUnsupported reports that agentctl predates the refresh route.
var ErrMCPCatalogRefreshUnsupported = errors.New("agentctl MCP catalog refresh is unsupported")

// Client communicates with agentctl via HTTP and WebSocket
type Client struct {
	updateStage atomic.Pointer[updateStreamStage]
	baseURL     string
	httpClient  *http.Client
	// longRunningHTTPClient is used for long-running operations like inference prompts.
	// It has a much longer timeout (5 minutes) to accommodate LLM API calls.
	longRunningHTTPClient  *http.Client
	logger                 *logger.Logger
	executionID            string
	sessionID              string
	authToken              string // shared secret for Bearer auth
	builtinMCPScopedRoutes bool
	processGeneration      uint64
	acpProtocolVersion     uint16
	runtimeGuard           *runtimeBindingGuard

	// Optional trace context for session-scoped spans in background goroutines.
	// When set, stream read loops use this as parent context for tracing instead of context.Background().
	traceCtx context.Context

	// WebSocket connections for streaming
	agentStreamConn     *websocket.Conn
	updatesDial         *updatesStreamDial
	updatesDialSequence uint64
	workspaceStreamConn *websocket.Conn
	// workspaceStream is the most-recent workspace stream returned by
	// StreamWorkspace, retained so Client.Close can wait for its read/write
	// goroutines to drain. Cleared by readWorkspaceStream's defer once the
	// stream tears down.
	workspaceStream *WorkspaceStream
	// closed flips to true on Client.Close and prevents new StreamWorkspace
	// dials from leaking goroutines past the close barrier. Agent (updates)
	// stream is not gated on this flag because the cascade flow legitimately
	// stops + restarts the agent stream on the same client; gating it would
	// strand workflow step transitions on a closed client.
	closed       bool
	mu           sync.RWMutex
	runtimeConns map[*websocket.Conn]func() bool
	// endpointTransport is present only for plugin-managed remote environments.
	// It resolves a short-lived connection lease for every new request.
	endpointTransport *endpointRoundTripper

	// Shared write mutex for agent stream (used by StreamUpdates and sendStreamRequest)
	streamWriteMu sync.Mutex

	// Pending request/response tracking for agent stream
	pendingRequests     map[string]chan *ws.Message
	pendingRequestConns map[string]*websocket.Conn
	pendingMu           sync.Mutex

	// lastSessionModelState is populated by session/new, session/reset, and
	// session/load responses and by asynchronous session_models events. Lifecycle
	// policy evaluation can use it before the event reaches its handler.
	lastSessionModelState  *streams.SessionModelState
	lastVerifiedModelState *streams.SessionModelState

	// Session capabilities are populated by the ACP initialize response and
	// used by idle-session MCP reconfiguration to choose resume versus load.
	sessionCapabilitiesKnown bool
	supportsSessionResume    bool
	supportsSessionLoad      bool

	// lastAttachmentAttemptID is returned by session/load and session/resume
	// after the backend starts its evidence timeline.
	lastAttachmentAttemptID string
	// sessionSource is the adapter handshake epoch reported by the most recent
	// accepted New/Load/Resume/Reset, bound to the process generation current
	// when it was recorded. Zero means no handshake evidence.
	sessionSource catalogSessionSource
	// durableDelivery records the agentctl transport capability returned during
	// initialize. It is separate from ACP capabilities because it describes the
	// retained agentctl-to-backend journal rather than the native harness.
	durableDelivery *DurableDeliveryInfo
	// deliveryStatus is populated by authenticated recovery discovery. It lets
	// a newly constructed client carry the adopted owner's capability and
	// identity before any prompt or ACP operation is considered.
	deliveryStatus        *DeliveryStatus
	deliveryTransport     *deliveryTransportStatus
	deliveryStatusRequest uint64
	deliveryStatusApplied uint64
	deliveryStatusFull    uint64

	// lastDeliverySubmissionID is the immutable agentctl record returned for
	// the most recent accepted prompt. It lets lifecycle reconcile a disconnect
	// even when no terminal event reached the backend yet.
	lastDeliverySubmissionID string

	// promptCancelMu guards promptCancelCh, which is closed and replaced when
	// Cancel is called so any in-flight prompt recovery retry aborts promptly
	// without resubmitting a cancelled prompt.
	promptCancelMu sync.Mutex
	promptCancelCh chan struct{}
}

type updatesStreamDial struct {
	sequence     uint64
	ownerID      uint64
	ctx          context.Context
	streamCtx    context.Context
	cancel       context.CancelFunc
	streamCancel context.CancelFunc
	conn         net.Conn
	stopConn     func() bool
	retired      bool
}

type updatesStreamDialCleanup struct {
	cancel       context.CancelFunc
	streamCancel context.CancelFunc
	conn         net.Conn
	stopConn     func() bool
}

func (c *Client) setLastSessionModelState(state *streams.SessionModelState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if state == nil {
		c.lastSessionModelState = nil
		c.lastVerifiedModelState = nil
		return
	}
	if latest := c.lastSessionModelState; latest != nil &&
		state.SessionSettingsGeneration > 0 && state.SessionSettingsGeneration < latest.SessionSettingsGeneration {
		return
	}
	c.lastSessionModelState = cloneSessionModelState(state)
	if state.HasConfigOptionEvidence() {
		c.lastVerifiedModelState = c.lastSessionModelState
	}
}

// GetSessionModelEvidence returns the latest state and verified option report
// together so a newer model can invalidate earlier option evidence.
func (c *Client) GetSessionModelEvidence() (latest, verified *streams.SessionModelState) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneSessionModelState(c.lastSessionModelState), cloneSessionModelState(c.lastVerifiedModelState)
}

// GetLastSessionModelState returns the latest session model catalog observed
// in a session response or asynchronous session_models event.
func (c *Client) GetLastSessionModelState() *streams.SessionModelState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneSessionModelState(c.lastSessionModelState)
}

// SupportsSessionResume reports the capability negotiated by initialize.
func (c *Client) SupportsSessionResume() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.supportsSessionResume
}

// SupportsSessionLoad reports the capability negotiated by initialize.
func (c *Client) SupportsSessionLoad() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.supportsSessionLoad
}

// GetLastAttachmentAttemptID returns the most recent backend-owned MCP
// attachment attempt returned by an agentctl session operation.
func (c *Client) GetLastAttachmentAttemptID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastAttachmentAttemptID
}

func (c *Client) setSessionCapabilities(info *AgentInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessionCapabilitiesKnown = info != nil
	if info == nil {
		c.supportsSessionResume = false
		c.supportsSessionLoad = false
		return
	}
	c.supportsSessionResume = info.SupportsSessionResume
	c.supportsSessionLoad = info.SupportsSessionLoad
}

func (c *Client) setLastAttachmentAttemptID(attemptID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastAttachmentAttemptID = attemptID
}

func cloneSessionModelState(state *streams.SessionModelState) *streams.SessionModelState {
	if state == nil {
		return nil
	}
	cloned := *state
	cloned.VerifiedConfigOptionIDs = append([]string(nil), state.VerifiedConfigOptionIDs...)
	cloned.Models = append([]streams.SessionModelInfo(nil), state.Models...)
	cloned.ConfigOptions = append([]streams.ConfigOption(nil), state.ConfigOptions...)
	for i, model := range cloned.Models {
		if model.Meta == nil {
			continue
		}
		cloned.Models[i].Meta = make(map[string]any, len(model.Meta))
		for key, value := range model.Meta {
			cloned.Models[i].Meta[key] = value
		}
	}
	for i, option := range cloned.ConfigOptions {
		cloned.ConfigOptions[i].Options = append([]streams.ConfigOptionValue(nil), option.Options...)
	}
	return &cloned
}

// ClientOption configures optional Client settings.
type ClientOption func(*Client)

// WithExecutionID sets the execution ID used for tracing spans.
func WithExecutionID(id string) ClientOption {
	return func(c *Client) {
		c.executionID = id
	}
}

// WithSessionID sets the session ID used for tracing spans.
func WithSessionID(id string) ClientOption {
	return func(c *Client) {
		c.sessionID = id
	}
}

// WithBuiltinMCPScopedRoutes records the effective route mode accepted by
// this helper instance's create response or authenticated InstanceInfo.
func WithBuiltinMCPScopedRoutes(enabled bool) ClientOption {
	return func(c *Client) {
		c.builtinMCPScopedRoutes = enabled
	}
}

func WithACPProtocolVersion(version uint16) ClientOption {
	return func(c *Client) { c.acpProtocolVersion = version }
}

func (c *Client) SetACPProtocolVersion(version uint16) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.acpProtocolVersion = version
}

func (c *Client) ACPProtocolVersion() uint16 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.acpProtocolVersion
}

// WithAuthToken sets the Bearer token for authenticating requests to agentctl.
func WithAuthToken(token string) ClientOption {
	return func(c *Client) {
		c.authToken = token
	}
}

// SetTraceContext sets the trace context used as parent for spans created in
// background goroutines (stream read loops). Thread-safe: can be called after construction.
func (c *Client) SetTraceContext(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.traceCtx = ctx
}

// ProcessGeneration returns the most recent child generation started by this client.
func (c *Client) ProcessGeneration() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.processGeneration
}

// getTraceCtx returns the trace context for background operations.
// Returns context.Background() when no trace context is set.
func (c *Client) getTraceCtx() context.Context {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.traceCtx != nil {
		return c.traceCtx
	}
	return context.Background()
}

// StatusResponse from agentctl
type StatusResponse struct {
	DeliveryHealth struct {
		State               string                         `json:"state"`
		CancellationPending bool                           `json:"cancellation_pending"`
		ProducerPaused      bool                           `json:"producer_paused"`
		Capacity            journal.Capacity               `json:"capacity"`
		Failure             *types.DeliveryFailureSnapshot `json:"failure,omitempty"`
	} `json:"delivery_health"`
	RuntimeStorage *streams.RuntimeStorageSnapshot `json:"runtime_storage,omitempty"`
	AgentStatus    string                          `json:"agent_status"`
	ProcessInfo    map[string]interface{}          `json:"process_info"`
}

// IsAgentRunning returns true if the agent process is running or starting
// (i.e., the agent is active and should not be considered stale)
func (s *StatusResponse) IsAgentRunning() bool {
	return s.AgentStatus == "running" || s.AgentStatus == "starting"
}

// NewClient creates a new agentctl client
func NewClient(host string, port int, log *logger.Logger, opts ...ClientOption) *Client {
	return newClient(fmt.Sprintf("http://%s:%d", host, port), log, opts...)
}

func newClient(baseURL string, log *logger.Logger, opts ...ClientOption) *Client {
	c := &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		// Long-running HTTP client for inference prompts and other operations that may take minutes.
		// LLM inference calls can take 1-5 minutes depending on model, prompt complexity, and API load.
		longRunningHTTPClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		logger:              log.WithFields(zap.String("component", "agentctl-client")),
		pendingRequests:     make(map[string]chan *ws.Message),
		pendingRequestConns: make(map[string]*websocket.Conn),
	}
	for _, opt := range opts {
		opt(c)
	}
	// Install auth transport after options are applied so WithAuthToken takes effect.
	if c.authToken != "" {
		c.httpClient.Transport = &authTransport{token: c.authToken, base: c.httpClient.Transport}
		c.longRunningHTTPClient.Transport = &authTransport{token: c.authToken, base: c.longRunningHTTPClient.Transport}
	}
	// Stamp every outgoing request with the execution/instance ID so the
	// agentctl-server's middleware can reject stale clients whose port
	// was recycled to a new instance. The header is informational —
	// see instanceIDGuard in apps/backend/internal/agentctl/server/api.
	if c.executionID != "" {
		c.httpClient.Transport = &instanceIDTransport{instanceID: c.executionID, base: c.httpClient.Transport}
		c.longRunningHTTPClient.Transport = &instanceIDTransport{instanceID: c.executionID, base: c.longRunningHTTPClient.Transport}
	}
	if c.runtimeGuard != nil {
		c.httpClient.Transport = &runtimeBindingTransport{guard: c.runtimeGuard, base: c.httpClient.Transport}
		c.longRunningHTTPClient.Transport = &runtimeBindingTransport{guard: c.runtimeGuard, base: c.longRunningHTTPClient.Transport}
	}
	return c
}

// RuntimeEpoch returns the local agentctl generation bound to this client, or
// zero for executor-owned clients that do not use the backend local runtime.
func (c *Client) RuntimeEpoch() uint64 {
	if c == nil || c.runtimeGuard == nil || c.runtimeGuard.binding == nil {
		return 0
	}
	return c.runtimeGuard.binding.epoch
}

// RuntimeProcessID reports the local agentctl process identity bound to this
// client, or zero when the client belongs to another executor.
func (c *Client) RuntimeProcessID() int {
	if c == nil || c.runtimeGuard == nil || c.runtimeGuard.binding == nil {
		return 0
	}
	return c.runtimeGuard.binding.processID
}

// RuntimeProcessIdentity retains the authenticated local runtime's birth identity.
func (c *Client) RuntimeProcessIdentity() processidentity.Identity {
	if c == nil || c.runtimeGuard == nil || c.runtimeGuard.binding == nil {
		return processidentity.Identity{}
	}
	return c.runtimeGuard.binding.processIdentity
}

// RuntimeCurrent reports whether this client still targets the published
// local runtime generation. Clients owned by remote executors are unbound and
// remain current for this purpose.
func (c *Client) RuntimeCurrent() bool {
	return c == nil || c.runtimeGuard == nil || c.runtimeGuard.current()
}

// RuntimeBoundContext returns a context canceled when this client's local
// runtime generation is retired. The caller must invoke the returned cancel
// function when the operation ends.
func (c *Client) RuntimeBoundContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if c == nil {
		return nil, func() {}, errors.New("agentctl client is nil")
	}
	return c.runtimeGuard.bindContext(ctx)
}

func (c *Client) beginUpdatesStreamDial(ctx context.Context) (*updatesStreamDial, context.Context, error) {
	return c.beginUpdatesStreamDialWithParent(ctx, ctx)
}

func (c *Client) beginUpdatesStreamDialWithParent(ctx, dialParent context.Context) (*updatesStreamDial, context.Context, error) {
	streamCtx, streamCancel, err := c.RuntimeBoundContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	dialCtx, cancelDial := context.WithCancelCause(dialParent)
	stopBinding := context.AfterFunc(streamCtx, func() { cancelDial(streamCtx.Err()) })
	dialCancel := func() {
		stopBinding()
		cancelDial(context.Canceled)
	}
	attempt := &updatesStreamDial{
		ctx:          dialCtx,
		streamCtx:    streamCtx,
		cancel:       dialCancel,
		streamCancel: streamCancel,
	}

	c.mu.Lock()
	if exclusiveUpdatesDial(ctx) && (c.agentStreamConn != nil || c.updatesDial != nil) {
		c.mu.Unlock()
		dialCancel()
		streamCancel()
		return nil, nil, ErrUpdatesStreamAlreadyActive
	}
	c.updatesDialSequence++
	attempt.sequence = c.updatesDialSequence
	previous := c.takeUpdatesStreamDialLocked()
	c.updatesDial = attempt
	c.mu.Unlock()
	closeUpdatesStreamDial(previous)

	return attempt, streamCtx, nil
}

func (c *Client) takeUpdatesStreamDialLocked() updatesStreamDialCleanup {
	attempt := c.updatesDial
	if attempt == nil {
		return updatesStreamDialCleanup{}
	}
	c.updatesDial = nil
	attempt.retired = true
	cleanup := updatesStreamDialCleanup{
		cancel:       attempt.cancel,
		streamCancel: attempt.streamCancel,
		conn:         attempt.conn,
		stopConn:     attempt.stopConn,
	}
	attempt.conn = nil
	attempt.stopConn = nil
	return cleanup
}

func closeUpdatesStreamDial(cleanup updatesStreamDialCleanup) {
	if cleanup.stopConn != nil {
		cleanup.stopConn()
	}
	if cleanup.cancel != nil {
		cleanup.cancel()
	}
	if cleanup.streamCancel != nil {
		cleanup.streamCancel()
	}
	if cleanup.conn != nil {
		_ = cleanup.conn.Close()
	}
}

func (c *Client) registerUpdatesStreamDialConn(attempt *updatesStreamDial, conn net.Conn) error {
	stopConn := context.AfterFunc(attempt.ctx, func() { _ = conn.Close() })
	c.mu.Lock()
	if attempt.retired || c.updatesDial != attempt || c.updatesDialSequence != attempt.sequence || attempt.ctx.Err() != nil {
		err := attempt.ctx.Err()
		c.mu.Unlock()
		stopConn()
		_ = conn.Close()
		if err != nil {
			return err
		}
		return context.Canceled
	}
	attempt.conn = conn
	attempt.stopConn = stopConn
	c.mu.Unlock()
	return nil
}

func (c *Client) retireUpdatesStreamDial(attempt *updatesStreamDial) {
	c.mu.Lock()
	var cleanup updatesStreamDialCleanup
	if c.updatesDial == attempt {
		c.updatesDialSequence++
		cleanup = c.takeUpdatesStreamDialLocked()
	}
	c.mu.Unlock()
	closeUpdatesStreamDial(cleanup)
}

func (c *Client) completeUpdatesStreamDial(
	attempt *updatesStreamDial,
	conn *websocket.Conn,
) (context.CancelFunc, error) {
	stopStream := context.AfterFunc(attempt.streamCtx, func() { _ = conn.Close() })
	c.mu.Lock()
	if attempt.retired || c.updatesDial != attempt || c.updatesDialSequence != attempt.sequence || attempt.ctx.Err() != nil || attempt.streamCtx.Err() != nil {
		err := updatesStreamDialContextError(attempt)
		if err == nil {
			err = context.Canceled
		}
		var cleanup updatesStreamDialCleanup
		if c.updatesDial == attempt {
			c.updatesDialSequence++
			cleanup = c.takeUpdatesStreamDialLocked()
		}
		c.mu.Unlock()
		return rejectCompletedUpdatesStreamDial(stopStream, cleanup, conn, err)
	}

	stopConn := attempt.stopConn
	if stopConn != nil && !stopConn() {
		c.updatesDialSequence++
		cleanup := c.takeUpdatesStreamDialLocked()
		c.mu.Unlock()
		return rejectCompletedUpdatesStreamDial(stopStream, cleanup, conn, context.Canceled)
	}
	if err := updatesStreamDialContextError(attempt); err != nil {
		c.updatesDialSequence++
		cleanup := c.takeUpdatesStreamDialLocked()
		c.mu.Unlock()
		return rejectCompletedUpdatesStreamDial(stopStream, cleanup, conn, err)
	}

	attempt.stopConn = nil
	attempt.conn = nil
	attempt.retired = true
	c.updatesDial = nil
	c.agentStreamConn = conn
	attempt.ownerID = updateStreamStageOwnerSequence.Add(1)
	streamCancel := attempt.streamCancel
	dialCancel := attempt.cancel
	c.mu.Unlock()

	if err := updatesStreamDialContextError(attempt); err != nil {
		c.mu.Lock()
		if c.agentStreamConn == conn {
			c.agentStreamConn = nil
		}
		c.mu.Unlock()
		stopStream()
		_ = conn.Close()
		dialCancel()
		streamCancel()
		return nil, err
	}
	dialCancel()
	return func() {
		stopStream()
		streamCancel()
	}, nil
}

func rejectCompletedUpdatesStreamDial(
	stopStream func() bool,
	cleanup updatesStreamDialCleanup,
	conn *websocket.Conn,
	err error,
) (context.CancelFunc, error) {
	stopStream()
	closeUpdatesStreamDial(cleanup)
	_ = conn.Close()
	return nil, err
}

func updatesStreamDialContextError(attempt *updatesStreamDial) error {
	if err := attempt.ctx.Err(); err != nil {
		return err
	}
	if err := attempt.streamCtx.Err(); err != nil {
		return err
	}
	return nil
}

func (c *Client) takeUpdatesStreamLocked() (updatesStreamDialCleanup, *websocket.Conn) {
	c.updatesDialSequence++
	cleanup := c.takeUpdatesStreamDialLocked()
	conn := c.agentStreamConn
	c.agentStreamConn = nil
	return cleanup, conn
}

func closeUpdatesStream(cleanup updatesStreamDialCleanup, conn *websocket.Conn) {
	closeUpdatesStreamDial(cleanup)
	if conn != nil {
		_ = conn.Close()
	}
}

// ProxyTransport returns the authenticated upstream transport for browser
// gateway proxies. Provider leases, host authentication and instance fencing
// apply to HTTP and upgrades alike, while backend-only actions are refused.
func (c *Client) ProxyTransport() http.RoundTripper {
	base := http.DefaultTransport
	switch {
	case c.endpointTransport != nil:
		base = c.endpointTransport
	case c.httpClient.Transport != nil:
		base = c.httpClient.Transport
	}
	return browserProxyTransport{base: base}
}

// authTransport is an http.RoundTripper that injects an Authorization header.
type authTransport struct {
	token string
	base  http.RoundTripper
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	r.Header.Set(types.ProviderMCPReplacementHeader, "1")
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

// instanceIDTransport is an http.RoundTripper that injects the
// X-Instance-ID header so the agentctl-server can reject requests
// whose port has been recycled to a different instance.
type instanceIDTransport struct {
	instanceID string
	base       http.RoundTripper
}

func (t *instanceIDTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("X-Instance-ID", t.instanceID)
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

// wsAuthHeaders returns HTTP headers for WebSocket dial calls.
func (c *Client) wsAuthHeaders() http.Header {
	h := http.Header{}
	h.Set("X-Kandev-Delivery-Version", "2")
	h.Set(journal.RichOutputProjectionHeader, journal.RichOutputProjectionVersion)
	h.Set(types.ProviderMCPReplacementHeader, "1")
	if c.authToken != "" {
		h.Set("Authorization", "Bearer "+c.authToken)
	}
	if c.executionID != "" {
		h.Set("X-Instance-ID", c.executionID)
	}
	return h
}

// Health checks if agentctl is healthy
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/health", nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &AgentctlTransportError{Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check failed: %d", resp.StatusCode)
	}
	return nil
}

// GetStatus returns the agent status
func (c *Client) GetStatus(ctx context.Context) (*StatusResponse, error) {
	ctx, span := tracing.TraceHTTPRequest(ctx, "GET", "/api/v1/status", c.executionID)
	defer span.End()

	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/v1/status", nil)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpErr := fmt.Errorf("status request failed with status %d: %s", resp.StatusCode, string(respBody))
		tracing.TraceHTTPResponse(span, resp.StatusCode, httpErr)
		return nil, httpErr
	}

	var status StatusResponse
	if err := json.Unmarshal(respBody, &status); err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return nil, fmt.Errorf("failed to parse status response (status %d, body: %s): %w", resp.StatusCode, truncateBody(respBody), err)
	}

	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return &status, nil
}

// InstanceID reports the helper instance identity this client is pinned to.
// It is the construction-time execution/instance ID sent as X-Instance-ID, not
// a host execution ID that a replacement helper might reuse.
func (c *Client) InstanceID() string {
	if c == nil {
		return ""
	}
	return c.executionID
}

// BuiltinMCPScopedRoutes reports the effective native MCP route mode accepted
// for this helper instance. It never derives the mode from its identity.
func (c *Client) BuiltinMCPScopedRoutes() bool {
	if c == nil {
		return false
	}
	return c.builtinMCPScopedRoutes
}

// ConfigureAgent configures the agent command. Must be called before Start().
// continueCommand is optional — when set, the adapter uses it for one-shot follow-up prompts.
func (c *Client) ConfigureAgent(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, wrapper ...launchwrapper.Spec) error {
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, false, nil, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureAgentWithEnvironment configures the agent with a complete effective
// environment. The agentctl instance replaces its indexed Git configuration
// block while preserving ordinary instance variables. Use this when the
// caller has already composed inherited and generated environment sources.
func (c *Client) ConfigureAgentWithEnvironment(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, wrapper ...launchwrapper.Spec) error {
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, true, false, nil, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureAgentWithProjectDelivery configures the agent command together with
// execution-bound evidence that the host materialized selected packages into a
// project configuration file. A helper must advertise
// types.ProjectMCPDeliveryCapability before a caller sends dependent evidence.
func (c *Client) ConfigureAgentWithProjectDelivery(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, delivery *types.ProjectMCPDelivery, wrapper ...launchwrapper.Spec) error {
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, false, delivery, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureAgentWithProjectDeliveryAndInstallContext sends optional
// authenticated installer provenance for reusable managed npm repairs. Older
// peers ignore the unknown field and keep their private recovery path.
func (c *Client) ConfigureAgentWithProjectDeliveryAndInstallContext(
	ctx context.Context,
	command string,
	agentArgs []string,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	wrapper ...launchwrapper.Spec,
) error {
	if installContext != nil {
		if err := c.RequireCapability(ctx, types.ManagedRuntimeRepairReuseCapability); err != nil {
			installContext = nil
		}
	}
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, false, delivery, installContext, opencode.Runtime{}, wrapper...)
}

// ConfigureAgentRuntime sends the resolved runtime atomically with its command and environment.
func (c *Client) ConfigureAgentRuntime(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, runtime opencode.Runtime, wrapper launchwrapper.Spec) error {
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, false, nil, nil, runtime, wrapper)
}

// ConfigureAgentRuntimeWithProjectDelivery sends the resolved runtime together
// with execution-bound project delivery evidence. A helper must advertise
// types.ProjectMCPDeliveryCapability before a caller sends dependent evidence.
func (c *Client) ConfigureAgentRuntimeWithProjectDelivery(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, delivery *types.ProjectMCPDelivery, runtime opencode.Runtime, wrapper launchwrapper.Spec) error {
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, false, delivery, nil, runtime, wrapper)
}

// ConfigureAgentRuntimeWithProjectDeliveryAndInstallContext sends the resolved
// runtime with delivery evidence and optional authenticated installer
// provenance. Older peers ignore the unknown fields and keep their private
// recovery path.
func (c *Client) ConfigureAgentRuntimeWithProjectDeliveryAndInstallContext(
	ctx context.Context,
	command string,
	agentArgs []string,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper launchwrapper.Spec,
	preferACPV2 bool,
) error {
	if installContext != nil {
		if err := c.RequireCapability(ctx, types.ManagedRuntimeRepairReuseCapability); err != nil {
			installContext = nil
		}
	}
	return c.configureAgent(ctx, command, agentArgs, env, continueCommand, continueArgs, false, preferACPV2, delivery, installContext, runtime, wrapper)
}

type configureAgentPayload struct {
	OpenCodeRuntime             opencode.Runtime                    `json:"opencode_runtime,omitzero"`
	LaunchWrapper               launchwrapper.Spec                  `json:"launch_wrapper,omitzero"`
	Command                     string                              `json:"command"`
	AgentArgs                   *[]string                           `json:"agent_args,omitempty"`
	ContinueCommand             string                              `json:"continue_command,omitempty"`
	ContinueArgs                *[]string                           `json:"continue_args,omitempty"`
	Env                         map[string]string                   `json:"env,omitempty"`
	AgentAuthMode               string                              `json:"agent_auth_mode,omitempty"`
	AgentAuthModeExplicit       bool                                `json:"agent_auth_mode_explicit,omitempty"`
	AgentProviderEnvKeys        []string                            `json:"agent_provider_env_keys,omitempty"`
	AgentProviderEnvKeyPrefixes []string                            `json:"agent_provider_env_key_prefixes,omitempty"`
	ReplaceEnv                  bool                                `json:"replace_env,omitempty"`
	PreferACPV2                 bool                                `json:"prefer_acp_v2,omitempty"`
	ProjectMCPDelivery          *types.ProjectMCPDelivery           `json:"project_mcp_delivery,omitempty"`
	InstallContext              *types.ManagedRuntimeInstallContext `json:"install_context,omitempty"`
}

// ConfigureAgentRuntimeWithAuthPolicy sends the resolved child authentication
// policy atomically with the command and environment. A helper must advertise
// AgentAuthPolicyCapability; otherwise the caller must use its replacement
// path and this call fails closed.
func (c *Client) ConfigureAgentRuntimeWithAuthPolicy(
	ctx context.Context,
	command string,
	agentArgs []string,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper launchwrapper.Spec,
	preferACPV2 bool,
	authMode string,
	authModeExplicit bool,
	providerEnvKeys []string,
	providerEnvKeyPrefixes []string,
) error {
	if authMode != "" {
		if err := c.RequireCapability(ctx, types.AgentAuthPolicyCapability); err != nil {
			return err
		}
	}
	if installContext != nil {
		if err := c.RequireCapability(ctx, types.ManagedRuntimeRepairReuseCapability); err != nil {
			installContext = nil
		}
	}
	return c.configureAgentWithAuthPolicy(ctx, command, agentArgs, env, continueCommand, continueArgs,
		false, preferACPV2, delivery, installContext, runtime, []launchwrapper.Spec{wrapper},
		authMode, authModeExplicit, providerEnvKeys, providerEnvKeyPrefixes)
}

func (c *Client) configureAgent(ctx context.Context, command string, agentArgs []string, env map[string]string, continueCommand string, continueArgs []string, replaceEnv, preferACPV2 bool, delivery *types.ProjectMCPDelivery, installContext *types.ManagedRuntimeInstallContext, runtime opencode.Runtime, wrapper ...launchwrapper.Spec) error {
	return c.configureAgentWithAuthPolicy(ctx, command, agentArgs, env, continueCommand, continueArgs,
		replaceEnv, preferACPV2, delivery, installContext, runtime, wrapper, "", false, nil, nil)
}

func (c *Client) configureAgentWithAuthPolicy(
	ctx context.Context,
	command string,
	agentArgs []string,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	replaceEnv, preferACPV2 bool,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper []launchwrapper.Spec,
	authMode string, authModeExplicit bool,
	providerEnvKeys []string,
	providerEnvKeyPrefixes []string,
) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "POST", "/api/v1/agent/configure", c.executionID)
	defer span.End()

	spec := launchwrapper.Spec{}
	if len(wrapper) > 0 {
		spec = wrapper[0]
	}
	if err := c.requireLaunchWrapper(ctx, spec); err != nil {
		return err
	}
	payload := configureAgentPayload{
		OpenCodeRuntime:             runtime,
		LaunchWrapper:               spec,
		Command:                     command,
		ContinueCommand:             continueCommand,
		Env:                         env,
		AgentAuthMode:               authMode,
		AgentAuthModeExplicit:       authModeExplicit,
		AgentProviderEnvKeys:        providerEnvKeys,
		AgentProviderEnvKeyPrefixes: providerEnvKeyPrefixes,
		ReplaceEnv:                  replaceEnv,
		PreferACPV2:                 preferACPV2,
		ProjectMCPDelivery:          delivery.Clone(),
		InstallContext:              installContext.Clone(),
	}
	if agentArgs != nil {
		payload.AgentArgs = &agentArgs
	}
	if continueArgs != nil {
		payload.ContinueArgs = &continueArgs
	}

	body, err := json.Marshal(payload)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/agent/configure", bytes.NewReader(body))
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if err := validateConfigureResponse(resp.StatusCode, respBody); err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return err
	}

	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return nil
}

// validateConfigureResponse rejects transport and host-configured failures
// without decoding into accepted agent state.
func validateConfigureResponse(status int, body []byte) error {
	var result struct {
		Success   bool   `json:"success"`
		Error     string `json:"error,omitempty"`
		ErrorCode string `json:"error_code,omitempty"`
	}
	decodeErr := json.Unmarshal(body, &result)
	if result.ErrorCode == types.AgentConfigureErrorCodeAgentRunning {
		return fmt.Errorf("configure failed: %w: %s", ErrConfigureWhileRunning, result.Error)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("configure request failed with status %d: %s", status, string(body))
	}
	if decodeErr != nil {
		return fmt.Errorf("failed to parse configure response (status %d, body: %s): %w", status, truncateBody(body), decodeErr)
	}
	if !result.Success {
		return fmt.Errorf("configure failed: %s", result.Error)
	}
	return nil
}

// SetMcpMode changes the MCP tool mode on the agentctl instance.
// This reconfigures which MCP tools are available to the agent.
func (c *Client) SetMcpMode(ctx context.Context, mode string) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "PUT", "/api/v1/mcp/mode", c.executionID)
	defer span.End()

	body, err := json.Marshal(struct {
		Mode string `json:"mode"`
	}{Mode: mode})
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "PUT", c.baseURL+"/api/v1/mcp/mode", bytes.NewReader(body))
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readResponseBody(resp)
		httpErr := fmt.Errorf("set MCP mode failed with status %d: %s", resp.StatusCode, string(respBody))
		tracing.TraceHTTPResponse(span, resp.StatusCode, httpErr)
		return httpErr
	}

	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return nil
}

// SetMcpProviders replaces the provider capabilities advertised by task-mode
// MCP tools on the agentctl instance.
func (c *Client) SetMcpProviders(ctx context.Context, providers []string) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "PUT", "/api/v1/mcp/providers", c.executionID)
	defer span.End()

	body, err := json.Marshal(struct {
		Providers []string `json:"mcp_providers"`
	}{Providers: providers})
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "PUT", c.baseURL+"/api/v1/mcp/providers", bytes.NewReader(body))
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readResponseBody(resp)
		httpErr := fmt.Errorf("set MCP providers failed with status %d: %s", resp.StatusCode, string(respBody))
		tracing.TraceHTTPResponse(span, resp.StatusCode, httpErr)
		return httpErr
	}

	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return nil
}

// SetPluginTools replaces the plugin-contributed MCP catalog on agentctl.
func (c *Client) SetPluginTools(ctx context.Context, snapshot plugintools.Snapshot) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "PUT", "/api/v1/mcp/plugin-tools", c.executionID)
	defer span.End()
	body, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", c.baseURL+"/api/v1/mcp/plugin-tools", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readResponseBody(resp)
		return fmt.Errorf("set plugin tools failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// RefreshMCPCatalog notifies active MCP clients that the tool catalog changed.
func (c *Client) RefreshMCPCatalog(ctx context.Context) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "POST", "/api/v1/mcp/refresh-catalog", c.executionID)
	defer span.End()

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/mcp/refresh-catalog", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readResponseBody(resp)
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %s", ErrMCPCatalogRefreshUnsupported, string(respBody))
		}
		return fmt.Errorf("refresh MCP catalog failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// StreamCanvasSource requests the assigned canvas source root from agentctl.
// The response is a bounded tar stream and must be closed by the caller. The
// route is deliberately kept in the agentctl client so every executor type
// uses the same authenticated transfer contract.
func (c *Client) StreamCanvasSource(ctx context.Context, root string) (io.ReadCloser, error) {
	ctx, span := tracing.TraceHTTPRequest(ctx, "POST", types.CanvasSourceTransferPath, c.executionID)
	defer span.End()

	body, err := json.Marshal(types.CanvasSourceTransferRequest{Root: root})
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+types.CanvasSourceTransferPath, bytes.NewReader(body))
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if readErr != nil {
			tracing.TraceHTTPResponse(span, resp.StatusCode, readErr)
			return nil, fmt.Errorf("canvas source request failed with status %d: %w", resp.StatusCode, readErr)
		}
		httpErr := fmt.Errorf("canvas source request failed with status %d: %s", resp.StatusCode, string(responseBody))
		tracing.TraceHTTPResponse(span, resp.StatusCode, httpErr)
		return nil, httpErr
	}
	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return resp.Body, nil
}

// Start starts the agent process and returns the full command that was executed.
func (c *Client) Start(ctx context.Context) (string, error) {
	return c.start(ctx, nil, nil)
}

// StartWithCopilotAppToken delivers one Copilot App access token at the
// authenticated start boundary. The token is not part of configuration.
func (c *Client) StartWithCopilotAppToken(ctx context.Context, token string) (string, error) {
	if token == "" {
		return c.Start(ctx)
	}
	if err := c.RequireCapability(ctx, types.CopilotAppCredentialCapability); err != nil {
		return "", err
	}
	return c.start(ctx, nil, &types.StartOptions{CopilotAppToken: token})
}

// StartWithManagedRuntimePreparation sends a generation-bound private
// preparation directive only after the agentctl advertises support for it.
func (c *Client) StartWithManagedRuntimePreparation(
	ctx context.Context,
	directive types.ManagedRuntimePreparationDirective,
) (string, error) {
	if err := c.RequireCapability(ctx, types.ManagedRuntimePrivatePreparationCapability); err != nil {
		return "", err
	}
	return c.start(ctx, &directive, nil)
}

// StartWithManagedRuntimePreparationAndCopilotAppToken combines prepared
// runtime recovery with one-shot Copilot App credential delivery.
func (c *Client) StartWithManagedRuntimePreparationAndCopilotAppToken(
	ctx context.Context,
	directive types.ManagedRuntimePreparationDirective,
	token string,
) (string, error) {
	if err := c.RequireCapability(ctx, types.ManagedRuntimePrivatePreparationCapability); err != nil {
		return "", err
	}
	if err := c.RequireCapability(ctx, types.CopilotAppCredentialCapability); err != nil {
		return "", err
	}
	return c.start(ctx, &directive, &types.StartOptions{CopilotAppToken: token})
}

// StartRejectedError reports that agentctl answered a start request without
// starting the agent. The response text is retained for backend logging;
// durable projections use only bounded evidence.
type StartRejectedError struct {
	StatusCode    int
	AgentctlError string
	message       string
}

func (e *StartRejectedError) Error() string {
	return e.message
}

// AgentctlTransportError marks a request failure at the agentctl HTTP
// boundary. It does not include HTTP status or response-body failures.
type AgentctlTransportError struct {
	Cause error
}

func (e *AgentctlTransportError) Error() string {
	if e == nil || e.Cause == nil {
		return "agentctl transport failed"
	}
	return e.Cause.Error()
}

func (e *AgentctlTransportError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (c *Client) start(
	ctx context.Context,
	preparation *types.ManagedRuntimePreparationDirective,
	options *types.StartOptions,
) (string, error) {
	c.mu.Lock()
	c.processGeneration = 0
	c.mu.Unlock()
	ctx, span := tracing.TraceHTTPRequest(ctx, "POST", "/api/v1/start", c.executionID)
	defer span.End()

	body, err := encodeStartBody(preparation, options)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/start", body)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return "", err
	}
	httpClient := c.httpClient
	if preparation != nil {
		httpClient = c.longRunningHTTPClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &AgentctlTransportError{Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := readResponseBody(resp)
	if err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return "", fmt.Errorf("failed to read response body: %w", err)
	}
	result, err := decodeStartResult(resp.StatusCode, respBody)
	if err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return "", err
	}
	c.mu.Lock()
	c.processGeneration = result.ProcessGeneration
	c.mu.Unlock()
	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return result.Command, nil
}

func encodeStartBody(
	preparation *types.ManagedRuntimePreparationDirective,
	options *types.StartOptions,
) (io.Reader, error) {
	if preparation == nil && options == nil {
		return nil, nil
	}
	payload := struct {
		Preparation     *types.ManagedRuntimePreparationDirective `json:"preparation,omitempty"`
		CopilotAppToken string                                    `json:"copilot_app_token,omitempty"`
	}{Preparation: preparation}
	if options != nil {
		payload.CopilotAppToken = options.CopilotAppToken
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode start options: %w", err)
	}
	return bytes.NewReader(encoded), nil
}

type startResponse struct {
	Success           bool   `json:"success"`
	Command           string `json:"command,omitempty"`
	ProcessGeneration uint64 `json:"process_generation,omitempty"`
	Error             string `json:"error,omitempty"`
}

func decodeStartResult(status int, respBody []byte) (startResponse, error) {
	if status < 200 || status >= 300 {
		var rejected struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(respBody, &rejected)
		return startResponse{}, &StartRejectedError{
			StatusCode:    status,
			AgentctlError: rejected.Error,
			message:       fmt.Sprintf("start request failed with status %d: %s", status, string(respBody)),
		}
	}
	var result startResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return startResponse{}, fmt.Errorf(
			"failed to parse start response (status %d, body: %s): %w",
			status, truncateBody(respBody), err,
		)
	}
	if !result.Success {
		return startResponse{}, &StartRejectedError{
			StatusCode:    status,
			AgentctlError: result.Error,
			message:       "start failed: " + result.Error,
		}
	}
	return result, nil
}

// Stop stops the agent process
func (c *Client) Stop(ctx context.Context) error {
	return c.stopAgentEndpoint(ctx, "/api/v1/stop", "stop")
}

// StopAgentProcess stops only the agent subprocess and preserves workspace tools.
func (c *Client) StopAgentProcess(ctx context.Context) error {
	return c.stopAgentEndpoint(ctx, "/api/v1/agent/stop", "stop agent process")
}

func (c *Client) stopAgentEndpoint(ctx context.Context, path, operation string) error {
	ctx, span := tracing.TraceHTTPRequest(ctx, "POST", path, c.executionID)
	defer span.End()

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+path, nil)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		tracing.TraceHTTPResponse(span, 0, err)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpErr := fmt.Errorf("%s request failed with status %d: %s", operation, resp.StatusCode, string(respBody))
		tracing.TraceHTTPResponse(span, resp.StatusCode, httpErr)
		return httpErr
	}

	var result struct {
		Success bool   `json:"success"`
		Error   string `json:"error,omitempty"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		tracing.TraceHTTPResponse(span, resp.StatusCode, err)
		return fmt.Errorf("failed to parse %s response (status %d, body: %s): %w", operation, resp.StatusCode, truncateBody(respBody), err)
	}
	if !result.Success {
		stopErr := fmt.Errorf("%s failed: %s", operation, result.Error)
		tracing.TraceHTTPResponse(span, resp.StatusCode, stopErr)
		return stopErr
	}

	tracing.TraceHTTPResponse(span, resp.StatusCode, nil)
	return nil
}

// WaitForReady waits until agentctl is ready to accept requests
func (c *Client) WaitForReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var lastProbeError error

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := ctx.Err(); err != nil {
				return err
			}
			if time.Now().After(deadline) {
				var transportErr *AgentctlTransportError
				if errors.As(lastProbeError, &transportErr) {
					return fmt.Errorf("timeout waiting for agentctl to be ready: %w", transportErr)
				}
				return fmt.Errorf("timeout waiting for agentctl to be ready")
			}

			if err := c.Health(ctx); err == nil {
				c.logger.Info("agentctl is ready")
				return nil
			} else if ctx.Err() != nil {
				return ctx.Err()
			} else {
				lastProbeError = err
			}
		}
	}
}

// Re-export VS Code types from shared types package.
type (
	VscodeStartResponse  = types.VscodeStartResponse
	VscodeStatusResponse = types.VscodeStatusResponse
	VscodeStopResponse   = types.VscodeStopResponse
)

// StartVscode starts the code-server with the given theme.
// The port is allocated by agentctl using an OS-assigned random port.
func (c *Client) StartVscode(ctx context.Context, theme string) (*VscodeStartResponse, error) {
	payload := struct {
		Theme string `json:"theme,omitempty"`
	}{Theme: theme}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/vscode/start", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("vscode start failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var result VscodeStartResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse vscode start response: %w", err)
	}
	return &result, nil
}

// StopVscode stops the code-server.
func (c *Client) StopVscode(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/vscode/stop", nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readResponseBody(resp)
		return fmt.Errorf("vscode stop failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// VscodeOpenFile opens a file in the running VS Code instance via agentctl.
func (c *Client) VscodeOpenFile(ctx context.Context, path string, line, col int) error {
	payload := types.VscodeOpenFileRequest{
		Path: path,
		Line: line,
		Col:  col,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/vscode/open-file", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("vscode open-file failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var result types.VscodeOpenFileResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return fmt.Errorf("failed to parse vscode open-file response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("vscode open-file failed: %s", result.Error)
	}
	return nil
}

// VscodeStatus returns the current code-server state.
func (c *Client) VscodeStatus(ctx context.Context) (*VscodeStatusResponse, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/v1/vscode/status", nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readResponseBody(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("vscode status failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var result VscodeStatusResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse vscode status response: %w", err)
	}
	return &result, nil
}

// BaseURL returns the base URL of the agentctl client
func (c *Client) BaseURL() string {
	return c.baseURL
}

// AuthToken returns the Bearer token used for authenticating requests to agentctl.
// Returns empty string if no token is configured.
func (c *Client) AuthToken() string {
	if c.endpointTransport != nil {
		return c.endpointTransport.authTokenValue()
	}
	return c.authToken
}

// Host returns the host portion (without port) of the agentctl client URL.
func (c *Client) Host() string {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return c.baseURL
	}
	return parsed.Hostname()
}

// Re-export types from types package for convenience.
// These types are defined in the streams subpackage and re-exported through types.
type (
	GitStatusUpdate             = types.GitStatusUpdate
	GitCommitNotification       = types.GitCommitNotification
	GitResetNotification        = types.GitResetNotification
	GitBranchSwitchNotification = types.GitBranchSwitchNotification
	WorktreeInventory           = types.WorktreeInventory
	WorktreeInventoryEntry      = types.WorktreeInventoryEntry
	WorkspaceRootFile           = types.WorkspaceRootFile
	WorkspaceRootDestination    = types.WorkspaceRootDestination
	WorkspaceRootFiles          = types.WorkspaceRootFiles
	FileInfo                    = types.FileInfo
	FileEntry                   = types.FileEntry
	FileTreeNode                = types.FileTreeNode
	FileTreeRequest             = types.FileTreeRequest
	FileTreeResponse            = types.FileTreeResponse
	FileContentRequest          = types.FileContentRequest
	FileContentResponse         = types.FileContentResponse
	FileChangeNotification      = types.FileChangeNotification
	ShellMessage                = types.ShellMessage
	ShellStatusResponse         = types.ShellStatusResponse
	ShellBufferResponse         = types.ShellBufferResponse
	ProcessKind                 = types.ProcessKind
	ProcessStatus               = types.ProcessStatus
	ProcessOutput               = types.ProcessOutput
	ProcessStatusUpdate         = types.ProcessStatusUpdate
)

// IsClosed reports whether Close has retired the client's streams.
func (c *Client) IsClosed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.closed
}

// Close closes all connections and releases resources. It is a drain
// barrier for workspace stream goroutines: when Close returns, the workspace
// read/write loops have fully exited and future StreamWorkspace calls return
// immediately with an error. The agent (updates) stream is closed but not
// drained synchronously — the cascade flow legitimately calls Close on a
// client whose updates stream is still mid-event, and blocking would stall
// workflow step transitions.
func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	c.deliveryStatus = nil
	c.deliveryTransport = nil
	c.durableDelivery = nil
	updatesDial, agentConn := c.takeUpdatesStreamLocked()
	ws := c.workspaceStream
	connections := make([]*websocket.Conn, 0, len(c.runtimeConns))
	stops := make([]func() bool, 0, len(c.runtimeConns))
	for conn, stop := range c.runtimeConns {
		connections = append(connections, conn)
		stops = append(stops, stop)
	}
	c.runtimeConns = nil
	c.mu.Unlock()
	closeUpdatesStream(updatesDial, agentConn)
	for _, stop := range stops {
		stop()
	}
	for _, conn := range connections {
		_ = conn.Close()
	}

	// CloseWorkspaceStream closes the raw conn to wake the blocked read loop.
	// ws.Close (below) is needed to close the writeLoop's closeCh; closeOnce
	// makes ws.Close idempotent so the duplicate conn.Close it issues just
	// logs at Debug. Both calls together wake both goroutines deterministically.
	c.CloseWorkspaceStream()

	// Wait for the workspace stream's read/write goroutines to fully unwind.
	if ws != nil {
		ws.Close()
		ws.Wait()
	}

	if c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
	if c.longRunningHTTPClient != nil {
		c.longRunningHTTPClient.CloseIdleConnections()
	}
}

// readResponseBody reads and returns the response body
func readResponseBody(resp *http.Response) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// truncateBody truncates body for error messages to avoid huge logs
func truncateBody(body []byte) string {
	const maxLen = 200
	if len(body) > maxLen {
		return string(body[:maxLen]) + "..."
	}
	return string(body)
}
