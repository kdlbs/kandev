package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

type workflowReviewStore interface {
	CreateWorkflowReviewCandidate(context.Context, *models.WorkflowReviewCandidate) (*models.WorkflowReviewCandidate, bool, error)
	GetLatestWorkflowReviewCandidate(context.Context, string) (*models.WorkflowReviewCandidate, error)
	GetWorkflowReviewCandidate(context.Context, string) (*models.WorkflowReviewCandidate, error)
	ListOpenWorkflowReviewFindings(context.Context, string, string) ([]*models.WorkflowReviewFinding, error)
	MarkWorkflowReviewCandidateStale(context.Context, string) (bool, error)
	BindWorkflowReviewReviewer(context.Context, string, string, string) (*models.WorkflowReviewCandidate, error)
}

func (s *Service) recordWorkflowReviewOfferAfterTransition(
	ctx context.Context,
	taskID, sourceStepID, destinationStepID, sourceSessionID string,
	signal *models.PendingStepCompletionSignal,
) *models.WorkflowReviewCandidate {
	if !s.workflowReviewOfferInputValid(signal, taskID, destinationStepID) {
		return nil
	}
	task, store, ok := s.loadWorkflowReviewOfferContext(ctx, taskID)
	if !ok {
		return nil
	}
	prior, err := store.GetLatestWorkflowReviewCandidate(ctx, taskID)
	if err != nil {
		return nil
	}
	candidate := &models.WorkflowReviewCandidate{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		SourceStepID: sourceStepID, DestinationStepID: destinationStepID,
		SourceEntryID:   workflowEntryIDValue(signal.WorkflowStepTransitionID),
		SourceSessionID: sourceSessionID, SourceSignalID: signal.SignalID,
		ReviewState: models.WorkflowReviewStateRequested,
		InputDigest: s.workflowReviewInputDigestForTask(ctx, task),
	}
	if prior != nil && prior.SourceStepID == sourceStepID && prior.SourceSessionID == sourceSessionID {
		candidate.LineageID = prior.LineageID
		candidate.Generation = prior.Generation + 1
		candidate.ReviewerSessionID = prior.ReviewerSessionID
		candidate.EvidenceVersion = 1
	}
	if candidate.ReviewerSessionID == "" {
		candidate.ReviewerSessionID = s.resolveWorkflowReviewReviewer(ctx, task, destinationStepID, sourceSessionID)
	}
	if prior != nil && prior.SourceSignalID != signal.SignalID {
		_, _ = store.MarkWorkflowReviewCandidateStale(ctx, prior.CandidateRef)
	}
	stored, _, err := store.CreateWorkflowReviewCandidate(ctx, candidate)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to create workflow review candidate",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return nil
	}
	s.attachWorkflowReviewReference(ctx, taskID, destinationStepID, stored, store)
	return stored
}

func (s *Service) workflowReviewOfferInputValid(
	signal *models.PendingStepCompletionSignal,
	taskID, destinationStepID string,
) bool {
	return signal != nil && signal.ReviewRequest && s.repo != nil && taskID != "" && destinationStepID != ""
}

func (s *Service) loadWorkflowReviewOfferContext(
	ctx context.Context,
	taskID string,
) (*models.Task, workflowReviewStore, bool) {
	store, ok := s.repo.(workflowReviewStore)
	if !ok {
		return nil, nil, false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, nil, false
	}
	return task, store, true
}

func workflowEntryIDValue(entry *int64) int64 {
	if entry == nil {
		return 0
	}
	return *entry
}

func (s *Service) resolveWorkflowReviewReviewer(
	ctx context.Context,
	task *models.Task,
	destinationStepID, sourceSessionID string,
) string {
	if task == nil || destinationStepID == "" {
		return ""
	}
	if reviewer := routedWorkflowReviewReviewer(task, destinationStepID, sourceSessionID); reviewer != "" {
		return reviewer
	}
	if reviewer := s.targetWorkflowReviewReviewer(ctx, task.ID, destinationStepID, sourceSessionID); reviewer != "" {
		return reviewer
	}
	return s.fallbackWorkflowReviewReviewer(ctx, task.ID, destinationStepID, sourceSessionID)
}

func routedWorkflowReviewReviewer(task *models.Task, destinationStepID, sourceSessionID string) string {
	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	if !ok || route.DestinationStepID != destinationStepID || route.DestinationID == "" ||
		route.DestinationID == sourceSessionID {
		return ""
	}
	return route.DestinationID
}

