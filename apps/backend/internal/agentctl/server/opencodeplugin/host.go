package opencodeplugin

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// Committer is the durable delivery boundary. It returns nil only after the
// observation crossed Kandev's commit-before-publish boundary.
type Committer interface {
	CommitOpenCodePluginObservation(ctx context.Context, admission Admission) (publish func(), err error)
}

// Options configures one launch-scoped plugin host.
type Options struct {
	HomeDir        string
	ArtifactDir    string
	ArtifactHash   string
	RuntimeFamily  string
	RuntimeVersion string
	Committer      Committer
	Registry       *Registry
	Logger         *zap.Logger
	LeaseID        string
	Credential     string
	clock          hostClock
}

type behaviorConfigState struct {
	raw   json.RawMessage
	state any
}

// Host owns the private loopback listener, launch lease, behavior
// configuration, and bounded receipt evidence for one agent process.
type Host struct {
	commandEpoch       uint64
	commandLease       *time.Timer
	commandWaitEnabled atomic.Bool
	liveCommands       map[string]Admission
	controlGate        chan struct{}
	controlWaiter      chan string
	controlRevision    uint64
	options            Options
	lease              Lease
	registry           *Registry
	enabled            map[string]int
	logger             *zap.Logger
	clock              hostClock

	listener      net.Listener
	server        *http.Server
	runtimeDir    string
	bootstrapPath string
	readyCh       chan struct{}
	readyOnce     sync.Once
	contactCh     chan struct{}
	contactOnce   sync.Once

	// fence is the admission/configuration ordering boundary. A commit holds it
	// across behavior admission, the durable committer call, and claim
	// retirement, so a revocation can never land between validation and the
	// journal write. It is separate from the lifecycle mutex below and is only
	// held for the bounded commit or a configuration snapshot.
	fence                sync.Mutex
	behaviorConfigs      map[string]behaviorConfigState
	revision             uint64
	configApplied        uint64
	configWaiters        chan struct{}
	configAppliedWaiters chan struct{}
	receipts             map[string]string
	receiptOrder         []string
	appliedConfig        map[string]uint64
	nextConfigSeq        atomic.Uint64
	admissionEpoch       atomic.Uint64

	mu                 sync.Mutex
	ready              bool
	helloAccepted      bool
	negotiated         map[string]int
	closed             bool
	instanceState      instanceLifecycle
	instanceID         string
	instanceProcessID  int
	instanceDirectory  string
	boundProcessID     int
	boundDirectory     string
	instanceBound      bool
	pendingReplacement bool
	handshakeComplete  bool
	instanceEpoch      uint64
	openConfigPolls    int
	lastConfigPollEnd  time.Time
	instanceLeftAt     time.Time
	staleTimer         hostTimer
	lastSequence       atomic.Uint64
}

// NewHost validates the launch inputs and constructs the host. Start binds the
// listener and writes the bootstrap file.
func NewHost(options Options) (*Host, error) {
	if strings.TrimSpace(options.HomeDir) == "" {
		return nil, errors.New("opencode plugin host home directory is required")
	}
	if strings.TrimSpace(options.ArtifactDir) == "" || strings.TrimSpace(options.ArtifactHash) == "" {
		return nil, errors.New("opencode plugin artifact identity is required")
	}
	if options.Committer == nil {
		return nil, errors.New("opencode plugin committer is required")
	}
	registry := options.Registry
	if registry == nil {
		registry = ProductionRegistry()
	}
	logger := options.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	enabled := make(map[string]int)
	for _, ref := range registry.Refs() {
		enabled[ref.ID] = ref.Version
	}
	clock := options.clock
	if clock == nil {
		clock = realHostClock{}
	}
	return &Host{
		controlGate:          make(chan struct{}, 1),
		options:              options,
		registry:             registry,
		enabled:              enabled,
		logger:               logger,
		clock:                clock,
		readyCh:              make(chan struct{}),
		contactCh:            make(chan struct{}),
		behaviorConfigs:      make(map[string]behaviorConfigState),
		appliedConfig:        make(map[string]uint64),
		receipts:             make(map[string]string),
		configWaiters:        make(chan struct{}),
		configAppliedWaiters: make(chan struct{}),
	}, nil
}

