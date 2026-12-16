package projects

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const projectArchiveGitTimeout = 30 * time.Second

type projectWorkspaceInventory interface {
	ProjectWorkerArchiveWorkspaces(context.Context, string) ([]taskservice.ProjectWorkerArchiveWorkspace, error)
}

// attemptWorkerArchive runs the project archive safety preflight and then the
// atomic guarded leaf archive. Failures retain the worker and return an
// actionable reason that the caller persists as archive_blocked.
func (s *Service) attemptWorkerArchive(
	ctx context.Context,
	project *Project,
	task *models.Task,
	review *WorkerReview,
	report *WorkerReport,
) error {
	if project == nil || task == nil || review == nil || report == nil {
		return fmt.Errorf("%w: archive identity is incomplete", ErrCleanupBlocked)
	}
	if project.ArchivedAt != nil {
		return fmt.Errorf("%w: project archive suspends worker cleanup", ErrCleanupBlocked)
	}
	if task.ArchivedAt != nil {
		return s.reconcileArchivedWorker(ctx, project, task, review, report)
	}
	handoff, err := s.store.GetHandoffByReport(ctx, report.ID)
	if err != nil || handoff.WorkerTaskID != task.ID || handoff.Generation != review.Generation {
		return fmt.Errorf("%w: accepted handoff is unavailable", ErrCleanupBlocked)
	}
	if handoff.ArchiveState == "archived" {
		return fmt.Errorf("%w: handoff is marked archived while its worker is active", ErrCleanupBlocked)
	}
	err = s.archiveWorkerLeaf(ctx, project, task, review, report, handoff)
	return s.recordArchiveOutcome(ctx, project, task, review, report, err)
}

