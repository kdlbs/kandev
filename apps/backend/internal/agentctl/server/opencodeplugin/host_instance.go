package opencodeplugin

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	errCodeLeaseMismatch      = "lease_mismatch"
	errCodeAlreadyActive      = "already_active"
	errCodeInstanceMismatch   = "instance_mismatch"
	errCodeInstanceSuperseded = "instance_superseded"
	errCodeNotReady           = "not_ready"
	errCodeHelloRequired      = "hello_required"

	instanceLogLost     = "opencode plugin instance lost"
	instanceLogReleased = "opencode plugin instance released"
	instanceLogReplaced = "opencode plugin instance replaced"

	instanceReasonRelease     = "release"
	instanceReasonStale       = "stale"
	instanceReasonReplacement = "replacement"
)

type instanceLifecycle int

const (
	instanceWaiting instanceLifecycle = iota
	instancePending
	instanceActive
	instanceReleased
	instanceStale
)

type hostTimer interface {
	Stop() bool
}

type hostClock interface {
	Now() time.Time
	AfterFunc(time.Duration, func()) hostTimer
}

type realHostClock struct{}

func (realHostClock) Now() time.Time { return time.Now() }

func (realHostClock) AfterFunc(duration time.Duration, fn func()) hostTimer {
	return time.AfterFunc(duration, fn)
}

type instanceDeparted struct {
	leaseID        string
	reason         string
	withoutContact time.Duration
}

func validHelloIdentity(hello HelloRequest) bool {
	return strings.TrimSpace(hello.InstanceID) != "" &&
		len(hello.InstanceID) <= MaxIdentityBytes &&
		hello.ProcessID > 0 &&
		strings.TrimSpace(hello.Directory) != ""
}

func (h *Host) handleHello(writer http.ResponseWriter, request *http.Request) {
	var hello HelloRequest
	if err := decodeLimitedJSON(request, &hello, MaxHelloRequestBytes); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_hello")
		return
	}
	h.mu.Lock()
	lease := h.lease
	closed := h.closed
	h.mu.Unlock()
	if closed || hello.ProtocolVersion != ProtocolVersion || hello.LeaseID != lease.ID ||
		hello.ArtifactHash != lease.ArtifactHash {
		h.logger.Warn("opencode plugin hello rejected", zap.String("reason", errCodeLeaseMismatch))
		writeError(writer, http.StatusConflict, errCodeLeaseMismatch)
		return
	}
	if strings.TrimSpace(hello.Runtime.Family) != "opencode" ||
		hello.Runtime.Version != h.options.RuntimeVersion {
		h.logger.Warn("opencode plugin hello rejected", zap.String("reason", "runtime_incompatible"),
			zap.String("reported_version", hello.Runtime.Version))
		writeError(writer, http.StatusConflict, "runtime_incompatible")
		return
	}
	if !validHelloIdentity(hello) {
		writeError(writer, http.StatusBadRequest, "invalid_hello")
		return
	}
	h.applyHello(writer, hello, h.negotiate(hello.Behaviors), lease)
}

func (h *Host) applyHello(
	writer http.ResponseWriter, hello HelloRequest, negotiated []BehaviorRef, lease Lease,
) {
	h.fence.Lock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		h.fence.Unlock()
		writeError(writer, http.StatusConflict, errCodeLeaseMismatch)
		return
	}
	if h.instanceState == instanceActive {
		h.mu.Unlock()
		h.fence.Unlock()
		h.logger.Warn("opencode plugin hello rejected", zap.String("reason", errCodeAlreadyActive))
		writeError(writer, http.StatusConflict, errCodeAlreadyActive)
		return
	}
	replacing := h.instanceState == instanceReleased ||
		h.instanceState == instanceStale ||
		(h.instanceState == instancePending && h.pendingReplacement)
	if h.instanceState != instanceWaiting && h.instanceBound &&
		!h.matchesBoundIdentityLocked(hello) {
		h.mu.Unlock()
		h.fence.Unlock()
		h.logger.Warn("opencode plugin hello rejected", zap.String("reason", errCodeInstanceMismatch))
		writeError(writer, http.StatusConflict, errCodeInstanceMismatch)
		return
	}
	if len(negotiated) == 0 {
		h.ready = false
		h.helloAccepted = false
		h.negotiated = nil
		h.commandWaitEnabled.Store(false)
		h.closeReadyLocked()
		h.mu.Unlock()
		h.fence.Unlock()
		h.logger.Warn("opencode plugin hello rejected", zap.String("reason", "behavior_unavailable"))
		writeError(writer, http.StatusConflict, "behavior_unavailable")
		return
	}
	h.startInstanceLocked(hello, negotiated, replacing)
	h.mu.Unlock()
	h.fence.Unlock()
	h.logger.Info("opencode plugin hello accepted", zap.Int("behaviors", len(negotiated)))
	writeHelloResponse(writer, lease.ID, negotiated, h.lastSequence.Load())
}

