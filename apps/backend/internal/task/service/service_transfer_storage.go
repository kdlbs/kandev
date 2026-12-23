package service

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

// transferStorageProver checks, without writing, that every retained root,
// checkout, and branch of a task stays valid in the destination workspace.
type transferStorageProver struct {
	ctx               context.Context
	sourceWorkspaceID string
	taskID            string
	snapshot          *models.TaskTransferRepositorySnapshot
	mapping           map[string]string
	registrations     map[string]models.TaskTransferRepositoryRegistration
	backing           *transferGitBackingResolver
}

func proveTransferStorage(
	ctx context.Context,
	sourceWorkspaceID, taskID string,
	snapshot *models.TaskTransferRepositorySnapshot,
	mapping map[string]string,
	backing *transferGitBackingResolver,
) models.TaskTransferStorageVerdict {
	prover := transferStorageProver{
		ctx: ctx, sourceWorkspaceID: sourceWorkspaceID, taskID: taskID, snapshot: snapshot, mapping: mapping,
		registrations: map[string]models.TaskTransferRepositoryRegistration{}, backing: backing,
	}
	for _, registration := range slices.Concat(snapshot.Registrations, snapshot.Candidates) {
		prover.registrations[registration.ID] = registration
	}
	verdict := models.TaskTransferStorageReusable
	for _, slot := range snapshot.Slots {
		verdict = weakerTransferStorage(verdict, prover.slot(slot))
	}
	for _, environment := range snapshot.Environments {
		verdict = weakerTransferStorage(verdict, prover.root(environment))
	}
	return verdict
}

// weakerTransferStorage keeps the verdict that refuses more: one source-owned
// slot decides the task, and one unproved slot outweighs any number of proofs.
func weakerTransferStorage(left, right models.TaskTransferStorageVerdict) models.TaskTransferStorageVerdict {
	for _, verdict := range []models.TaskTransferStorageVerdict{
		models.TaskTransferStorageUnsupported, models.TaskTransferStorageUnproved,
	} {
		if left == verdict || right == verdict {
			return verdict
		}
	}
	return models.TaskTransferStorageReusable
}

// slot compares the Git storage a slot came from with the storage of its
// destination registration. An active checkout must also prove its branch and
// reciprocal Git registration there.
func (p *transferStorageProver) slot(slot models.TaskTransferRepositorySlot) models.TaskTransferStorageVerdict {
	if !slot.HasStorage() {
		return models.TaskTransferStorageReusable
	}
	if p.sourceScoped(slot.WorktreePath) {
		return models.TaskTransferStorageUnsupported
	}
	destination := p.registrations[p.mapping[slot.RepositoryID]]
	recorded := []string{slot.SourceClonePath, gitDirOwner(slot.SourceCommonDir)}
	if slot.SourceClonePath == "" && slot.SourceCommonDir == "" {
		recorded = []string{p.registrations[slot.RepositoryID].LocalPath}
	}
	verdict := models.TaskTransferStorageReusable
	for _, path := range recorded {
		if path != "" || len(recorded) == 1 {
			verdict = weakerTransferStorage(verdict, p.sameBacking(path, destination.LocalPath))
		}
	}
	if verdict != models.TaskTransferStorageReusable || !slot.Active || slot.WorktreePath == "" {
		return verdict
	}
	if _, err := worktree.InspectCheckoutIdentity(p.ctx, worktree.PreservationRequest{
		RepositoryPath: destination.LocalPath, WorktreePath: slot.WorktreePath,
		ExpectedBranch: slot.WorktreeBranch, WorktreeID: slot.WorktreeID,
	}); err != nil {
		return models.TaskTransferStorageUnproved
	}
	return models.TaskTransferStorageReusable
}

// sameBacking reports a different backing only when it is proved. A
// destination without local storage cannot hold the source's refs or objects.
func (p *transferStorageProver) sameBacking(source, destination string) models.TaskTransferStorageVerdict {
	sourceDir := p.backing.commonDir(source)
	if sourceDir == "" {
		return models.TaskTransferStorageUnproved
	}
	if strings.TrimSpace(destination) == "" {
		return models.TaskTransferStorageUnsupported
	}
	destinationDir := p.backing.commonDir(destination)
	switch {
	case destinationDir == "":
		return models.TaskTransferStorageUnproved
	case sameResolvedPath(sourceDir, destinationDir):
		return models.TaskTransferStorageReusable
	default:
		return models.TaskTransferStorageUnsupported
	}
}

// root accepts a workspace root that is a destination registration's own
// directory, or that contains a checkout of this task, and that neither its
// path nor its ownership marker ties to the source workspace.
func (p *transferStorageProver) root(environment models.TaskTransferRepositoryEnvironment) models.TaskTransferStorageVerdict {
	root := environment.WorkspacePath
	if root == "" {
		return models.TaskTransferStorageReusable
	}
	if p.sourceScoped(root) {
		return models.TaskTransferStorageUnsupported
	}
	if verdict := p.ownershipMarker(environment); verdict != models.TaskTransferStorageReusable {
		return verdict
	}
	for _, target := range p.mapping {
		if path := p.registrations[target].LocalPath; path != "" && sameResolvedPath(root, path) {
			return models.TaskTransferStorageReusable
		}
	}
	for _, slot := range p.snapshot.Slots {
		if slot.EnvironmentID == environment.ID && slot.Active && slot.WorktreePath != "" &&
			pathAtOrInsideRoot(normalizeTaskWorktreePath(slot.WorktreePath), normalizeTaskWorktreePath(root)) {
			return models.TaskTransferStorageReusable
		}
	}
	return models.TaskTransferStorageUnsupported
}

// ownershipMarker reads the marker of the workspace root. A root that is one
// checkout inside the task directory leaves the marker in that directory. An
// absent marker proves nothing; the caller still has to verify a checkout.
func (p *transferStorageProver) ownershipMarker(environment models.TaskTransferRepositoryEnvironment) models.TaskTransferStorageVerdict {
	directories := []string{environment.WorkspacePath}
	if parent := filepath.Dir(environment.WorkspacePath); environment.TaskDirName != "" && filepath.Base(parent) == environment.TaskDirName {
		directories = append(directories, parent)
	}
	for _, directory := range directories {
		marker, marked, err := workspaces.ReadOwnershipMarker(directory)
		if err != nil {
			return models.TaskTransferStorageUnproved
		}
		if marked && (marker.WorkspaceID != "" || marker.TaskID != p.taskID || marker.TaskDirName != environment.TaskDirName) {
			return models.TaskTransferStorageUnsupported
		}
	}
	return models.TaskTransferStorageReusable
}

// sourceScoped reports a path that names the source workspace, as managed
// clones and scratch roots do.
func (p *transferStorageProver) sourceScoped(path string) bool {
	return path != "" && slices.Contains(strings.Split(filepath.ToSlash(filepath.Clean(path)), "/"), p.sourceWorkspaceID)
}

const gitMetadataEntry = ".git"

// gitDirOwner returns the checkout holding a recorded ".git" entry, which Git
// can resolve whether that entry is a directory or a linked-worktree file.
func gitDirOwner(commonDir string) string {
	if filepath.Base(commonDir) == gitMetadataEntry {
		return filepath.Dir(commonDir)
	}
	return commonDir
}
