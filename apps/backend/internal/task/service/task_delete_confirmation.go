package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

var (
	ErrTaskDeleteConfirmationRequired = errors.New("task deletion confirmation is required")
	ErrTaskDeleteConfirmationExpired  = errors.New("task deletion confirmation expired")
	ErrTaskDeleteConfirmationStale    = errors.New("task deletion preview is stale")
	ErrTaskDeleteConfirmationReplay   = errors.New("task deletion confirmation was already used")
	ErrTaskDeleteConfirmationMismatch = errors.New("task deletion confirmation does not match this request")
	ErrTaskDeleteConfirmationIdentity = errors.New("task deletion confirmation requires an authenticated user")
)

const taskDeleteConfirmationTTL = 5 * time.Minute

func taskDeletePreviewUserID(ctx context.Context) (string, bool) {
	identity, ok := authn.IdentityFromContext(ctx)
	return identity.UserID, ok && identity.UserID != ""
}

type taskDeletePreview struct {
	allowUnverifiedWorkspaceChanges bool
	workspaceCleanup                models.WorkspaceCleanupMode
	ownerUserID                     string
	credentialID                    string
	rootIDs                         map[string]struct{}
	rootDigests                     map[string]string
	cascade                         bool
	discardWorktreeChanges          bool
	expiresAt                       time.Time
	consumedRoots                   map[string]struct{}
}

type taskDeletePreviewRow struct {
	ID             string `json:"id"`
	WorkspaceID    string `json:"workspace_id"`
	ParentID       string `json:"parent_id"`
	UpdatedAt      string `json:"updated_at"`
	ArchivedAt     string `json:"archived_at"`
	Origin         string `json:"origin"`
	ExternalID     string `json:"external_id"`
	PluginSource   string `json:"plugin_source"`
	WorkflowID     string `json:"workflow_id"`
	WorkflowStepID string `json:"workflow_step_id"`
}

// WithTaskDeleteConfirmation consumes a native preview for one root, then
// runs the existing delete lifecycle once. The ticket is bound to its Human,
// options, selected roots, current affected-task set, and row versions.
func (s *Service) WithTaskDeleteConfirmation(
	ctx context.Context,
	confirmationID, rootID string,
	cascade, discardWorktreeChanges bool,
	deleteFn func() error,
	workspaceCleanup ...models.WorkspaceCleanupMode,
) error {
	return s.WithTaskDeleteConfirmationOptions(ctx, confirmationID, rootID, cascade,
		DeleteTaskOptions{WorkspaceCleanup: deletePreviewMode(workspaceCleanup), DiscardWorktreeChanges: discardWorktreeChanges}, deleteFn)
}

func (s *Service) WithTaskDeleteConfirmationOptions(ctx context.Context, confirmationID, rootID string, cascade bool, options DeleteTaskOptions, deleteFn func() error) error {
	return s.withTaskDeleteConfirmationOptions(ctx, confirmationID, rootID, cascade, options, "", nil, deleteFn)
}

