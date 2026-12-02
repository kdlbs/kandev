package backendapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// tierResetProvider marks a budget whose reset follows the provider's own
// reported window instead of a local calendar rule.
const tierResetProvider = "provider"

// tierLimitStore persists owner and learned account limits.
type tierLimitStore interface {
	LoadAccountTierConfig(context.Context, string) (agentusage.AccountTierConfig, agentusage.AccountTierConfig, error)
	SaveAccountTierOverrides(context.Context, string, agentusage.AccountTierConfig) error
	SaveAccountTierLearned(context.Context, string, agentusage.AccountTierConfig) error
	CountLimitActiveTurns(context.Context, []string, string) (int64, error)
	GetManualWindowUsageForProfiles(context.Context, []string, time.Time, time.Time) (sqliterepo.ManualWindowUsage, error)
	InsertUsageLimitObservation(context.Context, sqliterepo.UsageLimitObservation) error
	ListUsageLimitObservationsSince(context.Context, time.Time) ([]sqliterepo.UsageLimitObservation, error)
}

// subcentsPerDollar converts recorded cost subcents into dollars.
const subcentsPerDollar = 10000.0

// providerTierLimitService resolves each concrete profile to its provider
// account and billing tier and merges catalog defaults, learned values and
// owner overrides for that account.
type providerTierLimitService struct {
	store      tierLimitStore
	usage      *usageProviderAdapter
	learningMu sync.Mutex
	requests   requestLimitObservations
}

// tierLimitContext is one profile's account, tier and effective limits.
type tierLimitContext struct {
	profile             *settingsmodels.AgentProfile
	provider            string
	key                 string
	identity            accountIdentity
	tier                agentusage.BillingTier
	owner, learned      agentusage.AccountTierConfig
	observed            *agentusage.ProviderUsage
	modelClass          agentusage.ModelClass
	defaults, effective agentusage.TierLimits
	// ids are the profiles of the same account and tier, which share its
	// allowance.
	ids []string
}

var billingTiers = []agentusage.BillingTier{agentusage.TierFree, agentusage.TierSubscription, agentusage.TierPaid}

func newProviderTierLimitService(usage *usageProviderAdapter, store tierLimitStore) *providerTierLimitService {
	return &providerTierLimitService{store: store, usage: usage}
}

func (s *providerTierLimitService) contextFor(ctx context.Context, id string) (tierLimitContext, error) {
	var c tierLimitContext
	profile, agentType, ok := s.usage.loadProfile(ctx, id)
	if !ok || profile == nil {
		return c, fmt.Errorf("profile unavailable")
	}
	bound, ok := s.usage.bindingFor(profile, agentType)
	if !ok {
		return c, fmt.Errorf("account unavailable")
	}
	c.profile = profile
	c.key = bound.accountKey
	c.identity = accountIdentityFor(c.key)
	c.provider = dynamicruntime.ProviderOf(profile.Model)
	if c.provider == "" {
		c.provider = strings.SplitN(c.key, ":", 2)[0]
	}
	var err error
	c.owner, c.learned, err = s.store.LoadAccountTierConfig(ctx, c.key)
	if err != nil {
		return c, err
	}
	c.observed, _ = s.usage.GetUsage(ctx, id)
	c.modelClass = modelClassFor(profile.Model, c.observed)
	c.tier = s.effectiveBillingTier(profile, agentType, c.modelClass, bound, c.owner)
	c.defaults = defaultTierLimits(c)
	c.effective = agentusage.MergeTierLimits(agentusage.MergeTierLimits(c.defaults, c.learned.Tiers[c.tier]), c.owner.Tiers[c.tier])
	c.ids = s.accountTierProfiles(ctx, c)
	return c, nil
}

// accountTierProfiles lists the profiles bound to the same account and tier.
func (s *providerTierLimitService) accountTierProfiles(ctx context.Context, c tierLimitContext) []string {
	profiles, err := s.usage.boundProfiles(ctx)
	if err != nil {
		return []string{c.profile.ID}
	}
	var result []string
	for _, bound := range profiles {
		if bound.binding.accountKey != c.key {
			continue
		}
		if bound.profile.ID == c.profile.ID {
			result = append(result, bound.profile.ID)
			continue
		}
		observed, _ := s.usage.GetUsage(ctx, bound.profile.ID)
		class := modelClassFor(bound.profile.Model, observed)
		if s.effectiveBillingTier(bound.profile, bound.agentType, class, bound.binding, c.owner) == c.tier {
			result = append(result, bound.profile.ID)
		}
	}
	if len(result) == 0 {
		return []string{c.profile.ID}
	}
	return result
}

