package plugins

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SourceIssueLink is the durable Host-owned task/source association.
type SourceIssueLink = state.SourceIssueLink

const (
	sourceIssueProviderCallTimeout = 15 * time.Second
	sourceIssueMaxTransitions      = 200
	sourceIssueMaxIdentifierBytes  = 1024
	sourceIssueMaxOperations       = 3
)

var ErrSourceIssueProviderUnavailable = errors.New("plugins: source issue provider is unavailable")

// SourceIssueProviderBinding is the Host-verified identity of a stored link.
type SourceIssueProviderBinding struct {
	WorkspaceID    string
	TaskID         string
	Provider       string
	InstallationID string
	SourceID       string
}

// SourceIssueProviderCapabilities is the validated provider observation.
type SourceIssueProviderCapabilities struct {
	SourceID    string
	Identifier  string
	URL         string
	Title       string
	StatusID    string
	StatusName  string
	Transitions []pluginsdk.SourceIssueTransition
	Operations  []string
	Revision    string
	// Generation binds the observation to the provider's dispatch generation.
	Generation string
}

// SourceIssueProviderWriteback is one typed provider mutation.
type SourceIssueProviderWriteback struct {
	OperationID      string
	Operation        string
	ExpectedRevision string
	// ExpectedGeneration pins the write to the observation's dispatch
	// generation. A replacement process cannot receive the write.
	ExpectedGeneration string
	Body               string
	TargetID           string
	DurationSeconds    int32
	StartedAt          string
	Comment            string
}

// SourceIssueLink reads the stored plugin link for a task.
func (s *Service) SourceIssueLink(ctx context.Context, workspaceID, taskID string) (SourceIssueLink, error) {
	store := s.exactCommandStoreDep()
	if store == nil {
		return SourceIssueLink{}, errors.New("plugins: command store is unavailable")
	}
	return store.GetTaskSourceIssueLink(ctx, workspaceID, taskID)
}

// LinkTaskSourceIssue stores the first plugin link for a task at the observed
// task version.
func (s *Service) LinkTaskSourceIssue(ctx context.Context, link SourceIssueLink, expectedTaskVersion string) (SourceIssueLink, bool, error) {
	store := s.exactCommandStoreDep()
	if store == nil {
		return SourceIssueLink{}, false, errors.New("plugins: command store is unavailable")
	}
	return store.LinkTaskSourceIssue(ctx, link, expectedTaskVersion)
}

// GetSourceIssueProviderCapabilities dispatches one bounded provider read.
func (s *Service) GetSourceIssueProviderCapabilities(ctx context.Context, binding SourceIssueProviderBinding) (*SourceIssueProviderCapabilities, error) {
	var capabilities *SourceIssueProviderCapabilities
	err := s.withSourceIssueProvider(ctx, binding, []string{"host.v2.read:source_issues"}, "",
		func(callCtx context.Context, remote *pluginsdk.RemotePlugin, record *store.Record, contextMsg *pluginsdk.SourceIssueProviderContext) error {
			response, err := remote.GetSourceIssueProviderCapabilities(callCtx, &pluginsdk.SourceIssueProviderCapabilitiesRequest{
				RequestId: uuid.NewString(), Context: contextMsg, SourceId: binding.SourceID,
			})
			if err != nil {
				return sourceIssueProviderReadError(err)
			}
			if response == nil || response.GetSourceId() != binding.SourceID ||
				strings.TrimSpace(response.GetRevision()) == "" ||
				len(response.GetRevision()) > sourceIssueMaxIdentifierBytes {
				return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider observation has no usable revision")}
			}
			capabilities = validateSourceIssueProviderCapabilities(response, binding.SourceID)
			if capabilities == nil {
				return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: errors.New("provider observation is invalid")}
			}
			capabilities.Generation = s.sourceIssueProviderGeneration(record)
			return nil
		})
	if err != nil {
		return nil, err
	}
	return capabilities, nil
}