func (s *Service) recordArchiveOutcome(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, report *WorkerReport, err error) error {
	state := "archived"
	var postCommit *taskservice.CascadePostCommitError
	if errors.As(err, &postCommit) {
		state = "partial"
	} else if err != nil {
		// A stamp may have committed before the response was lost. Reconcile
		// the durable archive row before reporting a cleanup failure.
		if latest, getErr := s.tasks.GetTask(ctx, task.ID); getErr == nil && latest != nil && latest.ArchivedAt != nil {
			if reconcileErr := s.reconcileArchivedWorker(ctx, project, latest, review, report); reconcileErr == nil {
				return nil
			}
		}
		return fmt.Errorf("%w: %v", ErrCleanupBlocked, err)
	}
	if err := s.store.UpdateHandoffArchiveState(ctx, report.ID, state); err != nil {
		return err
	}
	review.State = WorkerStateArchived
	review.BlockedReason = ""
	if err := s.store.UpdateReview(ctx, review); err != nil {
		return err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	return nil
}

func (s *Service) archiveWorkerLeaf(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, report *WorkerReport, handoff *WorkerHandoff) error {
	if s.lifecycle == nil {
		return fmt.Errorf("%w: project task lifecycle is unavailable", ErrCleanupBlocked)
	}
	archiveLifecycle, ok := s.lifecycle.(interface {
		ArchiveAgentProjectWorkerLeaf(
			context.Context,
			taskservice.ProjectWorkerArchiveGuard,
			func(context.Context) error,
		) (*taskservice.CascadeOutcome, error)
	})
	if !ok {
		return fmt.Errorf("%w: guarded project leaf archive is unavailable", ErrCleanupBlocked)
	}
	guard := taskservice.ProjectWorkerArchiveGuard{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, ProjectID: project.ID,
		ParentID: project.MainTaskID, ReportID: report.ID,
		Generation: review.Generation, CleanupEpoch: review.CleanupEpoch,
	}
	_, err := archiveLifecycle.ArchiveAgentProjectWorkerLeaf(ctx, guard, func(preflightCtx context.Context) error {
		return s.preflightWorkerArchive(preflightCtx, project, task, review, report, handoff)
	})
	return err
}

func (s *Service) reconcileArchivedWorker(
	ctx context.Context,
	project *Project,
	task *models.Task,
	review *WorkerReview,
	report *WorkerReport,
) error {
	if task == nil || task.ArchivedAt == nil {
		return fmt.Errorf("%w: worker archive is not confirmed", ErrCleanupBlocked)
	}
	handoff, err := s.store.GetHandoffByReport(ctx, report.ID)
	if err != nil || handoff.ProjectID != project.ID || handoff.WorkerTaskID != task.ID ||
		handoff.Generation != review.Generation || handoff.ReportID != report.ID {
		return fmt.Errorf("%w: archived worker handoff identity is unavailable", ErrCleanupBlocked)
	}
	if handoff.ArchiveState != "archived" && handoff.ArchiveState != "partial" {
		if err := s.store.UpdateHandoffArchiveState(ctx, report.ID, "archived"); err != nil {
			return err
		}
	}
	if review.State != WorkerStateArchived || review.BlockedReason != "" {
		review.State = WorkerStateArchived
		review.BlockedReason = ""
		return s.store.UpdateReview(ctx, review)
	}
	return nil
}

func (s *Service) preflightWorkerArchive(
	ctx context.Context,
	project *Project,
	task *models.Task,
	review *WorkerReview,
	report *WorkerReport,
	handoff *WorkerHandoff,
) error {
	if handoff.ProjectID != project.ID || handoff.WorkerTaskID != task.ID ||
		handoff.Generation != review.Generation || handoff.ReportID != report.ID {
		return fmt.Errorf("%w: handoff identity does not match the accepted revision", ErrCleanupBlocked)
	}
	if task.AgentProjectID != project.ID || task.ParentID != project.MainTaskID ||
		task.WorkflowID != "" || task.WorkflowStepID != "" || task.ProjectID != "" {
		return fmt.Errorf("%w: worker membership changed before cleanup", ErrCleanupBlocked)
	}
	if task.AgentProjectTier == models.AgentProjectTierCoordinator {
		return fmt.Errorf("%w: only direct worker leaves can be archived", ErrCleanupBlocked)
	}
	if err := s.preflightArchiveSessions(ctx, task.ID); err != nil {
		return err
	}
	return s.preflightArchiveWorkspaces(ctx, task.ID, project, report)
}

func (s *Service) preflightArchiveSessions(ctx context.Context, taskID string) error {
	sessions, ok := s.tasks.(projectSessionReader)
	if !ok {
		return fmt.Errorf("%w: worker session inventory is unavailable", ErrCleanupBlocked)
	}
	reader, ok := s.tasks.(projectTurnReader)
	if !ok {
		return fmt.Errorf("%w: worker turn inventory is unavailable", ErrCleanupBlocked)
	}
	checker, ok := s.tasks.(projectPendingInputChecker)
	if !ok {
		return fmt.Errorf("%w: worker pending-input inventory is unavailable", ErrCleanupBlocked)
	}
	items, err := sessions.ListTaskSessions(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: list worker sessions: %v", ErrCleanupBlocked, err)
	}
	if len(items) == 0 {
		return fmt.Errorf("%w: worker has no session inventory to fence", ErrCleanupBlocked)
	}
	for _, session := range items {
		if session == nil || session.ID == "" {
			return fmt.Errorf("%w: worker session identity is incomplete", ErrCleanupBlocked)
		}
		switch session.State {
		case models.TaskSessionStateStarting, models.TaskSessionStateRunning:
			return fmt.Errorf("%w: a worker session is still active", ErrCleanupBlocked)
		}
		turn, err := reader.GetActiveTurn(ctx, session.ID)
		if err != nil {
			return fmt.Errorf("%w: inspect active worker turn: %v", ErrCleanupBlocked, err)
		}
		if turn != nil && turn.ID != "" {
			return fmt.Errorf("%w: a worker turn is still running", ErrCleanupBlocked)
		}
	}
	pending, err := checker.ProjectWorkerHasPendingInput(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: check pending worker input: %v", ErrCleanupBlocked, err)
	}
	if pending {
		return fmt.Errorf("%w: pending worker input must be resolved before cleanup", ErrCleanupBlocked)
	}
	return nil
}

func (s *Service) ensureHandoffArtifacts(ctx context.Context, project *Project, report *WorkerReport, roots []string) error {
	if len(report.Artifacts) == 0 {
		return nil
	}
	if s.context == nil {
		return fmt.Errorf("%w: project context storage is unavailable", ErrCleanupBlocked)
	}
	retained, err := s.context.retainArtifacts(project.ID, report.ID, report.Artifacts, roots)
	if err != nil {
		return fmt.Errorf("%w: preserve worker artifacts: %v", ErrCleanupBlocked, err)
	}
	if !sameStringSlice(retained, report.Artifacts) {
		if err := s.store.UpdateHandoffArtifacts(ctx, report.ID, retained); err != nil {
			return fmt.Errorf("%w: update retained artifacts: %v", ErrCleanupBlocked, err)
		}
	}
	return nil
}

func (s *Service) preflightArchiveWorkspaces(ctx context.Context, taskID string, project *Project, report *WorkerReport) error {
	inventory, ok := s.tasks.(projectWorkspaceInventory)
	if !ok {
		return fmt.Errorf("%w: worker workspace inventory is unavailable", ErrCleanupBlocked)
	}
	workspaces, err := inventory.ProjectWorkerArchiveWorkspaces(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: inspect worker workspaces: %v", ErrCleanupBlocked, err)
	}
	if len(workspaces) == 0 {
		return fmt.Errorf("%w: worker has no owned repository checkout", ErrCleanupBlocked)
	}
	roots := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		if err := preflightArchiveWorkspace(ctx, workspace); err != nil {
			return err
		}
		roots = append(roots, workspace.CheckoutPath)
	}
	return s.ensureHandoffArtifacts(ctx, project, report, roots)
}

