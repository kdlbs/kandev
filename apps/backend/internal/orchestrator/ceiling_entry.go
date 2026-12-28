package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

type ceilingEntryBindingContextKey struct{}
type ceilingEntryKindContextKey struct{}

const (
	legacyWorkflowEntryIdentity       = "legacy:unknown"
	ceilingEntryDetailStepChanged     = "workflow destination step changed"
	ceilingEntryDetailWorkflowChanged = "workflow destination workflow changed"
)

// withCeilingEntryBinding carries the immutable workflow-entry identity through
// replay helpers that otherwise use the public launch APIs. The context value
// is only an internal guard; the durable payload remains the source of truth.
func withCeilingEntryBinding(ctx context.Context, binding *models.CeilingWorkflowEntryBinding) context.Context {
	if binding == nil {
		return ctx
	}
	copyOfBinding := *binding
	return context.WithValue(ctx, ceilingEntryBindingContextKey{}, copyOfBinding)
}

func ceilingEntryBindingFromContext(ctx context.Context) *models.CeilingWorkflowEntryBinding {
	if ctx == nil {
		return nil
	}
	binding, ok := ctx.Value(ceilingEntryBindingContextKey{}).(models.CeilingWorkflowEntryBinding)
	if !ok || !binding.Valid() {
		return nil
	}
	return &binding
}

// withCeilingEntryBindingForSession preserves the committed workflow-entry
// identity when a terminal destination is replaced after admission. The
// route/entry fields remain immutable; only the newly allocated destination
// session is allowed to change.
func withCeilingEntryBindingForSession(ctx context.Context, sessionID string) context.Context {
	binding := ceilingEntryBindingFromContext(ctx)
	if binding == nil || sessionID == "" || binding.DestinationSessionID == sessionID {
		return ctx
	}
	updated := *binding
	updated.DestinationSessionID = sessionID
	return withCeilingEntryBinding(ctx, &updated)
}

func withCeilingEntryKind(ctx context.Context, kind models.CeilingLaunchKind) context.Context {
	return context.WithValue(ctx, ceilingEntryKindContextKey{}, kind)
}

func ceilingEntryKindFromContext(ctx context.Context) models.CeilingLaunchKind {
	if ctx == nil {
		return ""
	}
	kind, _ := ctx.Value(ceilingEntryKindContextKey{}).(models.CeilingLaunchKind)
	return kind
}

type ceilingEntryDisposition int

const (
	ceilingEntryValid ceilingEntryDisposition = iota
	ceilingEntrySuperseded
	// ceilingEntryUnavailable keeps the record for a later pass: the route
	// or step read failed and retrying may succeed. Structural dead ends
	// that can never become valid use ceilingEntryPermanentlyUnavailable.
	ceilingEntryUnavailable
	// ceilingEntryPermanentlyUnavailable terminates the record: the queued
	// entry is structurally unable to start (a sessionless legacy start or
	// an unresolvable workflow binding), so no later sweep can replay it.
	ceilingEntryPermanentlyUnavailable
)

// ErrCeilingLaunchSuperseded is returned after a replay claim when the
// workflow entry or destination changed before runtime admission. The caller
// gives the old record a terminal disposition instead of retargeting it.
var ErrCeilingLaunchSuperseded = fmt.Errorf("ceiling deferred workflow entry was superseded")

func cloneCeilingPayload(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return map[string]interface{}{}
	}
	clone := make(map[string]interface{}, len(payload)+1)
	for key, value := range payload {
		clone[key] = value
	}
	return clone
}

func ceilingEntryBindingValue(binding models.CeilingWorkflowEntryBinding) map[string]interface{} {
	value := map[string]interface{}{
		"workflow_id":         binding.WorkflowID,
		"destination_step_id": binding.DestinationStepID,
		"route_operation_id":  binding.RouteOperationID,
		"entry_identity":      binding.EntryIdentity,
	}
	if binding.DestinationSessionID != "" {
		value["destination_session_id"] = binding.DestinationSessionID
	}
	return value
}

