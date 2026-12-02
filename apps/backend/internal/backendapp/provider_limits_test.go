package backendapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	agentregistry "github.com/kandev/kandev/internal/agent/registry"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// limitSettings serves one OpenCode agent and its profiles.
type limitSettings struct {
	settingsstore.Repository
	profiles []*settingsmodels.AgentProfile
}

func (s *limitSettings) GetAgentProfile(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
	for _, p := range s.profiles {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, errors.New("not found")
}
func (s *limitSettings) GetAgent(context.Context, string) (*settingsmodels.Agent, error) {
	return &settingsmodels.Agent{ID: "agent-1", Name: openCodeAgentID}, nil
}
func (s *limitSettings) ListAgents(context.Context) ([]*settingsmodels.Agent, error) {
	return []*settingsmodels.Agent{{ID: "agent-1", Name: openCodeAgentID}}, nil
}
func (s *limitSettings) ListAgentProfiles(context.Context, string) ([]*settingsmodels.AgentProfile, error) {
	return s.profiles, nil
}

// limitStore keeps provider limits and account overrides in memory.
type limitStore struct {
	limits   []dynamicruntime.ProviderLimit
	owner    map[string]agentusage.AccountTierConfig
	learned  map[string]agentusage.AccountTierConfig
	saveKeys []string
}

func (s *limitStore) ListProviderLimits(context.Context) ([]dynamicruntime.ProviderLimit, error) {
	return s.limits, nil
}
func (s *limitStore) SaveProviderLimit(_ context.Context, limit dynamicruntime.ProviderLimit) error {
	s.limits = []dynamicruntime.ProviderLimit{limit}
	return nil
}
func (s *limitStore) LoadAccountTierConfig(_ context.Context, key string) (agentusage.AccountTierConfig, agentusage.AccountTierConfig, error) {
	return s.owner[key], s.learned[key], nil
}
func (s *limitStore) SaveAccountTierOverrides(_ context.Context, key string, config agentusage.AccountTierConfig) error {
	if s.owner == nil {
		s.owner = map[string]agentusage.AccountTierConfig{}
	}
	s.owner[key] = config
	s.saveKeys = append(s.saveKeys, key)
	return nil
}

func (s *limitStore) SaveAccountTierLearned(_ context.Context, key string, config agentusage.AccountTierConfig) error {
	if s.learned == nil {
		s.learned = map[string]agentusage.AccountTierConfig{}
	}
	s.learned[key] = config
	return nil
}
func (s *limitStore) CountLimitActiveTurns(context.Context, []string, string) (int64, error) {
	return 0, nil
}
func (s *limitStore) GetManualWindowUsageForProfiles(context.Context, []string, time.Time, time.Time) (sqliterepo.ManualWindowUsage, error) {
	return sqliterepo.ManualWindowUsage{}, nil
}
func (s *limitStore) InsertUsageLimitObservation(context.Context, sqliterepo.UsageLimitObservation) error {
	return nil
}
func (s *limitStore) ListUsageLimitObservationsSince(context.Context, time.Time) ([]sqliterepo.UsageLimitObservation, error) {
	return nil, nil
}

func newLimitTestService(t *testing.T, store *limitStore, profiles ...*settingsmodels.AgentProfile) *providerLimitService {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for _, key := range []string{"OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT"} {
		t.Setenv(key, "")
	}
	settings := &limitSettings{profiles: profiles}
	usage := newUsageProviderAdapter(settings, agentregistry.NewRegistry(newTestLogger()))
	tiers := newProviderTierLimitService(usage, store)
	usage.tierLimits = tiers
	return newProviderLimitService(store, settings, usage, tiers)
}

func TestProviderLimitsListAccountsWithCatalogDefaultsAndOwnerOverride(t *testing.T) {
	store := &limitStore{}
	svc := newLimitTestService(t, store,
		&settingsmodels.AgentProfile{ID: "zen-free", AgentID: "agent-1", Name: "Zen free", Model: "opencode/nemotron-3-ultra-free", Enabled: true},
		&settingsmodels.AgentProfile{ID: "zen-pickle", AgentID: "agent-1", Name: "Zen pickle", Model: "opencode/big-pickle", Enabled: true},
	)
	providers, err := svc.ListProviderLimits(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || providers[0].Provider != "opencode" || providers[0].ProfileCount != 2 {
		t.Fatalf("providers = %+v", providers)
	}
	accounts := providers[0].Accounts
	if len(accounts) != 1 || accounts[0].AccountID != accountPrefixOpenCodeZen || len(accounts[0].Profiles) != 2 {
		t.Fatalf("accounts = %+v", accounts)
	}
	for _, account := range accounts {
		if strings.Contains(account.AccountID, "auth.json") {
			t.Fatalf("account identity leaked a credential path: %+v", account)
		}
	}
	free := accounts[0].Tiers[agentusage.TierFree]
	if len(free.Defaults.Scopes) == 0 || free.Effective.DailyReset != "00:00 UTC" {
		t.Fatalf("free tier defaults = %+v", free)
	}

	perDay := 42.0
	_, err = svc.UpdateProviderLimit(context.Background(), "opencode", controller.UpdateProviderLimitRequest{
		AccountID: accountPrefixOpenCodeZen,
		AccountLimits: &agentusage.AccountTierConfig{Tiers: map[agentusage.BillingTier]agentusage.TierLimits{
			agentusage.TierFree: {RequestsPerDay: &perDay, Learned: true, Provenance: map[string]string{"requests_per_day": "published"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saveKeys) != 1 || !strings.HasPrefix(store.saveKeys[0], accountPrefixOpenCodeZen+":") {
		t.Fatalf("saved keys = %v", store.saveKeys)
	}
	saved := store.owner[store.saveKeys[0]].Tiers[agentusage.TierFree]
	if saved.Learned || saved.Provenance != nil || *saved.RequestsPerDay != 42 {
		t.Fatalf("an owner edit must not be stored as learned or catalog data: %+v", saved)
	}
	providers, _ = svc.ListProviderLimits(context.Background())
	if got := providers[0].Accounts[0].Tiers[agentusage.TierFree].Effective.RequestsPerDay; got == nil || *got != 42 {
		t.Fatalf("effective daily allowance = %v", got)
	}
}

func TestProviderLimitUpdatesRejectInvalidValues(t *testing.T) {
	store := &limitStore{}
	svc := newLimitTestService(t, store,
		&settingsmodels.AgentProfile{ID: "go", AgentID: "agent-1", Model: "opencode-go/kimi-k2", Enabled: true},
	)
	ctx := context.Background()
	negative := -1.0
	cases := []controller.UpdateProviderLimitRequest{
		{MonthlyResetTimezone: "Mars/Olympus"},
		{AccountID: accountPrefixOpenCodeGo, AccountLimits: &agentusage.AccountTierConfig{Tiers: map[agentusage.BillingTier]agentusage.TierLimits{agentusage.TierSubscription: {RequestsPerMinute: &negative}}}},
		{AccountID: accountPrefixOpenCodeGo, AccountLimits: &agentusage.AccountTierConfig{Tiers: map[agentusage.BillingTier]agentusage.TierLimits{"premium": {}}}},
		{AccountID: accountPrefixOpenCodeGo, AccountLimits: &agentusage.AccountTierConfig{ProfileTiers: map[string]agentusage.BillingTier{"someone-else": agentusage.TierPaid}}},
		{AccountID: "unknown-account", AccountLimits: &agentusage.AccountTierConfig{}},
	}
	for index, request := range cases {
		if _, err := svc.UpdateProviderLimit(ctx, "opencode-go", request); !errors.Is(err, controller.ErrInvalidProviderLimit) {
			t.Fatalf("case %d error = %v, want invalid provider limit", index, err)
		}
	}
	if _, err := svc.UpdateProviderLimit(ctx, "Bad Provider!", controller.UpdateProviderLimitRequest{}); !errors.Is(err, controller.ErrInvalidProviderLimit) {
		t.Fatalf("invalid provider key error = %v", err)
	}
	if len(store.saveKeys) != 0 || len(store.limits) != 0 {
		t.Fatalf("rejected updates were stored: %v %v", store.saveKeys, store.limits)
	}
}

func TestProviderLimitDescribesManualMonthlyResetAndBlock(t *testing.T) {
	store := &limitStore{}
	svc := newLimitTestService(t, store,
		&settingsmodels.AgentProfile{ID: "go", AgentID: "agent-1", Model: "opencode-go/kimi-k2", Enabled: true},
	)
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	reset := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	block := now.Add(2 * time.Hour)
	described, err := svc.UpdateProviderLimit(context.Background(), "opencode-go", controller.UpdateProviderLimitRequest{MonthlyResetAt: &reset, BlockUntil: &block})
	if err != nil {
		t.Fatal(err)
	}
	if !described.ModelScoped || described.BlockUntil == nil || !described.BlockUntil.Equal(block) {
		t.Fatalf("described = %+v", described)
	}
	if described.NextMonthlyReset == nil || !described.NextMonthlyReset.Equal(time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)) || described.NextMonthlyResetSource != "manual" {
		t.Fatalf("next monthly reset = %v (%s)", described.NextMonthlyReset, described.NextMonthlyResetSource)
	}
}

func TestOpenCodeUsageBindingKeepsGoAndZenAccountsSeparate(t *testing.T) {
	path := "/home/user/.local/share/opencode/auth.json"
	zen := openCodeUsageBinding(path, "opencode/big-pickle")
	goPaid := openCodeUsageBinding(path, "opencode-go/kimi-k2")
	goFree := openCodeUsageBinding(path, "opencode-go/some-free")
	router := openCodeUsageBinding(path, "openrouter/x-free")
	if zen.accountKey == goPaid.accountKey || zen.client != nil {
		t.Fatalf("zen = %+v, go = %+v", zen, goPaid)
	}
	if goPaid.client == nil || goFree.client != nil || goFree.accountKey != goPaid.accountKey {
		t.Fatalf("go paid = %+v, go free = %+v", goPaid, goFree)
	}
	if router.client == nil || accountIdentityFor(router.accountKey).ID != accountPrefixOpenRouter {
		t.Fatalf("openrouter = %+v", router)
	}
}

// namedAgentSettings serves profiles of one named agent type.
type namedAgentSettings struct {
	limitSettings
	agentName string
}

func (s *namedAgentSettings) GetAgent(context.Context, string) (*settingsmodels.Agent, error) {
	return &settingsmodels.Agent{ID: "agent-1", Name: s.agentName}, nil
}
func (s *namedAgentSettings) ListAgents(context.Context) ([]*settingsmodels.Agent, error) {
	return []*settingsmodels.Agent{{ID: "agent-1", Name: s.agentName}}, nil
}

func newNamedAgentLimitService(t *testing.T, store *limitStore, agentName string, profiles ...*settingsmodels.AgentProfile) *providerLimitService {
	t.Helper()
	for _, key := range []string{"CODEX_HOME", "OPENAI_API_KEY", "OPENAI_BASE_URL"} {
		t.Setenv(key, "")
	}
	settings := &namedAgentSettings{limitSettings: limitSettings{profiles: profiles}, agentName: agentName}
	usage := newUsageProviderAdapter(settings, agentregistry.NewRegistry(newTestLogger()))
	tiers := newProviderTierLimitService(usage, store)
	usage.tierLimits = tiers
	return newProviderLimitService(store, settings, usage, tiers)
}

func TestProviderLimitCountsProfilesShownUnderTheProviderAccounts(t *testing.T) {
	// A Codex subscription profile's model has no provider prefix, but its
	// account groups it under "openai"; the row count must include it.
	svc := newNamedAgentLimitService(t, &limitStore{}, codexACPAgentID,
		&settingsmodels.AgentProfile{ID: "codex", AgentID: "agent-1", Name: "Codex", Model: "gpt-5", Enabled: true},
	)
	providers, err := svc.ListProviderLimits(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || providers[0].Provider != accountPrefixOpenAI {
		t.Fatalf("providers = %+v", providers)
	}
	if providers[0].ProfileCount != 1 || len(providers[0].Accounts) != 1 || len(providers[0].Accounts[0].Profiles) != 1 {
		t.Fatalf("profile count %d does not match the profiles shown: %+v", providers[0].ProfileCount, providers[0].Accounts)
	}
}

func TestProviderLimitCountsAProfileOnceAcrossModelAndAccount(t *testing.T) {
	svc := newLimitTestService(t, &limitStore{},
		&settingsmodels.AgentProfile{ID: "zen", AgentID: "agent-1", Model: "opencode/big-pickle", Enabled: true},
	)
	providers, err := svc.ListProviderLimits(context.Background())
	if err != nil || len(providers) != 1 || providers[0].ProfileCount != 1 {
		t.Fatalf("providers = %+v, err %v", providers, err)
	}
}

func TestProfileBucketRejectsProviderResetAndBlock(t *testing.T) {
	store := &limitStore{}
	svc := newNamedAgentLimitService(t, store, "custom-agent",
		&settingsmodels.AgentProfile{ID: "auto", AgentID: "agent-1", Name: "Auto", Model: "auto", Enabled: true},
	)
	providers, err := svc.ListProviderLimits(context.Background())
	if err != nil || len(providers) != 1 || providers[0].Provider != accountPrefixProfile || providers[0].ProfileCount != 1 {
		t.Fatalf("providers = %+v, err %v", providers, err)
	}
	block := time.Now().Add(time.Hour)
	if _, err := svc.UpdateProviderLimit(context.Background(), accountPrefixProfile, controller.UpdateProviderLimitRequest{BlockUntil: &block}); !errors.Is(err, controller.ErrInvalidProviderLimit) {
		t.Fatalf("profile bucket block error = %v", err)
	}
	if len(store.limits) != 0 {
		t.Fatalf("rejected block was stored: %+v", store.limits)
	}
}
