package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/plancomments"
	"github.com/kandev/kandev/internal/task/previewfeedback"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/admission"
	"github.com/kandev/kandev/internal/task/repository/plancommenttx"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	messageCreateMaxRetries      = 5
	messageCreateRetryDelay      = 50 * time.Millisecond
	messageDeliveryStatusTimeout = 5 * time.Second // Bounds no-deadline handlers holding message admission.
	clarificationPendingStatus   = "pending"
)

var ErrMessageIDConflict = errors.New("client message id is already used")
var ErrNotGitPushErrorMessage = errors.New("message is not a Git push error")

var agentPlanMessageIDNamespace = uuid.MustParse("138966de-88bc-49c0-b65f-cbfbac17f729")

type messageMetadataFirstWriter interface {
	SetMessageMetadataStringIfEmptyWithConversationReceipt(
		context.Context,
		string,
		string,
		string,
		string,
	) (*models.Message, *models.ConversationMutationReceipt, bool, error)
}

type planCommentMessageWriter interface {
	CreateMessageWithPlanComments(
		context.Context,
		*models.Message,
		[]models.TaskPlanCommentRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
	) (*models.TaskPlanCommentSnapshot, error)
}

type taskFeedbackMessageWriter interface {
	CreateMessageWithTaskFeedback(
		context.Context,
		*models.Message,
		[]models.TaskPlanCommentRef,
		[]models.TaskPreviewFeedbackRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
	) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error)
}

type initialTaskBriefTaskFeedbackMessageWriter interface {
	CreateMessageWithTaskFeedbackWithInitialTaskBrief(
		context.Context,
		*models.Message,
		*admission.InitialTaskBriefCandidate,
		[]models.TaskPlanCommentRef,
		[]models.TaskPreviewFeedbackRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
	) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error)
}

type messageFeedbackSnapshots struct {
	plan    *models.TaskPlanCommentSnapshot
	preview *models.TaskPreviewFeedbackSnapshot
	receipt *models.ConversationMutationReceipt
}

type queuedPlanCommentMessageWriter interface {
	CreateMessageWithPlanCommentsAndQueue(
		context.Context,
		*models.Message,
		*messagequeue.QueuedMessage,
		[]models.TaskPlanCommentRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
		int,
	) (*models.TaskPlanCommentSnapshot, error)
}

type queuedTaskFeedbackMessageWriter interface {
	CreateMessageWithTaskFeedbackAndQueue(
		context.Context,
		*models.Message,
		*messagequeue.QueuedMessage,
		[]models.TaskPlanCommentRef,
		[]models.TaskPreviewFeedbackRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
		int,
	) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error)
}

type initialTaskBriefQueuedTaskFeedbackMessageWriter interface {
	CreateMessageWithTaskFeedbackAndQueueWithInitialTaskBrief(
		context.Context,
		*models.Message,
		*messagequeue.QueuedMessage,
		*admission.InitialTaskBriefCandidate,
		[]models.TaskPlanCommentRef,
		[]models.TaskPreviewFeedbackRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
		int,
	) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error)
}

type initialTaskBriefMessageWriter interface {
	CreateMessageWithInitialTaskBrief(context.Context, *models.Message, *admission.InitialTaskBriefCandidate) error
}

type initialTaskBriefPlanCommentMessageWriter interface {
	CreateMessageWithPlanCommentsWithInitialTaskBrief(
		context.Context,
		*models.Message,
		*admission.InitialTaskBriefCandidate,
		[]models.TaskPlanCommentRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
	) (*models.TaskPlanCommentSnapshot, error)
}

type initialTaskBriefQueuedPlanCommentMessageWriter interface {
	CreateMessageWithPlanCommentsAndQueueWithInitialTaskBrief(
		context.Context,
		*models.Message,
		*messagequeue.QueuedMessage,
		*admission.InitialTaskBriefCandidate,
		[]models.TaskPlanCommentRef,
		bool,
		models.TaskSessionState,
		*messagequeue.QueueAttachmentClaim,
		int,
	) (*models.TaskPlanCommentSnapshot, error)
}

type conversationMessageReceiptWriter interface {
	CreateMessageWithConversationReceipt(context.Context, *models.Message) (*models.ConversationMutationReceipt, error)
	UpdateMessageWithConversationReceipt(context.Context, *models.Message) (*models.ConversationMutationReceipt, error)
	DeleteMessageWithConversationReceipt(context.Context, string) (*models.ConversationMutationReceipt, error)
}

type agentPlanMessageWriter interface {
	UpsertAgentPlanMessageWithConversationReceipt(
		context.Context,
		*models.Message,
	) (*models.Message, *models.ConversationMutationReceipt, bool, error)
}

type planCommentAdmissionLocker interface {
	AcquirePlanCommentAdmission(context.Context, string) (context.Context, func(), error)
}

type messageAdmissionLocker interface {
	AcquireMessageAdmission(context.Context, string) (context.Context, func(), error)
}

type planCommentAndMessageAdmissionLocker interface {
	AcquirePlanCommentAndMessageAdmission(context.Context, string, string) (context.Context, func(), error)
}

