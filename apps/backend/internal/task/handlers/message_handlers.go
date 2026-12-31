package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/entityrefs"
	builtinintent "github.com/kandev/kandev/internal/mcp/intent"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/plancomments"
	"github.com/kandev/kandev/internal/task/planws"
	"github.com/kandev/kandev/internal/task/previewfeedback"
	"github.com/kandev/kandev/internal/task/repository/plancommenttx"
	"github.com/kandev/kandev/internal/task/repository/previewfeedbacktx"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// OrchestratorService defines the interface for orchestrator operations
type OrchestratorService interface {
	PromptTask(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, dispatchOnly bool) (*orchestrator.PromptResult, error)
	ResumeTaskSession(ctx context.Context, taskID, taskSessionID string) error
	StartCreatedSession(ctx context.Context, taskID, sessionID, agentProfileID, prompt string, skipMessageRecord, planMode, autoStart bool, attachments []v1.MessageAttachment, references []v1.EntityReference) error
	ProcessOnTurnStart(ctx context.Context, taskID, sessionID string) (orchestrator.ProcessOnTurnStartResult, error)
	QueueUserPrompt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool) error
	StepRequiresCompletionSignal(ctx context.Context, taskID string) bool
	// ForegroundActivity is already filtered by the orchestrator's runtime flag
	// and persisted provider identity. Background therefore means this exact
	// session is eligible for the experimental direct-admission path.
	ForegroundActivity(sessionID string) v1.ForegroundActivity
	// SteerEligible reports whether a send to this generating RUNNING session
	// would be delivered as a mid-turn steer rather than blocked/queued. Already
	// gated by the mid-turn-steering runtime flag and the agent's negotiated
	// capability, so a false is the conservative default.
	SteerEligible(sessionID string, state models.TaskSessionState) bool
	// SteerTask delivers a prompt into a still-generating turn. It returns a typed
	// steer sentinel when the message must be queued/blocked instead.
	SteerTask(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment) (*orchestrator.PromptResult, error)
}

type taskTitleSessionClaimer interface {
	ClaimTaskTitleSession(ctx context.Context, taskID, sessionID string) (bool, error)
}

type correlatedSessionRecoveryProvider interface {
	HasActiveSessionRecoveryForFailure(ctx context.Context, taskID, sessionID string, failure error) bool
}

type resumeAndPromptOrchestrator interface {
	ResumeTaskSessionAndPrompt(
		ctx context.Context,
		taskID, sessionID, prompt, model string,
		planMode bool,
		attachments []v1.MessageAttachment,
	) (*orchestrator.PromptResult, error)
}

type deliverySubmissionPromptOrchestrator = orchestrator.DeliverySubmissionPromptStarter

type resumeAndPromptWithPromptContextOrchestrator interface {
	ResumeTaskSessionAndPromptWithPromptContext(
		ctx context.Context,
		taskID, sessionID, prompt, model string,
		planMode bool,
		attachments []v1.MessageAttachment,
		promptReferenceContext string,
		promptReferencesPrepared bool,
		references []v1.EntityReference,
		initialTaskBriefDispatchOwner bool,
		submissionID, resumeStopID string,
	) (*orchestrator.PromptResult, error)
}

// AtomicQueuedPromptCoordinator exposes admission limits and committed prompt delivery.
type AtomicQueuedPromptCoordinator interface {
	MaxQueuedPromptsPerSession() int
	NotifyQueuedUserPrompt(ctx context.Context, taskID, sessionID string)
}

// messageTurnCapacityReserver reserves one bounded message-turn slot before a
// direct request is acknowledged. admitted=false means the caller must persist
// durable pending input instead of dispatching.
type messageTurnCapacityReserver interface {
	ReserveMessageTurn(ctx context.Context, taskID, sessionID, incarnationID string) (*orchestrator.MessageTurnReservation, bool)
}

// messageCapacityWaitRegistrar records an accepted queue head that is blocked
// only by the session ceiling, so the shared capacity sweep can retry it.
type messageCapacityWaitRegistrar interface {
	RegisterMessageCapacityWait(ctx context.Context, taskID, sessionID, entryID string)
}

type recordedMessageSteerer interface {
	SteerRecordedMessage(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment) (*orchestrator.PromptResult, error)
}

type taskCanvasGuidanceResolver interface {
	TaskSessionCanvasGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, error)
}

type taskHomeCardGuidanceResolver interface {
	TaskSessionHomeCardGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, error)
}

type taskPostMessageGuidanceResolver interface {
	TaskSessionPostMessageGuidance(ctx context.Context, taskID, sessionID string) (bool, error)
}

type taskWorktreeAdoptionGuidanceResolver interface {
	WorktreeAdoptionGuidance(ctx context.Context, taskID, sessionID string) (bool, error)
}

type promptTaskWithPromptContext interface {
	PromptTaskWithPromptContext(
		ctx context.Context,
		taskID, sessionID, prompt, model string,
		planMode bool,
		attachments []v1.MessageAttachment,
		promptReferenceContext string,
		promptReferencesPrepared bool,
		references []v1.EntityReference,
		dispatchOnly bool,
	) (*orchestrator.PromptResult, error)
}

type promptTaskWithPromptContextAndDispatchOwnership interface {
	PromptTaskWithPromptContextAndDispatchOwnership(
		ctx context.Context,
		taskID, sessionID, prompt, model string,
		planMode bool,
		attachments []v1.MessageAttachment,
		promptReferenceContext string,
		promptReferencesPrepared bool,
		references []v1.EntityReference,
		dispatchOnly bool,
		initialTaskBriefDispatchOwner bool,
	) (*orchestrator.PromptResult, error)
}

type initialTaskBriefDispatchCoordinator interface {
	WithInitialTaskBriefAdmission(ctx context.Context, sessionID string, fn func(context.Context) error) error
	MarkInitialTaskBriefDispatchPending(sessionID string)
	InitialTaskBriefDispatchPending(sessionID string) bool
	CompleteInitialTaskBriefDispatch(ctx context.Context, taskID, sessionID string)
}

type canvasGuidanceProjection struct {
	resolved                      bool
	include                       bool
	preserveDirectPrompt          bool
	promptReferencesPrepared      bool
	initialTaskBriefDispatchOwner bool
	deliverySubmissionID          string
	queueResume                   orchestrator.UserQueueResume
}

// userQueueResumer reads and ends the Stop effects that a user message may end.
type userQueueResumer interface {
	CaptureUserQueueResume(ctx context.Context, sessionID string) orchestrator.UserQueueResume
	FinishUserQueueAdmission(ctx context.Context, sessionID string, resume orchestrator.UserQueueResume)
}

type composerPromptQueuer interface {
	QueueComposerPrompt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool, resume orchestrator.UserQueueResume) error
}

func (h *MessageHandlers) captureUserQueueResume(ctx context.Context, sessionID string) orchestrator.UserQueueResume {
	if resumer, ok := h.orchestrator.(userQueueResumer); ok {
		return resumer.CaptureUserQueueResume(ctx, sessionID)
	}
	return orchestrator.UserQueueResume{}
}

func (h *MessageHandlers) finishUserQueueAdmission(
	ctx context.Context, sessionID string, resume orchestrator.UserQueueResume,
) {
	if resumer, ok := h.orchestrator.(userQueueResumer); ok {
		resumer.FinishUserQueueAdmission(ctx, sessionID, resume)
	}
}

func (h *MessageHandlers) queueComposerPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	metadata map[string]interface{},
	userMessageRecorded bool,
	resume orchestrator.UserQueueResume,
) error {
	if queuer, ok := h.orchestrator.(composerPromptQueuer); ok {
		return queuer.QueueComposerPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded, resume)
	}
	return h.orchestrator.QueueUserPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded)
}

// MessageHandlers handles WebSocket requests for messages
type MessageHandlers struct {
	service             *service.Service
	orchestrator        OrchestratorService
	cancellationPending dto.CancellationPendingProvider
	parkedProjection    dto.ParkedProvider
	logger              *logger.Logger
	referenceValidator  entityrefs.SubmissionValidator
	messageIDMu         sync.Mutex
	messageIDGates      map[string]*messageIDGate
	// waitForSessionReadyFn backs waitForSessionReady; defaults to
	// service.WaitForSessionReady but is overridable in tests to avoid its
	// real polling delay.
	waitForSessionReadyFn func(ctx context.Context, sessionID string) error
}

type messageIDGate struct {
	mu   sync.Mutex
	refs int
}

// NewMessageHandlers creates a new MessageHandlers instance
func NewMessageHandlers(
	svc *service.Service,
	orchestrator OrchestratorService,
	log *logger.Logger,
	validators ...entityrefs.SubmissionValidator,
) *MessageHandlers {
	handlers := &MessageHandlers{
		service:               svc,
		orchestrator:          orchestrator,
		logger:                log.WithFields(zap.String("component", "task-message-handlers")),
		waitForSessionReadyFn: svc.WaitForSessionReady,
	}
	if len(validators) > 0 {
		handlers.referenceValidator = validators[0]
	}
	if cancellation, ok := orchestrator.(dto.CancellationPendingProvider); ok {
		handlers.cancellationPending = cancellation
	}
	if parked, ok := orchestrator.(dto.ParkedProvider); ok {
		handlers.parkedProjection = parked
	}
	return handlers
}

func (h *MessageHandlers) claimTaskTitleSession(ctx context.Context, task *models.Task, taskID, sessionID string) (bool, error) {
	if task == nil || task.IsFromOffice {
		return false, nil
	}
	titleOwner := models.IsAgentTitleOwner(task.Metadata, sessionID)
	claimer, ok := h.orchestrator.(taskTitleSessionClaimer)
	if !ok {
		return titleOwner, nil
	}
	return claimer.ClaimTaskTitleSession(ctx, taskID, sessionID)
}

func (h *MessageHandlers) resolveMessageTaskAndTitleOwner(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	taskID string,
	sessionID string,
	configMode bool,
	startCreatedSession bool,
	hasMessageContent bool,
) (*models.Task, bool, *ws.Message) {
	if !startCreatedSession && (configMode || !hasMessageContent) {
		return task, false, nil
	}
	if configMode {
		return task, false, nil
	}
	if startCreatedSession {
		titleOwner, claimErr := h.claimTaskTitleSession(ctx, task, taskID, sessionID)
		if claimErr != nil {
			h.logger.Error("failed to claim first-turn task title",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(claimErr))
			wsErr, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to claim task title", nil)
			return nil, false, wsErr
		}
		return task, titleOwner, nil
	}
	if !service.IsRestorableQuickChatTask(task) {
		return task, false, nil
	}
	return task, models.IsAgentTitleOwner(task.Metadata, sessionID), nil
}

func (h *MessageHandlers) injectMessageContext(
	ctx context.Context,
	req wsAddMessageRequest,
	sessionResp *dto.GetTaskSessionResponse,
	task *models.Task,
	configMode bool,
	startCreatedSession bool,
	titleOwner bool,
	includeCanvasGuidance bool,
	includeHomeCardGuidance bool,
	content string,
	trustedPromptContext string,
) string {
	referenceContext := orchestrator.EntityReferenceContext(req.EntityReferences)
	var pullRequestTargetContext string
	content, pullRequestTargetContext = sysprompt.InjectPullRequestTargetContext(
		content, h.taskPullRequestTargets(ctx, task),
	)
	if task.IsFromOffice {
		return sysprompt.InjectOfficeContextWithPackages(
			req.TaskID, req.TaskSessionID, content, sysprompt.OfficeContextOptions{
				IncludePostMessageTool: h.resolvePostMessageGuidance(ctx, req.TaskID, req.TaskSessionID),
				BuiltinPackages:        req.builtinPackages,
			},
			referenceContext, trustedPromptContext, pullRequestTargetContext,
		)
	}
	if sessionResp.Session.IsPassthrough {
		if !startCreatedSession && titleOwner {
			return sysprompt.PendingTaskTitlePassthroughInstruction() + "\n\n" + content
		}
		return content
	}
	includeWorktreeAdoption, _ := h.resolveWorktreeAdoptionGuidance(ctx, req.TaskID, req.TaskSessionID)
	return sysprompt.InjectKandevContextWithOptions(req.TaskID, req.TaskSessionID, content, sysprompt.KandevContextOptions{
		BuiltinPackages:                  req.builtinPackages,
		IncludeCoordinatorTaskControls:   !configMode,
		IncludeTaskTitleTool:             !configMode && titleOwner,
		IncludeCanvasGuidance:            includeCanvasGuidance,
		IncludeHomeCardGuidance:          includeHomeCardGuidance,
		IncludeTaskChangeRequestGuidance: !configMode,
		IncludeWorktreeAdoption:          includeWorktreeAdoption,
		Autopilot:                        task.Autopilot,
		IncludeUserQuestionTool:          !task.Autopilot && !sessionResp.Session.IsPassthrough,
		IncludeParentQuestionTool:        task.Autopilot && task.ParentID != "",
		IncludePostMessageTool:           h.resolvePostMessageGuidance(ctx, req.TaskID, req.TaskSessionID),
	}, referenceContext, trustedPromptContext, pullRequestTargetContext)
}

func (h *MessageHandlers) resolveCanvasGuidance(
	ctx context.Context,
	taskID, sessionID string,
) (bool, error) {
	resolver, ok := h.orchestrator.(taskCanvasGuidanceResolver)
	if !ok {
		return false, nil
	}
	return resolver.TaskSessionCanvasGuidanceEnabled(ctx, taskID, sessionID)
}