// deriveCeilingEntryBinding obtains the binding from the task's committed or
// prepared route, or from the immutable workflow-step entry identity when the
// route is not materialized yet. It deliberately does not consult workflow
// history: the route or transition ledger is the task-owned admission contract
// and is the only identity replay may safely compare.
//
// A step read failure is reported as an error, not as an underivable binding:
// the record may become valid on a later pass, so validation retries it. Only
// structurally incomplete inputs (a missing step, route, workflow, or entry
// identity) resolve to not-derived without an error.
//
//nolint:cyclop,funlen // Binding resolution validates independent route, workflow, and recipient identities.
func (s *Service) deriveCeilingEntryBinding(
	ctx context.Context,
	task *models.Task,
	payload map[string]interface{},
	sessionID string,
) (models.CeilingWorkflowEntryBinding, bool, error) {
	if task == nil || boolField(payload, "ad_hoc") {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	}
	if binding, present, err := models.ReadCeilingWorkflowEntryBinding(payload); err != nil {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	} else if present {
		return binding, true, nil
	}

	requestedStepID := stringField(payload, metaKeyWorkflowStepID)
	if requestedStepID == "" {
		requestedStepID = task.WorkflowStepID
	}
	if requestedStepID == "" {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	}

	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	if ok && (route.EntryIdentity == "" || route.OperationID == "" || route.DestinationStepID != requestedStepID) {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	}

	var step *wfmodels.WorkflowStep
	if s.workflowStepGetter != nil {
		var stepErr error
		step, stepErr = s.workflowStepGetter.GetStep(ctx, requestedStepID)
		// A deleted step is a structural dead end, not a failed read: resolve it
		// as not-derived so validation drops the record instead of retrying it
		// forever. Every other read error is retryable.
		if stepErr != nil && !errors.Is(stepErr, wfmodels.ErrWorkflowStepNotFound) {
			return models.CeilingWorkflowEntryBinding{}, false, stepErr
		}
		if step == nil {
			return models.CeilingWorkflowEntryBinding{}, false, nil
		}
	}
	workflowID := task.WorkflowID
	if step != nil && step.WorkflowID != "" {
		workflowID = step.WorkflowID
	}
	if workflowID == "" {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	}

	entryID := int64Field(payload, "workflow_entry_id")
	entryIdentity, identityErr := s.readWorkflowEntryIdentity(ctx, task.ID, entryID)
	if identityErr != nil {
		return models.CeilingWorkflowEntryBinding{}, false, identityErr
	}
	if ok {
		// A route already carries the authoritative identity. A supplied
		// transition id must still agree with it, otherwise this payload belongs
		// to a different entry than the route currently committed on the task.
		if entryID > 0 && route.EntryIdentity != entryIdentity {
			return models.CeilingWorkflowEntryBinding{}, false, nil
		}
		entryIdentity = route.EntryIdentity
	}
	if entryIdentity == legacyWorkflowEntryIdentity {
		return models.CeilingWorkflowEntryBinding{}, false, nil
	}

	destinationSessionID := sessionID
	if ok && route.DestinationID != "" {
		destinationSessionID = route.DestinationID
	}
	if expectedSessionID := sessionIDFromPayload(payload); expectedSessionID != "" {
		if destinationSessionID != "" && destinationSessionID != expectedSessionID {
			return models.CeilingWorkflowEntryBinding{}, false, nil
		}
		destinationSessionID = expectedSessionID
	}

	operationID := ""
	if ok {
		operationID = route.OperationID
	} else {
		var target *wfmodels.WorkflowSessionTarget
		if step != nil {
			target = step.SessionTarget
		}
		operationID = workflowSessionRouteID(
			task.ID,
			requestedStepID,
			entryIdentity,
			target,
			s.resolveStepProfileSessionStartPolicy(step),
		)
	}
	return models.CeilingWorkflowEntryBinding{
		WorkflowID:           workflowID,
		DestinationStepID:    requestedStepID,
		RouteOperationID:     operationID,
		EntryIdentity:        entryIdentity,
		DestinationSessionID: destinationSessionID,
	}, true, nil
}

// workflowEntryBindingForStep creates the binding used by workflow entry
// dispatch before a session route exists. A transition entry id is preferred;
// the repository's latest transition or the task creation stamp is the bounded
// fallback for legacy/manual entry paths.
func (s *Service) workflowEntryBindingForStep(
	ctx context.Context,
	taskID string,
	step *wfmodels.WorkflowStep,
	sessionID string,
	entryIDs ...int64,
) (*models.CeilingWorkflowEntryBinding, bool) {
	if taskID == "" || step == nil || step.ID == "" || step.WorkflowID == "" {
		return nil, false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, false
	}
	// A zero entry id is the legacy processOnEnter path. Without a committed
	// route it has no durable entry identity that can safely bind a dispatch;
	// do not synthesize one from the task creation timestamp and then make every
	// ordinary workflow prompt look like a replay-owned launch.
	if len(entryIDs) == 0 || entryIDs[0] <= 0 {
		if _, routePresent := models.LoadWorkflowSessionRoute(task.Metadata); !routePresent {
			return nil, false
		}
	}
	payload := map[string]interface{}{
		metaKeyWorkflowStepID: step.ID,
	}
	if len(entryIDs) > 0 && entryIDs[0] > 0 {
		payload["workflow_entry_id"] = entryIDs[0]
	}
	binding, ok, _ := s.deriveCeilingEntryBinding(ctx, task, payload, sessionID)
	if !ok {
		return nil, false
	}
	return &binding, true
}

// workflowEntryDispatchIsCurrent rejects a late on_enter callback before it
// can build or send a prompt for a successor route. Binding derivation is
// intentionally best-effort for legacy callers, so a failed derivation alone
// must not be interpreted as permission to dispatch an old callback.
func (s *Service) workflowEntryDispatchIsCurrent(
	ctx context.Context,
	taskID string,
	step *wfmodels.WorkflowStep,
	entryIDs ...int64,
) bool {
	return s.workflowEntryDispatchIsCurrentForSession(ctx, taskID, "", step, entryIDs...)
}