func preflightArchiveWorkspace(ctx context.Context, workspace taskservice.ProjectWorkerArchiveWorkspace) error {
	if !workspace.Owned || workspace.CheckoutPath == "" {
		return fmt.Errorf("%w: repository %s checkout ownership could not be verified", ErrCleanupBlocked, workspace.RepositoryID)
	}
	if workspace.SourcePath == "" {
		return fmt.Errorf("%w: repository %s source ownership could not be verified", ErrCleanupBlocked, workspace.RepositoryID)
	}
	samePath, err := sameCleanPath(workspace.SourcePath, workspace.CheckoutPath)
	if err != nil {
		return fmt.Errorf("%w: repository %s path ownership could not be verified", ErrCleanupBlocked, workspace.RepositoryID)
	}
	if samePath {
		return fmt.Errorf("%w: repository %s points at shared checkout storage", ErrCleanupBlocked, workspace.RepositoryID)
	}
	if workspace.RemoteURL == "" {
		return fmt.Errorf("%w: repository %s is local-only or has no authorized remote", ErrCleanupBlocked, workspace.RepositoryID)
	}
	configuredRemote, err := gitOutput(ctx, workspace.CheckoutPath, "remote", "get-url", "origin")
	if err != nil || !sameAuthorizedRemote(strings.TrimSpace(configuredRemote), workspace.RemoteURL) {
		return fmt.Errorf("%w: repository %s remote is not the authorized project remote", ErrCleanupBlocked, workspace.RepositoryID)
	}
	if err := requireCleanGitCheckout(ctx, workspace.CheckoutPath, workspace.RepositoryID); err != nil {
		return err
	}
	return checkPublishedRefs(ctx, workspace)
}

func checkPublishedRefs(ctx context.Context, workspace taskservice.ProjectWorkerArchiveWorkspace) error {
	if out, err := gitOutput(ctx, workspace.CheckoutPath, "stash", "list"); err != nil || strings.TrimSpace(out) != "" {
		return fmt.Errorf("%w: repository %s has a stash", ErrCleanupBlocked, workspace.RepositoryID)
	}
	if _, err := gitOutput(ctx, workspace.CheckoutPath, "fetch", "--no-tags", "--prune", "origin"); err != nil {
		return fmt.Errorf("%w: repository %s remote fetch failed", ErrCleanupBlocked, workspace.RepositoryID)
	}
	unpublished, err := gitOutput(ctx, workspace.CheckoutPath, "rev-list", "--all", "--not", "--remotes=origin")
	if err != nil || strings.TrimSpace(unpublished) != "" {
		return fmt.Errorf("%w: repository %s has unpublished local refs", ErrCleanupBlocked, workspace.RepositoryID)
	}
	headUnpublished, err := gitOutput(ctx, workspace.CheckoutPath, "rev-list", "HEAD", "--not", "--remotes=origin")
	if err != nil || strings.TrimSpace(headUnpublished) != "" {
		return fmt.Errorf("%w: repository %s HEAD is not reachable from a remote ref", ErrCleanupBlocked, workspace.RepositoryID)
	}
	return nil
}

