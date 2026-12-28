package orchestrator

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// ErrCeilingLaunchDeferred is returned by startTask (and its StartTask*
// variants) when admitOrDeferSeam1 refuses admission: a ceiling_deferred
// record has already been written from the caller's own launch parameters,
// so this launch will be replayed automatically once capacity frees up
// rather than failing outright. A caller that only distinguishes "session
// created" (non-nil execution) from "hard failure" (non-nil error) has no
// way to notice this without checking for this sentinel — the nil execution
// looks the same as it would for an ordinary success it forgot to populate.
// Callers that only care whether the caller-visible request itself is
// blocked (GitHub/automation/watcher auto-start, which hold a one-shot
// claim that a real failure must restore) should treat this sentinel the
// same as a successful dispatch, since the sweep owns retrying it; callers
// that record launch bookkeeping (Office scheduler launch counters, health,
// persisted session id) must treat it as "not launched yet" instead of a
// success.
var ErrCeilingLaunchDeferred = errors.New("orchestrator: launch deferred by session ceiling")

// originFromAutoStart derives the launch origin from the existing autoStart
// signal, the widening AC-13a describes for a seam that has no dedicated origin
// parameter of its own. It is not trusted at the two call sites AC-13d names,
// which force automatic regardless of the autoStart value they carry.
func originFromAutoStart(autoStart bool) launchOrigin {
	if autoStart {
		return launchOriginAutomatic
	}
	return launchOriginManual
}

// seam1Reservation tracks the launch-scoped admission reservation seam 1 takes
// before a session exists (AC-6a). Every return path releases it, by
// deferring releaseIfNotConsumed at the point of admission, until the launch
// this reservation guards actually succeeds. rebindToSession moves the
// reservation onto the created session's id partway through, but rebinding
// alone does not protect it from release — a launch that fails after the
// session exists but before it ever reaches STARTING must still free the
// slot, so release is gated on consumed, not on rebound.
type seam1Reservation struct {
	selection  *explicitWorkflowStartSelection
	controller *sessionCeilingController
	key        string
	rebound    bool
	consumed   bool

	// manualOverride, population, populationKnown and ceiling are the
	// admission decision's own reading, carried forward so AC-14/AC-53's
	// audit write and card warning can be performed once the session this
	// launch creates actually exists (AC-53, AC-14b).
	manualOverride  bool
	population      int
	populationKnown bool
	ceiling         int
}

// rebindToSession moves the reservation onto the created session's id, as one
// operation rather than a release followed by an acquire (AC-6a). The local
// key is updated to match, so a later release (if the launch never reaches
// consume) still targets the reservation the controller is actually holding.
func (r *seam1Reservation) rebindToSession(sessionID string, contexts ...context.Context) error {
	if r == nil || r.controller == nil || r.rebound || sessionID == "" {
		return nil
	}
	ctx := context.Background()
	if len(contexts) > 0 {
		ctx = contexts[0]
	}
	rebound, err := r.controller.rebindAdmission(ctx, r.key, sessionID)
	if err != nil {
		return err
	}
	if rebound {
		r.rebound = true
		r.key = sessionID
	}
	return nil
}

// consume marks the reservation as belonging to a launch that actually
// succeeded, so releaseIfNotConsumed becomes a no-op.
func (r *seam1Reservation) consume() {
	if r == nil {
		return
	}
	r.consumed = true
}

// releaseIfNotConsumed is the deferred cleanup for every return path between
// admission and the launch actually succeeding, including failures that
// happen after rebindToSession has already moved the reservation onto the
// created session's id.
func (r *seam1Reservation) releaseIfNotConsumed() {
	if r == nil || r.controller == nil || r.consumed {
		return
	}
	r.controller.release(r.key)
}

// ceilingCredentialEnvKeys are short-lived Office runtime credentials
// (internal/office/agents/auth.go mints them with a 4-hour expiry) that must
// never be persisted verbatim in task metadata: a launch can sit deferred
// longer than that, and replaying it with an expired bearer token leaves the
// agent unable to call the Kandev API. seam1StartPayload strips them before
// persisting; LaunchCredentialReminter re-mints fresh ones immediately
// before a launch from the durable identity fields (agent/workspace/run id)
// that remain in the payload.
var ceilingCredentialEnvKeys = []string{"KANDEV_API_KEY", "KANDEV_RUN_TOKEN"}

