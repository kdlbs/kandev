package backendapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	agentprojects "github.com/kandev/kandev/internal/projects"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type projectDeliveryQueueAdapter struct {
	orchestrator *orchestrator.Service
}

func (a projectDeliveryQueueAdapter) QueueProjectEvent(
	ctx context.Context,
	taskID, sessionID, eventID, content string,
	metadata map[string]interface{},
) (string, error) {
	if a.orchestrator == nil {
		return "", errors.New("orchestrator is unavailable")
	}
	queue := a.orchestrator.GetMessageQueue()
	if queue == nil {
		return "", errors.New("message queue is unavailable")
	}
	identity, err := queue.ResolveSessionIdentity(ctx, taskID, sessionID)
	if err != nil {
		return "", fmt.Errorf("resolve coordinator queue identity: %w", err)
	}
	queued, _, err := queue.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, identity, eventID, content, "", messagequeue.QueuedByAgent,
		false, nil, metadata, nil,
	)
	if err != nil {
		return "", err
	}
	return queued.ID, nil
}

func (a projectDeliveryQueueAdapter) DrainProjectAutoRun(ctx context.Context, sessionID string) (bool, error) {
	if a.orchestrator == nil {
		return false, nil
	}
	return a.orchestrator.DrainQueuedMessageIfAutoRun(ctx, sessionID)
}

type projectWorkerMessengerAdapter struct {
	tasks        *taskservice.Service
	orchestrator *orchestrator.Service
}

func (a projectWorkerMessengerAdapter) QueueProjectWorkerMessage(
	ctx context.Context,
	coordinatorTaskID, workerTaskID, clientQueueID, message string,
	metadata map[string]interface{},
) error {
	if a.tasks == nil || a.orchestrator == nil {
		return errors.New("worker messenger is unavailable")
	}
	session, err := a.tasks.GetPrimarySession(ctx, workerTaskID)
	if err != nil {
		return fmt.Errorf("worker session is unavailable: %w", err)
	}
	if session == nil {
		return errors.New("worker session is unavailable")
	}
	queue := a.orchestrator.GetMessageQueue()
	if queue == nil {
		return errors.New("message queue is unavailable")
	}
	identity, err := queue.ResolveSessionIdentity(ctx, workerTaskID, session.ID)
	if err != nil {
		return fmt.Errorf("resolve worker queue identity: %w", err)
	}
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	if coordinatorTaskID != "" {
		metadata[messagequeue.MetadataSenderTaskID] = coordinatorTaskID
	}
	_, _, err = queue.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, identity, clientQueueID, message, "", messagequeue.QueuedByAgent, false, nil, metadata, nil,
	)
	return err
}

func (a projectWorkerMessengerAdapter) DrainProjectWorkerMessage(ctx context.Context, workerTaskID string) error {
	if a.tasks == nil || a.orchestrator == nil {
		return errors.New("worker messenger is unavailable")
	}
	session, err := a.tasks.GetPrimarySession(ctx, workerTaskID)
	if err != nil {
		return fmt.Errorf("worker session is unavailable: %w", err)
	}
	if session == nil {
		return errors.New("worker session is unavailable")
	}
	_, err = a.orchestrator.DrainQueuedMessageIfAutoRun(ctx, session.ID)
	return err
}

func (a projectWorkerMessengerAdapter) MessageProjectWorker(
	ctx context.Context,
	coordinatorTaskID, workerTaskID, message string,
	metadata map[string]interface{},
) (string, error) {
	if a.tasks == nil || a.orchestrator == nil {
		return "", errors.New("worker messenger is unavailable")
	}
	var session *models.TaskSession
	var err error
	questionSessionID, _ := metadata["worker_session_id"].(string)
	if questionSessionID != "" {
		session, err = a.tasks.GetTaskSession(ctx, questionSessionID)
		if err == nil && (session == nil || session.TaskID != workerTaskID || session.State != models.TaskSessionStateWaitingForInput) {
			err = errors.New("worker question session is no longer waiting")
		}
	} else {
		session, err = a.tasks.GetPrimarySession(ctx, workerTaskID)
	}
	if err != nil {
		return "", fmt.Errorf("worker session is unavailable: %w", err)
	}
	if session == nil {
		return "", errors.New("worker session is unavailable")
	}
	if _, err := a.orchestrator.PromptTask(ctx, workerTaskID, session.ID, message, "", false, nil, false); err == nil {
		return "sent", nil
	}
	queue := a.orchestrator.GetMessageQueue()
	if queue == nil {
		return "", errors.New("message queue is unavailable")
	}
	identity, err := queue.ResolveSessionIdentity(ctx, workerTaskID, session.ID)
	if err != nil {
		return "", fmt.Errorf("resolve worker queue identity: %w", err)
	}
	if _, err := queue.QueueMessageWithMetadataForSession(ctx, identity, message, "", messagequeue.QueuedByAgent, false, nil, metadata); err != nil {
		return "", err
	}
	_, _, _ = a.orchestrator.SetQueueAutoRunForSession(ctx, identity, true)
	return "queued", nil
}

