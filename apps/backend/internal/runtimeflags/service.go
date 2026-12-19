package runtimeflags

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/org"
)

var (
	ErrEnvLocked               = errors.New("runtime flag is controlled by environment")
	ErrStoreUnset              = errors.New("runtime flag store is not configured")
	ErrUnknownFlag             = errors.New("unknown runtime flag")
	ErrFlagUnavailable         = errors.New("runtime flag is unavailable on this host")
	ErrCoordinatorLevelKey     = errors.New("coordinator flags are managed as one level; use PUT /api/v1/runtime-flags/coordinator-level")
	ErrInvalidCoordinatorLevel = errors.New("invalid coordinator level")
	ErrBatchStoreUnsupported   = errors.New("runtime flag store does not support atomic override batches")
	ErrSSOControlDenied        = errors.New("runtime flag change requires independent local SSO authority")
	ErrSSOControlUnavailable   = errors.New("SSO authority check unavailable")
)

type Options struct {
	DefaultValues map[string]bool
	RuntimeValues map[string]bool
	EnvValues     map[string]bool
	IsExplicitEnv func(name string) bool
}

type Service struct {
	store             Store
	opts              Options
	ssoControlGuard   func(context.Context, authn.Identity) (bool, bool, error)
	ssoControlTxGuard func(context.Context, *sqlx.Tx, authn.Identity) (bool, bool, error)
}

func NewService(store Store, opts Options) *Service {
	if opts.IsExplicitEnv == nil {
		opts.IsExplicitEnv = func(string) bool { return false }
	}
	return &Service{store: store, opts: opts}
}

func (s *Service) SetSSOControlGuard(guard func(context.Context, authn.Identity) (bool, bool, error)) {
	s.ssoControlGuard = guard
}

func (s *Service) SetSSOControlTxGuard(guard func(context.Context, *sqlx.Tx, authn.Identity) (bool, bool, error)) {
	s.ssoControlTxGuard = guard
}

func (s *Service) ListStates(ctx context.Context) ([]RuntimeFlagState, error) {
	states, _, err := s.Snapshot(ctx)
	return states, err
}

// Snapshot returns the compatibility flag states together with the derived
// single coordinator level. Running and Requested are resolved from separate
// snapshots: the startup values applied to this process and the requested
// persisted/environment values respectively.
func (s *Service) Snapshot(ctx context.Context) ([]RuntimeFlagState, CoordinatorLevelState, error) {
	if s.store == nil {
		return nil, CoordinatorLevelState{}, ErrStoreUnset
	}
	overrides, err := s.store.ListOverrides(ctx)
	if err != nil {
		return nil, CoordinatorLevelState{}, err
	}
	defs := Definitions()
	sort.Slice(defs, func(i, j int) bool { return defs[i].Key < defs[j].Key })
	states := make([]RuntimeFlagState, 0, len(defs))
	for _, def := range defs {
		states = append(states, s.stateFor(def, overrides))
	}
	return states, s.coordinatorLevelState(states, overrides), nil
}

func (s *Service) coordinatorLevelState(states []RuntimeFlagState, overrides map[string]bool) CoordinatorLevelState {
	requestedBits, _, locked, locking := coordinatorBitsFromStates(states)
	var runningBits [4]bool
	for i, key := range coordinatorFlagKeys {
		if value, ok := s.opts.RuntimeValues[key]; ok {
			runningBits[i] = value
			continue
		}
		if reg, ok := registrationByKey(key); ok {
			state := s.stateFor(reg.definition, overrides)
			// Runtime values are absent in small test services; derive the
			// startup bit from the compatibility restart delta when possible.
			if state.RestartRequired && state.RequiresRestartToApply {
				runningBits[i] = !state.EffectiveValue
			} else {
				runningBits[i] = state.EffectiveValue
			}
		}
	}
	state := CoordinatorLevelState{
		Running:        CoordinatorLevelOf(runningBits[0], runningBits[1], runningBits[2], runningBits[3]),
		Requested:      CoordinatorLevelOf(requestedBits[0], requestedBits[1], requestedBits[2], requestedBits[3]),
		EnvLocked:      locked,
		LockingEnvVars: locking,
	}
	state.RequiresRestartToApply = state.Running != state.Requested
	return state
}