// ApplySourceIssueProviderWriteback reserves and dispatches one provider
// mutation. beforeSend runs after the caller and owner grants are rechecked and
// before any network call.
func (s *Service) ApplySourceIssueProviderWriteback(
	ctx context.Context,
	binding SourceIssueProviderBinding,
	input SourceIssueProviderWriteback,
	beforeSend func() error,
) (string, error) {
	if beforeSend == nil {
		return "", &SourceIssueError{Kind: SourceIssueErrorUnavailable}
	}
	if input.ExpectedGeneration == "" {
		return "", &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider generation is required")}
	}
	if len(input.ExpectedRevision) == 0 || len(input.ExpectedRevision) > sourceIssueMaxIdentifierBytes {
		return "", &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider revision is required")}
	}
	var receiptID string
	err := s.withSourceIssueProvider(ctx, binding, nil, input.ExpectedGeneration, func(callCtx context.Context, remote *pluginsdk.RemotePlugin, record *store.Record, contextMsg *pluginsdk.SourceIssueProviderContext) error {
		if err := beforeSend(); err != nil {
			return err
		}
		response, err := remote.ApplySourceIssueProviderWriteback(callCtx, &pluginsdk.SourceIssueProviderWritebackRequest{
			RequestId: uuid.NewString(), Context: contextMsg, SourceId: binding.SourceID,
			OperationId: input.OperationID, Operation: input.Operation, ExpectedRevision: input.ExpectedRevision,
			Body: input.Body, TargetId: input.TargetID, DurationSeconds: input.DurationSeconds,
			StartedAt: input.StartedAt, Comment: input.Comment,
		})
		if err != nil {
			return sourceIssueProviderWriteError(err)
		}
		if response == nil || strings.TrimSpace(response.GetReceiptId()) == "" ||
			len(response.GetReceiptId()) > sourceIssueMaxIdentifierBytes {
			return &SourceIssueError{Kind: SourceIssueErrorUncertain, Cause: errors.New("provider returned an invalid or missing receipt")}
		}
		receiptID = response.GetReceiptId()
		return nil
	})
	if err != nil {
		return "", err
	}
	return receiptID, nil
}

// withSourceIssueProvider resolves the owning installation, checks the pinned
// generation, takes the active dispatch lease, and runs the callback with a
// bounded deadline. Reads check the owner grant here; writes check it inside
// the Host reservation callback.
func (s *Service) withSourceIssueProvider(
	ctx context.Context,
	binding SourceIssueProviderBinding,
	capabilities []string,
	expectedGeneration string,
	call func(context.Context, *pluginsdk.RemotePlugin, *store.Record, *pluginsdk.SourceIssueProviderContext) error,
) error {
	if err := validateSourceIssueProviderBinding(binding); err != nil {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: err}
	}
	if call == nil {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable}
	}
	record, err := s.sourceIssueProviderRecord(binding, expectedGeneration)
	if err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, sourceIssueProviderCallTimeout)
	defer cancel()
	leased, release, err := s.beginPluginDispatchContext(callCtx, record.ID, dispatchGeneration(record))
	if err != nil {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: err}
	}
	defer release()
	if err := s.validateLeasedSourceIssueProvider(leased, binding, expectedGeneration); err != nil {
		return err
	}
	if len(capabilities) > 0 {
		s.approvalEffectMu.Lock()
		grantErr := s.authorizeSourceIssueOwnerLocked(leased, binding.WorkspaceID, capabilities...)
		s.approvalEffectMu.Unlock()
		if grantErr != nil {
			return grantErr
		}
	}
	remote, ok := s.pluginRemote(leased.ID)
	if !ok || remote == nil {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	contextMsg := &pluginsdk.SourceIssueProviderContext{
		WorkspaceId: binding.WorkspaceID, TaskId: binding.TaskID, PluginId: leased.ID,
		InstallationId: leased.InstallationID, ProviderId: binding.Provider,
	}
	return call(callCtx, remote, leased, contextMsg)
}

