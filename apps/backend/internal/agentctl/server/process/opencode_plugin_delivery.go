package process

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

var errOpenCodePluginStaleAdmission = opencodeplugin.ErrAdmissionRevoked

type openCodePluginClaimSource interface {
	OpenCodePluginClaims() []opencodeplugin.Claim
}

type openCodePluginScheduledBindingSource interface {
	OpenCodePluginScheduledBinding() (opencodeplugin.ScheduledTurnBinding, bool)
}

type openCodePluginContextBindingSource interface {
	OpenCodePluginContextBinding() (opencodeplugin.ContextWindowBinding, bool)
}

// openCodePluginAdmissionValidator is the adapter-owned native generation and
// claim fence. It is checked under the host's admission fence immediately before
// the journal write, so a session transition cannot leave a stale acceptance
// window while ordinary adapter updates are still queued.
type openCodePluginAdmissionValidator interface {
	ValidateOpenCodePluginAdmission(admission opencodeplugin.Admission) bool
}

type openCodePluginClaimRetirer interface {
	RetireOpenCodePluginClaim(admission opencodeplugin.Admission)
}

// openCodePluginAdmissionGuard holds the adapter's native-session read fence
// across the durable journal commit. A session transition or reset needs the
// write side and therefore cannot revoke ownership between validation and the
// commit. The returned release function must always be called.
type openCodePluginAdmissionGuard interface {
	BeginOpenCodePluginAdmission(admission opencodeplugin.Admission) (func(), bool)
}

// openCodePluginScheduledAdmissionGuard atomically serializes scheduled
// observations with foreground prompt admission and releases terminal
// ownership only after publication.
type openCodePluginScheduledAdmissionGuard interface {
	BeginOpenCodePluginScheduledObservation(
		admission opencodeplugin.Admission,
	) (onCommit func(), onAbort func(), onPublished func(), err error)
}

// SetOpenCodePluginHost attaches the launch host owned by this process. A nil
// host disables claim publication and admission validation.
func (m *Manager) SetOpenCodePluginHost(host *opencodeplugin.Host) {
	if m == nil {
		return
	}
	m.openCodePluginMu.Lock()
	m.openCodePluginHost = host
	m.openCodePluginValidator = nil
	m.openCodePluginGuard = nil
	m.openCodePluginScheduledFence = nil
	m.openCodePluginRetirer = nil
	if host != nil {
		if validator, ok := m.adapter.(openCodePluginAdmissionValidator); ok {
			m.openCodePluginValidator = validator
		}
		if guard, ok := m.adapter.(openCodePluginAdmissionGuard); ok {
			m.openCodePluginGuard = guard
		}
		if guard, ok := m.adapter.(openCodePluginScheduledAdmissionGuard); ok {
			m.openCodePluginScheduledFence = guard
		}
		if retirer, ok := m.adapter.(openCodePluginClaimRetirer); ok {
			m.openCodePluginRetirer = retirer
		}
	}
	m.openCodePluginMu.Unlock()
	if setter, ok := m.adapter.(interface {
		SetAutomaticControl(func(context.Context, string, uint64, string) (string, error))
	}); ok {
		setter.SetAutomaticControl(m.sendAutomaticControl)
	}
}

func (m *Manager) sendAutomaticControl(ctx context.Context, id string, generation uint64, mode string) (string, error) {
	host := m.openCodePlugin()
	if !host.SupportsControl() {
		handshakeDone := host != nil && host.HandshakeComplete()
		if mode == "interrupt" && !handshakeDone && m.expectsAutomaticControl() {
			return "", fmt.Errorf("OpenCode interruption unconfirmed")
		}
		return "", nil
	}
	source, ok := m.GetAdapter().(openCodePluginScheduledBindingSource)
	if !ok {
		return "", errOpenCodePluginStaleAdmission
	}
	current := func() bool {
		b, ok := source.OpenCodePluginScheduledBinding()
		return ok && b.NativeSessionID == id && b.NativeGeneration == generation && host == m.openCodePlugin()
	}
	if !current() {
		return "", errOpenCodePluginStaleAdmission
	}
	result, err := host.Control(ctx, opencodeplugin.AutomaticControlBinding{Mode: mode, NativeSessionID: id, NativeGeneration: generation})
	if !current() {
		return "", errOpenCodePluginStaleAdmission
	}
	return result, err
}

