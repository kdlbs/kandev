package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
)

// EnvironmentDestroyer tears down the runtime resources recorded on a TaskEnvironment.
// Implemented by an adapter over the lifecycle.Manager and worktree.Manager.
// Worktree destruction preserves the underlying branch — user data that hasn't been
// pushed is never deleted by reset.
type EnvironmentDestroyer interface {
	// DestroyContainer tears down the environment's container. It takes the
	// environment, not a bare container ID: the ID alone does not say which
	// daemon owns it, and a remote Docker container lives on another host.
	DestroyContainer(ctx context.Context, env *models.TaskEnvironment) error
	DestroySandbox(ctx context.Context, sandboxID, executionID string) error
	DestroyWorktree(ctx context.Context, worktreeID string) error
	// PushEnvironmentBranch pushes the branch of every worktree in the environment that
	// has unpushed commits. Returns an error if any push fails; callers can decide
	// whether to abort the reset on failure.
	PushEnvironmentBranch(ctx context.Context, env *models.TaskEnvironment) error
	// GetContainerLiveStatus returns a real-time snapshot of the environment's
	// container, or nil when the executor type doesn't have a container layer.
	GetContainerLiveStatus(ctx context.Context, env *models.TaskEnvironment) (*ContainerLiveStatus, error)
}

type pluginExecutorEnvironmentDestroyer interface {
	DestroyPluginExecutorEnvironment(ctx context.Context, env *models.TaskEnvironment) error
}

type pluginExecutorEnvironmentStatusReader interface {
	GetPluginExecutorEnvironmentStatus(ctx context.Context, record *models.ExecutorRunning) (*models.PluginExecutorEnvironmentStatus, error)
}

type remoteExecutionMetricsReader interface {
	GetExecutionMetrics(ctx context.Context, taskID, sessionID, executionID string) (*metrics.ExecutionMetricsSnapshot, bool)
}

func (s *Service) SetRemoteExecutionMetricsReader(reader remoteExecutionMetricsReader) {
	s.remoteMetricsMu.Lock()
	s.remoteMetricsReader = reader
	s.remoteMetricsMu.Unlock()
}

// GetTaskRemoteExecutionMetrics returns a recent sample only when the requested
// session still owns the current remote execution for this task.
func (s *Service) GetTaskRemoteExecutionMetrics(
	ctx context.Context,
	taskID, sessionID string,
) (*metrics.ExecutionMetricsSnapshot, error) {
	if taskID == "" || sessionID == "" {
		return nil, nil
	}
	session, err := s.sessions.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get task session for remote metrics: %w", err)
	}
	if session == nil || session.TaskID != taskID {
		return nil, nil
	}
	running, err := s.executors.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrExecutorRunningNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get running execution for remote metrics: %w", err)
	}
	if !isCurrentRemoteMetricsIdentity(session, running) {
		return nil, nil
	}
	s.remoteMetricsMu.RLock()
	reader := s.remoteMetricsReader
	s.remoteMetricsMu.RUnlock()
	if reader == nil {
		return nil, nil
	}
	snapshot, _ := reader.GetExecutionMetrics(ctx, taskID, sessionID, running.AgentExecutionID)
	return snapshot, nil
}

func isCurrentRemoteMetricsIdentity(session *models.TaskSession, running *models.ExecutorRunning) bool {
	if session == nil || running == nil || session.TaskID == "" || session.ID == "" ||
		running.TaskID != session.TaskID || running.SessionID != session.ID ||
		session.AgentExecutionID == "" || running.AgentExecutionID == "" ||
		session.AgentExecutionID != running.AgentExecutionID {
		return false
	}
	return running.Runtime.IsContainerized() || running.Runtime == agentruntime.RuntimeSSH
}

