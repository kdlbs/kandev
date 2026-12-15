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
	quickChatExecutorProfileMissingCode    = "quick_chat_executor_profile_missing"
	quickChatExecutorProfileAmbiguousCode  = "quick_chat_executor_profile_ambiguous"
	quickChatExecutorProfileLookupFailCode = "quick_chat_executor_profile_lookup_failed"
)

// quickChatExecutorProfileSelectionError reports an executor that cannot
// supply exactly one usable profile for a new Quick Chat.
type quickChatExecutorProfileSelectionError struct {
	code string
}

func (e *quickChatExecutorProfileSelectionError) Error() string {
	if e.code == quickChatExecutorProfileAmbiguousCode {
		return "quick chat requires one executor profile for this executor"
	}
	return "quick chat requires an executor profile for this executor"
}

func isPluginExecutorID(executorID string) bool {
	return strings.HasPrefix(executorID, models.ExecutorProviderIDPrefix)
}

// applyQuickChatExecutorProfile resolves and records the sole usable profile
// for any executor. Repository context selects the Worktree executor, which
// has no profile to resolve, and an empty effective executor has none either.
// A built-in executor without a usable profile keeps the host preparation
// path; recorded selections are left untouched.
func (h *TaskHandlers) applyQuickChatExecutorProfile(ctx context.Context, params *quickChatParams) error {
	if params == nil || params.executorProfileID != "" || params.executorID == "" || len(params.repos) > 0 {
		return nil
	}
	profileID, err := h.resolveQuickChatExecutorProfile(ctx, params.executorID)
	if err != nil {
		if !isPluginExecutorID(params.executorID) && isMissingQuickChatExecutorProfile(err) {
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
		return "", &quickChatExecutorProfileSelectionError{code: quickChatExecutorProfileMissingCode}
	case 1:
		if profiles[0] == nil || profiles[0].ID == "" {
			return "", errors.New("executor profile has no identity")
		}
		return profiles[0].ID, nil
	default:
		return "", &quickChatExecutorProfileSelectionError{code: quickChatExecutorProfileAmbiguousCode}
	}
}

func isMissingQuickChatExecutorProfile(err error) bool {
	var selectionErr *quickChatExecutorProfileSelectionError
	return errors.As(err, &selectionErr) && selectionErr.code == quickChatExecutorProfileMissingCode
}

func (h *TaskHandlers) respondQuickChatExecutorProfileError(c *gin.Context, err error) {
	var selectionErr *quickChatExecutorProfileSelectionError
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
// Repository context makes the Worktree executor authoritative, so a stored
// executor profile is cleared before preparation reloads task metadata.
func (h *TaskHandlers) prepareExistingQuickChatProfile(
	ctx context.Context,
	task *models.Task,
	params *quickChatParams,
) error {
	if len(params.repos) > 0 {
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
