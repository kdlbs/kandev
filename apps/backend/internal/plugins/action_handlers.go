package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/store"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

// --- Authenticated action relay ---

const (
	actionErrorField              = "error"
	authenticationRequiredMessage = "authentication required"
	sshRuntimeName                = "ssh"
)

type actionHTTPEnvelope struct {
	NotificationFormatter  *formatterActionContext `json:"notificationFormatter,omitempty"`
	NotificationProviderID string                  `json:"notificationProviderId"`
	WorkspaceID            string                  `json:"workspaceId"`
	TaskID                 string                  `json:"taskId"`
	SessionID              string                  `json:"sessionId"`
	RepositoryID           string                  `json:"repositoryId"`
	Body                   json.RawMessage         `json:"body"`
}

// action serves POST /api/plugins/:id/actions/:key. Unlike webhooks, this
// route stays behind the normal authentication middleware: it validates a
// manifest-declared action, independently authorizes its declared resource
// scope, and supplies only that verified context to the plugin subprocess.
func (c *Controller) action(ctx *gin.Context) {
	record, ok := c.activeRecord(ctx)
	if !ok {
		return
	}

	declared, ok := manifestAction(record, ctx.Param("key"))
	if !ok {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "plugin action not found"})
		return
	}
	if !authorizeActionAccess(ctx, declared) {
		return
	}
	cancelManagement := boundFormatterManagement(ctx, declared.ResourceScope)
	defer cancelManagement()

	envelope, ok := readActionEnvelope(ctx, declared.MaxBodyBytes)
	if !ok {
		return
	}
	verified, ok := c.verifyActionContext(ctx, declared.ResourceScope, envelope)
	if !ok {
		return
	}
	var formatterCurrent func() bool
	if declared.ResourceScope == manifest.ActionScopeNotificationProvider {
		release, current, ok := c.beginFormatterAction(ctx, record, verified, envelope.NotificationFormatter)
		if !ok {
			return
		}
		defer release()
		formatterCurrent = current
		verified.NotificationFormatterKey = envelope.NotificationFormatter.FormatterKey
	}
	if c.actionInvoker == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "plugin action unavailable"})
		return
	}

	invokeCtx, cancel := context.WithTimeout(ctx.Request.Context(), pluginActionTimeout)
	defer cancel()
	liveUsage, ok := c.prepareLiveUsageAction(invokeCtx, ctx, record, declared, &verified)
	if !ok {
		return
	}
	resp, err := c.actionInvoker.InvokeAction(invokeCtx, record.ID, dispatchGeneration(record), &pluginsdk.PluginActionRequest{
		ActionKey: ctx.Param("key"),
		Context:   verified,
		Body:      envelope.Body,
	})
	if err == nil {
		err = invokeCtx.Err()
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(invokeCtx.Err(), context.DeadlineExceeded) {
			ctx.JSON(http.StatusGatewayTimeout, gin.H{actionErrorField: "plugin action timed out"})
			return
		}
		if errors.Is(ctx.Request.Context().Err(), context.Canceled) {
			return
		}
		c.log.Warn("plugin action invocation failed", zap.String("plugin", record.ID), zap.String("action", declared.Key), actionFailureDetail(declared.ResourceScope, err))
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "plugin action unavailable"})
		return
	}
	if resp == nil {
		ctx.JSON(http.StatusBadGateway, gin.H{actionErrorField: "plugin returned an empty action response"})
		return
	}
	if len(resp.Body) > actionResponseLimit(declared.ResourceScope) {
		ctx.JSON(http.StatusBadGateway, gin.H{actionErrorField: "plugin action response exceeds maximum size"})
		return
	}
	if formatterCurrent != nil && !formatterCurrent() {
		ctx.JSON(http.StatusConflict, gin.H{actionErrorField: "notification formatter binding changed"})
		return
	}
	if liveUsage != nil && !c.revalidateLiveUsageAction(invokeCtx, ctx, verified, *liveUsage) {
		return
	}
	c.writeActionResponse(ctx, resp)
}