func (s *Service) targetWorkflowReviewReviewer(
	ctx context.Context,
	taskID, destinationStepID, sourceSessionID string,
) string {
	if s.workflowStepGetter == nil {
		return ""
	}
	step, err := s.workflowStepGetter.GetStep(ctx, destinationStepID)
	if err != nil || step == nil || step.SessionTarget == nil {
		return ""
	}
	resolution, resolveErr := s.resolveWorkflowSessionTarget(ctx, taskID, step)
	if resolveErr != nil || resolution.session == nil || resolution.session.ID == sourceSessionID {
		return ""
	}
	return resolution.session.ID
}

func (s *Service) fallbackWorkflowReviewReviewer(
	ctx context.Context,
	taskID, destinationStepID, sourceSessionID string,
) string {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return ""
	}
	profileID := s.workflowReviewProfileID(ctx, destinationStepID)
	return selectWorkflowReviewSession(sessions, sourceSessionID, profileID)
}

func (s *Service) workflowReviewProfileID(ctx context.Context, destinationStepID string) string {
	if s.workflowStepGetter == nil {
		return ""
	}
	step, err := s.workflowStepGetter.GetStep(ctx, destinationStepID)
	if err != nil || step == nil {
		return ""
	}
	return step.AgentProfileID
}

func selectWorkflowReviewSession(
	sessions []*models.TaskSession,
	sourceSessionID, profileID string,
) string {
	match := ""
	for _, session := range sessions {
		if session == nil || session.ID == sourceSessionID || isTerminalSessionState(session.State) {
			continue
		}
		if profileID != "" && session.AgentProfileID != profileID {
			continue
		}
		if match != "" && match != session.ID {
			return ""
		}
		match = session.ID
	}
	return match
}

func (s *Service) attachWorkflowReviewReference(
	ctx context.Context,
	taskID, destinationStepID string,
	candidate *models.WorkflowReviewCandidate,
	store workflowReviewStore,
) {
	if candidate == nil || destinationStepID == "" {
		return
	}
	reference := models.WorkflowReviewReferenceFor(candidate,
		openWorkflowReviewFindingIDs(ctx, store, taskID, candidate.LineageID))
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return
	}
	token, hasToken := workflowReviewCarryTokenForDestination(task, destinationStepID)
	if !hasToken {
		token = models.StepHandoffCarryToken{StepID: destinationStepID, Stamp: models.NewWorkflowReviewID("handoff_")}
	}
	token.Review = reference
	setter, ok := s.repo.(taskMetadataKeySetter)
	if !ok {
		return
	}
	if err := setter.SetTaskMetadataKey(ctx, taskID, models.MetaKeyStepHandoffCarry, token); err != nil && s.logger != nil {
		s.logger.Warn("failed to attach workflow review reference to handoff carry",
			zap.String("task_id", taskID), zap.String("step_id", destinationStepID), zap.Error(err))
	}
}

func openWorkflowReviewFindingIDs(
	ctx context.Context,
	store workflowReviewStore,
	taskID, lineageID string,
) []string {
	open, _ := store.ListOpenWorkflowReviewFindings(ctx, taskID, lineageID)
	openIDs := make([]string, 0, len(open))
	for _, finding := range open {
		if finding != nil {
			openIDs = append(openIDs, finding.FindingID)
		}
	}
	return openIDs
}

func workflowReviewCarryTokenForDestination(
	task *models.Task,
	destinationStepID string,
) (models.StepHandoffCarryToken, bool) {
	var token models.StepHandoffCarryToken
	if task.Metadata == nil {
		return token, false
	}
	raw, present := task.Metadata[models.MetaKeyStepHandoffCarry]
	if !present {
		return token, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return token, false
	}
	if err := json.Unmarshal(encoded, &token); err != nil {
		return token, false
	}
	if token.StepID != destinationStepID {
		return models.StepHandoffCarryToken{}, false
	}
	return token, true
}

func (s *Service) bindWorkflowReviewReviewer(
	ctx context.Context,
	taskID, destinationStepID, reviewerSessionID string,
) {
	if s == nil || s.repo == nil || taskID == "" || destinationStepID == "" || reviewerSessionID == "" {
		return
	}
	store, ok := s.repo.(workflowReviewStore)
	if !ok {
		return
	}
	candidate, err := store.BindWorkflowReviewReviewer(ctx, taskID, destinationStepID, reviewerSessionID)
	if err != nil && s.logger != nil {
		s.logger.Warn("failed to bind workflow review reviewer",
			zap.String("task_id", taskID), zap.String("step_id", destinationStepID), zap.Error(err))
		return
	}
	if candidate != nil && candidate.ReviewerSessionID == reviewerSessionID {
		s.attachWorkflowReviewReference(ctx, taskID, destinationStepID, candidate, store)
	}
}

