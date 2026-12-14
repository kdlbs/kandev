package sessions

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/clarification"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

const (
	managementGrantFamily = "sessions"
	defaultQuestionLimit  = 50
	maxQuestionLimit      = 200
)

var (
	ErrUnavailable           = errors.New("external session management is unavailable")
	ErrInvalidFollowUp       = errors.New("invalid external follow-up")
	ErrInvalidQuestionCursor = errors.New("invalid question cursor")
)

// Caller is built from authenticated request context and external-agent
// middleware. HTTP adapters must not populate either field from the request
// body.
type Caller struct {
	Identity authn.Identity
	Binding  authn.ExternalAgentBinding
}

// TaskAccess is the live account authorization surface used by external
// session operations. Implementations should be the owning task service.
type TaskAccess interface {
	GetTask(context.Context, string) (*taskmodels.Task, error)
	GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error)
	ListTaskSessions(context.Context, string) ([]*taskmodels.TaskSession, error)
	ListWorkspacesWithAccessErrors(context.Context) ([]*taskmodels.Workspace, error)
	AuthorizeTaskWorkspaceScope(context.Context, string, string, authz.Scope) error
	AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error
	AuthorizeTaskSessionAccess(context.Context, string, string) error
	AuthorizeTaskSessionPromptAccess(context.Context, string, string) error
	AuthorizeSessionScope(context.Context, string, authz.Scope) error
}

// SessionLauncher is the orchestrator's normal launch admission surface.
type SessionLauncher interface {
	LaunchSession(context.Context, *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error)
}

// SessionControl reuses durable external follow-up admission, receipt lookup,
// and native fenced stop behavior.
type SessionControl interface {
	SendExternalUserFollowUp(context.Context, orchestrator.ExternalUserFollowUpRequest) (*orchestrator.ExternalUserFollowUpResult, error)
	LookupExternalFollowUp(context.Context, messagequeue.QueueSessionIdentity, string) (*orchestrator.ExternalFollowUpStatus, error)
	CancelAuthorizedTurn(context.Context, string, string) error
}

// QuestionBundles provides the repository query that applies live workspace
// visibility and cursor filters before paging.
type QuestionBundles interface {
	ListUnresolvedClarificationBundles(context.Context, taskmodels.ListClarificationBundlesOptions) (*taskmodels.ClarificationBundlePage, error)
	FindMessagesByPendingID(context.Context, string) ([]*taskmodels.Message, error)
}

// BundleResolver is the same single-winner resolver used by the browser and
// External MCP.
type BundleResolver interface {
	ResolveBundleWithAuthorizer(
		context.Context,
		string,
		clarification.Outcome,
		clarification.BundleResolutionAuthorizer,
	) (*clarification.Resolution, bool, error)
}

// Service applies external token reach and management grants on top of current
// account authorization, then delegates session lifecycle and question
// delivery to their owning services.
type Service struct {
	tasks           TaskAccess
	launcher        SessionLauncher
	sessionControl  SessionControl
	questionBundles QuestionBundles
	resolver        BundleResolver
}

func NewService(
	tasks TaskAccess,
	launcher SessionLauncher,
	sessionControl SessionControl,
	questionBundles QuestionBundles,
	resolver BundleResolver,
) *Service {
	return &Service{
		tasks:           tasks,
		launcher:        launcher,
		sessionControl:  sessionControl,
		questionBundles: questionBundles,
		resolver:        resolver,
	}
}

