package environmentsetup

import (
	"context"
	"errors"
	"fmt"
	"sync"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type prepResult struct {
	SessionID string
	Steps     []agentruntime.PrepareStep
}

// preparationWatch collects the preparation events of one check task.
type preparationWatch struct {
	taskID  string
	results chan *agentruntime.PrepareCompletedEventPayload
	dirty   chan struct{}
	subs    []bus.Subscription

	mu    sync.Mutex
	steps []agentruntime.PrepareStep
}

func (s *Service) watchPreparation(taskID string) (*preparationWatch, error) {
	if s.eventBus == nil {
		return nil, errors.New("preparation event bus is unavailable")
	}
	watch := &preparationWatch{
		taskID:  taskID,
		results: make(chan *agentruntime.PrepareCompletedEventPayload, 4),
		dirty:   make(chan struct{}, 1),
	}
	completed, err := s.eventBus.Subscribe(events.ExecutorPrepareCompleted, watch.onCompleted)
	if err != nil {
		return nil, fmt.Errorf("subscribe to preparation events: %w", err)
	}
	watch.subs = append(watch.subs, completed)
	progress, err := s.eventBus.Subscribe(events.ExecutorPrepareProgress, watch.onProgress)
	if err != nil {
		watch.close()
		return nil, fmt.Errorf("subscribe to preparation progress: %w", err)
	}
	watch.subs = append(watch.subs, progress)
	return watch, nil
}

func (w *preparationWatch) close() {
	for _, sub := range w.subs {
		_ = sub.Unsubscribe()
	}
}

func (w *preparationWatch) onCompleted(_ context.Context, event *bus.Event) error {
	payload, ok := event.Data.(*agentruntime.PrepareCompletedEventPayload)
	if !ok || payload == nil || payload.TaskID != w.taskID {
		return nil
	}
	select {
	case w.results <- payload:
	default:
	}
	return nil
}

func (w *preparationWatch) onProgress(_ context.Context, event *bus.Event) error {
	payload, ok := event.Data.(*agentruntime.PrepareProgressEventPayload)
	if !ok || payload == nil || payload.TaskID != w.taskID {
		return nil
	}
	w.mu.Lock()
	for len(w.steps) <= payload.StepIndex {
		w.steps = append(w.steps, agentruntime.PrepareStep{})
	}
	w.steps[payload.StepIndex] = prepareStepFromProgress(payload)
	w.mu.Unlock()
	select {
	case w.dirty <- struct{}{}:
	default:
	}
	return nil
}

func (w *preparationWatch) snapshot() []agentruntime.PrepareStep {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]agentruntime.PrepareStep(nil), w.steps...)
}

// prepareCheckEnvironment launches the check task's workspace without an agent
// and waits for its preparation to finish.
func (s *Service) prepareCheckEnvironment(
	ctx context.Context,
	checkID, taskID string,
	profile *taskmodels.ExecutorProfile,
) (*prepResult, error) {
	watch, err := s.watchPreparation(taskID)
	if err != nil {
		return nil, err
	}
	defer watch.close()

	response, err := s.launcher.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID:            taskID,
		Intent:            orchestrator.IntentPrepare,
		LaunchWorkspace:   true,
		NoAgentLaunch:     true,
		ExecutorID:        profile.ExecutorID,
		ExecutorProfileID: profile.ID,
	})
	if err != nil {
		return nil, err
	}
	if response == nil || response.SessionID == "" {
		return nil, errors.New("check environment launch returned no session")
	}
	return s.awaitPreparation(ctx, checkID, response.SessionID, watch)
}

func (s *Service) awaitPreparation(ctx context.Context, checkID, sessionID string, watch *preparationWatch) (*prepResult, error) {
	waitCtx, cancel := context.WithTimeout(ctx, s.preparationTimeout)
	defer cancel()
	for {
		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("environment preparation timed out; increase tasks.preparationTimeout")
		case <-watch.dirty:
			s.storePreparationProgress(ctx, checkID, watch.snapshot())
		case payload := <-watch.results:
			if payload.SessionID != sessionID {
				continue
			}
			return preparationOutcome(payload)
		}
	}
}

