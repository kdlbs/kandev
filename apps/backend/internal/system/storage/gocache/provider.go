// Package gocache owns Kandev's opt-in local Go build cache.
package gocache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/filescan"
)

var (
	// ErrNotOwned is returned when the managed path lacks Kandev's marker.
	ErrNotOwned             = errors.New("go cache is not owned by Kandev")
	ErrAdoptionConfirmation = errors.New("go cache adoption requires ADOPT confirmation")
)

const (
	markerName                         = ".go-build.kandev-owned"
	markerContent                      = "kandev-managed-go-cache\n"
	manualCleanupDeadline              = 5 * time.Minute
	manualCleanupScanRestartLimit      = 3
	cleanupReasonTimeLimit             = "cleanup_time_limit"
	cleanupReasonPolicyChanged         = "cleanup_policy_changed"
	cleanupReasonNoProgress            = "cleanup_no_progress"
	cleanupReasonFailed                = "cleanup_failed"
	cleanupReasonRestartLimit          = "cleanup_scan_restart_limit"
	cleanupReasonIncompleteScan        = "incomplete_scan"
	cleanupReasonMeasurementIncomplete = "measurement_incomplete"
)

// SettingsSource returns the persisted install-wide storage settings.
type SettingsSource interface {
	GetSettings(ctx context.Context) (storage.StorageMaintenanceSettings, error)
}

// Config contains the provider's install-owned paths and persistence dependencies.
type Config struct {
	HomeDir    string
	TrashDir   string
	Settings   SettingsSource
	Mutations  *storage.MutationGate
	Scanner    *filescan.Limiter
	OnProgress func(filescan.Progress)
	// EntryLimit bounds cleanup examinations per pass; zero uses the default.
	EntryLimit int
	mountID    func(string) (string, error)
}

// Provider manages the single Go cache selected by persisted settings.
type Provider struct {
	config       Config
	cleanupMu    sync.Mutex
	cleanupState *cleanupSession
	now          func() time.Time
	diskUsage    func(context.Context, string) (metrics.DiskCapacity, error)
}

// Analysis describes the configured cache without changing it.
type Analysis struct {
	Path                     string `json:"path"`
	SizeBytes                int64  `json:"size_bytes"`
	CleanupEligibleSizeBytes *int64 `json:"cleanup_eligible_size_bytes,omitempty"`
	Owned                    bool   `json:"owned"`
	Enabled                  bool   `json:"enabled"`
	UnmanagedPath            string `json:"unmanaged_path,omitempty"`
	// A nil size means that the distinct user cache was not measured. A pointer
	// preserves an explicitly measured zero in the successful response.
	UnmanagedSizeBytes *int64 `json:"unmanaged_size_bytes,omitempty"`
}

// CleanupResult describes bounded deletion of Go build-cache contents.
type CleanupResult struct {
	Path                string                   `json:"path"`
	Skipped             bool                     `json:"skipped"`
	Reason              string                   `json:"reason,omitempty"`
	BytesBefore         int64                    `json:"bytes_before"`
	BytesBeforeComplete bool                     `json:"bytes_before_complete"`
	BytesAfter          *int64                   `json:"bytes_after"`
	ReclaimedBytes      int64                    `json:"reclaimed_bytes"`
	SkippedChangedCount int                      `json:"skipped_changed_count,omitempty"`
	HotProtected        bool                     `json:"hot_protected,omitempty"`
	CanContinue         *bool                    `json:"can_continue,omitempty"`
	Passes              int                      `json:"passes,omitempty"`
	Partial             bool                     `json:"partial,omitempty"`
	Errors              []string                 `json:"errors,omitempty"`
	QuarantineEntry     *storage.QuarantineEntry `json:"quarantine_entry"`
	scanRestarts        int
}

// New creates a managed Go-cache provider.
func New(config Config) *Provider {
	return &Provider{config: config}
}