// Start listens on loopback and publishes the private bootstrap file. It must
// run before the OpenCode subprocess starts.
func (h *Host) Start(ctx context.Context) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return errors.New("opencode plugin host is closed")
	}
	if h.server != nil {
		h.mu.Unlock()
		return errors.New("opencode plugin host is already started")
	}
	h.mu.Unlock()
	lease, err := NewLease(h.options.ArtifactHash)
	if err != nil {
		return err
	}
	if h.options.LeaseID != "" {
		lease.ID = h.options.LeaseID
	}
	if h.options.Credential != "" {
		lease.Credential = h.options.Credential
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen for opencode plugin callbacks: %w", err)
	}
	runtimeDir := filepath.Join(h.options.HomeDir, "opencode-plugin", "launch", lease.ID)
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		_ = listener.Close()
		return fmt.Errorf("create opencode plugin bootstrap directory: %w", err)
	}
	if err := os.Chmod(runtimeDir, 0o700); err != nil && !errors.Is(err, os.ErrPermission) {
		_ = listener.Close()
		return fmt.Errorf("protect opencode plugin bootstrap directory: %w", err)
	}
	bootstrapPath := filepath.Join(runtimeDir, "bootstrap.json")
	bootstrap := Bootstrap{
		ProtocolVersion: ProtocolVersion,
		Endpoint:        "http://" + listener.Addr().String(),
		Credential:      lease.Credential,
		LeaseID:         lease.ID,
		ArtifactHash:    h.options.ArtifactHash,
		Behaviors:       h.registry.Refs(),
	}
	if err := writePrivateJSON(bootstrapPath, bootstrap); err != nil {
		_ = listener.Close()
		return err
	}
	server := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: RequestTimeout,
		ReadTimeout:       RequestTimeout * 2,
		WriteTimeout:      ConfigPollTimeout + RequestTimeout,
		IdleTimeout:       ConfigPollTimeout * 2,
	}
	h.mu.Lock()
	h.lease = lease
	h.listener = listener
	h.server = server
	h.runtimeDir = runtimeDir
	h.bootstrapPath = bootstrapPath
	h.mu.Unlock()
	go func() {
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			h.logger.Warn("opencode plugin host listener stopped", zap.Error(serveErr))
		}
	}()
	h.logger.Info("opencode plugin host started", zap.String("lease_id", lease.ID))
	return nil
}

// ArtifactDir returns the immutable plugin directory this launch supplies.
func (h *Host) ArtifactDir() string {
	return h.options.ArtifactDir
}

// BootstrapPath returns the private bootstrap file path written by Start.
func (h *Host) BootstrapPath() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bootstrapPath
}

// FirstContact blocks until the plugin makes its first authenticated request.
func (h *Host) FirstContact() <-chan struct{} {
	return h.contactCh
}

// Ready reports whether the plugin completed the activation handshake.
func (h *Host) Ready() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ready
}