// Session is the public session projection. Execution IDs, workspace paths,
// provider snapshots, and executor configuration remain private.
type Session struct {
	ID                   string    `json:"id"`
	TaskID               string    `json:"task_id"`
	WorkspaceID          string    `json:"workspace_id"`
	SessionIncarnationID string    `json:"session_incarnation_id"`
	Name                 string    `json:"name,omitempty"`
	State                string    `json:"state"`
	AgentProfileID       string    `json:"agent_profile_id,omitempty"`
	IsPrimary            bool      `json:"is_primary"`
	StartedAt            time.Time `json:"started_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// LaunchResult intentionally omits the native execution and worktree handles.
type LaunchResult struct {
	Success        bool     `json:"success"`
	InProgress     bool     `json:"in_progress,omitempty"`
	TaskID         string   `json:"task_id"`
	SessionID      string   `json:"session_id,omitempty"`
	State          string   `json:"state,omitempty"`
	AgentProfileID string   `json:"agent_profile_id,omitempty"`
	Session        *Session `json:"session,omitempty"`
}

type FollowUpRequest struct {
	ClientMessageID string
	Content         string
	DeliveryMode    string
	ExpectedTurnID  string
}

type FollowUpResult struct {
	Status            string `json:"status"`
	TaskID            string `json:"task_id"`
	SessionID         string `json:"session_id"`
	ClientMessageID   string `json:"client_message_id"`
	QueueEntryID      string `json:"queue_entry_id,omitempty"`
	Replayed          bool   `json:"replayed,omitempty"`
	DispatchRequested bool   `json:"dispatch_requested,omitempty"`
	Deferred          bool   `json:"deferred,omitempty"`
}

type QuestionBundle struct {
	PendingID   string                         `json:"pending_id"`
	WorkspaceID string                         `json:"workspace_id"`
	TaskID      string                         `json:"task_id"`
	SessionID   string                         `json:"session_id"`
	CreatedAt   string                         `json:"created_at"`
	AgeSeconds  int64                          `json:"age_seconds"`
	Context     string                         `json:"context"`
	Questions   []clarification.QuestionStatus `json:"questions"`
	CanAnswer   bool                           `json:"can_answer"`
}

type QuestionPage struct {
	Bundles    []QuestionBundle `json:"bundles"`
	Count      int              `json:"count"`
	NextCursor string           `json:"next_cursor"`
}

// ListSessions returns sessions only after token reach, current workspace
// visibility, and the sessions grant have been checked.
func (s *Service) ListSessions(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID string,
) ([]Session, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.requireTaskWorkspace(ctx, caller.Binding, taskID, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if !caller.Binding.AllowsManagement(managementGrantFamily) {
		return nil, taskservice.ErrForbidden
	}
	if s.tasks == nil {
		return nil, ErrUnavailable
	}
	items, err := s.tasks.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(items))
	for _, item := range items {
		if item == nil || item.TaskID != taskID {
			continue
		}
		out = append(out, projectSession(item, workspaceID))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out, nil
}

// StartSession creates and starts a task session through the orchestrator's
// ordinary admission and workflow paths.
func (s *Service) StartSession(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, prompt string,
) (*LaunchResult, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.requireTaskWorkspace(ctx, caller.Binding, taskID, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if !caller.Binding.AllowsManagement(managementGrantFamily) {
		return nil, taskservice.ErrForbidden
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, taskID, workspaceID, authz.ScopeSessionPrompt); err != nil {
		return nil, err
	}
	if s.launcher == nil {
		return nil, ErrUnavailable
	}
	response, err := s.launcher.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID: taskID,
		Intent: orchestrator.IntentStart,
		Prompt: strings.TrimSpace(prompt),
	})
	if err != nil {
		return nil, err
	}
	return s.projectLaunch(ctx, workspaceID, response)
}

// ResumeSession resumes only the exact task session incarnation observed by
// the caller.
func (s *Service) ResumeSession(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, sessionID, incarnationID string,
) (*LaunchResult, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	if _, err := s.authorizeSession(ctx, caller, workspaceID, taskID, sessionID, incarnationID, true, false); err != nil {
		return nil, err
	}
	if s.launcher == nil {
		return nil, ErrUnavailable
	}
	response, err := s.launcher.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID:    taskID,
		SessionID: sessionID,
		Intent:    orchestrator.IntentResume,
	})
	if err != nil {
		return nil, err
	}
	return s.projectLaunch(ctx, workspaceID, response)
}

// SendFollowUp admits a caller-identified message through the durable
// orchestrator queue and returns only its receipt and admission state.
func (s *Service) SendFollowUp(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, sessionID, incarnationID string,
	req FollowUpRequest,
) (*FollowUpResult, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	req, err := normalizeFollowUp(req)
	if err != nil {
		return nil, err
	}
	if _, err := s.authorizeSession(ctx, caller, workspaceID, taskID, sessionID, incarnationID, true,
		req.DeliveryMode == orchestrator.ExternalFollowUpDeliveryInterrupt); err != nil {
		return nil, err
	}
	if s.sessionControl == nil {
		return nil, ErrUnavailable
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: incarnationID,
	}
	result, err := s.sessionControl.SendExternalUserFollowUp(ctx, orchestrator.ExternalUserFollowUpRequest{
		Identity:        identity,
		QueueID:         externalQueueAdmissionID(caller.Identity.UserID, identity, req.ClientMessageID),
		ClientMessageID: req.ClientMessageID,
		UserID:          caller.Identity.UserID,
		Content:         req.Content,
		DeliveryMode:    req.DeliveryMode,
		ExpectedTurnID:  req.ExpectedTurnID,
	})
	if err != nil {
		return nil, err
	}
	return &FollowUpResult{
		Status: "accepted", TaskID: taskID, SessionID: sessionID,
		ClientMessageID: req.ClientMessageID, QueueEntryID: result.QueueEntryID,
		Replayed: result.Replayed, DispatchRequested: result.DispatchRequested, Deferred: result.Deferred,
	}, nil
}

// GetFollowUpReceipt reads the durable receipt for an exact, currently
// authorized task/session incarnation.
func (s *Service) GetFollowUpReceipt(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, sessionID, incarnationID, clientMessageID string,
) (*FollowUpResult, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	if _, err := s.authorizeSession(ctx, caller, workspaceID, taskID, sessionID, incarnationID, true, false); err != nil {
		return nil, err
	}
	if s.sessionControl == nil {
		return nil, ErrUnavailable
	}
	clientMessageID, err := normalizeClientMessageID(clientMessageID)
	if err != nil {
		return nil, err
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: incarnationID,
	}
	receipt, err := s.sessionControl.LookupExternalFollowUp(
		ctx, identity, externalQueueAdmissionID(caller.Identity.UserID, identity, clientMessageID),
	)
	if err != nil {
		return nil, err
	}
	result := &FollowUpResult{Status: "not_found", TaskID: taskID, SessionID: sessionID, ClientMessageID: clientMessageID}
	if receipt != nil && receipt.Found {
		result.Status = "accepted"
		result.QueueEntryID = receipt.QueueEntryID
	}
	return result, nil
}

// StopSession applies the native control scope and turn identity checks before
// asking the orchestrator to cancel the observed turn.
func (s *Service) StopSession(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, sessionID, incarnationID, expectedTurnID string,
) error {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return err
	}
	if _, err := s.authorizeSession(ctx, caller, workspaceID, taskID, sessionID, incarnationID, false, true); err != nil {
		return err
	}
	if strings.TrimSpace(expectedTurnID) == "" {
		return ErrInvalidFollowUp
	}
	if s.sessionControl == nil {
		return ErrUnavailable
	}
	return s.sessionControl.CancelAuthorizedTurn(ctx, sessionID, strings.TrimSpace(expectedTurnID))
}

// ListQuestions uses the repository's pre-page workspace filter and returns
// whether the account currently has session.prompt on each visible bundle.
func (s *Service) ListQuestions(
	ctx context.Context,
	caller Caller,
	workspaceID string,
	limit int,
	cursor string,
) (*QuestionPage, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, err
	}
	if !caller.Binding.AllowsManagement(managementGrantFamily) {
		return nil, taskservice.ErrForbidden
	}
	visibleWorkspaceIDs, err := s.visibleQuestionWorkspaces(ctx, caller, workspaceID)
	if err != nil {
		return nil, err
	}
	if len(visibleWorkspaceIDs) == 0 {
		return &QuestionPage{Bundles: []QuestionBundle{}}, nil
	}
	page, err := s.queryQuestionBundles(ctx, workspaceID, visibleWorkspaceIDs, limit, cursor)
	if err != nil {
		return nil, err
	}
	allowedWorkspaces := make(map[string]struct{}, len(visibleWorkspaceIDs))
	for _, id := range visibleWorkspaceIDs {
		allowedWorkspaces[id] = struct{}{}
	}
	response := &QuestionPage{Bundles: make([]QuestionBundle, 0, len(page.Bundles))}
	for _, bundle := range page.Bundles {
		projected, include, err := s.projectQuestionBundle(ctx, bundle, allowedWorkspaces)
		if err != nil {
			if isStaleQuestionBundle(err) {
				continue
			}
			return nil, err
		}
		if include {
			response.Bundles = append(response.Bundles, projected)
		}
	}
	response.Count = len(response.Bundles)
	if page.HasMore && len(page.Bundles) > 0 {
		last := page.Bundles[len(page.Bundles)-1]
		response.NextCursor = encodeQuestionCursor(last.CreatedAt, last.PendingID)
	}
	return response, nil
}

func isStaleQuestionBundle(err error) bool {
	if errors.Is(err, taskservice.ErrWorkspaceAccessLookupUnavailable) {
		return false
	}
	return errors.Is(err, repoerrors.ErrTaskNotFound) || errors.Is(err, repoerrors.ErrWorkspaceNotFound) ||
		errors.Is(err, taskmodels.ErrTaskSessionNotFound) || taskservice.IsForbidden(err)
}

func (s *Service) queryQuestionBundles(
	ctx context.Context,
	workspaceID string,
	visibleWorkspaceIDs []string,
	limit int,
	cursor string,
) (*taskmodels.ClarificationBundlePage, error) {
	if s.questionBundles == nil {
		return nil, ErrUnavailable
	}
	opts := taskmodels.ListClarificationBundlesOptions{
		Unscoped: false, VisibleWorkspaceIDs: visibleWorkspaceIDs, WorkspaceID: workspaceID,
		Limit: clampQuestionLimit(limit),
	}
	if cursor != "" {
		var err error
		opts.CursorCreatedAt, opts.CursorPendingID, err = decodeQuestionCursor(cursor)
		if err != nil {
			return nil, err
		}
	}
	page, err := s.questionBundles.ListUnresolvedClarificationBundles(ctx, opts)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("clarification bundle query returned no page")
	}
	return page, nil
}

func (s *Service) projectQuestionBundle(
	ctx context.Context,
	bundle taskmodels.ClarificationBundleSummary,
	allowedWorkspaces map[string]struct{},
) (QuestionBundle, bool, error) {
	task, err := s.tasks.GetTask(ctx, bundle.TaskID)
	if err != nil {
		return QuestionBundle{}, false, err
	}
	if task == nil || task.WorkspaceID == "" {
		return QuestionBundle{}, false, repoerrors.ErrTaskNotFound
	}
	if _, ok := allowedWorkspaces[task.WorkspaceID]; !ok {
		return QuestionBundle{}, false, repoerrors.ErrTaskNotFound
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, bundle.TaskID, task.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return QuestionBundle{}, false, err
	}
	session, err := s.tasks.GetTaskSession(ctx, bundle.SessionID)
	if err != nil {
		return QuestionBundle{}, false, err
	}
	if session == nil || session.TaskID != bundle.TaskID {
		return QuestionBundle{}, false, repoerrors.ErrTaskNotFound
	}
	messages, err := s.questionBundles.FindMessagesByPendingID(ctx, bundle.PendingID)
	if err != nil {
		return QuestionBundle{}, false, err
	}
	if containsParentQuestion(messages) {
		return QuestionBundle{}, false, nil
	}
	canAnswer, err := s.questionCanBeAnswered(ctx, bundle.TaskID, bundle.SessionID)
	if err != nil {
		return QuestionBundle{}, false, err
	}
	return QuestionBundle{
		PendingID: bundle.PendingID, WorkspaceID: task.WorkspaceID,
		TaskID: bundle.TaskID, SessionID: bundle.SessionID,
		CreatedAt:  bundle.CreatedAt.UTC().Format(time.RFC3339),
		AgeSeconds: flooredAgeSeconds(time.Now(), bundle.CreatedAt),
		Context:    bundleContext(messages), Questions: clarification.BundleQuestionStatuses(messages),
		CanAnswer: canAnswer,
	}, true, nil
}

func (s *Service) questionCanBeAnswered(ctx context.Context, taskID, sessionID string) (bool, error) {
	err := s.tasks.AuthorizeTaskSessionPromptAccess(ctx, taskID, sessionID)
	if err == nil {
		return true, nil
	}
	if taskservice.IsForbidden(err) && !errors.Is(err, taskservice.ErrWorkspaceAccessLookupUnavailable) {
		return false, nil
	}
	return false, err
}

// RespondQuestion admits the response against the task and session identity
// stored on the bundle, with live token reach, current read scope, grant, and
// prompt permission checked inside the resolver's pre-claim admission.
func (s *Service) RespondQuestion(
	ctx context.Context,
	caller Caller,
	workspaceID, pendingID string,
	outcome clarification.Outcome,
) (*clarification.Resolution, bool, error) {
	if err := s.authorizeCaller(ctx, caller); err != nil {
		return nil, false, err
	}
	if !caller.Binding.AllowsWorkspace(workspaceID) {
		return nil, false, repoerrors.ErrTaskNotFound
	}
	if s.resolver == nil || s.tasks == nil {
		return nil, false, ErrUnavailable
	}
	return s.resolver.ResolveBundleWithAuthorizer(ctx, pendingID, outcome,
		func(ctx context.Context, taskID, sessionID string) error {
			if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, taskID, workspaceID, authz.ScopeWorkspaceRead); err != nil {
				return err
			}
			if err := s.tasks.AuthorizeTaskSessionAccess(ctx, taskID, sessionID); err != nil {
				return err
			}
			if !caller.Binding.AllowsManagement(managementGrantFamily) {
				return taskservice.ErrForbidden
			}
			return s.tasks.AuthorizeTaskSessionPromptAccess(ctx, taskID, sessionID)
		})
}

func (s *Service) authorizeCaller(ctx context.Context, caller Caller) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.CanUseExternalAgentCredentials() ||
		caller.Identity.UserID != identity.UserID || caller.Identity.TokenID != identity.TokenID ||
		caller.Binding.TokenID == "" || caller.Binding.TokenID != identity.TokenID {
		return taskservice.ErrForbidden
	}
	return nil
}

func (s *Service) requireTaskWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	taskID, workspaceID string,
	scope authz.Scope,
) error {
	if taskID == "" || workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		return repoerrors.ErrTaskNotFound
	}
	if s.tasks == nil {
		return ErrUnavailable
	}
	return s.tasks.AuthorizeTaskWorkspaceScope(ctx, taskID, workspaceID, scope)
}

func (s *Service) authorizeSession(
	ctx context.Context,
	caller Caller,
	workspaceID, taskID, sessionID, incarnationID string,
	requirePrompt, requireControl bool,
) (*taskmodels.TaskSession, error) {
	if err := s.requireTaskWorkspace(ctx, caller.Binding, taskID, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if sessionID == "" || incarnationID == "" || s.tasks == nil {
		return nil, repoerrors.ErrTaskNotFound
	}
	session, err := s.tasks.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, taskmodels.ErrTaskSessionNotFound) {
			return nil, repoerrors.ErrTaskNotFound
		}
		return nil, err
	}
	if session == nil || session.TaskID != taskID || session.QueueIncarnationID != incarnationID {
		return nil, repoerrors.ErrTaskNotFound
	}
	if !caller.Binding.AllowsManagement(managementGrantFamily) {
		return nil, taskservice.ErrForbidden
	}
	if requirePrompt {
		if err := s.tasks.AuthorizeTaskSessionPromptAccess(ctx, taskID, sessionID); err != nil {
			return nil, err
		}
	}
	if requireControl {
		if err := s.tasks.AuthorizeSessionScope(ctx, sessionID, authz.ScopeSessionControl); err != nil {
			return nil, err
		}
	}
	return session, nil
}

func (s *Service) visibleQuestionWorkspaces(
	ctx context.Context,
	caller Caller,
	requestedWorkspaceID string,
) ([]string, error) {
	if requestedWorkspaceID != "" {
		if !caller.Binding.AllowsWorkspace(requestedWorkspaceID) {
			return nil, repoerrors.ErrWorkspaceNotFound
		}
		if s.tasks == nil {
			return nil, ErrUnavailable
		}
		if err := s.tasks.AuthorizeWorkspaceScope(ctx, requestedWorkspaceID, authz.ScopeWorkspaceRead); err != nil {
			return nil, err
		}
		return []string{requestedWorkspaceID}, nil
	}
	if s.tasks == nil {
		return nil, ErrUnavailable
	}
	workspaces, err := s.tasks.ListWorkspacesWithAccessErrors(ctx)
	if err != nil {
		return nil, err
	}
	visible := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace == nil || !caller.Binding.AllowsWorkspace(workspace.ID) {
			continue
		}
		if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspace.ID, authz.ScopeWorkspaceRead); err != nil {
			if taskservice.IsForbidden(err) || errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
				continue
			}
			return nil, err
		}
		visible = append(visible, workspace.ID)
	}
	sort.Strings(visible)
	return visible, nil
}

func (s *Service) projectLaunch(ctx context.Context, workspaceID string, response *orchestrator.LaunchSessionResponse) (*LaunchResult, error) {
	if response == nil {
		return nil, ErrUnavailable
	}
	projected := &LaunchResult{
		Success: response.Success, InProgress: response.InProgress,
		TaskID: response.TaskID, SessionID: response.SessionID,
		State: response.State, AgentProfileID: response.AgentProfileID,
	}
	if response.SessionID == "" || s.tasks == nil {
		return projected, nil
	}
	session, err := s.tasks.GetTaskSession(ctx, response.SessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.TaskID != response.TaskID {
		return nil, repoerrors.ErrTaskNotFound
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, session.TaskID, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	projected.Session = ptrSession(projectSession(session, workspaceID))
	return projected, nil
}

func projectSession(session *taskmodels.TaskSession, workspaceID string) Session {
	return Session{
		ID: session.ID, TaskID: session.TaskID, WorkspaceID: workspaceID,
		SessionIncarnationID: session.QueueIncarnationID,
		Name:                 session.Name, State: string(session.State), AgentProfileID: session.AgentProfileID,
		IsPrimary: session.IsPrimary, StartedAt: session.StartedAt, UpdatedAt: session.UpdatedAt,
	}
}

func ptrSession(session Session) *Session { return &session }

func normalizeFollowUp(request FollowUpRequest) (FollowUpRequest, error) {
	request.Content = strings.TrimSpace(request.Content)
	request.DeliveryMode = strings.TrimSpace(request.DeliveryMode)
	request.ExpectedTurnID = strings.TrimSpace(request.ExpectedTurnID)
	if request.Content == "" || len(request.Content) > taskmodels.MaxInitialPromptSubmissionBytes {
		return FollowUpRequest{}, ErrInvalidFollowUp
	}
	messageID, err := normalizeClientMessageID(request.ClientMessageID)
	if err != nil {
		return FollowUpRequest{}, err
	}
	request.ClientMessageID = messageID
	if request.DeliveryMode == "" {
		request.DeliveryMode = orchestrator.ExternalFollowUpDeliveryQueued
	}
	switch request.DeliveryMode {
	case orchestrator.ExternalFollowUpDeliveryQueued:
		if request.ExpectedTurnID != "" {
			return FollowUpRequest{}, ErrInvalidFollowUp
		}
	case orchestrator.ExternalFollowUpDeliveryInterrupt:
		if request.ExpectedTurnID == "" {
			return FollowUpRequest{}, ErrInvalidFollowUp
		}
	default:
		return FollowUpRequest{}, ErrInvalidFollowUp
	}
	return request, nil
}

func normalizeClientMessageID(value string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", fmt.Errorf("%w: client_message_id must be a UUID", ErrInvalidFollowUp)
	}
	return parsed.String(), nil
}

func externalQueueAdmissionID(userID string, identity messagequeue.QueueSessionIdentity, clientMessageID string) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{
		userID, identity.TaskID, identity.SessionID, identity.SessionIncarnationID, clientMessageID,
	}, "\x00")))
	return messagequeue.ExternalQueueAdmissionIDPrefix + hex.EncodeToString(digest[:])
}

func clampQuestionLimit(limit int) int {
	if limit < 1 {
		return defaultQuestionLimit
	}
	if limit > maxQuestionLimit {
		return maxQuestionLimit
	}
	return limit
}

func encodeQuestionCursor(createdAt time.Time, pendingID string) string {
	value := createdAt.UTC().Format(time.RFC3339Nano) + "|" + pendingID
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeQuestionCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("%w: malformed cursor", ErrInvalidQuestionCursor)
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", ErrInvalidQuestionCursor
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", fmt.Errorf("%w: malformed timestamp", ErrInvalidQuestionCursor)
	}
	return createdAt, parts[1], nil
}

func bundleContext(messages []*taskmodels.Message) string {
	for _, message := range messages {
		if message == nil {
			continue
		}
		if value, ok := message.Metadata["context"].(string); ok {
			return value
		}
	}
	return ""
}

func containsParentQuestion(messages []*taskmodels.Message) bool {
	for _, message := range messages {
		if message == nil {
			continue
		}
		if marker, _ := message.Metadata[taskmodels.MetaKeyParentQuestion].(bool); marker {
			return true
		}
	}
	return false
}

func flooredAgeSeconds(now, createdAt time.Time) int64 {
	age := now.Sub(createdAt)
	if age < 0 {
		return 0
	}
	return int64(age.Seconds())
}
