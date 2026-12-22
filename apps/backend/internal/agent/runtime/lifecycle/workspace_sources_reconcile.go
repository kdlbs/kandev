package lifecycle

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

const (
	workspaceLayoutRepository      = "repository"
	workspaceLayoutTaskRoot        = "task_root"
	workspaceLayoutCurrentRoot     = "current_root"
	workspaceLayoutKandevDirectory = "kandev_directory"
)

func ownedDirectoryLinkOwner(taskID, taskDirName string) worktree.OwnedDirectoryLinkOwner {
	return worktree.OwnedDirectoryLinkOwner{TaskID: taskID, TaskDirName: taskDirName}
}

// reconcileWorkspaceSources recreates Kandev-owned links from durable source
// specs before a host launch or workspace-only resume.
func reconcileWorkspaceSources(_ context.Context, root string, folders []WorkspaceFolderSpec, owner worktree.OwnedDirectoryLinkOwner) error {
	return reconcileWorkspaceSourcesAtLayout(context.Background(), root, "", folders, owner)
}

func reconcileWorkspaceSourcesAtLayout(_ context.Context, root, workspaceLayout string, folders []WorkspaceFolderSpec, owner worktree.OwnedDirectoryLinkOwner) error {
	if len(folders) == 0 {
		return nil
	}
	if root == "" {
		return fmt.Errorf("workspace root is required for durable folders")
	}
	if err := validateWorkspaceFolderTargets(root, folders); err != nil {
		return err
	}
	var pending []worktree.DirectoryLink
	for _, folder := range folders {
		// A single folder is itself the workspace CWD. It is already visible to
		// the agent and cannot be linked below itself without creating a cycle.
		if sameDirectory(root, folder.LocalPath) {
			continue
		}
		linkRoot, linkName, target := workspaceFolderDestination(root, workspaceLayout, folder)
		if target == "" || !isWorkspaceEntryName(linkName) {
			return fmt.Errorf("invalid durable workspace folder %q placement", folder.Name)
		}
		if sameDirectory(target, folder.LocalPath) {
			continue
		}
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			pending = append(pending, worktree.DirectoryLink{Root: linkRoot, Name: linkName, Target: folder.LocalPath})
			continue
		} else if err != nil {
			return fmt.Errorf("inspect workspace folder entry %q: %w", linkName, err)
		}
		if _, err := worktree.EnsureOwnedDirectoryLink(linkRoot, linkName, folder.LocalPath, owner); err != nil {
			return fmt.Errorf("link workspace folder %q: %w", folder.Name, err)
		}
	}
	return worktree.CreateDirectoryLinks(pending)
}

// reconcileWorkspaceRepositories preserves the legacy call shape used by tests
// and older callers whose root is already the directory where links belong.
func reconcileProjectWorkspace(primaryRepositoryPath, contextPath, taskID, workspaceID, taskDirName string) (string, error) {
	if primaryRepositoryPath == "" || contextPath == "" || taskID == "" || taskDirName == "" {
		return "", fmt.Errorf("project workspace identity or path is incomplete")
	}
	taskRoot := filepath.Dir(primaryRepositoryPath)
	if err := validateProjectWorkspaceOwner(taskRoot, taskID, workspaceID, taskDirName); err != nil {
		return "", err
	}
	absContextPath, contextInfo, err := canonicalProjectContext(contextPath)
	if err != nil {
		return "", err
	}
	if err := validateProjectContextLink(taskRoot, absContextPath, contextInfo); err != nil {
		return "", err
	}
	if _, err := worktree.EnsureOwnedDirectoryLink(taskRoot, "context", absContextPath, worktree.OwnedDirectoryLinkOwner{
		TaskID: taskID, TaskDirName: taskDirName,
	}); err != nil {
		return "", fmt.Errorf("link project context into task workspace: %w", err)
	}
	return taskRoot, nil
}

func validateProjectWorkspaceOwner(taskRoot, taskID, workspaceID, taskDirName string) error {
	marker, found, err := storageworkspaces.ReadOwnershipMarker(taskRoot)
	if err != nil || !found || marker.TaskID != taskID || marker.TaskDirName != taskDirName ||
		(workspaceID != "" && marker.WorkspaceID != "" && marker.WorkspaceID != workspaceID) {
		return fmt.Errorf("project task workspace ownership could not be verified")
	}
	return nil
}