func (m *Manager) ControlWakeups(ctx context.Context, req streams.BackgroundWorkActionRequest) streams.BackgroundWorkActionResponse {
	resp := streams.BackgroundWorkActionResponse{WorkID: req.WorkID, RunID: req.RunID, Action: req.Action, Success: req.Data == "inspect", Wakeups: "none"}
	adapter := m.GetAdapter()
	if req.Data == streams.WakeupPaused || req.Data == streams.WakeupEnabled {
		if controller, ok := adapter.(interface{ SetWakeupHoldPaused(bool) bool }); ok &&
			controller.SetWakeupHoldPaused(req.Data == streams.WakeupPaused) {
			resp.Success = true
			resp.Wakeups = req.Data
			return resp
		}
	}
	a, ok := adapter.(interface {
		openCodePluginScheduledBindingSource
		OpenCodePluginScheduledTurnActive() bool
		ControlWakeups(context.Context, opencodeplugin.ScheduledTurnBinding, streams.BackgroundWorkActionRequest) (string, error)
	})
	if !ok {
		return resp
	}
	b, bound := a.OpenCodePluginScheduledBinding()
	if !bound || a.OpenCodePluginScheduledTurnActive() {
		return resp
	}
	state, err := a.ControlWakeups(ctx, b, req)
	if err != nil {
		resp.Success = false
		resp.Error = err.Error()
		return resp
	}
	resp.Success = req.Data == "inspect" || state != "none"
	resp.Wakeups = state
	return resp
}

func (m *Manager) openCodePlugin() *opencodeplugin.Host {
	if m == nil {
		return nil
	}
	m.openCodePluginMu.Lock()
	defer m.openCodePluginMu.Unlock()
	return m.openCodePluginHost
}

func (m *Manager) openCodePluginAdmissionFence() (openCodePluginAdmissionValidator, openCodePluginAdmissionGuard) {
	m.openCodePluginMu.Lock()
	defer m.openCodePluginMu.Unlock()
	return m.openCodePluginValidator, m.openCodePluginGuard
}

func (m *Manager) openCodePluginScheduledAdmissionGuard() openCodePluginScheduledAdmissionGuard {
	m.openCodePluginMu.Lock()
	defer m.openCodePluginMu.Unlock()
	return m.openCodePluginScheduledFence
}

// SyncOpenCodePluginSession publishes the current native session binding after
// ACP setup. It is safe to call repeatedly; unchanged bindings do not advance
// configuration revisions.
func (m *Manager) SyncOpenCodePluginSession(agentAdapter adapter.AgentAdapter) {
	m.syncOpenCodePluginClaims(agentAdapter)
}

// syncOpenCodePluginClaims publishes the adapter's immutable launch snapshot as
// complete shell-outcomes configuration and the root scheduled-turn binding.
// Submission attribution comes from the claim's captured prompt generation,
// never from the active submission.
func (m *Manager) syncOpenCodePluginClaims(agentAdapter adapter.AgentAdapter) {
	host := m.openCodePlugin()
	if host == nil {
		return
	}
	// Read and publish one complete snapshot under a single lock. Without this,
	// two syncs can read different generations and the older snapshot can land
	// after the newer one. Durable recovery signaling runs after releasing the
	// lock so process stop cannot wait on journal capacity behind this mutex.
	m.openCodePluginSyncMu.Lock()
	shellRaw, revokeShell, ok := m.composeOpenCodePluginShellConfig(agentAdapter)
	if ok {
		if revokeShell {
			host.RevokeBehaviorConfig(opencodeplugin.BehaviorShellOutcomes, shellRaw)
		} else {
			host.SetBehaviorConfig(opencodeplugin.BehaviorShellOutcomes, shellRaw)
		}
	}
	binding, recovered := m.syncOpenCodePluginScheduledBindingLocked(host, agentAdapter)
	m.syncOpenCodePluginContextBindingLocked(host, agentAdapter)
	m.openCodePluginSyncMu.Unlock()
	m.signalRecoveredScheduledRuns(binding, recovered)
}

