package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func (h *Handlers) discoverWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	req workflowWaitRequest,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
) (*ws.Message, error) {
	kind := strings.TrimSpace(req.Kind)
	if !workflowWaitDiscoveryKindSupported(kind) {
		return workflowWaitResponse(msg, workflowWaitUnsupported(kind))
	}
	now := time.Now().UTC()
	if response, err := h.discoverRequestedCIWorkflowWaitSources(ctx, msg, kind, task, session, store, now); response != nil || err != nil {
		return response, err
	}
	if response, err := h.discoverRequestedProcessWorkflowWaitSources(ctx, msg, kind, task, session, store, now); response != nil || err != nil {
		return response, err
	}
	verificationExtras, response, err := h.discoverRequestedVerificationWorkflowWaitSources(ctx, msg, kind, task, session, store, now)
	if response != nil || err != nil {
		return response, err
	}
	reviewExtras, response, err := h.discoverRequestedReviewWorkflowWaitSources(ctx, msg, kind, task, session, store, now)
	if response != nil || err != nil {
		return response, err
	}
	sources, err := store.ListWorkflowWaitSources(ctx, task.ID, session.ID, session.QueueIncarnationID, kind, now)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read workflow wait sources", nil)
	}
	waits, err := store.ListWorkflowWaitsForSession(ctx, task.ID, session.ID, session.QueueIncarnationID)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read active workflow waits", nil)
	}
	extras := mergeWorkflowWaitSourceExtras(verificationExtras, reviewExtras)
	return workflowWaitResponse(msg, workflowWaitDiscoveryPayloadWithReviews(sources, waits, extras))
}

func workflowWaitDiscoveryKindSupported(kind string) bool {
	switch kind {
	case "", "ci", workflowWaitKindProcess, workflowWaitKindReviewerReply, models.WorkflowWaitKindVerification:
		return true
	default:
		return false
	}
}

func mergeWorkflowWaitSourceExtras(groups ...map[string]map[string]any) map[string]map[string]any {
	var merged map[string]map[string]any
	for _, group := range groups {
		for sourceRef, extra := range group {
			if merged == nil {
				merged = make(map[string]map[string]any)
			}
			merged[sourceRef] = extra
		}
	}
	return merged
}

func (h *Handlers) discoverRequestedCIWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	kind string,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (*ws.Message, error) {
	if kind != "" && kind != "ci" {
		return nil, nil
	}
	problem, response, err := h.discoverCIWorkflowWaitSources(ctx, msg, task, session, store, now)
	if err != nil || response != nil {
		return response, err
	}
	if problem != nil && kind == "ci" {
		return workflowWaitResponse(msg, workflowWaitProblemPayload(*problem))
	}
	return nil, nil
}

func (h *Handlers) discoverRequestedProcessWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	kind string,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (*ws.Message, error) {
	if kind != "" && kind != workflowWaitKindProcess {
		return nil, nil
	}
	problem, response, err := h.discoverProcessWorkflowWaitSources(ctx, msg, task, session, store, now)
	if err != nil || response != nil {
		return response, err
	}
	if problem != nil && kind == workflowWaitKindProcess {
		return workflowWaitResponse(msg, workflowWaitProblemPayload(*problem))
	}
	return nil, nil
}

func (h *Handlers) discoverRequestedReviewWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	kind string,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (map[string]map[string]any, *ws.Message, error) {
	if kind != "" && kind != workflowWaitKindReviewerReply {
		return nil, nil, nil
	}
	extras, problem, response, err := h.discoverReviewWorkflowWaitSources(ctx, msg, task, session, store, now)
	if err != nil || response != nil {
		return nil, response, err
	}
	if problem != nil && kind == workflowWaitKindReviewerReply {
		response, responseErr := workflowWaitResponse(msg, workflowWaitProblemPayload(*problem))
		return nil, response, responseErr
	}
	return extras, nil, nil
}