// Check reports the first exhausted configured allowance of one profile's
// account and tier, excluding the session that is starting its next turn.
// An error means the allowance is unknown.
func (s *providerTierLimitService) Check(ctx context.Context, id, exclude string, now time.Time) (agentusage.LimitAdmission, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := s.contextFor(ctx, id)
	if err != nil {
		return agentusage.LimitAdmission{}, err
	}
	used, err := s.readUsage(ctx, c, exclude, now)
	if err != nil {
		if errors.Is(err, errModelAttributionUnavailable) {
			if admission := provenAccountLimit(c.effective, used, now); admission.Reason != "" {
				return admission, nil
			}
		}
		return agentusage.LimitAdmission{}, err
	}
	effective := c.effective
	effective.Windows = applicableBudgets(c.effective.Windows, c.profile.Model, c.tier, c.modelClass)
	if admission := agentusage.EvaluateTierLimits(effective, used, now); admission.Reason != "" {
		return admission, nil
	}
	return agentusage.EvaluateScopeLimits(c.effective.Scopes, c.profile.Model, used, now), nil
}

// applicableBudgets keeps account-wide budgets and the model-class windows that
// cover this profile's model, so one class window cannot block another.
func applicableBudgets(budgets []agentusage.LimitBudget, model string, tier agentusage.BillingTier, modelClass agentusage.ModelClass) []agentusage.LimitBudget {
	if len(budgets) == 0 {
		return budgets
	}
	free := tier == agentusage.TierFree || dynamicruntime.IsFreeModel(model) || modelClass == agentusage.ModelClassFree
	premium := modelClass == agentusage.ModelClassPremium
	applicable := make([]agentusage.LimitBudget, 0, len(budgets))
	for _, budget := range budgets {
		switch budget.Scope {
		case string(agentusage.WindowScopeFreeModels):
			if free {
				applicable = append(applicable, budget)
			}
		case string(agentusage.WindowScopePremiumModels):
			if premium {
				applicable = append(applicable, budget)
			}
		case string(agentusage.WindowScopePaidModels):
			if !free && !premium {
				applicable = append(applicable, budget)
			}
		default:
			applicable = append(applicable, budget)
		}
	}
	return applicable
}

// modelClassFor classifies a model from the catalog, its name and the plan
// the provider reports.
func modelClassFor(model string, observed *agentusage.ProviderUsage) agentusage.ModelClass {
	if free, known := agentusage.CatalogFreeModel(model); known && free {
		return agentusage.ModelClassFree
	}
	if dynamicruntime.IsFreeModel(model) || (observed != nil && strings.EqualFold(observed.Plan, "free")) {
		return agentusage.ModelClassFree
	}
	return agentusage.ModelClassUnknown
}

func (s *providerTierLimitService) effectiveBillingTier(p *settingsmodels.AgentProfile, agentType string, class agentusage.ModelClass, bound usageBinding, owner agentusage.AccountTierConfig) agentusage.BillingTier {
	if override := owner.ProfileTiers[p.ID]; validBillingTier(override) {
		return override
	}
	if credentials, ok := bound.client.(interface{ HasSubscriptionCredentials() bool }); ok &&
		!credentials.HasSubscriptionCredentials() && p.BillingType == "" && p.ProviderKind == "" {
		// A Claude or Codex profile without a subscription login runs on an
		// API key, which is paid usage.
		return agentusage.TierPaid
	}
	return inferBillingTier(p, agentType, class)
}