func (s *Service) sourceIssueProviderRecord(binding SourceIssueProviderBinding, expectedGeneration string) (*store.Record, error) {
	record := s.installedRecordByInstallationID(binding.InstallationID)
	if record == nil || record.Status != StatusActive || !manifestDeclaresSourceIssueProvider(record.Manifest, binding.Provider) {
		return nil, &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	if activeOwner, found := s.registry.activeSourceIssueProviderOwner(binding.Provider, ""); !found || activeOwner != record.ID {
		return nil, &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	if expectedGeneration != "" && s.sourceIssueProviderGeneration(record) != expectedGeneration {
		return nil, &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider generation changed")}
	}
	return record, nil
}

func (s *Service) validateLeasedSourceIssueProvider(record *store.Record, binding SourceIssueProviderBinding, expectedGeneration string) error {
	if record == nil || record.InstallationID != binding.InstallationID ||
		!manifestDeclaresSourceIssueProvider(record.Manifest, binding.Provider) {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	if expectedGeneration != "" && s.sourceIssueProviderGeneration(record) != expectedGeneration {
		return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider generation changed")}
	}
	return nil
}

func pluginDispatchGenerationIdentity(record *store.Record) string {
	generation := dispatchGeneration(record)
	return fmt.Sprintf("%s:%s:%d", generation.version, generation.installPath, generation.installedAt.UnixNano())
}

// sourceIssueProviderGeneration pins observations to the record's dispatch
// generation and its current process token. A config restart, disable/enable,
// or crash restart replaces the token.
func (s *Service) sourceIssueProviderGeneration(record *store.Record) string {
	if record == nil {
		return ""
	}
	token := "no-process"
	s.processTokensMu.Lock()
	if current := s.processTokens[record.ID]; current != "" {
		token = current
	}
	s.processTokensMu.Unlock()
	if token == "no-process" {
		if remote, ok := s.pluginRemote(record.ID); ok && remote != nil {
			token = fmt.Sprintf("remote-%p", remote)
		}
	}
	return pluginDispatchGenerationIdentity(record) + ":" + token
}

// authorizeSourceIssueOwnerLocked checks the owner installation's active
// approval and manifest binding. Callers hold approvalEffectMu.
func (s *Service) authorizeSourceIssueOwnerLocked(record *store.Record, workspaceID string, capabilities ...string) error {
	if record == nil || record.Status != StatusActive || len(capabilities) == 0 {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	current, ok, err := s.approvalCurrent(record.InstallationID, workspaceID)
	if err != nil {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: err}
	}
	if !ok || current.State != ApprovalStateActive || current.TombstonedAt != nil {
		return &SourceIssueError{Kind: SourceIssueErrorDenied}
	}
	if current.ManifestDigest != ManifestCapabilityDigest(record.Manifest) {
		return &SourceIssueError{Kind: SourceIssueErrorDenied}
	}
	for _, granted := range current.CapabilityIDs {
		for _, capability := range capabilities {
			if granted == capability {
				return nil
			}
		}
	}
	return &SourceIssueError{Kind: SourceIssueErrorDenied}
}

func validateSourceIssueProviderBinding(binding SourceIssueProviderBinding) error {
	for _, value := range []string{binding.WorkspaceID, binding.TaskID, binding.Provider, binding.InstallationID, binding.SourceID} {
		if strings.TrimSpace(value) == "" || len(value) > 4096 || strings.ContainsRune(value, '\x00') {
			return errors.New("plugins: invalid source issue provider binding")
		}
	}
	return nil
}

func manifestDeclaresSourceIssueProvider(value manifest.Manifest, provider string) bool {
	for _, declared := range value.SourceIssueProviders {
		if strings.EqualFold(declared, provider) {
			return true
		}
	}
	return false
}

func validateSourceIssueProviderCapabilities(response *pluginsdk.SourceIssueProviderCapabilitiesResponse, expectedSourceID string) *SourceIssueProviderCapabilities {
	if response == nil || response.GetSourceId() != expectedSourceID {
		return nil
	}
	operations := normalizeSourceIssueOperations(response.GetOperations())
	if len(operations) == 0 {
		return nil
	}
	transitions := make([]pluginsdk.SourceIssueTransition, 0, len(response.GetTransitions()))
	seen := make(map[string]struct{}, len(response.GetTransitions()))
	for _, transition := range response.GetTransitions() {
		if transition == nil {
			continue
		}
		targetID := strings.TrimSpace(transition.GetTargetId())
		targetName := strings.TrimSpace(transition.GetTargetName())
		if targetID == "" || len(targetID) > sourceIssueMaxIdentifierBytes || len(targetName) > sourceIssueMaxIdentifierBytes {
			continue
		}
		if _, found := seen[targetID]; found {
			continue
		}
		seen[targetID] = struct{}{}
		transitions = append(transitions, pluginsdk.SourceIssueTransition{TargetID: targetID, TargetName: targetName})
		if len(transitions) >= sourceIssueMaxTransitions {
			break
		}
	}
	return &SourceIssueProviderCapabilities{
		SourceID: response.GetSourceId(), Identifier: boundProviderString(response.GetIdentifier()),
		URL: boundedProviderURL(response.GetUrl()), Title: boundProviderString(response.GetTitle()),
		StatusID: boundProviderString(response.GetStatusId()), StatusName: boundProviderString(response.GetStatusName()),
		Transitions: transitions, Operations: operations, Revision: boundProviderString(response.GetRevision()),
	}
}

func normalizeSourceIssueOperations(values []string) []string {
	allowed := map[string]struct{}{"comment": {}, "transition": {}, "worklog": {}}
	seen := make(map[string]struct{}, len(values))
	operations := make([]string, 0, len(values))
	for _, value := range values {
		normalized := strings.ToLower(strings.TrimSpace(value))
		if _, ok := allowed[normalized]; !ok {
			continue
		}
		if _, found := seen[normalized]; found {
			continue
		}
		seen[normalized] = struct{}{}
		operations = append(operations, normalized)
		if len(operations) >= sourceIssueMaxOperations {
			break
		}
	}
	sort.Strings(operations)
	return operations
}

func boundProviderString(value string) string {
	if len(value) > sourceIssueMaxIdentifierBytes {
		return ""
	}
	return value
}

func boundedProviderURL(value string) string {
	if len(value) > 4096 {
		return ""
	}
	return value
}

func sourceIssueProviderReadError(err error) error {
	code := status.Code(err)
	switch code {
	case codes.NotFound:
		return &SourceIssueError{Kind: SourceIssueErrorNotFound, Cause: err}
	case codes.PermissionDenied, codes.Unauthenticated:
		return &SourceIssueError{Kind: SourceIssueErrorDenied, Cause: err}
	case codes.ResourceExhausted:
		return &SourceIssueError{Kind: SourceIssueErrorRateLimited, Cause: err}
	case codes.InvalidArgument, codes.Unimplemented:
		return &SourceIssueError{Kind: SourceIssueErrorUnsupported, Cause: err}
	case codes.FailedPrecondition:
		return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: err}
	case codes.DeadlineExceeded, codes.Unavailable:
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: err}
	default:
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: fmt.Errorf("plugins: source issue provider read failed: %w", err)}
	}
}

func sourceIssueProviderWriteError(err error) error {
	code := status.Code(err)
	switch code {
	case codes.NotFound:
		return &SourceIssueError{Kind: SourceIssueErrorNotFound, Cause: err}
	case codes.PermissionDenied, codes.Unauthenticated:
		return &SourceIssueError{Kind: SourceIssueErrorDenied, Cause: err}
	case codes.ResourceExhausted:
		return &SourceIssueError{Kind: SourceIssueErrorRateLimited, Cause: err}
	case codes.InvalidArgument, codes.Unimplemented:
		return &SourceIssueError{Kind: SourceIssueErrorUnsupported, Cause: err}
	case codes.FailedPrecondition:
		return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: err}
	default:
		return &SourceIssueError{Kind: SourceIssueErrorUncertain, Cause: err}
	}
}