func (h *Handlers) discoverReviewWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (map[string]map[string]any, *workflowWaitSourceProblem, *ws.Message, error) {
	if refresher, ok := h.sessionLauncher.(interface {
		RefreshWorkflowReview(context.Context, *models.Task, string) error
	}); ok {
		if err := refresher.RefreshWorkflowReview(ctx, task, session.ID); err != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to refresh review candidates", nil)
			return nil, nil, response, responseErr
		}
	}
	candidates, err := store.ListWorkflowReviewCandidatesForSession(ctx, task.ID, session.ID)
	if err != nil {
		response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read review candidates", nil)
		return nil, nil, response, responseErr
	}
	extras := make(map[string]map[string]any)
	for _, candidate := range candidates {
		if candidate == nil || candidate.TaskID != task.ID ||
			(candidate.ReviewState != models.WorkflowReviewStateRequested &&
				candidate.ReviewState != models.WorkflowReviewStateChangesRequested) {
			continue
		}
		open, openErr := store.ListOpenWorkflowReviewFindings(ctx, task.ID, candidate.LineageID)
		if openErr != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read review findings", nil)
			return nil, nil, response, responseErr
		}
		openIDs := make([]string, 0, len(open))
		for _, finding := range open {
			if finding != nil && finding.Status == models.WorkflowReviewFindingStateOpen {
				openIDs = append(openIDs, finding.FindingID)
			}
		}
		source := workflowWaitSourceForReview(task, session, candidate, openIDs, now)
		stored, upsertErr := store.UpsertWorkflowWaitSource(ctx, source, now)
		if upsertErr != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to persist review wait source", nil)
			return nil, nil, response, responseErr
		}
		extras[stored.SourceRef] = map[string]any{
			"candidate_ref": candidate.CandidateRef, "request_id": candidate.RequestID,
			"generation": candidate.Generation, "evidence_version": candidate.EvidenceVersion,
			"review_state": candidate.ReviewState, "disposition": candidate.Disposition,
			"open_finding_ids": openIDs,
		}
	}
	return extras, nil, nil, nil
}

func workflowWaitSourceForReview(
	task *models.Task,
	session *models.TaskSession,
	candidate *models.WorkflowReviewCandidate,
	openFindingIDs []string,
	now time.Time,
) *models.WorkflowWaitSource {
	return &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: workflowWaitKindReviewerReply,
		CandidateRef:     candidate.CandidateRef,
		SourceGeneration: models.WorkflowReviewWaitGeneration(candidate),
		Label:            "Review request " + candidate.RequestID,
		Cursor:           models.WorkflowReviewWaitCursor(candidate),
		ExpiresAt:        now.Add(workflowWaitSourceTTL),
	}
}

func (h *Handlers) discoverCIWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (*workflowWaitSourceProblem, *ws.Message, error) {
	if h.taskPRLister == nil {
		return &workflowWaitSourceProblem{Status: "unsupported", Reason: "linked change request observation is unavailable", NextAction: "use another enabled source or inspect the change request manually"}, nil, nil
	}
	prs, err := h.taskPRLister.ListTaskPRsByTaskIDs(ctx, []string{task.ID})
	if err != nil {
		response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read linked change requests", nil)
		return nil, response, responseErr
	}
	for _, pr := range prs[task.ID] {
		if !workflowWaitPullRequestEligible(pr) {
			continue
		}
		if _, err := store.UpsertWorkflowWaitSource(ctx, workflowWaitSourceForPR(task, session, pr, now), now); err != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to persist workflow wait source", nil)
			return nil, response, responseErr
		}
	}
	return nil, nil, nil
}