func requireCleanGitCheckout(ctx context.Context, checkoutPath, repositoryID string) error {
	if err := requireVisibleGitIndex(ctx, checkoutPath, repositoryID); err != nil {
		return err
	}
	status, err := gitOutput(ctx, checkoutPath, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return fmt.Errorf("%w: repository %s checkout is unavailable", ErrCleanupBlocked, repositoryID)
	}
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf("%w: repository %s has staged, unstaged, untracked, or dirty submodule work", ErrCleanupBlocked, repositoryID)
	}
	ignored, err := gitOutput(ctx, checkoutPath, "ls-files", "--others", "--ignored", "--exclude-standard")
	if err != nil {
		return fmt.Errorf("%w: repository %s ignored-file check failed", ErrCleanupBlocked, repositoryID)
	}
	if strings.TrimSpace(ignored) != "" {
		return fmt.Errorf("%w: repository %s has unpreserved ignored files", ErrCleanupBlocked, repositoryID)
	}
	submodules, err := gitOutput(ctx, checkoutPath, "submodule", "status", "--recursive")
	if err != nil {
		return fmt.Errorf("%w: repository %s submodule check failed", ErrCleanupBlocked, repositoryID)
	}
	// A clean gitlink cannot prove that nested refs and ignored files are preserved.
	if strings.TrimSpace(submodules) != "" {
		return fmt.Errorf("%w: repository %s submodule publication could not be verified", ErrCleanupBlocked, repositoryID)
	}
	return nil
}

func requireVisibleGitIndex(ctx context.Context, checkoutPath, repositoryID string) error {
	entries, err := gitOutput(ctx, checkoutPath, "ls-files", "-v", "-z")
	if err != nil {
		return fmt.Errorf("%w: repository %s tracked-file visibility check failed", ErrCleanupBlocked, repositoryID)
	}
	for _, entry := range strings.Split(entries, "\x00") {
		if entry == "" {
			continue
		}
		if len(entry) < 3 || entry[1] != ' ' {
			return fmt.Errorf("%w: repository %s tracked-file visibility check failed", ErrCleanupBlocked, repositoryID)
		}
		tag := entry[0]
		if tag == 'S' || tag >= 'a' && tag <= 'z' {
			return fmt.Errorf("%w: repository %s has tracked files hidden from worktree checks", ErrCleanupBlocked, repositoryID)
		}
	}
	return nil
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	commandCtx, cancel := context.WithTimeout(ctx, projectArchiveGitTimeout)
	defer cancel()
	cmd := subproc.NewGitCommand(commandCtx, append([]string{"-C", dir}, args...)...)
	cmd.Env = cleanGitEnv()
	output, err := subproc.RunGitOutputClass(commandCtx, subproc.GitLifecycle, cmd)
	return string(output), err
}

func cleanGitEnv() []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func sameCleanPath(left, right string) (bool, error) {
	canonicalLeft, err := filepath.EvalSymlinks(left)
	if err != nil {
		return false, err
	}
	canonicalRight, err := filepath.EvalSymlinks(right)
	if err != nil {
		return false, err
	}
	return filepath.Clean(canonicalLeft) == filepath.Clean(canonicalRight), nil
}

func sameAuthorizedRemote(configured, authorized string) bool {
	normalize := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "git@") {
			if host, path, ok := strings.Cut(strings.TrimPrefix(raw, "git@"), ":"); ok {
				raw = "ssh://" + host + "/" + path
			}
		}
		if parsed, err := url.Parse(raw); err == nil && parsed.Host != "" {
			path := strings.TrimSuffix(strings.TrimPrefix(parsed.Path, "/"), ".git")
			return strings.ToLower(parsed.Host) + "/" + strings.ToLower(path)
		}
		cleaned := filepath.Clean(strings.TrimPrefix(raw, "file://"))
		return strings.TrimSuffix(cleaned, ".git")
	}
	return normalize(configured) == normalize(authorized)
}