func (h *MessageHandlers) resolveHomeCardGuidance(
	ctx context.Context,
	taskID, sessionID string,
) (bool, error) {
	resolver, ok := h.orchestrator.(taskHomeCardGuidanceResolver)
	if !ok {
		return false, nil
	}
	return resolver.TaskSessionHomeCardGuidanceEnabled(ctx, taskID, sessionID)
}

func (h *MessageHandlers) resolvePostMessageGuidance(ctx context.Context, taskID, sessionID string) bool {
	resolver, ok := h.orchestrator.(taskPostMessageGuidanceResolver)
	if !ok {
		return false
	}
	enabled, err := resolver.TaskSessionPostMessageGuidance(ctx, taskID, sessionID)
	if err != nil {
		h.logger.Warn("failed to resolve post-message prompt capability; omitting optional guidance",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false
	}
	return enabled
}

func (h *MessageHandlers) resolveWorktreeAdoptionGuidance(
	ctx context.Context,
	taskID, sessionID string,
) (bool, error) {
	resolver, ok := h.orchestrator.(taskWorktreeAdoptionGuidanceResolver)
	if !ok {
		return false, nil
	}
	return resolver.WorktreeAdoptionGuidance(ctx, taskID, sessionID)
}

func (h *MessageHandlers) prepareDirectPrompt(
	ctx context.Context,
	content string,
	isPassthrough bool,
) (string, string, bool) {
	if h.orchestrator == nil || isPassthrough {
		return content, "", false
	}
	preparer, ok := h.orchestrator.(orchestrator.DirectPromptPreparer)
	if !ok {
		// Keep test and compatibility doubles that do not provide the optional
		// seam functional. The production wrapper always implements it.
		return content, "", false
	}
	prepared, trustedContext := preparer.PrepareDirectPrompt(ctx, content, isPassthrough)
	return prepared, trustedContext, true
}

// RegisterMessageRoutes registers message HTTP + WebSocket handlers
func RegisterMessageRoutes(
	router *gin.Engine,
	dispatcher *ws.Dispatcher,
	svc *service.Service,
	orchestrator OrchestratorService,
	log *logger.Logger,
	validators ...entityrefs.SubmissionValidator,
) {
	handlers := NewMessageHandlers(svc, orchestrator, log, validators...)
	handlers.registerHTTP(router)
	handlers.registerWS(dispatcher)
}

func (h *MessageHandlers) registerHTTP(router *gin.Engine) {
	api := router.Group("/api/v1")
	api.GET("/agent-sessions/:id/messages", h.httpListMessages)
	api.GET("/task-sessions/:id/messages", h.httpListMessages) // Alias for SSR compatibility
	api.GET("/task-sessions/:id/messages/:message_id/shell-output", h.httpGetShellOutput)
	api.GET("/task-sessions/:id/activity-groups/:group_id", h.httpTimelineMembers)
	api.GET("/task-sessions/:id/subagents/:message_id/children", h.httpTimelineMembers)
}

func (h *MessageHandlers) httpGetShellOutput(c *gin.Context) {
	message, err := h.service.GetMessage(c.Request.Context(), c.Param("message_id"))
	if err != nil {
		// A missing row surfaces as bare sql.ErrNoRows, which isNotFound does
		// not classify (it matches typed sentinels and the "not found" substring,
		// neither of which covers "sql: no rows in result set") — so keep that
		// case explicit.
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
			return
		}
		// Everything else goes through the shared mapper: GetMessage is now
		// per-user scoped, so a denial arrives as ErrTaskNotFound. Answering 500
		// for a foreign message while a missing one gets 404 would be an
		// existence signal, and inconsistent with the 404-everywhere rule the
		// other session routes follow.
		handleNotFound(c, h.logger, err, "message not found")
		return
	}
	if message.TaskSessionID != c.Param("id") {
		c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
		return
	}
	if message.Type == models.MessageTypeToolExecute && models.ToolPayloadRemoved(message.Metadata) {
		marker, _ := message.Metadata["payload_retention"].(map[string]any)
		c.JSON(http.StatusGone, gin.H{"code": "tool_payload_removed", "message_id": message.ID, "removed_at": marker["removed_at"], "summary": message.Content})
		return
	}
	if message.PayloadDigest != "" || models.HasIncrementalShellOutput(message.Metadata) {
		// Large output was externalized at write time (see
		// externalizeMessagePayload) and message.Metadata currently holds
		// only the small has_output/stdout_bytes/... summary
		// ProjectMessageMetadata produces - not the full body. This route is
		// the explicit, authorized single-message load that resolves it
		// back before extraction.
		if err := h.service.RehydrateMessagePayload(c.Request.Context(), message); err != nil {
			h.logger.Error("failed to rehydrate message payload",
				zap.String("message_id", message.ID), zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load shell output"})
			return
		}
	}
	output, ok := models.ExtractShellExecOutput(message.Metadata)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
		return
	}
	status, _ := message.Metadata["status"].(string)
	c.JSON(http.StatusOK, dto.ShellOutputSnapshotResponse{
		MessageID: message.ID,
		Status:    status,
		UpdatedAt: message.UpdatedAt,
		Output:    output,
	})
}

func (h *MessageHandlers) registerWS(dispatcher *ws.Dispatcher) {
	dispatcher.RegisterFunc(ws.ActionMessageAdd, h.wsAddMessage)
	dispatcher.RegisterFunc(ws.ActionMessageDismissGitPushError, h.wsDismissGitPushErrorMessage)
	dispatcher.RegisterFunc(ws.ActionMessageList, h.wsListMessages)
	dispatcher.RegisterFunc(ws.ActionMessageSearch, h.wsSearchMessages)
}

type listMessagesParams struct {
	before       string
	after        string
	around       string
	sort         string
	authorType   string
	limit        int
	includeTurns bool
}

const (
	messageSortAsc        = "asc"
	messageSortDesc       = "desc"
	messageFieldSessionID = "session_id"
)

// parseListMessageParams validates message-list query parameters and selects pagination mode.
func (h *MessageHandlers) parseListMessageParams(c *gin.Context) (listMessagesParams, bool) {
	before := c.Query("before")
	after := c.Query("after")
	around, aroundProvided := c.GetQuery("around")
	sort := strings.ToLower(strings.TrimSpace(c.Query("sort")))
	authorType, authorTypeProvided := c.GetQuery("author_type")
	authorType = strings.TrimSpace(authorType)
	rawLimit, limitProvided := c.GetQuery("limit")
	includeTurns := false
	if raw, provided := c.GetQuery("include_turns"); provided {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "include_turns must be a boolean"})
			return listMessagesParams{}, false
		}
		includeTurns = parsed
	}
	if before != "" && after != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only one of before or after can be set"})
		return listMessagesParams{}, false
	}
	if aroundProvided && strings.TrimSpace(around) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "around must not be empty"})
		return listMessagesParams{}, false
	}
	if around != "" && (before != "" || after != "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only one of before, after or around can be set"})
		return listMessagesParams{}, false
	}
	if authorTypeProvided && authorType != string(models.MessageAuthorUser) {
		c.JSON(http.StatusBadRequest, gin.H{"error": `author_type must be "user"`})
		return listMessagesParams{}, false
	}
	if around != "" && authorType != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "author_type cannot be combined with around"})
		return listMessagesParams{}, false
	}
	if around != "" && sort != "" && sort != messageSortDesc {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sort must be desc with around"})
		return listMessagesParams{}, false
	}
	if sort != "" && sort != messageSortAsc && sort != messageSortDesc {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sort must be asc or desc"})
		return listMessagesParams{}, false
	}
	limit := 0
	if limitProvided {
		parsed, err := strconv.Atoi(strings.TrimSpace(rawLimit))
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
			return listMessagesParams{}, false
		}
		limit = parsed
	}
	if !limitProvided && before == "" && after == "" && sort == "" {
		// No pagination parameters at all: default to a bounded first page
		// instead of an unbounded full-session read. See
		// service.DefaultMessagesPageSize and wsListMessages's matching
		// default for the WebSocket path.
		limit = service.DefaultMessagesPageSize
	}
	return listMessagesParams{
		before:       before,
		after:        after,
		around:       around,
		sort:         sort,
		authorType:   authorType,
		limit:        limit,
		includeTurns: includeTurns,
	}, true
}

func (h *MessageHandlers) fetchMessages(
	ctx context.Context,
	sessionID string,
	params listMessagesParams,
) (dto.ListMessagesResponse, error) {
	return h.fetchMessagesPaginated(ctx, sessionID, params)
}

// fetchMessagesPaginated loads a filtered or around-window message page.
func (h *MessageHandlers) fetchMessagesPaginated(
	ctx context.Context,
	sessionID string,
	params listMessagesParams,
) (dto.ListMessagesResponse, error) {
	if params.includeTurns {
		window, err := h.service.ListMessagesWithTurnWindow(ctx, service.ListMessagesRequest{
			TaskSessionID: sessionID,
			Limit:         params.limit,
			Before:        params.before,
			After:         params.after,
			Around:        params.around,
			Sort:          params.sort,
			AuthorType:    params.authorType,
			IncludeTurns:  true,
		})
		if err != nil {
			return dto.ListMessagesResponse{}, err
		}
		if params.around != "" {
			window.HasMore = false
		}
		return messageTurnWindowResponse(window), nil
	}
	messages, hasMore, err := h.service.ListMessagesPaginated(ctx, service.ListMessagesRequest{
		TaskSessionID: sessionID,
		Limit:         params.limit,
		Before:        params.before,
		After:         params.after,
		Around:        params.around,
		Sort:          params.sort,
		AuthorType:    params.authorType,
	})
	if err != nil {
		return dto.ListMessagesResponse{}, err
	}
	if params.around != "" {
		hasMore = false
	}
	result := messagesToAPI(messages)
	cursor := ""
	if len(result) > 0 {
		cursor = result[len(result)-1].ID
	}
	return dto.ListMessagesResponse{
		Messages: result,
		Total:    len(result),
		HasMore:  hasMore,
		Cursor:   cursor,
	}, nil
}

func messageTurnWindowResponse(window models.MessageTurnWindow) dto.ListMessagesResponse {
	messages := messagesToAPI(window.Messages)
	cursor := ""
	if len(messages) > 0 {
		cursor = messages[len(messages)-1].ID
	}
	response := dto.ListMessagesResponse{
		Messages: messages,
		Total:    len(messages),
		HasMore:  window.HasMore,
		Cursor:   cursor,
	}
	if window.Coverage == nil {
		return response
	}
	response.Turns = make([]dto.TurnDTO, 0, len(window.Turns))
	for _, turn := range window.Turns {
		if turn != nil {
			response.Turns = append(response.Turns, dto.FromTurn(turn))
		}
	}
	var activeTurnID *string
	if window.Coverage.ActiveTurnID != "" {
		activeID := window.Coverage.ActiveTurnID
		activeTurnID = &activeID
	}
	response.TurnCoverage = &dto.MessageTurnCoverageDTO{
		MessageIDs:   append([]string{}, window.Coverage.MessageIDs...),
		ActiveTurnID: activeTurnID,
	}
	return response
}

func messagesToAPI(messages []*models.Message) []*v1.Message {
	result := make([]*v1.Message, 0, len(messages))
	for _, message := range messages {
		result = append(result, message.ToAPI())
	}
	return result
}