func (h *Handlers) discoverProcessWorkflowWaitSources(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (*workflowWaitSourceProblem, *ws.Message, error) {
	if h.workflowProcessObserver == nil {
		return &workflowWaitSourceProblem{
			Status: "unsupported", Reason: "process observation is unavailable on this execution runtime",
			NextAction: "inspect the process manually or update the execution runtime",
		}, nil, nil
	}
	observations, err := h.workflowProcessObserver.ListWorkflowProcesses(ctx, session.ID)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrWorkflowProcessUnsupported):
			return &workflowWaitSourceProblem{Status: "unsupported", Reason: "process observation is unavailable on this execution runtime", NextAction: "inspect the process manually or update the execution runtime"}, nil, nil
		case errors.Is(err, models.ErrWorkflowProcessLost), errors.Is(err, context.Canceled):
			return &workflowWaitSourceProblem{Status: "lost", Reason: "the process handle could not be revalidated on the exact execution instance", NextAction: "inspect the process output manually or start a new tracked command"}, nil, nil
		default:
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to read session processes", nil)
			return nil, response, responseErr
		}
	}
	for _, observation := range observations {
		if observation.ProcessID == "" || observation.SessionID != session.ID {
			continue
		}
		if _, err := store.UpsertWorkflowWaitSource(ctx, workflowWaitSourceForProcess(task, session, observation, now), now); err != nil {
			response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to persist workflow wait source", nil)
			return nil, response, responseErr
		}
	}
	return nil, nil, nil
}

func workflowWaitSourceForProcess(
	task *models.Task,
	session *models.TaskSession,
	observation models.WorkflowProcessObservation,
	now time.Time,
) *models.WorkflowWaitSource {
	label := strings.TrimSpace(observation.ScriptName)
	if label == "" {
		label = strings.TrimSpace(observation.Kind)
	}
	if label == "" {
		label = workflowWaitKindProcess
	}
	if len(label) > 96 {
		label = label[:96]
	}
	return &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: workflowWaitKindProcess,
		CandidateRef: observation.ProcessID, SourceGeneration: observation.InstanceID,
		Label: "Managed process " + label, Cursor: observation.Cursor, ExpiresAt: now.Add(workflowWaitSourceTTL),
	}
}

func workflowWaitPullRequestEligible(pr TaskPRInfo) bool {
	return pr.CandidateID != "" && pr.Number > 0 && strings.TrimSpace(pr.HeadSHA) != "" &&
		strings.EqualFold(strings.TrimSpace(pr.State), "open")
}

func workflowWaitSourceForPR(
	task *models.Task,
	session *models.TaskSession,
	pr TaskPRInfo,
	now time.Time,
) *models.WorkflowWaitSource {
	return &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: "ci", CandidateRef: pr.CandidateID,
		SourceGeneration: strings.TrimSpace(pr.HeadSHA), Label: fmt.Sprintf("CI for pull request #%d", pr.Number),
		Cursor: workflowWaitPRCursor(pr), ExpiresAt: now.Add(workflowWaitSourceTTL),
	}
}

func workflowWaitPRCursor(pr TaskPRInfo) string {
	if cursor := strings.TrimSpace(pr.WorkflowWaitCI.Cursor); cursor != "" {
		return cursor
	}
	canonical, _ := json.Marshal(struct{ CandidateID, State, HeadSHA string }{
		pr.CandidateID, strings.ToLower(strings.TrimSpace(pr.State)), strings.TrimSpace(pr.HeadSHA),
	})
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:])
}

func workflowWaitDiscoveryPayload(
	sources []*models.WorkflowWaitSource,
	waits []*models.WorkflowWait,
) map[string]any {
	return workflowWaitDiscoveryPayloadWithReviews(sources, waits, nil)
}