func (s *Service) workflowEntryDispatchIsCurrentForSession(
	ctx context.Context,
	taskID, sessionID string,
	step *wfmodels.WorkflowStep,
	entryIDs ...int64,
) bool {
	if s == nil || s.repo == nil || taskID == "" || step == nil {
		return false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		if err != nil {
			s.logger.Warn("workflow entry dispatch skipped because task ownership could not be read",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return false
	}
	route, routePresent := models.LoadWorkflowSessionRoute(task.Metadata)
	if !routePresent {
		// A present but malformed route is an ownership read failure, not a
		// legacy task with no route. Do not let a late callback fall back to the
		// task's mutable step fields in that case.
		if _, metadataRoutePresent := task.Metadata[models.MetaKeyWorkflowSessionRoute]; metadataRoutePresent {
			s.logger.Info("workflow entry dispatch skipped because the committed route is invalid",
				zap.String("task_id", taskID))
			return false
		}
		// Legacy/manual callbacks have no route to compare. The step-entry ledger
		// already owns the callback's exact entry id. Verify both the current task
		// step and the latest ledger row before preserving this compatibility path.
		if len(entryIDs) > 0 && entryIDs[0] > 0 &&
			!s.workflowEntryDispatchMatchesCurrentTaskEntry(ctx, task, step, entryIDs...) {
			s.logger.Info("workflow entry dispatch skipped after task entry changed",
				zap.String("task_id", taskID),
				zap.String("callback_step_id", step.ID),
			)
			return false
		}
		return true
	}
	return s.workflowEntryDispatchRouteIsCurrent(ctx, taskID, task, route, sessionID, step, entryIDs...)
}

func (s *Service) workflowEntryDispatchRouteIsCurrent(
	ctx context.Context,
	taskID string,
	task *models.Task,
	route models.WorkflowSessionRoute,
	sessionID string,
	step *wfmodels.WorkflowStep,
	entryIDs ...int64,
) bool {
	if task.WorkflowID != "" && step.WorkflowID != "" && task.WorkflowID != step.WorkflowID {
		s.logger.Info("workflow entry dispatch skipped after workflow changed",
			zap.String("task_id", taskID),
			zap.String("workflow_id", task.WorkflowID),
			zap.String("callback_workflow_id", step.WorkflowID),
		)
		return false
	}
	// A workflow transition commits the task step before the selected session
	// route is replaced. The callback for that exact transition is therefore
	// allowed to replace the previous route; a callback for an older transition
	// still fails the task-step and ledger-identity checks below.
	if s.workflowEntryDispatchMayReplaceRoute(ctx, task, route, sessionID, step, entryIDs...) {
		return true
	}
	if route.Phase == workflowSessionRouteCommitted && route.DestinationID == "" {
		s.logger.Info("workflow entry dispatch skipped because the committed route has no destination",
			zap.String("task_id", taskID))
		return false
	}
	if route.DestinationStepID != step.ID {
		s.logger.Info("workflow entry dispatch skipped after destination route changed",
			zap.String("task_id", taskID),
			zap.String("route_step_id", route.DestinationStepID),
			zap.String("callback_step_id", step.ID),
		)
		return false
	}
	if sessionID != "" && route.DestinationID != "" && route.DestinationID != sessionID {
		s.logger.Info("workflow entry dispatch skipped after destination session changed",
			zap.String("task_id", taskID),
			zap.String("route_session_id", route.DestinationID),
			zap.String("callback_session_id", sessionID),
		)
		return false
	}
	return s.workflowEntryDispatchIdentityIsCurrent(taskID, route, entryIDs...)
}

func (s *Service) workflowEntryDispatchMayReplaceRoute(
	ctx context.Context,
	task *models.Task,
	route models.WorkflowSessionRoute,
	sessionID string,
	step *wfmodels.WorkflowStep,
	entryIDs ...int64,
) bool {
	if !s.workflowEntryDispatchMatchesCurrentTaskEntry(ctx, task, step, entryIDs...) {
		return false
	}
	return route.DestinationStepID != step.ID ||
		!workflowEntryDispatchIdentityMatches(route, entryIDs...) ||
		(sessionID != "" && route.DestinationID != "" && route.DestinationID != sessionID)
}

func (s *Service) workflowEntryDispatchMatchesCurrentTaskEntry(
	ctx context.Context,
	task *models.Task,
	step *wfmodels.WorkflowStep,
	entryIDs ...int64,
) bool {
	if task == nil || step == nil || task.WorkflowStepID != step.ID || len(entryIDs) == 0 || entryIDs[0] <= 0 {
		return false
	}
	if task.WorkflowStepTransitionID > 0 {
		return entryIDs[0] == task.WorkflowStepTransitionID
	}
	currentIdentity := s.workflowEntryIdentity(ctx, task.ID)
	return currentIdentity != legacyWorkflowEntryIdentity &&
		currentIdentity == workflowEntryIdentityForID(entryIDs[0])
}

func workflowEntryIdentityForID(entryID int64) string {
	return fmt.Sprintf("entry:%020d", entryID)
}

func workflowEntryDispatchIdentityMatches(route models.WorkflowSessionRoute, entryIDs ...int64) bool {
	if len(entryIDs) == 0 || entryIDs[0] <= 0 || route.EntryIdentity == "" {
		return false
	}
	return route.EntryIdentity == workflowEntryIdentityForID(entryIDs[0])
}

func (s *Service) workflowEntryDispatchIdentityIsCurrent(
	taskID string,
	route models.WorkflowSessionRoute,
	entryIDs ...int64,
) bool {
	if len(entryIDs) == 0 || entryIDs[0] <= 0 {
		return true
	}
	if route.EntryIdentity == "" {
		s.logger.Info("workflow entry dispatch skipped because the committed route has no entry identity",
			zap.String("task_id", taskID))
		return false
	}
	expectedIdentity := workflowEntryIdentityForID(entryIDs[0])
	if route.EntryIdentity == expectedIdentity {
		return true
	}
	s.logger.Info("workflow entry dispatch skipped after entry identity changed",
		zap.String("task_id", taskID),
		zap.String("route_entry_identity", route.EntryIdentity),
		zap.String("callback_entry_identity", expectedIdentity),
	)
	return false
}

func sessionIDFromPayload(payload map[string]interface{}) string {
	return stringField(payload, metaKeySessionID)
}

func ceilingPayloadHasWorkflowEntryHint(payload map[string]interface{}) bool {
	return stringField(payload, metaKeyWorkflowStepID) != "" ||
		int64Field(payload, "workflow_entry_id") > 0
}

// ceilingDeferralTargetsSession resolves the exact recipient of a deferred
// launch when a caller already has a session identity. Session-backed launch
// kinds carry that identity in their payload. Seam 1's sessionless start kind
// instead obtains it from the committed workflow route, when one exists. A
// caller must not claim a sessionless record merely because it happens to be
// the only record on the task: that would let Send Now consume a successor or
// an unrelated start after the route changed.
func (s *Service) ceilingDeferralTargetsSession(
	ctx context.Context,
	taskID string,
	deferral models.CeilingDeferral,
	expectedSessionID string,
) (bool, error) {
	if expectedSessionID == "" {
		return true, nil
	}
	if destinationID := sessionIDFromCeilingPayload(deferral); destinationID != "" {
		return destinationID == expectedSessionID, nil
	}
	if deferral.Kind != models.CeilingLaunchStart {
		return false, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	route, routePresent := models.LoadWorkflowSessionRoute(task.Metadata)
	if !routePresent || route.DestinationID == "" {
		return false, nil
	}
	if binding, present, bindingErr := models.ReadCeilingWorkflowEntryBinding(deferral.Payload); bindingErr != nil {
		return false, nil
	} else if present &&
		(binding.DestinationSessionID != "" && binding.DestinationSessionID != route.DestinationID ||
			binding.RouteOperationID != route.OperationID ||
			binding.DestinationStepID != route.DestinationStepID ||
			binding.EntryIdentity != route.EntryIdentity) {
		return false, nil
	}
	return route.DestinationID == expectedSessionID, nil
}

// enrichCeilingLaunchPayload adds a route binding when the route is already
// available. Failure to derive one is intentionally non-fatal for a generic
// launch; replay then applies the legacy ambiguity guard.
func (s *Service) enrichCeilingLaunchPayload(
	ctx context.Context,
	taskID string,
	sessionID string,
	payload map[string]interface{},
) map[string]interface{} {
	if _, present, err := models.ReadCeilingWorkflowEntryBinding(payload); err != nil {
		return payload
	} else if present {
		return payload
	}
	if binding := ceilingEntryBindingFromContext(ctx); binding != nil {
		updated := cloneCeilingPayload(payload)
		updated[models.CeilingLaunchEntryBindingKey] = ceilingEntryBindingValue(*binding)
		return updated
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return payload
	}
	if !ceilingPayloadHasWorkflowEntryHint(payload) {
		if task == nil {
			return payload
		}
		if _, routePresent := models.LoadWorkflowSessionRoute(task.Metadata); !routePresent {
			// A session-backed launch without an explicit workflow entry marker is
			// a legacy/generic launch. Do not infer workflow ownership from the
			// task's current step and turn it into a bound record that cannot be
			// validated after a route is absent.
			return payload
		}
	}
	binding, ok, _ := s.deriveCeilingEntryBinding(ctx, task, payload, sessionID)
	if !ok {
		return payload
	}
	updated := cloneCeilingPayload(payload)
	updated[models.CeilingLaunchEntryBindingKey] = ceilingEntryBindingValue(binding)
	return updated
}

// enrichCeilingDeferralBinding performs a conditional payload-only update for
// legacy records. Queue timestamp and all other record identity remain exactly
// as stored. A concurrent successor wins the CAS and is returned to the caller
// for fresh validation. A record another dispatcher has claimed is not written.
//
//nolint:cyclop,nestif,gocognit // Binding enrichment keeps compare-and-set ownership adjacent to the legacy fallback.
func (s *Service) enrichCeilingDeferralBinding(
	ctx context.Context,
	task *models.Task,
	deferral models.CeilingDeferral,
) (models.CeilingDeferral, error) {
	taskID := ""
	if task != nil {
		taskID = task.ID
	}
	ctx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	binding, present, err := models.ReadCeilingWorkflowEntryBinding(deferral.Payload)
	if err != nil {
		s.logger.Zap().Warn("could not decode deferred workflow entry binding",
			zap.String("task_id", taskID), zap.Error(err))
		return deferral, nil
	}
	needsWrite := false
	if present {
		// A seam-1 record may be written before an explicit session-target
		// route commits its destination. Complete the optional destination id
		// once that route is durable, without changing the entry identity.
		if task != nil {
			if route, routePresent := models.LoadWorkflowSessionRoute(task.Metadata); routePresent &&
				route.OperationID == binding.RouteOperationID &&
				route.DestinationStepID == binding.DestinationStepID &&
				route.EntryIdentity == binding.EntryIdentity &&
				route.DestinationID != "" && binding.DestinationSessionID == "" {
				binding.DestinationSessionID = route.DestinationID
				needsWrite = true
			}
		}
		if !needsWrite {
			return deferral, nil
		}
	} else {
		if !ceilingPayloadHasWorkflowEntryHint(deferral.Payload) {
			if task == nil {
				return deferral, nil
			}
			if _, routePresent := models.LoadWorkflowSessionRoute(task.Metadata); !routePresent {
				// A legacy session-backed record has no immutable workflow entry to
				// enrich. Its exact session identity remains the admission guard.
				return deferral, nil
			}
		}
		derived, derivedPresent, deriveErr := s.deriveCeilingEntryBinding(ctx, task, deferral.Payload, sessionIDFromCeilingPayload(deferral))
		if deriveErr != nil {
			return deferral, deriveErr
		}
		if !derivedPresent {
			return deferral, nil
		}
		binding = derived
	}
	for attempt := 0; attempt < deferredLaunchCASRetryBudget; attempt++ {
		record, prior, err := s.repo.GetTaskDeferredLaunch(ctx, task.ID)
		if err != nil {
			return deferral, err
		}
		current, err := models.ReadCeilingDeferral(record)
		if err != nil {
			return deferral, nil
		}
		equivalent, err := sameCeilingDeferralIdentity(current, deferral)
		if err != nil {
			return deferral, err
		}
		if !equivalent {
			return deferral, fmt.Errorf("%w: deferred workflow entry changed while binding", ErrCeilingLaunchSuperseded)
		}
		if s.ceilingDeferralClaimed(record) && !ceilingClaimOwnedByContext(ctx, task.ID, record) {
			return deferral, ErrCeilingLaunchClaimed
		}
		updated := cloneCeilingRecord(record)
		updatedPayload := cloneCeilingPayload(current.Payload)
		updatedPayload[models.CeilingLaunchEntryBindingKey] = ceilingEntryBindingValue(binding)
		updated[models.CeilingLaunchPayloadKey] = updatedPayload
		stored, lostCompare, err := s.repo.SetTaskDeferredLaunchIfUnchanged(ctx, task.ID, prior, updated)
		if err != nil {
			return deferral, err
		}
		if stored {
			current.Payload = updatedPayload
			return current, nil
		}
		if !lostCompare {
			return deferral, fmt.Errorf("repository reported no binding update")
		}
	}
	return deferral, fmt.Errorf("workflow entry binding update retries exhausted")
}

// ceilingDeferralsEquivalentForAdmission keeps a legacy record without the
// optional workflow binding equivalent to the same launch after the binding
// has become available. Once both records carry a binding, the binding is part
// of the identity and must compare exactly.
func ceilingDeferralsEquivalentForAdmission(a, b models.CeilingDeferral) (bool, error) {
	left := cloneCeilingPayload(a.Payload)
	right := cloneCeilingPayload(b.Payload)
	normalizeCeilingAutomationRun(left)
	normalizeCeilingAutomationRun(right)
	// prompt_ensure replay always dispatches with dispatch_only=true regardless
	// of the stored boolean, so re-refusal during replay must reconcile with an
	// existing dispatch_only=false record instead of raising a conflict.
	if a.Kind == models.CeilingLaunchPromptEnsure && b.Kind == models.CeilingLaunchPromptEnsure {
		delete(left, "dispatch_only")
		delete(right, "dispatch_only")
	}
	_, leftBound := left[models.CeilingLaunchEntryBindingKey]
	_, rightBound := right[models.CeilingLaunchEntryBindingKey]
	if leftBound != rightBound {
		delete(left, models.CeilingLaunchEntryBindingKey)
		delete(right, models.CeilingLaunchEntryBindingKey)
	}
	a.Payload = left
	b.Payload = right
	return models.CeilingDeferralsEquivalent(a, b)
}

// validateCeilingEntry compares a claimed record with the current task-owned
// route and destination. It is deliberately read-only. Callers retain the
// record on unavailable reads and only terminally dispose superseded entries.
// It acquires task admission; a context that already owns that admission is
// re-entrant.
func (s *Service) validateCeilingEntry(
	ctx context.Context,
	task *models.Task,
	deferral models.CeilingDeferral,
) (ceilingEntryDisposition, string, error) {
	taskID := ""
	if task != nil {
		taskID = task.ID
	}
	admissionCtx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	return s.validateCeilingEntryWithDestinationState(admissionCtx, task, deferral, true)
}

// validateCeilingEntryWithDestinationState checks the task-owned workflow
// identity and, when requested, the destination's pre-dispatch state. The
// full check is used while a replay still owns a queued record. Dispatch
// helpers also carry the binding into their call graph, but those helpers may
// observe the destination as RUNNING after this launch has claimed it; they
// still need the route/entry guard without mistaking their own state change
// for a competing launch.
//
//nolint:cyclop,gocognit,nestif // Replay admission checks independent task, route, workflow, and destination invariants.
func (s *Service) validateCeilingEntryWithDestinationState(
	ctx context.Context,
	task *models.Task,
	deferral models.CeilingDeferral,
	checkDestinationState bool,
) (ceilingEntryDisposition, string, error) {
	if task == nil {
		return ceilingEntryUnavailable, "task is unavailable", nil
	}
	binding, present, err := models.ReadCeilingWorkflowEntryBinding(deferral.Payload)
	if err != nil {
		return ceilingEntryPermanentlyUnavailable, err.Error(), nil
	}
	route, routePresent := models.LoadWorkflowSessionRoute(task.Metadata)
	payloadStepID := stringField(deferral.Payload, metaKeyWorkflowStepID)
	workflowEntryID := int64Field(deferral.Payload, "workflow_entry_id")
	workflowOrigin := present || payloadStepID != "" || workflowEntryID > 0
	if !present && !boolField(deferral.Payload, "ad_hoc") && routePresent && (deferral.Kind == models.CeilingLaunchStart ||
		(deferral.Kind == models.CeilingLaunchStartCreated && sessionIDFromCeilingPayload(deferral) != "")) {
		workflowOrigin = true
	}
	if !present {
		if !workflowOrigin {
			return s.validateCeilingDestination(ctx, task, deferral, models.CeilingWorkflowEntryBinding{}, true), "", nil
		}
		if !routePresent || route.EntryIdentity == "" {
			return ceilingEntryUnavailable, "workflow entry route is unavailable", nil
		}
		if payloadStepID != "" && route.DestinationStepID != payloadStepID {
			// Only the sessionless seam-1 start can legitimately see a route
			// that lags by one entry: it is queued before the destination route
			// is materialized. Session-bearing records keep the payload-session
			// comparison below, so a stale session is never accepted here.
			if deferral.Kind == models.CeilingLaunchStart && sessionIDFromCeilingPayload(deferral) == "" {
				currentEntry, currentEntryErr := s.unboundSessionlessStartMatchesLaggedRoute(
					ctx, task, deferral.Payload, payloadStepID, route)
				if currentEntryErr != nil {
					return ceilingEntryUnavailable, currentEntryErr.Error(), currentEntryErr
				}
				if currentEntry {
					// The route still belongs to the immediately previous entry,
					// so this record's launch replaces it. Validate the
					// destination without retargeting the older route.
					return s.validateCeilingDestination(ctx, task, deferral, models.CeilingWorkflowEntryBinding{}, checkDestinationState), "", nil
				}
			}
			return ceilingEntrySuperseded, ceilingEntryDetailStepChanged, nil
		}
		if payloadSessionID := sessionIDFromCeilingPayload(deferral); payloadSessionID != "" &&
			route.DestinationID != "" && route.DestinationID != payloadSessionID {
			return ceilingEntrySuperseded, "workflow destination session changed", nil
		}
		// A legacy sessionless start has no recipient identity to compare with
		// the current route. Replaying it against whichever destination happens
		// to be current would retarget an old workflow entry, so only the newer
		// bound form is eligible for this shape. The record can never become
		// valid: drop it instead of pausing forever.
		if deferral.Kind == models.CeilingLaunchStart && sessionIDFromCeilingPayload(deferral) == "" {
			return ceilingEntryPermanentlyUnavailable, "legacy sessionless workflow entry is ambiguous", nil
		}
		derivedBinding, derived, deriveErr := s.deriveCeilingEntryBinding(ctx, task, deferral.Payload, sessionIDFromCeilingPayload(deferral))
		if deriveErr != nil {
			return ceilingEntryUnavailable, deriveErr.Error(), deriveErr
		}
		if !derived {
			return ceilingEntryPermanentlyUnavailable, "workflow entry binding is ambiguous", nil
		}
		binding = derivedBinding
	}
	if !binding.Valid() {
		return ceilingEntryPermanentlyUnavailable, "workflow entry binding is incomplete", nil
	}
	switch {
	case routePresent && (route.OperationID != binding.RouteOperationID ||
		route.DestinationStepID != binding.DestinationStepID ||
		route.EntryIdentity != binding.EntryIdentity ||
		(route.DestinationID != "" && binding.DestinationSessionID != "" && route.DestinationID != binding.DestinationSessionID)):
		return ceilingEntrySuperseded, "workflow destination route changed", nil
	case !routePresent && present:
		// Direct-profile workflow steps do not materialize a
		// workflow_session_route. Their nested binding is still exact: the task
		// must remain on the bound step and the latest transition ledger row must
		// be the entry that created the deferred destination. Explicit session
		// targets continue to require their committed route.
		return s.validateUnroutedWorkflowEntry(ctx, task, deferral, binding, checkDestinationState)
	case !routePresent && task.WorkflowStepID != binding.DestinationStepID &&
		deferral.Kind != models.CeilingLaunchWorkflowStepEnsure:
		return ceilingEntrySuperseded, ceilingEntryDetailStepChanged, nil
	}
	if task.WorkflowID != "" && task.WorkflowID != binding.WorkflowID {
		return ceilingEntrySuperseded, ceilingEntryDetailWorkflowChanged, nil
	}
	currentEntryIdentity, identityErr := s.readWorkflowEntryIdentity(ctx, task.ID)
	if identityErr != nil {
		return ceilingEntryUnavailable, identityErr.Error(), identityErr
	}
	if currentEntryIdentity != legacyWorkflowEntryIdentity && binding.EntryIdentity != currentEntryIdentity {
		return ceilingEntrySuperseded, "workflow entry identity changed", nil
	}
	if s.workflowStepGetter != nil {
		step, stepErr := s.workflowStepGetter.GetStep(ctx, binding.DestinationStepID)
		// A deleted step (not-found) resolves to a nil step and supersedes the
		// record; only a genuine read failure stays retryable.
		if stepErr != nil && !errors.Is(stepErr, wfmodels.ErrWorkflowStepNotFound) {
			return ceilingEntryUnavailable, "workflow destination step could not be read", stepErr
		}
		// Some legacy workflow-step providers return the step without its
		// parent workflow id. The task/route binding remains authoritative in
		// that case; only a populated, conflicting provider id supersedes it.
		if step == nil || (step.WorkflowID != "" && step.WorkflowID != binding.WorkflowID) {
			return ceilingEntrySuperseded, ceilingEntryDetailWorkflowChanged, nil
		}
	}
	return s.validateCeilingDestination(ctx, task, deferral, binding, checkDestinationState), "", nil
}

// workflowEntryTransitionLister reads the step-transition ledger around the
// task's current entry. It is reached through a type assertion on s.repo, like
// the other narrow capabilities of the ceiling replay path.
type workflowEntryTransitionLister interface {
	ListTaskStepTransitions(ctx context.Context, taskID string, beforeID int64, limit int) ([]models.StepTransition, error)
}

// errWorkflowEntryTransitionLedgerUnavailable reports a repository that cannot
// read the step-transition ledger, so a lagging route cannot be proven.
var errWorkflowEntryTransitionLedgerUnavailable = errors.New("workflow entry transition ledger is unavailable")

// unboundSessionlessStartMatchesLaggedRoute reports whether a sessionless start
// record names the task's current workflow entry while the committed route
// belongs to exactly the immediately previous entry. Entry admission defers the
// start before the destination route is materialized, so that route lags by one
// ledger row; any other divergence (an older entry, a foreign entry identity, a
// different destination step) is not lag and stays superseded.
func (s *Service) unboundSessionlessStartMatchesLaggedRoute(
	ctx context.Context,
	task *models.Task,
	payload map[string]interface{},
	payloadStepID string,
	route models.WorkflowSessionRoute,
) (bool, error) {
	currentEntry, err := s.unboundStartTargetsCurrentEntry(ctx, task, payload, payloadStepID)
	if err != nil || !currentEntry {
		return false, err
	}
	return s.routeNamesImmediatelyPreviousEntry(ctx, task, route, int64Field(payload, "workflow_entry_id"))
}

// unboundStartTargetsCurrentEntry requires the payload step to be the task's
// current step and the payload entry id to be the task's latest ledger entry.
func (s *Service) unboundStartTargetsCurrentEntry(
	ctx context.Context,
	task *models.Task,
	payload map[string]interface{},
	payloadStepID string,
) (bool, error) {
	if task == nil || payloadStepID == "" || task.WorkflowStepID != payloadStepID {
		return false, nil
	}
	entryID := int64Field(payload, "workflow_entry_id")
	if entryID <= 0 {
		return false, nil
	}
	currentEntryIdentity, err := s.readWorkflowEntryIdentity(ctx, task.ID)
	if err != nil {
		return false, err
	}
	if currentEntryIdentity == legacyWorkflowEntryIdentity ||
		currentEntryIdentity != workflowEntryIdentityForID(entryID) {
		return false, nil
	}
	if s.workflowStepGetter == nil {
		return true, nil
	}
	step, stepErr := s.workflowStepGetter.GetStep(ctx, payloadStepID)
	if stepErr != nil && !errors.Is(stepErr, wfmodels.ErrWorkflowStepNotFound) {
		return false, stepErr
	}
	if step == nil || (step.WorkflowID != "" && task.WorkflowID != "" && step.WorkflowID != task.WorkflowID) {
		return false, nil
	}
	return true, nil
}

// routeNamesImmediatelyPreviousEntry reports whether the committed route names
// the ledger row immediately before entryID, both by entry identity and by its
// destination step (the step the task just left).
func (s *Service) routeNamesImmediatelyPreviousEntry(
	ctx context.Context,
	task *models.Task,
	route models.WorkflowSessionRoute,
	entryID int64,
) (bool, error) {
	if task == nil || entryID <= 0 {
		return false, nil
	}
	lister, ok := s.repo.(workflowEntryTransitionLister)
	if !ok {
		// Without the ledger the one-entry lag cannot be distinguished from a
		// superseded route. Report read uncertainty so the sweep retains the
		// record for a later pass instead of silently dropping it.
		return false, errWorkflowEntryTransitionLedgerUnavailable
	}
	previous, err := lister.ListTaskStepTransitions(ctx, task.ID, entryID, 1)
	if err != nil {
		return false, err
	}
	if len(previous) != 1 || previous[0].ID <= 0 {
		return false, nil
	}
	if route.EntryIdentity != workflowEntryIdentityForID(previous[0].ID) {
		return false, nil
	}
	previousStepID := previous[0].ToWorkflowStepID
	if previousStepID == nil || *previousStepID != route.DestinationStepID {
		return false, nil
	}
	if previous[0].ToWorkflowID != nil && task.WorkflowID != "" &&
		*previous[0].ToWorkflowID != task.WorkflowID {
		return false, nil
	}
	return true, nil
}

func (s *Service) validateUnroutedWorkflowEntry(
	ctx context.Context,
	task *models.Task,
	deferral models.CeilingDeferral,
	binding models.CeilingWorkflowEntryBinding,
	checkDestinationState bool,
) (ceilingEntryDisposition, string, error) {
	if s.workflowStepGetter == nil {
		return ceilingEntryUnavailable, "workflow destination step cannot be read", nil
	}
	step, err := s.workflowStepGetter.GetStep(ctx, binding.DestinationStepID)
	// A deleted step is a structural dead end, so it supersedes the record;
	// only a genuine read failure stays retryable.
	if err != nil && !errors.Is(err, wfmodels.ErrWorkflowStepNotFound) {
		return ceilingEntryUnavailable, "workflow destination step could not be read", err
	}
	if step == nil {
		return ceilingEntrySuperseded, "workflow destination step no longer exists", nil
	}
	if disposition, detail, handled := unroutedInitialTargetDisposition(task, deferral, binding, step); handled &&
		disposition != ceilingEntryValid {
		return disposition, detail, nil
	}
	if task.WorkflowID != "" && task.WorkflowID != binding.WorkflowID {
		return ceilingEntrySuperseded, ceilingEntryDetailWorkflowChanged, nil
	}
	if task.WorkflowStepID != binding.DestinationStepID {
		return ceilingEntrySuperseded, ceilingEntryDetailStepChanged, nil
	}
	currentEntryIdentity, identityErr := s.readWorkflowEntryIdentity(ctx, task.ID)
	if identityErr != nil {
		return ceilingEntryUnavailable, identityErr.Error(), identityErr
	}
	if currentEntryIdentity == legacyWorkflowEntryIdentity {
		return ceilingEntryPermanentlyUnavailable, "workflow entry identity is unavailable", nil
	}
	if currentEntryIdentity != binding.EntryIdentity {
		return ceilingEntrySuperseded, "workflow entry identity changed", nil
	}
	expectedOperationID := workflowSessionRouteID(
		task.ID,
		binding.DestinationStepID,
		binding.EntryIdentity,
		step.SessionTarget,
		s.resolveStepProfileSessionStartPolicy(step),
	)
	if binding.RouteOperationID != expectedOperationID {
		return ceilingEntrySuperseded, "workflow entry operation changed", nil
	}
	return s.validateCeilingDestination(ctx, task, deferral, binding, checkDestinationState), "", nil
}

func unroutedInitialTargetDisposition(
	task *models.Task,
	deferral models.CeilingDeferral,
	binding models.CeilingWorkflowEntryBinding,
	step *wfmodels.WorkflowStep,
) (ceilingEntryDisposition, string, bool) {
	if step.SessionTarget == nil {
		return ceilingEntryValid, "", false
	}
	if step.SessionTarget.Kind != wfmodels.WorkflowSessionTargetInitial {
		return ceilingEntryPermanentlyUnavailable, "workflow entry route is unavailable", true
	}
	snapshot, available := models.LoadWorkflowInitialSessionSnapshot(task.Metadata)
	if !available || snapshot.SessionID == "" {
		return ceilingEntryPermanentlyUnavailable, "workflow entry route is unavailable", true
	}
	destinationID := binding.DestinationSessionID
	if destinationID == "" {
		destinationID = sessionIDFromCeilingPayload(deferral)
	}
	if destinationID != "" && destinationID != snapshot.SessionID {
		return ceilingEntrySuperseded, "workflow destination session changed", true
	}
	return ceilingEntryValid, "", true
}

func (s *Service) validateCeilingDestination(
	ctx context.Context,
	task *models.Task,
	deferral models.CeilingDeferral,
	binding models.CeilingWorkflowEntryBinding,
	checkDestinationState bool,
) ceilingEntryDisposition {
	destinationID := binding.DestinationSessionID
	if destinationID == "" {
		destinationID = sessionIDFromCeilingPayload(deferral)
	}
	if destinationID == "" {
		return ceilingEntryValid
	}
	session, err := s.repo.GetTaskSession(ctx, destinationID)
	if err != nil || session == nil {
		if err != nil {
			return ceilingEntryUnavailable
		}
		return ceilingEntrySuperseded
	}
	if session.TaskID != task.ID ||
		(isTerminalSessionState(session.State) && !deferredIdleFocusResumeOfCompleted(deferral, session.State)) {
		return ceilingEntrySuperseded
	}
	// A record waiting for capacity must never replay into a provider that has
	// already started. That would duplicate a workflow prompt or continuation.
	// Dispatch-time binding checks can opt out after this launch has itself
	// claimed RUNNING; the task-owned route and session identity remain guarded.
	if checkDestinationState {
		if session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning {
			// Bound workflow entry prompts retain their record while the
			// destination is active. Unbound prompts remain superseded.
			if binding.Valid() {
				return ceilingEntryUnavailable
			}
			return ceilingEntrySuperseded
		}
	}
	return ceilingEntryValid
}

//nolint:cyclop,nestif // The uncommitted-route compatibility path has to stay fenced before strict replay validation.
func (s *Service) validateClaimedCeilingBinding(
	ctx context.Context,
	taskID string,
	binding *models.CeilingWorkflowEntryBinding,
) error {
	if binding == nil {
		return nil
	}
	// Binding validation is the final route read before a concrete launch. Use
	// the same short admission section as route mutation. Nested callers that
	// already own the section are re-entrant through the context marker.
	admissionCtx, release := s.lockCeilingEntryAdmission(ctx, taskID)
	defer release()
	ctx = admissionCtx
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("reload task for deferred workflow entry: %w", err)
	}
	if task == nil {
		return ErrCeilingLaunchSuperseded
	}
	_, routePresent := models.LoadWorkflowSessionRoute(task.Metadata)
	if !routePresent {
		if _, metadataRoutePresent := task.Metadata[models.MetaKeyWorkflowSessionRoute]; metadataRoutePresent {
			return fmt.Errorf("deferred workflow entry ownership is unavailable")
		}
	}
	kind := ceilingEntryKindFromContext(ctx)
	if kind == "" {
		// A normal on_enter callback can carry an in-memory binding before the
		// route commit has been materialized. It is safe only when the task still
		// names the same workflow step and latest entry; durable replay callers
		// always set kind and take the strict committed-route path below.
		if !routePresent {
			if task.WorkflowID != "" && task.WorkflowID != binding.WorkflowID {
				return fmt.Errorf("%w: %s", ErrCeilingLaunchSuperseded, ceilingEntryDetailWorkflowChanged)
			}
			if task.WorkflowStepID != binding.DestinationStepID {
				return fmt.Errorf("%w: %s", ErrCeilingLaunchSuperseded, ceilingEntryDetailStepChanged)
			}
			if disposition := s.validateCeilingDestination(ctx, task, models.CeilingDeferral{
				Kind: models.CeilingLaunchStartCreated,
				Payload: map[string]interface{}{
					metaKeySessionID: binding.DestinationSessionID,
				},
			}, *binding, false); disposition != ceilingEntryValid {
				return fmt.Errorf("deferred workflow entry ownership is unavailable")
			}
			return nil
		}
	}
	if kind == "" {
		kind = models.CeilingLaunchStartCreated
	}
	disposition, detail, validationErr := s.validateCeilingEntryWithDestinationState(ctx, task, models.CeilingDeferral{
		Kind: kind,
		Payload: map[string]interface{}{
			models.CeilingLaunchEntryBindingKey: ceilingEntryBindingValue(*binding),
			metaKeySessionID:                    binding.DestinationSessionID,
		},
	}, false)
	if validationErr != nil {
		return validationErr
	}
	if disposition == ceilingEntrySuperseded || disposition == ceilingEntryPermanentlyUnavailable {
		if detail == "" {
			return ErrCeilingLaunchSuperseded
		}
		return fmt.Errorf("%w: %s", ErrCeilingLaunchSuperseded, detail)
	}
	if disposition == ceilingEntryUnavailable {
		return fmt.Errorf("deferred workflow entry ownership is unavailable")
	}
	return nil
}

func (s *Service) validateContextCeilingEntry(ctx context.Context, taskID string) error {
	return s.validateClaimedCeilingBinding(ctx, taskID, ceilingEntryBindingFromContext(ctx))
}