// ContainerLiveStatus mirrors lifecycle.ContainerLiveStatus for the task service
// layer so the EnvironmentDestroyer interface doesn't import lifecycle types.
type ContainerLiveStatus struct {
	ContainerID string `json:"container_id"`
	State       string `json:"state"`
	Status      string `json:"status"`
	StartedAt   string `json:"started_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	ExitCode    int    `json:"exit_code,omitempty"`
	Health      string `json:"health,omitempty"`
	Missing     bool   `json:"missing,omitempty"`
}

// SSHLiveStatus surfaces the SSH-runtime fields needed by the Executor
// Settings popover for an SSH-backed task: where the agent is running
// (host/user/workdir), the local port forward we set up for the agent
// stream, and the remote agentctl process info. Sourced from the latest
// running ExecutorRunning row for the task's most recent session — the
// SSH executor writes these metadata keys in CreateInstance and we just
// project them back out here.
type SSHLiveStatus struct {
	Host               string `json:"host,omitempty"`
	Port               int    `json:"port,omitempty"`
	User               string `json:"user,omitempty"`
	RemoteTaskDir      string `json:"remote_task_dir,omitempty"`
	RemoteAgentctlPID  int    `json:"remote_agentctl_pid,omitempty"`
	RemoteAgentctlPort int    `json:"remote_agentctl_port,omitempty"`
	LocalForwardPort   int    `json:"local_forward_port,omitempty"`
	Fingerprint        string `json:"fingerprint,omitempty"`
}

// ResetOptions controls destructive behavior of ResetTaskEnvironment.
type ResetOptions struct {
	// PushBranch pushes the branch of every worktree with unpushed commits before
	// teardown. If any push fails, ResetTaskEnvironment aborts and the environment stays intact.
	PushBranch bool
}

// SessionRunningChecker reports whether a session has a live executor running.
// Used by ResetTaskEnvironment to block resets when the user still has an agent
// attached to the environment.
type SessionRunningChecker interface {
	IsAnySessionRunningForTask(ctx context.Context, taskID string) (bool, error)
}

// taskEnvironmentResetClaimer reserves an environment reset behind the
// durable cleanup barrier. It is optional so lightweight service test doubles
// and integrations that do not persist cleanup jobs retain their legacy
// behavior.
type taskEnvironmentResetClaimer interface {
	ClaimTaskEnvironmentReset(ctx context.Context, taskID, environmentID string, expectedGeneration int64, operationID string) (string, error)
	ReleaseTaskEnvironmentReset(ctx context.Context, jobID string, state models.TaskResourceCleanupState, errStr string) error
}

// ErrSessionRunning is returned by ResetTaskEnvironment when at least one session
// on the task is still actively running and the caller must stop it first.
var ErrSessionRunning = errors.New("active session is running on this task; stop it before resetting the environment")

// ErrNoEnvironment is returned when the task has no TaskEnvironment to reset.
var ErrNoEnvironment = errors.New("no environment exists for this task")

// ErrBranchPushFailed is returned when the push requested before a reset fails.
// The reset stops before teardown, so the environment is unchanged.
var ErrBranchPushFailed = errors.New("branch push failed; the environment was not reset")

// SetEnvironmentDestroyer wires the runtime-resource destroyer used by ResetTaskEnvironment.
func (s *Service) SetEnvironmentDestroyer(d EnvironmentDestroyer) {
	s.envDestroyer = d
}

// SetSessionRunningChecker wires a custom running-session guard. When unset, the
// service falls back to a default implementation over the existing session repo.
func (s *Service) SetSessionRunningChecker(c SessionRunningChecker) {
	s.sessionRunningChecker = c
}

// GetTaskEnvironmentLiveStatus returns a real-time snapshot of the task's
// container, plus the recorded TaskEnvironment row. Returns (nil, nil) when
// the task has no environment yet. Callers (e.g. Executor Settings popover)
// poll this endpoint to surface live state changes.
func (s *Service) GetTaskEnvironmentLiveStatus(ctx context.Context, taskID string) (*ContainerLiveStatus, error) {
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil || env == nil {
		return nil, err
	}
	if env.ContainerID == "" || s.envDestroyer == nil {
		return nil, nil
	}
	return s.envDestroyer.GetContainerLiveStatus(ctx, env)
}

// GetPluginExecutorEnvironmentStatus returns a safe live status projection for
// the task's latest plugin-backed executor, when one is present.
func (s *Service) GetPluginExecutorEnvironmentStatus(ctx context.Context, taskID string) (*models.PluginExecutorEnvironmentStatus, error) {
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil || env == nil || env.ExecutorType != string(models.ExecutorTypePluginRemote) {
		return nil, err
	}
	running, err := s.latestRunningForTask(ctx, taskID)
	if err != nil || running == nil {
		return nil, err
	}
	reader, ok := s.envDestroyer.(pluginExecutorEnvironmentStatusReader)
	if !ok {
		return &models.PluginExecutorEnvironmentStatus{State: "unknown", Retention: "unknown", Reason: "provider_unavailable"}, nil
	}
	return reader.GetPluginExecutorEnvironmentStatus(ctx, running)
}

// GetSSHLiveStatus returns the SSH-specific runtime info for the task's
// most recent session, or (nil, nil) when the task has no environment yet
// or the environment isn't SSH-backed. The SSH executor writes these
// fields into ExecutorRunning.Metadata in CreateInstance; here we just
// look up the latest session's row and project the keys back out. We
// don't probe the remote here — that's GetRemoteStatus's job — because
// the popover polls this endpoint and a per-poll SSH dial would be both
// slow and a lot of TCP traffic.
func (s *Service) GetSSHLiveStatus(ctx context.Context, taskID string) (*SSHLiveStatus, error) {
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil || env == nil {
		return nil, err
	}
	if !sshLiveStatusApplies(env.ExecutorType) {
		return nil, nil
	}
	running, err := s.latestRunningForTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if running == nil || running.Metadata == nil {
		return nil, nil
	}
	return buildSSHLiveStatus(running.Metadata), nil
}

// latestRunningForTask picks the newest ExecutorRunning row across the
// task's sessions. Sessions are returned newest-first by the repository
// today; if that ever changes the popover would silently surface stale
// data, so this helper is defensive: it walks every session and keeps
// the row with the latest StartedAt.
//
// Repository errors are surfaced so the popover handler can log + omit
// the ssh block instead of silently rendering "no SSH live status" on
// every poll after a transient storage blip. The one "expected
// missing" case (a session with no running row) is matched against
// models.ErrExecutorRunningNotFound and skipped quietly.
func (s *Service) latestRunningForTask(ctx context.Context, taskID string) (*models.ExecutorRunning, error) {
	sessions, err := s.sessions.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task sessions: %w", err)
	}
	var latest *models.ExecutorRunning
	for _, sess := range sessions {
		if sess == nil {
			continue
		}
		running, err := s.executors.GetExecutorRunningBySessionID(ctx, sess.ID)
		if err != nil {
			if errors.Is(err, models.ErrExecutorRunningNotFound) {
				continue
			}
			return nil, fmt.Errorf("get executor running for session %s: %w", sess.ID, err)
		}
		if running == nil {
			continue
		}
		if latest == nil || running.CreatedAt.After(latest.CreatedAt) {
			latest = running
		}
	}
	return latest, nil
}

// buildSSHLiveStatus projects the SSH metadata keys onto the live-status
// shape. Pure function so the projection contract is unit-testable.
// sshLiveStatusApplies reports whether an executor reaches its workspace over
// SSH, and therefore records connection metadata worth surfacing. Remote
// Docker qualifies: its daemon is reached over the same transport and its
// instances carry the same metadata keys, and the environment popover needs
// the host to describe how to reach the container at all.
func sshLiveStatusApplies(executorType string) bool {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeSSH, models.ExecutorTypeRemoteDocker:
		return true
	default:
		return false
	}
}

func buildSSHLiveStatus(md map[string]interface{}) *SSHLiveStatus {
	status := &SSHLiveStatus{
		Host:          mdString(md, "ssh_host"),
		User:          mdString(md, "ssh_user"),
		RemoteTaskDir: mdString(md, "ssh_remote_task_dir"),
		Fingerprint:   mdString(md, "ssh_host_fingerprint"),
	}
	status.Port = mdInt(md, "ssh_port")
	status.RemoteAgentctlPID = mdInt(md, "ssh_remote_agentctl_pid")
	status.RemoteAgentctlPort = mdInt(md, "ssh_remote_agentctl_port")
	status.LocalForwardPort = mdInt(md, "ssh_local_forward_port")
	return status
}

func mdString(md map[string]interface{}, key string) string {
	if v, ok := md[key].(string); ok {
		return v
	}
	return ""
}

func mdInt(md map[string]interface{}, key string) int {
	switch v := md[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		// SSH executor stores numeric metadata as strings (strconv.Itoa) so
		// every JSON round-trip preserves the value verbatim. Tolerate both.
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0
		}
		return n
	default:
		return 0
	}
}

// checkAnySessionRunning delegates to the configured checker or falls back to
// the default (session has an ExecutorRunning row).
func (s *Service) checkAnySessionRunning(ctx context.Context, taskID string) (bool, error) {
	if s.sessionRunningChecker != nil {
		return s.sessionRunningChecker.IsAnySessionRunningForTask(ctx, taskID)
	}
	return s.isAnySessionRunning(ctx, taskID)
}

// isAnySessionRunning is the default SessionRunningChecker: a session is running
// if it has an ExecutorRunning row and is actively starting or processing a turn.
// Idle sessions can keep an executor row so terminals and resumed prompts have
// a live workspace, but Reset Environment must still be able to tear that
// workspace down once the agent is waiting for input.
func (s *Service) isAnySessionRunning(ctx context.Context, taskID string) (bool, error) {
	sessions, err := s.sessions.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, err
	}
	return s.anySessionBlocksReset(ctx, sessions)
}

func (s *Service) anySessionBlocksReset(ctx context.Context, sessions []*models.TaskSession) (bool, error) {
	for _, sess := range sessions {
		if sess == nil {
			continue
		}
		running, err := s.executors.GetExecutorRunningBySessionID(ctx, sess.ID)
		if err != nil {
			if errors.Is(err, models.ErrExecutorRunningNotFound) {
				continue
			}
			return false, err
		}
		if running != nil && sessionBlocksEnvironmentReset(sess.State) {
			return true, nil
		}
	}
	return false, nil
}

// environmentInUse reports whether a session of the owning task, or one that
// inherited the environment, is starting or processing a turn.
func (s *Service) environmentInUse(ctx context.Context, env *models.TaskEnvironment) (bool, error) {
	running, err := s.checkAnySessionRunning(ctx, env.TaskID)
	if err != nil || running {
		return running, err
	}
	inherited, err := s.inheritedEnvironmentSessions(ctx, env)
	if err != nil {
		return false, err
	}
	return s.anySessionBlocksReset(ctx, inherited)
}

// inheritedEnvironmentSessions returns the sessions of other tasks that run in
// the environment.
func (s *Service) inheritedEnvironmentSessions(
	ctx context.Context, env *models.TaskEnvironment,
) ([]*models.TaskSession, error) {
	bound, err := s.sessions.ListTaskSessionsByTaskEnvironment(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(bound, func(session *models.TaskSession) bool {
		return session == nil || session.TaskID == env.TaskID
	}), nil
}

func sessionBlocksEnvironmentReset(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateStarting || state == models.TaskSessionStateRunning
}

// GetTaskEnvironmentByTaskID returns the active task environment for a task.
// Returns nil if no environment exists yet.
func (s *Service) GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error) {
	return s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
}

// GetSessionTaskEnvironment returns the environment the session runs in: the
// task's own, or the one its session inherited from another task, such as an
// office handoff parent. It returns nil when the session has no environment.
func (s *Service) GetSessionTaskEnvironment(ctx context.Context, session *models.TaskSession) (*models.TaskEnvironment, error) {
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, session.TaskID)
	if err != nil || env != nil || session.TaskEnvironmentID == "" {
		return env, err
	}
	env, err = s.taskEnvironments.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return nil, nil
	}
	return env, err
}

// SessionEnvironmentRemoved reports whether the environment the session is
// bound to no longer exists. A reset deletes that row; the session cannot
// continue and a new session launches into a new environment.
func (s *Service) SessionEnvironmentRemoved(ctx context.Context, session *models.TaskSession) (bool, error) {
	if session.TaskEnvironmentID == "" {
		return false, nil
	}
	_, err := s.taskEnvironments.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return true, nil
	}
	return false, err
}

// claimTaskEnvironmentReset takes the task cleanup barrier for a reset, then
// checks session activity again. A session that started between the first
// check and the claim, such as an environment reload, wins and the claim is
// cancelled; a starter that reads the barrier after writing STARTING backs
// off instead.
func (s *Service) claimTaskEnvironmentReset(
	ctx context.Context,
	taskID string,
	env *models.TaskEnvironment,
) (taskEnvironmentResetClaimer, string, error) {
	claimer, ok := s.taskEnvironments.(taskEnvironmentResetClaimer)
	if !ok {
		return nil, "", nil
	}
	jobID, err := claimer.ClaimTaskEnvironmentReset(
		ctx,
		taskID,
		env.ID,
		env.OwnershipGeneration,
		fmt.Sprintf("task-environment-reset:%s", uuid.NewString()),
	)
	if err != nil {
		return nil, "", fmt.Errorf("claim environment reset: %w", err)
	}
	running, err := s.environmentInUse(ctx, env)
	if err != nil || running {
		state := models.TaskResourceCleanupStateCancelled
		if releaseErr := claimer.ReleaseTaskEnvironmentReset(context.WithoutCancel(ctx), jobID, state, ""); releaseErr != nil {
			s.logger.Warn("failed to cancel task environment reset barrier",
				zap.String("task_id", taskID), zap.String("cleanup_job_id", jobID), zap.Error(releaseErr))
		}
		if err != nil {
			return nil, "", fmt.Errorf("check running sessions after reset claim: %w", err)
		}
		return nil, "", ErrSessionRunning
	}
	return claimer, jobID, nil
}

// ResetTaskEnvironment tears down the task's current environment (container/sandbox/worktree)
// and deletes the TaskEnvironment row, so the next session launch starts fresh.
//
// Guards:
//   - No environment → ErrNoEnvironment
//   - A session of the task, or one that inherited the environment, is actively
//     running → ErrSessionRunning
//
// Cleanup is best-effort per resource. If any resource fails to destroy, the
// TaskEnvironment row is preserved so the user can retry. Success deletes the row.
//
// If opts.PushBranch is set, unpushed commits are pushed before teardown; a failed push
// aborts the reset and leaves the environment intact so the user can investigate.
func (s *Service) ResetTaskEnvironment(ctx context.Context, taskID string, opts ResetOptions) error {
	if err := s.AuthorizeTaskScope(ctx, taskID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("lookup environment: %w", err)
	}
	if env == nil {
		return ErrNoEnvironment
	}

	// Fail closed: if the running-session check itself errors (DB hiccup,
	// locked table) we cannot prove the task is idle and must abort rather
	// than risk destroying a container or sandbox while an agent is still
	// writing to it.
	running, err := s.environmentInUse(ctx, env)
	if err != nil {
		return fmt.Errorf("check running sessions before reset: %w", err)
	}
	if running {
		return ErrSessionRunning
	}

	resetClaimer, resetJobID, err := s.claimTaskEnvironmentReset(ctx, taskID, env)
	if err != nil {
		return err
	}
	releaseReset := func(state models.TaskResourceCleanupState, releaseErr error) {
		if resetClaimer == nil || resetJobID == "" {
			return
		}
		lastError := ""
		if releaseErr != nil {
			lastError = releaseErr.Error()
		}
		if err := resetClaimer.ReleaseTaskEnvironmentReset(context.WithoutCancel(ctx), resetJobID, state, lastError); err != nil {
			s.logger.Warn("failed to finalize task environment reset barrier",
				zap.String("task_id", taskID),
				zap.String("env_id", env.ID),
				zap.String("cleanup_job_id", resetJobID),
				zap.Error(err))
		}
	}

	s.logger.Info("resetting task environment",
		zap.String("task_id", taskID),
		zap.String("env_id", env.ID),
		zap.String("executor_type", env.ExecutorType),
		zap.String("container_id", env.ContainerID),
		zap.String("sandbox_id", env.SandboxID),
		zap.Int("worktree_count", len(environmentWorktreeIDs(env))),
		zap.Bool("push_branch", opts.PushBranch))

	if opts.PushBranch {
		if s.envDestroyer == nil {
			err := fmt.Errorf("environment destroyer not configured; cannot push branch")
			releaseReset(models.TaskResourceCleanupStateFailed, err)
			return err
		}
		if err := s.envDestroyer.PushEnvironmentBranch(ctx, env); err != nil {
			releaseReset(models.TaskResourceCleanupStateFailed, err)
			return fmt.Errorf("%w: %w", ErrBranchPushFailed, err)
		}
	}
	cleanupCtx := ctx
	if resetJobID != "" {
		cleanupCtx = recoveryclaim.WithTaskCleanupJob(cleanupCtx, recoveryclaim.TaskCleanupJob{ID: resetJobID, TaskID: taskID})
	}
	if retained, err := s.resetRetainedKubernetesSandbox(cleanupCtx, env); err != nil {
		releaseReset(models.TaskResourceCleanupStateFailed, err)
		return err
	} else if retained {
		releaseReset(models.TaskResourceCleanupStateSucceeded, nil)
		return nil
	}
	if err := s.stopEnvironmentExecutions(cleanupCtx, env); err != nil {
		releaseReset(models.TaskResourceCleanupStateFailed, err)
		return err
	}
	if err := s.teardownEnvironmentResources(cleanupCtx, env); err != nil {
		releaseReset(models.TaskResourceCleanupStateFailed, err)
		return err
	}

	if err := s.taskEnvironments.DeleteTaskEnvironment(cleanupCtx, env.ID); err != nil {
		releaseReset(models.TaskResourceCleanupStateFailed, err)
		return fmt.Errorf("delete task environment row: %w", err)
	}
	releaseReset(models.TaskResourceCleanupStateSucceeded, nil)
	s.logger.Info("task environment reset complete",
		zap.String("task_id", taskID),
		zap.String("env_id", env.ID))
	return nil
}

const environmentResetStopReason = "task environment reset"

// stopEnvironmentExecutions ends every idle agent execution in the environment,
// including those of tasks that inherited it, and waits for each before
// teardown, so no agent keeps running in a deleted workspace. Each stop is explicitly owned: the session is not
// marked failed, and it reports its environment as removed.
func (s *Service) stopEnvironmentExecutions(ctx context.Context, env *models.TaskEnvironment) error {
	targets, err := s.environmentStopTargets(ctx, env)
	if err != nil {
		return fmt.Errorf("list agent executions before reset: %w", err)
	}
	s.registerTaskRuntimeStopOwners(targets, true)
	outcome := s.stopTaskRuntimeTargetsWithTaskDeleted(ctx, env.TaskID, targets, environmentResetStopReason,
		"failed to stop agent execution before environment reset", false, true)
	if len(outcome.failed) > 0 {
		return fmt.Errorf("stop %d agent execution(s) before environment reset", len(outcome.failed))
	}
	return nil
}

// environmentStopTargets returns the live executions of the owning task's
// sessions, except those bound to another environment, and of the sessions of
// other tasks that inherited the environment.
func (s *Service) environmentStopTargets(ctx context.Context, env *models.TaskEnvironment) ([]taskStopTarget, error) {
	if s.executionStopper == nil || s.executors == nil {
		return nil, nil
	}
	own, err := s.sessions.ListTaskSessions(ctx, env.TaskID)
	if err != nil {
		return nil, err
	}
	own = slices.DeleteFunc(own, func(session *models.TaskSession) bool {
		return session == nil || (session.TaskEnvironmentID != "" && session.TaskEnvironmentID != env.ID)
	})
	inherited, err := s.inheritedEnvironmentSessions(ctx, env)
	if err != nil {
		return nil, err
	}
	var rows []*models.ExecutorRunning
	for _, session := range append(own, inherited...) {
		running, err := s.executors.GetExecutorRunningBySessionID(ctx, session.ID)
		if errors.Is(err, models.ErrExecutorRunningNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, running)
	}
	return mergeTaskStopTargets(taskStopTargetsFromRunningRows(rows), nil), nil
}

// teardownEnvironmentResources destroys runtime resources (container/sandbox/worktree)
// recorded on a TaskEnvironment. Best-effort per resource: every resource is
// attempted even when an earlier one fails, and all failures are joined into a
// single error so a stuck container can't permanently orphan the worktree.
// On any non-idempotent error, the caller should preserve the row so the user
// can retry.
func (s *Service) teardownEnvironmentResources(ctx context.Context, env *models.TaskEnvironment) error {
	return s.teardownEnvironmentResourcesWithWorktrees(ctx, env, true)
}

func (s *Service) teardownEnvironmentRuntimeResources(ctx context.Context, env *models.TaskEnvironment) error {
	return s.teardownEnvironmentResourcesWithWorktrees(ctx, env, false)
}

func (s *Service) teardownEnvironmentResourcesWithWorktrees(
	ctx context.Context, env *models.TaskEnvironment, includeWorktrees bool,
) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if err := s.teardownKubernetesEnvironment(ctx, env); err != nil {
		return err
	}

	worktreeIDs := environmentWorktreeIDs(env)
	if !environmentHasResources(env, includeWorktrees, worktreeIDs) {
		return nil
	}
	if s.envDestroyer == nil {
		return fmt.Errorf("environment destroyer not configured; cannot tear down resources")
	}

	var errs []error
	contextError := func() error {
		if cause := context.Cause(ctx); cause != nil {
			return errors.Join(errors.Join(errs...), cause)
		}
		return nil
	}
	if env.ExecutorType == string(models.ExecutorTypePluginRemote) {
		if err := contextError(); err != nil {
			return err
		}
		pluginDestroyer, ok := s.envDestroyer.(pluginExecutorEnvironmentDestroyer)
		if !ok {
			return errors.New("plugin executor environment destroyer is unavailable")
		}
		if err := pluginDestroyer.DestroyPluginExecutorEnvironment(ctx, env); err != nil {
			errs = append(errs, fmt.Errorf("destroy plugin executor environment %s: %w", env.ID, err))
		}
	}
	if env.ContainerID != "" {
		if err := contextError(); err != nil {
			return err
		}
		if err := s.envDestroyer.DestroyContainer(ctx, env); err != nil {
			errs = append(errs, fmt.Errorf("destroy container %s: %w", env.ContainerID, err))
		}
	}
	if env.SandboxID != "" {
		if err := contextError(); err != nil {
			return err
		}
		if err := s.envDestroyer.DestroySandbox(ctx, env.SandboxID, ""); err != nil {
			errs = append(errs, fmt.Errorf("destroy sandbox %s: %w", env.SandboxID, err))
		}
	}
	if includeWorktrees {
		var stopErr error
		errs, stopErr = s.destroyEnvironmentWorktrees(ctx, worktreeIDs, errs)
		if stopErr != nil {
			return errors.Join(errors.Join(errs...), stopErr)
		}
	}
	if err := contextError(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

func environmentHasResources(env *models.TaskEnvironment, includeWorktrees bool, worktreeIDs []string) bool {
	return env.ContainerID != "" || env.SandboxID != "" || env.ExecutorType == string(models.ExecutorTypePluginRemote) ||
		(includeWorktrees && len(worktreeIDs) > 0)
}

func (s *Service) destroyEnvironmentWorktrees(
	ctx context.Context, worktreeIDs []string, errs []error,
) ([]error, error) {
	for _, worktreeID := range worktreeIDs {
		if cause := context.Cause(ctx); cause != nil {
			return errs, cause
		}
		if err := s.envDestroyer.DestroyWorktree(ctx, worktreeID); err != nil &&
			!errors.Is(err, worktree.ErrWorktreeNotFound) {
			errs = append(errs, fmt.Errorf("destroy worktree %s: %w", worktreeID, err))
		}
	}
	return errs, nil
}

// environmentWorktreeIDs returns the physical worktree identities recorded on
// the environment's repository rows.
func environmentWorktreeIDs(env *models.TaskEnvironment) []string {
	if env == nil {
		return nil
	}
	var ids []string
	for _, repo := range env.Repos {
		if repo != nil && repo.WorktreeID != "" {
			ids = append(ids, repo.WorktreeID)
		}
	}
	return ids
}