type projectCoordinatorModeSwitcherAdapter struct {
	tasks        *taskservice.Service
	orchestrator *orchestrator.Service
}

type projectTaskSessionReader interface {
	ListTaskSessions(context.Context, string) ([]*models.TaskSession, error)
}

func (a projectCoordinatorModeSwitcherAdapter) CoordinatorBusyOrPending(ctx context.Context, taskID string) (bool, error) {
	if a.tasks == nil {
		return false, nil
	}
	sessions, err := a.tasks.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, err
	}
	queue := (*messagequeue.Service)(nil)
	if a.orchestrator != nil {
		queue = a.orchestrator.GetMessageQueue()
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if session.State == "STARTING" || session.State == "RUNNING" {
			return true, nil
		}
		if turn, err := a.tasks.GetActiveTurn(ctx, session.ID); err == nil && turn != nil && turn.ID != "" {
			return true, nil
		}
		if a.orchestrator != nil && a.orchestrator.SessionHasLiveClarification(ctx, session.ID) {
			return true, nil
		}
	}
	if queue == nil {
		return false, nil
	}
	return projectSessionsHavePendingQueueInput(ctx, queue, sessions)
}

func projectTaskHasPendingQueueInput(
	ctx context.Context,
	tasks projectTaskSessionReader,
	queue *messagequeue.Service,
	taskID string,
) (bool, error) {
	if queue == nil {
		return false, errors.New("project worker queue is unavailable")
	}
	if tasks == nil || taskID == "" {
		return false, errors.New("project worker session inventory is unavailable")
	}
	sessions, err := tasks.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, err
	}
	return projectSessionsHavePendingQueueInput(ctx, queue, sessions)
}

func projectSessionsHavePendingQueueInput(
	ctx context.Context,
	queue *messagequeue.Service,
	sessions []*models.TaskSession,
) (bool, error) {
	if queue == nil {
		return false, errors.New("project worker queue is unavailable")
	}
	for _, session := range sessions {
		if session == nil || session.ID == "" {
			continue
		}
		entries, _, err := queue.SnapshotSession(ctx, session.ID)
		if err != nil {
			return false, err
		}
		if len(entries) != 0 {
			return true, nil
		}
	}
	return false, nil
}

func (a projectCoordinatorModeSwitcherAdapter) PrepareCoordinatorModeChange(ctx context.Context, taskID string) error {
	if a.tasks == nil || a.orchestrator == nil {
		return errors.New("coordinator process control is unavailable")
	}
	if _, err := a.orchestrator.StopTaskForCoordinator(ctx, taskID); err != nil {
		return err
	}
	if err := a.orchestrator.ClearTaskSessionResumeTokens(ctx, taskID); err != nil {
		return err
	}
	sessions, err := a.tasks.ListTaskSessions(ctx, taskID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if err := a.tasks.ClearProjectCoordinatorNativeSession(ctx, session.ID); err != nil {
			return err
		}
	}
	return nil
}

// enforcedCopilotPolicy defaults closed. A route is eligible only for the
// reviewed Copilot ACP identifier and only when a qualification hook confirms
// the exact binary version, digest, launch shape and effective tool filtering.
type enforcedCopilotPolicy struct {
	qualified func(context.Context, *agentprojects.Project, *settingsmodels.AgentProfile) (bool, string)
}

func (p enforcedCopilotPolicy) EnforcedEligibility(
	ctx context.Context,
	project *agentprojects.Project,
	profile *settingsmodels.AgentProfile,
) (bool, string) {
	if profile == nil {
		return false, "coordinator profile is unavailable"
	}
	if !strings.EqualFold(strings.TrimSpace(profile.AgentID), agents.CopilotACPAgentID) {
		return false, "enforced delegation is only verified for the qualified Copilot ACP route"
	}
	if profile.CLIPassthrough {
		return false, "enforced delegation cannot use CLI passthrough"
	}
	if len(profile.CLIFlags) > 0 {
		return false, "enforced delegation rejects profile CLI flags"
	}
	if strings.TrimSpace(profile.CommandPrefix) != "" {
		return false, "enforced delegation rejects profile command prefixes"
	}
	if len(profile.CopilotSelectedPlugins) > 0 {
		return false, "enforced delegation rejects selected plugins"
	}
	if len(profile.MCPSelectedServers) > 0 {
		return false, "enforced delegation rejects selected MCP servers"
	}
	if p.qualified == nil {
		return false, "enforced delegation route is not qualified"
	}
	return p.qualified(ctx, project, profile)
}

var _ = projectDeliveryQueueAdapter{}