func authorizeActionAccess(ctx *gin.Context, action manifest.Action) bool {
	identity, authenticated := authn.FromGin(ctx)
	if !authenticated || identity.UserID == "" {
		ctx.JSON(http.StatusUnauthorized, gin.H{actionErrorField: authenticationRequiredMessage})
		return false
	}
	switch action.EffectiveAccess() {
	case manifest.ActionAccessAuthenticated:
		return true
	case manifest.ActionAccessAdmin:
		if identity.IsAdmin() {
			return true
		}
		ctx.JSON(http.StatusForbidden, gin.H{actionErrorField: "admin role required"})
		return false
	default:
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "plugin action has invalid access"})
		return false
	}
}

func manifestAction(record *store.Record, key string) (manifest.Action, bool) {
	for _, action := range record.Actions {
		if action.Key == key {
			return action, true
		}
	}
	return manifest.Action{}, false
}

// readActionEnvelope applies the global hard request cap, decodes one JSON
// envelope, and then applies the smaller manifest-declared cap to its raw
// body. Resource selectors never get forwarded inside the untrusted body.
func readActionEnvelope(ctx *gin.Context, maxBodyBytes int) (actionHTTPEnvelope, bool) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxPluginActionEnvelopeBytes)
	decoder := json.NewDecoder(ctx.Request.Body)
	var envelope actionHTTPEnvelope
	if err := decoder.Decode(&envelope); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{actionErrorField: "plugin action request exceeds maximum size"})
		} else {
			ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "invalid plugin action payload"})
		}
		return actionHTTPEnvelope{}, false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "invalid plugin action payload"})
		return actionHTTPEnvelope{}, false
	}
	if len(envelope.Body) > maxBodyBytes {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{actionErrorField: "plugin action body exceeds declared maximum size"})
		return actionHTTPEnvelope{}, false
	}
	return envelope, true
}

// verifyActionContext checks the authenticated actor and resolves exactly the
// selector type declared by the action. The task relationship is host-derived
// and every task/repository lookup runs through the already-authenticated task
// data source, so a caller cannot forge a resource context in action JSON.
func (c *Controller) verifyActionContext(
	ctx *gin.Context, resourceScope string, envelope actionHTTPEnvelope,
) (pluginsdk.VerifiedActionContext, bool) {
	identity, authenticated := authn.FromGin(ctx)
	if !authenticated || identity.UserID == "" {
		ctx.JSON(http.StatusUnauthorized, gin.H{actionErrorField: authenticationRequiredMessage})
		return pluginsdk.VerifiedActionContext{}, false
	}
	if resourceScope == manifest.ActionScopeNotificationProvider {
		return c.verifyNotificationProviderAction(ctx, envelope)
	}
	if envelope.NotificationProviderID != "" || envelope.NotificationFormatter != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "unexpected notification provider selector"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	if c.svc.taskData == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "plugin action authorization unavailable"})
		return pluginsdk.VerifiedActionContext{}, false
	}

	verified := pluginsdk.VerifiedActionContext{ActorID: identity.UserID}
	switch resourceScope {
	case manifest.ActionScopeWorkspace:
		return c.verifyWorkspaceAction(ctx, verified, envelope)
	case manifest.ActionScopeTask:
		return c.verifyTaskAction(ctx, verified, envelope)
	case manifest.ActionScopeRepository:
		return c.verifyRepositoryAction(ctx, verified, envelope)
	default:
		// Manifest validation makes this unreachable for persisted plugins, but
		// retain a fail-closed guard for records created by older host versions.
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "plugin action has invalid resource scope"})
		return pluginsdk.VerifiedActionContext{}, false
	}
}