// ExecutionEnvironment returns variables injected into new local executions.
func (p *Provider) ExecutionEnvironment(ctx context.Context) (map[string]string, error) {
	settings, err := p.loadSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !settings.GoCache.Enabled {
		return nil, nil
	}
	cachePath, adopted, err := p.cachePath(settings)
	if err != nil {
		return nil, err
	}
	if err := p.validateCachePath(cachePath); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cachePath, 0o755); err != nil {
		return nil, fmt.Errorf("create managed Go cache: %w", err)
	}
	if !adopted {
		if err := writeMarker(cachePath); err != nil {
			return nil, fmt.Errorf("create Go-cache ownership marker: %w", err)
		}
	}
	return map[string]string{"GOCACHE": cachePath}, nil
}

// Analyze reports the selected cache's current usage.
func (p *Provider) Analyze(ctx context.Context) (Analysis, error) {
	settings, err := p.loadSettings(ctx)
	if err != nil {
		return Analysis{}, err
	}
	cachePath, adopted, err := p.cachePath(settings)
	if err != nil {
		return Analysis{}, err
	}
	if err := p.validateCachePath(cachePath); err != nil {
		return Analysis{}, err
	}
	owned := adopted || hasValidMarker(cachePath)
	scanner := p.config.Scanner
	if scanner == nil {
		scanner = filescan.NewLimiter(4)
	}
	managedMountSkip, err := p.mountBoundarySkip(cachePath)
	if err != nil {
		return Analysis{}, fmt.Errorf("identify Go-cache mount: %w", err)
	}
	measurementRoots := []filescan.Root{
		{
			Path: cachePath, MissingOK: true, SymlinkPolicy: filescan.RejectSymlinks,
			Exclude: func(path string, _ fs.DirEntry) bool {
				return path == markerPath(cachePath) || path == filepath.Join(cachePath, fuzzDirectoryName)
			},
			ShouldSkip: managedMountSkip,
		},
		{
			Path: filepath.Join(cachePath, fuzzDirectoryName), MissingOK: true,
			SymlinkPolicy: filescan.SkipSymlinks, ShouldSkip: managedMountSkip,
		},
	}
	unmanagedIndex := len(measurementRoots)
	unmanagedPath, hasUnmanagedPath := defaultGoCachePath()
	if hasUnmanagedPath && unmanagedPath != cachePath {
		measurementRoots = append(measurementRoots, filescan.Root{
			Path: unmanagedPath, MissingOK: true, SymlinkPolicy: filescan.SkipSymlinks,
		})
	}
	measurements := scanner.Measure(ctx, measurementRoots, p.config.OnProgress)
	if len(measurements) != len(measurementRoots) {
		return Analysis{}, errors.New("go-cache scanner returned an invalid result")
	}
	if err := measurements[0].Err; err != nil {
		return Analysis{}, fmt.Errorf("measure Go cache: %w", err)
	}
	if err := measurements[1].Err; err != nil {
		return Analysis{}, fmt.Errorf("measure Go cache fuzz corpus: %w", err)
	}
	eligibleBytes := measurements[0].Bytes
	analysis := Analysis{
		Path: cachePath, SizeBytes: saturatingAdd(eligibleBytes, measurements[1].Bytes),
		CleanupEligibleSizeBytes: &eligibleBytes, Owned: owned, Enabled: settings.GoCache.Enabled,
	}
	if !hasUnmanagedPath || unmanagedPath == cachePath {
		return analysis, nil
	}
	if err := measurements[unmanagedIndex].Err; err != nil {
		return Analysis{}, fmt.Errorf("measure Go cache: %w", err)
	}
	analysis.UnmanagedPath = unmanagedPath
	unmanagedSizeBytes := measurements[unmanagedIndex].Bytes
	analysis.UnmanagedSizeBytes = &unmanagedSizeBytes
	return analysis, nil
}

func (p *Provider) AnalyzeWithProgress(
	ctx context.Context,
	onProgress func(filescan.Progress),
) (Analysis, error) {
	copy := &Provider{config: p.config}
	copy.config.OnProgress = onProgress
	return copy.Analyze(ctx)
}

