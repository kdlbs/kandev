package service

import (
	"context"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

type taskTransferRepositorySnapshotReader interface {
	ReadTaskTransferRepositorySnapshot(context.Context, string, string) (*models.TaskTransferRepositorySnapshot, error)
}

// attachTaskTransferRepositoryProof runs the repository preflight. A read
// failure is not a domain rejection: a durable Web attempt audits a
// non-barrier conflict so the same key stays retryable.
func (s *Service) attachTaskTransferRepositoryProof(ctx context.Context, command *models.TaskTransferCommand) error {
	proof, err := s.prepareTaskTransferRepositoryProof(ctx, *command)
	if err != nil {
		result := models.TaskTransferAuditFailed
		if command.DurableRejection {
			result = models.TaskTransferAuditConflict
		}
		return errors.Join(err, s.AuditTaskTransferAttempt(ctx, *command, result))
	}
	command.RepositoryProof = proof
	return nil
}

// prepareTaskTransferRepositoryProof resolves the unique destination
// registration of every repository the task references. It writes nothing:
// the transfer transaction rereads the snapshot under its reservation and
// refuses a stale or incomplete mapping. Runtime quiescence and storage
// validity are not proved here, so the proof never attests them.
func (s *Service) prepareTaskTransferRepositoryProof(
	ctx context.Context, command models.TaskTransferCommand,
) (*models.TaskTransferRepositoryProof, error) {
	reader, ok := s.tasks.(taskTransferRepositorySnapshotReader)
	if !ok {
		return nil, nil
	}
	snapshot, err := reader.ReadTaskTransferRepositorySnapshot(ctx, command.TaskID, command.DestinationWorkspaceID)
	if err != nil {
		return nil, err
	}
	if len(snapshot.References) == 0 {
		return nil, nil
	}
	backing := transferGitBackingResolver{ctx: ctx, commonDirs: map[string]string{}}
	mapping := make(map[string]string, len(snapshot.Registrations))
	claims := make(map[string]int, len(snapshot.Registrations))
	for _, source := range snapshot.Registrations {
		if source.Deleted || source.WorkspaceID != command.ExpectedSourceWorkspaceID {
			continue
		}
		var matches []string
		for _, candidate := range snapshot.Candidates {
			if s.transferRegistrationsEquivalent(ctx, command.DestinationWorkspaceID, source, candidate, &backing) {
				matches = append(matches, candidate.ID)
			}
		}
		if len(matches) == 1 {
			mapping[source.ID] = matches[0]
			claims[matches[0]]++
		}
	}
	for sourceID, target := range mapping {
		if claims[target] > 1 {
			delete(mapping, sourceID)
		}
	}
	return &models.TaskTransferRepositoryProof{Snapshot: *snapshot, Mapping: mapping}, nil
}

// transferRegistrationsEquivalent applies the new-task identity rules. A local
// registration matches only a local registration with the same physical Git
// backing; a remote registration matches by provider identity on a host the
// destination workspace is configured for.
func (s *Service) transferRegistrationsEquivalent(
	ctx context.Context,
	destinationWorkspaceID string,
	source, candidate models.TaskTransferRepositoryRegistration,
	backing *transferGitBackingResolver,
) bool {
	if isKandevTaskWorktreePath(candidate.LocalPath, s.discoveryConfig.TaskWorktreeRoots) {
		return false
	}
	sourceLocal := strings.TrimSpace(source.LocalPath) != ""
	if sourceLocal != (strings.TrimSpace(candidate.LocalPath) != "") {
		return false
	}
	match, conflict := transferProviderIdentityMatch(source, candidate)
	if conflict {
		return false
	}
	if sourceLocal {
		return backing.same(source.LocalPath, candidate.LocalPath)
	}
	return match && s.transferProviderHostConfigured(ctx, destinationWorkspaceID, candidate)
}

// transferProviderIdentityMatch compares provider identities. Immutable
// provider repository IDs decide whenever both sides carry one, so a
// mismatched ID is never downgraded to an owner/name match.
func transferProviderIdentityMatch(source, candidate models.TaskTransferRepositoryRegistration) (match, conflict bool) {
	if source.ProviderScope != "" && source.ProviderRepoID != "" &&
		candidate.ProviderScope != "" && candidate.ProviderRepoID != "" {
		same := source.Provider == candidate.Provider && source.ProviderScope == candidate.ProviderScope &&
			source.ProviderRepoID == candidate.ProviderRepoID
		return same, !same
	}
	if source.Provider == "" || source.ProviderOwner == "" || source.ProviderName == "" ||
		candidate.Provider == "" || candidate.ProviderOwner == "" || candidate.ProviderName == "" {
		return false, false
	}
	same := sameProviderIdentity(
		&models.Repository{Provider: source.Provider, ProviderHost: source.ProviderHost,
			ProviderOwner: source.ProviderOwner, ProviderName: source.ProviderName},
		&models.Repository{Provider: candidate.Provider, ProviderHost: candidate.ProviderHost,
			ProviderOwner: candidate.ProviderOwner, ProviderName: candidate.ProviderName},
	)
	return same, !same
}

const transferGitLabDefaultHost = "https://gitlab.com"

// transferProviderHostConfigured requires the destination workspace to accept
// the candidate's GitHub or GitLab origin under the normal registration rules.
// An unverifiable origin is not a match.
func (s *Service) transferProviderHostConfigured(
	ctx context.Context, destinationWorkspaceID string, candidate models.TaskTransferRepositoryRegistration,
) bool {
	if candidate.Provider != providerGitHub && candidate.Provider != providerGitLab {
		return true
	}
	remoteURL := strings.TrimSpace(candidate.RemoteURL)
	if remoteURL == "" {
		host := normalizeProviderHost(candidate.Provider, candidate.ProviderHost)
		if host == "" && candidate.Provider == providerGitLab {
			host = transferGitLabDefaultHost
		}
		if host == "" {
			return false
		}
		remoteURL = host + "/" + candidate.ProviderOwner + "/" + candidate.ProviderName + ".git"
	}
	input := TaskRepositoryInput{RemoteURL: remoteURL, Provider: candidate.Provider}
	return s.verifyRemoteRepositoryOrigin(ctx, destinationWorkspaceID, &input) == nil
}

// transferGitBackingResolver memoizes read-only Git common-directory probes
// for one preflight. A probe failure proves nothing and never matches.
type transferGitBackingResolver struct {
	ctx        context.Context
	commonDirs map[string]string
}

func (r *transferGitBackingResolver) same(left, right string) bool {
	leftDir, rightDir := r.commonDir(left), r.commonDir(right)
	return leftDir != "" && rightDir != "" && sameResolvedPath(leftDir, rightDir)
}

func (r *transferGitBackingResolver) commonDir(path string) string {
	if dir, ok := r.commonDirs[path]; ok {
		return dir
	}
	dir, err := repositoryCommonDir(r.ctx, &models.Repository{LocalPath: path}, &models.TaskEnvironmentRepo{})
	if err != nil {
		dir = ""
	}
	r.commonDirs[path] = dir
	return dir
}