func defaultTierLimits(c tierLimitContext) agentusage.TierLimits {
	purchased := c.owner.PurchasedCredits != nil && *c.owner.PurchasedCredits
	plan := ""
	if c.observed != nil {
		plan = c.observed.Plan
		if counter := c.observed.FreeModelDailyRequests; counter != nil && counter.Limit >= 1000 {
			purchased = true
		}
	}
	if c.provider == accountPrefixOpenCodeGo {
		plan = c.owner.SubscriptionPlan
	}
	defaults := agentusage.DefaultTierLimits(c.provider, c.tier, plan, purchased)
	if c.tier == agentusage.TierFree && c.observed != nil && c.observed.FreeModelDailyRequests != nil {
		v := c.observed.FreeModelDailyRequests.Limit
		defaults.RequestsPerDay = &v
		defaults.Provenance = withProvenance(defaults.Provenance, "requests_per_day", agentusage.ProvenanceProvider)
	}
	if c.tier == agentusage.TierSubscription {
		defaults.Windows = appendProviderBudgets(defaults.Windows, c.observed)
	}
	return defaults
}

func withProvenance(labels map[string]string, field, provenance string) map[string]string {
	result := make(map[string]string, len(labels)+1)
	for key, value := range labels {
		result[key] = value
	}
	result[field] = provenance
	return result
}

func inferBillingTier(profile *settingsmodels.AgentProfile, agentType string, class agentusage.ModelClass) agentusage.BillingTier {
	if class == agentusage.ModelClassFree {
		return agentusage.TierFree
	}
	if dynamicruntime.ProviderOf(profile.Model) == accountPrefixOpenCodeGo {
		return agentusage.TierSubscription
	}
	if profile.BillingType == string(agentusage.BillingTypeSubscription) {
		return agentusage.TierSubscription
	}
	if profile.ProviderKind != "" || profile.BillingType == string(agentusage.BillingTypeAPIKey) {
		return agentusage.TierPaid
	}
	switch agentType {
	case claudeACPAgentID, codexACPAgentID, codexAppServerAgentID, antigravityAgentID:
		return agentusage.TierSubscription
	}
	if strings.Contains(agentType, "gemini") {
		return agentusage.TierSubscription
	}
	return agentusage.TierPaid
}

func validBillingTier(tier agentusage.BillingTier) bool {
	return tier == agentusage.TierFree || tier == agentusage.TierSubscription || tier == agentusage.TierPaid
}

// appendProviderBudgets adds a 100% budget for each window the provider
// reports, so an exhausted provider window is a subscription budget.
func appendProviderBudgets(budgets []agentusage.LimitBudget, observed *agentusage.ProviderUsage) []agentusage.LimitBudget {
	if observed == nil {
		return budgets
	}
	for _, w := range observed.Windows {
		period := providerWindowPeriod(w)
		if period == "" {
			continue
		}
		found := false
		for _, b := range budgets {
			if b.Window == period && b.Scope == string(w.Scope) {
				found = true
			}
		}
		if found {
			continue
		}
		v := 100.0
		b := agentusage.LimitBudget{Window: period, Unit: "percent", Value: &v, Reset: tierResetProvider, Scope: string(w.Scope)}
		if !w.ResetAt.IsZero() {
			at := w.ResetAt
			b.ResetAt = &at
		}
		budgets = append(budgets, b)
	}
	return budgets
}

func providerWindowPeriod(w agentusage.UtilizationWindow) string {
	label := strings.ToLower(w.Label)
	switch {
	case strings.Contains(label, "month") || w.DurationSeconds >= 27*24*3600:
		return "month"
	case strings.Contains(label, "week") || strings.Contains(label, "7-day") || w.DurationSeconds >= 7*24*3600:
		return "week"
	case strings.Contains(label, "5-hour") || strings.Contains(label, "five_hour") || w.DurationSeconds == 5*3600:
		return "5h"
	case strings.Contains(label, "day") || w.DurationSeconds == 24*3600:
		return "day"
	}
	return ""
}