func (h *MessageHandlers) httpListMessages(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task session id is required"})
		return
	}
	params, ok := h.parseListMessageParams(c)
	if !ok {
		return
	}
	if c.Query("projection") == service.TimelineProjection {
		h.httpTimeline(c, params)
		return
	}
	resp, err := h.fetchMessages(c.Request.Context(), sessionID, params)
	if err != nil {
		if errors.Is(err, taskrepo.ErrMessageNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "message not found"})
			return
		}
		h.logger.Error("failed to list messages", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list messages"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// WS handlers

type wsAddMessageRequest struct {
	BuiltinIntent         builtinintent.Intent            `json:"builtin_intent,omitempty"`
	TaskID                string                          `json:"task_id"`
	TaskSessionID         string                          `json:"session_id"`
	MessageID             string                          `json:"message_id,omitempty"`
	ClientMessageID       string                          `json:"client_message_id,omitempty"`
	Content               string                          `json:"content"`
	AuthorID              string                          `json:"author_id,omitempty"`
	Model                 string                          `json:"model,omitempty"`
	PlanMode              bool                            `json:"plan_mode,omitempty"`
	HasReviewComments     bool                            `json:"has_review_comments,omitempty"`
	Attachments           []v1.MessageAttachment          `json:"attachments,omitempty"`
	ContextFiles          []v1.ContextFileMeta            `json:"context_files,omitempty"`
	EntityReferences      []v1.EntityReference            `json:"entity_references,omitempty"`
	PlanCommentRefs       []models.TaskPlanCommentRef     `json:"plan_comment_refs,omitempty"`
	PreviewFeedbackRefs   []models.TaskPreviewFeedbackRef `json:"preview_feedback_refs,omitempty"`
	RequirePrimarySession bool                            `json:"require_primary_session,omitempty"`
	// ObservedTurnErrorStamp is the task turn-error stamp the client had
	// rendered for this target session before submitting. It is optional and
	// can only acknowledge that exact same-session attention.
	ObservedTurnErrorStamp string `json:"observed_turn_error_stamp,omitempty"`
	// These fields are server-owned and are carried only from message admission
	// to the created-session dispatch. They are intentionally not JSON fields.
	canvasGuidanceResolved          bool
	builtinPackages                 *mcpprofile.BuiltinManifest
	includeCanvasGuidance           bool
	includeHomeCardGuidance         bool
	initialTaskBriefSelected        bool
	promptReferencesPrepared        bool
	initialTaskBriefDispatchPending bool
	deliverySubmissionID            string
	queueResume                     orchestrator.UserQueueResume
}

type addMessageReplayIdentity struct {
	BuiltinIntent          builtinintent.Intent            `json:"builtin_intent,omitempty"`
	TaskID                 string                          `json:"task_id"`
	TaskSessionID          string                          `json:"session_id"`
	Content                string                          `json:"content"`
	AuthorID               string                          `json:"author_id"`
	Model                  string                          `json:"model"`
	PlanMode               bool                            `json:"plan_mode"`
	HasReviewComments      bool                            `json:"has_review_comments"`
	Attachments            []v1.MessageAttachment          `json:"attachments"`
	ContextFiles           []v1.ContextFileMeta            `json:"context_files"`
	EntityReferences       []v1.EntityReference            `json:"entity_references"`
	PlanCommentRefs        []models.TaskPlanCommentRef     `json:"plan_comment_refs"`
	PreviewFeedbackRefs    []models.TaskPreviewFeedbackRef `json:"preview_feedback_refs"`
	RequirePrimarySession  bool                            `json:"require_primary_session"`
	ObservedTurnErrorStamp string                          `json:"observed_turn_error_stamp,omitempty"`
}

func addMessageRequestFingerprint(req wsAddMessageRequest) (string, error) {
	return plancomments.Fingerprint(addMessageReplayIdentity{
		BuiltinIntent: req.BuiltinIntent, TaskID: req.TaskID, TaskSessionID: req.TaskSessionID, Content: req.Content,
		AuthorID: req.AuthorID, Model: req.Model, PlanMode: req.PlanMode,
		HasReviewComments: req.HasReviewComments, Attachments: req.Attachments,
		ContextFiles: req.ContextFiles, EntityReferences: req.EntityReferences,
		PlanCommentRefs: req.PlanCommentRefs, PreviewFeedbackRefs: req.PreviewFeedbackRefs,
		RequirePrimarySession:  req.RequirePrimarySession,
		ObservedTurnErrorStamp: req.ObservedTurnErrorStamp,
	})
}

// wsAddMessage handles an incoming add-message WebSocket action, persisting the user message and dispatching the turn and orchestrator flow.
func (h *MessageHandlers) wsAddMessage(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsAddMessageRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if err := req.BuiltinIntent.Validate(); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	req.Content = strings.TrimSpace(req.Content)
	req.MessageID = strings.TrimSpace(req.MessageID)
	req.ObservedTurnErrorStamp = strings.TrimSpace(req.ObservedTurnErrorStamp)
	req.ClientMessageID = strings.TrimSpace(req.ClientMessageID)
	if req.ClientMessageID == "" {
		req.ClientMessageID = req.MessageID
	}

	if errMsg := validateAddMessageRequest(req); errMsg != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, errMsg, nil)
	}
	requestFingerprint, err := addMessageRequestFingerprint(req)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to identify message request", nil)
	}
	unlockMessageID := h.lockMessageID(req.ClientMessageID)
	defer unlockMessageID()

	// A response can be lost after the message is committed. Resolve a replay
	// before checking the live session state or running turn-start hooks so a
	// retry is a read, not a second prompt.
	if response, handled := h.addMessageReplayResponse(ctx, msg, req, requestFingerprint); handled {
		return response, nil
	}
	// Read before any wait or turn-start hook, so that a Stop issued after this
	// message arrived stays in force.
	req.queueResume = h.captureUserQueueResume(ctx, req.TaskSessionID)
	admissionCtx := ctx
	if len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0 {
		var releaseAdmission func()
		admissionCtx, releaseAdmission, err = h.service.AcquirePlanCommentAndMessageAdmission(
			ctx, req.TaskID, req.ClientMessageID,
		)
		if err != nil {
			h.logger.Error("failed to acquire plan comment message admission", zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to validate plan comments", nil)
		}
		defer releaseAdmission()
		// A competing process can commit the same caller ID while this request
		// waits for the task lease. Recheck before mutable task/turn hooks.
		if response, handled := h.addMessageReplayResponse(
			admissionCtx, msg, req, requestFingerprint,
		); handled {
			return response, nil
		}
	}
	if len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 && req.ClientMessageID != "" {
		var releaseMessageAdmission func()
		admissionCtx, releaseMessageAdmission, err = h.service.AcquireMessageAdmission(
			admissionCtx, req.ClientMessageID,
		)
		if err != nil {
			h.logger.Error("failed to acquire message admission", zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to validate message", nil)
		}
		defer releaseMessageAdmission()
		// The request may have waited behind the process that committed this ID.
		// Recheck before task state or workflow hooks can observe a replay.
		if response, handled := h.addMessageReplayResponse(
			admissionCtx, msg, req, requestFingerprint,
		); handled {
			return response, nil
		}
	}
	// Validate the task/session relationship before loading either mutable task
	// state or its description. Authorizing the two IDs independently would let
	// a mismatched request compose one task's brief for another task's session.
	if err := h.service.AuthorizeTaskSessionPromptAccess(admissionCtx, req.TaskID, req.TaskSessionID); err != nil {
		if service.IsForbidden(err) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Cannot send messages to this session", map[string]interface{}{"code": "message_not_accepted"})
		}
		if errors.Is(err, repoerrors.ErrTaskNotFound) || errors.Is(err, sql.ErrNoRows) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Task and session do not match", nil)
		}
		h.logger.Error("failed to authorize task and session", zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to authorize message", nil)
	}

	if err := h.service.CanonicalizeCommentFiles(admissionCtx, req.TaskID, req.Attachments); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Invalid comment files", nil)
	}
	if v1.HasCommentAttachments(req.Attachments) {
		if err := validateAttachments(req.Attachments); err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		}
	}

	// Check session state — may block the message or flag it as a create-start
	sessionResp, wsErr := h.checkSessionStateForMessage(ctx, msg, req.TaskSessionID)
	if wsErr != nil {
		return wsErr, nil
	}
	wasCreatedSession := sessionResp.Session.State == models.TaskSessionStateCreated
	if len(req.EntityReferences) > 0 {
		if sessionResp.Session.IsPassthrough || h.referenceValidator == nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Invalid entity references", nil)
		}
		references, err := h.referenceValidator.ValidateForSubmission(
			ctx,
			req.TaskSessionID,
			req.TaskID,
			req.EntityReferences,
		)
		if err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Invalid entity references", nil)
		}
		req.EntityReferences = references
	}
	if len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0 {
		if err := h.service.ValidateTaskFeedbackMessage(
			admissionCtx, req.TaskID, req.TaskSessionID, req.Content,
			req.PlanCommentRefs, req.PreviewFeedbackRefs,
			req.RequirePrimarySession, sessionResp.Session.State,
		); err != nil {
			if response := planCommentMessageError(msg, err); response != nil {
				return response, nil
			}
			h.logger.Error("failed to validate plan comment message", zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to validate plan comments", nil)
		}
	}
	if len(req.PreviewFeedbackRefs) > 0 {
		previewAttachments, err := h.service.PreviewFeedbackAttachments(
			admissionCtx, req.TaskID, req.PreviewFeedbackRefs,
		)
		if err != nil {
			if response := planCommentMessageError(msg, err); response != nil {
				return response, nil
			}
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Invalid preview feedback attachments", nil)
		}
		req.Attachments = append(req.Attachments, previewAttachments...)
		if err := validateAttachments(req.Attachments); err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		}
	}
	var planCommentAttachmentClaim *messagequeue.QueueAttachmentClaim
	if (len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0) && len(req.Attachments) > 0 {
		claim, err := h.service.PrepareMessageAttachmentClaim(ctx, req.TaskID, req.Attachments)
		if err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		}
		planCommentAttachmentClaim = &claim
	}

	// Transition task from REVIEW → IN_PROGRESS if needed
	task, err := h.ensureTaskInProgress(ctx, req.TaskID, req.TaskSessionID)
	if err != nil {
		h.logger.Error("failed to get task", zap.String("task_id", req.TaskID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to get task", nil)
	}

	var turnStartResult orchestrator.ProcessOnTurnStartResult

	// Run on_turn_start synchronously BEFORE wrapping the prompt with the
	// Kandev MCP system block. A workflow step transition fired by
	// on_turn_start changes which step's `auto_advance_requires_signal`
	// applies — running the wrap first would bake in the previous step's
	// flag and either hide or expose `step_complete_kandev` on the wrong
	// first turn. dispatchPromptAsync no longer calls ProcessOnTurnStart;
	// it forwards the (now correctly-wrapped) prompt to the agent.
	if h.orchestrator != nil {
		submittedSessionID := req.TaskSessionID
		var turnStartErr error
		turnStartResult, turnStartErr = h.orchestrator.ProcessOnTurnStart(ctx, req.TaskID, req.TaskSessionID)
		if turnStartErr != nil {
			h.logger.Warn("failed to process on_turn_start",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.TaskSessionID),
				zap.Error(turnStartErr))
		}
		var err error
		sessionResp, err = h.resolveSessionAfterTurnStart(ctx, req.TaskID, req.TaskSessionID, sessionResp)
		if err != nil {
			h.logger.Warn("failed to resolve prompt session after on_turn_start",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.TaskSessionID),
				zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to resolve prompt session", nil)
		}
		if req.RequirePrimarySession && sessionResp.Session.ID != submittedSessionID {
			return planCommentMessageError(msg, &plancommenttx.PrimarySessionChangedError{
				SessionID: sessionResp.Session.ID,
				State:     sessionResp.Session.State,
			}), nil
		}
		if sessionResp.Session.ID != submittedSessionID {
			req.queueResume = h.captureUserQueueResume(ctx, sessionResp.Session.ID)
		}
		req.TaskSessionID = sessionResp.Session.ID
	}
	// A generating RUNNING session is normally blocked here. When mid-turn
	// steering is enabled and this session's agent advertised the capability,
	// deliver the message into the running turn instead of blocking. Flag-off or
	// an unadvertised agent leaves this false, so behavior is unchanged.
	steer := h.orchestrator != nil &&
		h.orchestrator.SteerEligible(sessionResp.Session.ID, sessionResp.Session.State)
	if !steer {
		if wsErr := h.errorForBlockedMessageSession(msg, sessionResp.Session.ID, sessionResp.Session.State); wsErr != nil {
			return wsErr, nil
		}
	}
	isCreatedSession := sessionResp.Session.State == models.TaskSessionStateCreated
	startCreatedSession := isCreatedSession || wasCreatedSession

	ctx, err = builtinintent.PrepareRequest(ctx, h.orchestrator, req.TaskID, req.TaskSessionID, req.BuiltinIntent)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}

	// Build metadata with attachments, plan mode, review comments, and context files
	meta := orchestrator.NewUserMessageMeta().
		WithBuiltinIntent(req.BuiltinIntent).
		WithPlanMode(req.PlanMode).
		WithReviewComments(req.HasReviewComments).
		WithAttachments(req.Attachments).
		WithContextFiles(req.ContextFiles).
		WithEntityReferences(req.EntityReferences)

	// The first prompt on a new or eager Quick Chat session is the kanban "type
	// in chat to start the agent" path. Wrap with the Kandev MCP system block before persisting
	// so the DB row matches what the agent receives (and "Show formatted"
	// reveals it). The orchestrator's wrap in StartCreatedSession is
	// mode-aware and canonicalizing, so passing the wrapped content through
	// dispatchPromptAsync does not double-wrap downstream.
	// NOTE: req.Content is user-controlled. A
	// malicious or naive client could craft a body
	// containing a fake "<kandev-system>KANDEV MCP TOOLS</kandev-system>"
	// block and bypass server-side injection of the canonical task/session/
	// tool context. The injector replaces it with server-generated context here
	// and canonicalizes it again from server state downstream.
	// Passthrough sessions skip the wrap: the prompt is typed straight into
	// the agent CLI's TTY and the user sees it verbatim — they don't want a
	// wall of MCP-tool boilerplate prepended to "hello".
	preparedContent, trustedPromptContext, promptReferencesPrepared := h.prepareDirectPrompt(
		ctx, req.Content, sessionResp.Session.IsPassthrough,
	)
	req.promptReferencesPrepared = promptReferencesPrepared
	storedContent := preparedContent
	if len(req.PlanCommentRefs) > 0 {
		storedContent = plancomments.WithPlaceholder(storedContent)
	}
	// Resolve browser prompt definitions before appending the server-owned
	// entity block. The prompt sanitizer removes untrusted browser blocks and
	// must not consume the opening tag of this trusted context.
	storedContent = orchestrator.AppendEntityReferenceContext(storedContent, req.EntityReferences)
	configMode, _ := sessionResp.Session.Metadata["config_mode"].(bool)
	titleOwner := false
	hasMessageContent := req.Content != "" || len(req.Attachments) > 0 ||
		len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0
	// Comment-bearing messages already use the queue row as their durable
	// dispatch receipt; ordinary messages only take that path when capacity
	// refuses the new turn.
	atomicQueuedTaskFeedback := len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0
	initialTaskBriefEligible := eligibleForInitialTaskBrief(
		task, sessionResp, configMode, startCreatedSession, hasMessageContent,
	)
	if initialTaskBriefEligible && sessionResp.Session.State == models.TaskSessionStateWaitingForInput {
		hasPromptHistory, historyErr := h.service.HasUserPromptHistory(admissionCtx, req.TaskSessionID)
		if historyErr != nil {
			h.logger.Error("failed to check initial task brief prompt history",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.TaskSessionID),
				zap.Error(historyErr))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to check session prompt history", nil)
		}
		initialTaskBriefEligible = !hasPromptHistory
	}
	task, titleOwner, wsErr = h.resolveMessageTaskAndTitleOwner(
		ctx, msg, task, req.TaskID, req.TaskSessionID, configMode, startCreatedSession, hasMessageContent,
	)
	if wsErr != nil {
		return wsErr, nil
	}
	if (startCreatedSession || titleOwner || initialTaskBriefEligible) && hasMessageContent {
		ctx, err = h.prepareBuiltinMessageContext(ctx, req.TaskID, req.TaskSessionID)
		if err != nil {
			h.logger.Warn("failed to prepare built-in MCP prompt", zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to prepare built-in MCP tools", nil)
		}
		if profile := executor.PreparedMCPProfile(ctx, req.TaskID, req.TaskSessionID); profile != nil {
			req.builtinPackages = profile.BuiltinPackages
		}
	}
	if (startCreatedSession || titleOwner) && hasMessageContent {
		// The first prompt on a new or eager Quick Chat session is the kanban
		// "type in chat to start the agent" path. Wrap with the Kandev MCP
		// system block before persisting so the DB row matches what the agent
		// receives (and "Show formatted" reveals it).
		includeCanvasGuidance := false
		includeHomeCardGuidance := false
		canvasGuidanceResolved := false
		if task != nil && !task.IsFromOffice && !sessionResp.Session.IsPassthrough && !configMode {
			canvasGuidanceResolved = true
			var resolveErr error
			includeCanvasGuidance, resolveErr = h.resolveCanvasGuidance(ctx, req.TaskID, req.TaskSessionID)
			if resolveErr != nil {
				if errors.Is(resolveErr, orchestrator.ErrTaskSessionPairMismatch) {
					return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Task and session do not match", nil)
				}
				h.logger.Warn("failed to resolve canvas prompt capability; omitting optional guidance",
					zap.String("task_id", req.TaskID),
					zap.String("session_id", req.TaskSessionID),
					zap.Error(resolveErr))
				includeCanvasGuidance = false
			}
			includeHomeCardGuidance, resolveErr = h.resolveHomeCardGuidance(ctx, req.TaskID, req.TaskSessionID)
			if resolveErr != nil {
				if errors.Is(resolveErr, orchestrator.ErrTaskSessionPairMismatch) {
					return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Task and session do not match", nil)
				}
				h.logger.Warn("failed to resolve Home card prompt capability; omitting optional guidance",
					zap.String("task_id", req.TaskID),
					zap.String("session_id", req.TaskSessionID),
					zap.Error(resolveErr))
				includeHomeCardGuidance = false
			}
		}
		storedContent = h.injectMessageContext(
			ctx, req, sessionResp, task, configMode, startCreatedSession, titleOwner, includeCanvasGuidance,
			includeHomeCardGuidance, storedContent, trustedPromptContext,
		)
		req.canvasGuidanceResolved = canvasGuidanceResolved
		req.includeCanvasGuidance = includeCanvasGuidance
		req.includeHomeCardGuidance = includeHomeCardGuidance
	}
	if err := h.service.AdmitProjectWorkerChat(admissionCtx, req.TaskID); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), nil)
	}
	initialBriefRequest := req
	initialTaskBrief := h.prepareInitialTaskBriefCandidate(
		ctx, initialBriefRequest, sessionResp, task, configMode, startCreatedSession, titleOwner, hasMessageContent,
		initialTaskBriefEligible,
	)
	// Reserve the new turn before the request is acknowledged. A refusal turns
	// this ordinary message into durable pending input instead of starting a
	// warm runtime beyond the enabled ceiling. Steers deliver into an existing
	// admitted turn and are not new turns.
	capacityQueue := false
	var capacityReservation *orchestrator.MessageTurnReservation
	if h.orchestrator != nil && !atomicQueuedTaskFeedback && !turnStartResult.Queued && !steer {
		if reserver, ok := h.orchestrator.(messageTurnCapacityReserver); ok {
			var admitted bool
			capacityReservation, admitted = reserver.ReserveMessageTurn(
				ctx, req.TaskID, req.TaskSessionID, sessionResp.Session.QueueIncarnationID,
			)
			capacityQueue = !admitted
		}
	}
	if capacityQueue && initialTaskBrief != nil {
		// The queue transaction used for capacity admission does not select an
		// initial-brief candidate. Preserve its composed first prompt in the
		// message content instead of dropping the brief.
		storedContent = initialTaskBrief.Content
		trustedPromptContext = initialTaskBrief.PromptReferenceContext
		initialTaskBrief = nil
	}
	reservationTransferred := false
	if capacityReservation != nil {
		defer func() {
			if !reservationTransferred {
				capacityReservation.Release()
			}
		}()
	}
	req.Content = storedContent
	if planCommentAttachmentClaim == nil {
		err = h.service.ClaimMessageAttachments(ctx, req.TaskID, req.TaskSessionID, req.Attachments)
		if err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		}
	}

	messageMetadata := meta.ToMap()
	if req.ClientMessageID != "" {
		if messageMetadata == nil {
			messageMetadata = make(map[string]interface{})
		}
		messageMetadata[plancomments.MetadataClientMessageFingerprint] = requestFingerprint
	}
	createRequest := &service.CreateMessageRequest{
		TaskSessionID:         req.TaskSessionID,
		TaskID:                req.TaskID,
		Content:               storedContent,
		AuthorType:            string(models.MessageAuthorUser),
		AuthorID:              req.AuthorID,
		Metadata:              messageMetadata,
		PlanCommentRefs:       req.PlanCommentRefs,
		PreviewFeedbackRefs:   req.PreviewFeedbackRefs,
		RequirePrimarySession: req.RequirePrimarySession,
		ExpectedSessionState:  sessionResp.Session.State,
		AttachmentClaim:       planCommentAttachmentClaim,
		InitialTaskBrief:      initialTaskBrief,
	}
	var message *models.Message
	// Every comment-bearing message uses the queue row as a durable dispatch
	// receipt. Promptable sessions drain it immediately; workflow waits and
	// process restarts retain the same caller-owned delivery identity.
	var queuedCoordinator AtomicQueuedPromptCoordinator
	if atomicQueuedTaskFeedback {
		var ok bool
		queuedCoordinator, ok = h.orchestrator.(AtomicQueuedPromptCoordinator)
		if !ok {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Queued prompt admission is unavailable", nil)
		}
	}
	var initialBriefCoordinator initialTaskBriefDispatchCoordinator
	if h.orchestrator != nil {
		initialBriefCoordinator, _ = h.orchestrator.(initialTaskBriefDispatchCoordinator)
	}
	initialBriefDispatchMarked := false
	queueBehindInitialBriefDispatch := false
	defer func() {
		if initialBriefDispatchMarked && initialBriefCoordinator != nil {
			initialBriefCoordinator.CompleteInitialTaskBriefDispatch(ctx, req.TaskID, req.TaskSessionID)
		}
	}()
	queuedMessageCreated := false
	createMessage := func(messageCtx context.Context) (*models.Message, error) {
		if capacityQueue {
			capacityMessageID := req.ClientMessageID
			if capacityMessageID == "" {
				capacityMessageID = uuid.NewString()
			}
			queueMetadata := meta.ToMap()
			if queueMetadata == nil {
				queueMetadata = make(map[string]interface{})
			}
			queueMetadata["user_message_recorded"] = true
			queueMetadata[messagequeue.MetadataDurableTranscriptMessageID] = capacityMessageID
			queueMetadata[messagequeue.MetadataAdmissionReason] = messagequeue.AdmissionReasonSessionCapacity
			queueMetadata[orchestrator.MetaKeyTurnStartAlreadyProcessed] = true
			queued := &messagequeue.QueuedMessage{
				ID: capacityMessageID, SessionID: req.TaskSessionID, TaskID: req.TaskID,
				Content: storedContent, Model: req.Model, PlanMode: req.PlanMode,
				Attachments: queuedMessageAttachments(req.Attachments), Metadata: queueMetadata,
				QueuedBy: messagequeue.QueuedByUser, ResumeStopID: req.queueResume.StopID,
			}
			maxPerSession := messagequeue.DefaultMaxPerSession
			if coordinator, ok := h.orchestrator.(AtomicQueuedPromptCoordinator); ok {
				maxPerSession = coordinator.MaxQueuedPromptsPerSession()
			}
			createdMessage, created, createErr := h.service.CreateQueuedMessageOnce(
				messageCtx, capacityMessageID, createRequest, queued, maxPerSession,
			)
			queuedMessageCreated = created
			return createdMessage, createErr
		}
		if atomicQueuedTaskFeedback {
			queueMetadata := make(map[string]interface{}, len(createRequest.Metadata)+1)
			for key, value := range createRequest.Metadata {
				queueMetadata[key] = value
			}
			queueMetadata["user_message_recorded"] = true
			queueMetadata[messagequeue.MetadataDurableTranscriptMessageID] = req.ClientMessageID
			queueMetadata[orchestrator.MetaKeyTurnStartAlreadyProcessed] = true
			queued := &messagequeue.QueuedMessage{
				ID: req.ClientMessageID, SessionID: req.TaskSessionID, TaskID: req.TaskID,
				Content: storedContent, Model: req.Model, PlanMode: req.PlanMode,
				Attachments: queuedMessageAttachments(req.Attachments), Metadata: queueMetadata,
				QueuedBy: messagequeue.QueuedByUser, ResumeStopID: req.queueResume.StopID,
			}
			createdMessage, created, createErr := h.service.CreateQueuedMessageIdempotent(
				messageCtx, req.ClientMessageID, createRequest, queued, queuedCoordinator.MaxQueuedPromptsPerSession(),
			)
			queuedMessageCreated = created
			return createdMessage, createErr
		}
		if req.ClientMessageID != "" {
			return h.service.CreateMessageIdempotent(messageCtx, req.ClientMessageID, createRequest)
		}
		return h.service.CreateMessage(messageCtx, createRequest)
	}
	for refreshAttempt := 0; ; refreshAttempt++ {
		createAndTrackInitialBrief := func(messageCtx context.Context) error {
			ownerPending := initialBriefCoordinator != nil &&
				initialBriefCoordinator.InitialTaskBriefDispatchPending(req.TaskSessionID)
			message, err = createMessage(messageCtx)
			if err == nil && message != nil {
				selectedInitialBrief := initialTaskBrief != nil && initialTaskBrief.Selected &&
					message.PromptIndex == 1 && message.Content == initialTaskBrief.Content
				if ownerPending && !selectedInitialBrief {
					queueBehindInitialBriefDispatch = true
				}
				if selectedInitialBrief && !turnStartResult.Queued &&
					!atomicQueuedTaskFeedback && initialBriefCoordinator != nil {
					initialBriefCoordinator.MarkInitialTaskBriefDispatchPending(req.TaskSessionID)
					initialBriefDispatchMarked = true
					req.initialTaskBriefDispatchPending = true
				}
			}
			return err
		}
		if initialBriefCoordinator != nil {
			err = initialBriefCoordinator.WithInitialTaskBriefAdmission(
				admissionCtx, req.TaskSessionID, createAndTrackInitialBrief,
			)
		} else {
			err = createAndTrackInitialBrief(admissionCtx)
		}
		if !errors.Is(err, repoerrors.ErrInitialTaskBriefStale) || initialTaskBrief == nil || refreshAttempt > 0 {
			break
		}
		// The repository owns the final description snapshot. If it changed after
		// preparation, rebuild only this candidate and retry admission. Turn-start
		// and title ownership already ran for this accepted request and must not run
		// again while the candidate catches up with the current task description.
		freshTask, refreshErr := h.service.GetTask(admissionCtx, req.TaskID)
		if refreshErr != nil {
			err = fmt.Errorf("refresh task for initial brief admission: %w", refreshErr)
			break
		}
		task = freshTask
		initialTaskBrief = h.prepareInitialTaskBriefCandidate(
			admissionCtx, initialBriefRequest, sessionResp, task, configMode, startCreatedSession, titleOwner, hasMessageContent,
			initialTaskBriefEligible,
		)
		createRequest.InitialTaskBrief = initialTaskBrief
	}
	if err != nil {
		if response := planCommentMessageError(msg, err); response != nil {
			return response, nil
		}
		if errors.Is(err, messagequeue.ErrQueueFull) {
			return ws.NewError(msg.ID, msg.Action, messagequeue.QueueFullErrorCode, "Queue is full", nil)
		}
		if errors.Is(err, messagequeue.ErrQueueIDConflict) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "client_message_id is already used", nil)
		}
		h.logger.Error("failed to create message", zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to create message", nil)
	}
	if queuedMessageCreated {
		h.finishUserQueueAdmission(ctx, req.TaskSessionID, req.queueResume)
	}
	// Queue notification must run outside the session admission gate.
	if atomicQueuedTaskFeedback && (createRequest.InitialTaskBrief == nil ||
		createRequest.InitialTaskBrief.Selected || message.PromptIndex == 1) {
		queuedCoordinator.NotifyQueuedUserPrompt(ctx, req.TaskID, req.TaskSessionID)
	}
	req.Content = message.Content
	req.deliverySubmissionID = message.ID
	initialTaskBriefQueued := (initialTaskBrief != nil && !initialTaskBrief.Selected) || queueBehindInitialBriefDispatch
	// An idempotent create can return a row committed by another process, so
	// the candidate pointer is not necessarily the object that selected the
	// first slot. Recover that result from the committed row before deciding who
	// owns created-session launch.
	if initialTaskBriefQueued && initialTaskBrief != nil && message.PromptIndex == 1 && message.Content == initialTaskBrief.Content {
		initialTaskBrief.Selected = true
		initialTaskBriefQueued = false
	}
	if initialTaskBrief != nil && initialTaskBrief.Selected {
		req.initialTaskBriefSelected = true
		trustedPromptContext = initialTaskBrief.PromptReferenceContext
		promptReferencesPrepared = initialTaskBrief.PromptReferencesPrepared
		req.promptReferencesPrepared = promptReferencesPrepared
	}
	if initialTaskBriefQueued && !capacityQueue && h.orchestrator != nil && !atomicQueuedTaskFeedback {
		queueMetadata := meta.ToMap()
		if queueMetadata == nil {
			queueMetadata = make(map[string]interface{})
		}
		queueMetadata[orchestrator.MetaKeyTurnStartAlreadyProcessed] = true
		queueMetadata[orchestrator.MetaKeyInitialTaskBriefDispatchPending] = true
		if err := h.queueComposerPrompt(
			ctx,
			req.TaskID,
			req.TaskSessionID,
			req.Content,
			req.Model,
			req.PlanMode,
			req.Attachments,
			queueMetadata,
			true,
			req.queueResume,
		); err != nil {
			h.logger.Warn("failed to queue competing initial task brief prompt",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.TaskSessionID),
				zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to queue prompt", nil)
		}
	} else if turnStartResult.Queued && !atomicQueuedTaskFeedback {
		if err := h.queueComposerPrompt(
			ctx,
			req.TaskID,
			req.TaskSessionID,
			req.Content,
			req.Model,
			req.PlanMode,
			req.Attachments,
			meta.ToMap(),
			true,
			req.queueResume,
		); err != nil {
			h.logger.Warn("failed to queue prompt until workflow promotion",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.TaskSessionID),
				zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to queue prompt", nil)
		}
	}

	turnErrorAckFailed := h.acknowledgeObservedTurnError(ctx, req)
	apiMsg := message.ToAPI()
	apiMsg.TurnErrorAcknowledgementFailed = turnErrorAckFailed
	response, err := ws.NewResponse(msg.ID, msg.Action, apiMsg)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to encode response", nil)
	}

	// Auto-forward every accepted message as a prompt to the running agent when
	// an orchestrator is available. This runs async so the WS request can
	// respond immediately. Plan mode changes the execution prompt and agent
	// behavior; it does not make message.add a record-only operation.
	if capacityQueue {
		if registrar, ok := h.orchestrator.(messageCapacityWaitRegistrar); ok {
			registrar.RegisterMessageCapacityWait(ctx, req.TaskID, req.TaskSessionID, req.ClientMessageID)
		}
	} else if h.orchestrator != nil && !turnStartResult.Queued && !atomicQueuedTaskFeedback && !initialTaskBriefQueued {
		dispatchCtx := ctx
		if capacityReservation != nil {
			dispatchCtx = capacityReservation.Context(ctx)
			reservationTransferred = true
		}
		h.dispatchPromptAsync(
			dispatchCtx, req, sessionResp.Session.AgentProfileID, startCreatedSession, steer, trustedPromptContext,
			capacityReservation,
		)
		// The async delivery now owns completion of the selected first dispatch.
		initialBriefDispatchMarked = false
	}

	return response, nil
}

