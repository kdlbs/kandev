package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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

type workflowReviewPRInputReader interface {
	ListWorkflowReviewPRInputs(context.Context, string) ([]models.WorkflowReviewPRInput, error)
}

type workflowReviewInputGenerationReader interface {
	GetWorkflowReviewInputGeneration(context.Context, string) (int64, error)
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
	snapshot, err := s.workflowReviewInputSnapshot(ctx, task, evaluation, "")
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to bind workflow review inputs at offer time",
				zap.String("task_id", task.ID), zap.Error(err))
		}
		snapshot = workflowReviewMinimalSnapshot(task, evaluation, "")
	}
	return models.WorkflowReviewInputDigest(snapshot)
}

func workflowReviewMinimalSnapshot(
	task *models.Task,
	evaluation *models.WorkflowCompletionEvaluation,
	extraDigest string,
) models.WorkflowReviewInputSnapshot {
	snapshot := models.WorkflowReviewInputSnapshot{ExtraDigest: extraDigest}
	if task != nil {
		snapshot.TaskID = task.ID
		snapshot.WorkflowID = task.WorkflowID
		snapshot.StepID = task.WorkflowStepID
		snapshot.EntryID = task.WorkflowStepTransitionID
	}
	if evaluation != nil {
		snapshot.CandidateID = evaluation.CandidateID
		snapshot.HeadSHA = evaluation.CandidateHeadSHA
		snapshot.BaseSHA = evaluation.CandidateBaseSHA
	}
	return snapshot
}

func (s *Service) workflowReviewInputSnapshot(
	ctx context.Context,
	task *models.Task,
	evaluation *models.WorkflowCompletionEvaluation,
	extraDigest string,
) (models.WorkflowReviewInputSnapshot, error) {
	if task == nil {
		return models.WorkflowReviewInputSnapshot{}, errors.New("workflow review task is unavailable")
	}
	snapshot := workflowReviewMinimalSnapshot(task, nil, extraDigest)
	if err := s.applyWorkflowReviewEntryScope(ctx, task.ID, &snapshot); err != nil {
		return snapshot, err
	}
	prs, err := s.workflowReviewPRInputs(ctx, task.ID)
	if err != nil {
		return snapshot, err
	}
	snapshot.PRs = prs
	locals, err := s.workflowReviewLocalInputs(ctx, task.ID)
	if err != nil {
		return snapshot, err
	}
	snapshot.Locals = locals
	if len(snapshot.PRs) == 0 && len(snapshot.Locals) == 0 && evaluation != nil {
		snapshot.CandidateID = evaluation.CandidateID
		snapshot.HeadSHA = evaluation.CandidateHeadSHA
		snapshot.BaseSHA = evaluation.CandidateBaseSHA
	}
	return snapshot, nil
}

func (s *Service) applyWorkflowReviewEntryScope(
	ctx context.Context,
	taskID string,
	snapshot *models.WorkflowReviewInputSnapshot,
) error {
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return nil
	}
	workflowID, stepID, entryID, err := reader.GetTaskWorkflowStepEntry(ctx, taskID)
	if err != nil {
		return err
	}
	if workflowID != "" {
		snapshot.WorkflowID = workflowID
	}
	if stepID != "" {
		snapshot.StepID = stepID
	}
	snapshot.EntryID = entryID
	return nil
}