func (h *Host) matchesBoundIdentityLocked(hello HelloRequest) bool {
	return h.instanceBound &&
		hello.ProcessID == h.boundProcessID &&
		hello.Directory == h.boundDirectory
}

func (h *Host) startInstanceLocked(
	hello HelloRequest, negotiated []BehaviorRef, replacement bool,
) {
	h.instanceEpoch++
	h.instanceState = instancePending
	h.instanceID = hello.InstanceID
	h.instanceProcessID = hello.ProcessID
	h.instanceDirectory = hello.Directory
	h.helloAccepted = true
	h.setNegotiatedLocked(hello, negotiated)
	h.ready = false
	h.openConfigPolls = 0
	h.lastConfigPollEnd = time.Time{}
	h.pendingReplacement = replacement
	if !replacement {
		h.instanceLeftAt = time.Time{}
	}
	h.dropStoredControlRequestLocked()
	h.configApplied = 0
	h.stopStaleTimerLocked()
	h.notifyConfigLocked()
	h.notifyConfigAppliedLocked()
}

func (h *Host) setNegotiatedLocked(hello HelloRequest, negotiated []BehaviorRef) {
	h.negotiated = make(map[string]int, len(negotiated))
	h.commandWaitEnabled.Store(false)
	for _, ref := range negotiated {
		h.negotiated[ref.ID] = ref.Version
		if ref.ID != BehaviorShellOutcomes {
			continue
		}
		for _, offer := range hello.Behaviors {
			if offer.ID == ref.ID && offer.Version == ref.Version {
				h.commandWaitEnabled.Store(offer.CommandWait)
			}
		}
	}
}

// handleActivate marks one negotiated lease ready after the plugin started its
// event subscription and behavior setup. A hello alone never proves readiness.
func (h *Host) handleActivate(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	instanceID := query.Get("instanceId")
	h.mu.Lock()
	lease := h.lease
	closed := h.closed
	leaseMatches := query.Get("lease") == lease.ID
	state := h.instanceState
	currentID := h.instanceID
	accepted := h.helloAccepted
	negotiated := negotiatedRefs(h.negotiated)
	if closed || !leaseMatches {
		h.mu.Unlock()
		writeError(writer, http.StatusConflict, errCodeLeaseMismatch)
		return
	}
	if state != instancePending || currentID != instanceID {
		h.mu.Unlock()
		writeError(writer, http.StatusConflict, errCodeInstanceSuperseded)
		return
	}
	if !accepted || len(negotiated) == 0 {
		h.mu.Unlock()
		writeError(writer, http.StatusConflict, errCodeNotReady)
		return
	}
	if !h.instanceBound {
		h.boundProcessID = h.instanceProcessID
		h.boundDirectory = h.instanceDirectory
		h.instanceBound = true
	}
	now := h.clock.Now()
	leaseID := lease.ID
	h.instanceState = instanceActive
	h.ready = true
	h.handshakeComplete = true
	h.readyOnce.Do(func() { close(h.readyCh) })
	replacedFrom, logReplacement := h.replacementDepartureLocked(leaseID, now)
	if h.openConfigPolls == 0 {
		h.lastConfigPollEnd = now
		h.armStaleTimerLocked(InstanceStaleTimeout)
	}
	lastSequence := h.lastSequence.Load()
	h.mu.Unlock()
	if logReplacement {
		h.logInstanceDeparture(instanceLogReplaced, replacedFrom, false)
	}
	h.logger.Info("opencode plugin activated", zap.Int("behaviors", len(negotiated)))
	writeHelloResponse(writer, leaseID, negotiated, lastSequence)
}

func (h *Host) replacementDepartureLocked(
	leaseID string, now time.Time,
) (instanceDeparted, bool) {
	if !h.pendingReplacement {
		return instanceDeparted{}, false
	}
	withoutContact := time.Duration(0)
	if !h.instanceLeftAt.IsZero() {
		withoutContact = now.Sub(h.instanceLeftAt)
		if withoutContact < 0 {
			withoutContact = 0
		}
	}
	h.pendingReplacement = false
	h.instanceLeftAt = time.Time{}
	return instanceDeparted{
		leaseID:        leaseID,
		reason:         instanceReasonReplacement,
		withoutContact: withoutContact,
	}, true
}

