package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const agentSubscriptionPanelHistoryLimit = 50

type agentSubscriptionPanelService interface {
	ListAgentSubscriptionsForTaskPanel(context.Context, string) ([]*models.AgentSubscription, error)
	GetAgentSubscription(context.Context, string) (*models.AgentSubscription, error)
	EndAgentSubscription(
		context.Context,
		string,
		models.AgentSubscriptionEndReason,
	) (*models.AgentSubscription, bool, error)
}

type TaskPRAutomationSummary struct {
	Provider string   `json:"provider"`
	Number   int      `json:"number"`
	URL      string   `json:"url"`
	Title    string   `json:"title,omitempty"`
	Switches []string `json:"switches"`
}

type TaskPRAutomationSummaryReader interface {
	ListTaskPRAutomationSummaries(context.Context, string) ([]TaskPRAutomationSummary, error)
}

type agentSubscriptionPanelItem struct {
	ID                     string                                        `json:"id"`
	SubscriberTaskID       string                                        `json:"subscriber_task_id"`
	SubscriberSessionID    string                                        `json:"subscriber_session_id"`
	SubscriberTaskTitle    string                                        `json:"subscriber_task_title,omitempty"`
	SubscriberSessionName  string                                        `json:"subscriber_session_name,omitempty"`
	TargetKind             models.AgentSubscriptionTargetKind            `json:"target_kind"`
	TargetKey              string                                        `json:"target_key"`
	TargetTaskID           string                                        `json:"target_task_id"`
	TargetSessionID        string                                        `json:"target_session_id,omitempty"`
	TargetURL              string                                        `json:"target_url,omitempty"`
	TargetLabel            string                                        `json:"target_label,omitempty"`
	TargetTaskTitle        string                                        `json:"target_task_title,omitempty"`
	TargetSessionName      string                                        `json:"target_session_name,omitempty"`
	TargetRef              json.RawMessage                               `json:"target_ref,omitempty"`
	Mode                   models.AgentSubscriptionMode                  `json:"mode"`
	Events                 []string                                      `json:"events"`
	Status                 models.AgentSubscriptionStatus                `json:"status"`
	EndReason              models.AgentSubscriptionEndReason             `json:"end_reason,omitempty"`
	Revision               int64                                         `json:"revision"`
	Occurrences            map[string]models.AgentSubscriptionOccurrence `json:"occurrences,omitempty"`
	LastEvent              string                                        `json:"last_event,omitempty"`
	LastWakeAt             *time.Time                                    `json:"last_wake_at,omitempty"`
	LastRecipientSessionID string                                        `json:"last_recipient_session_id,omitempty"`
	WakeCount              int64                                         `json:"wake_count"`
	LastObservedAt         *time.Time                                    `json:"last_observed_at,omitempty"`
	CreatedAt              time.Time                                     `json:"created_at"`
	UpdatedAt              time.Time                                     `json:"updated_at"`
	EndedAt                *time.Time                                    `json:"ended_at,omitempty"`
}

type agentSubscriptionsPanelResponse struct {
	Watching     []agentSubscriptionPanelItem `json:"watching"`
	WatchedBy    []agentSubscriptionPanelItem `json:"watched_by"`
	History      []agentSubscriptionPanelItem `json:"history"`
	PRAutomation []TaskPRAutomationSummary    `json:"pr_automation"`
}

