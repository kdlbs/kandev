package taskmemory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/kandev/kandev/internal/common/logger"
	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
	"go.uber.org/zap"
)

// Environment selects the test profile behavior.
type Environment struct {
	BrowserTest bool
}

// ReadEnvironment resolves the current process profile.
func ReadEnvironment() Environment {
	return Environment{BrowserTest: os.Getenv("KANDEV_E2E_MOCK") == "true"}
}

// Pool owns platform task memory operations.
type Pool interface {
	Availability() commonmemory.Reason
	UsableMemory() (uint64, error)
	ApplyLimit(ctx context.Context, limitBytes uint64) error
	AttachProcess(pid int) error
	ProcessInPool(pid int) bool
	SliceKillCount() (uint64, error)
	SetKillPreference(enabled bool)
}

type platformPool struct{}

func NewPlatformPool() Pool { return platformPool{} }

func (platformPool) Availability() commonmemory.Reason { return commonmemory.Availability() }

func (platformPool) UsableMemory() (uint64, error) { return commonmemory.UsableMemory() }

func (platformPool) ApplyLimit(ctx context.Context, limitBytes uint64) error {
	return commonmemory.ApplyLimit(ctx, limitBytes)
}

func (platformPool) AttachProcess(pid int) error {
	return commonmemory.AttachProcess(context.Background(), pid)
}

func (platformPool) ProcessInPool(pid int) bool { return commonmemory.ProcessInPool(pid) }

func (platformPool) SliceKillCount() (uint64, error) { return commonmemory.SliceKillCount() }

func (platformPool) SetKillPreference(enabled bool) { commonmemory.SetKillPreference(enabled) }

type unavailablePool struct{}

func NewUnavailablePool() Pool { return unavailablePool{} }

func (unavailablePool) Availability() commonmemory.Reason { return commonmemory.ReasonSetupFailed }

func (unavailablePool) UsableMemory() (uint64, error) { return commonmemory.UsableMemory() }

func (unavailablePool) ApplyLimit(context.Context, uint64) error {
	return commonmemory.ErrUnavailable
}

func (unavailablePool) AttachProcess(int) error { return commonmemory.ErrUnavailable }

func (unavailablePool) ProcessInPool(int) bool { return false }

func (unavailablePool) SliceKillCount() (uint64, error) { return 0, commonmemory.ErrUnavailable }

func (unavailablePool) SetKillPreference(bool) {}

// Service stores the task memory setting and keeps the local pool in sync.
type Service struct {
	mu          sync.Mutex
	store       *Store
	pool        Pool
	environment Environment
	logger      *logger.Logger

	settings             Settings
	loaded               bool
	corrupt              bool
	paused               bool
	applyFailure         bool
	applyPending         bool // a change that could not be applied while the pool was unavailable
	helperPID            int
	helperStarted        bool
	startedModeOn        bool
	helperStartAvailable bool
	onChange             func()
}

func NewService(
	store *Store,
	pool Pool,
	environment Environment,
	log *logger.Logger,
) *Service {
	if pool == nil {
		pool = unavailablePool{}
	}
	return &Service{
		store:       store,
		pool:        pool,
		environment: environment,
		logger:      log,
		settings:    DefaultSettings(),
	}
}

// SetOnChange registers a callback for saved-setting changes.
func (s *Service) SetOnChange(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onChange = fn
}

// LoadStartup loads the saved setting and applies its kill preference.
func (s *Service) LoadStartup(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings, corrupt, err := s.readSettingsLocked(ctx)
	if err != nil {
		s.settings = DefaultSettings()
		s.loaded = true
		s.corrupt = false
		s.syncKillPreferenceLocked(DefaultSettings())
		return err
	}
	s.settings = settings
	s.loaded = true
	s.corrupt = corrupt
	s.syncKillPreferenceLocked(settings)
	if corrupt {
		return fmt.Errorf("load task memory settings: %w", ErrInvalidPersisted)
	}
	return nil
}

// StartupLocalConfig returns the local helper task memory contract.
func (s *Service) StartupLocalConfig() commonmemory.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.environment.BrowserTest {
		return commonmemory.Config{}
	}
	if !s.loaded {
		if _, err := s.loadSettingsLocked(context.Background()); err != nil {
			return commonmemory.Config{}
		}
	}
	settings := s.settings
	if s.pool != nil && s.pool.Availability() == commonmemory.ReasonUnsupportedPlatform {
		return commonmemory.Config{}
	}
	if s.paused && (settings.Mode == ModeAutomatic || settings.Mode == ModeCustom) {
		return commonmemory.Config{Mode: commonmemory.ModeCustom, LimitBytes: commonmemory.Unlimited}
	}
	switch settings.Mode {
	case ModeAutomatic:
		return commonmemory.Config{Mode: commonmemory.ModeAutomatic}
	case ModeCustom:
		if settings.CustomGiB > 0 {
			return commonmemory.Config{
				Mode:       commonmemory.ModeCustom,
				LimitBytes: uint64(settings.CustomGiB) * commonmemory.GiB,
			}
		}
	}
	return commonmemory.Config{}
}

