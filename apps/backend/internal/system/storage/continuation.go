package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/runtime/activity"
)

// GoCacheContinuationProvider resumes a live retained Go-cache session.
type GoCacheContinuationProvider interface {
	CleanupContinuationWithSettings(
		ctx context.Context,
		settings StorageMaintenanceSettings,
		token string,
	) (map[string]any, bool, error)
	ContinuationStatus() (token string, progress uint64, ok bool)
}

// ContinuationState captures the retained Go-cache session that existed while
// the maintenance run still owned the cleanup lease.
type ContinuationState struct {
	Token    string
	Progress uint64
	Live     bool
}

// ScheduledRunOutcome pairs a run result with the continuation state observed
// before its maintenance lease was released.
type ScheduledRunOutcome struct {
	Run          MaintenanceRun
	Err          error
	Continuation ContinuationState
}

// GoContinuationRunner is the scheduler-facing surface for bounded Go-only
// follow-up work. The token binds every follow-up to the scheduled session.
type GoContinuationRunner interface {
	RunGoCacheContinuation(
		ctx context.Context,
		trigger RunTrigger,
		settings StorageMaintenanceSettings,
		token string,
	) (MaintenanceRun, error)
	RunGoCacheContinuationWithState(
		ctx context.Context,
		trigger RunTrigger,
		settings StorageMaintenanceSettings,
		token string,
	) ScheduledRunOutcome
	RunScheduledWithState(
		ctx context.Context,
		settings StorageMaintenanceSettings,
	) ScheduledRunOutcome
}

func (r *Runner) GoCacheContinuationStatus() (string, uint64, bool) {
	for _, provider := range r.providers {
		if provider.Name() != string(ResourceTypeGoCache) {
			continue
		}
		if continuation, ok := provider.(GoCacheContinuationProvider); ok {
			return continuation.ContinuationStatus()
		}
	}
	return "", 0, false
}

func (r *Runner) continuationState() ContinuationState {
	token, progress, live := r.GoCacheContinuationStatus()
	return ContinuationState{Token: token, Progress: progress, Live: live}
}

func (r *Runner) RunGoCacheContinuation(
	ctx context.Context,
	trigger RunTrigger,
	settings StorageMaintenanceSettings,
	token string,
) (MaintenanceRun, error) {
	outcome := r.RunGoCacheContinuationWithState(ctx, trigger, settings, token)
	return outcome.Run, outcome.Err
}

func (r *Runner) continuationProviders(
	trigger RunTrigger,
	settings StorageMaintenanceSettings,
	token string,
) ([]CleanupProvider, bool) {
	if trigger != RunTriggerScheduled || token == "" || !settings.Enabled || !settings.GoCache.Enabled {
		return nil, false
	}
	goProviders, _ := partitionGoCacheProviders(r.providers)
	if len(goProviders) == 0 {
		return nil, false
	}
	if current, _, ok := r.GoCacheContinuationStatus(); !ok || current != token {
		return nil, false
	}
	return goProviders, true
}

func (r *Runner) RunGoCacheContinuationWithState(
	ctx context.Context,
	trigger RunTrigger,
	settings StorageMaintenanceSettings,
	token string,
) ScheduledRunOutcome {
	goProviders, ok := r.continuationProviders(trigger, settings, token)
	if !ok {
		return ScheduledRunOutcome{}
	}
	run, err := r.createRun(ctx, trigger, settings)
	if err != nil {
		return ScheduledRunOutcome{Err: err}
	}
	if r.shouldRunGoCacheWhileBusy(trigger, settings) {
		return r.runContinuationWhileBusy(ctx, run, settings, goProviders, token)
	}
	return r.runContinuationWithLease(ctx, trigger, run, settings, goProviders, token)
}

func (r *Runner) runContinuationWithLease(
	ctx context.Context,
	trigger RunTrigger,
	run MaintenanceRun,
	settings StorageMaintenanceSettings,
	goProviders []CleanupProvider,
	token string,
) ScheduledRunOutcome {
	lease, busy, err := r.acquireMaintenance(ctx, quietPeriodForTrigger(trigger, settings), trigger)
	if errors.Is(err, activity.ErrBusy) {
		encoded := marshalRunResult(map[string]any{"busy_resources": busy})
		finished, transitionErr := r.transitionRun(ctx, run.ID, RunStateSkippedBusy, encoded, "host resources are busy")
		if transitionErr != nil {
			return ScheduledRunOutcome{Err: transitionErr}
		}
		return ScheduledRunOutcome{Run: finished}
	}
	if err != nil {
		state := RunStateFailed
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			state = RunStateCancelled
		}
		finished, transitionErr := r.transitionRun(ctx, run.ID, state, nil, err.Error())
		if transitionErr != nil {
			return ScheduledRunOutcome{Err: transitionErr}
		}
		return ScheduledRunOutcome{Run: finished}
	}
	defer lease.Release()
	if _, err := r.transitionRun(ctx, run.ID, RunStateRunning, nil, ""); err != nil {
		return ScheduledRunOutcome{Err: err}
	}
	result, applied, callErr := r.runGoCacheContinuationProviders(lease.Context(), settings, goProviders, token)
	continuation := r.continuationState()
	finished, finishErr := r.finishContinuationRun(ctx, run.ID, lease.Context(), result, applied, callErr)
	return ScheduledRunOutcome{Run: finished, Err: finishErr, Continuation: continuation}
}