// acknowledgeObservedTurnError retires the exact task attention the client had
// rendered for this session. An acknowledgement failure never rejects the
// already-accepted prompt and never resends it.
func (h *MessageHandlers) acknowledgeObservedTurnError(ctx context.Context, req wsAddMessageRequest) bool {
	if h.service == nil || req.ObservedTurnErrorStamp == "" {
		return false
	}
	if err := h.service.AcknowledgeTaskTurnError(
		ctx, req.TaskID, req.TaskSessionID, req.ObservedTurnErrorStamp,
	); err != nil {
		h.logger.Warn("failed to acknowledge observed task turn error",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.TaskSessionID),
			zap.Error(err))
		return true
	}
	return false
}

func (h *MessageHandlers) addMessageReplayResponse(
	ctx context.Context,
	msg *ws.Message,
	req wsAddMessageRequest,
	requestFingerprint string,
) (*ws.Message, bool) {
	if req.ClientMessageID == "" {
		return nil, false
	}
	existing, err := h.service.GetMessageWithPromptIndex(ctx, req.ClientMessageID)
	switch {
	case err == nil && existing != nil:
		if addMessageReplayConflicts(existing, req, requestFingerprint) {
			response, _ := ws.NewError(
				msg.ID, msg.Action, ws.ErrorCodeValidation, "client_message_id is already used", nil,
			)
			return response, true
		}
		if authErr := h.service.AuthorizeSessionPromptAccess(ctx, existing.TaskSessionID); authErr != nil {
			if service.IsForbidden(authErr) {
				response, _ := ws.NewError(
					msg.ID, msg.Action, ws.ErrorCodeForbidden, "Cannot send messages to this session", nil,
				)
				return response, true
			}
			response, _ := ws.NewError(
				msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to authorize message", nil,
			)
			return response, true
		}
		// A replay may be the first process that survives long enough to kick
		// the atomically persisted delivery receipt. Notification is idempotent:
		// an acknowledged receipt makes this a no-op.
		if len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0 {
			if coordinator, ok := h.orchestrator.(AtomicQueuedPromptCoordinator); ok {
				coordinator.NotifyQueuedUserPrompt(ctx, existing.TaskID, existing.TaskSessionID)
			}
		}
		response, responseErr := ws.NewResponse(msg.ID, msg.Action, existing.ToAPI())
		if responseErr != nil {
			response, _ = ws.NewError(
				msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to encode response", nil,
			)
		}
		return response, true
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		h.logger.Error(
			"failed to check idempotent message",
			zap.String("message_id", req.ClientMessageID), zap.Error(err),
		)
		response, _ := ws.NewError(
			msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to check message", nil,
		)
		return response, true
	default:
		return nil, false
	}
}