func workflowWaitDiscoveryPayloadWithReviews(
	sources []*models.WorkflowWaitSource,
	waits []*models.WorkflowWait,
	reviewExtras map[string]map[string]any,
) map[string]any {
	publicSources := make([]map[string]any, 0, len(sources))
	for _, source := range sources {
		entry := map[string]any{
			"kind": source.Kind, "label": source.Label, "source_ref": source.SourceRef,
			"cursor": source.Cursor, "expires_at": source.ExpiresAt.UTC().Format(time.RFC3339),
		}
		if extra, ok := reviewExtras[source.SourceRef]; ok {
			for key, value := range extra {
				entry[key] = value
			}
		}
		publicSources = append(publicSources, entry)
	}
	activeWaits := make([]map[string]any, 0, len(waits))
	for _, wait := range waits {
		activeWaits = append(activeWaits, map[string]any{
			"wait_id": wait.WaitID, "kind": wait.Kind, "state": wait.State,
			"deadline": wait.Deadline.UTC().Format(time.RFC3339),
		})
	}
	return map[string]any{
		"status": "discovered", "sources": publicSources, "active_waits": activeWaits,
		"next_action": "register one returned source_ref or cancel an active wait",
	}
}

func (h *Handlers) registerWorkflowWait(
	ctx context.Context,
	msg *ws.Message,
	req workflowWaitRequest,
	task *models.Task,
	session *models.TaskSession,
	launch stepCompletionLaunch,
	store workflowWaitStore,
) (*ws.Message, error) {
	if response, err := validateWorkflowWaitRegistrationInput(msg, req, launch); response != nil || err != nil {
		return response, err
	}
	deadline, err := parseWorkflowWaitDeadline(req.Deadline, time.Now().UTC())
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	now := time.Now().UTC()
	source, response, err := h.loadWorkflowWaitRegistrationSource(ctx, msg, req, task, session, store, now)
	if response != nil || err != nil {
		return response, err
	}
	wait := newWorkflowWaitRequest(req, task, session, launch, source, deadline, now)
	stored, inserted, response, err := h.persistWorkflowWaitRegistration(ctx, msg, task.ID, wait, store)
	if response != nil || err != nil {
		return response, err
	}
	h.publishWorkflowWaitStatusChanged(ctx, task.ID)
	return workflowWaitResponse(msg, workflowWaitRegistrationPayload(stored, inserted))
}

func validateWorkflowWaitRegistrationInput(
	msg *ws.Message,
	req workflowWaitRequest,
	launch stepCompletionLaunch,
) (*ws.Message, error) {
	if err := validateSendOperationIDParam(req.OperationID); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	switch strings.TrimSpace(req.Kind) {
	case "ci", workflowWaitKindProcess, workflowWaitKindReviewerReply, models.WorkflowWaitKindVerification:
	default:
		return workflowWaitResponse(msg, workflowWaitUnsupported(req.Kind))
	}
	if req.SourceRef == "" || launch.Entry == nil || launch.TurnID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation,
			"register requires source_ref and a workflow turn stamped with its current entry", nil)
	}
	return nil, nil
}

func (h *Handlers) loadWorkflowWaitRegistrationSource(
	ctx context.Context,
	msg *ws.Message,
	req workflowWaitRequest,
	task *models.Task,
	session *models.TaskSession,
	store workflowWaitStore,
	now time.Time,
) (*models.WorkflowWaitSource, *ws.Message, error) {
	source, err := store.GetWorkflowWaitSource(ctx, task.ID, session.ID, session.QueueIncarnationID, req.SourceRef, now)
	if errors.Is(err, taskrepo.ErrWorkflowWaitSourceStale) {
		response, responseErr := workflowWaitResponse(msg, map[string]any{
			"status": "stale", "reason": "source handle expired or belongs to another session incarnation",
			"next_action": "discover and register a current source handle",
		})
		return nil, response, responseErr
	}
	if err != nil {
		response, responseErr := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"failed to verify workflow wait source", nil)
		return nil, response, responseErr
	}
	if req.Cursor != "" && req.Cursor != source.Cursor {
		response, responseErr := workflowWaitResponse(msg, map[string]any{
			"status": "stale", "reason": "source cursor changed", "next_action": "discover the current source",
		})
		return nil, response, responseErr
	}
	if problem := h.revalidateWorkflowWaitSource(ctx, task, session, source); problem != nil {
		response, responseErr := workflowWaitResponse(msg, workflowWaitProblemPayload(*problem))
		return nil, response, responseErr
	}
	return source, nil, nil
}