func (c *Controller) verifyNotificationProviderAction(ctx *gin.Context, envelope actionHTTPEnvelope) (pluginsdk.VerifiedActionContext, bool) {
	if envelope.NotificationProviderID == "" || envelope.WorkspaceID != "" || envelope.TaskID != "" || envelope.SessionID != "" || envelope.RepositoryID != "" {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "notification provider action requires only notificationProviderId"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	identity, _ := authn.FromGin(ctx)
	owner := identity.UserID
	if identity.Synthetic {
		owner = userstore.DefaultUserID
	}
	if c.svc.notificationProviders == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{actionErrorField: "notification provider authorization unavailable"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	if _, err := c.svc.notificationProviders.NotificationProviderType(ctx.Request.Context(), owner, envelope.NotificationProviderID); err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "notification provider not found"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	return pluginsdk.VerifiedActionContext{ActorID: owner, NotificationProviderID: envelope.NotificationProviderID}, true
}

func (c *Controller) verifyWorkspaceAction(
	ctx *gin.Context, verified pluginsdk.VerifiedActionContext, envelope actionHTTPEnvelope,
) (pluginsdk.VerifiedActionContext, bool) {
	if envelope.WorkspaceID == "" || envelope.TaskID != "" || envelope.SessionID != "" || envelope.RepositoryID != "" {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "workspace action requires only workspaceId"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	workspaces, err := c.svc.taskData.ListWorkspaces(ctx.Request.Context())
	if err != nil || !containsWorkspace(workspaces, envelope.WorkspaceID) {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "workspace not found"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	verified.WorkspaceID = envelope.WorkspaceID
	return verified, true
}

func (c *Controller) verifyTaskAction(
	ctx *gin.Context, verified pluginsdk.VerifiedActionContext, envelope actionHTTPEnvelope,
) (pluginsdk.VerifiedActionContext, bool) {
	if envelope.TaskID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "task action requires taskId"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	task, err := c.svc.taskData.GetTask(ctx.Request.Context(), envelope.TaskID)
	if err != nil || task == nil {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "task not found"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	if envelope.WorkspaceID != "" && envelope.WorkspaceID != task.WorkspaceID {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "workspaceId does not match task"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	verified.WorkspaceID = task.WorkspaceID
	verified.TaskID = task.ID
	if envelope.RepositoryID != "" {
		if !taskContainsRepository(task, envelope.RepositoryID) {
			ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "repository not found"})
			return pluginsdk.VerifiedActionContext{}, false
		}
		verified.RepositoryID = envelope.RepositoryID
	}
	if envelope.SessionID == "" {
		return verified, true
	}
	sessionID, headBranch, ok := c.verifyTaskSessionAction(
		ctx, task, envelope.SessionID, verified.RepositoryID,
	)
	if !ok {
		return pluginsdk.VerifiedActionContext{}, false
	}
	verified.SessionID = sessionID
	verified.HeadBranch = headBranch
	return verified, true
}

type sshCloneRecovery func(context.Context, *taskmodels.TaskSession) (*taskmodels.TaskSession, string)

// SetSSHCloneRecovery wires the host's live checkout reader at startup.
func (s *Service) SetSSHCloneRecovery(recoverClone sshCloneRecovery) {
	s.recoverSSHClone = recoverClone
}

func (c *Controller) verifyTaskSessionAction(
	ctx *gin.Context, task *taskmodels.Task, sessionID, repositoryID string,
) (string, string, bool) {
	sessions, err := c.svc.taskData.ListTaskSessions(ctx.Request.Context(), task.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "session not found"})
		return "", "", false
	}
	session := findTaskSession(sessions, task.ID, sessionID)
	if session == nil {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "session not found"})
		return "", "", false
	}
	if repositoryID == "" {
		return session.ID, "", true
	}
	headBranch := sessionRepositoryBranch(session, repositoryID)
	recoveryCode := ""
	if headBranch == "" && len(task.Repositories) == 1 {
		headBranch, recoveryCode = c.recoverSessionBranch(ctx.Request.Context(), task, session, repositoryID)
	}
	if headBranch == "" {
		if recoveryCode != "" {
			status, message := sshCloneRecoveryError(recoveryCode)
			ctx.JSON(status, gin.H{actionErrorField: message, "code": recoveryCode})
			return "", "", false
		}
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "session repository checkout not found"})
		return "", "", false
	}
	return session.ID, headBranch, true
}

func (c *Controller) recoverSessionBranch(
	ctx context.Context,
	task *taskmodels.Task,
	session *taskmodels.TaskSession,
	repositoryID string,
) (string, string) {
	if !eligibleSSHCloneBranchSession(task, session, repositoryID) || !validSSHCloneBranchSlot(session, repositoryID) {
		return "", ""
	}
	branch, recoveryCode := c.recoverLiveSSHCloneBranch(ctx, task, session, repositoryID)
	if branch != "" {
		return branch, ""
	}
	if recoveryCode != "" && recoveryCode != taskmodels.SSHCloneRecoveryCodeUnavailable {
		return "", recoveryCode
	}
	return c.recoverRunningSSHCloneBranch(ctx, task, session, repositoryID, recoveryCode)
}