func (m *Manager) composeOpenCodePluginShellConfig(
	agentAdapter adapter.AgentAdapter,
) ([]byte, bool, bool) {
	source, ok := agentAdapter.(openCodePluginClaimSource)
	if !ok {
		return nil, false, false
	}
	claims := source.OpenCodePluginClaims()
	// Unqualified runtimes cannot observe a timeout candidate. Release its
	// slot immediately so explicit launches retain their terminal tracking.
	if host := m.openCodePlugin(); host != nil && !host.CommandWaitEnabled() {
		if retirer, ok := agentAdapter.(openCodePluginClaimRetirer); ok {
			retained := claims[:0]
			for _, c := range claims {
				if !c.Candidate {
					retained = append(retained, c)
					continue
				}
				retirer.RetireOpenCodePluginClaim(opencodeplugin.Admission{BehaviorID: opencodeplugin.BehaviorShellOutcomes, NativeSessionID: c.NativeSessionID, NativeGeneration: c.NativeGeneration, ClaimKey: c.ShellID, Observation: streams.WorkloadRunObservation{WorkID: c.WorkID}})
			}
			claims = retained
		}
	}
	for index := range claims {
		if claims[index].SubmissionID == "" {
			claims[index].SubmissionID = m.submissionForGeneration(claims[index].PromptGeneration)
		}
	}
	raw, err := opencodeplugin.MarshalShellConfig(claims)
	if err != nil {
		return nil, false, false
	}
	return raw, len(claims) == 0, true
}

func (m *Manager) syncOpenCodePluginContextBindingLocked(
	host *opencodeplugin.Host, agentAdapter adapter.AgentAdapter,
) {
	var binding opencodeplugin.ContextWindowBinding
	if source, ok := agentAdapter.(openCodePluginContextBindingSource); ok {
		if value, enabled := source.OpenCodePluginContextBinding(); enabled {
			binding = value
		}
	}
	raw, err := opencodeplugin.MarshalContextWindowConfig(binding)
	if err != nil {
		return
	}
	encoded := string(raw)
	if m.openCodePluginContextReady && encoded == m.openCodePluginContextRaw {
		return
	}
	m.openCodePluginContextReady = true
	m.openCodePluginContextRaw = encoded
	if !binding.Enabled() {
		host.RevokeBehaviorConfig(opencodeplugin.BehaviorContextWindow, raw)
		return
	}
	if host.SetBehaviorConfig(opencodeplugin.BehaviorContextWindow, raw) {
		m.waitOpenCodePluginConfigApplied(host)
	}
}

func (m *Manager) waitOpenCodePluginConfigApplied(host *opencodeplugin.Host) {
	if m == nil || host == nil || !host.Ready() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), opencodeplugin.ConfigApplyBudget)
	defer cancel()
	if err := host.WaitConfigApplied(ctx, host.ConfigRevision()); err != nil && m.logger != nil {
		m.logger.Debug("opencode plugin context binding not applied before prompt",
			zap.Error(err))
	}
}

func (m *Manager) syncOpenCodePluginScheduledBinding(
	host *opencodeplugin.Host, agentAdapter adapter.AgentAdapter,
) {
	m.openCodePluginSyncMu.Lock()
	binding, recovered := m.syncOpenCodePluginScheduledBindingLocked(host, agentAdapter)
	m.syncOpenCodePluginContextBindingLocked(host, agentAdapter)
	m.openCodePluginSyncMu.Unlock()
	m.signalRecoveredScheduledRuns(binding, recovered)
}