// redactedCeilingLaunchEnv returns a copy of env with ceilingCredentialEnvKeys
// removed, leaving the original map (still used for the live launch attempt
// this payload is only a record of) untouched.
func redactedCeilingLaunchEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return env
	}
	redacted := make(map[string]string, len(env))
	for k, v := range env {
		redacted[k] = v
	}
	for _, k := range ceilingCredentialEnvKeys {
		delete(redacted, k)
	}
	return redacted
}

// LaunchCredentialReminter refreshes Office credentials from trusted run identity
// and the concrete launch session. Sessionless replay uses the persisted session.
type LaunchCredentialReminter interface {
	RemintLaunchCredentials(ctx context.Context, taskID, sessionID string, env map[string]string) (map[string]string, error)
}

// SetLaunchCredentialReminter wires the Office-side credential re-minter.
// See LaunchCredentialReminter.
func (s *Service) SetLaunchCredentialReminter(r LaunchCredentialReminter) {
	s.launchCredentialReminter = r
}

// CeilingDeferredLaunchSettler observes the terminal outcome of a deferred
// launch the ceiling owned. The caller that queued the launch settles its own
// durable record from the recorded Office run identity; it must not launch,
// retry, or otherwise replace the ceiling's single launch.
type CeilingDeferredLaunchSettler interface {
	// CeilingDeferredLaunchSessionPrepared binds a replayed Office run to its
	// prepared session before the launch can dispatch its first prompt. It
	// returns the exact claim timestamp for a later pre-start failure.
	CeilingDeferredLaunchSessionPrepared(ctx context.Context, taskID, causingRunID, sessionID string) (time.Time, error)
	// CeilingDeferredLaunchReplayed reports that the ceiling replay admitted
	// the launch. sessionID and turnID are empty when the replayed kind does
	// not create them.
	CeilingDeferredLaunchReplayed(ctx context.Context, taskID, causingRunID, sessionID, turnID string) error
	// CeilingDeferredLaunchDropped reports that the ceiling terminally dropped
	// the launch. sessionID and claimedAt identify the exact replay claim when
	// session preparation completed before dispatch failed.
	CeilingDeferredLaunchDropped(
		ctx context.Context, taskID, causingRunID, sessionID string, claimedAt time.Time, reasonCode, detail string,
	) error
}

// SetCeilingDeferredLaunchSettler wires the caller-owned settlement observer.
// See CeilingDeferredLaunchSettler.
func (s *Service) SetCeilingDeferredLaunchSettler(v CeilingDeferredLaunchSettler) {
	s.ceilingDeferredLaunchSettler = v
}

// ceilingPayloadCausingRunIDKey holds the caller's trusted run identity in a
// ceiling "start" replay payload. startTaskOptions is rebuilt from the payload
// on replay, so the identity has to round-trip or the replayed launch loses
// its caller attribution.
const ceilingPayloadCausingRunIDKey = "causing_run_id"

