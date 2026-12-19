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
	if s.handleUnsettledStartingConfigCapture(ctx, payload, session) {
		return nil, nil
	}
	if existing, ok := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata); ok {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return &existing, nil
	}
	config := originalConfigurationFromEvent(session, payload.Data)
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
) bool {
	if payload.TaskID != "" && session.TaskID != "" && payload.TaskID != session.TaskID {
		return true
	}
	if payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true
	}
	if session.State == models.TaskSessionStateFailed || session.State == models.TaskSessionStateCancelled {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true
	}
	if staleStartingConfigEvent(payload, session) {
		return true
	}
	if s.startingConfigStepChanged(ctx, session) {
		s.retireStartingConfigCapture(ctx, session.ID, false)
		return true
	}
	return false
}

// retireStartingConfigCaptureBeforeResume drops a pending first-launch marker
// for a session that already left CREATED. Starting an idle CREATED session is
// still its initial launch and must keep the marker for capture.
func (s *Service) retireStartingConfigCaptureBeforeResume(ctx context.Context, session *models.TaskSession) {
	if session == nil || session.State == "" || session.State == models.TaskSessionStateCreated {
		return
	}
	s.retireStartingConfigCapture(ctx, session.ID, false)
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
) bool {
	expectedStep := strings.TrimSpace(models.StringFromAny(
		session.Metadata[models.SessionMetaKeyStartingConfigCaptureStepID],
	))
	if expectedStep == "" || session.TaskID == "" {
		return false
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return false
	}
	return task.WorkflowStepID != "" && task.WorkflowStepID != expectedStep
}

func originalConfigurationFromEvent(
	session *models.TaskSession,
	data *agentruntime.AgentStreamEventData,
) models.SessionOriginalEffectiveConfiguration {
	model := originalCandidateModel(data.OriginalConfigCandidate)
	if model == "" {
		model = strings.TrimSpace(data.CurrentModelID)
	}
	options := configOptionValuesWithoutModel(data.OriginalConfigCandidate)
	if seed, ok := models.LoadInitialSessionRuntimeConfig(session.Metadata); ok {
		seedModel, seedOptions := normalizeStartingSessionConfig(seed.Model, seed.ConfigOptions)
		if seedModel != "" {
			model = seedModel
		}
		if len(seedOptions) > 0 {
			if options == nil {
				options = make(map[string]string, len(seedOptions))
			}
			for id, value := range seedOptions {
				options[id] = value
			}
		}
	}
	return models.SessionOriginalEffectiveConfiguration{
		Model:         strings.TrimSpace(model),
		ConfigOptions: options,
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

func normalizeStartingSessionConfig(
	model string,
	options map[string]string,
) (string, map[string]string) {
	model = strings.TrimSpace(model)
	if len(options) == 0 {
		return model, nil
	}
	cleaned := make(map[string]string, len(options))
	for rawID, rawValue := range options {
		id := strings.TrimSpace(rawID)
		value := strings.TrimSpace(rawValue)
		if id == "" || value == "" {
			continue
		}
		if id == sessionModelConfigKey {
			if model == "" {
				model = value
			}
			continue
		}
		if id == sessionModeConfigKey {
			continue
		}
		cleaned[id] = value
	}
	if len(cleaned) == 0 {
		return model, nil
	}
	return model, cleaned
}

func (s *Service) retireStartingConfigCapture(ctx context.Context, sessionID string, removeSeed bool) {
	if s.repo == nil || sessionID == "" {
		return
	}
	keys := []string{
		models.SessionMetaKeyStartingConfigCapturePending,
		models.SessionMetaKeyStartingConfigCaptureStepID,
	}
	if removeSeed {
		keys = append(keys, models.MetaKeyInitialSessionRuntimeConfig)
	}
	remover, ok := s.repo.(sessionMetadataKeyRemover)
	for _, key := range keys {
		if ok {
			if _, err := remover.RemoveSessionMetadataKey(ctx, sessionID, key); err != nil {
				s.logger.Warn("failed to retire starting session configuration metadata",
					zap.String("session_id", sessionID), zap.String("key", key), zap.Error(err))
			}
			continue
		}
		if err := s.repo.SetSessionMetadataKey(ctx, sessionID, key, nil); err != nil {
			s.logger.Warn("failed to retire starting session configuration metadata",
				zap.String("session_id", sessionID), zap.String("key", key), zap.Error(err))
		}
	}
}