// MeasurementRoots returns every filesystem root included by Analyze for the
// supplied settings. Callers use these roots to avoid attributing one file to
// multiple storage categories.
func (p *Provider) MeasurementRoots(settings storage.StorageMaintenanceSettings) ([]string, error) {
	cachePath, _, err := p.cachePath(settings)
	if err != nil {
		return nil, err
	}
	roots := []string{cachePath}
	unmanagedPath, hasUnmanagedPath := defaultGoCachePath()
	if hasUnmanagedPath && unmanagedPath != cachePath {
		roots = append(roots, unmanagedPath)
	}
	return roots, nil
}

func (p *Provider) mountBoundarySkip(rootPath string) (func(string, fs.DirEntry) (bool, error), error) {
	identify := p.config.mountID
	if identify == nil {
		identify = cacheMountIdentity
	}
	rootMount, err := identify(rootPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return func(path string, _ fs.DirEntry) (bool, error) {
		mount, err := identify(path)
		if err != nil {
			return false, err
		}
		return mount != rootMount, nil
	}, nil
}

// Cleanup deletes an above-threshold cache's build data in place.
func (p *Provider) Cleanup(ctx context.Context) (CleanupResult, error) {
	return p.cleanup(ctx, false)
}

func (p *Provider) CleanupWithSettings(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
) (CleanupResult, error) {
	return p.cleanupWithSettings(ctx, settings, false)
}

// CleanupExplicit deletes above-threshold cache data even when scheduling is disabled.
func (p *Provider) CleanupExplicit(ctx context.Context) (CleanupResult, error) {
	return p.cleanupExplicit(ctx, nil)
}

func (p *Provider) CleanupExplicitWithSettings(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
) (CleanupResult, error) {
	return p.cleanupExplicit(ctx, &settings)
}

func (p *Provider) cleanupExplicit(
	ctx context.Context,
	initialSettings *storage.StorageMaintenanceSettings,
) (CleanupResult, error) {
	cleanupCtx, cancel := context.WithTimeout(ctx, manualCleanupDeadline)
	defer cancel()
	startedAt := p.cleanupNow()
	result := CleanupResult{}
	var policy storage.StorageMaintenanceSettings
	restarts := 0
	firstPass := true

	for {
		if reason, err := explicitCleanupStopReason(ctx, cleanupCtx, startedAt, p.cleanupNow()); reason != "" {
			return stopExplicitCleanup(result, reason, err)
		}
		pass, current, ran, passProgressed, reason, passErr := p.runExplicitCleanupPass(
			ctx, cleanupCtx, startedAt, initialSettings, policy, firstPass, result.scanRestarts,
		)
		if !ran {
			return stopExplicitCleanup(result, reason, passErr)
		}
		if firstPass {
			policy = current
		}
		mergeExplicitCleanupPass(&result, pass)
		firstPass = false

		continuePass, reason, err := explicitCleanupNextPass(
			ctx, cleanupCtx, startedAt, p.cleanupNow(), pass, passErr, passProgressed, restarts, result.scanRestarts,
		)
		if reason != "" || err != nil {
			return stopExplicitCleanup(result, reason, err)
		}
		if continuePass {
			if pass.Reason == cleanupReasonScanInvalidated {
				restarts++
				result.scanRestarts++
			}
			continue
		}
		result.Partial = false
		result.Errors = nil
		return result, nil
	}
}

func explicitCleanupNextPass(
	ctx context.Context,
	cleanupCtx context.Context,
	startedAt, now time.Time,
	pass CleanupResult,
	passErr error,
	progressed bool,
	restartAttempts, scanRestarts int,
) (bool, string, error) {
	continuePass, reason, err := explicitCleanupDisposition(
		pass, passErr, progressed, restartAttempts, scanRestarts,
	)
	if reason != "" || err != nil {
		return false, reason, err
	}
	if reason, err := explicitCleanupStopReason(ctx, cleanupCtx, startedAt, now); reason != "" {
		return false, reason, err
	}
	return continuePass, "", nil
}

func explicitCleanupStopReason(
	ctx context.Context,
	cleanupCtx context.Context,
	startedAt, now time.Time,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return cancellationIssue(err), err
	}
	if cleanupCtx.Err() != nil || !now.Before(startedAt.Add(manualCleanupDeadline)) {
		return cleanupReasonTimeLimit, nil
	}
	return "", nil
}