func (h *Handlers) persistWorkflowWaitRegistration(
	ctx context.Context,
	msg *ws.Message,
	taskID string,
	wait *models.WorkflowWait,
	store workflowWaitStore,
) (*models.WorkflowWait, bool, *ws.Message, error) {
	stored, inserted, err := store.RegisterWorkflowWait(ctx, wait)
	if err != nil {
		response, responseErr := workflowWaitRegistrationError(msg, err)
		return nil, false, response, responseErr
	}
	if stored.State == models.WorkflowWaitStateRegistered || stored.State == models.WorkflowWaitStateWaiting {
		if reconciled := h.reconcileRegisteredWorkflowWait(ctx, taskID, stored, store); reconciled != nil {
			stored = reconciled
		}
	}
	return stored, inserted, nil, nil
}

func workflowWaitRegistrationError(msg *ws.Message, err error) (*ws.Message, error) {
	switch {
	case errors.Is(err, taskrepo.ErrWorkflowWaitSourceStale), errors.Is(err, taskrepo.ErrWorkflowWaitTurnClosed),
		errors.Is(err, taskrepo.ErrStepCompletionOwnerRequired), errors.Is(err, taskrepo.ErrStepCompletionOwnerUnavailable),
		errors.Is(err, taskrepo.ErrStepCompletionStale):
		return workflowWaitStaleResponse(msg), nil
	case errors.Is(err, taskrepo.ErrWorkflowWaitCompletionConflict):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation,
			"this turn already owns a workflow completion signal", nil)
	case errors.Is(err, taskrepo.ErrStepCompletionWaitConflict):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation,
			"this turn already yielded to a workflow wait", nil)
	default:
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to register workflow wait", nil)
	}
}

func parseWorkflowWaitDeadline(raw string, now time.Time) (time.Time, error) {
	deadline, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil || !deadline.After(now) || deadline.After(now.Add(workflowWaitSourceTTL)) {
		return time.Time{}, errors.New("deadline must be a future RFC3339 timestamp within 24 hours")
	}
	return deadline.UTC(), nil
}

type workflowWaitSourceProblem struct {
	Status     string
	Reason     string
	NextAction string
}

func workflowWaitProblemPayload(problem workflowWaitSourceProblem) map[string]any {
	status := strings.TrimSpace(problem.Status)
	if status == "" {
		status = "stale"
	}
	next := strings.TrimSpace(problem.NextAction)
	if next == "" {
		next = "discover the current source"
	}
	return map[string]any{"status": status, "reason": problem.Reason, "next_action": next}
}

func (h *Handlers) revalidateWorkflowWaitSource(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	source *models.WorkflowWaitSource,
) *workflowWaitSourceProblem {
	if source == nil {
		return &workflowWaitSourceProblem{Status: "stale", Reason: "source handle is missing"}
	}
	switch source.Kind {
	case "ci":
		return h.revalidateWorkflowWaitCISource(ctx, task.ID, source)
	case workflowWaitKindProcess:
		return h.revalidateWorkflowProcessSource(ctx, session.ID, source)
	case workflowWaitKindReviewerReply:
		return h.revalidateWorkflowReviewSource(ctx, task.ID, session.ID, source)
	case models.WorkflowWaitKindVerification:
		return h.revalidateWorkflowVerificationSource(ctx, task.ID, source)
	default:
		return &workflowWaitSourceProblem{
			Status: "unsupported", Reason: "source kind is unavailable",
			NextAction: "discover an enabled source kind or inspect manually",
		}
	}
}

