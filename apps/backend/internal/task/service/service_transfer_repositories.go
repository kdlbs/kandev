package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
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
// refuses a stale or incomplete mapping. The storage verdict covers retained
// checkouts only; the transaction itself decides whether work is settled.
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
	dropRelocatedCheckouts(snapshot, mapping)
	if err := s.dropUnavailableCheckoutOptions(ctx, command.DestinationWorkspaceID, snapshot, mapping); err != nil {
		return nil, err
	}
	return &models.TaskTransferRepositoryProof{
		Snapshot: *snapshot, Mapping: mapping,
		Storage: proveTransferStorage(ctx, command.ExpectedSourceWorkspaceID, command.TaskID, snapshot, mapping, &backing),
	}, nil
}

// dropUnavailableCheckoutOptions leaves repositories unmapped whose partial or
// on-demand download needs Git credentials that the destination does not let
// Kandev manage. No session could start with them there.
func (s *Service) dropUnavailableCheckoutOptions(
	ctx context.Context, workspaceID string, snapshot *models.TaskTransferRepositorySnapshot, mapping map[string]string,
) error {
	var optioned []string
	for _, attachment := range snapshot.Attachments {
		if transferAttachmentHasCheckoutOptions(attachment.Metadata) {
			optioned = append(optioned, attachment.RepositoryID)
		}
	}
	if len(optioned) == 0 || s.checkoutCredentialPolicy == nil {
		return nil
	}
	managed, err := s.checkoutCredentialPolicy(ctx, workspaceID)
	if err != nil || managed {
		return err
	}
	for _, repositoryID := range optioned {
		delete(mapping, repositoryID)
	}
	return nil
}

func transferAttachmentHasCheckoutOptions(encoded string) bool {
	if encoded == "" {
		return false
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(encoded), &metadata); err != nil {
		return true
	}
	options, err := models.GetRepositoryCheckoutOptions(metadata)
	return err != nil || (options != nil && (options.DownloadMode != models.DownloadStandard || len(options.SparseDirectories) > 0))
}

// dropRelocatedCheckouts leaves repositories unmapped whose workspace entry
// would change with the registration. Entries are named after registrations, so
// a task with several of them keeps its layout only under equal names. Next to
// a local workspace root, the entry of a further local repository is a link to
// the registered directory, which has to stay the same one.
func dropRelocatedCheckouts(snapshot *models.TaskTransferRepositorySnapshot, mapping map[string]string) {
	registrations := transferRegistrationsByID(snapshot)
	several := len(snapshot.Attachments)+len(snapshot.FolderNames) > 1
	linked := slices.ContainsFunc(snapshot.Environments, func(environment models.TaskTransferRepositoryEnvironment) bool {
		return environment.WorkspacePath != "" && models.IsLocalWorkspaceExecutorType(environment.ExecutorType)
	})
	first := math.MaxInt
	for _, attachment := range snapshot.Attachments {
		first = min(first, attachment.Position)
	}
	for _, attachment := range snapshot.Attachments {
		target, mapped := mapping[attachment.RepositoryID]
		if !mapped {
			continue
		}
		source, destination := registrations[attachment.RepositoryID], registrations[target]
		renamed := several && source.Name != destination.Name
		unnamed := worktree.SanitizeRepoDirName(destination.Name) == "" && worktree.SanitizeRepoDirName(source.Name) != ""
		relinked := linked && attachment.Position > first && source.LocalPath != "" &&
			!sameResolvedPath(source.LocalPath, destination.LocalPath)
		if renamed || unnamed || relinked {
			delete(mapping, attachment.RepositoryID)
		}
	}
}

func transferRegistrationsByID(snapshot *models.TaskTransferRepositorySnapshot) map[string]models.TaskTransferRepositoryRegistration {
	registrations := make(map[string]models.TaskTransferRepositoryRegistration, len(snapshot.Registrations)+len(snapshot.Candidates))
	for _, registration := range slices.Concat(snapshot.Registrations, snapshot.Candidates) {
		registrations[registration.ID] = registration
	}
	return registrations
}

// transferBranchInputs describes every attachment to the branch planner under
// its source and its destination registration. It fails on metadata that hides
// which pull request an attachment tracks.
func transferBranchInputs(
	snapshot *models.TaskTransferRepositorySnapshot, mapping map[string]string,
) (source, destination []worktree.BranchIdentityInput, ok bool) {
	registrations := transferRegistrationsByID(snapshot)
	for _, attachment := range snapshot.Attachments {
		input := worktree.BranchIdentityInput{
			RepositoryID: attachment.RepositoryID, BaseBranch: attachment.BaseBranch, CheckoutBranch: attachment.CheckoutBranch,
			DefaultBranch: registrations[attachment.RepositoryID].DefaultBranch, Position: attachment.Position,
		}
		if attachment.Metadata != "" {
			var metadata map[string]interface{}
			if err := json.Unmarshal([]byte(attachment.Metadata), &metadata); err != nil {
				return nil, nil, false
			}
			input.PRNumber = taskRepositoryPRNumber(metadata)
		}
		source = append(source, input)
		input.RepositoryID = mapping[attachment.RepositoryID]
		input.DefaultBranch = registrations[input.RepositoryID].DefaultBranch
		destination = append(destination, input)
	}
	return source, destination, true
}

// transferRegistrationsEquivalent applies the new-task identity rules. A local
// registration matches only a local registration with the same physical Git
// backing; a provider registration matches by provider identity on a host the
// destination workspace is configured for, whatever managed cache path either
// side has recorded. A mapping is not proof that storage is reusable.
func (s *Service) transferRegistrationsEquivalent(
	ctx context.Context,
	destinationWorkspaceID string,
	source, candidate models.TaskTransferRepositoryRegistration,
	backing *transferGitBackingResolver,
) bool {
	sourceLocal := transferRegistrationIsLocal(source)
	if sourceLocal != transferRegistrationIsLocal(candidate) {
		return false
	}
	identity := models.CompareTaskTransferProviderIdentity(source, candidate)
	if identity == models.TaskTransferIdentityMismatch {
		return false
	}
	if sourceLocal {
		return !isKandevTaskWorktreePath(candidate.LocalPath, s.discoveryConfig.TaskWorktreeRoots) &&
			backing.same(source.LocalPath, candidate.LocalPath)
	}
	return identity == models.TaskTransferIdentityMatch &&
		s.transferProviderHostConfigured(ctx, destinationWorkspaceID, candidate)
}

// transferRegistrationIsLocal uses the SourceType discriminator. A legacy row
// without a source type is local when it records a path, the same reading
// managed-path persistence applies.
func transferRegistrationIsLocal(registration models.TaskTransferRepositoryRegistration) bool {
	switch registration.SourceType {
	case sourceTypeLocal:
		return true
	case sourceTypeProvider:
		return false
	default:
		return strings.TrimSpace(registration.LocalPath) != ""
	}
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