func (s *Service) workflowReviewInputDigestForTask(
	ctx context.Context,
	task *models.Task,
) string {
	var evaluation *models.WorkflowCompletionEvaluation
	if s.workflowCompletionStateStore != nil && task != nil {
		evaluation, _ = s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, task.ID)
	}
	return workflowReviewInputDigest(task, evaluation, "")
}

func workflowReviewInputDigest(
	task *models.Task,
	evaluation *models.WorkflowCompletionEvaluation,
	localDigest string,
) string {
	payload := struct {
		WorkflowID  string `json:"workflow_id,omitempty"`
		StepID      string `json:"step_id,omitempty"`
		EntryID     int64  `json:"entry_id,omitempty"`
		CandidateID string `json:"candidate_id,omitempty"`
		HeadSHA     string `json:"candidate_head_sha,omitempty"`
		BaseSHA     string `json:"candidate_base_sha,omitempty"`
		UpdatedAt   string `json:"candidate_updated_at,omitempty"`
		LocalDigest string `json:"local_digest,omitempty"`
	}{
		LocalDigest: strings.TrimSpace(localDigest),
	}
	if task != nil {
		payload.WorkflowID = task.WorkflowID
		payload.StepID = task.WorkflowStepID
		payload.EntryID = task.WorkflowStepTransitionID
	}
	if evaluation != nil {
		payload.CandidateID = evaluation.CandidateID
		payload.HeadSHA = evaluation.CandidateHeadSHA
		payload.BaseSHA = evaluation.CandidateBaseSHA
		if !evaluation.CandidateUpdatedAt.IsZero() {
			payload.UpdatedAt = evaluation.CandidateUpdatedAt.UTC().Format(time.RFC3339Nano)
		}
	}
	encoded, _ := json.Marshal(payload)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// reconcileWorkflowReviewInputChange renews an open review when observed
// candidate inputs change. Unchanged inputs preserve existing review proof.
func (s *Service) reconcileWorkflowReviewInputChange(
	ctx context.Context,
	task *models.Task,
	evaluation *models.WorkflowCompletionEvaluation,
	localDigest string,
) {
	if s == nil || s.repo == nil || task == nil {
		return
	}
	store, ok := s.repo.(workflowReviewStore)
	if !ok {
		return
	}
	digest := workflowReviewInputDigest(task, evaluation, localDigest)
	latest, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
	if err != nil || latest == nil {
		return
	}
	if latest.ReviewState == models.WorkflowReviewStateStale || latest.ReviewState == models.WorkflowReviewStateSkipped {
		return
	}
	if latest.InputDigest == digest {
		return
	}
	renewed := *latest
	renewed.CandidateRef = ""
	renewed.RequestID = ""
	renewed.SourceSignalID = ""
	renewed.Generation = latest.Generation + 1
	renewed.EvidenceVersion = latest.EvidenceVersion + 1
	renewed.ReviewState = models.WorkflowReviewStateRequested
	renewed.Disposition = ""
	renewed.InputDigest = digest
	renewed.CreatedAt = time.Time{}
	renewed.UpdatedAt = time.Time{}
	_, _ = store.MarkWorkflowReviewCandidateStale(ctx, latest.CandidateRef)
	stored, _, createErr := store.CreateWorkflowReviewCandidate(ctx, &renewed)
	if createErr != nil {
		return
	}
	s.attachWorkflowReviewReference(ctx, task.ID, stored.DestinationStepID, stored, store)
	s.notifyWorkflowReviewRenewal(ctx, stored)
}

func (s *Service) notifyWorkflowReviewRenewal(ctx context.Context, candidate *models.WorkflowReviewCandidate) {
	if s.messageQueue == nil || candidate == nil || candidate.ReviewerSessionID == "" ||
		candidate.ReviewerSessionID == candidate.SourceSessionID {
		return
	}
	identity := messagequeue.QueueSessionIdentity{TaskID: candidate.TaskID, SessionID: candidate.ReviewerSessionID}
	resolved, err := s.messageQueue.ResolveSessionIdentity(ctx, candidate.TaskID, candidate.ReviewerSessionID)
	if err == nil && resolved.SessionIncarnationID != "" {
		identity = resolved
	}
	prompt := "A revised workflow candidate is ready for review. Discover the current review request and candidate reference before issuing a verdict; previous verdicts for earlier inputs are stale."
	_, _, _ = s.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, identity, "revrenew_"+candidate.CandidateRef, prompt, "", messagequeue.QueuedByServer,
		false, nil, map[string]interface{}{
			"kind": "workflow_review_renewal", "candidate_ref": candidate.CandidateRef,
			"request_id": candidate.RequestID,
		}, nil, externalFollowUpAllowedStates(),
	)
}