// AcquirePlanCommentMessageAdmission serializes an exact comment preflight
// through final message acceptance. The repository implementation extends the
// process-local guard across PostgreSQL processes.
func (s *Service) AcquirePlanCommentMessageAdmission(
	ctx context.Context,
	taskID string,
) (context.Context, func(), error) {
	if locker, ok := s.messages.(planCommentAdmissionLocker); ok {
		return locker.AcquirePlanCommentAdmission(ctx, taskID)
	}
	release, err := plancommenttx.AcquireLocalAdmission(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	return plancommenttx.WithLocalAdmission(ctx, taskID), release, nil
}

// AcquireMessageAdmission serializes caller-owned message replay identity from
// the handler preflight through final persistence, including across PostgreSQL
// backend processes.
func (s *Service) AcquireMessageAdmission(
	ctx context.Context,
	messageID string,
) (context.Context, func(), error) {
	key := "message:" + messageID
	if locker, ok := s.messages.(messageAdmissionLocker); ok {
		return locker.AcquireMessageAdmission(ctx, messageID)
	}
	release, err := plancommenttx.AcquireLocalAdmission(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	return plancommenttx.WithLocalAdmission(ctx, key), release, nil
}

// AcquirePlanCommentAndMessageAdmission holds task-comment and caller-message
// authority in one repository lease. PostgreSQL implementations use one
// dedicated connection for both advisory locks so the write transaction still
// has a connection available in a two-connection pool.
func (s *Service) AcquirePlanCommentAndMessageAdmission(
	ctx context.Context,
	taskID, messageID string,
) (context.Context, func(), error) {
	if locker, ok := s.messages.(planCommentAndMessageAdmissionLocker); ok {
		return locker.AcquirePlanCommentAndMessageAdmission(ctx, taskID, messageID)
	}
	planCtx, planRelease, err := s.AcquirePlanCommentMessageAdmission(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	messageCtx, messageRelease, err := s.AcquireMessageAdmission(planCtx, messageID)
	if err != nil {
		planRelease()
		return nil, nil, err
	}
	return messageCtx, func() {
		messageRelease()
		planRelease()
	}, nil
}

func (s *Service) acquireMessageCreateAdmission(
	ctx context.Context,
	messageID string,
	req *CreateMessageRequest,
) (context.Context, func(), error) {
	if req != nil && (len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0) {
		return s.AcquirePlanCommentAndMessageAdmission(ctx, req.TaskID, messageID)
	}
	return s.AcquireMessageAdmission(ctx, messageID)
}

// CreateMessage creates a new message on an agent session
func (s *Service) CreateMessage(ctx context.Context, req *CreateMessageRequest) (*models.Message, error) {
	if err := preparePlanCommentMessageRequest(req); err != nil {
		return nil, err
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return nil, err
	}
	messageID := uuid.New().String()
	session, err := s.getSessionWithRetry(
		ctx,
		req.TaskSessionID,
		messageID,
		messageCreateMaxRetries,
		messageCreateRetryDelay,
	)
	if err != nil {
		return nil, err
	}

	authorType := models.MessageAuthorUser
	if req.AuthorType == "agent" {
		authorType = models.MessageAuthorAgent
	}

	messageType := models.MessageType(req.Type)
	if messageType == "" {
		messageType = models.MessageTypeMessage
	}

	taskID := req.TaskID
	if taskID == "" && session != nil {
		taskID = session.TaskID
	}

	// Ensure we have a turn ID - get active turn or start a new one
	turnID := req.TurnID
	if turnID == "" {
		var turn *models.Turn
		if req.CompletedTurn {
			turn, err = s.createCompletedTurn(ctx, session)
		} else {
			turn, err = s.getOrStartTurnWithRetry(
				ctx,
				req.TaskSessionID,
				messageID,
				models.TurnDeliveryOrigin{StreamID: req.TurnOriginStreamID, Sequence: req.TurnOriginSequence},
				messageCreateMaxRetries,
				messageCreateRetryDelay,
			)
		}
		if err != nil {
			s.logger.Warn("failed to get or start turn for message",
				zap.String("session_id", req.TaskSessionID),
				zap.Error(err))
			return nil, fmt.Errorf("failed to get or start turn: %w", err)
		} else if turn != nil {
			turnID = turn.ID
		}
	}

	message := &models.Message{
		ID:            messageID,
		TaskSessionID: req.TaskSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		AuthorType:    authorType,
		AuthorID:      s.resolveAuthorID(ctx, authorType, req.AuthorID),
		Content:       req.Content,
		Type:          messageType,
		Metadata:      req.Metadata,
		RequestsInput: req.RequestsInput,
		// CreatedAt is left zero here: user messages must use the repository's
		// atomic per-session create boundary, which treats a zero timestamp as
		// a LIVE create. Agent rows receive their stream row time below.
	}
	applyDeliveryEventTime(ctx, message)

	snapshots, err := s.persistMessage(ctx, message, req)
	if err != nil {
		s.rollbackRejectedLifecycleTurn(ctx, message, req)
		s.logger.Error("failed to create message", zap.Error(err))
		return nil, err
	}

	// Publish message.added event
	_ = s.publishMessageEvent(ctx, events.MessageAdded, message, snapshots.receipt)
	s.publishMessageFeedbackSnapshots(ctx, snapshots)

	s.logger.Info("message created",
		zap.String("message_id", message.ID),
		zap.String("session_id", message.TaskSessionID),
		zap.String("author_type", string(message.AuthorType)))

	return message, nil
}

// CreateMessageIdempotent persists a caller-owned message ID and returns the
// existing row when the request is replayed. A client can lose the response
// after the database commit, so retrying must not create a second user turn.
// The handler performs the fast preflight before session-state side effects;
// this method also closes the concurrent two-request race at the repository
// primary-key boundary. Replay reads go through GetMessageWithPromptIndex so
// the returned row carries its stable prompt ordinal.
func (s *Service) CreateMessageIdempotent(ctx context.Context, id string, req *CreateMessageRequest) (*models.Message, error) {
	if id == "" {
		return nil, errors.New("message id is required for idempotent creation")
	}
	if err := preparePlanCommentMessageRequest(req); err != nil {
		return nil, err
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return nil, err
	}
	admissionCtx, releaseAdmission, err := s.acquireMessageCreateAdmission(ctx, id, req)
	if err != nil {
		return nil, err
	}
	defer releaseAdmission()
	ctx = admissionCtx

	existing, err := s.messages.GetMessageWithPromptIndex(ctx, id)
	if err == nil && existing != nil {
		if err := s.validateMessageReplay(ctx, existing, req); err != nil {
			return nil, err
		}
		return existing, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("check existing message: %w", err)
	}

	message, err := s.CreateMessageWithID(ctx, id, req)
	if err == nil {
		return message, nil
	}

	// Another request may have won the insert while this request was building
	// its turn. Read the committed row and treat that duplicate as success.
	existing, lookupErr := s.messages.GetMessageWithPromptIndex(ctx, id)
	if lookupErr == nil && existing != nil {
		if replayErr := s.validateMessageReplay(ctx, existing, req); replayErr != nil {
			return nil, replayErr
		}
		return existing, nil
	}
	return nil, err
}

// CreateCompletedUserMessageIdempotent persists a caller-owned user message in
// an already-completed lifecycle-only turn. It never starts or adopts an active
// conversation turn, so history-only records cannot alter turn timing.
func (s *Service) CreateCompletedUserMessageIdempotent(
	ctx context.Context,
	messageID string,
	req *CreateMessageRequest,
) (*models.Message, error) {
	if messageID == "" {
		return nil, errors.New("message id is required for idempotent creation")
	}
	if err := preparePlanCommentMessageRequest(req); err != nil {
		return nil, err
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return nil, err
	}
	admissionCtx, releaseAdmission, err := s.acquireMessageCreateAdmission(ctx, messageID, req)
	if err != nil {
		return nil, err
	}
	defer releaseAdmission()
	ctx = admissionCtx

	existing, found, err := s.existingCompletedUserMessage(ctx, messageID, req)
	if err != nil {
		return nil, err
	}
	if found {
		return existing, nil
	}
	session, err := s.getSessionWithRetry(
		ctx, req.TaskSessionID, messageID, messageCreateMaxRetries, messageCreateRetryDelay,
	)
	if err != nil {
		return nil, err
	}
	turn, err := s.createCompletedTurn(ctx, session)
	if err != nil {
		return nil, err
	}
	req.TurnID = turn.ID
	req.CompletedTurn = true
	message, err := s.CreateMessageWithID(ctx, messageID, req)
	if err == nil {
		return message, nil
	}
	// A concurrent writer can still win between the admitted lookup and this
	// insert. Treat a matching committed row as success.
	existing, found, lookupErr := s.existingCompletedUserMessage(ctx, messageID, req)
	if lookupErr == nil && found {
		return existing, nil
	}
	return nil, s.rollbackCompletedUserMessageTurn(ctx, session, turn, err)
}

func (s *Service) existingCompletedUserMessage(
	ctx context.Context,
	messageID string,
	req *CreateMessageRequest,
) (*models.Message, bool, error) {
	existing, err := s.messages.GetMessageWithPromptIndex(ctx, messageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && existing == nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("check existing completed user message: %w", err)
	}
	if err := s.validateMessageReplay(ctx, existing, req); err != nil {
		return nil, false, err
	}
	return existing, true, nil
}

func (s *Service) rollbackCompletedUserMessageTurn(
	ctx context.Context,
	session *models.TaskSession,
	turn *models.Turn,
	cause error,
) error {
	if _, rollbackErr := s.RollbackReservedTurn(ctx, session.ID, turn.ID); rollbackErr != nil {
		return errors.Join(cause, rollbackErr)
	}
	return cause
}

type planCommentMessageValidator interface {
	ValidateMessagePlanComments(
		context.Context,
		string,
		string,
		string,
		[]models.TaskPlanCommentRef,
		bool,
		models.TaskSessionState,
	) error
}

type taskFeedbackMessageValidator interface {
	ValidateMessageTaskFeedback(
		context.Context,
		string,
		string,
		string,
		[]models.TaskPlanCommentRef,
		[]models.TaskPreviewFeedbackRef,
		bool,
		models.TaskSessionState,
	) error
}

// ValidateTaskFeedbackMessage rejects stale preview references before stateful
// workflow hooks. Persistence repeats this under the final transaction.
func (s *Service) ValidateTaskFeedbackMessage(
	ctx context.Context,
	taskID, sessionID, content string,
	planRefs []models.TaskPlanCommentRef,
	previewRefs []models.TaskPreviewFeedbackRef,
	requirePrimary bool,
	expectedState models.TaskSessionState,
) error {
	if len(previewRefs) == 0 {
		return s.ValidatePlanCommentMessage(
			ctx, taskID, sessionID, content, planRefs, requirePrimary, expectedState,
		)
	}
	validator, ok := s.messages.(taskFeedbackMessageValidator)
	if !ok {
		return errors.New("task feedback message validation is unavailable")
	}
	if len(planRefs) > 0 {
		content = plancomments.WithPlaceholder(content)
	}
	return validator.ValidateMessageTaskFeedback(
		ctx, taskID, sessionID, content, planRefs, previewRefs, requirePrimary, expectedState,
	)
}

// ValidatePlanCommentMessage rejects stale references before callers execute
// stateful turn-start hooks. Persistence repeats the same validation under its
// atomic message/comment boundary to close races.
func (s *Service) ValidatePlanCommentMessage(
	ctx context.Context,
	taskID, sessionID, content string,
	refs []models.TaskPlanCommentRef,
	requirePrimary bool,
	expectedState models.TaskSessionState,
) error {
	if len(refs) == 0 {
		return nil
	}
	validator, ok := s.messages.(planCommentMessageValidator)
	if !ok {
		return errors.New("plan comment message validation is unavailable")
	}
	return validator.ValidateMessagePlanComments(
		ctx, taskID, sessionID, plancomments.WithPlaceholder(content), refs, requirePrimary, expectedState,
	)
}

// CreateQueuedMessageIdempotent commits a comment-bearing user message and
// its deferred queue delivery in the same repository transaction. Exact
// caller-ID replays return the original message without adding another queue
// entry or consuming another comment snapshot. created is false for a replay.
func (s *Service) CreateQueuedMessageIdempotent(
	ctx context.Context,
	id string,
	req *CreateMessageRequest,
	queued *messagequeue.QueuedMessage,
	maxPerSession int,
) (message *models.Message, created bool, err error) {
	if err := validateQueuedPlanCommentMessage(id, req, queued); err != nil {
		return nil, false, err
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return nil, false, err
	}
	admissionCtx, releaseAdmission, err := s.acquireMessageCreateAdmission(ctx, id, req)
	if err != nil {
		return nil, false, err
	}
	defer releaseAdmission()
	ctx = admissionCtx
	existing, found, err := s.findPlanCommentMessageReplay(ctx, id, req)
	if err != nil || found {
		return existing, false, err
	}

	session, err := s.getSessionWithRetry(ctx, req.TaskSessionID, id, messageCreateMaxRetries, messageCreateRetryDelay)
	if err != nil {
		return nil, false, err
	}
	message, err = s.buildMessage(ctx, id, req, session)
	if err != nil {
		return nil, false, err
	}
	queued.ID = id
	queued.SessionID = message.TaskSessionID
	queued.TaskID = message.TaskID
	queued.Content = message.Content
	queued.QueuedBy = messagequeue.QueuedByUser

	var snapshots messageFeedbackSnapshots
	if req.InitialTaskBrief != nil {
		if len(req.PreviewFeedbackRefs) > 0 {
			writer, ok := s.messages.(initialTaskBriefQueuedTaskFeedbackMessageWriter)
			if !ok {
				return nil, false, errors.New("queued preview feedback initial task brief admission is unavailable")
			}
			snapshots.plan, snapshots.preview, err = writer.CreateMessageWithTaskFeedbackAndQueueWithInitialTaskBrief(
				ctx, message, queued, req.InitialTaskBrief, req.PlanCommentRefs, req.PreviewFeedbackRefs,
				req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim, maxPerSession,
			)
		} else {
			initialWriter, initialOK := s.messages.(initialTaskBriefQueuedPlanCommentMessageWriter)
			if !initialOK {
				return nil, false, errors.New("queued initial task brief admission is unavailable")
			}
			snapshots.plan, err = initialWriter.CreateMessageWithPlanCommentsAndQueueWithInitialTaskBrief(
				ctx, message, queued, req.InitialTaskBrief, req.PlanCommentRefs,
				req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim, maxPerSession,
			)
		}
	} else if len(req.PreviewFeedbackRefs) > 0 {
		writer, ok := s.messages.(queuedTaskFeedbackMessageWriter)
		if !ok {
			return nil, false, errors.New("queued task feedback message admission is unavailable")
		}
		snapshots.plan, snapshots.preview, err = writer.CreateMessageWithTaskFeedbackAndQueue(
			ctx, message, queued, req.PlanCommentRefs, req.PreviewFeedbackRefs,
			req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim, maxPerSession,
		)
	} else {
		writer, ok := s.messages.(queuedPlanCommentMessageWriter)
		if !ok {
			return nil, false, errors.New("queued plan comment message admission is unavailable")
		}
		snapshots.plan, err = writer.CreateMessageWithPlanCommentsAndQueue(
			ctx, message, queued, req.PlanCommentRefs, req.RequirePrimarySession,
			req.ExpectedSessionState, req.AttachmentClaim, maxPerSession,
		)
	}
	if err != nil {
		existing, found, lookupErr := s.findPlanCommentMessageReplay(ctx, id, req)
		if lookupErr == nil && found {
			return existing, false, nil
		}
		return nil, false, err
	}

	_ = s.publishMessageEvent(ctx, events.MessageAdded, message)
	s.publishMessageFeedbackSnapshots(ctx, &snapshots)
	s.logger.Info("queued message created with ID",
		zap.String("message_id", message.ID),
		zap.String("session_id", message.TaskSessionID),
		zap.String("author_type", string(message.AuthorType)))
	return message, true, nil
}

func validateQueuedPlanCommentMessage(
	id string,
	req *CreateMessageRequest,
	queued *messagequeue.QueuedMessage,
) error {
	if id == "" {
		return errors.New("message id is required for idempotent creation")
	}
	if req == nil || len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 {
		return errors.New("task feedback refs are required for queued message creation")
	}
	if queued == nil {
		return errors.New("queued message is required")
	}
	return preparePlanCommentMessageRequest(req)
}

func (s *Service) findPlanCommentMessageReplay(
	ctx context.Context,
	id string,
	req *CreateMessageRequest,
) (*models.Message, bool, error) {
	existing, err := s.messages.GetMessageWithPromptIndex(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && existing == nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("check existing queued message: %w", err)
	}
	if err := s.validateMessageReplay(ctx, existing, req); err != nil {
		return nil, false, err
	}
	return existing, true, nil
}

func (s *Service) validateMessageReplay(
	ctx context.Context,
	existing *models.Message,
	req *CreateMessageRequest,
) error {
	if existing == nil || req == nil {
		return ErrMessageIDConflict
	}
	if err := s.AuthorizeSessionScope(ctx, existing.TaskSessionID, authz.ScopeSessionPrompt); err != nil {
		return err
	}
	if existing.TaskSessionID != req.TaskSessionID ||
		(req.TaskID != "" && existing.TaskID != req.TaskID) ||
		!matchesPlanCommentMessageReplay(existing, req) {
		return ErrMessageIDConflict
	}
	return nil
}

// CreateMessageWithID creates a new message with a pre-generated ID.
// This is used for streaming messages where the ID is generated by the caller.
// It includes retry logic to handle transient database errors and ensure
// message chunks are not lost during streaming.
func (s *Service) CreateMessageWithID(ctx context.Context, id string, req *CreateMessageRequest) (*models.Message, error) {
	if err := preparePlanCommentMessageRequest(req); err != nil {
		return nil, err
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return nil, err
	}
	session, err := s.getSessionWithRetry(ctx, req.TaskSessionID, id, messageCreateMaxRetries, messageCreateRetryDelay)
	if err != nil {
		return nil, err
	}

	message, err := s.buildMessage(ctx, id, req, session)
	if err != nil {
		return nil, err
	}

	snapshots, err := s.createMessageWithRequestRetry(
		ctx, message, req, messageCreateMaxRetries, messageCreateRetryDelay,
	)
	if err != nil {
		s.rollbackRejectedLifecycleTurn(ctx, message, req)
		return nil, err
	}

	// Publish message.added event
	_ = s.publishMessageEvent(ctx, events.MessageAdded, message, snapshots.receipt)
	s.publishMessageFeedbackSnapshots(ctx, snapshots)

	s.logger.Info("message created with ID",
		zap.String("message_id", message.ID),
		zap.String("session_id", message.TaskSessionID),
		zap.String("author_type", string(message.AuthorType)))

	return message, nil
}

// authorizeMessageCreate enforces session.prompt for an ordinary task, and
// workspace.manage instead for a coordinator conversation task
// (docs/specs/coordinator/system-design/copilot.md#attended-only,
// AC-COORDINATOR-COPILOT-002.3): a reader may see the conversation but only a
// manager may message the coordinator and start a turn.
func (s *Service) authorizeMessageCreate(ctx context.Context, req *CreateMessageRequest) error {
	if req == nil {
		return nil
	}
	if report, _ := ctx.Value(collaborationReportContextKey{}).(bool); report {
		return s.authorizeTaskScopeAction(ctx, req.TaskID, authz.ScopeTaskWrite, models.CollaborationReport)
	}
	if s.collaborationApplies(ctx) {
		if req.TaskID != "" {
			return s.AuthorizeTaskSessionPromptAccess(ctx, req.TaskID, req.TaskSessionID)
		}
		return s.AuthorizeSessionPromptAccess(ctx, req.TaskSessionID)
	}
	if req.AuthorType == createdByAgent {
		return nil
	}
	if req.TaskID != "" {
		scope, err := s.coordinatorPromptScope(ctx, req.TaskID)
		if err != nil {
			return err
		}
		return s.authorizeTaskSessionScope(ctx, req.TaskID, req.TaskSessionID, scope)
	}
	return s.AuthorizeSessionScope(ctx, req.TaskSessionID, authz.ScopeSessionPrompt)
}

// getSessionWithRetry fetches a session, retrying on transient errors caused by out-of-order events.
func (s *Service) getSessionWithRetry(ctx context.Context, sessionID, messageID string, maxRetries int, retryDelay time.Duration) (*models.TaskSession, error) {
	var session *models.TaskSession
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		session, err = s.sessions.GetTaskSession(ctx, sessionID)
		if err == nil {
			return session, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt < maxRetries-1 {
			s.logger.Debug("session not found for message create, retrying",
				zap.String("session_id", sessionID),
				zap.String("message_id", messageID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries))
			time.Sleep(retryDelay)
		}
	}
	s.logger.Warn("session not found for message create after retries",
		zap.String("session_id", sessionID),
		zap.String("message_id", messageID),
		zap.Int("retries", maxRetries),
		zap.Error(err))
	return nil, err
}

// getOrStartTurnWithRetry fetches or starts a turn, retrying short-lived FK/session visibility races.
func (s *Service) getOrStartTurnWithRetry(
	ctx context.Context,
	sessionID, messageID string,
	origin models.TurnDeliveryOrigin,
	maxRetries int,
	retryDelay time.Duration,
) (*models.Turn, error) {
	var turn *models.Turn
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		turn, err = s.getOrStartTurn(ctx, sessionID, origin)
		if err == nil {
			return turn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt < maxRetries-1 {
			s.logger.Debug("failed to get or start turn for message, retrying",
				zap.String("session_id", sessionID),
				zap.String("message_id", messageID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries),
				zap.Error(err))
			time.Sleep(retryDelay)
		}
	}
	return nil, err
}

// buildMessage constructs a Message model from a CreateMessageRequest and resolved session.
func (s *Service) buildMessage(ctx context.Context, id string, req *CreateMessageRequest, session *models.TaskSession) (*models.Message, error) {
	authorType := models.MessageAuthorUser
	if req.AuthorType == "agent" {
		authorType = models.MessageAuthorAgent
	}

	messageType := models.MessageType(req.Type)
	if messageType == "" {
		messageType = models.MessageTypeMessage
	}

	taskID := req.TaskID
	if taskID == "" && session != nil {
		taskID = session.TaskID
	}

	turnID := req.TurnID
	var err error
	if turnID == "" {
		var turn *models.Turn
		if req.CompletedTurn {
			turn, err = s.createCompletedTurn(ctx, session)
		} else {
			turn, err = s.getOrStartTurnWithRetry(
				ctx,
				req.TaskSessionID,
				id,
				models.TurnDeliveryOrigin{StreamID: req.TurnOriginStreamID, Sequence: req.TurnOriginSequence},
				messageCreateMaxRetries,
				messageCreateRetryDelay,
			)
		}
		if err != nil {
			s.logger.Warn("failed to get or start turn for streaming message",
				zap.String("session_id", req.TaskSessionID),
				zap.Error(err))
			return nil, fmt.Errorf("failed to get or start turn: %w", err)
		} else if turn != nil {
			turnID = turn.ID
		}
	}

	message := &models.Message{
		ID:            id,
		TaskSessionID: req.TaskSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		AuthorType:    authorType,
		AuthorID:      s.resolveAuthorID(ctx, authorType, req.AuthorID),
		Content:       req.Content,
		Type:          messageType,
		Metadata:      req.Metadata,
		RequestsInput: req.RequestsInput,
		// CreatedAt is left zero here: user messages must use the repository's
		// atomic per-session create boundary. Agent rows receive their stream
		// row time below.
	}
	applyDeliveryEventTime(ctx, message)
	return message, nil
}

func applyDeliveryEventTime(ctx context.Context, message *models.Message) {
	if message == nil || message.AuthorType != models.MessageAuthorAgent {
		return
	}
	eventTime := models.NextDeliveryRowTimeFromContext(ctx)
	if eventTime.IsZero() {
		return
	}
	now := time.Now().UTC()
	if eventTime.After(now) {
		eventTime = now
	} else {
		eventTime = eventTime.UTC()
	}
	message.CreatedAt = eventTime
	message.UpdatedAt = now
}

// createMessageWithRetry persists a message with retry logic for transient DB errors.
func (s *Service) createMessageWithRequestRetry(
	ctx context.Context,
	message *models.Message,
	req *CreateMessageRequest,
	maxRetries int,
	retryDelay time.Duration,
) (*messageFeedbackSnapshots, error) {
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		var snapshots *messageFeedbackSnapshots
		snapshots, err = s.persistMessage(ctx, message, req)
		if err == nil {
			return snapshots, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, repoerrors.ErrInitialTaskBriefStale) {
			return nil, err
		}
		if attempt < maxRetries-1 {
			s.logger.Debug("failed to create message, retrying",
				zap.String("message_id", message.ID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries),
				zap.Error(err))
			time.Sleep(retryDelay)
		}
	}
	s.logger.Error("failed to create message with ID after retries",
		zap.String("id", message.ID),
		zap.Int("retries", maxRetries),
		zap.Error(err))
	return nil, err
}

func (s *Service) persistMessage(
	ctx context.Context,
	message *models.Message,
	req *CreateMessageRequest,
) (*messageFeedbackSnapshots, error) {
	if len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 {
		if req.InitialTaskBrief != nil {
			writer, ok := s.messages.(initialTaskBriefMessageWriter)
			if !ok {
				return nil, errors.New("initial task brief admission is unavailable")
			}
			return &messageFeedbackSnapshots{}, writer.CreateMessageWithInitialTaskBrief(ctx, message, req.InitialTaskBrief)
		}
		if writer, ok := s.messages.(conversationMessageReceiptWriter); ok {
			receipt, err := writer.CreateMessageWithConversationReceipt(ctx, message)
			return &messageFeedbackSnapshots{receipt: receipt}, err
		}
		return &messageFeedbackSnapshots{}, s.messages.CreateMessage(ctx, message)
	}
	if len(req.PreviewFeedbackRefs) > 0 {
		if req.InitialTaskBrief != nil {
			writer, ok := s.messages.(initialTaskBriefTaskFeedbackMessageWriter)
			if !ok {
				return nil, errors.New("preview feedback initial task brief admission is unavailable")
			}
			planSnapshot, previewSnapshot, err := writer.CreateMessageWithTaskFeedbackWithInitialTaskBrief(
				ctx, message, req.InitialTaskBrief, req.PlanCommentRefs, req.PreviewFeedbackRefs,
				req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim,
			)
			return &messageFeedbackSnapshots{plan: planSnapshot, preview: previewSnapshot}, err
		}
		writer, ok := s.messages.(taskFeedbackMessageWriter)
		if !ok {
			return nil, errors.New("task feedback message admission is unavailable")
		}
		planSnapshot, previewSnapshot, err := writer.CreateMessageWithTaskFeedback(
			ctx, message, req.PlanCommentRefs, req.PreviewFeedbackRefs,
			req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim,
		)
		return &messageFeedbackSnapshots{plan: planSnapshot, preview: previewSnapshot}, err
	}
	if req.InitialTaskBrief != nil {
		writer, ok := s.messages.(initialTaskBriefPlanCommentMessageWriter)
		if !ok {
			return nil, errors.New("plan comment initial task brief admission is unavailable")
		}
		snapshot, err := writer.CreateMessageWithPlanCommentsWithInitialTaskBrief(
			ctx, message, req.InitialTaskBrief, req.PlanCommentRefs, req.RequirePrimarySession,
			req.ExpectedSessionState, req.AttachmentClaim,
		)
		return &messageFeedbackSnapshots{plan: snapshot}, err
	}
	writer, ok := s.messages.(planCommentMessageWriter)
	if !ok {
		return nil, errors.New("plan comment message admission is unavailable")
	}
	snapshot, err := writer.CreateMessageWithPlanComments(
		ctx, message, req.PlanCommentRefs, req.RequirePrimarySession, req.ExpectedSessionState, req.AttachmentClaim,
	)
	return &messageFeedbackSnapshots{plan: snapshot}, err
}

type planCommentMessageReplayIdentity struct {
	TaskSessionID  string                          `json:"session_id"`
	TaskID         string                          `json:"task_id"`
	TurnID         string                          `json:"turn_id"`
	Content        string                          `json:"content"`
	AuthorID       string                          `json:"author_id"`
	MessageType    string                          `json:"message_type"`
	Metadata       map[string]interface{}          `json:"metadata"`
	Refs           []models.TaskPlanCommentRef     `json:"refs"`
	PreviewRefs    []models.TaskPreviewFeedbackRef `json:"preview_refs"`
	RequirePrimary bool                            `json:"require_primary"`
}

func preparePlanCommentMessageRequest(req *CreateMessageRequest) error {
	if req == nil || len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 {
		return nil
	}
	metadata := make(map[string]interface{}, len(req.Metadata)+4)
	for key, value := range req.Metadata {
		if key != plancomments.MetadataRefs && key != plancomments.MetadataRequestFingerprint &&
			key != previewfeedback.MetadataRefs && key != previewfeedback.MetadataRequestFingerprint {
			metadata[key] = value
		}
	}
	identity := planCommentMessageReplayIdentity{
		TaskSessionID: req.TaskSessionID, TaskID: req.TaskID, TurnID: req.TurnID,
		Content: req.Content, AuthorID: req.AuthorID, MessageType: req.Type,
		Metadata: metadata, Refs: req.PlanCommentRefs, PreviewRefs: req.PreviewFeedbackRefs,
		RequirePrimary: req.RequirePrimarySession,
	}
	fingerprint, err := plancomments.Fingerprint(identity)
	if err != nil {
		return err
	}
	metadata[plancomments.MetadataRefs] = req.PlanCommentRefs
	metadata[plancomments.MetadataRequestFingerprint] = fingerprint
	metadata[previewfeedback.MetadataRefs] = req.PreviewFeedbackRefs
	metadata[previewfeedback.MetadataRequestFingerprint] = fingerprint
	req.Metadata = metadata
	return nil
}

func matchesPlanCommentMessageReplay(existing *models.Message, req *CreateMessageRequest) bool {
	if want, _ := req.Metadata[plancomments.MetadataClientMessageFingerprint].(string); want != "" {
		got, _ := existing.Metadata[plancomments.MetadataClientMessageFingerprint].(string)
		return got == want
	}
	if len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 {
		return true
	}
	want, _ := req.Metadata[plancomments.MetadataRequestFingerprint].(string)
	got, _ := existing.Metadata[plancomments.MetadataRequestFingerprint].(string)
	return want != "" && got == want
}

func (s *Service) publishMessageFeedbackSnapshots(
	ctx context.Context,
	snapshots *messageFeedbackSnapshots,
) {
	if snapshots == nil {
		return
	}
	s.publishMessagePlanCommentSnapshot(ctx, snapshots.plan)
	s.publishMessagePreviewFeedbackSnapshot(ctx, snapshots.preview)
}

func (s *Service) publishMessagePreviewFeedbackSnapshot(
	ctx context.Context,
	snapshot *models.TaskPreviewFeedbackSnapshot,
) {
	if snapshot == nil || s.eventBus == nil {
		return
	}
	if err := s.eventBus.Publish(ctx, events.TaskPreviewFeedbackChanged,
		bus.NewEvent(events.TaskPreviewFeedbackChanged, "task-service", snapshot)); err != nil {
		s.logger.Error("publish consumed preview feedback",
			zap.String("task_id", snapshot.TaskID),
			zap.Int64("revision", snapshot.Revision),
			zap.Int("item_count", len(snapshot.Items)),
			zap.Error(err),
		)
	}
}

func (s *Service) publishMessagePlanCommentSnapshot(
	ctx context.Context,
	snapshot *models.TaskPlanCommentSnapshot,
) {
	if snapshot == nil || s.eventBus == nil {
		return
	}
	if err := s.eventBus.Publish(ctx, events.TaskPlanCommentsChanged,
		bus.NewEvent(events.TaskPlanCommentsChanged, "task-service", snapshot)); err != nil {
		s.logger.Error("publish consumed plan comments",
			zap.String("task_id", snapshot.TaskID),
			zap.String("plan_id", snapshot.PlanID),
			zap.Int64("comments_revision", snapshot.Revision),
			zap.Int("comment_count", len(snapshot.Comments)),
			zap.Error(err),
		)
	}
}

// GetMessage retrieves a message by ID
func (s *Service) GetMessage(ctx context.Context, id string) (*models.Message, error) {
	message, err := s.messages.GetMessage(ctx, id)
	if err != nil {
		return nil, err
	}
	// Scope like ListMessages: the shell-output route reaches a message by ID,
	// so without this a caller holding someone else's (session_id, message_id)
	// pair could read their command output.
	if message.TaskSessionID != "" {
		if err := s.AuthorizeSessionAccess(ctx, message.TaskSessionID); err != nil {
			return nil, err
		}
	}
	return message, nil
}

// DismissGitPushErrorMessage records a shared acknowledgment on one eligible
// Git push failure. The message's stored session determines read access.
func (s *Service) DismissGitPushErrorMessage(ctx context.Context, messageID string) (string, error) {
	message, err := s.messages.GetMessage(ctx, messageID)
	if err != nil {
		return "", err
	}
	if message == nil {
		return "", repoerrors.ErrTaskNotFound
	}
	if message.TaskSessionID == "" {
		return "", repoerrors.ErrTaskNotFound
	}
	if err := s.AuthorizeSessionAccess(ctx, message.TaskSessionID); err != nil {
		return "", err
	}
	if message.Type != models.MessageTypeError || message.Metadata["git_operation_error"] != true || message.Metadata["operation"] != "push" {
		return "", ErrNotGitPushErrorMessage
	}
	if dismissedAt, ok := message.Metadata["git_operation_error_dismissed_at"].(string); ok && dismissedAt != "" {
		return dismissedAt, nil
	}

	writer, ok := s.messages.(messageMetadataFirstWriter)
	if !ok {
		return "", errors.New("atomic message metadata updates are unavailable")
	}
	candidate := time.Now().UTC().Format(time.RFC3339Nano)
	stored, receipt, changed, err := writer.SetMessageMetadataStringIfEmptyWithConversationReceipt(
		ctx,
		message.ID,
		message.TaskSessionID,
		"git_operation_error_dismissed_at",
		candidate,
	)
	if err != nil {
		return "", err
	}
	dismissedAt, ok := stored.Metadata["git_operation_error_dismissed_at"].(string)
	if !ok || dismissedAt == "" {
		return "", errors.New("dismissed message is missing its acknowledgment timestamp")
	}
	if changed {
		_ = s.publishMessageEvent(ctx, events.MessageUpdated, stored, receipt)
	}
	return dismissedAt, nil
}

// HasUserPromptHistory reports whether a session has accepted or reserved a
// user prompt. The prompt sequence survives message deletion and restart.
func (s *Service) HasUserPromptHistory(ctx context.Context, sessionID string) (bool, error) {
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return false, err
	}
	return s.messages.HasUserPromptHistory(ctx, sessionID)
}

// RehydrateMessagePayload resolves an externalized large tool-output
// payload (see PayloadDigest) back into message.Metadata for the explicit,
// single-message lazy-detail routes (e.g. httpGetShellOutput). Callers must
// have already authorized access to message (typically via GetMessage), so
// this performs no additional authorization itself. A no-op when the
// message has no external payload.
func (s *Service) RehydrateMessagePayload(ctx context.Context, message *models.Message) error {
	return s.messages.RehydrateMessagePayload(ctx, message)
}

// GetMessageWithPromptIndex retrieves a message by ID with its computed
// prompt ordinal, scoped like GetMessage. Used by the idempotent WS
// replay/response path so a retried prompt answers with its stable index.
func (s *Service) GetMessageWithPromptIndex(ctx context.Context, id string) (*models.Message, error) {
	message, err := s.messages.GetMessageWithPromptIndex(ctx, id)
	if err != nil {
		return nil, err
	}
	if message.TaskSessionID != "" {
		if err := s.AuthorizeSessionAccess(ctx, message.TaskSessionID); err != nil {
			return nil, err
		}
	}
	return message, nil
}

// ListMessages returns all messages for a session.
func (s *Service) ListMessages(ctx context.Context, sessionID string) ([]*models.Message, error) {
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	messages, err := s.messages.ListMessages(ctx, sessionID)
	if err == nil {
		err = s.projectRunningNotices(ctx, messages)
	}
	return messages, err
}

// ListMessagesPaginated returns messages for a session with pagination options.
func (s *Service) ListMessagesPaginated(ctx context.Context, req ListMessagesRequest) ([]*models.Message, bool, error) {
	if err := s.AuthorizeSessionAccess(ctx, req.TaskSessionID); err != nil {
		return nil, false, err
	}
	limit := req.Limit
	if limit <= 0 && (req.Before != "" || req.After != "" || req.Around != "" ||
		req.AuthorType != "" || len(req.AuthorTypes) > 0 || req.TaskID != "") {
		limit = DefaultMessagesPageSize
	}
	if limit > MaxMessagesPageSize {
		limit = MaxMessagesPageSize
	}
	messages, hasMore, err := s.messages.ListMessagesPaginated(ctx, req.TaskSessionID, models.ListMessagesOptions{
		Limit:       limit,
		Before:      req.Before,
		After:       req.After,
		Sort:        req.Sort,
		AuthorType:  req.AuthorType,
		AuthorTypes: req.AuthorTypes,
		TaskID:      req.TaskID,
		Around:      req.Around,
	})
	if err == nil {
		err = s.projectRunningNotices(ctx, messages)
	}
	return messages, hasMore, err
}

// ListMessagesWithTurnWindow returns a bounded message page and, when the
// repository supports snapshot reads, only the turn rows needed by that page.
// Older repository implementations retain the message-only response so the
// client can use its scoped legacy turn-history fallback.
func (s *Service) ListMessagesWithTurnWindow(
	ctx context.Context,
	req ListMessagesRequest,
) (models.MessageTurnWindow, error) {
	if err := s.AuthorizeSessionAccess(ctx, req.TaskSessionID); err != nil {
		return models.MessageTurnWindow{}, err
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultMessagesPageSize
	}
	if limit > MaxMessagesPageSize {
		limit = MaxMessagesPageSize
	}
	opts := models.ListMessagesOptions{
		Limit:       limit,
		Before:      req.Before,
		After:       req.After,
		Sort:        req.Sort,
		AuthorType:  req.AuthorType,
		AuthorTypes: req.AuthorTypes,
		TaskID:      req.TaskID,
		Around:      req.Around,
	}
	if reader, ok := s.messages.(repository.MessageTurnWindowReader); ok {
		window, err := reader.ReadMessageTurnWindow(ctx, req.TaskSessionID, opts)
		if err != nil {
			return models.MessageTurnWindow{}, err
		}
		if err := s.projectRunningNotices(ctx, window.Messages); err != nil {
			return models.MessageTurnWindow{}, err
		}
		return window, nil
	}

	messages, hasMore, err := s.messages.ListMessagesPaginated(ctx, req.TaskSessionID, opts)
	if err != nil {
		return models.MessageTurnWindow{}, err
	}
	if err := s.projectRunningNotices(ctx, messages); err != nil {
		return models.MessageTurnWindow{}, err
	}
	return models.MessageTurnWindow{Messages: messages, HasMore: hasMore}, nil
}

// ListMessagesForPlugin returns messages matching the plugin Host data API
// filter (ADR 0047), backing internal/plugins' capability-gated
// Messages().List reader. Reads go through the service layer, never a
// repository directly, per ADR 0043.
func (s *Service) ListMessagesForPlugin(ctx context.Context, filter models.PluginMessageFilter) ([]*models.Message, error) {
	return s.messages.ListMessagesForPlugin(ctx, filter)
}

// SearchMessages returns messages whose content matches the query in the given session.
func (s *Service) SearchMessages(ctx context.Context, sessionID, query string, limit int) ([]*models.Message, error) {
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	return s.messages.SearchMessages(ctx, sessionID, models.SearchMessagesOptions{
		Query: query,
		Limit: limit,
	})
}

// DeleteMessage deletes a message
func (s *Service) DeleteMessage(ctx context.Context, id string) error {
	message, getErr := s.messages.GetMessage(ctx, id)
	var receipt *models.ConversationMutationReceipt
	var err error
	if writer, ok := s.messages.(conversationMessageReceiptWriter); ok {
		receipt, err = writer.DeleteMessageWithConversationReceipt(ctx, id)
	} else {
		err = s.messages.DeleteMessage(ctx, id)
	}
	if err != nil {
		s.logger.Error("failed to delete message", zap.String("message_id", id), zap.Error(err))
		return err
	}

	if getErr == nil && message != nil {
		_ = s.publishMessageEvent(ctx, events.MessageDeleted, message, receipt)
	}
	s.logger.Info("message deleted", zap.String("message_id", id))
	return nil
}

// UpdateMessage updates an existing message and publishes an event.
func (s *Service) UpdateMessage(ctx context.Context, message *models.Message) error {
	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to update message",
			zap.String("message_id", message.ID),
			zap.Error(err))
		return err
	}

	// User rows carry the stable prompt ordinal in message.updated events:
	// re-read the affected row through GetMessageWithPromptIndex before
	// publishing. Agent messages and streaming agent content/thinking updates
	// stay on the hot 12-column loaded model and never carry the field.
	published := message
	if message.AuthorType == models.MessageAuthorUser {
		if indexed, err := s.messages.GetMessageWithPromptIndex(ctx, message.ID); err == nil {
			published = indexed
		} else {
			s.logger.Warn("failed to re-read indexed message for update event",
				zap.String("message_id", message.ID),
				zap.Error(err))
		}
	}

	// Publish message.updated event for real-time streaming. Delivery is best
	// effort after the durable write succeeded (see publishMessageEvent).
	_ = s.publishMessageEvent(ctx, events.MessageUpdated, published, receipt)

	return nil
}