func (h *TaskHandlers) httpGetAgentSubscriptions(c *gin.Context) {
	ctx := c.Request.Context()
	taskID := c.Param("id")
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "subscriptions are unavailable"})
		return
	}
	task, err := h.service.GetTask(ctx, taskID)
	if err != nil {
		handleNotFound(c, h.logger, err, "task not found")
		return
	}

	orchestrator, ok := h.orchestrator.(agentSubscriptionPanelService)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "subscriptions are unavailable"})
		return
	}
	rows, err := orchestrator.ListAgentSubscriptionsForTaskPanel(ctx, taskID)
	if err != nil {
		h.logger.Error("failed to list agent subscriptions for task panel",
			zap.String("task_id", taskID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscriptions"})
		return
	}
	response := projectAgentSubscriptionsPanel(taskID, task.WorkspaceID, rows)
	h.nameAgentSubscriptions(ctx, task.WorkspaceID, &response)

	if h.taskPRAutomationSummaryReader != nil {
		summaries, readErr := h.taskPRAutomationSummaryReader.ListTaskPRAutomationSummaries(ctx, taskID)
		if readErr != nil {
			h.logger.Error("failed to list task PR automation summaries",
				zap.String("task_id", taskID), zap.Error(readErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscriptions"})
			return
		}
		response.PRAutomation = append([]TaskPRAutomationSummary{}, summaries...)
	}
	c.JSON(http.StatusOK, response)
}

// nameAgentSubscriptions adds same-workspace task and session names to panel rows.
func (h *TaskHandlers) nameAgentSubscriptions(
	ctx context.Context,
	workspaceID string,
	response *agentSubscriptionsPanelResponse,
) {
	groups := [][]agentSubscriptionPanelItem{response.Watching, response.WatchedBy, response.History}
	taskIDs, sessionTaskIDs := agentSubscriptionPanelTaskIDs(groups)
	if len(taskIDs) == 0 {
		return
	}
	tasks, err := h.service.GetTasksByIDs(ctx, taskIDs)
	if err != nil {
		h.logger.Warn("failed to name agent subscription targets", zap.Error(err))
		return
	}
	titles := make(map[string]string, len(tasks))
	for _, task := range tasks {
		if task != nil && task.WorkspaceID == workspaceID {
			titles[task.ID] = task.Title
		}
	}
	names := h.agentSubscriptionSessionNames(ctx, sameWorkspaceTaskIDs(sessionTaskIDs, titles))
	for _, group := range groups {
		for i := range group {
			item := &group[i]
			if title, found := titles[item.TargetTaskID]; found && agentSubscriptionTargetsAgent(item.TargetKind) {
				item.TargetTaskTitle = title
				if item.TargetKind == models.AgentSubscriptionTargetSession {
					item.TargetSessionName = names[item.TargetSessionID]
				}
			}
			if title, found := titles[item.SubscriberTaskID]; found {
				item.SubscriberTaskTitle = title
				item.SubscriberSessionName = names[item.SubscriberSessionID]
			}
		}
	}
}

func sameWorkspaceTaskIDs(taskIDs []string, titles map[string]string) []string {
	filtered := make([]string, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		if _, ok := titles[taskID]; ok {
			filtered = append(filtered, taskID)
		}
	}
	return filtered
}

func (h *TaskHandlers) agentSubscriptionSessionNames(ctx context.Context, taskIDs []string) map[string]string {
	names := make(map[string]string)
	if len(taskIDs) == 0 {
		return names
	}
	sessions, err := h.service.BatchGetTaskSessionSummaryObservations(ctx, taskIDs)
	if err != nil {
		h.logger.Warn("failed to name agent subscription sessions", zap.Error(err))
		return names
	}
	for _, group := range sessions {
		for _, session := range group {
			names[session.ID] = session.Name
		}
	}
	return names
}

func agentSubscriptionTargetsAgent(kind models.AgentSubscriptionTargetKind) bool {
	return kind == models.AgentSubscriptionTargetSession || kind == models.AgentSubscriptionTargetTask
}

// agentSubscriptionPanelTaskIDs returns row task IDs and tasks with session names.
func agentSubscriptionPanelTaskIDs(groups [][]agentSubscriptionPanelItem) (tasks, sessionTasks []string) {
	seen := make(map[string]struct{})
	seenSession := make(map[string]struct{})
	for _, group := range groups {
		for _, item := range group {
			if item.TargetTaskID != "" && agentSubscriptionTargetsAgent(item.TargetKind) {
				addAgentSubscriptionPanelTask(&tasks, seen, item.TargetTaskID)
				if item.TargetKind == models.AgentSubscriptionTargetSession {
					addAgentSubscriptionPanelTask(&sessionTasks, seenSession, item.TargetTaskID)
				}
			}
			if item.SubscriberTaskID != "" {
				addAgentSubscriptionPanelTask(&tasks, seen, item.SubscriberTaskID)
				addAgentSubscriptionPanelTask(&sessionTasks, seenSession, item.SubscriberTaskID)
			}
		}
	}
	return tasks, sessionTasks
}

func addAgentSubscriptionPanelTask(taskIDs *[]string, seen map[string]struct{}, taskID string) {
	if _, ok := seen[taskID]; ok {
		return
	}
	seen[taskID] = struct{}{}
	*taskIDs = append(*taskIDs, taskID)
}

func (h *TaskHandlers) httpDeleteAgentSubscription(c *gin.Context) {
	ctx := c.Request.Context()
	orchestrator, ok := h.orchestrator.(agentSubscriptionPanelService)
	if !ok || h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "subscriptions are unavailable"})
		return
	}
	subscription, err := orchestrator.GetAgentSubscription(ctx, c.Param("id"))
	if err != nil {
		handleAgentSubscriptionHTTPError(c, h.logger, err, "subscription not found")
		return
	}
	if err := h.service.AuthorizeWorkspaceScope(ctx, subscription.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		handleNotFound(c, h.logger, err, "subscription not found")
		return
	}
	_, ended, err := orchestrator.EndAgentSubscription(
		ctx, subscription.ID, models.AgentSubscriptionEndRemovedByUser,
	)
	if err != nil {
		handleAgentSubscriptionHTTPError(c, h.logger, err, "subscription not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ended": ended})
}

func handleAgentSubscriptionHTTPError(c *gin.Context, log *logger.Logger, err error, fallback string) {
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": fallback})
		return
	}
	handleNotFound(c, log, err, fallback)
}