func (p *Provider) runExplicitCleanupPass(
	ctx context.Context,
	cleanupCtx context.Context,
	startedAt time.Time,
	initialSettings *storage.StorageMaintenanceSettings,
	policy storage.StorageMaintenanceSettings,
	firstPass bool,
	scanRestarts int,
) (CleanupResult, storage.StorageMaintenanceSettings, bool, bool, string, error) {
	passCtx, cancelPass := context.WithTimeout(cleanupCtx, cleanupDeadline)
	defer cancelPass()
	release, err := p.config.Mutations.Acquire(passCtx)
	if err != nil {
		reason, stopErr := explicitCleanupStopReason(ctx, cleanupCtx, startedAt, p.cleanupNow())
		if reason == "" {
			reason = cleanupReasonTimeLimit
		}
		return CleanupResult{}, policy, false, false, reason, stopErr
	}
	defer release()

	current, err := p.settingsForExplicitCleanupPass(passCtx, initialSettings, policy, firstPass)
	if err != nil {
		reason, stopErr := explicitCleanupStopReason(ctx, cleanupCtx, startedAt, p.cleanupNow())
		if reason != "" {
			return CleanupResult{}, policy, false, false, reason, stopErr
		}
		return CleanupResult{}, policy, false, false, "", err
	}
	if reason, stopErr := explicitCleanupStopReason(ctx, cleanupCtx, startedAt, p.cleanupNow()); reason != "" {
		return CleanupResult{}, policy, false, false, reason, stopErr
	}
	if !firstPass && !sameExplicitGoCachePolicy(p, policy, current) {
		return CleanupResult{}, policy, false, false, cleanupReasonPolicyChanged, nil
	}

	before := p.cleanupProgressSnapshot()
	pass, passErr := p.cleanupWithSettingsLocked(passCtx, current, true, scanRestarts)
	after := p.cleanupProgressSnapshot()
	progressed := cleanupProgressAdvanced(before, after) || pass.ReclaimedBytes > 0 || pass.SkippedChangedCount > 0
	return pass, current, true, progressed, "", passErr
}

func (p *Provider) settingsForExplicitCleanupPass(
	ctx context.Context,
	initialSettings *storage.StorageMaintenanceSettings,
	policy storage.StorageMaintenanceSettings,
	firstPass bool,
) (storage.StorageMaintenanceSettings, error) {
	switch {
	case firstPass && initialSettings != nil:
		return *initialSettings, nil
	case !firstPass && initialSettings != nil && p.config.Settings == nil:
		return policy, nil
	default:
		return p.loadSettings(ctx)
	}
}

func explicitCleanupDisposition(
	pass CleanupResult,
	passErr error,
	progressed bool,
	restartAttempts, scanRestarts int,
) (bool, string, error) {
	if pass.Reason == cleanupReasonScanInvalidated {
		if progressed && restartAttempts < manualCleanupScanRestartLimit &&
			scanRestarts < manualCleanupScanRestartLimit {
			return true, "", nil
		}
		return false, pass.Reason, passErr
	}
	if pass.Reason == cleanupReasonRestartLimit {
		return false, cleanupReasonRestartLimit, nil
	}
	if passErr != nil && !cleanupPassStoppedAtBound(pass) {
		return false, pass.Reason, passErr
	}
	if cleanupPassStoppedAtBound(pass) || (pass.CanContinue != nil && *pass.CanContinue) {
		if progressed {
			return true, "", nil
		}
		return false, cleanupReasonNoProgress, nil
	}
	return false, "", nil
}