func (s *Service) updateMessageWithReceipt(ctx context.Context, message *models.Message) (*models.ConversationMutationReceipt, error) {
	if writer, ok := s.messages.(conversationMessageReceiptWriter); ok {
		return writer.UpdateMessageWithConversationReceipt(ctx, message)
	}
	return nil, s.messages.UpdateMessage(ctx, message)
}

// SetUserMessageDeliveryStatus sets the delivery status on an exact
// session-owned user message. It reports whether such a message exists, so a
// caller can record the message when it is absent. Reapplying the same status
// is a no-op and does not publish a duplicate update.
func (s *Service) SetUserMessageDeliveryStatus(
	ctx context.Context,
	messageID, sessionID, status string,
) (bool, error) {
	if messageID == "" || sessionID == "" || status == "" {
		return false, nil
	}
	operationCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		operationCtx, cancel = context.WithTimeout(ctx, messageDeliveryStatusTimeout)
		defer cancel()
	}
	messageCtx, releaseAdmission, err := s.AcquireMessageAdmission(operationCtx, messageID)
	if err != nil {
		return false, err
	}
	defer releaseAdmission()
	message, err := s.messages.GetMessage(messageCtx, messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if message == nil || message.TaskSessionID != sessionID ||
		message.AuthorType != models.MessageAuthorUser {
		return false, nil
	}
	currentStatus := ""
	if message.Metadata != nil {
		currentStatus, _ = message.Metadata[models.MessageMetaKeyDeliveryStatus].(string)
	}
	if currentStatus == status ||
		(currentStatus == models.MessageDeliveryStatusDelivered &&
			(status == models.MessageDeliveryStatusBlocked || status == models.MessageDeliveryStatusInterrupted)) {
		return true, nil
	}
	metadata := make(map[string]interface{}, len(message.Metadata)+1)
	for key, value := range message.Metadata {
		metadata[key] = value
	}
	metadata[models.MessageMetaKeyDeliveryStatus] = status
	message.Metadata = metadata
	if err := s.UpdateMessage(messageCtx, message); err != nil {
		return false, err
	}
	return true, nil
}

