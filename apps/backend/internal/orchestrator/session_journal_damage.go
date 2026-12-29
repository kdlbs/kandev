package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	journalSetAsideNoticeKind    = "session_restored_delivery_record_replaced"
	journalSetAsideNoticeContent = "Session restored. Some agent output may be missing."
	journalSetAsideOutcome       = "delivery_journal_damaged"
	journalSetAsideAction        = "resume_damaged_journal"
)

type deliverySubmissionLister interface {
	ListAgentDeliverySubmissions(context.Context, string) ([]*models.AgentDeliverySubmission, error)
}

// apply requires the successor to load the same native conversation. A refused
// launch can drop the resume token, so the committed generation names it.
func (r journalReplacement) apply(options *executor.ResumeOptions) {
	if r.recoveryID == "" {
		return
	}
	options.DeliveryJournalSetAsideID = r.recoveryID
	options.RequiredNativeConversationID = r.nativeID
	options.NoInitialPrompt = true
	options.SuppressInitialMessageBackfill = true
}

// journalDamage is the recorded damaged stream of a session and where it sits
// relative to the committed harness generation.
type journalDamage struct {
	session    *models.TaskSession
	stream     string
	generation int64
	current    int64
	nativeID   string
}

// journalReplacement identifies an explicit set-aside: the preserved copy and
// the native conversation that the successor generation must load.
type journalReplacement struct {
	recoveryID string
	nativeID   string
}

func (s *Service) loadJournalDamage(ctx context.Context, sessionID string) (*journalDamage, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil, err
	}
	stream, _ := session.Metadata[models.SessionMetaKeyDeliveryJournalDamage].(string)
	incarnationID, rawGeneration, found := strings.Cut(stream, ":g")
	if !found {
		return nil, nil
	}
	store, ok := s.repo.(sessionContinuityStore)
	if !ok {
		return nil, nil
	}
	current, err := store.GetCurrentHarnessSessionGeneration(ctx, sessionID, incarnationID)
	if errors.Is(err, models.ErrTaskSessionNotFound) || err == nil && current == nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load generation of damaged delivery record: %w", err)
	}
	damage := &journalDamage{session: session, stream: stream, current: current.Generation, nativeID: current.NativeSessionID}
	if _, err := fmt.Sscan(rawGeneration, &damage.generation); err != nil {
		return nil, fmt.Errorf("parse damaged delivery stream: %w", err)
	}
	return damage, nil
}

// recordJournalDamage marks the committed generation's journal as damaged so a
// recovery that is interrupted resumes with the same identity.
func (s *Service) recordJournalDamage(ctx context.Context, sessionID string) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return err
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	store, ok := s.repo.(sessionContinuityStore)
	if !ok {
		return nil
	}
	current, err := store.GetCurrentHarnessSessionGeneration(ctx, sessionID, incarnationID)
	if errors.Is(err, models.ErrTaskSessionNotFound) || err == nil && current == nil {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.holdQueuedWork(ctx, sessionID); err != nil {
		return err
	}
	return s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyDeliveryJournalDamage,
		fmt.Sprintf("%s:g%d", incarnationID, current.Generation))
}

// holdQueuedWork turns queue Auto-run off so that restoring the conversation
// does not send queued instructions before the user releases them.
func (s *Service) holdQueuedWork(ctx context.Context, sessionID string) error {
	if s.messageQueue == nil || s.messageQueue.GetStatus(ctx, sessionID).Count == 0 {
		return nil
	}
	if _, _, err := s.SetQueueAutoRun(ctx, sessionID, false); err != nil {
		return fmt.Errorf("hold queued work: %w", err)
	}
	s.publishQueueStatusEvent(ctx, sessionID)
	return nil
}