// WaitReady blocks until the plugin first activates or ctx ends. A later
// reload does not undo that completed first handshake.
func (h *Host) WaitReady(ctx context.Context) error {
	select {
	case <-h.readyCh:
		if h.HandshakeComplete() {
			return nil
		}
		return errors.New("opencode plugin host closed before readiness")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// HandshakeComplete reports whether any instance completed the first
// activation handshake.
func (h *Host) HandshakeComplete() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.handshakeComplete
}

// SetBehaviorConfig replaces one behavior's complete configuration. The
// behavior validates and normalizes its own shape. It returns true when the
// configuration revision advanced.
func (h *Host) SetBehaviorConfig(id string, raw json.RawMessage) bool {
	return h.setBehaviorConfig(id, raw, func() bool { return true })
}

// normalizeBehaviorConfig validates a configuration against its enabled
// behavior and returns it in canonical form.
func (h *Host) normalizeBehaviorConfig(id string, raw json.RawMessage) (any, json.RawMessage, bool) {
	version, enabled := h.enabled[id]
	if !enabled {
		return nil, nil, false
	}
	behavior, ok := h.registry.Get(id, version)
	if !ok {
		return nil, nil, false
	}
	state, err := behavior.DecodeConfig(raw)
	if err != nil {
		h.logger.Debug("opencode plugin config rejected", zap.String("behavior", id), zap.Error(err))
		return nil, nil, false
	}
	normalized, err := behavior.EncodeConfig(state)
	if err != nil {
		h.logger.Debug("opencode plugin config encode failed", zap.String("behavior", id), zap.Error(err))
		return nil, nil, false
	}
	return state, normalized, true
}

// setBehaviorConfig stores a configuration only while current, checked under
// the commit fence, still holds.
func (h *Host) setBehaviorConfig(id string, raw json.RawMessage, current func() bool) bool {
	sequence := h.nextConfigSeq.Add(1)
	state, normalized, ok := h.normalizeBehaviorConfig(id, raw)
	if !ok {
		return false
	}
	h.fence.Lock()
	defer h.fence.Unlock()
	if h.isClosed() || !current() || sequence <= h.appliedConfig[id] {
		return false
	}
	h.appliedConfig[id] = sequence
	if id == BehaviorShellOutcomes && len(h.liveCommands) > 0 {
		claims, _ := state.([]Claim)
		for key, a := range h.liveCommands {
			claim, ok := findClaim(claims, key)
			if !ok || claim.NativeSessionID != a.NativeSessionID || claim.NativeGeneration != a.NativeGeneration || claim.SourceCallID != a.Observation.SourceCallID {
				delete(h.liveCommands, key)
			}
		}
	}
	stored, exists := h.behaviorConfigs[id]
	if exists && string(stored.raw) == string(normalized) {
		return false
	}
	h.behaviorConfigs[id] = behaviorConfigState{raw: normalized, state: state}
	h.revision++
	h.notifyConfigLocked()
	h.logger.Debug("opencode plugin config updated", zap.String("behavior", id), zap.Uint64("revision", h.revision))
	return true
}

// RevokeBehaviorConfig advances the admission epoch before applying a complete
// configuration that removes authority. An in-flight commit sees the new epoch
// before durable admission even though the state update waits for the fence.
func (h *Host) RevokeBehaviorConfig(id string, raw json.RawMessage) bool {
	h.admissionEpoch.Add(1)
	return h.SetBehaviorConfig(id, raw)
}

// ConfigRevision returns the current complete behavior configuration revision.
func (h *Host) ConfigRevision() uint64 {
	h.fence.Lock()
	defer h.fence.Unlock()
	return h.revision
}

// WaitConfigApplied blocks until the plugin requests configuration at the
// given revision or newer. The plugin requests its next revision only after it
// has applied the previous response, so this orders configuration delivery
// ahead of work the host starts on the agent's behalf.
func (h *Host) WaitConfigApplied(ctx context.Context, revision uint64) error {
	if revision == 0 {
		return nil
	}
	epoch := uint64(0)
	for {
		h.fence.Lock()
		closed := h.isClosed()
		active, currentEpoch := h.activeReadyEpoch()
		if epoch == 0 {
			epoch = currentEpoch
		}
		applied := h.configApplied
		waiter := h.configAppliedWaiters
		h.fence.Unlock()
		if closed {
			return errors.New("opencode plugin host closed before configuration was applied")
		}
		if !active || currentEpoch != epoch {
			return errors.New("opencode plugin instance is not active for configuration")
		}
		if applied >= revision {
			return nil
		}
		select {
		case <-waiter:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Close revokes the lease, waits for an in-flight durable commit, releases
// configuration waiters, and removes only the Kandev-owned bootstrap and launch
// directory.
func (h *Host) Close(_ context.Context) error {
	h.admissionEpoch.Add(1)
	h.fence.Lock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		h.fence.Unlock()
		return nil
	}
	h.closed = true
	if h.commandLease != nil {
		h.commandLease.Stop()
		h.commandLease = nil
	}
	if h.staleTimer != nil {
		h.staleTimer.Stop()
		h.staleTimer = nil
	}
	server := h.server
	runtimeDir := h.runtimeDir
	h.closeReadyLocked()
	h.notifyConfigLocked()
	h.notifyConfigAppliedLocked()
	h.mu.Unlock()
	h.fence.Unlock()
	var err error
	if server != nil {
		// Revoke the lease immediately; a configuration long poll must not
		// delay process teardown. The plugin sees a closed connection and
		// stops retrying after its own bounded backoff.
		if closeErr := server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
			err = errors.Join(err, closeErr)
		}
	}
	if runtimeDir != "" {
		if removeErr := os.RemoveAll(runtimeDir); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove opencode plugin launch directory: %w", removeErr))
		}
	}
	return err
}

// ServeHTTP implements the private protocol. Every route requires the launch
// credential; ordinary application authentication is not consulted.
func (h *Host) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if !h.authorized(request) {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	h.contactOnce.Do(func() { close(h.contactCh) })
	switch {
	case request.Method == http.MethodPost && request.URL.Path == "/v1/hello":
		h.handleHello(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/v1/activate":
		h.handleActivate(writer, request)
	case request.Method == http.MethodGet && request.URL.Path == "/v1/config":
		h.handleConfig(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/v1/events":
		h.handleEvents(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/v1/release":
		h.handleRelease(writer, request)
	default:
		http.NotFound(writer, request)
	}
}

func (h *Host) authorized(request *http.Request) bool {
	h.mu.Lock()
	lease := h.lease
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return false
	}
	header := request.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return false
	}
	return lease.Authorized(strings.TrimPrefix(header, "Bearer "))
}

func (h *Host) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

func negotiatedRefs(negotiated map[string]int) []BehaviorRef {
	refs := make([]BehaviorRef, 0, len(negotiated))
	for id, version := range negotiated {
		refs = append(refs, BehaviorRef{ID: id, Version: version})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
	return refs
}

func (h *Host) negotiate(requested []BehaviorRef) []BehaviorRef {
	negotiated := make([]BehaviorRef, 0, len(requested))
	for _, ref := range requested {
		version, ok := h.enabled[ref.ID]
		if !ok || version != ref.Version {
			continue
		}
		negotiated = append(negotiated, BehaviorRef{ID: ref.ID, Version: version})
	}
	sort.Slice(negotiated, func(i, j int) bool { return negotiated[i].ID < negotiated[j].ID })
	return negotiated
}

func (h *Host) behaviorNegotiated(id string, version int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.negotiated[id] == version
}

func (h *Host) configResponseLocked() ConfigResponse {
	h.mu.Lock()
	negotiated := make(map[string]int, len(h.negotiated))
	for id, version := range h.negotiated {
		negotiated[id] = version
	}
	h.mu.Unlock()
	response := ConfigResponse{
		ProtocolVersion: ProtocolVersion,
		LeaseID:         h.lease.ID,
		Revision:        h.revision,
		Behaviors:       make(map[string]BehaviorConfig, len(negotiated)),
	}
	for id, version := range negotiated {
		config := BehaviorConfig{Version: version}
		if state, ok := h.behaviorConfigs[id]; ok {
			config.Data = state.raw
		}
		response.Behaviors[id] = config
	}
	return response
}

func (h *Host) notifyConfigLocked() {
	close(h.configWaiters)
	h.configWaiters = make(chan struct{})
}

func (h *Host) markConfigRequestedLocked(revision uint64) {
	h.renewCommandLeaseLocked()
	if revision > h.configApplied {
		h.configApplied = revision
		h.notifyConfigAppliedLocked()
	}
}

func (h *Host) notifyConfigAppliedLocked() {
	close(h.configAppliedWaiters)
	h.configAppliedWaiters = make(chan struct{})
}

func (h *Host) closeReadyLocked() {
	h.readyOnce.Do(func() { close(h.readyCh) })
}

func (h *Host) handleEvents(writer http.ResponseWriter, request *http.Request) {
	var batch EventRequest
	if err := decodeLimitedJSON(request, &batch, MaxEventRequestBytes); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errRequestTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(writer, status, "invalid_events")
		return
	}
	h.mu.Lock()
	leaseID := h.lease.ID
	closed := h.closed
	instanceID := h.instanceID
	current := (h.instanceState == instancePending || h.instanceState == instanceActive) &&
		h.helloAccepted
	h.mu.Unlock()
	if closed || batch.ProtocolVersion != ProtocolVersion || batch.LeaseID != leaseID {
		writeError(writer, http.StatusConflict, errCodeLeaseMismatch)
		return
	}
	if !current || batch.InstanceID != instanceID {
		writeError(writer, http.StatusConflict, errCodeInstanceSuperseded)
		return
	}
	if len(batch.Events) == 0 || len(batch.Events) > MaxEventsPerRequest || strings.TrimSpace(batch.ProducerID) == "" {
		writeError(writer, http.StatusBadRequest, "invalid_events")
		return
	}
	response, transient := h.commitEvents(request.Context(), batch.InstanceID, batch.Events)
	if transient {
		writeJSON(writer, http.StatusServiceUnavailable, response)
		return
	}
	writeJSON(writer, http.StatusOK, response)
}

func (h *Host) commitEvents(
	ctx context.Context, instanceID string, events []ObservationEnvelope,
) (EventResponse, bool) {
	response := EventResponse{Accepted: make([]string, 0, len(events)), Rejected: make([]EventRejection, 0)}
	transient := false
	h.logger.Debug("opencode plugin observations received", zap.Int("events", len(events)))
	for _, event := range events {
		if transient {
			response.Rejected = append(response.Rejected, EventRejection{EventID: event.EventID, Code: "retry_later"})
			continue
		}
		if !validEnvelope(event) {
			response.Rejected = append(response.Rejected, EventRejection{EventID: event.EventID, Code: "invalid_envelope"})
			continue
		}
		behavior, ok := h.registry.Get(event.BehaviorID, event.BehaviorVersion)
		if !ok || !h.behaviorNegotiated(event.BehaviorID, event.BehaviorVersion) {
			response.Rejected = append(response.Rejected, EventRejection{EventID: event.EventID, Code: "unknown_behavior"})
			continue
		}
		result, retry := h.commitOne(ctx, instanceID, behavior, event)
		if retry {
			transient = true
			response.Rejected = append(response.Rejected, EventRejection{EventID: event.EventID, Code: "commit_failed"})
			continue
		}
		if result != "" {
			response.Rejected = append(response.Rejected, EventRejection{EventID: event.EventID, Code: result})
			continue
		}
		response.Accepted = append(response.Accepted, event.EventID)
	}
	return response, transient
}

// commitOne returns a rejection code, or retry=true for a transient failure.
func (h *Host) commitOne(
	ctx context.Context, instanceID string, behavior Behavior, event ObservationEnvelope,
) (string, bool) {
	eventHash := observationHash(event)
	h.fence.Lock()
	if h.isClosed() {
		h.fence.Unlock()
		return "lease_closed", false
	}
	if !h.isCurrentInstance(instanceID) {
		h.fence.Unlock()
		return errCodeInstanceSuperseded, false
	}
	if !h.behaviorNegotiated(event.BehaviorID, event.BehaviorVersion) {
		h.fence.Unlock()
		return "unknown_behavior", false
	}
	if code, handled := h.receiptRejectionLocked(event, eventHash); handled {
		h.fence.Unlock()
		return code, false
	}
	config, ok := h.behaviorConfigs[event.BehaviorID]
	if !ok {
		h.fence.Unlock()
		return "config_unavailable", false
	}
	admission, err := behavior.Admit(config.state, event)
	if err != nil {
		h.fence.Unlock()
		h.logger.Debug("opencode plugin observation rejected",
			zap.String("behavior", event.BehaviorID), zap.Error(err))
		return "invalid_observation", false
	}
	// Control replies are lease-local acknowledgements, never workload updates.
	if admission.Observation.CommandWait != "" && !h.CommandWaitEnabled() {
		h.fence.Unlock()
		return "command_wait_unavailable", false
	}
	if h.replyToControlLocked(admission) {
		h.recordReceiptLocked(event.EventID, eventHash)
		h.recordAcceptedSequence(event.Sequence)
		h.fence.Unlock()
		return "", false
	}
	publish, err := h.commitObservationLocked(ctx, admission)
	if err != nil {
		h.fence.Unlock()
		if errors.Is(err, ErrAdmissionRevoked) {
			return "admission_revoked", false
		}
		h.logger.Warn("opencode plugin observation commit failed", zap.Error(err))
		return "", true
	}
	h.trackCommandLocked(admission)
	h.retireAdmissionLocked(behavior, config, event, admission)
	h.recordReceiptLocked(event.EventID, eventHash)
	h.recordAcceptedSequence(event.Sequence)
	h.fence.Unlock()
	if publish != nil {
		publish()
	}
	return "", false
}

func (h *Host) commitObservationLocked(
	ctx context.Context, admission Admission,
) (func(), error) {
	epoch := h.admissionEpoch.Load()
	admission.Check = func() bool { return h.admissionEpoch.Load() == epoch }
	commitCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	return h.options.Committer.CommitOpenCodePluginObservation(commitCtx, admission)
}

func (h *Host) receiptRejectionLocked(event ObservationEnvelope, eventHash string) (string, bool) {
	prior, ok := h.receipts[event.EventID]
	if !ok {
		return "", false
	}
	if prior != eventHash {
		return "identity_conflict", true
	}
	h.recordAcceptedSequence(event.Sequence)
	return "", true
}

func (h *Host) replyToControlLocked(admission Admission) bool {
	payload := admission.Control
	if payload == nil {
		return false
	}
	if payload.Kind != "control.blocked" && h.controlWaiter != nil && payload.Revision == h.controlRevision {
		select {
		case h.controlWaiter <- payload.Result:
		default:
		}
	}
	return true
}

func (h *Host) retireAdmissionLocked(
	behavior Behavior, config behaviorConfigState, event ObservationEnvelope, admission Admission,
) {
	next, changed := behavior.Retire(config.state, admission)
	if !changed {
		return
	}
	raw, err := behavior.EncodeConfig(next)
	if err != nil {
		h.logger.Warn("opencode plugin claim retirement encode failed",
			zap.String("behavior", event.BehaviorID), zap.Error(err))
		return
	}
	h.behaviorConfigs[event.BehaviorID] = behaviorConfigState{raw: raw, state: next}
	if string(raw) == string(config.raw) {
		return
	}
	h.revision++
	h.notifyConfigLocked()
}

func validEnvelope(event ObservationEnvelope) bool {
	return event.EventID != "" && len(event.EventID) <= MaxIdentityBytes &&
		event.BehaviorID != "" && event.BehaviorVersion > 0 &&
		event.NativeSessionID != "" && event.NativeGeneration > 0
}

func observationHash(event ObservationEnvelope) string {
	var generation [8]byte
	binary.BigEndian.PutUint64(generation[:], event.NativeGeneration)
	sum := sha256.New()
	sum.Write([]byte(event.BehaviorID))
	sum.Write([]byte{0})
	sum.Write([]byte(strconv.Itoa(event.BehaviorVersion)))
	sum.Write([]byte{0})
	sum.Write([]byte(event.NativeSessionID))
	sum.Write([]byte{0})
	sum.Write(generation[:])
	sum.Write([]byte{0})
	sum.Write(event.Payload)
	return hex.EncodeToString(sum.Sum(nil))
}

func (h *Host) recordReceiptLocked(eventID, hash string) {
	if _, exists := h.receipts[eventID]; exists {
		return
	}
	h.receipts[eventID] = hash
	h.receiptOrder = append(h.receiptOrder, eventID)
	if len(h.receiptOrder) > 1024 {
		oldest := h.receiptOrder[0]
		h.receiptOrder = h.receiptOrder[1:]
		delete(h.receipts, oldest)
	}
}

func writePrivateJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode opencode plugin bootstrap: %w", err)
	}
	staging := path + ".tmp"
	if err := os.WriteFile(staging, data, 0o600); err != nil {
		return fmt.Errorf("write opencode plugin bootstrap: %w", err)
	}
	if err := os.Rename(staging, path); err != nil {
		_ = os.Remove(staging)
		return fmt.Errorf("publish opencode plugin bootstrap: %w", err)
	}
	return nil
}
