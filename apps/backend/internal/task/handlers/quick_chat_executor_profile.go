package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	quickChatCreationRejectedCode          = "quick_chat_creation_rejected"
	quickChatExecutorUnavailableCode       = "quick_chat_executor_unavailable"
	quickChatExecutorProfileMissingCode    = "quick_chat_executor_profile_missing"
	quickChatExecutorProfileAmbiguousCode  = "quick_chat_executor_profile_ambiguous"
	quickChatExecutorProfileLookupFailCode = "quick_chat_executor_profile_lookup_failed"
)

// quickChatExecutorSelectionError reports a new Quick Chat executor selection
// that is unavailable or cannot supply exactly one usable profile.
type quickChatExecutorSelectionError struct {
	code string
}

func (e *quickChatExecutorSelectionError) Error() string {
	switch e.code {
	case quickChatExecutorUnavailableCode:
		return "quick chat executor is unavailable"
	case quickChatExecutorProfileAmbiguousCode:
		return "quick chat requires one executor profile for this executor"
	default:
		return "quick chat requires an executor profile for this executor"
	}
}

func isPluginExecutorID(executorID string) bool {
	return strings.HasPrefix(executorID, models.ExecutorProviderIDPrefix)
}

func quickChatExecutorResolutionError(err error) error {
	if errors.Is(err, models.ErrExecutorNotFound) {
		return &quickChatExecutorSelectionError{code: quickChatExecutorUnavailableCode}
	}
	return err
}

// resolveNewQuickChatExecutor retains host worktree isolation unless the
// requested or default executor is Kubernetes. Existing chats keep their binding.
func (h *TaskHandlers) resolveNewQuickChatExecutor(ctx context.Context, params *quickChatParams, body *httpStartQuickChatRequest) error {
	if body.ExecutorProfileID != "" {
		return h.bindQuickChatProfile(ctx, params, body.ExecutorID, body.ExecutorProfileID)
	}
	if len(params.repos) > 0 {
		kubernetes := false
		switch params.executorID {
		case "", models.ExecutorIDLocal, models.ExecutorIDWorktree,
			string(models.ExecutorTypeLocal), string(models.ExecutorTypeLocalPC),
			string(models.ExecutorTypeWorktree), string(models.ExecutorTypeMockRemote):
		default:
			if isPluginExecutorID(params.executorID) {
				break
			}
			executor, err := h.service.GetExecutor(ctx, params.executorID)
			if err != nil {
				return quickChatExecutorResolutionError(err)
			}
			kubernetes = executor.Type == models.ExecutorTypeKubernetes
		}
		if !kubernetes {
			params.executorID = models.ExecutorIDWorktree
			params.metadata[models.MetaKeyExecutorID] = params.executorID
		}
	}
	return h.applyQuickChatExecutorProfile(ctx, params)
}

// applyQuickChatExecutorProfile resolves the sole usable profile while leaving
// recorded selections intact. Repository Worktree isolation needs no profile.
func (h *TaskHandlers) applyQuickChatExecutorProfile(ctx context.Context, params *quickChatParams) error {
	if params == nil || params.executorProfileID != "" || params.executorID == "" || (len(params.repos) > 0 && params.executorID == models.ExecutorIDWorktree) {
		return nil
	}
	profileID, err := h.resolveQuickChatExecutorProfile(ctx, params.executorID)
	if err != nil {
		if len(params.repos) == 0 && !isPluginExecutorID(params.executorID) && isMissingQuickChatExecutorProfile(err) {
			return nil
		}
		return err
	}
	params.executorProfileID = profileID
	if params.metadata == nil {
		params.metadata = make(map[string]interface{})
	}
	params.metadata[models.MetaKeyExecutorProfileID] = profileID
	return nil
}

func (h *TaskHandlers) resolveQuickChatExecutorProfile(
	ctx context.Context,
	executorID string,
) (string, error) {
	profiles, err := h.service.ListExecutorProfiles(ctx, executorID)
	if err != nil {
		return "", err
	}
	switch len(profiles) {
	case 0:
		return "", &quickChatExecutorSelectionError{code: quickChatExecutorProfileMissingCode}
	case 1:
		if profiles[0] == nil || profiles[0].ID == "" {
			return "", errors.New("executor profile has no identity")
		}
		return profiles[0].ID, nil
	default:
		return "", &quickChatExecutorSelectionError{code: quickChatExecutorProfileAmbiguousCode}
	}
}