func canonicalProjectContext(contextPath string) (string, os.FileInfo, error) {
	absContextPath, err := filepath.Abs(contextPath)
	if err != nil {
		return "", nil, fmt.Errorf("resolve project context path: %w", err)
	}
	if filepath.Base(absContextPath) != "context" || filepath.Base(filepath.Dir(filepath.Dir(absContextPath))) != "agent-projects" {
		return "", nil, fmt.Errorf("project context path is outside the canonical agent-projects root")
	}
	for current := absContextPath; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() || worktree.IsDirectoryLink(current) {
			return "", nil, fmt.Errorf("project context path contains a non-directory or link")
		}
		if filepath.Base(current) == "agent-projects" {
			break
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", nil, fmt.Errorf("project context path is outside the canonical agent-projects root")
		}
	}
	resolvedContextPath, err := filepath.EvalSymlinks(absContextPath)
	if err != nil || filepath.Clean(resolvedContextPath) != filepath.Clean(absContextPath) {
		return "", nil, fmt.Errorf("project context path is not canonical")
	}
	contextInfo, err := os.Lstat(absContextPath)
	if err != nil || !contextInfo.IsDir() || worktree.IsDirectoryLink(absContextPath) {
		return "", nil, fmt.Errorf("project context path is not a real directory")
	}
	return absContextPath, contextInfo, nil
}

func validateProjectContextLink(taskRoot, absContextPath string, contextInfo os.FileInfo) error {
	linkPath := filepath.Join(taskRoot, "context")
	_, linkErr := os.Lstat(linkPath)
	if linkErr == nil {
		if !worktree.IsDirectoryLink(linkPath) {
			return fmt.Errorf("project context entry is not a directory link")
		}
		linkedContext, statErr := os.Stat(linkPath)
		if statErr != nil {
			return fmt.Errorf("project context link target is unavailable: %w", statErr)
		}
		if !os.SameFile(linkedContext, contextInfo) {
			return fmt.Errorf("project context link points to an unexpected directory")
		}
	} else if !os.IsNotExist(linkErr) {
		return fmt.Errorf("inspect project context link: %w", linkErr)
	}
	return nil
}

// reconcileWorkspaceRepositories recreates Kandev-owned repository links below
// root. A spec whose repository IS the workspace root is skipped: for the local
// executor the primary repository is the workspace root itself, so linking it
// would plant a self-referential junction/symlink inside the user's own
// checkout. This mirrors buildRemoteWorkspaceRepositories, which skips the
// primary for the same reason. The comparison is by filesystem identity, not
// by index, because a host-materialized multi-repo local task roots the
// workspace at ~/.kandev/tasks/<taskDir> — there repositories[0] is a real
// sibling and must keep its link.
func reconcileWorkspaceRepositories(root string, repositories []WorkspaceRepositorySpec, log *logger.Logger, owner worktree.OwnedDirectoryLinkOwner) error {
	return reconcileWorkspaceRepositoriesAtLayout(root, "", repositories, log, owner, "")
}

func validateRepositoryLinkNames(workspacePath, layout string, repositories []WorkspaceRepositorySpec) error {
	if len(repositories) < 2 {
		return nil
	}
	seen := make(map[string]string, len(repositories))
	for index, repository := range repositories {
		_, _, target, err := workspaceRepositoryLinkTarget(workspacePath, layout, repository, index)
		if err != nil {
			return err
		}
		if previous, exists := seen[target]; exists {
			return fmt.Errorf("workspace repositories %q and %q share the same destination: %s", previous, repository.RepoName, target)
		}
		seen[target] = repository.RepoName
	}
	return nil
}

