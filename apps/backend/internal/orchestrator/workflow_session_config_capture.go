package orchestrator

import (
	"context"
	"strings"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type sessionMetadataKeyRemover interface {
	RemoveSessionMetadataKey(context.Context, string, string) (bool, error)
}

// captureStartingSessionConfiguration records the immutable starting
// configuration for a new ACP conversation. It consumes the pending marker
// only for a trustworthy first settled event; stale or superseded deliveries
// leave the marker state to the active launch or resume lifecycle.
func (s *Service) captureStartingSessionConfiguration(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
) (*models.SessionOriginalEffectiveConfiguration, error) {
	session, err := s.loadStartingConfigCaptureSession(ctx, payload)
	if err != nil || session == nil {
		return nil, err
	}
	if !models.SessionStartingConfigCapturePending(session.Metadata) {
		if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata); ok {
			return &existing, nil
		}
		return nil, nil
	}
	unsettled, err := s.handleUnsettledStartingConfigCapture(ctx, payload, session)
	if err != nil {
		return nil, err
	}
	if unsettled {
		return nil, nil
	}
	if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata); ok {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return &existing, nil
	}
	config := originalConfigurationFromEvent(payload.Data)
	if config.Model == "" && len(config.ConfigOptions) == 0 {
		return nil, nil
	}
	snapshot, err := s.persistOriginalSessionConfiguration(ctx, session.ID, session, config)
	if err != nil {
		return nil, err
	}
	s.retireStartingConfigCapture(ctx, session.ID, true)
	return snapshot, nil
}

func (s *Service) loadStartingConfigCaptureSession(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
) (*models.TaskSession, error) {
	if payload == nil || payload.Data == nil || s.repo == nil || payload.SessionID == "" ||
		!originalConfigSettled(payload.Data.Data) {
		return nil, nil
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil {
		return nil, err
	}
	return session, nil
}

// handleUnsettledStartingConfigCapture retires or ignores a pending first
// launch whose event cannot become that launch's trusted snapshot.
func (s *Service) handleUnsettledStartingConfigCapture(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
	session *models.TaskSession,
) (bool, error) {
	if payload.TaskID != "" && session.TaskID != "" && payload.TaskID != session.TaskID {
		return true, nil
	}
	if payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true, nil
	}
	if session.State == models.TaskSessionStateFailed || session.State == models.TaskSessionStateCancelled {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true, nil
	}
	if staleStartingConfigEvent(payload, session) {
		return true, nil
	}
	stepChanged, err := s.startingConfigStepChanged(ctx, session)
	if err != nil {
		return false, err
	}
	if stepChanged {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true, nil
	}
	return false, nil
}

// retireStartingConfigCaptureBeforeResume drops a pending first-launch marker
// for a session that already left CREATED. Starting an idle CREATED session is
// still its initial launch and must keep the marker for capture.
func (s *Service) retireStartingConfigCaptureBeforeResume(ctx context.Context, session *models.TaskSession) bool {
	if session == nil || session.State == "" || session.State == models.TaskSessionStateCreated {
		return false
	}
	if !models.SessionStartingConfigCapturePending(session.Metadata) &&
		strings.TrimSpace(models.StringFromAny(session.Metadata[models.SessionMetaKeyStartingConfigCaptureStepID])) == "" {
		return false
	}
	s.retireStartingConfigCapture(ctx, session.ID, false)
	return true
}

func staleStartingConfigEvent(
	payload *agentruntime.AgentStreamEventPayload,
	session *models.TaskSession,
) bool {
	if payload.ExecutionProfileID != "" && session.ExecutionProfileID != "" &&
		payload.ExecutionProfileID != session.ExecutionProfileID {
		return true
	}
	return payload.ExecutionID != "" && session.AgentExecutionID != "" &&
		payload.ExecutionID != session.AgentExecutionID
}

func (s *Service) startingConfigStepChanged(
	ctx context.Context,
	session *models.TaskSession,
) (bool, error) {
	expectedStep := strings.TrimSpace(models.StringFromAny(
		session.Metadata[models.SessionMetaKeyStartingConfigCaptureStepID],
	))
	if expectedStep == "" || session.TaskID == "" {
		return false, nil
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	return task.WorkflowStepID != "" && task.WorkflowStepID != expectedStep, nil
}

func originalConfigurationFromEvent(
	data *agentruntime.AgentStreamEventData,
) models.SessionOriginalEffectiveConfiguration {
	model := originalCandidateModel(data.OriginalConfigCandidate)
	if model == "" {
		model = strings.TrimSpace(data.CurrentModelID)
	}
	return models.SessionOriginalEffectiveConfiguration{
		Model:         strings.TrimSpace(model),
		ConfigOptions: configOptionValuesWithoutModel(data.OriginalConfigCandidate),
	}
}

func originalCandidateModel(options []streams.ConfigOption) string {
	for _, option := range options {
		if option.ID != sessionModelConfigKey && option.Category != sessionModelConfigKey {
			continue
		}
		if value := strings.TrimSpace(option.CurrentValue); value != "" {
			return value
		}
	}
	return ""
}

func (s *Service) retireStartingConfigCapture(ctx context.Context, sessionID string, removeSeed bool) bool {
	if s.repo == nil || sessionID == "" {
		return false
	}
	keys := []string{
		models.SessionMetaKeyStartingConfigCapturePending,
		models.SessionMetaKeyStartingConfigCaptureStepID,
	}
	if removeSeed {
		keys = append(keys, models.SessionMetaKeyStartingConfigSeed)
	}
	remover, ok := s.repo.(sessionMetadataKeyRemover)
	removed := false
	for _, key := range keys {
		if ok {
			changed, err := remover.RemoveSessionMetadataKey(ctx, sessionID, key)
			if err != nil {
				s.logger.Warn("failed to retire starting session configuration metadata",
					zap.String("session_id", sessionID), zap.String("key", key), zap.Error(err))
			} else if changed {
				removed = true
			}
			continue
		}
		if err := s.repo.SetSessionMetadataKey(ctx, sessionID, key, nil); err != nil {
			s.logger.Warn("failed to retire starting session configuration metadata",
				zap.String("session_id", sessionID), zap.String("key", key), zap.Error(err))
		} else {
			removed = true
		}
	}
	return removed
}
