package backendapp

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
)

// providerLimitStore persists operator-entered provider limit settings.
type providerLimitStore interface {
	ListProviderLimits(ctx context.Context) ([]dynamicruntime.ProviderLimit, error)
	SaveProviderLimit(ctx context.Context, limit dynamicruntime.ProviderLimit) error
}

// providerLimitService implements controller.ProviderLimitService. Providers
// are the prefixes of the models agent profiles launch, plus any provider that
// already has saved settings or a bound account.
type providerLimitService struct {
	tiers    *providerTierLimitService
	store    providerLimitStore
	profiles settingsstore.Repository
	usage    *usageProviderAdapter
	now      func() time.Time
}

// providerUsageReadTimeout bounds one observed-usage read while describing a
// provider, so a slow provider endpoint cannot stall the settings response.
const providerUsageReadTimeout = 5 * time.Second

// minMonthlyWindow tells a monthly usage window from a five-hour or weekly one
// when the provider label is not "monthly".
const minMonthlyWindow = 27 * 24 * time.Hour

var providerKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func newProviderLimitService(store providerLimitStore, profiles settingsstore.Repository, usage *usageProviderAdapter, tiers *providerTierLimitService) *providerLimitService {
	return &providerLimitService{store: store, profiles: profiles, usage: usage, tiers: tiers, now: time.Now}
}

// providerProfile is one local profile that launches a model of a provider.
type providerProfile struct {
	profileID string
	modelID   string
}

// ListProviderLimits implements controller.ProviderLimitService.
func (s *providerLimitService) ListProviderLimits(ctx context.Context) ([]controller.ProviderLimitDTO, error) {
	saved, err := s.store.ListProviderLimits(ctx)
	if err != nil {
		return nil, err
	}
	byProvider := make(map[string]dynamicruntime.ProviderLimit, len(saved))
	for _, limit := range saved {
		byProvider[dynamicruntime.NormalizeProvider(limit.Provider)] = limit
	}
	profiles, err := s.providerProfiles(ctx)
	if err != nil {
		return nil, err
	}
	accounts := map[string][]controller.ProviderAccountLimitDTO{}
	if s.tiers != nil {
		accounts, err = s.tiers.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
	}
	providers := make(map[string]struct{}, len(profiles)+len(byProvider)+len(accounts))
	for provider := range accounts {
		providers[provider] = struct{}{}
	}
	for provider := range profiles {
		providers[provider] = struct{}{}
	}
	for provider := range byProvider {
		providers[provider] = struct{}{}
	}
	names := make([]string, 0, len(providers))
	for provider := range providers {
		names = append(names, provider)
	}
	sort.Strings(names)
	now := s.now()
	result := make([]controller.ProviderLimitDTO, 0, len(names))
	for _, provider := range names {
		limit, hasLimit := byProvider[provider]
		if !hasLimit {
			limit = dynamicruntime.ProviderLimit{Provider: provider}
		}
		entry := s.describe(ctx, limit, hasLimit, profiles[provider], now)
		entry.Accounts = accounts[provider]
		entry.ProfileCount = distinctProfileCount(profiles[provider], entry.Accounts)
		result = append(result, entry)
	}
	return result, nil
}

// UpdateProviderLimit implements controller.ProviderLimitService. A request
// with account limits replaces that account's owner overrides; otherwise it
// replaces the provider's monthly reset and manual block.
func (s *providerLimitService) UpdateProviderLimit(
	ctx context.Context,
	provider string,
	request controller.UpdateProviderLimitRequest,
) (*controller.ProviderLimitDTO, error) {
	provider = dynamicruntime.NormalizeProvider(provider)
	if !providerKeyPattern.MatchString(provider) {
		return nil, fmt.Errorf("%w: provider %q", controller.ErrInvalidProviderLimit, provider)
	}
	if request.AccountID != "" || request.AccountLimits != nil {
		return s.updateAccountLimits(ctx, provider, request)
	}
	limit, err := providerLimitFromRequest(provider, request)
	if err != nil {
		return nil, err
	}
	if provider == accountPrefixProfile {
		// The "profile" bucket holds profiles without a known provider
		// account; a provider monthly reset or block can never apply to it.
		return nil, fmt.Errorf("%w: profiles without a provider account have no provider reset or block", controller.ErrInvalidProviderLimit)
	}
	if err := s.store.SaveProviderLimit(ctx, limit); err != nil {
		return nil, err
	}
	return s.providerEntry(ctx, provider)
}