func (s *Service) withTaskDeleteConfirmationOptions(
	ctx context.Context,
	confirmationID, rootID string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
	deleteFn func() error,
) error {
	if err := options.validate(); err != nil {
		return err
	}
	if err := s.authorizeTaskScope(ctx, rootID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	if task, err := s.tasks.GetTask(ctx, rootID); err != nil {
		return err
	} else if task == nil {
		return repoerrors.ErrTaskNotFound
	}
	if confirmationID == "" || rootID == "" || deleteFn == nil {
		return ErrTaskDeleteConfirmationRequired
	}
	userID, ok := taskDeletePreviewUserID(ctx)
	if !ok {
		return ErrTaskDeleteConfirmationIdentity
	}
	s.taskDeletePreviewMu.Lock()
	s.pruneTaskDeletePreviewsLocked(time.Now().UTC())
	preview, ok := s.taskDeletePreviews[confirmationID]
	if !ok {
		s.taskDeletePreviewMu.Unlock()
		return ErrTaskDeleteConfirmationExpired
	}
	if !preview.matches(userID, credentialID, cascade, options) {
		s.taskDeletePreviewMu.Unlock()
		return ErrTaskDeleteConfirmationMismatch
	}
	if _, selected := preview.rootIDs[rootID]; !selected {
		s.taskDeletePreviewMu.Unlock()
		return ErrTaskDeleteConfirmationMismatch
	}
	if _, consumed := preview.consumedRoots[rootID]; consumed {
		s.taskDeletePreviewMu.Unlock()
		return ErrTaskDeleteConfirmationReplay
	}
	digest, err := s.taskDeletePreviewDigest(ctx, rootID, cascade, authorizeTarget)
	if err != nil {
		s.taskDeletePreviewMu.Unlock()
		return fmt.Errorf("validate task deletion preview: %w", err)
	}
	if digest != preview.rootDigests[rootID] {
		delete(s.taskDeletePreviews, confirmationID)
		s.taskDeletePreviewMu.Unlock()
		return ErrTaskDeleteConfirmationStale
	}
	preview.consumedRoots[rootID] = struct{}{}
	s.taskDeletePreviewMu.Unlock()
	return deleteFn()
}

func (s *Service) issueTaskDeletePreview(ctx context.Context, roots []string, cascade, discardWorktreeChanges bool, workspaceCleanup ...models.WorkspaceCleanupMode) (string, error) {
	return s.issueTaskDeletePreviewWithOptions(ctx, roots, cascade, DeleteTaskOptions{WorkspaceCleanup: deletePreviewMode(workspaceCleanup), DiscardWorktreeChanges: discardWorktreeChanges})
}

func (s *Service) issueTaskDeletePreviewWithOptions(ctx context.Context, roots []string, cascade bool, options DeleteTaskOptions) (string, error) {
	return s.issueTaskDeletePreviewWithCredential(ctx, roots, cascade, options, "", nil)
}

func (s *Service) issueTaskDeletePreviewWithCredential(
	ctx context.Context,
	roots []string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
) (string, error) {
	userID, ok := taskDeletePreviewUserID(ctx)
	if !ok {
		return "", ErrTaskDeleteConfirmationIdentity
	}
	rootIDs := make(map[string]struct{}, len(roots))
	rootDigests := make(map[string]string, len(roots))
	for _, rootID := range roots {
		digest, err := s.taskDeletePreviewDigest(ctx, rootID, cascade, authorizeTarget)
		if err != nil {
			return "", fmt.Errorf("create task deletion preview: %w", err)
		}
		rootIDs[rootID] = struct{}{}
		rootDigests[rootID] = digest
	}
	confirmationID := uuid.NewString()
	preview := taskDeletePreview{
		workspaceCleanup:                options.WorkspaceCleanup.Normalized(),
		allowUnverifiedWorkspaceChanges: options.AllowUnverifiedWorkspaceChanges,
		ownerUserID:                     userID, credentialID: credentialID,
		rootIDs: rootIDs, rootDigests: rootDigests,
		cascade: cascade, discardWorktreeChanges: options.DiscardWorktreeChanges,
		expiresAt: time.Now().UTC().Add(taskDeleteConfirmationTTL), consumedRoots: make(map[string]struct{}),
	}
	s.taskDeletePreviewMu.Lock()
	s.pruneTaskDeletePreviewsLocked(time.Now().UTC())
	if s.taskDeletePreviews == nil {
		s.taskDeletePreviews = make(map[string]taskDeletePreview)
	}
	s.taskDeletePreviews[confirmationID] = preview
	s.taskDeletePreviewMu.Unlock()
	return confirmationID, nil
}

func (s *Service) taskDeletePreviewDigest(
	ctx context.Context,
	rootID string,
	cascade bool,
	authorizeTarget TaskDeleteTargetAuthorizer,
) (string, error) {
	ids, err := s.taskDeletePreviewTargetIDs(ctx, []string{rootID}, cascade)
	if err != nil {
		return "", err
	}
	sort.Strings(ids)
	rows := make([]taskDeletePreviewRow, 0, len(ids))
	for _, id := range ids {
		task, err := s.tasks.GetTask(ctx, id)
		if err != nil {
			return "", err
		}
		if task == nil || task.ID != id {
			return "", ErrTaskDeleteConfirmationStale
		}
		if authorizeTarget != nil {
			if err := authorizeTarget(ctx, task.ID); err != nil {
				return "", err
			}
		}
		archivedAt := ""
		if task.ArchivedAt != nil {
			archivedAt = task.ArchivedAt.UTC().Format(time.RFC3339Nano)
		}
		pluginSource, _ := task.Metadata["source"].(string)
		rows = append(rows, taskDeletePreviewRow{
			ID: task.ID, WorkspaceID: task.WorkspaceID, ParentID: task.ParentID,
			UpdatedAt: task.UpdatedAt.UTC().Format(time.RFC3339Nano), ArchivedAt: archivedAt,
			Origin: task.Origin, ExternalID: task.ExternalID, PluginSource: pluginSource,
			WorkflowID: task.WorkflowID, WorkflowStepID: task.WorkflowStepID,
		})
	}
	encoded, err := json.Marshal(struct {
		RootID  string                 `json:"root_id"`
		Cascade bool                   `json:"cascade"`
		Rows    []taskDeletePreviewRow `json:"rows"`
	}{RootID: rootID, Cascade: cascade, Rows: rows})
	if err != nil {
		return "", fmt.Errorf("encode task deletion preview: %w", err)
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Service) taskDeletePreviewTargetIDs(ctx context.Context, roots []string, cascade bool) ([]string, error) {
	ids, err := s.resolveTaskDeletePreflightTargets(ctx, roots, cascade)
	if err != nil {
		return nil, err
	}
	if !cascade {
		for _, rootID := range roots {
			children, childErr := s.tasks.ListChildrenIncludingArchived(ctx, rootID)
			if childErr != nil {
				return nil, fmt.Errorf("list affected direct children: %w", childErr)
			}
			for _, child := range children {
				if child != nil && child.ID != "" {
					ids = append(ids, child.ID)
				}
			}
		}
	}
	return normalizeTaskDeletePreflightIDs(ids), nil
}

func (s *Service) pruneTaskDeletePreviewsLocked(now time.Time) {
	for id, preview := range s.taskDeletePreviews {
		if !now.Before(preview.expiresAt) {
			delete(s.taskDeletePreviews, id)
		}
	}
}

func deletePreviewMode(modes []models.WorkspaceCleanupMode) models.WorkspaceCleanupMode {
	if len(modes) == 0 {
		return models.WorkspaceCleanupDelete
	}
	return modes[0].Normalized()
}

func (p *taskDeletePreview) matches(userID, credentialID string, cascade bool, options DeleteTaskOptions) bool {
	return p.allowUnverifiedWorkspaceChanges == options.AllowUnverifiedWorkspaceChanges && p.workspaceCleanup.Normalized() == options.WorkspaceCleanup.Normalized() && p.ownerUserID == userID && p.credentialID == credentialID && p.cascade == cascade && p.discardWorktreeChanges == options.DiscardWorktreeChanges
}