func (s *Service) workflowReviewPRInputs(
	ctx context.Context,
	taskID string,
) ([]models.WorkflowReviewPRInput, error) {
	if reader, ok := s.repo.(workflowReviewPRInputReader); ok {
		return reader.ListWorkflowReviewPRInputs(ctx, taskID)
	}
	if s.githubService == nil {
		return nil, nil
	}
	prsByTask, err := s.githubService.ListTaskPRs(ctx, []string{taskID})
	if err != nil {
		return nil, err
	}
	taskPRs := prsByTask[taskID]
	prs := make([]models.WorkflowReviewPRInput, 0, len(taskPRs))
	for _, pr := range taskPRs {
		if pr == nil {
			continue
		}
		baseSHA := ""
		if pr.InboxEvidence != nil {
			baseSHA = pr.InboxEvidence.BaseSHA
		} else {
			baseSHA = models.WorkflowReviewPRBaseSHA(pr.InboxEvidenceJSON)
		}
		prs = append(prs, models.WorkflowReviewPRInput{
			CandidateID: pr.ID, State: pr.State, HeadSHA: pr.HeadSHA, BaseSHA: baseSHA,
		})
	}
	return prs, nil
}

func (s *Service) workflowReviewLocalInputs(
	ctx context.Context,
	taskID string,
) ([]models.WorkflowReviewLocalInput, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	locals := make([]models.WorkflowReviewLocalInput, 0, len(sessions))
	for _, session := range sessions {
		if session == nil || strings.TrimSpace(session.ID) == "" {
			continue
		}
		gitSnapshot, snapshotErr := s.repo.GetLatestGitSnapshot(ctx, session.ID)
		if errors.Is(snapshotErr, sql.ErrNoRows) {
			continue
		}
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		if gitSnapshot == nil || strings.TrimSpace(gitSnapshot.ContentDigest) == "" {
			continue
		}
		locals = append(locals, models.WorkflowReviewLocalInput{
			SessionID: session.ID, Digest: gitSnapshot.ContentDigest,
		})
	}
	return locals, nil
}

// reconcileWorkflowReviewInputChange renews an open review when observed
// candidate inputs change. Unchanged inputs preserve existing review proof.
func (s *Service) reconcileWorkflowReviewInputChange(
	ctx context.Context,
	task *models.Task,
	evaluation *models.WorkflowCompletionEvaluation,
	localDigest string,
) error {
	snapshot, err := s.workflowReviewInputSnapshot(ctx, task, evaluation, localDigest)
	if err != nil {
		return err
	}
	generation, err := s.workflowReviewInputGeneration(ctx, task)
	if err != nil {
		return err
	}
	return s.reconcileWorkflowReviewDigest(ctx, task, models.WorkflowReviewInputDigest(snapshot), generation)
}

func (s *Service) workflowReviewInputGeneration(ctx context.Context, task *models.Task) (int64, error) {
	if s == nil || s.repo == nil || task == nil {
		return 0, nil
	}
	reader, ok := s.repo.(workflowReviewInputGenerationReader)
	if !ok {
		return 0, nil
	}
	return reader.GetWorkflowReviewInputGeneration(ctx, task.ID)
}