type cleanupProgressSnapshot struct {
	session *cleanupSession
	value   uint64
}

func (p *Provider) cleanupProgressSnapshot() cleanupProgressSnapshot {
	p.cleanupMu.Lock()
	defer p.cleanupMu.Unlock()
	if p.cleanupState == nil {
		return cleanupProgressSnapshot{}
	}
	return cleanupProgressSnapshot{session: p.cleanupState, value: p.cleanupState.progress}
}

func cleanupProgressAdvanced(before, after cleanupProgressSnapshot) bool {
	if after.session == nil {
		return false
	}
	return before.session != after.session && after.value > 0 ||
		before.session == after.session && after.value > before.value
}

func cleanupPassStoppedAtBound(result CleanupResult) bool {
	if result.Reason != cleanupReasonInProgress && result.Reason != cleanupReasonIncompleteScan &&
		result.Reason != cleanupReasonMeasurementIncomplete {
		return false
	}
	if len(result.Errors) == 0 {
		return true
	}
	for _, issue := range result.Errors {
		if issue != "entry_limit_reached" && issue != "cleanup_deadline_reached" {
			return false
		}
	}
	return true
}

func sameExplicitGoCachePolicy(
	provider *Provider,
	before, after storage.StorageMaintenanceSettings,
) bool {
	beforePath, beforeAdopted, beforeErr := provider.cachePath(before)
	afterPath, afterAdopted, afterErr := provider.cachePath(after)
	return beforeErr == nil && afterErr == nil && beforePath == afterPath &&
		beforeAdopted == afterAdopted && before.GoCache.Enabled == after.GoCache.Enabled &&
		before.GoCache.MaxBytes == after.GoCache.MaxBytes &&
		before.GoCache.AllowCleanupWhileBusy == after.GoCache.AllowCleanupWhileBusy
}

func mergeExplicitCleanupPass(total *CleanupResult, pass CleanupResult) {
	if total.Passes == 0 {
		total.Path = pass.Path
		total.BytesBefore = pass.BytesBefore
		total.BytesBeforeComplete = pass.BytesBeforeComplete
	} else if !total.BytesBeforeComplete && pass.BytesBeforeComplete {
		total.BytesBefore = pass.BytesBefore
		total.BytesBeforeComplete = true
	}
	total.Passes++
	total.ReclaimedBytes = saturatingAdd(total.ReclaimedBytes, pass.ReclaimedBytes)
	total.SkippedChangedCount += pass.SkippedChangedCount
	if pass.BytesAfter != nil {
		total.BytesAfter = pass.BytesAfter
	}
	total.HotProtected = pass.HotProtected
	total.CanContinue = pass.CanContinue
	total.Partial = pass.Partial
	total.Reason = pass.Reason
	total.Errors = append([]string(nil), pass.Errors...)
	total.scanRestarts = pass.scanRestarts
}

func stopExplicitCleanup(result CleanupResult, reason string, err error) (CleanupResult, error) {
	if err != nil {
		result.Partial = true
		if reason == "" {
			reason = cleanupReasonFailed
		}
		result.Reason = reason
		if len(result.Errors) == 0 {
			result.Errors = []string{reason}
		}
		return result, err
	}
	if reason != "" {
		result.Reason = reason
	}
	if reason == cleanupReasonTimeLimit || reason == cleanupReasonPolicyChanged || reason == cleanupReasonNoProgress {
		result.Partial = false
		result.Errors = nil
		if reason == cleanupReasonTimeLimit && result.CanContinue == nil {
			canContinue := !result.HotProtected || result.ReclaimedBytes > 0
			result.CanContinue = &canContinue
		}
		if reason == cleanupReasonPolicyChanged {
			result.CanContinue = nil
		}
	}
	return result, nil
}