// launchReplacingDamagedJournal retries an explicit Resume once when the launch
// was refused because the delivery journal is damaged.
func (s *Service) launchReplacingDamagedJournal(
	ctx context.Context, request *LaunchSessionRequest, launchErr error,
) (*LaunchSessionResponse, error) {
	if request.journalReplacement.recoveryID != "" || !errors.Is(launchErr, agentruntime.ErrDeliveryJournalDamaged) {
		return nil, launchErr
	}
	if err := s.recordJournalDamage(ctx, request.SessionID); err != nil {
		return nil, errors.Join(launchErr, err)
	}
	replacement, err := s.damagedJournalReplacement(ctx, request.SessionID)
	if err != nil || replacement.recoveryID == "" {
		return nil, errors.Join(launchErr, err)
	}
	retry := *request
	retry.journalReplacement = replacement
	return s.LaunchSession(ctx, &retry)
}

// damagedJournalReplacement returns the set-aside for an explicit Resume, or a
// zero value when the current generation's journal is not known to be damaged.
// The identity is derived from the damaged stream, so a repeated Resume finds
// the same preserved copy.
func (s *Service) damagedJournalReplacement(ctx context.Context, sessionID string) (journalReplacement, error) {
	damage, err := s.loadJournalDamage(ctx, sessionID)
	if err != nil || damage == nil || damage.nativeID == "" {
		return journalReplacement{}, err
	}
	if damage.generation < damage.current {
		return journalReplacement{}, s.finishDamagedJournalRecovery(ctx, sessionID)
	}
	return journalReplacement{recoveryID: strings.ReplaceAll(damage.stream, ":", "-"), nativeID: damage.nativeID}, nil
}

// finishDamagedJournalRecovery settles the work of a replaced journal once its
// successor generation is committed. Every step is repeatable, and the damage
// record is cleared last.
func (s *Service) finishDamagedJournalRecovery(ctx context.Context, sessionID string) error {
	damage, err := s.loadJournalDamage(ctx, sessionID)
	if err != nil || damage == nil || damage.generation >= damage.current {
		if err != nil {
			s.logger.Warn("failed to inspect damaged delivery record", zap.String("session_id", sessionID), zap.Error(err))
		}
		return err
	}
	for _, step := range []func(context.Context, *journalDamage) error{
		s.settleReplacedJournalSubmissions,
		s.resolveReplacedJournalBlocks,
		s.settleReplacedJournalRecovery,
		s.publishJournalSetAsideNotice,
		s.clearJournalDamage,
	} {
		if err := step(ctx, damage); err != nil {
			s.logger.Warn("failed to finish delivery record recovery",
				zap.String("session_id", sessionID), zap.String("stream_id", damage.stream), zap.Error(err))
			return err
		}
	}
	return nil
}

// settleReplacedJournalSubmissions never resends: work whose outcome the old
// journal can no longer prove is left as interrupted and unknown.
func (s *Service) settleReplacedJournalSubmissions(ctx context.Context, damage *journalDamage) error {
	deliveries, ok := s.repo.(taskrepo.AgentDeliveryRepository)
	lister, listable := s.repo.(deliverySubmissionLister)
	if !ok || !listable {
		return nil
	}
	rows, err := lister.ListAgentDeliverySubmissions(ctx, damage.session.ID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.HarnessGeneration > damage.generation {
			continue
		}
		unsettled := unsettledDeliveryState(row.State)
		if unsettled {
			if _, err := deliveries.TransitionAgentDeliverySubmission(ctx, row.ID, row.State,
				models.DeliverySubmissionInterruptedUnknown, journalSetAsideOutcome, time.Now().UTC()); err != nil {
				return err
			}
		}
		if !unsettled && !interruptedWithoutLabel(row, damage) {
			continue
		}
		if err := s.markInterruptedMessage(ctx, damage.session.ID, strings.TrimPrefix(row.ID, "prompt:")); err != nil {
			return err
		}
	}
	return nil
}

// interruptedWithoutLabel reports whether a settled row can still need its
// message relabeled after an earlier attempt stopped part way.
func interruptedWithoutLabel(row *models.AgentDeliverySubmission, damage *journalDamage) bool {
	return row.State == models.DeliverySubmissionInterruptedUnknown &&
		(row.HarnessGeneration == damage.generation || row.Outcome == journalSetAsideOutcome)
}