// seam1StartPayload builds the AC-42 "start" replay row from startTask's own
// frame, at the point the gate is consulted — before any workflow-step profile
// resolution, so the recorded profile is the one the caller actually chose.
func seam1StartPayload(
	agentProfileID, executorID, executorProfileID, priority, prompt, workflowStepID string,
	planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	opts startTaskOptions,
) map[string]interface{} {
	payload := map[string]interface{}{
		metaKeyAgentProfileID:    agentProfileID,
		"executor_id":            executorID,
		metaKeyExecutorProfile:   executorProfileID,
		"priority":               priority,
		metaKeyPrompt:            prompt,
		metaKeyWorkflowStepID:    workflowStepID,
		metaKeyPlanMode:          planMode,
		metaKeyAttachments:       attachments,
		"env":                    redactedCeilingLaunchEnv(opts.Env),
		"route":                  opts.Route,
		"ad_hoc":                 opts.AdHoc,
		"profile_explicit":       opts.ProfileExplicit,
		"auto_start":             autoStart,
		"additional_skill_slugs": opts.AdditionalSkillSlugs,
		"entry_options":          opts.EntryOptions,
		"workflow_entry_id":      opts.WorkflowEntryID,
		"origin":                 string(opts.Origin),
		// Retain the spawn-only binding policy so a deferred replay creates the
		// helper without rebinding the source step it was spawned from.
		"preserve_workflow_source_binding": opts.PreserveWorkflowSourceBinding,
	}
	if opts.SpawnOrigin != nil {
		payload["spawn_origin"] = map[string]interface{}{
			metaKeyTaskID:    opts.SpawnOrigin.TaskID,
			metaKeySessionID: opts.SpawnOrigin.SessionID,
			"session_name":   opts.SpawnOrigin.SessionName,
		}
	}
	if opts.ceilingEntryBinding != nil {
		payload[models.CeilingLaunchEntryBindingKey] = ceilingEntryBindingValue(*opts.ceilingEntryBinding)
	}
	if opts.AutomationRun != nil {
		payload[ceilingPayloadAutomationRunKey] = automationRunForCeilingPayload(opts.AutomationRun)
	}
	if opts.CausingRunID != "" {
		payload[ceilingPayloadCausingRunIDKey] = opts.CausingRunID
	}
	if opts.AgentRequested {
		payload["agent_requested"] = true
	}
	return payload
}

// admitOrDeferSeam1 is Service.startTask's AC-4a gate: consulted before its own
// claimDeferredLaunchForStart, keyed by no session id yet (AC-6a). On refusal it
// persists the ceiling_deferred record from the caller-supplied AC-42 "start"
// payload and reports the decision so the caller returns without creating a
// session, materializing a workspace, or claiming the launch intent it holds.
//
// The returned reservation is non-nil only when the launch is admitted. The
// caller is responsible for deferring reservation.releaseIfNotConsumed,
// calling reservation.rebindToSession once the session exists, and calling
// reservation.consume once the launch actually succeeds.
func (s *Service) admitOrDeferSeam1(
	ctx context.Context, taskID string, origin launchOrigin, startPayload map[string]interface{}, logicalProfiles ...string,
) (reservation *seam1Reservation, deferred bool, err error) {
	profileID, _ := startPayload[metaKeyAgentProfileID].(string)
	if len(logicalProfiles) > 0 {
		profileID = logicalProfiles[0]
	}
	profileExplicit, _ := startPayload["profile_explicit"].(bool)
	selection := &explicitWorkflowStartSelection{entryID: int64Field(startPayload, "workflow_entry_id")}
	stepID, _ := startPayload[metaKeyWorkflowStepID].(string)
	decision := s.sessionCeiling.admit(ctx, admissionRequest{
		taskID:          taskID,
		profileID:       profileID,
		profileExplicit: profileExplicit, workflowStepID: stepID, startSelection: selection,
		origin: origin,
		seam:   "startTask",
	})
	return s.completeSeam1Admission(ctx, taskID, startPayload, decision, selection, origin)
}

func (s *Service) completeSeam1Admission(ctx context.Context, taskID string, startPayload map[string]interface{}, decision admissionDecision, selection *explicitWorkflowStartSelection, origins ...launchOrigin) (*seam1Reservation, bool, error) {
	if decision.admitted {
		return &seam1Reservation{selection: selection,
			controller: s.sessionCeiling, key: decision.reservationKey,
			manualOverride: decision.manualOverride, population: decision.population,
			populationKnown: decision.populationKnown, ceiling: decision.ceiling,
		}, false, nil
	}
	startPayload = s.enrichCeilingLaunchPayload(ctx, taskID, "", startPayload)

	if err := s.deferCeilingRefusal(ctx, taskID, "", models.CeilingLaunchStart, startPayload, decision.reasonCode,
		decision.population, decision.populationKnown, decision.ceiling, ceilingAdmissionOrigin(origins...)); err != nil {
		s.logger.Zap().Error("could not persist a ceiling deferral; the launch could not be admitted or recorded",
			zap.String("task_id", taskID), zap.String(ceilingFieldReasonCode, ceilingReasonDeferWriteFailed), zap.Error(err))
		return nil, false, err
	}
	return nil, true, nil
}