// AppendMessageContent appends additional content to an existing message.
// This is used for streaming agent responses where content arrives incrementally.
func (s *Service) AppendMessageContent(ctx context.Context, messageID, additionalContent string) error {
	message, err := s.messages.GetMessage(ctx, messageID)
	if err != nil {
		s.logger.Warn("message not found for append",
			zap.String("message_id", messageID),
			zap.Error(err))
		return err
	}

	// Append the new content
	message.Content += additionalContent

	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to append message content",
			zap.String("message_id", messageID),
			zap.Error(err))
		return err
	}

	// Publish message.updated event for real-time streaming
	_ = s.publishMessageEvent(ctx, events.MessageUpdated, message, receipt)

	s.logger.Debug("message content appended",
		zap.String("message_id", messageID),
		zap.Int("appended_length", len(additionalContent)),
		zap.Int("total_length", len(message.Content)))

	return nil
}

// AppendThinkingContent appends additional thinking content to an existing thinking message.
// This updates the metadata.thinking field for streaming agent reasoning.
func (s *Service) AppendThinkingContent(ctx context.Context, messageID, additionalContent string) error {
	message, err := s.messages.GetMessage(ctx, messageID)
	if err != nil {
		s.logger.Warn("thinking message not found for append",
			zap.String("message_id", messageID),
			zap.Error(err))
		return err
	}

	// Initialize metadata if nil
	if message.Metadata == nil {
		message.Metadata = make(map[string]interface{})
	}

	// Get existing thinking content and append
	existingThinking := ""
	if existing, ok := message.Metadata["thinking"].(string); ok {
		existingThinking = existing
	}
	message.Metadata["thinking"] = existingThinking + additionalContent

	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to append thinking content",
			zap.String("message_id", messageID),
			zap.Error(err))
		return err
	}

	// Publish message.updated event for real-time streaming
	_ = s.publishMessageEvent(ctx, events.MessageUpdated, message, receipt)

	s.logger.Debug("thinking content appended",
		zap.String("message_id", messageID),
		zap.Int("appended_length", len(additionalContent)))

	return nil
}