func addMessageReplayConflicts(
	existing *models.Message,
	req wsAddMessageRequest,
	requestFingerprint string,
) bool {
	// A turn-start hook can switch the primary before persistence, so an exact
	// retry remains bound to the authorized task rather than the old session ID.
	if (existing.TaskID != "" && existing.TaskID != req.TaskID) ||
		existing.AuthorType != models.MessageAuthorUser {
		return true
	}
	storedFingerprint, _ := existing.Metadata[plancomments.MetadataClientMessageFingerprint].(string)
	return (storedFingerprint != "" && storedFingerprint != requestFingerprint) ||
		(storedFingerprint == "" && (len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0)) ||
		!plancomments.MetadataRefsMatch(existing.Metadata, req.PlanCommentRefs) ||
		!previewfeedback.MetadataRefsMatch(existing.Metadata, req.PreviewFeedbackRefs)
}

// lockMessageID serializes acceptance for one caller-owned message ID. The
// database primary key still closes races across process boundaries, but this
// gate keeps same-process retries from running mutable session hooks twice
// before the first insert commits.
func (h *MessageHandlers) lockMessageID(id string) func() {
	if id == "" {
		return func() {}
	}

	h.messageIDMu.Lock()
	if h.messageIDGates == nil {
		h.messageIDGates = make(map[string]*messageIDGate)
	}
	gate := h.messageIDGates[id]
	if gate == nil {
		gate = &messageIDGate{}
		h.messageIDGates[id] = gate
	}
	gate.refs++
	h.messageIDMu.Unlock()

	gate.mu.Lock()
	return func() {
		gate.mu.Unlock()
		h.messageIDMu.Lock()
		gate.refs--
		if gate.refs == 0 && h.messageIDGates[id] == gate {
			delete(h.messageIDGates, id)
		}
		h.messageIDMu.Unlock()
	}
}

func (h *MessageHandlers) resolveSessionAfterTurnStart(
	ctx context.Context,
	taskID, submittedSessionID string,
	current *dto.GetTaskSessionResponse,
) (*dto.GetTaskSessionResponse, error) {
	if current.Session.ID == "" {
		return nil, errors.New("submitted session response missing session id")
	}
	reloaded, err := h.service.GetTaskSession(ctx, submittedSessionID)
	if err != nil {
		h.logger.Warn("failed to reload session after on_turn_start",
			zap.String("task_id", taskID),
			zap.String("session_id", submittedSessionID),
			zap.Error(err))
		return nil, errors.New("failed to reload submitted session after on_turn_start")
	}
	if reloaded.State != models.TaskSessionStateCompleted {
		sessionDTO := dto.FromTaskSession(reloaded)
		dto.EnrichCancellationPending(&sessionDTO, h.cancellationPending)
		dto.EnrichParkedProjection(&sessionDTO, h.parkedProjection)
		h.enrichWorkspaceRecovery(ctx, reloaded, &sessionDTO)
		return &dto.GetTaskSessionResponse{Session: sessionDTO}, nil
	}
	if reloaded.IsAdHoc() {
		return nil, errors.New("submitted auxiliary session completed during on_turn_start")
	}
	primary, err := h.service.GetPrimarySession(ctx, taskID)
	if err != nil || primary == nil || primary.IsAdHoc() {
		if err != nil {
			h.logger.Warn("failed to load primary session after on_turn_start switch",
				zap.String("task_id", taskID),
				zap.String("session_id", submittedSessionID),
				zap.Error(err))
		}
		return nil, errors.New("submitted session completed during on_turn_start without replacement primary session")
	}
	if primary.ID == submittedSessionID {
		return nil, errors.New("submitted session completed during on_turn_start but remains primary")
	}
	sessionDTO := dto.FromTaskSession(primary)
	dto.EnrichCancellationPending(&sessionDTO, h.cancellationPending)
	dto.EnrichParkedProjection(&sessionDTO, h.parkedProjection)
	h.enrichWorkspaceRecovery(ctx, primary, &sessionDTO)
	return &dto.GetTaskSessionResponse{Session: sessionDTO}, nil
}

func (h *MessageHandlers) enrichWorkspaceRecovery(
	ctx context.Context,
	session *models.TaskSession,
	projection *dto.TaskSessionDTO,
) {
	if h == nil || h.service == nil || session == nil || session.TaskEnvironmentID == "" {
		return
	}
	operation, runnerLive, err := h.service.WorkspaceRecoveryProjection(ctx, session.TaskEnvironmentID)
	if err != nil {
		h.logger.Warn("get task session workspace recovery projection failed",
			zap.String("session_id", session.ID), zap.Error(err))
		return
	}
	dto.EnrichWorkspaceRecovery(projection, operation, runnerLive)
}

func (h *MessageHandlers) errorForBlockedMessageSession(msg *ws.Message, sessionID string, state models.TaskSessionState) *ws.Message {
	switch state {
	case models.TaskSessionStateRunning:
		if h.orchestrator != nil &&
			h.orchestrator.ForegroundActivity(sessionID) == v1.ForegroundActivityBackground {
			return nil
		}
		wsErr, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Agent is currently processing. Please wait for the current operation to complete.", nil)
		return wsErr
	case models.TaskSessionStateFailed, models.TaskSessionStateCancelled, models.TaskSessionStateCompleted:
		wsErr, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Session has ended. Please create a new session to continue.", nil)
		return wsErr
	default:
		return nil
	}
}

const maxMessageContentBytes = plancomments.MaxRenderedPromptBytes

// validateAddMessageRequest returns a non-empty error string if the request is invalid.
func validateAddMessageRequest(req wsAddMessageRequest) string {
	if len(req.Content) > maxMessageContentBytes {
		return "content is too long"
	}
	if req.TaskSessionID == "" {
		return "session_id is required"
	}
	if req.TaskID == "" {
		return "task_id is required"
	}
	// Content can be empty if there are attachments (image-only messages)
	if req.Content == "" && len(req.Attachments) == 0 && len(req.PlanCommentRefs) == 0 && len(req.PreviewFeedbackRefs) == 0 {
		return "content or attachments are required"
	}
	seenPlanComments := make(map[string]struct{}, len(req.PlanCommentRefs))
	for _, ref := range req.PlanCommentRefs {
		if ref.ID == "" || ref.Version <= 0 {
			return "plan_comment_refs are invalid"
		}
		if _, duplicate := seenPlanComments[ref.ID]; duplicate {
			return "plan_comment_refs contain duplicates"
		}
		seenPlanComments[ref.ID] = struct{}{}
	}
	seenPreviewFeedback := make(map[string]struct{}, len(req.PreviewFeedbackRefs))
	for _, ref := range req.PreviewFeedbackRefs {
		if ref.ID == "" || ref.Version <= 0 {
			return "preview_feedback_refs are invalid"
		}
		if _, duplicate := seenPreviewFeedback[ref.ID]; duplicate {
			return "preview_feedback_refs contain duplicates"
		}
		seenPreviewFeedback[ref.ID] = struct{}{}
	}
	if len(req.ClientMessageID) > 128 {
		return "client_message_id is too long"
	}
	if strings.HasPrefix(req.ClientMessageID, models.WorkflowReviewNoChangesMessageIDPrefix) ||
		strings.HasPrefix(req.ClientMessageID, models.WorkflowReplacementAttachFailedMessageIDPrefix) {
		return "client_message_id uses a reserved prefix"
	}
	if (len(req.PlanCommentRefs) > 0 || len(req.PreviewFeedbackRefs) > 0) && req.ClientMessageID == "" {
		return "client_message_id is required with task feedback"
	}
	if len(req.PlanCommentRefs) > 0 && plancomments.ContainsReservedPlaceholder(req.Content) {
		return "content contains a reserved plan comment marker"
	}
	if err := v1.ValidateCommentAttachments(req.Content, req.Attachments); err != nil {
		return err.Error()
	}
	if err := validateAttachments(req.Attachments); err != nil {
		return err.Error()
	}
	return ""
}