// providerEntry returns one provider exactly as the list shows it, so an
// update response carries the same accounts and profile count.
func (s *providerLimitService) providerEntry(ctx context.Context, provider string) (*controller.ProviderLimitDTO, error) {
	all, err := s.ListProviderLimits(ctx)
	if err != nil {
		return nil, err
	}
	for _, entry := range all {
		if entry.Provider == provider {
			return &entry, nil
		}
	}
	return nil, controller.ErrInvalidProviderLimit
}

// distinctProfileCount counts the profiles a provider row shows: enabled
// profiles whose model names the provider and the profiles of its accounts,
// such as a Codex subscription profile whose model has no provider prefix.
func distinctProfileCount(profiles []providerProfile, accounts []controller.ProviderAccountLimitDTO) int {
	ids := make(map[string]struct{}, len(profiles))
	for _, profile := range profiles {
		ids[profile.profileID] = struct{}{}
	}
	for _, account := range accounts {
		for _, profile := range account.Profiles {
			ids[profile.ID] = struct{}{}
		}
	}
	return len(ids)
}

func providerLimitFromRequest(provider string, request controller.UpdateProviderLimitRequest) (dynamicruntime.ProviderLimit, error) {
	timezone := strings.TrimSpace(request.MonthlyResetTimezone)
	if timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return dynamicruntime.ProviderLimit{}, fmt.Errorf("%w: unknown timezone %q", controller.ErrInvalidProviderLimit, timezone)
		}
	}
	limit := dynamicruntime.ProviderLimit{
		Provider: provider, MonthlyResetAt: utcTime(request.MonthlyResetAt),
		MonthlyResetTimezone: timezone, BlockUntil: utcTime(request.BlockUntil),
	}
	if limit.MonthlyResetAt == nil {
		limit.MonthlyResetTimezone = ""
	}
	return limit, nil
}

func (s *providerLimitService) describe(
	ctx context.Context,
	limit dynamicruntime.ProviderLimit,
	saved bool,
	profiles []providerProfile,
	now time.Time,
) controller.ProviderLimitDTO {
	provider := dynamicruntime.NormalizeProvider(limit.Provider)
	result := controller.ProviderLimitDTO{
		Provider:             provider,
		ProfileCount:         len(profiles),
		MonthlyResetAt:       utcTime(limit.MonthlyResetAt),
		MonthlyResetTimezone: limit.MonthlyResetTimezone,
		BlockUntil:           utcTime(limit.BlockUntil),
	}
	if saved && !limit.UpdatedAt.IsZero() {
		result.UpdatedAt = utcTime(&limit.UpdatedAt)
	}
	for _, profile := range profiles {
		if dynamicruntime.ModelScoped(profile.modelID) && !dynamicruntime.IsFreeModel(profile.modelID) {
			result.ModelScoped = true
			break
		}
	}
	if sample, ok := paidProfile(profiles); ok {
		windows := s.observedWindows(ctx, sample)
		if reset, ok := observedMonthlyReset(windows, now); ok {
			result.NextMonthlyReset, result.NextMonthlyResetSource = utcTime(&reset), "usage"
		}
		if until, ok := observedExhaustedUntil(windows, now); ok {
			result.ObservedExhaustedUntil = utcTime(&until)
		}
	}
	if result.NextMonthlyReset == nil {
		if reset, ok := limit.NextMonthlyReset(now); ok {
			result.NextMonthlyReset, result.NextMonthlyResetSource = utcTime(&reset), "manual"
		}
	}
	return result
}