// UpdateToolCallMessage updates a tool call message's status, optionally title and normalized data.
// It includes retry logic to handle race conditions where the complete event
// may arrive before the message has been created by the start event.
// If the message is not found after retries and taskID/turnID/msgType are provided, it creates the message.
// The normalized parameter contains typed tool payload data that gets added to metadata.
func (s *Service) UpdateToolCallMessage(ctx context.Context, sessionID, toolCallID, status, result, title string, normalized *streams.NormalizedPayload) error {
	return s.UpdateToolCallMessageWithCreate(ctx, sessionID, toolCallID, "", status, result, title, normalized, "", "", "")
}

// UpsertAgentPlanMessage persists the latest snapshot for one plan-producing
// tool call. Its deterministic identity makes first delivery and retries use
// the same row without the missing-tool retry delay.
func (s *Service) UpsertAgentPlanMessage(
	ctx context.Context,
	taskID, sourceToolCallID, sessionID, content, turnID string,
) error {
	name := fmt.Sprintf("%s\x00%s\x00%s", sessionID, turnID, sourceToolCallID)
	messageID := uuid.NewSHA1(agentPlanMessageIDNamespace, []byte(name)).String()
	correlationID := "agent-plan:" + messageID
	req := &CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Type:          string(models.MessageTypeAgentPlan),
		Metadata: map[string]interface{}{
			"tool_call_id":            correlationID,
			"agent_plan_tool_call_id": sourceToolCallID,
		},
	}
	if err := s.authorizeMessageCreate(ctx, req); err != nil {
		return err
	}
	session, err := s.getSessionWithRetry(
		ctx, sessionID, messageID, messageCreateMaxRetries, messageCreateRetryDelay,
	)
	if err != nil {
		return err
	}
	message, err := s.buildMessage(ctx, messageID, req, session)
	if err != nil {
		return err
	}
	if writer, ok := s.messages.(agentPlanMessageWriter); ok {
		persisted, receipt, created, err := writer.UpsertAgentPlanMessageWithConversationReceipt(ctx, message)
		if errors.Is(err, repoerrors.ErrMessageIdentityConflict) {
			return ErrMessageIDConflict
		}
		if err != nil || receipt == nil {
			return err
		}
		return s.publishAgentPlanMessage(ctx, persisted, receipt, created)
	}
	return s.upsertAgentPlanMessageFallback(ctx, message, req)
}