func managedRepositoryLinkRoot(workspacePath, layout, scratchWorkspaceID string, owner worktree.OwnedDirectoryLinkOwner) (bool, error) {
	if layout != workspaceLayoutTaskRoot && scratchWorkspaceID == "" {
		return false, nil
	}
	marker, found, err := storageworkspaces.ReadOwnershipMarker(workspacePath)
	if err != nil {
		return false, fmt.Errorf("inspect workspace ownership marker: %w", err)
	}
	if !found {
		return false, nil
	}
	if marker.TaskID != owner.TaskID || marker.TaskDirName != owner.TaskDirName {
		return false, fmt.Errorf("workspace ownership marker conflicts with requested task root")
	}
	if scratchWorkspaceID != "" {
		if marker.WorkspaceID != scratchWorkspaceID || marker.LayoutVersion != storageworkspaces.LayoutVersionScratch {
			return false, fmt.Errorf("workspace ownership marker conflicts with requested scratch workspace")
		}
		canonical, err := worktree.CanonicalDirectory(workspacePath)
		if err != nil || canonical != workspacePath {
			return false, fmt.Errorf("workspace repository link root is not canonical")
		}
	}
	return true, nil
}

// reconcileWorkspaceRepositoriesAtLayout recreates Kandev-owned repository
// links for a durable workspace. WorkspaceRelativePath is rooted at the task
// directory, so nested placements must be resolved from the task root before
// creating their link. A spec whose destination is already the repository is
// skipped: linking it would plant a self-referential junction/symlink inside
// the checkout. The comparison is by filesystem identity, not by index,
// because a host-materialized multi-repo local task roots the workspace at
// ~/.kandev/tasks/<taskDir> and the primary repository is then a sibling.
func reconcileWorkspaceRepositoriesAtLayout(
	workspacePath, workspaceLayout string, repositories []WorkspaceRepositorySpec,
	log *logger.Logger, owner worktree.OwnedDirectoryLinkOwner, scratchWorkspaceID string,
) error {
	if len(repositories) == 0 {
		return nil
	}
	if workspacePath == "" {
		return fmt.Errorf("workspace root is required for durable repositories")
	}
	if err := validateWorkspaceSourceLinkAliases(workspacePath, workspaceLayout, nil, repositories); err != nil {
		return err
	}
	managed, err := managedRepositoryLinkRoot(workspacePath, workspaceLayout, scratchWorkspaceID, owner)
	if err != nil {
		return err
	}
	return reconcileWorkspaceRepositoryLinks(workspacePath, workspaceLayout, repositories, log, owner, managed)
}

func reconcileWorkspaceRepositoryLinks(
	workspacePath, workspaceLayout string, repositories []WorkspaceRepositorySpec,
	log *logger.Logger, owner worktree.OwnedDirectoryLinkOwner, managed bool,
) error {
	var pending, owned []worktree.DirectoryLink
	for index, repository := range repositories {
		if !isWorkspaceEntryName(repository.RepoName) || repository.RepositoryPath == "" {
			return fmt.Errorf("invalid durable workspace repository")
		}
		linkRoot, linkName, target, err := workspaceRepositoryLinkTarget(workspacePath, workspaceLayout, repository, index)
		if err != nil {
			return err
		}
		link := worktree.DirectoryLink{Root: linkRoot, Name: linkName, Target: repository.RepositoryPath}
		directlyManaged := managed && linkRoot == workspacePath
		needed, err := repositoryLinkNeedsReconciliation(target, link, directlyManaged, log)
		if err != nil {
			return err
		}
		if !needed {
			continue
		}
		info, err := os.Stat(repository.RepositoryPath)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("workspace repository %q target is missing: %s", repository.RepoName, repository.RepositoryPath)
		}
		if directlyManaged {
			if _, err := os.Lstat(target); os.IsNotExist(err) {
				pending = append(pending, link)
				continue
			} else if err != nil {
				return fmt.Errorf("inspect workspace repository entry %q: %w", linkName, err)
			}
			owned = append(owned, link)
			continue
		}
		pending = append(pending, link)
	}
	for _, link := range owned {
		if _, err := worktree.EnsureOwnedDirectoryLink(link.Root, link.Name, link.Target, owner); err != nil {
			return fmt.Errorf("link workspace repository %q: %w", link.Name, err)
		}
	}
	return worktree.CreateDirectoryLinks(pending)
}