func (s *Service) reconcileWorkflowReviewDigest(
	ctx context.Context,
	task *models.Task,
	digest string,
	generation int64,
) error {
	if s == nil || s.repo == nil || task == nil {
		return nil
	}
	store, ok := s.repo.(workflowReviewStore)
	if !ok {
		return nil
	}
	latest, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
	if err != nil {
		return err
	}
	if latest == nil || latest.ReviewState == models.WorkflowReviewStateSkipped {
		return nil
	}
	if latest.InputDigest == digest && latest.InputGeneration == generation {
		return nil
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
	renewed.InputGeneration = generation
	renewed.CreatedAt = time.Time{}
	renewed.UpdatedAt = time.Time{}
	if _, err := store.MarkWorkflowReviewCandidateStale(ctx, latest.CandidateRef); err != nil {
		return err
	}
	stored, _, createErr := store.CreateWorkflowReviewCandidate(ctx, &renewed)
	if createErr != nil {
		return createErr
	}
	s.attachWorkflowReviewReference(ctx, task.ID, stored.DestinationStepID, stored, store)
	s.notifyWorkflowReviewRenewal(ctx, stored)
	return nil
}

// prepareWorkflowReviewMoveGuard binds current review inputs to an automatic
// transition and refuses movement without a current approved disposition.
func (s *Service) prepareWorkflowReviewMoveGuard(
	ctx context.Context,
	task *models.Task,
	fromStepID string,
) (context.Context, bool, error) {
	if s == nil || s.repo == nil || task == nil || fromStepID == "" {
		return ctx, true, nil
	}
	store, ok := s.repo.(workflowReviewStore)
	if !ok {
		return ctx, true, nil
	}
	latest, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
	if err != nil {
		return ctx, false, err
	}
	if latest == nil || latest.DestinationStepID != fromStepID ||
		latest.ReviewState == models.WorkflowReviewStateSkipped {
		return ctx, true, nil
	}
	latest, digest, generation, err := s.refreshWorkflowReviewMoveCandidate(ctx, task, fromStepID, store)
	if err != nil {
		return ctx, false, err
	}
	allowed, err := s.workflowReviewMoveAllowed(ctx, task.ID, latest, digest, generation, store)
	if err != nil || !allowed {
		return ctx, false, err
	}
	return models.WithWorkflowReviewMoveGuard(ctx, task.ID, fromStepID, digest, generation), true, nil
}

func (s *Service) refreshWorkflowReviewMoveCandidate(
	ctx context.Context,
	task *models.Task,
	fromStepID string,
	store workflowReviewStore,
) (*models.WorkflowReviewCandidate, string, int64, error) {
	var evaluation *models.WorkflowCompletionEvaluation
	if s.workflowCompletionStateStore != nil {
		var err error
		evaluation, err = s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, task.ID)
		if err != nil {
			return nil, "", 0, err
		}
	}
	snapshot, err := s.workflowReviewInputSnapshot(ctx, task, evaluation, "")
	if err != nil {
		return nil, "", 0, err
	}
	digest := models.WorkflowReviewInputDigest(snapshot)
	generation, err := s.workflowReviewInputGeneration(ctx, task)
	if err != nil {
		return nil, "", 0, err
	}
	if err := s.reconcileWorkflowReviewDigest(ctx, task, digest, generation); err != nil {
		return nil, "", 0, err
	}
	latest, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
	if err != nil {
		return nil, "", 0, err
	}
	if latest == nil || latest.DestinationStepID != fromStepID {
		return nil, "", 0, errors.New("workflow review candidate changed before admission")
	}
	return latest, digest, generation, nil
}

func (s *Service) workflowReviewMoveAllowed(
	ctx context.Context,
	taskID string,
	latest *models.WorkflowReviewCandidate,
	digest string,
	generation int64,
	store workflowReviewStore,
) (bool, error) {
	if latest.ReviewState == models.WorkflowReviewStateSkipped {
		return true, nil
	}
	if latest.ReviewState != models.WorkflowReviewStateApproved ||
		latest.Disposition != models.WorkflowReviewDispositionPass ||
		latest.InputDigest != digest || latest.InputGeneration != generation {
		return false, nil
	}
	open, err := store.ListOpenWorkflowReviewFindings(ctx, taskID, latest.LineageID)
	if err != nil {
		return false, err
	}
	return len(open) == 0, nil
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
	queued, _, err := s.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, identity, "revrenew_"+candidate.CandidateRef, prompt, "", messagequeue.QueuedByServer,
		false, nil, map[string]interface{}{
			"kind": "workflow_review_renewal", "candidate_ref": candidate.CandidateRef,
			"request_id": candidate.RequestID,
		}, nil, externalFollowUpAllowedStates(),
	)
	if err != nil {
		if !errors.Is(err, messagequeue.ErrSessionStateNotAdmissible) && s.logger != nil {
			s.logger.Warn("failed to queue workflow review renewal",
				zap.String("candidate_ref", candidate.CandidateRef), zap.Error(err))
		}
		return
	}
	if queued == nil {
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
	s.CheckQueueAdmissionReadiness(ctx, identity)
}