func (m *Manager) syncOpenCodePluginScheduledBindingLocked(
	host *opencodeplugin.Host, agentAdapter adapter.AgentAdapter,
) (opencodeplugin.ScheduledTurnBinding, []opencodeplugin.ScheduledRecoveredRun) {
	var binding opencodeplugin.ScheduledTurnBinding
	if _, durable := m.deliveryJournalHandle(); durable {
		if source, ok := agentAdapter.(openCodePluginScheduledBindingSource); ok {
			if value, enabled := source.OpenCodePluginScheduledBinding(); enabled {
				binding = value
			}
		}
	}
	raw, err := opencodeplugin.MarshalScheduledConfig(binding)
	if err != nil {
		return opencodeplugin.ScheduledTurnBinding{}, nil
	}
	encoded := string(raw)
	if m.openCodePluginScheduledReady && encoded == m.openCodePluginScheduledRaw {
		return opencodeplugin.ScheduledTurnBinding{}, nil
	}
	m.openCodePluginScheduledReady = true
	m.openCodePluginScheduledRaw = encoded
	if !binding.Enabled() {
		host.RevokeBehaviorConfig(opencodeplugin.BehaviorScheduledTurns, raw)
		return opencodeplugin.ScheduledTurnBinding{}, nil
	}
	recovered := m.recoveredScheduledRuns(context.Background(), binding)
	configRaw := raw
	if len(recovered) > 0 {
		reconciled := binding
		reconciled.RecoveredRuns = recovered
		if encodedConfig, encodeErr := opencodeplugin.MarshalScheduledConfig(reconciled); encodeErr == nil {
			configRaw = encodedConfig
		}
	}
	host.SetBehaviorConfig(opencodeplugin.BehaviorScheduledTurns, configRaw)
	return binding, recovered
}

func (m *Manager) signalRecoveredScheduledRuns(
	binding opencodeplugin.ScheduledTurnBinding,
	recovered []opencodeplugin.ScheduledRecoveredRun,
) {
	for _, run := range recovered {
		if signalErr := m.signalRecoveredScheduledUncertainty(
			context.Background(), binding, run,
		); signalErr != nil {
			m.logger.Warn("failed to record recovered scheduled turn uncertainty", zap.Error(signalErr))
		}
	}
}

// CommitOpenCodePluginObservation is the plugin host's commit-before-ack
// boundary. It joins the ordinary ordered delivery journal and publishes only
// after a durable commit. It never creates a turn or completes a submission.
func (m *Manager) CommitOpenCodePluginObservation(ctx context.Context, admission opencodeplugin.Admission) (func(), error) {
	if m == nil || strings.TrimSpace(admission.EventID) == "" {
		return nil, context.Canceled
	}
	if admission.ContextWindow != nil {
		return m.commitContextWindowObservation(ctx, admission)
	}
	if admission.Scheduled != nil {
		return m.commitScheduledTurnObservation(ctx, admission)
	}
	release, err := m.beginOpenCodePluginAdmission(admission)
	if err != nil {
		return nil, err
	}
	if admission.Check != nil && !admission.Check() {
		if release != nil {
			release()
		}
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	observation := admission.Observation
	if observation.SessionID == "" {
		observation.SessionID = m.cfg.SessionID
	}
	submissionID := admission.SubmissionID
	if submissionID == "" {
		submissionID = m.submissionForGeneration(admission.PromptGeneration)
	}
	event := adapter.AgentEvent{
		Type:                 streams.EventTypeBackgroundWorkUpdated,
		SessionID:            observation.SessionID,
		BackgroundWork:       &observation,
		DeliverySubmissionID: submissionID,
		PromptGeneration:     admission.PromptGeneration,
		DeliveryEventID:      admission.EventID,
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if release != nil {
		release()
	}
	if err != nil {
		return nil, err
	}
	m.openCodePluginMu.Lock()
	retirer := m.openCodePluginRetirer
	m.openCodePluginMu.Unlock()
	if retirer != nil {
		retirer.RetireOpenCodePluginClaim(admission)
	}
	return func() {
		if m.adapter != nil {
			m.syncOpenCodePluginClaims(m.adapter)
		}
		m.sendUpdateBlockingRecorded(persisted)
	}, nil
}

// beginOpenCodePluginAdmission acquires the adapter native-session fence or
// validates the legacy point-in-time fence. The returned release must run after
// the journal write.
func (m *Manager) beginOpenCodePluginAdmission(admission opencodeplugin.Admission) (func(), error) {
	validator, guard := m.openCodePluginAdmissionFence()
	if guard != nil {
		release, ok := guard.BeginOpenCodePluginAdmission(admission)
		if !ok {
			return nil, errOpenCodePluginStaleAdmission
		}
		return release, nil
	}
	if validator != nil {
		if !validator.ValidateOpenCodePluginAdmission(admission) {
			return nil, errOpenCodePluginStaleAdmission
		}
		return nil, nil
	}
	if host := m.openCodePlugin(); host != nil {
		return nil, errOpenCodePluginStaleAdmission
	}
	return nil, nil
}