func validateWorkspaceSourceLinkAliases(
	workspacePath, workspaceLayout string, folders []WorkspaceFolderSpec, repositories []WorkspaceRepositorySpec,
) error {
	if err := validateRepositoryLinkNames(workspacePath, workspaceLayout, repositories); err != nil {
		return err
	}
	paths, err := workspaceSourceLinkPaths(workspacePath, workspaceLayout, folders, repositories)
	if err != nil {
		return err
	}
	return rejectAliasedWorkspaceSourcePaths(paths)
}

func workspaceSourceLinkPaths(
	workspacePath, workspaceLayout string, folders []WorkspaceFolderSpec, repositories []WorkspaceRepositorySpec,
) ([]string, error) {
	paths := make([]string, 0, len(folders)+len(repositories))
	for _, folder := range folders {
		if !isWorkspaceEntryName(folder.Name) || folder.LocalPath == "" {
			return nil, fmt.Errorf("invalid durable workspace folder")
		}
		if sameDirectory(workspacePath, folder.LocalPath) {
			continue
		}
		root, name, target := workspaceFolderDestination(workspacePath, workspaceLayout, folder)
		if target == "" || !isWorkspaceEntryName(name) {
			return nil, fmt.Errorf("invalid durable workspace folder %q placement", folder.Name)
		}
		paths = append(paths, filepath.Join(root, name))
	}
	for index, repository := range repositories {
		root, name, target, err := workspaceRepositoryLinkTarget(workspacePath, workspaceLayout, repository, index)
		if err != nil {
			return nil, err
		}
		if target == workspacePath && sameDirectory(target, repository.RepositoryPath) {
			continue
		}
		paths = append(paths, filepath.Join(root, name))
	}
	return paths, nil
}

type workspaceSourcePath struct {
	path string
	info os.FileInfo
}

func rejectAliasedWorkspaceSourcePaths(paths []string) error {
	seen := make(map[string]struct{}, len(paths))
	existing := make([]workspaceSourcePath, 0, len(paths))
	for _, path := range paths {
		clean := filepath.Clean(path)
		if _, ok := seen[clean]; ok {
			return fmt.Errorf("workspace sources share destination: %s", path)
		}
		seen[clean] = struct{}{}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect workspace source destination %q: %w", path, err)
		}
		if err := rejectWorkspaceSourcePathAlias(path, info, existing); err != nil {
			return err
		}
		existing = append(existing, workspaceSourcePath{path: path, info: info})
	}
	return nil
}

func rejectWorkspaceSourcePathAlias(path string, info os.FileInfo, existing []workspaceSourcePath) error {
	for _, prior := range existing {
		if os.SameFile(info, prior.info) {
			return fmt.Errorf("workspace source destinations %q and %q refer to the same entry", prior.path, path)
		}
	}
	return nil
}

func repositoryLinkNeedsReconciliation(path string, link worktree.DirectoryLink, managed bool, log *logger.Logger) (bool, error) {
	if !managed && path != link.Root {
		needed, err := worktree.DirectoryLinkRequired(context.Background(), path, link.Target)
		if err != nil {
			return false, fmt.Errorf("inspect workspace repository entry %q: %w", link.Name, err)
		}
		return needed, nil
	}
	if sameDirectory(path, link.Target) {
		warnSelfReferentialEntry(link.Root, link.Name, log)
		return false, nil
	}
	return true, nil
}

func workspaceRepositoryLinkTarget(workspacePath, workspaceLayout string, repository WorkspaceRepositorySpec, index int) (string, string, string, error) {
	linkRoot := workspacePath
	linkName := workspaceRepositoryEntryName(repository.RepoName)
	switch {
	case repository.WorkspaceRelativePath != "":
		target := workspaceRepositoryCandidate(workspacePath, workspaceLayout, repository.RepoName, repository.WorkspaceRelativePath)
		if target == "" {
			return "", "", "", fmt.Errorf("invalid durable workspace repository %q placement", repository.RepoName)
		}
		return filepath.Dir(target), filepath.Base(target), target, nil
	case workspaceLayout == workspaceLayoutTaskRoot:
		return linkRoot, linkName, filepath.Join(workspacePath, linkName), nil
	case workspaceLayout == workspaceLayoutKandevDirectory:
		linkRoot = filepath.Join(workspacePath, "kandev")
		return linkRoot, linkName, filepath.Join(linkRoot, linkName), nil
	case index == 0 && sameDirectory(workspacePath, repository.RepositoryPath):
		return linkRoot, linkName, workspacePath, nil
	default:
		return linkRoot, linkName, filepath.Join(linkRoot, linkName), nil
	}
}

