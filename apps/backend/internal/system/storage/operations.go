package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/activity"
	"github.com/kandev/kandev/internal/system/jobs"
)

const (
	JobKindAnalysis         = "storage-analysis"
	JobKindCleanup          = "storage-cleanup"
	JobKindQuarantineDelete = "storage-quarantine-delete"
)

type GoCacheAdopter interface {
	ValidateAdoption(context.Context, string, string) error
}

type QuarantineController interface {
	Restore(context.Context, string) (QuarantineEntry, error)
	PermanentDelete(context.Context, string, string) (QuarantineEntry, error)
	Purge(context.Context, QuarantinePurgeScope, string) (QuarantinePurgeResult, error)
}

type OperationsConfig struct {
	Settings         *SettingsStore
	Store            *Store
	Jobs             *jobs.Tracker
	Activity         *activity.Coordinator
	Providers        []CleanupProvider
	Overview         OverviewRefresher
	GoCache          GoCacheAdopter
	GoCacheMutations *MutationGate
	Quarantine       QuarantineController
}

type Operations struct {
	config OperationsConfig
}

func NewOperations(config OperationsConfig) *Operations {
	return &Operations{config: config}
}

func (o *Operations) AdoptGoCache(
	ctx context.Context,
	path string,
	confirmation string,
) (StorageMaintenanceSettings, Capabilities, error) {
	release, err := o.config.GoCacheMutations.Acquire(ctx)
	if err != nil {
		return StorageMaintenanceSettings{}, Capabilities{}, err
	}
	defer release()
	if o.config.GoCache == nil {
		return StorageMaintenanceSettings{}, Capabilities{}, errors.New("go-cache provider is unavailable")
	}
	if err := o.config.GoCache.ValidateAdoption(ctx, path, confirmation); err != nil {
		return StorageMaintenanceSettings{}, Capabilities{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	settings, err := o.config.Settings.AdoptGoCachePath(ctx, path)
	if err != nil {
		return StorageMaintenanceSettings{}, Capabilities{}, err
	}
	o.invalidateOverview()
	return settings, o.config.Overview.Capabilities(ctx, settings), nil
}

func (o *Operations) SaveDetectedGoCacheSettings(
	ctx context.Context,
	settings StorageMaintenanceSettings,
	confirmedPath string,
	confirmations SaveConfirmations,
) (StorageMaintenanceSettings, error) {
	release, err := o.config.GoCacheMutations.Acquire(ctx)
	if err != nil {
		return StorageMaintenanceSettings{}, err
	}
	defer release()
	detector, ok := o.config.GoCache.(GoCachePathDetector)
	if !ok {
		return StorageMaintenanceSettings{}, ErrDetectedGoCacheChanged
	}
	updated, err := o.config.Settings.SaveDetectedGoCacheSettings(ctx, settings, confirmedPath, detector, confirmations)
	if err != nil {
		return StorageMaintenanceSettings{}, err
	}
	o.invalidateOverview()
	return updated, nil
}

func (o *Operations) Analyze(ctx context.Context) (string, error) {
	settings, err := o.config.Settings.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	return o.startTracked(ctx, JobKindAnalysis, func(jobCtx context.Context, id string) (map[string]any, error) {
		if err := o.createRun(jobCtx, id, RunTriggerAnalysis, settings); err != nil {
			return nil, err
		}
		if _, err := o.config.Store.TransitionRun(jobCtx, id, RunStateRunning, nil, ""); err != nil {
			return nil, err
		}
		snapshot, analyzeErr := o.config.Overview.Refresh(jobCtx)
		return o.finishAnalysis(jobCtx, id, snapshot.Summary, analyzeErr)
	}), nil
}

type OverviewRefresher interface {
	OverviewReader
	OverviewInvalidator
	Refresh(context.Context) (OverviewSnapshot, error)
}

func (o *Operations) RunNow(ctx context.Context, resources []string, force bool) (string, error) {
	settings, err := o.config.Settings.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	providers, err := selectCleanupProviders(o.config.Providers, resources)
	if err != nil {
		return "", err
	}
	if goCacheBusyPreflightBypass(providers, settings) {
		if err := o.preflightGoCacheBusy(ctx); err != nil {
			return "", err
		}
	} else {
		if err := o.preflight(ctx, force); err != nil {
			return "", err
		}
	}
	return o.startTracked(ctx, JobKindCleanup, func(jobCtx context.Context, id string) (map[string]any, error) {
		runner := NewRunner(RunnerConfig{
			Activity: o.config.Activity, Store: o.config.Store, Providers: providers,
			Force: force, NewID: func() string { return id }, Overview: o.config.Overview,
		})
		run, runErr := runner.Run(jobCtx, RunTriggerManual, settings)
		return runResultMap(run), runErr
	}), nil
}

func (o *Operations) preflightGoCacheBusy(ctx context.Context) error {
	release, busy, err := o.config.Activity.TryAcquireMaintenanceWhileBusy(ctx)
	if errors.Is(err, activity.ErrBusy) {
		return &BusyError{Resources: activity.BusyResourcesForKinds(busy)}
	}
	if err != nil {
		return err
	}
	release()
	return nil
}

func goCacheBusyPreflightBypass(
	providers []CleanupProvider,
	settings StorageMaintenanceSettings,
) bool {
	if !settings.GoCache.AllowCleanupWhileBusy {
		return false
	}
	for _, provider := range providers {
		if provider.Name() == string(ResourceTypeGoCache) {
			if settings.GoCache.Enabled {
				return true
			}
			if explicitlySelected, ok := provider.(ExplicitlySelectedCleanupProvider); ok && explicitlySelected.ExplicitlySelected() {
				return true
			}
		}
	}
	return false
}

func (o *Operations) RestoreQuarantine(ctx context.Context, id string) (QuarantineEntry, error) {
	if o.config.Quarantine == nil {
		return QuarantineEntry{}, errors.New("quarantine provider is unavailable")
	}
	entry, err := o.config.Quarantine.Restore(ctx, id)
	if err != nil {
		return QuarantineEntry{}, err
	}
	o.invalidateOverview()
	return entry, nil
}

func (o *Operations) DeleteQuarantine(ctx context.Context, id, confirmation string) (string, error) {
	if confirmation != QuarantineConfirmationDelete {
		return "", validationError("quarantine deletion requires DELETE confirmation")
	}
	if o.config.Quarantine == nil {
		return "", errors.New("quarantine provider is unavailable")
	}
	entry, err := o.config.Store.GetQuarantineEntry(ctx, id)
	if err != nil {
		return "", err
	}
	if time.Now().UTC().Before(entry.DeleteAfter) {
		return "", fmt.Errorf("%w: quarantine retention deadline has not elapsed", ErrConflict)
	}
	return o.startTracked(ctx, JobKindQuarantineDelete, func(jobCtx context.Context, _ string) (map[string]any, error) {
		entry, err := o.config.Quarantine.PermanentDelete(jobCtx, id, confirmation)
		if err == nil {
			o.invalidateOverview()
		}
		return map[string]any{"entry": entry}, err
	}), nil
}

func (o *Operations) PurgeQuarantine(
	ctx context.Context,
	scope QuarantinePurgeScope,
	confirmation string,
) (string, error) {
	switch scope {
	case QuarantinePurgeScopeEligible:
		if confirmation != QuarantineConfirmationEligible {
			return "", validationError("eligible quarantine purge requires %s confirmation", QuarantineConfirmationEligible)
		}
	case QuarantinePurgeScopeAll:
		if confirmation != QuarantineConfirmationForce {
			return "", validationError("forced quarantine purge requires %s confirmation", QuarantineConfirmationForce)
		}
	default:
		return "", validationError("unknown quarantine purge scope %q", scope)
	}
	if o.config.Quarantine == nil {
		return "", errors.New("quarantine provider is unavailable")
	}
	return o.startTracked(ctx, JobKindQuarantineDelete, func(jobCtx context.Context, _ string) (map[string]any, error) {
		result, err := o.config.Quarantine.Purge(jobCtx, scope, confirmation)
		if result.Deleted > 0 {
			o.invalidateOverview()
		}
		return valueMap(result), err
	}), nil
}

func (o *Operations) invalidateOverview() {
	if o.config.Overview != nil {
		o.config.Overview.Invalidate()
	}
}

func (o *Operations) preflight(ctx context.Context, force bool) error {
	var lease *activity.MaintenanceLease
	var busy []activity.Kind
	var err error
	if force {
		lease, busy, err = o.config.Activity.TryAcquireMaintenanceForce(ctx)
	} else {
		lease, busy, err = o.config.Activity.TryAcquireMaintenance(ctx, 0)
	}
	if errors.Is(err, activity.ErrBusy) {
		return &BusyError{
			Resources:      activity.BusyResourcesForKinds(busy),
			ForceAvailable: forceAvailable(busy),
		}
	}
	if err != nil {
		return err
	}
	lease.Release()
	return nil
}

func (o *Operations) startTracked(
	ctx context.Context,
	kind string,
	fn func(context.Context, string) (map[string]any, error),
) string {
	ready := make(chan struct{})
	var id string
	jobCtx := context.WithoutCancel(ctx)
	id = o.config.Jobs.Start(jobCtx, kind, func(runCtx context.Context) (map[string]any, error) {
		<-ready
		return fn(runCtx, id)
	})
	close(ready)
	return id
}

func (o *Operations) createRun(
	ctx context.Context,
	id string,
	trigger RunTrigger,
	settings StorageMaintenanceSettings,
) error {
	snapshot, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return o.config.Store.CreateRun(ctx, &MaintenanceRun{
		ID: id, Trigger: trigger, State: RunStateQueued,
		SettingsSnapshot: snapshot, Result: json.RawMessage(`{}`), StartedAt: time.Now().UTC(),
	})
}

func (o *Operations) finishAnalysis(
	ctx context.Context,
	id string,
	summary Summary,
	analyzeErr error,
) (map[string]any, error) {
	result := valueMap(summary)
	state := RunStateSucceeded
	message := ""
	if analyzeErr != nil {
		state = RunStateFailed
		message = analyzeErr.Error()
	}
	_, transitionErr := o.config.Store.TransitionRun(ctx, id, state, marshalRunResult(result), message)
	if transitionErr != nil {
		return nil, transitionErr
	}
	return result, analyzeErr
}

func selectCleanupProviders(all []CleanupProvider, requested []string) ([]CleanupProvider, error) {
	if len(requested) == 0 {
		return all, nil
	}
	byName := make(map[string]CleanupProvider, len(all))
	for _, provider := range all {
		byName[provider.Name()] = provider
	}
	selected := make([]CleanupProvider, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, name := range requested {
		provider, ok := byName[name]
		if !ok {
			return nil, validationError("unknown storage resource %q", name)
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		if explicit, ok := provider.(ExplicitCleanupProvider); ok {
			provider = explicitCleanupSelection{CleanupProvider: provider, explicit: explicit}
		}
		selected = append(selected, provider)
	}
	return selected, nil
}

type explicitCleanupSelection struct {
	CleanupProvider
	explicit ExplicitCleanupProvider
}

func (p explicitCleanupSelection) Cleanup(ctx context.Context) (map[string]any, error) {
	return p.explicit.CleanupExplicit(ctx)
}

func (explicitCleanupSelection) ExplicitlySelected() bool { return true }

func (p explicitCleanupSelection) CleanupWithSettings(
	ctx context.Context,
	settings StorageMaintenanceSettings,
) (map[string]any, error) {
	if snapshotProvider, ok := p.explicit.(interface {
		CleanupExplicitWithSettings(context.Context, StorageMaintenanceSettings) (map[string]any, error)
	}); ok {
		return snapshotProvider.CleanupExplicitWithSettings(ctx, settings)
	}
	return p.explicit.CleanupExplicit(ctx)
}

func runResultMap(run MaintenanceRun) map[string]any {
	result := valueMap(run.Result)
	result["run_id"] = run.ID
	result["state"] = run.State
	return result
}

func valueMap(value any) map[string]any {
	encoded, _ := json.Marshal(value)
	result := make(map[string]any)
	_ = json.Unmarshal(encoded, &result)
	return result
}