func queuedMessageAttachments(attachments []v1.MessageAttachment) []messagequeue.MessageAttachment {
	if len(attachments) == 0 {
		return nil
	}
	queued := make([]messagequeue.MessageAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		queued = append(queued, messagequeue.MessageAttachment{
			Type: attachment.Type, AttachmentID: attachment.AttachmentID, Data: attachment.Data,
			CommentID: attachment.CommentID,
			MimeType:  attachment.MimeType, Name: attachment.Name, SizeBytes: attachment.SizeBytes,
			DeliveryMode: attachment.DeliveryMode,
		})
	}
	return queued
}

func planCommentMessageError(msg *ws.Message, err error) *ws.Message {
	if validation := planws.CommentAttachmentValidationMessage(err); validation != "" {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, validation, nil)
		return response
	}
	if errors.Is(err, plancomments.ErrRenderedTooLarge) || errors.Is(err, previewfeedback.ErrPromptTooLarge) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Rendered message content is too long", nil)
		return response
	}
	var previewChanged *previewfeedbacktx.FeedbackChangedError
	if errors.As(err, &previewChanged) {
		details := map[string]interface{}{}
		if previewChanged.Snapshot != nil {
			details["snapshot"] = dto.TaskPreviewFeedbackSnapshotFromModel(previewChanged.Snapshot)
		}
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodePreviewFeedbackChanged,
			"Task preview feedback changed", details)
		return response
	}
	var commentsChanged *plancommenttx.CommentsChangedError
	if errors.As(err, &commentsChanged) {
		details := map[string]interface{}{}
		if commentsChanged.Snapshot != nil {
			details["snapshot"] = dto.TaskPlanCommentSnapshotFromModel(commentsChanged.Snapshot)
		}
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodePlanCommentsChanged, "Task plan comments changed", details)
		return response
	}
	var primaryChanged *plancommenttx.PrimarySessionChangedError
	if errors.As(err, &primaryChanged) {
		details := map[string]interface{}{
			"primary_session_id":    nil,
			"primary_session_state": nil,
		}
		if primaryChanged.SessionID != "" {
			details["primary_session_id"] = primaryChanged.SessionID
			details["primary_session_state"] = primaryChanged.State
		}
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodePrimarySessionChanged, "Primary session changed", details)
		return response
	}
	if errors.Is(err, repoerrors.ErrTaskSessionMismatch) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Session does not belong to task", nil)
		return response
	}
	var unavailable *plancommenttx.SessionUnavailableError
	if errors.As(err, &unavailable) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation,
			"Session is no longer available for input", map[string]interface{}{
				messageFieldSessionID: unavailable.SessionID, "session_state": unavailable.State,
			})
		return response
	}
	if errors.Is(err, service.ErrMessageIDConflict) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "client_message_id is already used", nil)
		return response
	}
	if errors.Is(err, messagequeue.ErrTaskInactive) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Task is no longer active", nil)
		return response
	}
	return nil
}

// checkSessionStateForMessage loads the session and returns an error WS message if the
// session is in a state that blocks new messages (running, failed, cancelled).
func (h *MessageHandlers) checkSessionStateForMessage(ctx context.Context, msg *ws.Message, sessionID string) (*dto.GetTaskSessionResponse, *ws.Message) {
	session, err := h.service.GetTaskSession(ctx, sessionID)
	if err != nil {
		h.logger.Error("failed to get task session", zap.String("session_id", sessionID), zap.Error(err))
		wsErr, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to get task session", nil)
		return nil, wsErr
	}
	sessionDTO := dto.FromTaskSession(session)
	dto.EnrichCancellationPending(&sessionDTO, h.cancellationPending)
	dto.EnrichParkedProjection(&sessionDTO, h.parkedProjection)
	h.enrichWorkspaceRecovery(ctx, session, &sessionDTO)
	resp := &dto.GetTaskSessionResponse{Session: sessionDTO}
	// A steer-eligible generating RUNNING session must pass this first guard:
	// otherwise the busy error is returned here, before the steer branch in
	// wsAddMessage is ever reached, and the message is rejected instead of
	// delivered into the running turn. The steer branch there re-checks
	// eligibility (after on_turn_start) and remains the authoritative decision;
	// this only widens the first gate for the sessions steering targets. Every
	// other blocked state is unchanged.
	if h.orchestrator != nil &&
		sessionDTO.State == models.TaskSessionStateRunning &&
		h.orchestrator.SteerEligible(sessionID, sessionDTO.State) {
		return resp, nil
	}
	if wsErr := h.errorForBlockedMessageSession(msg, sessionID, sessionDTO.State); wsErr != nil {
		if sessionDTO.State == models.TaskSessionStateRunning {
			h.logBlockedRunningSession(sessionID, sessionDTO.State)
		}
		return nil, wsErr
	}
	return resp, nil
}

func (h *MessageHandlers) logBlockedRunningSession(sessionID string, state models.TaskSessionState) {
	h.logger.Warn("rejected message submission while agent is busy",
		zap.String("session_id", sessionID),
		zap.String("session_state", string(state)))
}

// ensureTaskInProgress fetches the task and transitions it from REVIEW to
// IN_PROGRESS if needed. A task whose automatic destination is still waiting
// for session capacity remains in Scheduling until real work starts.
// The fetched task is returned so message context injection can reuse the same
// snapshot instead of issuing another repository lookup.
//
//nolint:cyclop,gocognit,nestif // REVIEW reconciliation keeps queue and task CAS checks together.
func (h *MessageHandlers) ensureTaskInProgress(ctx context.Context, taskID, sessionID string) (*models.Task, error) {
	task, err := h.service.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task.State != v1.TaskStateReview {
		return task, nil
	}
	if task, keptQueued, err := h.reconcileQueuedMessageTask(ctx, task, taskID, sessionID); err != nil {
		return nil, err
	} else if keptQueued {
		return task, nil
	}
	if _, err := h.service.UpdateTaskState(ctx, taskID, v1.TaskStateInProgress); err != nil {
		h.logger.Error("failed to transition task from REVIEW to IN_PROGRESS",
			zap.String("task_id", taskID),
			zap.Error(err))
	} else {
		h.logger.Info("task transitioned from REVIEW to IN_PROGRESS",
			zap.String("task_id", taskID))
	}
	return task, nil
}