// selfReferentialEntryWarning is shared with the tests that assert the user is
// told about a stale entry, so the two cannot drift apart silently.
const selfReferentialEntryWarning = "workspace entry links to the workspace root; remove that entry to stop tools recursing into it"

// warnSelfReferentialEntry surfaces a link an earlier release planted inside
// the user's own repository, and deliberately leaves it in place.
//
// Kandev writes no ownership marker into user-owned sources, so such an entry
// cannot be shown to be ours: a user, or the repository itself, may keep a link
// of the same name and target on purpose, and deleting it would destroy content
// that is not ours. A stat-then-remove sequence could not close the window
// between the check and the unlink either — the entry can be swapped for an
// unrelated empty directory in between, which os.Remove would happily delete.
// Reporting it costs the user one command and risks nothing.
func warnSelfReferentialEntry(root, name string, log *logger.Logger) {
	if log == nil {
		return
	}
	selfLink, err := worktree.IsSelfReferentialDirectoryLink(root, name)
	if err != nil || !selfLink {
		return
	}
	// The guidance is deliberately shell-neutral. A ready-to-paste command built
	// from the entry path would need per-shell escaping, and a path carrying
	// $(), backticks or %VAR% would otherwise reach a shell that expands it.
	log.Warn(selfReferentialEntryWarning,
		zap.String("entry", filepath.Join(root, name)),
		zap.String("note", "the entry is a directory link, not a copy: removing it leaves the repository untouched"))
}

// isWorkspaceEntryName reports whether name is usable as a single entry below
// an owned workspace root. "." and ".." survive a filepath.Base round-trip, so
// they are rejected explicitly here rather than deeper in the worktree helpers,
// which would surface them as a confusing "owned link entry already exists".
func isWorkspaceEntryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if filepath.Base(name) != name {
		return false
	}
	// A bare root survives the Base round-trip too — filepath.Base("/") is "/"
	// on Unix and filepath.Base(`\`) is `\` on Windows — and joining it resolves
	// back to the root itself rather than to an entry below it.
	return name != "/" && name != string(filepath.Separator) && filepath.VolumeName(name) == ""
}

