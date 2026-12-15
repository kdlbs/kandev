package orchestrator

import (
	"context"
	"maps"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const setAsOriginalOtherSessionWarning = "The model was not made the task's original because this move went to a " +
	"different session than the one the task started with."

// applyMoveSetAsOriginal makes a move's applied model and options part of the
// task's recorded original configuration when the move asked for it. Only the
// task's original session has a configuration that restore_original reads.
// Before the startup capture records the original, the values wait in session
// metadata and the capture merges them.
func (s *Service) applyMoveSetAsOriginal(
	ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep,
	applied sessionConfigurationTarget,
) {
	override := step.EntryOverride()
	if override == nil || !override.SetAsOriginal || (applied.model == "" && len(applied.configOptions) == 0) {
		return
	}
	original, err := s.originalTaskSession(ctx, taskID)
	if err != nil || original == nil || original.ID != session.ID {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID, setAsOriginalOtherSessionWarning)
		return
	}
	values := models.SessionOriginalEffectiveConfiguration{Model: applied.model, ConfigOptions: applied.configOptions}
	current := s.latestSession(ctx, session)
	if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(current.Metadata); ok {
		s.writeOriginalSessionConfiguration(ctx, session.ID, mergeOriginalConfiguration(existing, values))
		return
	}
	if err := s.repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOriginalConfigMoveOverride, values); err != nil {
		s.logger.Warn("failed to hold set_as_original values for the startup capture",
			zap.String("session_id", session.ID), zap.Error(err))
	}
}

// mergePendingOriginalOverride folds held set_as_original values into a
// freshly captured original configuration and clears the hold.
func (s *Service) mergePendingOriginalOverride(
	ctx context.Context, sessionID string, captured models.SessionOriginalEffectiveConfiguration,
) models.SessionOriginalEffectiveConfiguration {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return captured
	}
	pending, ok := loadPendingOriginalOverride(session.Metadata)
	if !ok {
		return captured
	}
	merged := mergeOriginalConfiguration(captured, pending)
	s.writeOriginalSessionConfiguration(ctx, sessionID, merged)
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyOriginalConfigMoveOverride, nil); err != nil {
		s.logger.Warn("failed to clear held set_as_original values",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	return merged
}

func loadPendingOriginalOverride(metadata map[string]interface{}) (models.SessionOriginalEffectiveConfiguration, bool) {
	raw, ok := metadata[models.SessionMetaKeyOriginalConfigMoveOverride]
	if !ok || raw == nil {
		return models.SessionOriginalEffectiveConfiguration{}, false
	}
	return models.LoadOriginalSessionEffectiveConfiguration(map[string]interface{}{
		models.SessionMetaKeyOriginalEffectiveConfig: raw,
	})
}

func (s *Service) writeOriginalSessionConfiguration(
	ctx context.Context, sessionID string, config models.SessionOriginalEffectiveConfiguration,
) {
	if err := s.repo.SetSessionMetadataKey(context.WithoutCancel(ctx), sessionID,
		models.SessionMetaKeyOriginalEffectiveConfig, config); err != nil {
		s.logger.Warn("failed to update the original session configuration",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

// mergeOriginalConfiguration replaces the model and the named options and
// keeps every other recorded option.
func mergeOriginalConfiguration(
	base, values models.SessionOriginalEffectiveConfiguration,
) models.SessionOriginalEffectiveConfiguration {
	merged := models.SessionOriginalEffectiveConfiguration{Model: base.Model, ConfigOptions: maps.Clone(base.ConfigOptions)}
	if values.Model != "" {
		merged.Model = values.Model
	}
	if len(values.ConfigOptions) > 0 && merged.ConfigOptions == nil {
		merged.ConfigOptions = make(map[string]string, len(values.ConfigOptions))
	}
	maps.Copy(merged.ConfigOptions, values.ConfigOptions)
	return merged
}