// StartupRemoteEnabled returns whether remote helpers receive Automatic mode.
func (s *Service) StartupRemoteEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.environment.BrowserTest {
		return false
	}
	if !s.loaded {
		if _, err := s.loadSettingsLocked(context.Background()); err != nil {
			return false
		}
	}
	return s.settings.Remote
}

// RecordHelperStarted records the local helper process and reapplies a paused
// replacement's effective limit or an adopted helper's saved limit.
func (s *Service) RecordHelperStarted(ctx context.Context, pid int, startedWithModeOn, adopted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.helperPID = pid
	s.helperStarted = true
	s.startedModeOn = startedWithModeOn
	s.helperStartAvailable = false
	if !s.environment.BrowserTest && s.pool != nil {
		s.helperStartAvailable = s.pool.Availability() == ""
	}
	if !s.loaded {
		if _, err := s.loadSettingsLocked(ctx); err != nil {
			return
		}
	}
	if s.environment.BrowserTest || s.pool == nil || pid <= 0 {
		s.applyFailure = false
		s.applyPending = false
		return
	}
	if !s.helperStartAvailable || s.selfInPoolLocked() || !s.pool.ProcessInPool(pid) {
		return
	}
	settings := s.settings
	if !adopted {
		if s.paused {
			s.applyAndRecordLocked(ctx, commonmemory.Unlimited, settings)
			return
		}
		// The join already applied the saved limit.
		s.applyFailure = false
		s.applyPending = false
		return
	}
	usable, err := s.pool.UsableMemory()
	if err != nil {
		s.applyFailure = true
		s.applyPending = true
		return
	}
	s.applyAndRecordLocked(ctx, desiredLimit(settings, s.paused, usable), settings)
}

// AttachProcess moves a backend PTY process into the pool when required.
func (s *Service) AttachProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	s.mu.Lock()
	if !s.loaded {
		if _, err := s.loadSettingsLocked(context.Background()); err != nil {
			s.mu.Unlock()
			return err
		}
	}
	settings := s.settings
	browser := s.environment.BrowserTest
	s.mu.Unlock()
	if browser || settings.Mode == ModeOff || settings.Mode == "" || s.pool == nil {
		return nil
	}
	availability := s.pool.Availability()
	s.mu.Lock()
	state, _ := s.stateLocked(settings, availability, s.paused)
	s.mu.Unlock()
	if state != StateActive && state != StatePaused {
		return nil
	}
	return s.pool.AttachProcess(pid)
}

// Get returns the saved setting and current local state.
func (s *Service) Get(ctx context.Context) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings, err := s.loadSettingsLocked(ctx)
	if err != nil {
		return Response{}, err
	}
	usableBytes, availability := s.probeLocked()
	if s.applyPending {
		_ = s.applyUpdateLocked(ctx, settings, availability, usableBytes, s.paused, true)
	}
	return s.buildResponseLocked(settings, usableBytes, availability, s.paused), nil
}

// Update validates and saves a patch, applies local changes, and returns state.
func (s *Service) Update(ctx context.Context, patch SettingsPatch) (Response, error) {
	s.mu.Lock()
	response, notify, err := s.updateLocked(ctx, patch)
	onChange := s.onChange
	s.mu.Unlock()
	if err != nil {
		return Response{}, err
	}
	if notify && onChange != nil {
		onChange()
	}
	return response, nil
}