// sameDirectory reports whether two paths name the same directory on disk.
// The comparison is filesystem identity rather than path text: os.Stat follows
// junctions and Unix symlinks alike, and os.SameFile compares volume and file
// index, which also absorbs 8.3 short paths and path case. A canonical-path
// comparison would not do — filepath.EvalSymlinks does not traverse a Windows
// junction, it returns the link's own path.
//
// A path that cannot be stat'ed is not the same directory: the workspace root
// may not exist yet, and the caller must then fall through to link creation.
// Both sides must be directories, so that a repository path replaced by a
// regular file falls through to the caller's IsDir validation instead of being
// skipped as "already the root".
func sameDirectory(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	leftInfo, err := os.Stat(left)
	if err != nil || !leftInfo.IsDir() {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil || !rightInfo.IsDir() {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}

func workspaceRepositorySpecsFromLaunch(req *LaunchRequest) []WorkspaceRepositorySpec {
	if req == nil {
		return nil
	}
	specs := req.RepoSpecs()
	result := make([]WorkspaceRepositorySpec, 0, len(specs))
	for _, spec := range specs {
		worktreePath := launchRepoWorktreePath(req, spec)
		result = append(result, WorkspaceRepositorySpec{
			RepositoryID: spec.RepositoryID, RepositoryPath: spec.RepositoryPath, WorktreePath: worktreePath,
			RepoName:       spec.RepoName,
			IntegrationRef: spec.IntegrationRef,
			BaseBranch:     spec.BaseBranch, BaseBranchFallbackPolicy: spec.BaseBranchFallbackPolicy,
			DefaultBranch: spec.DefaultBranch, CheckoutBranch: spec.CheckoutBranch,
			PRNumber: spec.PRNumber, QualifiedPRBase: spec.QualifiedPRBase,
			ComparisonTarget: spec.ComparisonTarget,
			WorktreeID:       spec.WorktreeID, WorktreeBranchPrefix: spec.WorktreeBranchPrefix,
			WorktreeBranchTemplate: spec.WorktreeBranchTemplate, PullBeforeWorktree: spec.PullBeforeWorktree,
			RemoteSyncHandled: spec.RemoteSyncHandled,
			BranchSlug:        spec.BranchSlug, BranchIdentitySlug: spec.BranchIdentitySlug,
			WorkspaceRelativePath: spec.WorkspaceRelativePath,
		})
	}
	return result
}

func launchRepoWorktreePath(req *LaunchRequest, spec RepoLaunchSpec) string {
	root := launchTaskWorkspaceRoot(req)
	if root == "" {
		return ""
	}
	relative := strings.TrimSpace(spec.WorkspaceRelativePath)
	if relative == "" {
		primaryOnly := !launchUsesTaskRoot(req) && filepath.Clean(root) == filepath.Clean(req.WorkspacePath)
		if req.ExecutorType != string(models.ExecutorTypeWorktree) || primaryOnly {
			return ""
		}
		repoDir := worktree.SanitizeRepoDirName(spec.RepoName)
		if repoDir == "" {
			return ""
		}
		relative = repoDir
		if slug := worktree.SanitizeBranchSlug(spec.BranchSlug); slug != "" {
			relative += "-" + slug
		}
	}
	return filepath.Join(root, filepath.FromSlash(relative))
}

func repositoryIDsFromLaunch(req *LaunchRequest) []string {
	if req == nil {
		return nil
	}
	specs := req.RepoSpecs()
	ids := make([]string, 0, len(specs))
	seen := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		if spec.RepositoryID == "" {
			continue
		}
		if _, exists := seen[spec.RepositoryID]; exists {
			continue
		}
		seen[spec.RepositoryID] = struct{}{}
		ids = append(ids, spec.RepositoryID)
	}
	sort.Strings(ids)
	return ids
}

func repositoryIDsFromWorkspace(specs []WorkspaceRepositorySpec) []string {
	ids := make([]string, 0, len(specs))
	seen := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		if spec.RepositoryID == "" {
			continue
		}
		if _, exists := seen[spec.RepositoryID]; exists {
			continue
		}
		seen[spec.RepositoryID] = struct{}{}
		ids = append(ids, spec.RepositoryID)
	}
	sort.Strings(ids)
	return ids
}

// workspaceRepositoryCandidate resolves the physical checkout represented by
// one durable repository spec. WorkspaceRelativePath is rooted at the task
// directory. A repository-layout workspace exposes the primary checkout as
// WorkspacePath, so its task root is the parent of that path; a task-root
// workspace exposes the task directory itself.
func workspaceRepositoryCandidate(workspacePath, workspaceLayout, repoName, workspaceRelativePath string) string {
	if workspacePath == "" {
		return ""
	}
	if workspaceRelativePath != "" {
		root := workspacePath
		if workspaceLayout != workspaceLayoutTaskRoot && workspaceLayout != workspaceLayoutCurrentRoot && workspaceLayout != workspaceLayoutKandevDirectory {
			root = filepath.Dir(workspacePath)
		}
		relative := filepath.Clean(filepath.FromSlash(workspaceRelativePath))
		if relative == "." || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return ""
		}
		candidate := filepath.Join(root, relative)
		contained, err := filepath.Rel(root, candidate)
		if err != nil || contained == ".." || strings.HasPrefix(contained, ".."+string(filepath.Separator)) {
			return ""
		}
		return candidate
	}
	if workspaceLayout == workspaceLayoutKandevDirectory {
		return filepath.Join(workspacePath, "kandev", workspaceRepositoryEntryName(repoName))
	}
	if workspaceLayout == workspaceLayoutTaskRoot {
		return filepath.Join(workspacePath, workspaceRepositoryEntryName(repoName))
	}
	return workspacePath
}