func eligibleSSHCloneBranchSession(task *taskmodels.Task, session *taskmodels.TaskSession, repositoryID string) bool {
	return task != nil && session != nil && session.ExecutionRuntime == sshRuntimeName &&
		len(task.Repositories) == 1 && task.Repositories[0] != nil &&
		task.Repositories[0].RepositoryID == repositoryID
}

func validSSHCloneBranchSlot(session *taskmodels.TaskSession, repositoryID string) bool {
	if session == nil || len(session.Worktrees) != 1 {
		return false
	}
	slot := session.Worktrees[0]
	return slot != nil && slot.RepositoryID == repositoryID && slot.TaskEnvironmentID != "" &&
		slot.TaskEnvironmentID == session.TaskEnvironmentID && slot.WorktreeID == "" && slot.WorktreePath == ""
}

func (c *Controller) recoverLiveSSHCloneBranch(
	ctx context.Context,
	task *taskmodels.Task,
	session *taskmodels.TaskSession,
	repositoryID string,
) (string, string) {
	if c.svc.recoverSSHClone == nil {
		return "", ""
	}
	current, code := c.svc.recoverSSHClone(ctx, session)
	if current == nil || current.ID != session.ID || current.TaskID != task.ID {
		return "", code
	}
	branch := sessionRepositoryBranch(current, repositoryID)
	if branch == "" || !securityutil.IsValidExpectedBranchName(branch) {
		return "", code
	}
	return branch, ""
}

func (c *Controller) recoverRunningSSHCloneBranch(
	ctx context.Context,
	task *taskmodels.Task,
	session *taskmodels.TaskSession,
	repositoryID string,
	recoveryCode string,
) (string, string) {
	running, err := c.svc.taskData.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil || !validSSHCloneBranchFallback(task, session, repositoryID, running) {
		return "", recoveryCode
	}
	branch := strings.TrimSpace(running.WorktreeBranch)
	if branch == "" {
		if recoveryCode == "" {
			recoveryCode = taskmodels.SSHCloneRecoveryCodeUnavailable
		}
		return "", recoveryCode
	}
	if !securityutil.IsValidExpectedBranchName(branch) {
		return "", taskmodels.SSHCloneRecoveryCodeUnverified
	}
	return branch, ""
}

func validSSHCloneBranchFallback(
	task *taskmodels.Task,
	session *taskmodels.TaskSession,
	repositoryID string,
	running *taskmodels.ExecutorRunning,
) bool {
	if !eligibleSSHCloneBranchSession(task, session, repositoryID) || running == nil ||
		session.AgentExecutionID == "" || running.SessionID != session.ID || running.TaskID != task.ID ||
		string(running.Runtime) != sshRuntimeName || running.AgentExecutionID != session.AgentExecutionID ||
		!validSSHCloneBranchSlot(session, repositoryID) {
		return false
	}
	return validSSHCloneBranchRunningState(running)
}

func validSSHCloneBranchRunningState(running *taskmodels.ExecutorRunning) bool {
	switch running.Status {
	case taskmodels.ExecutorRunningStatusStarting,
		taskmodels.ExecutorRunningStatusRunning,
		taskmodels.ExecutorRunningStatusReady,
		taskmodels.ExecutorRunningStatusPrepared:
		return true
	default:
		return running.IdleSuspensionState == taskmodels.ExecutorIdleSuspensionSuspended && running.Resumable
	}
}