//nolint:cyclop,gocognit,nestif // Queue reconciliation keeps the read/compare/CAS fence in one transaction-shaped helper.
func (h *MessageHandlers) reconcileQueuedMessageTask(
	ctx context.Context,
	task *models.Task,
	taskID, sessionID string,
) (*models.Task, bool, error) {
	// A REVIEW task can still own an automatic launch that is waiting for
	// capacity. Read that queue for every message path, including callers that
	// do not provide a session id. A repository failure is uncertainty, not an
	// absence, so state must remain unchanged and the error must be returned.
	deferral, queued, err := h.service.ReadCeilingDeferredLaunch(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	if !queued {
		return task, false, nil
	}
	queuedSessionID := models.CeilingDeferralSessionID(task, deferral)
	if queuedSessionID == "" {
		return task, true, nil
	}
	// A caller targeting another session is an explicit message to that
	// session. It must not claim or preserve a different queued destination.
	if sessionID != "" && sessionID != queuedSessionID {
		return task, false, nil
	}
	if !models.CeilingDeferralTargetsSession(task, deferral, queuedSessionID) {
		return task, true, nil
	}
	queuedSession, err := h.service.GetTaskSession(ctx, queuedSessionID)
	if err != nil {
		return nil, false, err
	}
	if queuedSession == nil || queuedSession.TaskID != taskID {
		return task, true, nil
	}
	if queuedSession.State != models.TaskSessionStateCreated {
		return task, false, nil
	}

	// Re-read the queue and route immediately before the state CAS. A successor
	// entry must not inherit the old destination's repair.
	latestDeferral, latestQueued, err := h.service.ReadCeilingDeferredLaunch(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	if !latestQueued {
		return task, false, nil
	}
	sameEntry, err := models.CeilingDeferralsEquivalentForAdmission(deferral, latestDeferral)
	if err != nil {
		return task, true, nil
	}
	latestTask, err := h.service.GetTask(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	latestSessionID := models.CeilingDeferralSessionID(latestTask, latestDeferral)
	if !sameEntry || latestSessionID != queuedSessionID ||
		!models.CeilingDeferralTargetsSession(latestTask, latestDeferral, queuedSessionID) {
		return task, true, nil
	}
	task = latestTask
	latestSession, err := h.service.GetTaskSession(ctx, queuedSessionID)
	if err != nil {
		return nil, false, err
	}
	if latestSession == nil || latestSession.TaskID != taskID {
		return task, true, nil
	}
	if latestSession.State != models.TaskSessionStateCreated {
		return task, false, nil
	}

	h.logger.Info("keeping task in Scheduling while message targets a capacity-deferred session",
		zap.String("task_id", taskID), zap.String("session_id", queuedSessionID))
	updated, err := h.service.UpdateTaskStateIfCurrentIn(
		ctx, taskID, v1.TaskStateScheduling, []v1.TaskState{v1.TaskStateReview},
	)
	if err != nil {
		return nil, false, err
	}
	if updated {
		task.State = v1.TaskStateScheduling
	}
	return task, true, nil
}

// dispatchPromptAsync forwards the message to the agent as a prompt in a
// background goroutine. The caller (wsAddMessage) is responsible for running
// on_turn_start synchronously BEFORE wrapping the prompt, so this function
// only handles the agent-facing dispatch.
func (h *MessageHandlers) dispatchPromptAsync(
	ctx context.Context,
	req wsAddMessageRequest,
	agentProfileID string,
	isCreatedSession, steer bool,
	trustedPromptContext string,
	capacityReservation *orchestrator.MessageTurnReservation,
) {
	taskID := req.TaskID
	sessionID := req.TaskSessionID
	content := req.Content
	model := req.Model
	planMode := req.PlanMode
	attachments := req.Attachments
	go func() {
		promptCtx := context.WithoutCancel(ctx)
		if capacityReservation != nil {
			// A start path that never reaches promptTask must still return its
			// reserved slot after the session is counted or the launch fails.
			defer capacityReservation.Release()
		}
		if req.initialTaskBriefDispatchPending {
			if coordinator, ok := h.orchestrator.(initialTaskBriefDispatchCoordinator); ok {
				defer coordinator.CompleteInitialTaskBriefDispatch(promptCtx, taskID, sessionID)
			}
		}
		if steer {
			h.forwardMessageAsSteer(
				promptCtx, taskID, sessionID, content, model, planMode, attachments, req.deliverySubmissionID, req.queueResume,
			)
			return
		}
		h.forwardMessageAsPrompt(
			promptCtx, taskID, sessionID, agentProfileID,
			content, model, planMode, attachments, req.EntityReferences, isCreatedSession,
			trustedPromptContext, canvasGuidanceProjection{
				resolved:                      req.canvasGuidanceResolved,
				include:                       req.includeCanvasGuidance,
				preserveDirectPrompt:          req.initialTaskBriefSelected,
				promptReferencesPrepared:      req.promptReferencesPrepared,
				initialTaskBriefDispatchOwner: req.initialTaskBriefDispatchPending,
				deliverySubmissionID:          req.deliverySubmissionID,
				queueResume:                   req.queueResume,
			},
		)
	}()
}

func eligibleForInitialTaskBrief(
	task *models.Task,
	sessionResp *dto.GetTaskSessionResponse,
	configMode, startCreatedSession, hasMessageContent bool,
) bool {
	return task != nil && sessionResp != nil &&
		(startCreatedSession ||
			sessionResp.Session.State == models.TaskSessionStateWaitingForInput) && hasMessageContent &&
		!task.IsEphemeral && !task.IsFromOffice && !configMode &&
		strings.TrimSpace(task.Description) != ""
}

// forwardMessageAsSteer delivers a message into a still-generating turn.
// SteerTask returns nil whether it dispatched the steer or enqueued it behind
// pending work (both are success — order is preserved either way).
//
// ErrSteerNotEligible is returned by SteerTask's eligibility check *before* any
// dispatch, so nothing was sent: the session's turn ended between the handler's
// check and here, and the ordinary prompt path is correct (the session is now
// promptable). Falling back there cannot double-deliver.
//
// Any other error is a genuine dispatch failure, and it is NOT safe to re-send:
// the agentctl request can be written to the agent and then have its
// acknowledgement fail (a stream disconnect or context cancellation after the
// write, see agentctl client sendStreamRequest), so the steer may already be in
// flight. Re-running it as an ordinary prompt would deliver the operator's
// message twice. Surface the error instead — exactly as the ordinary prompt path
// does for its own dispatch failures — unless the agent itself reported it.
func (h *MessageHandlers) forwardMessageAsSteer(
	ctx context.Context,
	taskID, sessionID, content, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	deliverySubmissionID string,
	queueResume orchestrator.UserQueueResume,
) {
	var err error
	steerCtx := messagequeue.WithResumeStopID(ctx, queueResume.StopID)
	if steerer, ok := h.orchestrator.(recordedMessageSteerer); ok {
		_, err = steerer.SteerRecordedMessage(steerCtx, taskID, sessionID, content, model, planMode, attachments)
	} else {
		_, err = h.orchestrator.SteerTask(steerCtx, taskID, sessionID, content, model, planMode, attachments)
	}
	if err == nil || isPromptStoppedError(err) {
		return
	}
	if errors.Is(err, orchestrator.ErrSteerNotEligible) {
		h.logger.Debug("steer no longer eligible; using ordinary prompt path",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		// agentProfileID/references/startCreated are irrelevant: a steer only
		// targets a RUNNING session, never a CREATED one, so this takes the
		// ordinary prompt branch (PromptTask + resume + error handling).
		h.forwardMessageAsPrompt(ctx, taskID, sessionID, "", content, model, planMode, attachments, nil, false, "",
			canvasGuidanceProjection{deliverySubmissionID: deliverySubmissionID, queueResume: queueResume})
		return
	}
	if errors.Is(err, orchestrator.ErrSessionRecoveryRequired) {
		h.markDeliveryMessageBlocked(ctx, sessionID, deliverySubmissionID)
		return
	}
	if !isAgentReportedError(err) {
		h.createPromptErrorMessage(ctx, taskID, sessionID, err)
	}
}

// forwardMessageAsPrompt sends a user message to the agent as a prompt.
// For CREATED sessions, it starts the agent; otherwise it prompts the running agent,
// with automatic resume handling if the agent is not found.
func (h *MessageHandlers) forwardMessageAsPrompt(
	ctx context.Context,
	taskID, sessionID, agentProfileID, content, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	startCreated bool,
	trustedPromptContext string,
	canvasGuidance ...canvasGuidanceProjection,
) {
	// For CREATED sessions, start the agent with this message as the initial prompt
	if startCreated {
		var err error
		projection := canvasGuidanceProjection{}
		if len(canvasGuidance) > 0 {
			projection = canvasGuidance[0]
		}
		if projection.deliverySubmissionID != "" {
			starter, ok := h.orchestrator.(orchestrator.DirectPromptStarterWithDeliverySubmission)
			if !ok {
				err = errors.New("orchestrator cannot preserve the direct prompt delivery identity")
			} else {
				_, err = starter.StartCreatedSessionWithDeliverySubmission(
					ctx, taskID, sessionID, agentProfileID, content,
					orchestrator.DirectPromptStartOptions{
						SkipMessageRecord:        true,
						PlanMode:                 planMode,
						Attachments:              attachments,
						References:               references,
						PromptReferenceContext:   trustedPromptContext,
						PromptReferencesPrepared: projection.promptReferencesPrepared,
						CanvasGuidanceResolved:   projection.resolved,
						IncludeCanvasGuidance:    projection.include,
						PreserveDirectPrompt:     projection.preserveDirectPrompt,
						DeliverySubmissionID:     projection.deliverySubmissionID,
					},
				)
			}
		} else if starter, ok := h.orchestrator.(orchestrator.DirectPromptStarterWithCanvasGuidanceAndPreservedPrompt); ok &&
			projection.preserveDirectPrompt && len(canvasGuidance) > 0 {
			_, err = starter.StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt(
				ctx, taskID, sessionID, agentProfileID,
				content, true, planMode, false, attachments, references, trustedPromptContext,
				projection.promptReferencesPrepared,
				projection.resolved, projection.include,
			)
		} else if starter, ok := h.orchestrator.(orchestrator.DirectPromptStarterWithCanvasGuidance); ok && len(canvasGuidance) > 0 {
			_, err = starter.StartCreatedSessionWithPromptContextAndCanvasGuidance(
				ctx, taskID, sessionID, agentProfileID,
				content, true, planMode, false, attachments, references, trustedPromptContext,
				projection.promptReferencesPrepared,
				projection.resolved, projection.include,
			)
		} else if starter, ok := h.orchestrator.(orchestrator.DirectPromptStarter); ok {
			_, err = starter.StartCreatedSessionWithPromptContext(
				ctx, taskID, sessionID, agentProfileID,
				content, true, planMode, false, attachments, references, trustedPromptContext,
				projection.promptReferencesPrepared,
			)
		} else {
			err = h.orchestrator.StartCreatedSession(
				ctx, taskID, sessionID, agentProfileID,
				content, true, planMode, false, attachments, references,
			)
		}
		if err != nil {
			if errors.Is(err, orchestrator.ErrSessionRecoveryRequired) {
				h.markDeliveryMessageBlocked(ctx, sessionID, projection.deliverySubmissionID)
				return
			}
			if isPromptErrorOwnedByRecovery(err) || isPromptStoppedError(err) {
				return
			}
			if h.queueSuspendedPrompt(ctx, suspendedPrompt{
				taskID: taskID, sessionID: sessionID, content: content, model: model,
				planMode: planMode, attachments: attachments, references: references,
				deliverySubmissionID: projection.deliverySubmissionID,
			}, err) {
				return
			}
			h.logger.Warn("failed to start created session from message",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))

			errorMsg := "Failed to start agent"
			if _, createErr := h.service.CreateMessage(ctx, &service.CreateMessageRequest{
				TaskSessionID: sessionID,
				TaskID:        taskID,
				Content:       errorMsg,
				AuthorType:    "agent",
				Type:          string(v1.MessageTypeError),
				Metadata: map[string]interface{}{
					"error": err.Error(),
				},
			}); createErr != nil {
				h.logger.Error("failed to create error message",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.Error(createErr))
			}
		}
		return
	}

	var err error
	promptReferencesPrepared := false
	initialTaskBriefDispatchOwner := false
	deliverySubmissionID := ""
	queueResume := orchestrator.UserQueueResume{}
	if len(canvasGuidance) > 0 {
		promptReferencesPrepared = canvasGuidance[0].promptReferencesPrepared
		initialTaskBriefDispatchOwner = canvasGuidance[0].initialTaskBriefDispatchOwner
		deliverySubmissionID = canvasGuidance[0].deliverySubmissionID
		queueResume = canvasGuidance[0].queueResume
	}
	if deliveryPrompt, ok := h.orchestrator.(deliverySubmissionPromptOrchestrator); ok && len(canvasGuidance) > 0 && canvasGuidance[0].deliverySubmissionID != "" {
		_, err = deliveryPrompt.PromptTaskWithDeliverySubmissionID(
			ctx, taskID, sessionID, content, model, planMode, attachments, false,
			canvasGuidance[0].deliverySubmissionID,
			orchestrator.DirectPromptStartOptions{
				PromptReferenceContext:        trustedPromptContext,
				PromptReferencesPrepared:      promptReferencesPrepared,
				References:                    references,
				InitialTaskBriefDispatchOwner: initialTaskBriefDispatchOwner,
				ResumeStopID:                  queueResume.StopID,
			},
		)
	} else if promptWithContext, ok := h.orchestrator.(promptTaskWithPromptContext); ok {
		if promptWithOwnership, hasOwnership := h.orchestrator.(promptTaskWithPromptContextAndDispatchOwnership); hasOwnership {
			_, err = promptWithOwnership.PromptTaskWithPromptContextAndDispatchOwnership(
				ctx, taskID, sessionID, content, model, planMode, attachments,
				trustedPromptContext, promptReferencesPrepared, references, false, initialTaskBriefDispatchOwner,
			)
		} else {
			_, err = promptWithContext.PromptTaskWithPromptContext(
				ctx, taskID, sessionID, content, model, planMode, attachments,
				trustedPromptContext, promptReferencesPrepared, references, false,
			)
		}
	} else {
		_, err = h.orchestrator.PromptTask(ctx, taskID, sessionID, content, model, planMode, attachments, false)
	}
	if err != nil {
		err = h.handlePromptWithResume(
			ctx, taskID, sessionID, content, model, planMode, attachments,
			trustedPromptContext, promptReferencesPrepared, references, initialTaskBriefDispatchOwner, deliverySubmissionID, queueResume.StopID, err,
		)
	}
	if isPromptStoppedError(err) {
		return
	}
	if err != nil && h.queueSuspendedPrompt(ctx, suspendedPrompt{
		taskID: taskID, sessionID: sessionID, content: content, model: model,
		planMode: planMode, attachments: attachments, references: references,
		deliverySubmissionID: deliverySubmissionID,
	}, err) {
		return
	}
	if err != nil && h.queuePromptIfAdmissionDeferred(
		ctx, taskID, sessionID, content, model, planMode, attachments, deliverySubmissionID, queueResume, err,
	) {
		return
	}
	if err != nil {
		if errors.Is(err, orchestrator.ErrSessionRecoveryRequired) {
			h.markDeliveryMessageBlocked(ctx, sessionID, deliverySubmissionID)
			return
		}
		// Don't create a prompt error message if the agent itself reported the error.
		// The agent failure path (handleAgentFailed) already sets the session to FAILED
		// with the error_message, which the UI displays via agent-status.
		if !isAgentReportedError(err) &&
			!h.queuePromptIfRuntimeUnavailable(ctx, taskID, sessionID, content, model, planMode, attachments, queueResume, err) &&
			!isPromptErrorOwnedByRecovery(err) {
			h.createPromptErrorMessage(ctx, taskID, sessionID, err)
		}
	}
}

// queuePromptIfRuntimeUnavailable handles the window where a workflow step
// move has promoted a new primary session but its runtime has not finished
// launching: PromptTask fails with orchestrator.ErrSessionRuntimeUnavailable
// before anything reached the agent, so the message is safe to queue for
// delivery once the runtime comes up instead of being reported as failed.
// Returns true when the message was queued, so the caller must not also
// report promptErr as an error.
func (h *MessageHandlers) markDeliveryMessageBlocked(ctx context.Context, sessionID, messageID string) {
	if messageID == "" || h.service == nil {
		return
	}
	if _, err := h.service.SetUserMessageDeliveryStatus(
		ctx, messageID, sessionID, models.MessageDeliveryStatusBlocked,
	); err != nil {
		h.logger.Warn("failed to persist saved prompt delivery recovery status",
			zap.String("session_id", sessionID),
			zap.String("message_id", messageID),
			zap.Error(err))
	}
}

func (h *MessageHandlers) queuePromptIfRuntimeUnavailable(
	ctx context.Context,
	taskID, sessionID, content, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	queueResume orchestrator.UserQueueResume,
	promptErr error,
) bool {
	if !errors.Is(promptErr, orchestrator.ErrSessionRuntimeUnavailable) {
		return false
	}
	session, err := h.service.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || isTerminalSessionState(session.State) {
		return false
	}
	// wsAddMessage already ran ProcessOnTurnStart synchronously for this prompt
	// before the runtime-unavailable failure was even known; tag the queued
	// entry so the drain path (executeQueuedMessageWithReservation) does not
	// fire on_turn_start a second time on the replacement session.
	queueMetadata := map[string]interface{}{orchestrator.MetaKeyTurnStartAlreadyProcessed: true}
	if queueErr := h.queueComposerPrompt(
		ctx, taskID, sessionID, content, model, planMode, attachments, queueMetadata, true, queueResume,
	); queueErr != nil {
		h.logger.Warn("failed to queue prompt after runtime-unavailable prompt failure",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(queueErr))
		return false
	}
	h.logger.Warn("queued prompt for delivery once session runtime finishes launching",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.Error(promptErr))
	return true
}

// queuePromptIfAdmissionDeferred turns an accepted direct message into durable
// pending input when its fallback dispatch (for example a steer that is no
// longer eligible) loses the capacity race. The transcript already exists, so
// the queue receipt carries its identity and records no second row.
func (h *MessageHandlers) queuePromptIfAdmissionDeferred(
	ctx context.Context,
	taskID, sessionID, content, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	deliverySubmissionID string,
	queueResume orchestrator.UserQueueResume,
	promptErr error,
) bool {
	capacityDeferred := orchestrator.IsMessageTurnCapacityRefusal(promptErr)
	providerDeferred := errors.Is(promptErr, lifecycle.ErrProviderMCPApplicationPending)
	if (!capacityDeferred && !providerDeferred) || errors.Is(promptErr, orchestrator.ErrSessionRecoveryRequired) ||
		h.orchestrator == nil || deliverySubmissionID == "" {
		return false
	}
	session, err := h.service.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || isTerminalSessionState(session.State) {
		return false
	}
	queueMetadata := orchestrator.NewUserMessageMeta().
		WithPlanMode(planMode).
		WithAttachments(attachments).
		ToMap()
	if queueMetadata == nil {
		queueMetadata = make(map[string]interface{})
	}
	queueMetadata["user_message_recorded"] = true
	queueMetadata[orchestrator.MetaKeyTurnStartAlreadyProcessed] = true
	queueMetadata[messagequeue.MetadataDurableTranscriptMessageID] = deliverySubmissionID
	queueMetadata[messagequeue.MetadataAdmissionReason] = messagequeue.AdmissionReasonSessionCapacity
	if queueErr := h.queueComposerPrompt(
		ctx, taskID, sessionID, content, model, planMode, attachments, queueMetadata, true, queueResume,
	); queueErr != nil {
		h.logger.Warn("failed to queue prompt after admission deferral",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(queueErr))
		return false
	}
	if registrar, ok := h.orchestrator.(messageCapacityWaitRegistrar); ok {
		registrar.RegisterMessageCapacityWait(ctx, taskID, sessionID, "")
	}
	h.logger.Info("queued accepted prompt after admission deferral",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	return true
}

// isTerminalSessionState reports whether a session in this state can no
// longer accept a queued prompt for later delivery.
func isTerminalSessionState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateFailed, models.TaskSessionStateCancelled, models.TaskSessionStateCompleted:
		return true
	default:
		return false
	}
}

// isAgentReportedError returns true when the error originated from the agent's
// own error event (surfaced via waitForPromptDone with the ErrAgentReported
// sentinel wrapped in).
func isAgentReportedError(err error) bool {
	return errors.Is(err, lifecycle.ErrAgentReported)
}

// isPromptStoppedError reports a prompt that Stop kept from the agent. The
// cancellation writes its own status message, so the send reports no failure.
func isPromptStoppedError(err error) bool {
	return errors.Is(err, lifecycle.ErrPromptCancelledBeforeDispatch)
}

var errPromptRecoveryCardOwnsFailure = errors.New("session recovery owns prompt failure")

func isPromptErrorOwnedByRecovery(err error) bool {
	return errors.Is(err, orchestrator.ErrResumeAttemptCancelled) ||
		errors.Is(err, orchestrator.ErrSessionRecoveryRequired) ||
		errors.Is(err, errPromptRecoveryCardOwnsFailure)
}

func (h *MessageHandlers) hasActiveSessionRecovery(ctx context.Context, taskID, sessionID string, failure error) bool {
	provider, ok := h.orchestrator.(correlatedSessionRecoveryProvider)
	return ok && provider.HasActiveSessionRecoveryForFailure(ctx, taskID, sessionID, failure)
}

// isTimeoutError reports whether err looks like a timeout. Used by
// createPromptErrorMessage to render the "Request timed out…" UX hint.
//
// Several upstream producers along the prompt path (waitForSessionReady,
// agent-stream connect waits, agentctl health waits) return
// fmt.Errorf("timeout …") rather than wrapping a typed timeout, so a strict
// errors.As(net.Error) check would silently downgrade their user message to
// the generic "Failed to send message to agent". The substring fallback
// preserves the pre-refactor UX for those cases; classifying upstream errors
// properly is tracked separately.
func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "timeout")
}