func (s *Service) upsertAgentPlanMessageFallback(
	ctx context.Context,
	message *models.Message,
	req *CreateMessageRequest,
) error {
	admissionCtx, releaseAdmission, err := s.AcquireMessageAdmission(ctx, message.ID)
	if err != nil {
		return err
	}
	defer releaseAdmission()

	existing, err := s.messages.GetMessageWithPromptIndex(admissionCtx, message.ID)
	if err == nil && existing != nil {
		if !sameAgentPlanMessageIdentity(existing, message) {
			return ErrMessageIDConflict
		}
		if existing.Content == message.Content {
			return nil
		}
		existing.Content = message.Content
		receipt, err := s.updateMessageWithReceipt(admissionCtx, existing)
		if err != nil {
			return err
		}
		return s.publishAgentPlanMessage(admissionCtx, existing, receipt, false)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check existing agent plan message: %w", err)
	}
	snapshots, err := s.createMessageWithRequestRetry(
		admissionCtx, message, req, messageCreateMaxRetries, messageCreateRetryDelay,
	)
	if err != nil {
		return err
	}
	return s.publishAgentPlanMessage(admissionCtx, message, snapshots.receipt, true)
}

func (s *Service) publishAgentPlanMessage(
	ctx context.Context,
	message *models.Message,
	receipt *models.ConversationMutationReceipt,
	created bool,
) error {
	eventType := events.MessageUpdated
	if created {
		eventType = events.MessageAdded
	}
	err := s.publishMessageEvent(ctx, eventType, message, receipt)
	if created {
		return nil
	}
	return err
}

