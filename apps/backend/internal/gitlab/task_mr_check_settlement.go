package gitlab

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/github"
)

const (
	gitLabPipelineCheckSource = "gitlab_pipeline"
	gitLabJobCheckSource      = "gitlab_job"
	gitLabCheckStatusQueued   = "queued"
	gitLabCheckStatusComplete = "completed"
)

func taskMRCheckSettlement(previous *github.CheckSettlement, status *MRStatus) *github.CheckSettlement {
	if status == nil || status.MR == nil || status.ObservedAt.IsZero() {
		return nil
	}
	checks := make([]github.CheckRun, 0)
	if status.LatestPipeline != nil {
		pipeline := status.LatestPipeline
		checks = pipelineJobCheckRuns(pipeline.Jobs)
		if pipelineNeedsCheck(pipeline, checks, status.ObservedAt) {
			checks = append(checks, pipelineCheckRun(pipeline))
		}
	}
	return github.ObserveCheckSettlement(previous, status.MR.HeadSHA, checks, status.ObservedAt)
}

func pipelineNeedsCheck(pipeline *Pipeline, checks []github.CheckRun, observedAt time.Time) bool {
	if len(checks) == 0 {
		return true
	}
	if !checksAreFinished(checks) {
		return false
	}
	if !pipelineIsFinished(pipeline.Status) {
		return true
	}
	status := strings.ToLower(strings.TrimSpace(pipeline.Status))
	if status != pipelineStatusFailed && status != pipelineStatusCanceled {
		return false
	}
	settlement := github.ObserveCheckSettlement(nil, "", checks, observedAt)
	return settlement != nil && settlement.Failed == 0
}

func pipelineJobCheckRuns(jobs []PipelineJob) []github.CheckRun {
	checks := make([]github.CheckRun, 0, len(jobs))
	for pass := 0; pass < 2; pass++ {
		for _, job := range jobs {
			manual := strings.EqualFold(strings.TrimSpace(job.Status), "manual")
			if (pass == 0 && !manual) || (pass == 1 && manual) {
				continue
			}
			if manual && job.AllowFailure {
				continue
			}
			checks = append(checks, pipelineJobCheckRun(job))
		}
	}
	return checks
}

func pipelineJobCheckRun(job PipelineJob) github.CheckRun {
	name := strings.TrimSpace(job.Name)
	if name == "" {
		name = "GitLab job"
	}
	check := github.CheckRun{ID: job.ID, Name: name, Source: gitLabJobCheckSource}
	status := strings.ToLower(strings.TrimSpace(job.Status))
	switch status {
	case "running":
		check.Status = "in_progress"
	case pipelineStatusSuccess:
		check.Status, check.Conclusion = gitLabCheckStatusComplete, pipelineStatusSuccess
	case "failed":
		check.Status = gitLabCheckStatusComplete
		if job.AllowFailure {
			check.Conclusion = "skipped"
		} else {
			check.Conclusion = "failure"
		}
	case "canceled":
		check.Status, check.Conclusion = gitLabCheckStatusComplete, status
	case "skipped":
		check.Status, check.Conclusion = gitLabCheckStatusComplete, status
	case "manual":
		check.Status, check.Output = gitLabCheckStatusQueued, "manual job"
	default:
		check.Status = gitLabCheckStatusQueued
	}
	return check
}

func checksAreFinished(checks []github.CheckRun) bool {
	for _, check := range checks {
		if check.Status != gitLabCheckStatusComplete {
			return false
		}
	}
	return true
}

func pipelineIsFinished(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case pipelineStatusSuccess, pipelineStatusFailed, pipelineStatusCanceled, pipelineStatusSkipped:
		return true
	default:
		return false
	}
}

func pipelineCheckRun(pipeline *Pipeline) github.CheckRun {
	check := github.CheckRun{
		ID: pipeline.ID, Name: "GitLab pipeline", Source: gitLabPipelineCheckSource,
	}
	status := strings.ToLower(strings.TrimSpace(pipeline.Status))
	if status == "running" {
		check.Status = "in_progress"
		return check
	}
	switch status {
	case pipelineStatusSuccess:
		check.Status, check.Conclusion = gitLabCheckStatusComplete, pipelineStatusSuccess
	case pipelineStatusFailed:
		check.Status, check.Conclusion = gitLabCheckStatusComplete, "failure"
	case pipelineStatusCanceled:
		check.Status, check.Conclusion = gitLabCheckStatusComplete, status
	case pipelineStatusSkipped:
		check.Status, check.Conclusion = gitLabCheckStatusComplete, pipelineStatusSkipped
	default:
		check.Status = gitLabCheckStatusQueued
		if status != "" {
			check.Output = "Pipeline status: " + status
		}
	}
	return check
}

func prepareTaskMRCheckSettlementStorage(mr *TaskMR) {
	if mr == nil {
		return
	}
	if mr.CheckSettlement == nil {
		mr.CheckSettlementJSON = ""
		mr.CheckSettlementObservedAt = nil
		return
	}
	encoded, err := json.Marshal(mr.CheckSettlement)
	if err != nil {
		return
	}
	mr.CheckSettlementJSON = string(encoded)
	observedAt := mr.CheckSettlement.ObservedAt.UTC()
	mr.CheckSettlementObservedAt = &observedAt
}

func hydrateTaskMRCheckSettlement(mr *TaskMR) error {
	if mr == nil || strings.TrimSpace(mr.CheckSettlementJSON) == "" {
		if mr != nil {
			mr.CheckSettlement = nil
		}
		return nil
	}
	var settlement github.CheckSettlement
	if err := json.Unmarshal([]byte(mr.CheckSettlementJSON), &settlement); err != nil {
		mr.CheckSettlement = nil
		return nil
	}
	mr.CheckSettlement = &settlement
	return nil
}

func hydrateTaskMRCheckSettlements(mrs []TaskMR) error {
	for i := range mrs {
		if err := hydrateTaskMRCheckSettlement(&mrs[i]); err != nil {
			return err
		}
	}
	return nil
}