func writeHelloResponse(
	writer http.ResponseWriter, leaseID string, behaviors []BehaviorRef, lastSequence uint64,
) {
	writeJSON(writer, http.StatusOK, HelloResponse{
		ProtocolVersion: ProtocolVersion,
		LeaseID:         leaseID,
		Ready:           true,
		LastSequence:    lastSequence,
		Behaviors:       behaviors,
	})
}

func (h *Host) handleConfig(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	h.mu.Lock()
	leaseID := h.lease.ID
	h.mu.Unlock()
	if query.Get("lease") != leaseID {
		writeError(writer, http.StatusConflict, errCodeLeaseMismatch)
		return
	}
	revision, err := parseRevision(query.Get("revision"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_revision")
		return
	}
	epoch, code, ok := h.beginConfigPoll(query.Get("instanceId"), revision)
	if !ok {
		return
	}
	if code != "" {
		writeError(writer, http.StatusConflict, code)
		return
	}
	defer h.endConfigPoll(epoch)
	response, code, ok := h.waitForConfig(request.Context(), revision, query.Get("instanceId"), epoch)
	if !ok {
		return
	}
	if code != "" {
		writeError(writer, http.StatusConflict, code)
		return
	}
	h.logger.Debug("opencode plugin configuration served",
		zap.Uint64("revision", response.Revision),
		zap.Int("behaviors", len(response.Behaviors)))
	writeJSON(writer, http.StatusOK, response)
}

func (h *Host) beginConfigPoll(
	instanceID string, revision uint64,
) (uint64, string, bool) {
	h.fence.Lock()
	defer h.fence.Unlock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return 0, "", false
	}
	if !h.isCurrentInstanceStateLocked() || h.instanceID != instanceID {
		h.mu.Unlock()
		return 0, errCodeInstanceSuperseded, true
	}
	if !h.helloAccepted {
		h.mu.Unlock()
		return 0, errCodeHelloRequired, true
	}
	h.openConfigPolls++
	h.stopStaleTimerLocked()
	epoch := h.instanceEpoch
	h.mu.Unlock()
	h.markConfigRequestedLocked(revision)
	return epoch, "", true
}

func (h *Host) endConfigPoll(epoch uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.isCurrentInstanceStateLocked() || h.instanceEpoch != epoch {
		return
	}
	if h.openConfigPolls > 0 {
		h.openConfigPolls--
	}
	h.lastConfigPollEnd = h.clock.Now()
	if h.openConfigPolls == 0 && h.ready {
		h.armStaleTimerLocked(InstanceStaleTimeout)
	}
}

func (h *Host) configPollCurrent(instanceID string, epoch uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.isCurrentInstanceStateLocked() &&
		h.instanceID == instanceID &&
		h.instanceEpoch == epoch &&
		h.helloAccepted
}

func (h *Host) isCurrentInstanceStateLocked() bool {
	return h.instanceState == instancePending || h.instanceState == instanceActive
}

func (h *Host) waitForConfig(
	ctx context.Context, revision uint64, instanceID string, epoch uint64,
) (ConfigResponse, string, bool) {
	deadline := time.NewTimer(ConfigPollTimeout)
	defer deadline.Stop()
	for {
		h.fence.Lock()
		if h.isClosed() {
			h.fence.Unlock()
			return ConfigResponse{}, "", false
		}
		if !h.configPollCurrent(instanceID, epoch) {
			h.fence.Unlock()
			return ConfigResponse{}, errCodeInstanceSuperseded, true
		}
		if h.revision > revision {
			response := h.configResponseLocked()
			h.fence.Unlock()
			return response, "", true
		}
		waiter := h.configWaiters
		h.fence.Unlock()
		select {
		case <-waiter:
		case <-deadline.C:
			return h.configDeadlineResponse(instanceID, epoch)
		case <-ctx.Done():
			return ConfigResponse{}, "", false
		}
	}
}

func (h *Host) configDeadlineResponse(
	instanceID string, epoch uint64,
) (ConfigResponse, string, bool) {
	h.fence.Lock()
	defer h.fence.Unlock()
	if h.isClosed() {
		return ConfigResponse{}, "", false
	}
	if !h.configPollCurrent(instanceID, epoch) {
		return ConfigResponse{}, errCodeInstanceSuperseded, true
	}
	return h.configResponseLocked(), "", true
}