func (p *Provider) cleanup(ctx context.Context, explicit bool) (CleanupResult, error) {
	cleanupCtx, cancel := context.WithTimeout(ctx, cleanupDeadline)
	defer cancel()
	release, err := p.config.Mutations.Acquire(cleanupCtx)
	if err != nil {
		return CleanupResult{Partial: true, Errors: []string{cancellationIssue(err)}}, err
	}
	defer release()
	settings, err := p.loadSettings(cleanupCtx)
	if err != nil {
		return CleanupResult{}, err
	}
	return p.cleanupWithSettingsLocked(cleanupCtx, settings, explicit, 0)
}

func (p *Provider) cleanupWithSettings(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
	explicit bool,
) (CleanupResult, error) {
	cleanupCtx, cancel := context.WithTimeout(ctx, cleanupDeadline)
	defer cancel()
	release, err := p.config.Mutations.Acquire(cleanupCtx)
	if err != nil {
		return CleanupResult{Partial: true, Errors: []string{cancellationIssue(err)}}, err
	}
	defer release()
	return p.cleanupWithSettingsLocked(cleanupCtx, settings, explicit, 0)
}

func (p *Provider) cleanupWithSettingsLocked(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
	explicit bool,
	scanRestarts int,
) (CleanupResult, error) {
	cachePath, adopted, err := p.cachePath(settings)
	if err != nil {
		return CleanupResult{}, err
	}
	result := CleanupResult{Path: cachePath}
	if !settings.GoCache.Enabled && !explicit {
		return result, nil
	}
	trashRoot := filepath.Clean(p.config.TrashDir)
	if !filepath.IsAbs(trashRoot) {
		return result, fmt.Errorf("go-cache trash path must be absolute: %q", trashRoot)
	}
	if pathsOverlap(cachePath, trashRoot) {
		return result, errors.New("go cache and Kandev trash must not contain each other")
	}
	rootHandle, err := p.openValidatedCacheRoot(cachePath, adopted, cacheFilesystemIdentity)
	if err != nil {
		return result, err
	}
	restartLimit := 0
	if explicit {
		restartLimit = manualCleanupScanRestartLimit
		rootHandle.scanRestarts = scanRestarts
	}
	result, err = p.cleanupContentsWithPreparedRoot(
		ctx, cachePath, adopted, settings.GoCache.MaxBytes, p.cleanupEntryLimit(),
		"filesystem", cacheFilesystemIdentity, rootHandle, restartLimit, scanRestarts,
	)
	result.Passes = 1
	return result, err
}

func (p *Provider) cleanupEntryLimit() int {
	if p.config.EntryLimit > 0 {
		return p.config.EntryLimit
	}
	return cleanupEntryLimit
}

// ValidateAdoption verifies an explicitly confirmed external cache path.
func (p *Provider) ValidateAdoption(_ context.Context, path, confirmation string) error {
	if confirmation != "ADOPT" {
		return ErrAdoptionConfirmation
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("adopted Go-cache path must be absolute: %q", path)
	}
	path = filepath.Clean(path)
	if path == filepath.VolumeName(path)+string(filepath.Separator) {
		return errors.New("filesystem root cannot be adopted as a Go cache")
	}
	trashRoot := filepath.Clean(p.config.TrashDir)
	if !filepath.IsAbs(trashRoot) {
		return fmt.Errorf("go-cache trash path must be absolute: %q", trashRoot)
	}
	if pathsOverlap(path, trashRoot) {
		return errors.New("adopted Go cache and Kandev trash must not contain each other")
	}
	if err := p.validateCacheAndTrash(path); err != nil {
		return err
	}
	return nil
}

func (p *Provider) loadSettings(ctx context.Context) (storage.StorageMaintenanceSettings, error) {
	if p.config.Settings == nil {
		return storage.StorageMaintenanceSettings{}, errors.New("go-cache settings source is required")
	}
	settings, err := p.config.Settings.GetSettings(ctx)
	if err != nil {
		return storage.StorageMaintenanceSettings{}, fmt.Errorf("load Go-cache settings: %w", err)
	}
	return settings, nil
}