func workspaceRepositoryValidationCandidates(workspacePath, workspaceLayout string, repositories []WorkspaceRepositorySpec, index int) []string {
	if index < 0 || index >= len(repositories) {
		return nil
	}
	repository := repositories[index]
	candidate := workspaceRepositoryCandidate(workspacePath, workspaceLayout, repository.RepoName, repository.WorkspaceRelativePath)
	if repository.WorkspaceRelativePath != "" {
		return []string{candidate}
	}
	if workspaceLayout == workspaceLayoutKandevDirectory {
		return []string{candidate}
	}
	if index > 0 {
		return []string{filepath.Join(workspacePath, workspaceRepositoryEntryName(repository.RepoName))}
	}
	if workspaceLayout == workspaceLayoutCurrentRoot || len(repositories) > 1 {
		return []string{candidate, filepath.Join(workspacePath, workspaceRepositoryEntryName(repository.RepoName))}
	}
	return []string{candidate}
}

func workspaceFolderDestination(workspacePath, workspaceLayout string, folder WorkspaceFolderSpec) (string, string, string) {
	if folder.WorkspaceRelativePath != "" {
		relative := filepath.Clean(filepath.FromSlash(folder.WorkspaceRelativePath))
		if relative == "." || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", "", ""
		}
		target := filepath.Join(workspacePath, relative)
		contained, err := filepath.Rel(workspacePath, target)
		if err != nil || contained == ".." || strings.HasPrefix(contained, ".."+string(filepath.Separator)) {
			return "", "", ""
		}
		return filepath.Dir(target), filepath.Base(target), target
	}
	if workspaceLayout == workspaceLayoutKandevDirectory {
		root := filepath.Join(workspacePath, "kandev")
		return root, folder.Name, filepath.Join(root, folder.Name)
	}
	return workspacePath, folder.Name, filepath.Join(workspacePath, folder.Name)
}

func workspaceSourceRoots(
	folders []WorkspaceFolderSpec,
	repositories []WorkspaceRepositorySpec,
	projectWorkspaces ...*ProjectWorkspaceAccess,
) []string {
	var projectWorkspace *ProjectWorkspaceAccess
	if len(projectWorkspaces) > 0 {
		projectWorkspace = projectWorkspaces[0]
	}
	roots := make([]string, 0, len(folders)+len(repositories))
	seen := make(map[string]struct{}, cap(roots))
	add := func(path string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
		if err != nil {
			return
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			return
		}
		if _, ok := seen[resolved]; ok {
			return
		}
		seen[resolved] = struct{}{}
		roots = append(roots, resolved)
	}
	for _, folder := range folders {
		add(folder.LocalPath)
	}
	if projectWorkspace != nil {
		add(projectWorkspace.ContextPath)
		for _, path := range projectWorkspace.RepositoryWorktreePaths {
			add(path)
		}
	} else {
		for _, repository := range repositories {
			add(repository.RepositoryPath)
			// An adopted worktree is a linked checkout at an arbitrary depth below
			// the task root. The agentctl tracker graph discovers it through this
			// explicit source root after restart or session resume.
			add(repository.WorktreePath)
		}
	}
	return roots
}

func projectWritableRoots(projectWorkspace *ProjectWorkspaceAccess) ([]string, error) {
	if projectWorkspace == nil {
		return nil, nil
	}
	if projectWorkspace.ContextPath == "" {
		return nil, fmt.Errorf("agent project context write root is unavailable")
	}
	if len(projectWorkspace.RepositoryWorktreePaths) == 0 {
		return nil, fmt.Errorf("agent project repository write roots are unavailable")
	}
	roots := make([]string, 0, len(projectWorkspace.RepositoryWorktreePaths)+1)
	seen := make(map[string]struct{}, cap(roots))
	for _, path := range append([]string{projectWorkspace.ContextPath}, projectWorkspace.RepositoryWorktreePaths...) {
		if path == "" {
			return nil, fmt.Errorf("agent project repository write root is unavailable")
		}
		resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
		if err != nil {
			return nil, fmt.Errorf("resolve agent project write root %q: %w", path, err)
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return nil, fmt.Errorf("stat agent project write root %q: %w", path, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("agent project write root %q is not a directory", path)
		}
		if _, ok := seen[resolved]; ok {
			continue
		}
		seen[resolved] = struct{}{}
		roots = append(roots, resolved)
	}
	return roots, nil
}