// observedWindows returns the provider windows of one profile's own account
// that apply to its model.
func (s *providerLimitService) observedWindows(ctx context.Context, profile providerProfile) []agentusage.UtilizationWindow {
	if s.usage == nil || profile.profileID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, providerUsageReadTimeout)
	defer cancel()
	observed, err := s.usage.GetUsage(ctx, profile.profileID)
	if err != nil || observed == nil {
		return nil
	}
	windows := make([]agentusage.UtilizationWindow, 0, len(observed.Windows))
	for _, window := range observed.Windows {
		if window.ModelID != "" && window.ModelID != profile.modelID {
			continue
		}
		windows = append(windows, window)
	}
	return windows
}

// observedMonthlyReset returns the earliest future reset among monthly usage
// windows.
func observedMonthlyReset(windows []agentusage.UtilizationWindow, now time.Time) (time.Time, bool) {
	var reset time.Time
	for _, window := range windows {
		if !isMonthlyWindow(window) || !window.ResetAt.After(now) {
			continue
		}
		if reset.IsZero() || window.ResetAt.Before(reset) {
			reset = window.ResetAt
		}
	}
	return reset, !reset.IsZero()
}

func isMonthlyWindow(window agentusage.UtilizationWindow) bool {
	if strings.EqualFold(strings.TrimSpace(window.Label), "monthly") {
		return true
	}
	return time.Duration(window.DurationSeconds)*time.Second >= minMonthlyWindow
}

// observedExhaustedUntil reports only provider-reported exhausted windows, so
// the settings response never presents a local estimate as a provider fact.
func observedExhaustedUntil(windows []agentusage.UtilizationWindow, now time.Time) (time.Time, bool) {
	var until time.Time
	for _, window := range windows {
		if !window.Exhausted() || !window.ResetAt.After(now) {
			continue
		}
		if window.ResetAt.After(until) {
			until = window.ResetAt
		}
	}
	return until, !until.IsZero()
}

// providerProfiles groups the enabled local profiles by the provider prefix of
// their model.
func (s *providerLimitService) providerProfiles(ctx context.Context) (map[string][]providerProfile, error) {
	grouped := make(map[string][]providerProfile)
	if s.profiles == nil {
		return grouped, nil
	}
	agents, err := s.profiles.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		profiles, err := s.profiles.ListAgentProfiles(ctx, agent.ID)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			if profile == nil || profile.DeletedAt != nil || !profile.Enabled {
				continue
			}
			model := strings.TrimSpace(profile.Model)
			provider := dynamicruntime.ProviderOf(model)
			if provider == "" {
				continue
			}
			grouped[provider] = append(grouped[provider], providerProfile{profileID: profile.ID, modelID: model})
		}
	}
	return grouped, nil
}

// paidProfile picks a paid-model profile whose usage reading describes the
// provider account.
func paidProfile(profiles []providerProfile) (providerProfile, bool) {
	for _, profile := range profiles {
		if !dynamicruntime.IsFreeModel(profile.modelID) {
			return profile, true
		}
	}
	return providerProfile{}, false
}

func utcTime(value *time.Time) *time.Time {
	if value == nil || value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func (s *providerLimitService) updateAccountLimits(ctx context.Context, provider string, request controller.UpdateProviderLimitRequest) (*controller.ProviderLimitDTO, error) {
	if request.AccountID == "" || request.AccountLimits == nil || s.tiers == nil {
		return nil, controller.ErrInvalidProviderLimit
	}
	if err := s.tiers.UpdateAccount(ctx, provider, request.AccountID, *request.AccountLimits); err != nil {
		return nil, err
	}
	return s.providerEntry(ctx, provider)
}

// providerLimit returns one provider's saved settings.
func (s *providerLimitService) providerLimit(ctx context.Context, provider string) (dynamicruntime.ProviderLimit, bool) {
	if provider == "" {
		return dynamicruntime.ProviderLimit{}, false
	}
	limits, err := s.store.ListProviderLimits(ctx)
	if err != nil {
		return dynamicruntime.ProviderLimit{}, false
	}
	for _, limit := range limits {
		if dynamicruntime.NormalizeProvider(limit.Provider) == provider {
			return limit, true
		}
	}
	return dynamicruntime.ProviderLimit{}, false
}