func (s *Service) SetOverride(ctx context.Context, key string, value *bool) ([]RuntimeFlagState, CoordinatorLevelState, error) {
	if s.store == nil {
		return nil, CoordinatorLevelState{}, ErrStoreUnset
	}
	def, ok := DefinitionByKey(key)
	if !ok {
		return nil, CoordinatorLevelState{}, fmt.Errorf("%w: %s", ErrUnknownFlag, key)
	}
	if isCoordinatorFlagKey(key) {
		return nil, CoordinatorLevelState{}, ErrCoordinatorLevelKey
	}
	if isAuthBoundaryRuntimeFlag(key) {
		if txStore, ok := s.store.(TransactionalValidatedStore); ok && s.ssoControlTxGuard != nil {
			return s.setAuthBoundaryOverrideTx(ctx, txStore, def, key, value)
		}
		if err := s.checkSSOControlGuard(ctx); err != nil {
			return nil, CoordinatorLevelState{}, err
		}
	}
	if s.isEnvLocked(def) {
		return nil, CoordinatorLevelState{}, ErrEnvLocked
	}
	if value != nil && *value && !s.isAvailable(def) {
		return nil, CoordinatorLevelState{}, ErrFlagUnavailable
	}
	if err := s.store.SetOverrideValidated(ctx, key, value, s.validateFeatureDependencies); err != nil {
		return nil, CoordinatorLevelState{}, err
	}
	return s.Snapshot(ctx)
}

func (s *Service) checkSSOControlGuard(ctx context.Context) error {
	if s.ssoControlGuard == nil {
		return nil
	}
	identity, _ := authn.IdentityFromContext(ctx)
	active, allowed, err := s.ssoControlGuard(ctx, identity)
	if err != nil {
		return errors.Join(ErrSSOControlUnavailable, err)
	}
	if active && !allowed {
		return ErrSSOControlDenied
	}
	return nil
}

func (s *Service) setAuthBoundaryOverrideTx(
	ctx context.Context,
	txStore TransactionalValidatedStore,
	def RuntimeFlagDefinition,
	key string,
	value *bool,
) ([]RuntimeFlagState, CoordinatorLevelState, error) {
	identity, _ := authn.IdentityFromContext(ctx)
	err := txStore.SetOverrideValidatedTx(ctx, key, value, func(tx *sqlx.Tx, overrides map[string]bool) error {
		active, allowed, err := s.ssoControlTxGuard(ctx, tx, identity)
		if err != nil {
			return errors.Join(ErrSSOControlUnavailable, err)
		}
		if active && !allowed {
			return ErrSSOControlDenied
		}
		if s.isEnvLocked(def) {
			return ErrEnvLocked
		}
		if value != nil && *value && !s.isAvailable(def) {
			return ErrFlagUnavailable
		}
		return s.validateFeatureDependencies(overrides)
	})
	if err != nil {
		return nil, CoordinatorLevelState{}, err
	}
	return s.Snapshot(ctx)
}

func isAuthBoundaryRuntimeFlag(key string) bool {
	return key == "features.auth" || key == "features.multiTenancy"
}

// SetCoordinatorLevel writes the canonical compatibility prefix for one
// level (or clears all four rows for explicit nil reset) in one atomic store
// transaction. Stores without OverrideBatchStore fail closed so a level change
// can never leave a partially written compatibility encoding. A constituent
// environment override locks both saving and resetting.
func (s *Service) SetCoordinatorLevel(ctx context.Context, level *CoordinatorLevel) ([]RuntimeFlagState, CoordinatorLevelState, error) {
	if s.store == nil {
		return nil, CoordinatorLevelState{}, ErrStoreUnset
	}
	for _, key := range coordinatorFlagKeys {
		reg, ok := registrationByKey(key)
		if !ok {
			continue
		}
		if s.isEnvLocked(reg.definition) {
			return nil, CoordinatorLevelState{}, ErrEnvLocked
		}
	}
	set := map[string]bool(nil)
	var remove []string
	if level == nil {
		remove = CoordinatorFlagKeys()
	} else {
		parsed, ok := ParseCoordinatorLevel(string(*level))
		if !ok {
			return nil, CoordinatorLevelState{}, fmt.Errorf("%w: %s", ErrInvalidCoordinatorLevel, *level)
		}
		capabilities := CapabilitiesForLevel(parsed)
		bits := [4]bool{capabilities.Coordinator, capabilities.Phase2, capabilities.Phase3, capabilities.Phase31}
		set = make(map[string]bool, len(coordinatorFlagKeys))
		for i, key := range coordinatorFlagKeys {
			set[key] = bits[i]
		}
	}
	batch, ok := s.store.(OverrideBatchStore)
	if !ok {
		return nil, CoordinatorLevelState{}, ErrBatchStoreUnsupported
	}
	if err := batch.ApplyOverrides(ctx, set, remove); err != nil {
		return nil, CoordinatorLevelState{}, err
	}
	return s.Snapshot(ctx)
}