func sshCloneRecoveryError(code string) (int, string) {
	switch code {
	case taskmodels.SSHCloneRecoveryCodeDetached:
		return http.StatusConflict, "SSH checkout has no branch checked out. Check out a branch and retry."
	case taskmodels.SSHCloneRecoveryCodeUnavailable:
		return http.StatusServiceUnavailable, "SSH checkout is unavailable. Reconnect the SSH executor and retry."
	case taskmodels.SSHCloneRecoveryCodeUnready:
		return http.StatusConflict, "SSH checkout branch is not ready yet. Wait for setup to finish and retry."
	case taskmodels.SSHCloneRecoveryCodeChanged:
		return http.StatusConflict, "SSH checkout changed while its branch was being verified. Retry the action."
	case taskmodels.SSHCloneRecoveryCodeUnverified:
		return http.StatusConflict, "SSH checkout branch could not be verified. Check out a named branch and retry."
	default:
		return http.StatusConflict, "SSH checkout branch could not be verified. Ensure it is available and retry."
	}
}

func findTaskSession(sessions []*taskmodels.TaskSession, taskID, sessionID string) *taskmodels.TaskSession {
	for _, session := range sessions {
		if session != nil && session.ID == sessionID && session.TaskID == taskID {
			return session
		}
	}
	return nil
}

func sessionRepositoryBranch(session *taskmodels.TaskSession, repositoryID string) string {
	for _, worktree := range session.Worktrees {
		if worktree != nil && worktree.RepositoryID == repositoryID {
			return strings.TrimSpace(worktree.WorktreeBranch)
		}
	}
	return ""
}

func taskContainsRepository(task *taskmodels.Task, repositoryID string) bool {
	for _, repository := range task.Repositories {
		if repository != nil && repository.RepositoryID == repositoryID {
			return true
		}
	}
	return false
}

func (c *Controller) verifyRepositoryAction(
	ctx *gin.Context, verified pluginsdk.VerifiedActionContext, envelope actionHTTPEnvelope,
) (pluginsdk.VerifiedActionContext, bool) {
	if envelope.WorkspaceID == "" || envelope.RepositoryID == "" || envelope.TaskID != "" || envelope.SessionID != "" {
		ctx.JSON(http.StatusBadRequest, gin.H{actionErrorField: "repository action requires workspaceId and repositoryId"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	repositories, err := c.svc.taskData.ListRepositories(ctx.Request.Context(), envelope.WorkspaceID)
	if err != nil || !containsRepository(repositories, envelope.RepositoryID) {
		ctx.JSON(http.StatusNotFound, gin.H{actionErrorField: "repository not found"})
		return pluginsdk.VerifiedActionContext{}, false
	}
	verified.WorkspaceID = envelope.WorkspaceID
	verified.RepositoryID = envelope.RepositoryID
	return verified, true
}

func containsWorkspace(workspaces []*taskmodels.Workspace, workspaceID string) bool {
	for _, workspace := range workspaces {
		if workspace != nil && workspace.ID == workspaceID {
			return true
		}
	}
	return false
}

func containsRepository(repositories []*taskmodels.Repository, repositoryID string) bool {
	for _, repository := range repositories {
		if repository != nil && repository.ID == repositoryID {
			return true
		}
	}
	return false
}

var allowedActionResponseHeaders = map[string]struct{}{
	"Cache-Control":                        {},
	contentTypeHeader:                      {},
	http.CanonicalHeaderKey("ETag"):        {},
	http.CanonicalHeaderKey("Retry-After"): {},
}

// writeActionResponse exposes only the small, browser-safe header surface an
// authenticated action needs. It deliberately excludes redirects, cookies,
// content length/encoding, and arbitrary X-* headers from plugin control.
func (c *Controller) writeActionResponse(ctx *gin.Context, response *pluginsdk.PluginActionResponse) {
	responseStatus := response.Status
	if responseStatus == 0 {
		responseStatus = http.StatusOK
	}
	if responseStatus < 200 || responseStatus > 599 {
		ctx.JSON(http.StatusBadGateway, gin.H{actionErrorField: "plugin returned an invalid action status"})
		return
	}
	for key, value := range response.Headers {
		canonicalKey := http.CanonicalHeaderKey(key)
		if _, allowed := allowedActionResponseHeaders[canonicalKey]; !allowed || strings.ContainsAny(value, "\r\n") {
			continue
		}
		ctx.Writer.Header().Set(canonicalKey, value)
	}
	if ctx.Writer.Header().Get(contentTypeHeader) == "" {
		ctx.Writer.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
	}
	ctx.Writer.WriteHeader(responseStatus)
	_, _ = ctx.Writer.Write(response.Body)
}