// retainArtifacts copies local artifact files out of a worker checkout into
// durable project handoff storage and returns references that remain readable
// after the checkout is removed.
func (s *ContextStore) retainArtifacts(projectID, reportID string, artifacts, roots []string) ([]string, error) {
	if s == nil {
		return nil, errors.New("project context store is unavailable")
	}
	if _, err := canonicalProjectID(projectID); err != nil {
		return nil, err
	}
	if _, err := canonicalProjectID(reportID); err != nil {
		return nil, fmt.Errorf("invalid report id: %w", err)
	}
	root, err := filepath.Abs(s.root)
	if err != nil {
		return nil, err
	}
	targetDir := filepath.Join(root, projectID, "handoffs", reportID, "artifacts")
	targetHandle, err := workspaces.CreateDirectoryNoFollow(root, targetDir, 0o700)
	if err != nil {
		return nil, fmt.Errorf("open retained artifact directory: %w", err)
	}
	defer func() { _ = targetHandle.Close() }()
	result := make([]string, 0, len(artifacts))
	for index, artifact := range artifacts {
		trimmed := strings.TrimSpace(artifact)
		if trimmed == "" {
			return nil, errors.New("artifact reference is empty")
		}
		if isRetrievableArtifactReference(trimmed) {
			result = append(result, trimmed)
			continue
		}
		data, readErr := readArchiveArtifact(trimmed, roots)
		if readErr != nil {
			return nil, fmt.Errorf("artifact %q is not retrievable: %w", trimmed, readErr)
		}
		sum := sha256.Sum256(data)
		name := fmt.Sprintf("%d-%s-%s", index, hex.EncodeToString(sum[:8]), sanitizeArtifactName(filepath.Base(trimmed)))
		target := filepath.Join(targetDir, name)
		if err := writeRetainedArtifact(targetHandle, name, data); err != nil {
			return nil, err
		}
		result = append(result, target)
	}
	return result, nil
}

func writeRetainedArtifact(targetHandle workspaces.DirectoryHandle, name string, data []byte) error {
	if createErr := targetHandle.CreateFile(name, data, 0o600); createErr != nil {
		if !errors.Is(createErr, os.ErrExist) {
			return createErr
		}
		mode, modeErr := targetHandle.LstatEntry(name)
		if modeErr != nil || !mode.IsRegular() {
			return errors.New("retained artifact path is not a regular file")
		}
		existing, readErr := targetHandle.ReadFileLimit(name, maxContextFileBytes)
		if readErr != nil || !bytes.Equal(existing, data) {
			return errors.New("retained artifact path contains different data")
		}
	}
	return nil
}

func readArchiveArtifact(path string, roots []string) ([]byte, error) {
	if !filepath.IsAbs(path) && len(roots) == 1 && filepath.IsLocal(path) {
		path = filepath.Join(roots[0], path)
	}
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			continue
		}
		dir, err := workspaces.OpenDirectoryNoFollow(filepath.Dir(filepath.Clean(root)), filepath.Dir(filepath.Clean(path)))
		if err != nil {
			return nil, err
		}
		defer func() { _ = dir.Close() }()
		name := filepath.Base(path)
		mode, err := dir.LstatEntry(name)
		if err != nil || !mode.IsRegular() {
			return nil, errors.New("artifact must be a regular file inside the worker checkout")
		}
		return dir.ReadFileLimit(name, maxContextFileBytes)
	}
	return nil, errors.New("artifact is outside the worker checkout")
}

func isRetrievableArtifactReference(value string) bool {
	lower := strings.ToLower(value)
	for _, prefix := range []string{"http://", "https://", "git://", "ssh://", "git@", "pr:", "mr:", "commit:", "branch:", "artifact:", "s3://"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func sanitizeArtifactName(name string) string {
	name = filepath.Base(name)
	if name == "." || name == "/" || name == "" {
		return "artifact"
	}
	return name
}

// RecoverProjectArchive reconciles handoffs that may have already stamped or
// cleaned up before a crash without issuing a second notification.
func (s *Service) RecoverProjectArchive(ctx context.Context) {
	if s == nil || !s.enabled {
		return
	}
	reviews, err := s.store.ListPendingArchiveReviews(ctx)
	if err != nil {
		return
	}
	for _, review := range reviews {
		project, getErr := s.store.GetWorkspaceScoped(ctx, review.ProjectID)
		if getErr != nil || project.ArchivedAt != nil {
			continue
		}
		task, getErr := s.tasks.GetTask(ctx, review.WorkerTaskID)
		if getErr != nil || task == nil || task.ArchivedAt == nil {
			continue
		}
		report, getErr := s.store.GetReport(ctx, review.LatestReportID)
		if getErr != nil {
			continue
		}
		_ = s.reconcileArchivedWorker(ctx, project, task, review, report)
	}
}