func (s *Service) updateLocked(ctx context.Context, patch SettingsPatch) (Response, bool, error) {
	if s.store == nil {
		return Response{}, false, errors.New("task memory settings store unavailable")
	}
	current, corrupt, err := s.readSettingsLocked(ctx)
	if err != nil {
		return Response{}, false, err
	}
	s.settings = current
	s.loaded = true
	s.corrupt = corrupt
	usableBytes, availability := s.probeLocked()
	updated := patch.Apply(current)
	if err := s.validateUpdateLocked(updated, patch, current, usableBytes, availability); err != nil {
		return Response{}, false, err
	}
	newPaused := s.paused
	if patch.Paused != nil {
		newPaused = *patch.Paused
	}
	if updated.Mode == ModeOff {
		newPaused = false
	}
	if patch.HasSavedFields() {
		saved, err := s.saveUpdatedLocked(ctx, updated, corrupt)
		if err != nil {
			return Response{}, false, err
		}
		updated = saved
		s.corrupt = false
	}
	s.settings = updated
	localChanged := current.Mode != updated.Mode || current.CustomGiB != updated.CustomGiB
	pausedChanged := newPaused != s.paused
	s.paused = newPaused
	needsApply := localChanged || pausedChanged || s.applyFailure
	if err := s.applyUpdateLocked(
		ctx, updated, availability, usableBytes, newPaused, needsApply,
	); err != nil {
		return Response{}, false, err
	}
	s.syncKillPreferenceLocked(updated)
	response := s.buildResponseLocked(updated, usableBytes, availability, newPaused)
	return response, patch.HasSavedFields(), nil
}

func (s *Service) saveUpdatedLocked(ctx context.Context, updated Settings, corrupt bool) (Settings, error) {
	if corrupt {
		if err := s.store.Save(ctx, updated); err != nil {
			return Settings{}, err
		}
		return updated, nil
	}
	return s.store.Update(ctx, func(*Settings) (Settings, error) { return updated, nil })
}

func (s *Service) validateUpdateLocked(
	updated Settings,
	patch SettingsPatch,
	current Settings,
	usableBytes uint64,
	availability commonmemory.Reason,
) error {
	if err := validateStoredSettings(updated); err != nil {
		return err
	}
	if availability == commonmemory.ReasonUnsupportedPlatform && updated.Mode != ModeOff {
		return fmt.Errorf("%w: local task memory is unavailable on this platform", ErrValidation)
	}
	if patch.CustomGiB != nil || (patch.Mode != nil && *patch.Mode == ModeCustom) {
		if err := validateCustomGiB(updated.CustomGiB, usableBytes); err != nil {
			return err
		}
	}
	if patch.Paused != nil && *patch.Paused && !s.paused {
		state, _ := s.stateLocked(current, availability, s.paused)
		if state != StateActive {
			return fmt.Errorf("%w: pause requires an active pool", ErrValidation)
		}
	}
	return nil
}

func validateCustomGiB(value int, usableBytes uint64) error {
	maximum := usableBytes / commonmemory.GiB
	if value < 1 || uint64(value) > maximum {
		return fmt.Errorf("%w: custom_gib must be between 1 and %d", ErrValidation, maximum)
	}
	return nil
}

func (s *Service) applyUpdateLocked(
	ctx context.Context,
	settings Settings,
	availability commonmemory.Reason,
	usableBytes uint64,
	paused bool,
	changed bool,
) error {
	if !changed || s.environment.BrowserTest || s.pool == nil || s.selfInPoolLocked() {
		return nil
	}
	if availability != "" {
		s.applyPending = true
		return nil
	}
	limit := desiredLimit(settings, paused, usableBytes)
	if err := s.pool.ApplyLimit(ctx, limit); err != nil {
		s.applyFailure = true
		s.logApplyFailure(settings, limit, err)
		return nil
	}
	s.applyFailure = false
	s.applyPending = false
	return nil
}

func desiredLimit(settings Settings, paused bool, usableBytes uint64) uint64 {
	if settings.Mode == ModeOff || settings.Mode == "" || paused {
		return commonmemory.Unlimited
	}
	if settings.Mode == ModeAutomatic {
		return commonmemory.AutomaticLimits(usableBytes).MemoryMax
	}
	if settings.Mode == ModeCustom {
		return uint64(settings.CustomGiB) * commonmemory.GiB
	}
	return commonmemory.Unlimited
}

func (s *Service) applyAndRecordLocked(ctx context.Context, limit uint64, settings Settings) {
	if err := s.pool.ApplyLimit(ctx, limit); err != nil {
		s.applyFailure = true
		s.logApplyFailure(settings, limit, err)
		return
	}
	s.applyFailure = false
	s.applyPending = false
}

func (s *Service) logApplyFailure(settings Settings, limit uint64, err error) {
	if s.logger == nil {
		return
	}
	s.logger.Warn("task memory limit change failed",
		zap.String("mode", settings.Mode),
		zap.Uint64("limit_bytes", limit),
		zap.String("reason", string(commonmemory.ReasonSetupFailed)),
		zap.Error(err))
}