func sameAgentPlanMessageIdentity(existing, incoming *models.Message) bool {
	if existing.ID != incoming.ID ||
		existing.TaskSessionID != incoming.TaskSessionID ||
		existing.TaskID != incoming.TaskID ||
		existing.TurnID != incoming.TurnID ||
		existing.AuthorType != incoming.AuthorType ||
		existing.AuthorID != incoming.AuthorID ||
		existing.Type != incoming.Type ||
		existing.RequestsInput != incoming.RequestsInput {
		return false
	}
	for _, key := range []string{"tool_call_id", "agent_plan_tool_call_id"} {
		existingValue, existingOK := existing.Metadata[key].(string)
		incomingValue, incomingOK := incoming.Metadata[key].(string)
		if !existingOK || !incomingOK || existingValue != incomingValue {
			return false
		}
	}
	return true
}

// UpdateToolCallMessageWithCreate is like UpdateToolCallMessage but can create the message if not found.
// If taskID, turnID, and msgType are provided, the message will be created if it doesn't exist.
// parentToolCallID is used for subagent nesting (empty for top-level).
func (s *Service) UpdateToolCallMessageWithCreate(ctx context.Context, sessionID, toolCallID, parentToolCallID, status, result, title string, normalized *streams.NormalizedPayload, taskID, turnID, msgType string) error {
	const maxRetries = 5
	const retryDelay = 100 * time.Millisecond

	message, err := s.getToolCallMessageWithRetry(ctx, sessionID, toolCallID, maxRetries, retryDelay)

	// If message not found and we have enough info to create it, do so
	if err != nil && taskID != "" && msgType != "" {
		return s.createToolCallMessageFallback(ctx, sessionID, toolCallID, parentToolCallID, status, title, turnID, taskID, msgType, normalized)
	}

	if err != nil {
		s.logger.Warn("tool call message not found for update after retries",
			zap.String("session_id", sessionID),
			zap.String("tool_call_id", toolCallID),
			zap.Int("retries", maxRetries),
			zap.Error(err))
		return err
	}

	s.applyToolCallMessageUpdate(message, status, result, title, normalized)

	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to update tool call message",
			zap.String("message_id", message.ID),
			zap.String("tool_call_id", toolCallID),
			zap.Error(err))
		return err
	}

	// Publish message.updated event
	_ = s.publishMessageEvent(ctx, events.MessageUpdated, message, receipt)

	s.logger.Info("tool call message updated",
		zap.String("message_id", message.ID),
		zap.String("tool_call_id", toolCallID),
		zap.String("status", status))

	return nil
}

// getToolCallMessageWithRetry fetches a tool call message with retry logic for race conditions.
func (s *Service) getToolCallMessageWithRetry(ctx context.Context, sessionID, toolCallID string, maxRetries int, retryDelay time.Duration) (*models.Message, error) {
	var message *models.Message
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		message, err = s.messages.GetMessageByToolCallID(ctx, sessionID, toolCallID)
		if err == nil {
			return message, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt < maxRetries-1 {
			s.logger.Debug("tool call message not found, retrying",
				zap.String("session_id", sessionID),
				zap.String("tool_call_id", toolCallID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries))
			time.Sleep(retryDelay)
		}
	}
	return nil, err
}

// createToolCallMessageFallback creates a tool call message when it cannot be found via GetMessageByToolCallID.
func (s *Service) createToolCallMessageFallback(ctx context.Context, sessionID, toolCallID, parentToolCallID, status, title, turnID, taskID, msgType string, normalized *streams.NormalizedPayload) error {
	s.logger.Info("tool call message not found, creating it",
		zap.String("session_id", sessionID),
		zap.String("tool_call_id", toolCallID),
		zap.String("task_id", taskID),
		zap.String("msg_type", msgType))

	metadata := map[string]interface{}{
		"tool_call_id": toolCallID,
		"title":        title,
		"status":       status,
	}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	if normalized != nil {
		metadata["normalized"] = normalized
	}

	msg, createErr := s.CreateMessage(ctx, &CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       title,
		AuthorType:    "agent",
		Type:          msgType,
		Metadata:      metadata,
	})
	if createErr != nil {
		s.logger.Error("failed to create tool call message as fallback",
			zap.String("session_id", sessionID),
			zap.String("tool_call_id", toolCallID),
			zap.Error(createErr))
		return createErr
	}

	s.logger.Info("created tool call message as fallback",
		zap.String("message_id", msg.ID),
		zap.String("tool_call_id", toolCallID),
		zap.String("status", status))
	return nil
}

// applyToolCallMessageUpdate applies status, result, normalized data, and title to a tool call message.
//
// Defensive guard: a permission_request row also carries `tool_call_id` in metadata, so
// any future code path that hands such a row in here would otherwise silently overwrite
// the user's approve/reject decision and retype it to tool_execute. The repository's
// GetMessageByToolCallID excludes permission_request, but the guard makes the invariant
// explicit at the layer that does the writing.
func (s *Service) applyToolCallMessageUpdate(message *models.Message, status, result, title string, normalized *streams.NormalizedPayload) {
	if message.Type == models.MessageTypePermissionRequest {
		// Error severity: the repo-layer GetMessageByToolCallID filter is supposed
		// to make this branch unreachable. Reaching it means a caller bug; surface
		// it loudly so the invariant violation isn't silently swallowed.
		s.logger.Error("applyToolCallMessageUpdate refusing to overwrite permission_request",
			zap.String("message_id", message.ID),
			zap.String("incoming_status", status))
		return
	}
	if message.Metadata == nil {
		message.Metadata = make(map[string]interface{})
	}
	message.Metadata["status"] = status
	if result != "" && !models.ToolPayloadRemoved(message.Metadata) {
		message.Metadata["result"] = result
	}

	if normalized != nil && !models.ToolPayloadRemoved(message.Metadata) {
		message.Metadata["normalized"] = normalized
		// Update message type if the normalized kind changed
		// This handles cases like Read on a directory converting to code_search
		newMsgType := models.MessageType(normalized.Kind().ToMessageType())
		if newMsgType != message.Type {
			s.logger.Debug("updating message type based on normalized kind",
				zap.String("message_id", message.ID),
				zap.String("old_type", string(message.Type)),
				zap.String("new_type", string(newMsgType)),
				zap.String("normalized_kind", string(normalized.Kind())))
			message.Type = newMsgType
		}
	}

	// Update title/content if provided and different from current
	if title != "" && title != message.Content {
		message.Content = title
		message.Metadata["title"] = title
	}
}

// UpdatePermissionMessage updates a permission request message's status.
// It includes retry logic to handle race conditions.
//
// The lookup is qualified by the full (task, session, request, pending)
// identity rather than pending_id alone: a provider may reuse a pending_id
// for a later, unrelated request once the original is resolved, and a
// delayed event about the old request must not be able to expire the new
// one's message.
func (s *Service) UpdatePermissionMessage(ctx context.Context, taskID, sessionID, requestID, pendingID string, status models.PermissionStatus) error {
	const maxRetries = 5
	const retryDelay = 100 * time.Millisecond

	var message *models.Message
	var err error

	// Retry loop to handle race condition
	for attempt := 0; attempt < maxRetries; attempt++ {
		message, err = s.messages.GetPermissionMessageByIdentity(ctx, taskID, sessionID, requestID, pendingID)
		if err == nil {
			break
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if attempt < maxRetries-1 {
			s.logger.Debug("permission message not found, retrying",
				zap.String("session_id", sessionID),
				zap.String("request_id", requestID),
				zap.String("pending_id", pendingID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries))
			time.Sleep(retryDelay)
		}
	}

	if err != nil {
		s.logger.Warn("permission message not found for update after retries",
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.Int("retries", maxRetries),
			zap.Error(err))
		return err
	}

	if message.Metadata == nil {
		message.Metadata = make(map[string]interface{})
	}
	message.Metadata["status"] = string(status)

	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to update permission message",
			zap.String("message_id", message.ID),
			zap.String("pending_id", pendingID),
			zap.Error(err))
		return err
	}

	// Publish message.updated event
	_ = s.publishMessageEvent(ctx, events.MessageUpdated, message, receipt)

	// When a permission expires, also mark the related tool call as cancelled
	// so the UI no longer shows a loading spinner on the tool call.
	if status == models.PermissionStatusExpired {
		if toolCallID, ok := message.Metadata["tool_call_id"].(string); ok && toolCallID != "" {
			if err := s.UpdateToolCallMessage(ctx, sessionID, toolCallID, "error", "", "", nil); err != nil {
				s.logger.Warn("failed to cancel related tool call message",
					zap.String("tool_call_id", toolCallID),
					zap.String("pending_id", pendingID),
					zap.Error(err))
			}
		}
	}

	s.logger.Info("permission message updated",
		zap.String("message_id", message.ID),
		zap.String("pending_id", pendingID),
		zap.String("status", string(status)))

	return nil
}