func (h *Host) handleRelease(writer http.ResponseWriter, request *http.Request) {
	var release ReleaseRequest
	if err := decodeLimitedJSON(request, &release, MaxHelloRequestBytes); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_release")
		return
	}
	if strings.TrimSpace(release.InstanceID) == "" {
		writeError(writer, http.StatusBadRequest, "invalid_release")
		return
	}
	if code := h.releaseInstance(release.InstanceID); code != "" {
		writeError(writer, http.StatusConflict, code)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"released": true})
}

func (h *Host) releaseInstance(instanceID string) string {
	h.fence.Lock()
	h.mu.Lock()
	if h.closed || h.instanceState != instanceActive || h.instanceID != instanceID {
		h.mu.Unlock()
		h.fence.Unlock()
		return errCodeInstanceSuperseded
	}
	departed := h.leaveActiveLocked(instanceReleased, instanceReasonRelease, h.clock.Now())
	h.mu.Unlock()
	publications := h.expireLiveCommandsLocked()
	h.fence.Unlock()
	for _, publish := range publications {
		publish()
	}
	h.logInstanceDeparture(instanceLogReleased, departed, false)
	return ""
}

func (h *Host) leaveActiveLocked(
	target instanceLifecycle, reason string, now time.Time,
) instanceDeparted {
	withoutContact := time.Duration(0)
	if h.openConfigPolls == 0 && !h.lastConfigPollEnd.IsZero() {
		withoutContact = now.Sub(h.lastConfigPollEnd)
		if withoutContact < 0 {
			withoutContact = 0
		}
	}
	departed := instanceDeparted{
		leaseID:        h.lease.ID,
		reason:         reason,
		withoutContact: withoutContact,
	}
	h.failControlWaiterLocked()
	h.dropStoredControlRequestLocked()
	h.instanceState = target
	h.ready = false
	h.helloAccepted = false
	h.negotiated = nil
	h.commandWaitEnabled.Store(false)
	h.configApplied = 0
	h.stopStaleTimerLocked()
	h.instanceEpoch++
	h.openConfigPolls = 0
	h.instanceID = ""
	h.instanceProcessID = 0
	h.instanceDirectory = ""
	h.pendingReplacement = false
	h.instanceLeftAt = now
	h.notifyConfigLocked()
	h.notifyConfigAppliedLocked()
	return departed
}

func (h *Host) logInstanceDeparture(
	message string, departed instanceDeparted, warning bool,
) {
	fields := []zap.Field{
		zap.String("lease_id", departed.leaseID),
		zap.String("reason", departed.reason),
		zap.Duration("without_contact", departed.withoutContact),
	}
	if warning {
		h.logger.Warn(message, fields...)
		return
	}
	h.logger.Info(message, fields...)
}

func (h *Host) armStaleTimerLocked(duration time.Duration) {
	h.stopStaleTimerLocked()
	epoch := h.instanceEpoch
	h.staleTimer = h.clock.AfterFunc(duration, func() { h.checkInstanceStale(epoch) })
}

func (h *Host) stopStaleTimerLocked() {
	if h.staleTimer == nil {
		return
	}
	h.staleTimer.Stop()
	h.staleTimer = nil
}

func (h *Host) checkInstanceStale(epoch uint64) {
	h.fence.Lock()
	h.mu.Lock()
	if h.closed || h.instanceState != instanceActive || h.instanceEpoch != epoch {
		h.mu.Unlock()
		h.fence.Unlock()
		return
	}
	h.staleTimer = nil
	if h.openConfigPolls > 0 {
		h.mu.Unlock()
		h.fence.Unlock()
		return
	}
	now := h.clock.Now()
	last := h.lastConfigPollEnd
	if last.IsZero() {
		last = now
	}
	remaining := InstanceStaleTimeout - now.Sub(last)
	if remaining > 0 {
		h.armStaleTimerLocked(remaining)
		h.mu.Unlock()
		h.fence.Unlock()
		return
	}
	departed := h.leaveActiveLocked(instanceStale, instanceReasonStale, now)
	h.mu.Unlock()
	publications := h.expireLiveCommandsLocked()
	h.fence.Unlock()
	for _, publish := range publications {
		publish()
	}
	h.logInstanceDeparture(instanceLogLost, departed, true)
}

func (h *Host) activeReadyEpoch() (bool, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	active := h.instanceState == instanceActive && h.ready && h.helloAccepted
	return active, h.instanceEpoch
}

func (h *Host) isCurrentInstance(instanceID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.isCurrentInstanceStateLocked() &&
		h.helloAccepted &&
		h.instanceID == instanceID
}

func (h *Host) recordAcceptedSequence(sequence uint64) {
	for {
		current := h.lastSequence.Load()
		if sequence <= current || h.lastSequence.CompareAndSwap(current, sequence) {
			return
		}
	}
}