func isMissingQuickChatExecutorProfile(err error) bool {
	var selectionErr *quickChatExecutorSelectionError
	return errors.As(err, &selectionErr) && selectionErr.code == quickChatExecutorProfileMissingCode
}

func (h *TaskHandlers) respondQuickChatExecutorSelectionError(c *gin.Context, err error) {
	var selectionErr *quickChatExecutorSelectionError
	if errors.As(err, &selectionErr) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":      selectionErr.Error(),
			"error_code": quickChatCreationRejectedCode,
			"code":       selectionErr.code,
		})
		return
	}
	h.logger.Error("failed to resolve quick chat executor profile", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{
		"error": "failed to resolve quick chat executor profile",
		"code":  quickChatExecutorProfileLookupFailCode,
	})
}

// prepareExistingQuickChatProfile keeps an incomplete creation's identity when
// an older task has no saved profile. The sole usable profile of any executor
// is resolved and persisted so a later retry keeps the same binding.
// Unbound legacy repository tasks retain their historical Worktree fallback.
func (h *TaskHandlers) prepareExistingQuickChatProfile(
	ctx context.Context,
	task *models.Task,
	params *quickChatParams,
) error {
	if len(params.repos) > 0 && models.StringFromAny(task.Metadata[models.MetaKeyExecutorID]) == "" && params.executorProfileID == "" {
		return h.persistQuickChatWorktreeBinding(ctx, task)
	}
	if params.executorProfileID != "" {
		return nil
	}
	if err := h.applyQuickChatExecutorProfile(ctx, params); err != nil {
		return err
	}
	if params.executorProfileID == "" {
		return nil
	}
	if task == nil || task.ID == "" {
		return nil
	}
	if _, err := h.service.UpdateTaskMetadata(ctx, task.ID, map[string]interface{}{
		models.MetaKeyExecutorProfileID: params.executorProfileID,
	}); err != nil {
		return fmt.Errorf("persist quick chat executor profile: %w", err)
	}
	return nil
}

func (h *TaskHandlers) persistQuickChatWorktreeBinding(ctx context.Context, task *models.Task) error {
	if task == nil || task.ID == "" {
		return nil
	}
	if models.StringFromAny(task.Metadata[models.MetaKeyExecutorID]) == models.ExecutorIDWorktree &&
		models.StringFromAny(task.Metadata[models.MetaKeyExecutorProfileID]) == "" {
		return nil
	}
	if _, err := h.service.UpdateTaskMetadata(ctx, task.ID, map[string]interface{}{
		models.MetaKeyExecutorID:        models.ExecutorIDWorktree,
		models.MetaKeyExecutorProfileID: "",
	}); err != nil {
		return fmt.Errorf("persist quick chat worktree binding: %w", err)
	}
	return nil
}

// Explicit profile IDs must belong to the requested cluster and be visible to the caller.
func (h *TaskHandlers) bindQuickChatProfile(ctx context.Context, params *quickChatParams, executorID, profileID string) error {
	unavailable := &quickChatExecutorSelectionError{code: quickChatExecutorUnavailableCode}
	if executorID == "" || len(params.repos) == 0 {
		return unavailable
	}
	executor, err := h.service.GetExecutor(ctx, executorID)
	if err != nil {
		return quickChatExecutorResolutionError(err)
	}
	if executor.Type != models.ExecutorTypeKubernetes {
		return unavailable
	}
	profiles, err := h.service.ListExecutorProfiles(ctx, executorID)
	if err != nil {
		return quickChatExecutorResolutionError(err)
	}
	for _, profile := range profiles {
		if profile != nil && profile.ID == profileID && profile.ExecutorID == executorID {
			params.executorProfileID = profileID
			params.metadata[models.MetaKeyExecutorProfileID] = profileID
			return nil
		}
	}
	return unavailable
}
