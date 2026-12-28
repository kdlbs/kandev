package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type sshWorkspaceTaskLookup func(context.Context, string) (*models.Task, bool, error)

type sshWorkspaceHistory struct {
	job     *models.TaskResourceCleanupJob
	targets []sshReclaimTarget
}

type sshWorkspaceAttribution struct {
	host     models.SSHWorkspaceRemovalHost
	running  []*models.ExecutorRunning
	history  []sshWorkspaceHistory
	removals []*models.SSHWorkspaceRemoval
	roots    []models.SSHWorkspaceRoot
}

func attributeSSHWorkspaces(ctx context.Context, report *models.SSHWorkspaceScan, host models.SSHWorkspaceRemovalHost, running []*models.ExecutorRunning, jobs []*models.TaskResourceCleanupJob, removals []*models.SSHWorkspaceRemoval, lookup sshWorkspaceTaskLookup) error {
	source := sshWorkspaceAttribution{host: host, running: running, removals: removals, roots: report.Roots}
	for _, job := range jobs {
		if job == nil || job.ResourceSnapshot == "" {
			continue
		}
		var snapshot taskResourceCleanupSnapshot
		if err := json.Unmarshal([]byte(job.ResourceSnapshot), &snapshot); err != nil {
			return fmt.Errorf("read SSH workspace cleanup history: %w", err)
		}
		source.history = append(source.history, sshWorkspaceHistory{job: job, targets: snapshot.SSHTaskDirs})
	}
	sort.SliceStable(source.history, func(i, j int) bool { return source.history[i].job.UpdatedAt.After(source.history[j].job.UpdatedAt) })
	for i := range report.Workspaces {
		row := &report.Workspaces[i]
		matched, err := source.owner(row)
		if err != nil {
			return err
		}
		if err = applySSHWorkspaceTask(ctx, row, matched, lookup); err != nil {
			return err
		}
	}
	return nil
}

func (s sshWorkspaceAttribution) owner(row *models.SSHWorkspace) (bool, error) {
	recovery, err := s.restoreRemoval(row)
	if err != nil {
		return false, err
	}
	if !recovery {
		if err := s.runningOwner(row); err != nil {
			return false, err
		}
	}
	if s.applyHistory(row, recovery) {
		return true, nil
	}
	if row.OwnerTaskID == "" && !recovery && strings.HasPrefix(row.Name, "task-") {
		row.OwnerTaskID = strings.TrimPrefix(row.Name, "task-")
	}
	return recovery, nil
}

func (s sshWorkspaceAttribution) restoreRemoval(row *models.SSHWorkspace) (bool, error) {
	var matched *models.SSHWorkspaceRemoval
	for _, record := range s.removals {
		if record == nil || !sameSSHWorkspaceHost(s.host, record.HostFingerprint, record.Port, record.SSHUser) {
			continue
		}
		if !sameSSHWorkspacePath(row.Root, record.Root) || row.Name != record.Name+".kandev-removing-"+record.ID {
			continue
		}
		if matched != nil {
			return false, errors.New("ambiguous SSH workspace removal record")
		}
		matched = record
	}
	if matched == nil {
		return false, nil
	}
	row.Name = matched.Name
	row.RemovalID = matched.ID
	row.OwnerTaskID = matched.TaskID
	row.BlockedReason = "removal_incomplete"
	return true, nil
}

func (s sshWorkspaceAttribution) runningOwner(row *models.SSHWorkspace) error {
	for _, running := range s.running {
		if running == nil {
			continue
		}
		target := sshReclaimTargetFromMetadata(running.Metadata)
		if !s.matches(*row, target) {
			continue
		}
		if row.OwnerTaskID != "" && row.OwnerTaskID != running.TaskID {
			return errors.New("ambiguous SSH workspace owner")
		}
		row.OwnerTaskID = running.TaskID
	}
	return nil
}

func (s sshWorkspaceAttribution) applyHistory(row *models.SSHWorkspace, recovery bool) bool {
	for _, history := range s.history {
		if recovery && history.job.TaskID != row.OwnerTaskID {
			continue
		}
		for _, target := range history.targets {
			if !s.matches(*row, target) {
				continue
			}
			if row.OwnerTaskID == "" && !recovery {
				row.OwnerTaskID = history.job.TaskID
			}
			if target.Outcome != "" {
				row.LastCleanup = &models.SSHWorkspaceCleanup{Outcome: target.Outcome, Reason: target.SkipReason, Detail: target.Detail, At: history.job.UpdatedAt}
			}
			return true
		}
	}
	return false
}

func (s sshWorkspaceAttribution) matches(row models.SSHWorkspace, target sshReclaimTarget) bool {
	if !sameSSHWorkspaceHost(s.host, target.HostFingerprint, target.Port, target.User) {
		return false
	}
	roots := []string{row.Root}
	for _, root := range s.roots {
		if sameSSHWorkspacePath(root.Path, row.Root) {
			roots = append(roots, root.Aliases...)
		}
	}
	for _, root := range roots {
		separator := "/"
		if strings.Contains(root, `\`) {
			separator = `\`
		}
		candidate := strings.TrimRight(root, `/\`) + separator + "tasks" + separator + row.Name
		if sameSSHWorkspacePath(candidate, target.TaskDir) {
			return true
		}
	}
	return false
}

func sameSSHWorkspaceHost(host models.SSHWorkspaceRemovalHost, fingerprint string, port int, user string) bool {
	if port == 0 {
		port = 22
	}
	hostPort := host.Port
	if hostPort == 0 {
		hostPort = 22
	}
	return fingerprint != "" && host.HostFingerprint == fingerprint && hostPort == port && host.SSHUser == user
}

func sameSSHWorkspacePath(a, b string) bool {
	windows := len(a) > 2 && a[1] == ':' || strings.HasPrefix(a, `\\`)
	if windows {
		return strings.EqualFold(path.Clean(strings.ReplaceAll(a, `\`, "/")), path.Clean(strings.ReplaceAll(b, `\`, "/")))
	}
	return path.Clean(a) == path.Clean(b)
}

func applySSHWorkspaceTask(ctx context.Context, row *models.SSHWorkspace, recorded bool, lookup sshWorkspaceTaskLookup) error {
	row.State = sshWorkspaceStateUnknown
	row.Task = nil
	if row.OwnerTaskID == "" {
		return nil
	}
	task, readable, err := lookup(ctx, row.OwnerTaskID)
	if errors.Is(err, repoerrors.ErrTaskNotFound) {
		if recorded {
			row.State = "deleted"
		}
		return nil
	}
	if err != nil {
		return err
	}
	if task == nil {
		return errors.New("SSH workspace owner lookup returned no task")
	}
	row.State = "active"
	if row.BlockedReason == "" {
		row.BlockedReason = sshWorkspaceReasonActiveTask
	}
	if task.ArchivedAt != nil {
		row.State = "archived"
		if row.BlockedReason == sshWorkspaceReasonActiveTask {
			row.BlockedReason = ""
		}
	}
	if readable {
		row.Task = &models.SSHWorkspaceTask{ID: task.ID, Title: task.Title}
	}
	return nil
}