// markInterruptedMessage replaces a pending-recovery label on the message that
// carried a submission.
func (s *Service) markInterruptedMessage(ctx context.Context, sessionID, messageID string) error {
	if s.messageCreator == nil {
		return nil
	}
	_, err := s.messageCreator.SetUserMessageDeliveryStatus(
		ctx, messageID, sessionID, models.MessageDeliveryStatusInterrupted)
	return err
}

func unsettledDeliveryState(state models.DeliverySubmissionState) bool {
	switch state {
	case models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, models.DeliverySubmissionDispatching:
		return true
	default:
		return false
	}
}

func (s *Service) resolveReplacedJournalBlocks(ctx context.Context, damage *journalDamage) error {
	lister, listable := s.repo.(taskrepo.SessionRecoveryBlockListRepository)
	store, resolvable := s.repo.(sessionRecoveryBlockStore)
	if !listable || !resolvable {
		return nil
	}
	incarnationID, _, _ := strings.Cut(damage.stream, ":g")
	for _, generation := range []int64{damage.generation, damage.current} {
		blocks, err := lister.ListOpenSessionRecoveryBlocks(ctx, damage.session.ID, incarnationID, generation)
		if err != nil {
			return err
		}
		for _, block := range blocks {
			if block.ConsumerReference != agentDeliveryConsumer {
				continue
			}
			if _, err := store.ResolveSessionRecoveryBlock(ctx, block.ID, journalSetAsideAction, time.Now().UTC()); err != nil {
				return err
			}
		}
	}
	return nil
}

// settleReplacedJournalRecovery closes the recovery record of the replaced
// generation, which would otherwise keep the composer blocked.
func (s *Service) settleReplacedJournalRecovery(ctx context.Context, damage *journalDamage) error {
	session, err := s.repo.GetTaskSession(ctx, damage.session.ID)
	if err != nil || session == nil {
		return err
	}
	recovery, ok := models.LoadAgentDeliveryRecovery(session.Metadata)
	if !ok || recovery.HarnessGeneration > damage.generation || recovery.Phase == models.AgentDeliveryRecoverySettled {
		return nil
	}
	recovery.Phase = models.AgentDeliveryRecoverySettled
	recovery.Revision++
	if err := s.repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyAgentDeliveryRecovery, recovery); err != nil {
		return err
	}
	s.publishAgentDeliveryRecoveryState(ctx, session.ID)
	return nil
}

func (s *Service) publishJournalSetAsideNotice(ctx context.Context, damage *journalDamage) error {
	if s.messageCreator == nil {
		return nil
	}
	messageID := sessionRecoveryNoticeMessageIDFromIdentity(damage.session.ID + "/" + damage.stream)
	metadata := map[string]interface{}{"kind": journalSetAsideNoticeKind, "source_session_id": damage.session.ID}
	if creator, ok := s.messageCreator.(lifecycleRecoveryNoticeMessageCreator); ok {
		return creator.CreateSessionLifecycleMessageIdempotent(ctx, messageID, damage.session.TaskID,
			journalSetAsideNoticeContent, damage.session.ID, string(v1.MessageTypeStatus), metadata)
	}
	return s.messageCreator.CreateSessionMessageIdempotent(ctx, messageID, damage.session.TaskID,
		journalSetAsideNoticeContent, damage.session.ID, string(v1.MessageTypeStatus), "", metadata, false)
}

func (s *Service) clearJournalDamage(ctx context.Context, damage *journalDamage) error {
	store, ok := s.repo.(recoveryNoticePendingMarkerStore)
	if !ok {
		return nil
	}
	_, err := store.ClearSessionMetadataKeyIfStringValue(ctx, damage.session.ID,
		models.SessionMetaKeyDeliveryJournalDamage, damage.stream)
	return err
}
