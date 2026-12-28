package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/analytics/dto"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/analytics/repository"
	"github.com/kandev/kandev/internal/task/stepusage"
)

const workflowUsageTaskPageLimit = 50

// getWorkflowUsage authorizes the workspace, reads the filters and calculates
// the report. It returns ok=false after writing the response.
func (h *StatsHandlers) getWorkflowUsage(c *gin.Context, stepKey string) (*models.WorkflowUsage, models.WorkflowUsageQuery, bool) {
	var query models.WorkflowUsageQuery
	workspaceID, start, _, ok := h.parseRequest(c)
	if !ok {
		return nil, query, false
	}
	repo, ok := h.repo.(repository.WorkflowUsageRepository)
	if !ok {
		h.fail(c, workspaceID, "workflow usage", errors.New("workflow usage repository is not configured"))
		return nil, query, false
	}
	now := time.Now().UTC()
	query = models.WorkflowUsageQuery{
		WorkspaceID:  workspaceID,
		RepositoryID: strings.TrimSpace(c.Query("repository_id")),
		Now:          now,
		Scope: stepusage.Scope{
			WorkflowID: strings.TrimSpace(c.Query("workflow_id")),
			TaskStep:   stepKey,
			Monthly:    start == nil,
			Options: stepusage.Options{
				Profile: strings.TrimSpace(c.Query("agent_profile_id")),
				Model:   strings.TrimSpace(c.Query("model")),
			},
		},
	}
	if start != nil {
		query.Scope.Window = stepusage.Window{From: *start, To: now}
	}
	report, err := repo.GetWorkflowUsage(c.Request.Context(), query)
	if err != nil {
		h.fail(c, workspaceID, "workflow usage", err)
		return nil, query, false
	}
	return report, query, true
}

func (h *StatsHandlers) httpGetWorkflowUsage(c *gin.Context) {
	report, query, ok := h.getWorkflowUsage(c, "")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToWorkflowUsageReportDTO(report, query.Scope.Filtered()))
}

func (h *StatsHandlers) httpGetWorkflowUsageTasks(c *gin.Context) {
	limit, offset := workflowUsageTaskPageLimit, 0
	if c.Query("limit") != "" || c.Query("offset") != "" {
		var valid bool
		if limit, offset, valid = parseUsagePage(c); !valid {
			return
		}
	}
	report, _, ok := h.getWorkflowUsage(c, c.Param("stepId"))
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToWorkflowUsageTaskPageDTO(report.Aggregate.TaskRows, limit, offset))
}