// ListAccounts groups bound profiles by provider account and returns each
// account's per-tier defaults, learned values, owner overrides and effective
// limits. Credential paths never leave the backend.
func (s *providerTierLimitService) ListAccounts(ctx context.Context) (map[string][]controller.ProviderAccountLimitDTO, error) {
	profiles, err := s.usage.boundProfiles(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]controller.ProviderAccountLimitDTO)
	byKey := make(map[string]*controller.ProviderAccountLimitDTO)
	providers := make(map[string]string)
	order := make([]string, 0, len(profiles))
	for _, bound := range profiles {
		c, err := s.contextFor(ctx, bound.profile.ID)
		if err != nil {
			continue
		}
		account := byKey[c.key]
		if account == nil {
			account = &controller.ProviderAccountLimitDTO{AccountID: c.identity.ID, AccountKind: c.identity.Kind, Overrides: c.owner, Tiers: make(map[agentusage.BillingTier]controller.ProviderTierLimitDTO)}
			byKey[c.key] = account
			providers[c.key] = c.provider
			order = append(order, c.key)
		}
		account.Profiles = append(account.Profiles, controller.ProviderTierProfileDTO{ID: c.profile.ID, Name: c.profile.Name, Tier: c.tier, Model: agentusage.ScopeModelID(c.profile.Model)})
		used, _ := s.readUsage(ctx, c, "", time.Now())
		account.Tiers[c.tier] = controller.ProviderTierLimitDTO{Defaults: c.defaults, Learned: c.learned.Tiers[c.tier], Override: c.owner.Tiers[c.tier], Effective: c.effective, Usage: used}
		for _, tier := range billingTiers {
			if _, ok := account.Tiers[tier]; ok {
				continue
			}
			defaults := agentusage.DefaultTierLimits(c.provider, tier, "", c.owner.PurchasedCredits != nil && *c.owner.PurchasedCredits)
			effective := agentusage.MergeTierLimits(agentusage.MergeTierLimits(defaults, c.learned.Tiers[tier]), c.owner.Tiers[tier])
			account.Tiers[tier] = controller.ProviderTierLimitDTO{Defaults: defaults, Learned: c.learned.Tiers[tier], Override: c.owner.Tiers[tier], Effective: effective}
		}
	}
	for _, key := range order {
		result[providers[key]] = append(result[providers[key]], *byKey[key])
	}
	return result, nil
}

// UpdateAccount validates and stores the owner overrides of one account.
// Profile tier overrides must name profiles bound to that account.
func (s *providerTierLimitService) UpdateAccount(ctx context.Context, provider, id string, config agentusage.AccountTierConfig) error {
	profiles, err := s.usage.boundProfiles(ctx)
	if err != nil {
		return err
	}
	for tier, limits := range config.Tiers {
		if !validBillingTier(tier) {
			return fmt.Errorf("%w: invalid billing tier", controller.ErrInvalidProviderLimit)
		}
		limits = ownerTierLimits(limits)
		if err := agentusage.ValidateTierLimits(limits); err != nil {
			return fmt.Errorf("%w: %v", controller.ErrInvalidProviderLimit, err)
		}
		config.Tiers[tier] = limits
	}
	for _, tier := range config.ProfileTiers {
		if !validBillingTier(tier) {
			return fmt.Errorf("%w: invalid profile tier", controller.ErrInvalidProviderLimit)
		}
	}
	for _, bound := range profiles {
		identity := accountIdentityFor(bound.binding.accountKey)
		p := dynamicruntime.ProviderOf(bound.profile.Model)
		if p == "" {
			p = strings.SplitN(bound.binding.accountKey, ":", 2)[0]
		}
		if identity.ID != id || p != provider {
			continue
		}
		allowed := make(map[string]bool)
		for _, b := range profiles {
			if b.binding.accountKey == bound.binding.accountKey {
				allowed[b.profile.ID] = true
			}
		}
		for profileID := range config.ProfileTiers {
			if !allowed[profileID] {
				return fmt.Errorf("%w: profile is not on this account", controller.ErrInvalidProviderLimit)
			}
		}
		return s.store.SaveAccountTierOverrides(ctx, bound.binding.accountKey, config)
	}
	return fmt.Errorf("%w: account unavailable", controller.ErrInvalidProviderLimit)
}

// ownerTierLimits strips learned markers and provenance from an owner edit so
// an owner value is never mistaken for a learned or catalog value.
func ownerTierLimits(limits agentusage.TierLimits) agentusage.TierLimits {
	limits.Learned = false
	for i := range limits.Windows {
		limits.Windows[i].Learned = false
		limits.Windows[i].WindowEstimated = false
	}
	limits.Scopes = agentusage.OwnerScopes(limits.Scopes)
	limits.Provenance = nil
	return limits
}