func (r *Runner) runContinuationWhileBusy(
	ctx context.Context,
	run MaintenanceRun,
	settings StorageMaintenanceSettings,
	providers []CleanupProvider,
	token string,
) ScheduledRunOutcome {
	release, busy, err := r.activity.TryAcquireMaintenanceWhileBusy(ctx)
	if errors.Is(err, activity.ErrBusy) {
		encoded := marshalRunResult(map[string]any{"busy_resources": activity.BusyResourcesForKinds(busy)})
		finished, transitionErr := r.transitionRun(ctx, run.ID, RunStateSkippedBusy, encoded, "another maintenance run is active")
		if transitionErr != nil {
			return ScheduledRunOutcome{Err: transitionErr}
		}
		return ScheduledRunOutcome{Run: finished}
	}
	if err != nil {
		finished, finishErr := r.finishRun(ctx, run.ID, ctx, nil, err)
		return ScheduledRunOutcome{Run: finished, Err: finishErr}
	}
	if _, err := r.transitionRun(ctx, run.ID, RunStateRunning, nil, ""); err != nil {
		release()
		return ScheduledRunOutcome{Err: err}
	}
	result, applied, callErr := r.runGoCacheContinuationProviders(ctx, settings, providers, token)
	continuation := r.continuationState()
	release()
	finished, finishErr := r.finishContinuationRun(ctx, run.ID, ctx, result, applied, callErr)
	return ScheduledRunOutcome{Run: finished, Err: finishErr, Continuation: continuation}
}

func (r *Runner) runGoCacheContinuationProviders(
	ctx context.Context,
	settings StorageMaintenanceSettings,
	providers []CleanupProvider,
	token string,
) (map[string]any, bool, error) {
	results := make(map[string]any, len(providers))
	for _, provider := range providers {
		continuation, ok := provider.(GoCacheContinuationProvider)
		if !ok {
			return results, false, nil
		}
		providerResult, applied, err := continuation.CleanupContinuationWithSettings(ctx, settings, token)
		entry := map[string]any{"result": providerResult}
		if err != nil {
			entry["error"] = err.Error()
		}
		results[provider.Name()] = entry
		if !applied {
			return results, false, err
		}
		if err != nil {
			return results, true, fmt.Errorf("%s: %w", provider.Name(), err)
		}
	}
	return results, true, nil
}

func (r *Runner) finishContinuationRun(
	ctx context.Context,
	id string,
	maintenanceCtx context.Context,
	result map[string]any,
	applied bool,
	runErr error,
) (MaintenanceRun, error) {
	if applied {
		return r.finishRun(ctx, id, maintenanceCtx, result, runErr)
	}
	if runErr != nil && ctx.Err() == nil && maintenanceCtx.Err() == nil {
		return r.transitionRun(ctx, id, RunStateFailed, marshalRunResult(result), runErr.Error())
	}
	return r.transitionRun(
		ctx, id, RunStateCancelled, marshalRunResult(result),
		"go-cache continuation is no longer eligible",
	)
}

func budgetOnlyMaintenanceMessage(message string) bool {
	if strings.TrimSpace(message) == "" {
		return true
	}
	tokens := strings.FieldsFunc(message, func(value rune) bool {
		return value == ',' || value == '\n'
	})
	for _, raw := range tokens {
		token := strings.TrimSpace(raw)
		if index := strings.Index(token, ": "); index >= 0 {
			token = strings.TrimSpace(token[index+2:])
		}
		if token != "" && token != "entry_limit_reached" {
			return false
		}
	}
	return true
}

func budgetOnlyErrorValue(value any) bool {
	if value == nil {
		return true
	}
	text, ok := value.(string)
	return ok && budgetOnlyMaintenanceMessage(text)
}

func budgetOnlyIssuesValue(value any) bool {
	issues, ok := value.([]any)
	if !ok || len(issues) == 0 {
		return false
	}
	for _, issue := range issues {
		text, ok := issue.(string)
		if !ok || text != "entry_limit_reached" {
			return false
		}
	}
	return true
}

func providerEntryHasFailure(raw json.RawMessage) bool {
	var entry map[string]any
	if err := json.Unmarshal(raw, &entry); err != nil {
		return true
	}
	if errorValue, exists := entry["error"]; exists && errorValue != nil {
		text, ok := errorValue.(string)
		if !ok || strings.TrimSpace(text) != "" {
			return true
		}
	}
	result, _ := entry["result"].(map[string]any)
	if result == nil {
		return false
	}
	if partial, ok := result["partial"].(bool); ok && partial {
		return true
	}
	if issues, ok := result["errors"].([]any); ok && len(issues) > 0 {
		return true
	}
	return false
}

func goCacheEntryBudgetOnly(raw json.RawMessage) bool {
	var entry struct {
		Result map[string]any `json:"result"`
		Error  any            `json:"error"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil || entry.Result == nil {
		return false
	}
	reason, _ := entry.Result["reason"].(string)
	if reason != "incomplete_scan" && reason != "cleanup_in_progress" {
		return false
	}
	return budgetOnlyErrorValue(entry.Error) && budgetOnlyIssuesValue(entry.Result["errors"])
}

func otherProvidersBudgetOnly(top map[string]json.RawMessage) bool {
	for name, raw := range top {
		switch name {
		case "go_cache", "skipped_providers", "busy_resources":
			continue
		}
		if providerEntryHasFailure(raw) {
			return false
		}
	}
	return true
}

// goCacheBudgetExhaustionOnly reports whether a run stopped solely because the
// Go-cache pass exhausted its entry budget without any other provider failure.
func goCacheBudgetExhaustionOnly(run MaintenanceRun) bool {
	if run.State != RunStateFailed && run.State != RunStateSucceeded {
		return false
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(run.Result, &top); err != nil {
		return false
	}
	goCacheRaw, ok := top["go_cache"]
	if !ok {
		return false
	}
	return goCacheEntryBudgetOnly(goCacheRaw) &&
		budgetOnlyMaintenanceMessage(run.Message) &&
		otherProvidersBudgetOnly(top)
}