func (h *Handlers) revalidateWorkflowWaitCISource(
	ctx context.Context,
	taskID string,
	source *models.WorkflowWaitSource,
) *workflowWaitSourceProblem {
	if h.taskPRLister == nil {
		return &workflowWaitSourceProblem{Status: "unsupported", Reason: "linked change request observation is unavailable"}
	}
	prs, err := h.taskPRLister.ListTaskPRsByTaskIDs(ctx, []string{taskID})
	if err != nil {
		return &workflowWaitSourceProblem{Status: "stale", Reason: "linked change request state is unavailable"}
	}
	for _, pr := range prs[taskID] {
		if pr.CandidateID == source.CandidateRef && workflowWaitPullRequestEligible(pr) &&
			strings.TrimSpace(pr.HeadSHA) == source.SourceGeneration && workflowWaitPRCursor(pr) == source.Cursor {
			return nil
		}
	}
	return &workflowWaitSourceProblem{Status: "stale", Reason: "linked change request changed after discovery"}
}

func (h *Handlers) revalidateWorkflowProcessSource(
	ctx context.Context,
	sessionID string,
	source *models.WorkflowWaitSource,
) *workflowWaitSourceProblem {
	if h.workflowProcessObserver == nil {
		return &workflowWaitSourceProblem{
			Status: "unsupported", Reason: "process observation is unavailable on this execution runtime",
			NextAction: "inspect the process manually or update the execution runtime",
		}
	}
	observation, err := h.workflowProcessObserver.GetWorkflowProcess(ctx, sessionID, source.CandidateRef)
	if err != nil {
		if errors.Is(err, models.ErrWorkflowProcessUnsupported) {
			return &workflowWaitSourceProblem{
				Status: "unsupported", Reason: "process observation is unavailable on this execution runtime",
				NextAction: "inspect the process manually or update the execution runtime",
			}
		}
		if errors.Is(err, models.ErrWorkflowProcessLost) {
			return &workflowWaitSourceProblem{
				Status: "lost", Reason: "the process handle no longer matches its exact execution instance",
				NextAction: "inspect the process output manually or start a new tracked command",
			}
		}
		return &workflowWaitSourceProblem{Status: "stale", Reason: "process observation failed"}
	}
	if observation.ProcessID != source.CandidateRef || observation.SessionID != sessionID ||
		observation.InstanceID != source.SourceGeneration {
		return &workflowWaitSourceProblem{
			Status: "lost", Reason: "the process handle identity changed after discovery",
			NextAction: "inspect the process output manually or start a new tracked command",
		}
	}
	if observation.Cursor != source.Cursor {
		return &workflowWaitSourceProblem{Status: "stale", Reason: "process state changed after discovery"}
	}
	return nil
}

func (h *Handlers) revalidateWorkflowReviewSource(
	ctx context.Context,
	taskID, sessionID string,
	source *models.WorkflowWaitSource,
) *workflowWaitSourceProblem {
	store, ok := h.sessionRepo.(workflowWaitStore)
	if !ok {
		return &workflowWaitSourceProblem{Status: "unsupported", Reason: "workflow review storage is unavailable"}
	}
	candidates, err := store.ListWorkflowReviewCandidatesForSession(ctx, taskID, sessionID)
	if err != nil {
		return &workflowWaitSourceProblem{Status: "stale", Reason: "review candidates are unavailable"}
	}
	for _, candidate := range candidates {
		if candidate == nil || candidate.CandidateRef != source.CandidateRef || candidate.TaskID != taskID {
			continue
		}
		expectedGeneration := models.WorkflowReviewWaitGeneration(candidate)
		expectedCursor := models.WorkflowReviewWaitCursor(candidate)
		if candidate.ReviewState == models.WorkflowReviewStateStale || candidate.ReviewState == models.WorkflowReviewStateSkipped ||
			source.SourceGeneration != expectedGeneration ||
			(source.Cursor != "" && source.Cursor != expectedCursor) {
			return &workflowWaitSourceProblem{Status: "stale", Reason: "review candidate changed after discovery", NextAction: "discover the current candidate"}
		}
		return nil
	}
	return &workflowWaitSourceProblem{Status: "lost", Reason: "review candidate is no longer available to this session", NextAction: "discover the current candidate or ask for reassignment"}
}