func (s *Service) storePreparationProgress(ctx context.Context, checkID string, steps []agentruntime.PrepareStep) {
	if len(steps) == 0 {
		return
	}
	current, ok := s.checkStillRunning(context.WithoutCancel(ctx), checkID)
	if !ok || current == nil {
		return
	}
	current.Steps = translatePreparationSteps(steps)
	s.updateCheck(context.WithoutCancel(ctx), current, true)
}

func preparationOutcome(payload *agentruntime.PrepareCompletedEventPayload) (*prepResult, error) {
	result := &prepResult{SessionID: payload.SessionID, Steps: payload.Steps}
	if payload.Success {
		return result, nil
	}
	if payload.ErrorMessage == "" {
		return result, errors.New("environment preparation failed")
	}
	return result, errors.New(payload.ErrorMessage)
}

func prepareStepFromProgress(payload *agentruntime.PrepareProgressEventPayload) agentruntime.PrepareStep {
	return agentruntime.PrepareStep{
		Name:                         payload.StepName,
		Kind:                         payload.StepKind,
		MCPProvider:                  payload.MCPProvider,
		MCPServerID:                  payload.MCPServerID,
		Diagnostic:                   payload.Diagnostic,
		RemotePlatform:               payload.RemotePlatform,
		FailureCode:                  payload.FailureCode,
		Command:                      payload.StepCommand,
		Status:                       agentruntime.PrepareStepStatus(payload.Status),
		Output:                       payload.Output,
		Error:                        payload.Error,
		Warning:                      payload.Warning,
		WarningDetail:                payload.WarningDetail,
		StartedAt:                    payload.StartedAt,
		EndedAt:                      payload.EndedAt,
		EnvironmentSetupKind:         payload.EnvironmentSetupKind,
		EnvironmentSetupRepositoryID: payload.EnvironmentSetupRepositoryID,
	}
}

func checkStepName(step agentruntime.PrepareStep) string {
	if step.Name == "" && step.Kind == agentruntime.PrepareStepKindRemoteHelperDownload {
		return "Downloading agent controller"
	}
	return step.Name
}

func checkStepStatus(status agentruntime.PrepareStepStatus) taskmodels.EnvironmentSetupStepStatus {
	if status == agentruntime.PrepareStepCompleted {
		return taskmodels.EnvironmentSetupStepPassed
	}
	return taskmodels.EnvironmentSetupStepStatus(status)
}

// translatePreparationSteps converts reported steps. Progress arrives by index,
// so a slot the executor has not reported has no status and is left out.
func translatePreparationSteps(steps []agentruntime.PrepareStep) []taskmodels.EnvironmentSetupCheckStep {
	out := make([]taskmodels.EnvironmentSetupCheckStep, 0, len(steps))
	for _, step := range steps {
		if step.Status == "" {
			continue
		}
		kind := checkStepKindPreparation
		switch step.EnvironmentSetupKind {
		case agentruntime.EnvironmentSetupStepKindShared:
			kind = "shared"
		case agentruntime.EnvironmentSetupStepKindRepository:
			kind = "repository"
		case agentruntime.EnvironmentSetupStepKindRepositoryCheck:
			kind = "check"
		}
		entry := taskmodels.EnvironmentSetupCheckStep{
			Name:         checkStepName(step),
			Kind:         kind,
			RepositoryID: step.EnvironmentSetupRepositoryID,
			Command:      step.Command,
			Status:       checkStepStatus(step.Status),
			Output:       sanitizeStepOutput(step.Output),
			Error:        securityutil.SanitizeCredentialsUnbounded(step.Error),
		}
		if step.StartedAt != nil && step.EndedAt != nil {
			entry.DurationMs = step.EndedAt.Sub(*step.StartedAt).Milliseconds()
		}
		if step.Warning != "" && kind == "repository" {
			entry.Status = taskmodels.EnvironmentSetupStepFailed
			entry.Error = securityutil.SanitizeCredentialsUnbounded(step.Warning)
			if entry.Output == "" {
				entry.Output = sanitizeStepOutput(step.WarningDetail)
			}
		} else if step.Warning != "" && kind == checkStepKindPreparation {
			entry.Error = securityutil.SanitizeCredentialsUnbounded(step.Warning)
			if entry.Output == "" {
				entry.Output = sanitizeStepOutput(step.WarningDetail)
			}
		}
		out = append(out, entry)
	}
	return out
}
