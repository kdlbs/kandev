package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
)

// taskChange is one pull or merge request linked to a task, as the PR
// workflow events see it.
type taskChange struct {
	gitlabHost string // empty for GitHub
	taskID     string
	owner      string
	repo       string
	number     int
	url        string
	state      string
	mergedAt   *time.Time
	closedAt   *time.Time
}

// key identifies the request across providers and hosts.
func (c taskChange) key() string {
	path := strings.ToLower(c.owner + "/" + c.repo)
	if c.gitlabHost == "" {
		return fmt.Sprintf("%s#%d", path, c.number)
	}
	return fmt.Sprintf("gitlab:%s/%s!%d", strings.ToLower(c.gitlabHost), path, c.number)
}

func githubTaskChange(pr *github.TaskPR) taskChange {
	if pr == nil {
		return taskChange{}
	}
	return taskChange{
		taskID: pr.TaskID, owner: pr.Owner, repo: pr.Repo, number: pr.PRNumber,
		url: pr.PRURL, state: pr.State, mergedAt: pr.MergedAt, closedAt: pr.ClosedAt,
	}
}

// gitlabTaskChange splits the project path at its last slash, so nested
// groups stay in owner. A row without a host or valid owner/repo project path
// has no identity and maps to the zero value.
func gitlabTaskChange(mr *gitlab.TaskMR) taskChange {
	if mr == nil {
		return taskChange{}
	}
	host := strings.TrimRight(strings.TrimSpace(mr.Host), "/")
	path := strings.TrimSpace(mr.ProjectPath)
	slash := strings.LastIndex(path, "/")
	if host == "" || slash <= 0 || slash == len(path)-1 {
		return taskChange{}
	}
	return taskChange{
		gitlabHost: host, taskID: mr.TaskID,
		owner: path[:slash], repo: path[slash+1:], number: mr.MRIID,
		url: mr.MRURL, state: mr.State, mergedAt: mr.MergedAt, closedAt: mr.ClosedAt,
	}
}

// allTaskChanges returns every request attached to the task from both
// providers. A failed read returns an error, never a partial set.
func (s *Service) allTaskChanges(ctx context.Context, taskID string) ([]taskChange, error) {
	var changes []taskChange
	if s.githubService != nil {
		prsByTask, err := s.githubService.ListTaskPRs(ctx, []string{taskID})
		if err != nil {
			return nil, fmt.Errorf("list task PRs: %w", err)
		}
		for _, pr := range prsByTask[taskID] {
			if pr != nil && !github.IsObservationTaskPR(pr) {
				changes = append(changes, githubTaskChange(pr))
			}
		}
	}
	if s.gitlabMRAutomation != nil {
		mrs, err := s.gitlabMRAutomation.ListTaskMRsByTask(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("list task MRs: %w", err)
		}
		for _, mr := range mrs {
			if mr != nil {
				changes = append(changes, gitlabTaskChange(mr))
			}
		}
	}
	return changes, nil
}