func isCoordinatorFlagKey(key string) bool {
	for _, coordinatorKey := range coordinatorFlagKeys {
		if coordinatorKey == key {
			return true
		}
	}
	return false
}

// validateFeatureDependencies resolves the proposed override set through the
// same state logic reads use, so environment locks, profile defaults and
// persisted overrides keep their documented precedence.
func (s *Service) validateFeatureDependencies(overrides map[string]bool) error {
	authDef, ok := DefinitionByKey("features.auth")
	if !ok {
		return nil
	}
	orgsDef, ok := DefinitionByKey("features.multiTenancy")
	if !ok {
		return nil
	}
	authEnabled := s.stateFor(authDef, overrides).EffectiveValue
	orgsEnabled := s.stateFor(orgsDef, overrides).EffectiveValue
	return org.ValidateStartup(orgsEnabled, authEnabled)
}

func (s *Service) stateFor(def RuntimeFlagDefinition, overrides map[string]bool) RuntimeFlagState {
	defaultValue := s.opts.DefaultValues[def.Key]
	runtimeValue := s.opts.RuntimeValues[def.Key]
	effectiveValue := defaultValue
	source := SourceProfile
	var overrideValue *bool

	if value, ok := overrides[def.Key]; ok {
		v := value
		overrideValue = &v
		effectiveValue = value
		source = SourceOverride
	}
	if value, locked := s.envLockedValue(def, runtimeValue); locked {
		effectiveValue = value
		source = SourceEnv
	}
	if !defaultValue && source == SourceProfile {
		source = SourceDefault
	}

	var availability *RuntimeFlagAvailability
	if def.Available != nil {
		if available, reasonCode := def.Available(); !available {
			// An unavailable flag behaves as disabled whatever its stored
			// value, so an admin override cannot leave a host claiming a
			// capability it cannot honour.
			effectiveValue = false
			availability = &RuntimeFlagAvailability{Available: false, ReasonCode: reasonCode}
		}
	}

	return RuntimeFlagState{
		Key:                    def.Key,
		Kind:                   def.Kind,
		Label:                  def.Label,
		Description:            def.Description,
		Stability:              def.Stability,
		RiskLevel:              def.RiskLevel,
		RiskDescription:        def.RiskDescription,
		EffectiveValue:         effectiveValue,
		DefaultValue:           defaultValue,
		OverrideValue:          overrideValue,
		Source:                 source,
		EnvVar:                 def.EnvVar,
		EnvLocked:              source == SourceEnv,
		RestartRequired:        def.RestartRequired,
		RequiresRestartToApply: def.RestartRequired && effectiveValue != runtimeValue,
		Mutable:                def.Mutable,
		Availability:           availability,
	}
}

func (s *Service) isEnvLocked(def RuntimeFlagDefinition) bool {
	_, locked := s.envLockedValue(def, false)
	return locked
}

func (s *Service) isAvailable(def RuntimeFlagDefinition) bool {
	if def.Available == nil {
		return true
	}
	available, _ := def.Available()
	return available
}

func (s *Service) envLockedValue(def RuntimeFlagDefinition, fallback bool) (bool, bool) {
	if s.opts.IsExplicitEnv(def.EnvVar) {
		return s.envValue(def.EnvVar, fallback), true
	}
	for _, name := range def.ImpliedEnvVars {
		if s.opts.IsExplicitEnv(name) {
			return s.envValue(name, fallback), true
		}
	}
	return fallback, false
}

func (s *Service) envValue(name string, fallback bool) bool {
	if value, ok := s.opts.EnvValues[name]; ok {
		return value
	}
	return fallback
}
