package sqlite

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestSidebarPriorityRanksBeforePaging(t *testing.T) {
	// @covers AC-UI-SIDEBAR-PRIORITY-SORT-001.2, AC-UI-SIDEBAR-PRIORITY-SORT-001.3, AC-UI-SIDEBAR-PRIORITY-SORT-001.5
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			repo := newRepoForSidebarConformance(t, backend)
			const workspace = "sidebar-priority-rank"
			seedWorkspace(t, repo, workspace)
			base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
			// The most recently updated tasks have the lowest priorities.
			for index, task := range []struct{ id, priority string }{
				{id: "critical", priority: "critical"},
				{id: "high", priority: "high"},
				{id: "medium-b", priority: "medium"},
				{id: "medium-a", priority: "medium"},
				{id: "low", priority: "low"},
			} {
				require.NoError(t, repo.CreateTask(t.Context(), &models.Task{
					ID: task.id, WorkspaceID: workspace, Title: task.id, Priority: task.priority,
					State: "TODO", CreatedAt: base, UpdatedAt: base.Add(time.Duration(index) * time.Minute),
				}))
			}

			byTitle := []models.SidebarTaskViewSortCriterion{{Key: "title", Direction: "asc"}}
			readPages := func(direction string) []string {
				ids := []string{}
				for number := 1; ; number++ {
					query := sidebarTaskQuery(number)
					query.PageSize = 2
					query.Sort = models.SidebarTaskViewSort{Key: "priority", Direction: direction, ThenBy: byTitle}
					page, err := repo.QuerySidebarTaskPage(t.Context(), workspace, query, models.SidebarTaskViewPreferences{})
					require.NoError(t, err)
					ids = append(ids, sidebarTaskIDs(page.Tasks)...)
					if !page.HasNext {
						return ids
					}
				}
			}
			require.Equal(t, []string{"critical", "high", "medium-a", "medium-b", "low"}, readPages("desc"))
			require.Equal(t, []string{"low", "medium-a", "medium-b", "high", "critical"}, readPages("asc"))

			require.NoError(t, repo.UpdateTaskPriority(t.Context(), "low", "critical"))
			require.Equal(t, []string{"critical", "low", "high", "medium-a", "medium-b"}, readPages("desc"),
				"a changed priority must move the task across pages")
		})
	}
}