// handlePromptWithResume attempts to resume a session and retry a prompt once
// when the initial prompt fails with a recoverable, pre-dispatch error:
//
//   - executor.ErrExecutionNotFound: no live execution is tracked for the
//     session (e.g. after a lazy backend restart).
//   - orchestrator.ErrAgentNotReadyForPrompt: ensureSessionRunning's post-resume
//     readiness wait (agentPromptReadyTimeout, 30s) expired — the exact error
//     class behind "agent not ready after resume: ... context deadline
//     exceeded". ensureSessionRunning already reaps a stuck execution on this
//     error internally, and a fresh resume typically completes in a few
//     seconds (ACP re-initialize + session/load), well inside a second
//     attempt's own budget. Without this retry, a merely-slow-to-recover
//     resume surfaced "Request timed out. The agent may be processing a
//     complex task. Please try again." to the user on the very first hiccup,
//     even though the backend's own self-healing would have succeeded
//     silently one attempt later.
//
// Both error classes are guaranteed pre-dispatch: promptTask returns them
// from ensureSessionRunning, before executor.PromptWithDispatchCallback ever
// runs, so retrying here cannot double-send a prompt the agent already
// accepted.
//
// The compound operation returns its concrete resume/readiness failure before
// prompt admission, preserving that cause instead of masking it with origErr.
// Once provider admission starts, the retry's prompt error is authoritative,
// so the caller's isAgentReportedError check still handles a wrapped
// lifecycle.ErrAgentReported without creating a duplicate message.
func (h *MessageHandlers) handlePromptWithResume(
	ctx context.Context,
	taskID, sessionID, content, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	initialTaskBriefDispatchOwner bool,
	deliverySubmissionID, resumeStopID string,
	origErr error,
) error {
	if !errors.Is(origErr, executor.ErrExecutionNotFound) &&
		!errors.Is(origErr, orchestrator.ErrAgentNotReadyForPrompt) {
		return origErr
	}
	if runner, ok := h.orchestrator.(resumeAndPromptWithPromptContextOrchestrator); ok {
		if _, retryErr := runner.ResumeTaskSessionAndPromptWithPromptContext(
			ctx, taskID, sessionID, content, model, planMode, attachments,
			promptReferenceContext, promptReferencesPrepared, references, initialTaskBriefDispatchOwner, deliverySubmissionID, resumeStopID,
		); retryErr != nil {
			h.logger.Warn("resume and prompt retry failed",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(retryErr))
			if errors.Is(retryErr, orchestrator.ErrResumeAttemptCancelled) ||
				h.hasActiveSessionRecovery(ctx, taskID, sessionID, retryErr) {
				return fmt.Errorf("%w: %w", errPromptRecoveryCardOwnsFailure, retryErr)
			}
			return retryErr
		}
		return nil
	}
	if deliverySubmissionID != "" || resumeStopID != "" || promptReferencesPrepared || promptReferenceContext != "" || len(references) > 0 || initialTaskBriefDispatchOwner {
		h.logger.Warn("prompt context cannot be preserved by the available recovery adapter",
			zap.String("task_id", taskID), zap.String("session_id", sessionID))
		return origErr
	}
	if runner, ok := h.orchestrator.(resumeAndPromptOrchestrator); ok {
		if _, retryErr := runner.ResumeTaskSessionAndPrompt(
			ctx, taskID, sessionID, content, model, planMode, attachments,
		); retryErr != nil {
			h.logger.Warn("resume and prompt retry failed",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(retryErr))
			if errors.Is(retryErr, orchestrator.ErrResumeAttemptCancelled) ||
				h.hasActiveSessionRecovery(ctx, taskID, sessionID, retryErr) {
				// Preserve the concrete resume/readiness/provider failure below the
				// suppression sentinel. Queueing and diagnostics still need to see
				// ErrSessionRuntimeUnavailable and recovery correlation must retain
				// the attempt identity carried by retryErr.
				return fmt.Errorf("%w: %w", errPromptRecoveryCardOwnsFailure, retryErr)
			}
			return retryErr
		}
		return nil
	}

	// A split ResumeTaskSession → wait → PromptTask sequence cannot preserve
	// recovery ownership across cancellation. The production adapter implements
	// the compound operation above; an older adapter must fail closed instead of
	// dispatching the prompt without an attempt identity.
	h.logger.Warn("session recovery retry is unavailable without compound ownership",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	return origErr
}

// createPromptErrorMessage creates an agent error message visible to the user when
// forwarding a prompt to the agent fails.
func (h *MessageHandlers) createPromptErrorMessage(ctx context.Context, taskID, sessionID string, promptErr error) {
	h.logger.Warn("failed to forward message as prompt to agent",
		zap.String("task_id", taskID),
		zap.Error(promptErr))

	errorMsg := "Failed to send message to agent"
	if isTimeoutError(promptErr) {
		// isTimeoutError already covers context.DeadlineExceeded (which
		// implements Timeout()==true) and the substring fallback for plain
		// "timeout …" producers — no separate errors.Is needed here.
		errorMsg = "Request timed out. The agent may be processing a complex task. Please try again."
	} else if errors.Is(promptErr, executor.ErrExecutionNotFound) {
		errorMsg = "Agent is not running. Please restart the session."
	}

	if _, createErr := h.service.CreateMessage(ctx, &service.CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		Content:       errorMsg,
		AuthorType:    "agent",
		Type:          string(v1.MessageTypeError),
		Metadata: map[string]interface{}{
			"error": promptErr.Error(),
		},
	}); createErr != nil {
		h.logger.Error("failed to create error message for prompt failure",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(createErr))
	}
}

// waitForSessionReady delegates to waitForSessionReadyFn (by default
// service.WaitForSessionReady). Kept as a thin wrapper so existing tests on
// this method continue to pass; the indirection lets tests stub out the
// real polling delay via waitForSessionReadyFn.
func (h *MessageHandlers) waitForSessionReady(ctx context.Context, sessionID string) error {
	return h.waitForSessionReadyFn(ctx, sessionID)
}

type wsListMessagesRequest struct {
	Projection    string `json:"projection"`
	Around        string `json:"around"`
	TaskSessionID string `json:"session_id"`
	Limit         int    `json:"limit"`
	Before        string `json:"before"`
	After         string `json:"after"`
	Sort          string `json:"sort"`
	IncludeTurns  bool   `json:"include_turns"`
}

type wsSearchMessagesRequest struct {
	TaskSessionID string `json:"session_id"`
	Query         string `json:"query"`
	Limit         int    `json:"limit"`
}

type wsDismissGitPushErrorMessageRequest struct {
	MessageID string `json:"message_id"`
}

type wsDismissGitPushErrorMessageResponse struct {
	MessageID   string `json:"message_id"`
	DismissedAt string `json:"dismissed_at"`
}

func (h *MessageHandlers) wsDismissGitPushErrorMessage(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsDismissGitPushErrorMessageRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	messageID := strings.TrimSpace(req.MessageID)
	if messageID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "message_id is required", nil)
	}

	dismissedAt, err := h.service.DismissGitPushErrorMessage(ctx, messageID)
	if err != nil {
		code := ws.ErrorCodeInternalError
		publicMessage := "Failed to dismiss Git push error message"
		switch {
		case errors.Is(err, repoerrors.ErrTaskNotFound), errors.Is(err, sql.ErrNoRows):
			code = ws.ErrorCodeNotFound
			publicMessage = "Message not found"
		case errors.Is(err, service.ErrNotGitPushErrorMessage):
			code = ws.ErrorCodeValidation
			publicMessage = "Message is not a Git push error"
		}
		h.logger.Warn("failed to dismiss Git push error message", zap.String("message_id", messageID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, code, publicMessage, nil)
	}

	return ws.NewResponse(msg.ID, msg.Action, wsDismissGitPushErrorMessageResponse{
		MessageID: messageID, DismissedAt: dismissedAt,
	})
}

const messageSnippetRadius = 60

// buildSnippet returns a short excerpt around the first case-insensitive match
// of query within content. Falls back to a leading slice when no match found
// (e.g. query matched only raw_content). Works in rune space so multi-byte
// characters (emoji, CJK, accented letters) are never sliced mid-rune.
func buildSnippet(content, query string) string {
	if content == "" {
		return ""
	}
	contentRunes := []rune(content)
	queryRunes := []rune(strings.TrimSpace(query))
	maxLen := messageSnippetRadius*2 + len(queryRunes)

	idx := -1
	if len(queryRunes) > 0 {
		idx = indexRunesFold(contentRunes, queryRunes)
	}
	if idx < 0 {
		if len(contentRunes) <= maxLen {
			return content
		}
		return strings.TrimSpace(string(contentRunes[:maxLen])) + "…"
	}
	start := idx - messageSnippetRadius
	if start < 0 {
		start = 0
	}
	end := idx + len(queryRunes) + messageSnippetRadius
	if end > len(contentRunes) {
		end = len(contentRunes)
	}
	snippet := string(contentRunes[start:end])
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(contentRunes) {
		snippet += "…"
	}
	return snippet
}

// indexRunesFold returns the rune-index of the first case-insensitive
// occurrence of needle in haystack, or -1. Comparison is per-rune via
// unicode.ToLower — 1:1 rune count, so the returned index is always a valid
// slice boundary in the original haystack.
func indexRunesFold(haystack, needle []rune) int {
	if len(needle) == 0 {
		return 0
	}
	if len(needle) > len(haystack) {
		return -1
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if unicode.ToLower(haystack[i+j]) != unicode.ToLower(needle[j]) {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func (h *MessageHandlers) wsSearchMessages(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsSearchMessagesRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskSessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return ws.NewResponse(msg.ID, msg.Action, dto.SearchMessagesResponse{Hits: []dto.MessageSearchHit{}, Total: 0})
	}

	messages, err := h.service.SearchMessages(ctx, req.TaskSessionID, query, req.Limit)
	if err != nil {
		h.logger.Error("failed to search messages", zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to search messages", nil)
	}
	hits := make([]dto.MessageSearchHit, 0, len(messages))
	for _, m := range messages {
		hits = append(hits, dto.MessageSearchHit{
			ID:         m.ID,
			TurnID:     m.TurnID,
			AuthorType: string(m.AuthorType),
			Type:       string(m.Type),
			Snippet:    buildSnippet(m.Content, query),
			CreatedAt:  m.CreatedAt,
		})
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SearchMessagesResponse{Hits: hits, Total: len(hits)})
}

// wsListMessages handles a WebSocket request for a message page.
func (h *MessageHandlers) wsListMessages(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsListMessagesRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskSessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if req.Before != "" && req.After != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "only one of before or after can be set", nil)
	}
	if req.Sort != "" && req.Sort != messageSortAsc && req.Sort != messageSortDesc {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "sort must be asc or desc", nil)
	}
	if req.Limit <= 0 && req.Before == "" && req.After == "" && req.Sort == "" {
		// No pagination parameters at all: default to a bounded first page,
		// matching httpListMessages's parseListMessageParams default.
		req.Limit = service.DefaultMessagesPageSize
	}

	if req.Projection == service.TimelineProjection {
		return h.wsTimeline(ctx, msg, req)
	}
	request := service.ListMessagesRequest{
		TaskSessionID: req.TaskSessionID,
		Limit:         req.Limit,
		Before:        req.Before,
		After:         req.After,
		Sort:          req.Sort,
	}
	request.IncludeTurns = req.IncludeTurns
	resp, err := h.listMessagesResponse(ctx, request)
	if err != nil {
		h.logger.Error("failed to list messages", zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to list messages", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

func (h *MessageHandlers) listMessagesResponse(ctx context.Context, request service.ListMessagesRequest) (dto.ListMessagesResponse, error) {
	if request.IncludeTurns {
		window, err := h.service.ListMessagesWithTurnWindow(ctx, request)
		if err != nil {
			return dto.ListMessagesResponse{}, err
		}
		return messageTurnWindowResponse(window), nil
	}
	messages, hasMore, err := h.service.ListMessagesPaginated(ctx, request)
	if err != nil {
		return dto.ListMessagesResponse{}, err
	}
	result := messagesToAPI(messages)
	cursor := ""
	if len(result) > 0 {
		cursor = result[len(result)-1].ID
	}
	return dto.ListMessagesResponse{Messages: result, Total: len(result), HasMore: hasMore, Cursor: cursor}, nil
}