func projectAgentSubscriptionsPanel(
	taskID, workspaceID string,
	rows []*models.AgentSubscription,
) agentSubscriptionsPanelResponse {
	response := agentSubscriptionsPanelResponse{
		Watching:     make([]agentSubscriptionPanelItem, 0),
		WatchedBy:    make([]agentSubscriptionPanelItem, 0),
		History:      make([]agentSubscriptionPanelItem, 0),
		PRAutomation: make([]TaskPRAutomationSummary, 0),
	}
	for _, row := range rows {
		if row == nil || row.WorkspaceID != workspaceID {
			continue
		}
		if row.Status == models.AgentSubscriptionStatusActive {
			item := projectAgentSubscriptionPanelItem(row)
			if row.SubscriberTaskID == taskID {
				response.Watching = append(response.Watching, item)
			}
			if row.TargetTaskID == taskID &&
				(row.TargetKind == models.AgentSubscriptionTargetSession ||
					row.TargetKind == models.AgentSubscriptionTargetTask) {
				response.WatchedBy = append(response.WatchedBy, item)
			}
		} else if row.Status == models.AgentSubscriptionStatusEnded && row.SubscriberTaskID == taskID {
			response.History = append(response.History, projectAgentSubscriptionPanelItem(row))
		}
	}
	sort.Slice(response.Watching, func(i, j int) bool {
		return agentSubscriptionPanelItemNewer(response.Watching[i], response.Watching[j])
	})
	sort.Slice(response.WatchedBy, func(i, j int) bool {
		return agentSubscriptionPanelItemNewer(response.WatchedBy[i], response.WatchedBy[j])
	})
	sort.Slice(response.History, func(i, j int) bool {
		left, right := agentSubscriptionHistoryTime(response.History[i]), agentSubscriptionHistoryTime(response.History[j])
		if !left.Equal(right) {
			return left.After(right)
		}
		return agentSubscriptionPanelItemNewer(response.History[i], response.History[j])
	})
	if len(response.History) > agentSubscriptionPanelHistoryLimit {
		response.History = response.History[:agentSubscriptionPanelHistoryLimit]
	}
	return response
}

func agentSubscriptionHistoryTime(item agentSubscriptionPanelItem) time.Time {
	if item.EndedAt != nil {
		return *item.EndedAt
	}
	return item.CreatedAt
}

func agentSubscriptionPanelItemNewer(left, right agentSubscriptionPanelItem) bool {
	if !left.CreatedAt.Equal(right.CreatedAt) {
		return left.CreatedAt.After(right.CreatedAt)
	}
	return left.ID > right.ID
}

func projectAgentSubscriptionPanelItem(subscription *models.AgentSubscription) agentSubscriptionPanelItem {
	return agentSubscriptionPanelItem{
		ID:                     subscription.ID,
		SubscriberTaskID:       subscription.SubscriberTaskID,
		SubscriberSessionID:    subscription.SubscriberSessionID,
		TargetKind:             subscription.TargetKind,
		TargetKey:              subscription.TargetKey,
		TargetTaskID:           subscription.TargetTaskID,
		TargetSessionID:        subscription.TargetSessionID,
		TargetURL:              subscription.TargetURL,
		TargetLabel:            subscription.TargetLabel,
		TargetRef:              subscription.TargetRef,
		Mode:                   subscription.Mode,
		Events:                 subscription.Events,
		Status:                 subscription.Status,
		EndReason:              subscription.EndReason,
		Revision:               subscription.Revision,
		Occurrences:            projectAgentSubscriptionOccurrences(subscription.Occurrences),
		LastEvent:              subscription.LastEvent,
		LastWakeAt:             subscription.LastWakeAt,
		LastRecipientSessionID: subscription.LastRecipientSessionID,
		WakeCount:              subscription.WakeCount,
		LastObservedAt:         subscription.LastObservedAt,
		CreatedAt:              subscription.CreatedAt,
		UpdatedAt:              subscription.UpdatedAt,
		EndedAt:                subscription.EndedAt,
	}
}

func projectAgentSubscriptionOccurrences(
	occurrences map[string]models.AgentSubscriptionOccurrence,
) map[string]models.AgentSubscriptionOccurrence {
	projected := make(map[string]models.AgentSubscriptionOccurrence, len(occurrences))
	for event, occurrence := range occurrences {
		occurrence.SeenKeys = nil
		occurrence.WakeID = ""
		if occurrence.Pending != nil {
			pending := *occurrence.Pending
			pending.EntryID = ""
			if pending.LastRetryCode != "enqueue" && pending.LastRetryCode != "dispatch" {
				pending.LastRetryCode = ""
			}
			occurrence.Pending = &pending
		}
		if occurrence.LastKey == "" && occurrence.Pending == nil {
			continue
		}
		projected[event] = occurrence
	}
	if len(projected) == 0 {
		return nil
	}
	return projected
}