// UpdatePermissionPresentation conditionally changes one exact permission
// row's presentation. Only a matched update publishes a message event, so a
// concurrent claim or replacement never produces a presentation change.
func (s *Service) UpdatePermissionPresentation(ctx context.Context, request models.PermissionPresentationUpdate) (*models.Message, bool, error) {
	message, updated, err := s.messages.UpdatePermissionPresentation(ctx, request)
	if err != nil {
		s.logger.Error("failed to update permission presentation",
			zap.String("task_id", request.TaskID),
			zap.String("session_id", request.SessionID),
			zap.String("request_id", request.RequestID),
			zap.String("pending_id", request.PendingID),
			zap.String("presentation", string(request.Presentation)),
			zap.Error(err))
		return nil, false, err
	}
	if updated && message != nil {
		_ = s.publishMessageEvent(ctx, events.MessageUpdated, message)
	}
	return message, updated, nil
}

// ClaimPermissionResolution durably serializes the first resolver before any
// option is delivered to the live agent process.
func (s *Service) ClaimPermissionResolution(ctx context.Context, request models.PermissionResolutionClaimRequest) (*models.PermissionResolutionClaimResult, error) {
	result, err := s.messages.ClaimPermissionResolution(ctx, request)
	if err != nil {
		s.logger.Error("failed to claim permission resolution",
			zap.String("task_id", request.TaskID),
			zap.String("session_id", request.SessionID),
			zap.String("request_id", request.Audit.RequestID),
			zap.String("pending_id", request.Audit.PendingID),
			zap.Error(err))
		return nil, err
	}
	if result.Outcome == models.PermissionClaimed && result.Message != nil {
		_ = s.publishMessageEvent(ctx, events.MessageUpdated, result.Message)
	}
	return result, nil
}

// FinalizePermissionResolution records the outcome for the exact durable
// claim. Only successful writes publish the existing message update event.
func (s *Service) FinalizePermissionResolution(ctx context.Context, request models.PermissionResolutionFinalizeRequest) (*models.PermissionResolutionFinalizeResult, error) {
	result, err := s.messages.FinalizePermissionResolution(ctx, request)
	if err != nil {
		s.logger.Error("failed to finalize permission resolution",
			zap.String("task_id", request.TaskID),
			zap.String("session_id", request.SessionID),
			zap.String("request_id", request.RequestID),
			zap.String("pending_id", request.PendingID),
			zap.String("result", string(request.Result)),
			zap.Error(err))
		return nil, err
	}
	if result.Outcome == models.PermissionFinalized && result.Message != nil {
		_ = s.publishMessageEvent(ctx, events.MessageUpdated, result.Message)
	}
	return result, nil
}

func (s *Service) GetPermissionResolutionAudit(ctx context.Context, taskID, sessionID, requestID, pendingID string) (*models.PermissionResolutionAudit, error) {
	return s.messages.GetPermissionResolutionAudit(ctx, taskID, sessionID, requestID, pendingID)
}

// UpdateClarificationMessageForQuestion updates a single clarification message
// (identified by pending_id + question_id) with the new status and the answer
// payload. Used by both single- and multi-question clarification bundles since
// each question lives in its own chat message.
func (s *Service) UpdateClarificationMessageForQuestion(ctx context.Context, sessionID, pendingID, questionID, status string, answer interface{}) error {
	const maxRetries = 5
	const retryDelay = 100 * time.Millisecond

	var message *models.Message
	var err error

	for attempt := 0; attempt < maxRetries; attempt++ {
		message, err = s.messages.FindMessageByPendingIDAndQuestion(ctx, sessionID, pendingID, questionID)
		if err == nil {
			break
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if attempt < maxRetries-1 {
			s.logger.Debug("clarification message not found, retrying",
				zap.String("session_id", sessionID),
				zap.String("pending_id", pendingID),
				zap.String("question_id", questionID),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", maxRetries))
			time.Sleep(retryDelay)
		}
	}

	if err != nil {
		s.logger.Warn("clarification message not found for update after retries",
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.String("question_id", questionID),
			zap.Int("retries", maxRetries),
			zap.Error(err))
		return err
	}

	if message.Metadata == nil {
		message.Metadata = make(map[string]interface{})
	}
	message.Metadata["status"] = status
	if answer != nil {
		message.Metadata["response"] = answer
	}

	receipt, err := s.updateMessageWithReceipt(ctx, message)
	if err != nil {
		s.logger.Error("failed to update clarification message",
			zap.String("message_id", message.ID),
			zap.String("pending_id", pendingID),
			zap.String("question_id", questionID),
			zap.Error(err))
		return err
	}

	_ = s.publishMessageEvent(ctx, events.MessageUpdated, message, receipt)

	s.logger.Info("clarification message updated",
		zap.String("message_id", message.ID),
		zap.String("pending_id", pendingID),
		zap.String("question_id", questionID),
		zap.String("status", status))

	return nil
}

// CompleteActiveClarificationBundle atomically transitions a current-turn
// bundle. The caller publishes the returned messages only after response
// delivery succeeds, so a failed detached resume can be restored for retry.
func (s *Service) CompleteActiveClarificationBundle(
	ctx context.Context,
	pendingID, status string,
	responses map[string]interface{},
) ([]*models.Message, bool, error) {
	return s.messages.CompleteActiveClarificationBundle(ctx, pendingID, status, responses)
}

// FinalizeClarificationResponseDelivery retires the durable recovery intent
// after the claimed response reaches its live or detached handoff boundary.
func (s *Service) FinalizeClarificationResponseDelivery(
	ctx context.Context,
	pendingID, terminalStatus string,
	claimedMessages []*models.Message,
) ([]*models.Message, bool, error) {
	return s.messages.FinalizeClarificationResponseDelivery(
		ctx,
		pendingID,
		terminalStatus,
		claimedMessages,
	)
}

// RestoreActiveClarificationBundle reopens a terminal bundle after detached
// resume acceptance fails and returns the committed pending rows for publication.
func (s *Service) RestoreActiveClarificationBundle(
	ctx context.Context,
	pendingID, terminalStatus string,
	claimedMessages []*models.Message,
) ([]*models.Message, bool, error) {
	return s.messages.RestoreActiveClarificationBundle(
		ctx,
		pendingID,
		terminalStatus,
		claimedMessages,
	)
}

// PublishClarificationBundleUpdates exposes committed rows to ordinary bus
// subscribers. A restored pending bundle first drives the live summary
// projector synchronously. Projection failure is returned to the caller, but
// does not make the durably restored bundle unsafe to retry; later events and
// reads repair that cache. Committed rows are still published on failure so
// clients do not retain the terminal snapshot.
func (s *Service) PublishClarificationBundleUpdates(ctx context.Context, messages []*models.Message) error {
	var resultErr error
	if restored := firstRestoredClarification(messages); restored != nil {
		if s.statusSummaryProjector == nil {
			resultErr = errors.New("task status summary projector is unavailable")
		} else if err := s.statusSummaryProjector.HandleEvent(
			ctx,
			newMessageEvent(events.MessageUpdated, restored),
		); err != nil {
			resultErr = fmt.Errorf("converge clarification status summary: %w", err)
		}
	}
	for _, message := range messages {
		if message == nil {
			continue
		}
		if err := s.publishMessageEvent(ctx, events.MessageUpdated, message); err != nil && resultErr == nil {
			resultErr = fmt.Errorf("publish clarification message update: %w", err)
		}
	}
	return resultErr
}

func firstRestoredClarification(messages []*models.Message) *models.Message {
	for _, message := range messages {
		if message == nil || message.Type != models.MessageTypeClarificationRequest {
			continue
		}
		if status, _ := message.Metadata["status"].(string); status == clarificationPendingStatus {
			return message
		}
	}
	return nil
}

// resolveAuthorID stamps a human message with the *authenticated* caller
// rather than whatever author_id the browser sent.
//
// Attribution is the whole reason a team uses accounts instead of a shared
// login, so it cannot be client-supplied: any user could otherwise post as a
// colleague. Agent messages keep the caller-supplied ID, which names an agent
// execution rather than a person, and an unauthenticated (internal or
// auth-disabled) caller keeps today's behavior.
func (s *Service) resolveAuthorID(ctx context.Context, authorType models.MessageAuthorType, requested string) string {
	if authorType != models.MessageAuthorUser {
		return requested
	}
	if userID, scoped := callerScope(ctx); scoped {
		return userID
	}
	return requested
}