func (p *Provider) cachePath(settings storage.StorageMaintenanceSettings) (string, bool, error) {
	path := settings.GoCache.AdoptedPath
	adopted := path != ""
	if !adopted {
		path = filepath.Join(p.config.HomeDir, "cache", "go-build")
	}
	if !filepath.IsAbs(path) {
		return "", false, fmt.Errorf("managed Go-cache path must be absolute: %q", path)
	}
	return filepath.Clean(path), adopted, nil
}

func writeMarker(cachePath string) error {
	marker := markerPath(cachePath)
	info, err := os.Lstat(marker)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return ErrNotOwned
		}
		existing, readErr := os.ReadFile(marker)
		if readErr != nil || string(existing) != markerContent {
			return ErrNotOwned
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect Go-cache ownership marker: %w", err)
	}
	return os.WriteFile(marker, []byte(markerContent), 0o600)
}

func hasValidMarker(cachePath string) bool {
	path := markerPath(cachePath)
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false
	}
	marker, err := os.ReadFile(path)
	return err == nil && string(marker) == markerContent
}

func markerPath(cachePath string) string {
	return filepath.Join(cachePath, markerName)
}

// RemoveRestorePlaceholder removes the empty cache directory recreated after
// rotation. Managed caches must contain only their bound ownership marker;
// adopted caches must be completely empty.
func RemoveRestorePlaceholder(cachePath string, adopted bool) (bool, error) {
	placeholder, err := IsRestorePlaceholder(cachePath, adopted)
	if err != nil || !placeholder {
		return placeholder, err
	}
	if !adopted {
		if err := os.Remove(markerPath(cachePath)); err != nil {
			return false, fmt.Errorf("remove Go-cache restore marker: %w", err)
		}
	}
	if err := os.Remove(cachePath); err != nil {
		return false, fmt.Errorf("remove Go-cache restore placeholder: %w", err)
	}
	return true, nil
}

// IsRestorePlaceholder reports whether cachePath is the empty replacement
// created after a cache rotation, without modifying it.
func IsRestorePlaceholder(cachePath string, adopted bool) (bool, error) {
	info, err := os.Lstat(cachePath)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, nil
	}
	entries, err := os.ReadDir(cachePath)
	if err != nil {
		return false, fmt.Errorf("inspect Go-cache restore placeholder: %w", err)
	}
	if adopted {
		return len(entries) == 0, nil
	}
	return len(entries) == 1 && entries[0].Name() == markerName && hasValidMarker(cachePath), nil
}

func (p *Provider) validateCachePath(cachePath string) error {
	anchor, err := storage.CommonPath(p.config.HomeDir, cachePath)
	if err != nil {
		return err
	}
	if err := storage.ValidateNoSymlinkPath(anchor, cachePath); err != nil {
		return fmt.Errorf("validate Go-cache path: %w", err)
	}
	return rejectSymlink(cachePath)
}

func (p *Provider) validateCacheAndTrash(cachePath string) error {
	trashRoot := filepath.Clean(p.config.TrashDir)
	anchor, err := storage.CommonPath(p.config.HomeDir, cachePath, trashRoot)
	if err != nil {
		return err
	}
	for name, path := range map[string]string{"cache": cachePath, "trash": trashRoot} {
		if err := storage.ValidateNoSymlinkPath(anchor, path); err != nil {
			return fmt.Errorf("validate Go-cache %s path: %w", name, err)
		}
	}
	return rejectSymlink(cachePath)
}

func rejectSymlink(path string) error {
	info, err := os.Lstat(path) // codeql[go/path-injection] path is constrained by ValidateNoSymlinkPath.
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect Go-cache path: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("go-cache path must not be a symlink: %s", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("go-cache path is not a directory: %s", path)
	}
	return nil
}

func pathsOverlap(first, second string) bool {
	return pathContains(first, second) || pathContains(second, first)
}

func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && !startsWithParent(rel)
}

func startsWithParent(rel string) bool {
	return len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)
}