func (s *Service) loadSettingsLocked(ctx context.Context) (Settings, error) {
	settings, corrupt, err := s.readSettingsLocked(ctx)
	if err != nil {
		return Settings{}, err
	}
	s.settings = settings
	s.loaded = true
	s.corrupt = corrupt
	return settings, nil
}

func (s *Service) readSettingsLocked(ctx context.Context) (Settings, bool, error) {
	if s.store == nil {
		return Settings{}, false, errors.New("task memory settings store unavailable")
	}
	configured, err := s.store.Load(ctx)
	if err != nil {
		if errors.Is(err, ErrInvalidPersisted) {
			return DefaultSettings(), true, nil
		}
		return Settings{}, false, err
	}
	settings := DefaultSettings()
	if configured != nil {
		settings = *configured
	}
	if settings.Mode == "" {
		settings.Mode = ModeOff
	}
	return settings, false, nil
}

func (s *Service) probeLocked() (uint64, commonmemory.Reason) {
	if s.pool == nil {
		return 0, commonmemory.ReasonSetupFailed
	}
	usable, usableErr := s.pool.UsableMemory()
	if s.environment.BrowserTest {
		return usable, commonmemory.ReasonSetupFailed
	}
	if usableErr != nil {
		return 0, commonmemory.ReasonSetupFailed
	}
	return usable, s.pool.Availability()
}

func (s *Service) buildResponseLocked(
	settings Settings,
	usableBytes uint64,
	availability commonmemory.Reason,
	paused bool,
) Response {
	response := Response{
		Settings:       settings,
		UsableBytes:    usableBytes,
		AutomaticBytes: commonmemory.AutomaticLimits(usableBytes).MemoryMax,
	}
	state, reason := s.stateLocked(settings, availability, paused)
	response.State = state
	response.Reason = reason
	if reason == string(commonmemory.ReasonLingerDisabled) {
		response.EnableCommand = commonmemory.LingerEnableCommand()
	}
	if state == StateActive {
		effective := effectiveLimit(settings, usableBytes)
		response.EffectiveBytes = &effective
	}
	if !s.environment.BrowserTest && s.pool != nil {
		if count, err := s.pool.SliceKillCount(); err == nil {
			response.KillCount = &count
		}
	}
	return response
}

func effectiveLimit(settings Settings, usableBytes uint64) uint64 {
	if settings.Mode == ModeAutomatic {
		return commonmemory.AutomaticLimits(usableBytes).MemoryMax
	}
	return uint64(settings.CustomGiB) * commonmemory.GiB
}

func (s *Service) stateLocked(
	settings Settings,
	availability commonmemory.Reason,
	paused bool,
) (string, string) {
	if s.environment.BrowserTest {
		return browserTestState(settings)
	}
	if availability == commonmemory.ReasonUnsupportedPlatform {
		return StateUnavailable, string(availability)
	}
	if settings.Mode == ModeOff || settings.Mode == "" {
		return s.offStateLocked()
	}
	if s.selfInPoolLocked() {
		return StateInherited, ""
	}
	if availability != "" {
		return StateUnavailable, string(availability)
	}
	if s.applyFailure {
		return StateUnavailable, string(commonmemory.ReasonSetupFailed)
	}
	helperOutside := s.helperOutsideLocked()
	if helperOutside && s.startedModeOn && s.helperStartAvailable {
		return StateUnavailable, string(commonmemory.ReasonSetupFailed)
	}
	if paused {
		return StatePaused, ""
	}
	if helperOutside {
		return StateRestart, ""
	}
	return StateActive, ""
}

func browserTestState(settings Settings) (string, string) {
	if settings.Mode == ModeOff || settings.Mode == "" {
		return StateOff, ""
	}
	return StateUnavailable, string(commonmemory.ReasonSetupFailed)
}

func (s *Service) offStateLocked() (string, string) {
	if s.applyFailure {
		return StateUnavailable, string(commonmemory.ReasonSetupFailed)
	}
	return StateOff, ""
}

func (s *Service) helperOutsideLocked() bool {
	if s.pool == nil || !s.helperStarted || s.helperPID <= 0 {
		return true
	}
	return !s.pool.ProcessInPool(s.helperPID)
}

func (s *Service) selfInPoolLocked() bool {
	return s.pool != nil && s.pool.ProcessInPool(os.Getpid())
}

func (s *Service) syncKillPreferenceLocked(settings Settings) {
	if s.pool == nil {
		return
	}
	enabled := settings.Mode != ModeOff && settings.Mode != "" && !s.environment.BrowserTest
	if enabled && s.pool.Availability() == commonmemory.ReasonUnsupportedPlatform {
		enabled = false
	}
	s.pool.SetKillPreference(enabled)
}
