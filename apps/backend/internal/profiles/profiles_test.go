package profiles

import (
	"os"
	"strings"
	"testing"
)

// TestApplyProfile_DefaultsToProd pins the production-safety
// invariant: with no profile-selector env var set, ApplyProfile picks
// prod and optional product surfaces stay off. A regression that flips the
// default would surface here as a failing test, not as an unintended release.
func TestApplyProfile_DefaultsToProd(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	for _, retired := range []string{
		"KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF",
		"KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING",
		"KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT",
		"KANDEV_FEATURES_INTEGRATED_CONTROL",
	} {
		t.Setenv(retired, "")
	}
	defaults, err := FeatureFlagDefaults()
	if err != nil {
		t.Fatalf("FeatureFlagDefaults: %v", err)
	}

	count, env, err := ApplyProfile()
	if err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if env != EnvProd {
		t.Errorf("env = %q, want %q (no selector env vars set)", env, EnvProd)
	}
	// Prod writes every declared feature flag with its shipped default. Derive
	// the count so adding a flag cannot require another hard-coded update here.
	if count != len(defaults) {
		t.Errorf("ApplyProfile wrote %d vars in prod; want %d profile feature defaults", count, len(defaults))
	}
	for shortName, want := range defaults {
		envVar := featurePrefix + strings.ToUpper(shortName)
		if got := os.Getenv(envVar); got != want {
			t.Errorf("%s = %q after prod ApplyProfile; want %q", envVar, got, want)
		}
	}
	if v := os.Getenv("KANDEV_FEATURES_OFFICE"); v != "false" {
		t.Errorf("KANDEV_FEATURES_OFFICE = %q after prod ApplyProfile; want %q", v, "false")
	}
	if v := os.Getenv("KANDEV_FEATURES_AUTH"); v != "false" {
		t.Errorf("KANDEV_FEATURES_AUTH = %q after prod ApplyProfile; want %q", v, "false")
	}
	if v := os.Getenv("KANDEV_FEATURES_NEEDS_YOU_INBOX"); v != "false" {
		t.Errorf("KANDEV_FEATURES_NEEDS_YOU_INBOX = %q after prod ApplyProfile; want %q", v, "false")
	}
	if v := os.Getenv("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING"); v != "true" {
		t.Errorf("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING = %q after prod ApplyProfile; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_USAGE_HISTORY"); v != "true" {
		t.Errorf("KANDEV_FEATURES_USAGE_HISTORY = %q after prod ApplyProfile; want %q", v, "true")
	}
	for _, retired := range []string{
		"KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF",
		"KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING",
		"KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT",
		"KANDEV_FEATURES_INTEGRATED_CONTROL",
	} {
		if v := os.Getenv(retired); v != "" {
			t.Errorf("%s = %q after prod ApplyProfile; want untouched empty", retired, v)
		}
	}
	if _, ok := os.LookupEnv("KANDEV_WEB_TITLE_PREFIX"); ok {
		t.Errorf("KANDEV_WEB_TITLE_PREFIX is set in prod; want it unset")
	}
}

// @covers AC-CANVASES-DEFAULT-AVAILABILITY-001.1
func TestCanvasFeatureFlagIsEnabledInEveryProfile(t *testing.T) {
	for _, profile := range []struct {
		name     string
		selector map[string]string
	}{{
		name: "prod",
	}, {
		name: "dev",
		selector: map[string]string{
			"KANDEV_DEBUG_DEV_MODE": "true",
		},
	}, {
		name: "e2e",
		selector: map[string]string{
			"KANDEV_E2E_MOCK": "true",
		},
	}} {
		t.Run(profile.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for key, value := range profile.selector {
				t.Setenv(key, value)
			}

			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatalf("EnvironmentDefaults: %v", err)
			}
			if got := defaults["KANDEV_FEATURES_CANVASES"]; got != "true" {
				t.Fatalf("KANDEV_FEATURES_CANVASES = %q in %s, want true", got, profile.name)
			}
		})
	}
}

func TestOfficeSessionIdentityIsAbsentFromEveryProfile(t *testing.T) {
	for _, profile := range []struct {
		name     string
		selector map[string]string
	}{{
		name: "prod",
	}, {
		name: "dev",
		selector: map[string]string{
			"KANDEV_DEBUG_DEV_MODE": "true",
		},
	}, {
		name: "e2e",
		selector: map[string]string{
			"KANDEV_E2E_MOCK": "true",
		},
	}} {
		t.Run(profile.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for key, value := range profile.selector {
				t.Setenv(key, value)
			}

			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatalf("EnvironmentDefaults: %v", err)
			}
			if _, exists := defaults["KANDEV_FEATURES_OFFICE_SESSION_IDENTITY"]; exists {
				t.Fatalf("retired KANDEV_FEATURES_OFFICE_SESSION_IDENTITY remains in %s profile", profile.name)
			}
		})
	}
}

func TestLSPBrowserContinuityIsAbsentFromEveryProfile(t *testing.T) {
	for _, profile := range []struct {
		name     string
		selector map[string]string
	}{{
		name: "prod",
	}, {
		name: "dev",
		selector: map[string]string{
			"KANDEV_DEBUG_DEV_MODE": "true",
		},
	}, {
		name: "e2e",
		selector: map[string]string{
			"KANDEV_E2E_MOCK": "true",
		},
	}} {
		t.Run(profile.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for key, value := range profile.selector {
				t.Setenv(key, value)
			}

			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatalf("EnvironmentDefaults: %v", err)
			}
			if _, exists := defaults["KANDEV_FEATURES_LSP_BROWSER_CONTINUITY"]; exists {
				t.Fatalf("retired KANDEV_FEATURES_LSP_BROWSER_CONTINUITY remains in %s profile", profile.name)
			}
		})
	}
}

func TestEnvironmentDefaultsSelectsProfileWithoutMutatingEnvironment(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_FEATURES_OFFICE", "explicit")

	prodBefore, prodPresent := os.LookupEnv("KANDEV_FEATURES_OFFICE")
	prod, err := EnvironmentDefaults()
	if err != nil {
		t.Fatalf("prod EnvironmentDefaults: %v", err)
	}
	if prod["KANDEV_FEATURES_OFFICE"] != "false" {
		t.Fatalf("prod office default = %q, want false", prod["KANDEV_FEATURES_OFFICE"])
	}
	prodAfter, prodAfterPresent := os.LookupEnv("KANDEV_FEATURES_OFFICE")
	if prodPresent != prodAfterPresent || prodBefore != prodAfter {
		t.Fatalf("prod EnvironmentDefaults mutated KANDEV_FEATURES_OFFICE: before=%q/%v after=%q/%v", prodBefore, prodPresent, prodAfter, prodAfterPresent)
	}

	t.Setenv("KANDEV_E2E_MOCK", "true")
	e2e, err := EnvironmentDefaults()
	if err != nil {
		t.Fatalf("e2e EnvironmentDefaults: %v", err)
	}
	if e2e["KANDEV_FEATURES_OFFICE"] != "true" {
		t.Fatalf("e2e office default = %q, want true", e2e["KANDEV_FEATURES_OFFICE"])
	}
	if e2e["KANDEV_PLAN_COALESCE_WINDOW_MS"] != "2000" {
		t.Fatalf("e2e plan coalesce default = %q, want 2000", e2e["KANDEV_PLAN_COALESCE_WINDOW_MS"])
	}
}

// TestApplyProfile_DevUsesDevelopmentDefaults verifies the mixed dev profile.
func TestApplyProfile_DevUsesDevelopmentDefaults(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_DEBUG_DEV_MODE", "true")

	_, env, err := ApplyProfile()
	if err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if env != EnvDev {
		t.Fatalf("env = %q, want %q", env, EnvDev)
	}
	if v := os.Getenv("KANDEV_FEATURES_OFFICE"); v != "true" {
		t.Errorf("KANDEV_FEATURES_OFFICE = %q in dev; want %q", v, "true")
	}
	// Auth is off by default even in dev — it locks the instance behind a
	// login, so it must be an explicit opt-in.
	if v := os.Getenv("KANDEV_FEATURES_AUTH"); v != "false" {
		t.Errorf("KANDEV_FEATURES_AUTH = %q in dev; want %q", v, "false")
	}
	if v := os.Getenv("KANDEV_FEATURES_NEEDS_YOU_INBOX"); v != "true" {
		t.Errorf("KANDEV_FEATURES_NEEDS_YOU_INBOX = %q in dev; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING"); v != "true" {
		t.Errorf("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING = %q in dev; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_USAGE_HISTORY"); v != "true" {
		t.Errorf("KANDEV_FEATURES_USAGE_HISTORY = %q in dev; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_WEB_TITLE_PREFIX"); v != "Dev" {
		t.Errorf("KANDEV_WEB_TITLE_PREFIX = %q in dev; want %q", v, "Dev")
	}
}

func TestApplyProfile_PprofDebugKeepsProductionProfile(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_DEBUG_PPROF_ENABLED", "true")

	_, env, err := ApplyProfile()
	if err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if env != EnvProd {
		t.Fatalf("env = %q with pprof-only debug; want %q", env, EnvProd)
	}
	if v := os.Getenv("KANDEV_FEATURES_OFFICE"); v != "false" {
		t.Errorf("KANDEV_FEATURES_OFFICE = %q with pprof-only debug; want %q", v, "false")
	}
	if _, ok := os.LookupEnv("KANDEV_WEB_TITLE_PREFIX"); ok {
		t.Error("KANDEV_WEB_TITLE_PREFIX was set by the production profile; want it unset")
	}
}

func TestApplyProfile_ExplicitTitlePrefixWinsInDev(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_DEBUG_DEV_MODE", "true")
	t.Setenv("KANDEV_WEB_TITLE_PREFIX", "Custom")

	if _, _, err := ApplyProfile(); err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if v := os.Getenv("KANDEV_WEB_TITLE_PREFIX"); v != "Custom" {
		t.Errorf("ApplyProfile overwrote explicit title prefix: got %q; want %q", v, "Custom")
	}
}

// TestApplyProfile_E2EWinsOverDev checks the documented detection
// precedence: when both selectors are set (e2e harness on a developer
// laptop), e2e takes priority because e2e fixtures are stricter (mock
// agent only, test harness routes, auto-approve permissions).
func TestApplyProfile_E2EWinsOverDev(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_DEBUG_DEV_MODE", "true")
	t.Setenv("KANDEV_E2E_MOCK", "true")

	_, env, err := ApplyProfile()
	if err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if env != EnvE2E {
		t.Fatalf("env = %q with both selectors set; want %q", env, EnvE2E)
	}
	if v := os.Getenv("KANDEV_MOCK_AGENT"); v != "only" {
		t.Errorf("KANDEV_MOCK_AGENT = %q in e2e; want %q (e2e isolates to mock-agent)", v, "only")
	}
	if v := os.Getenv("AGENTCTL_AUTO_APPROVE_PERMISSIONS"); v != "true" {
		t.Errorf("AGENTCTL_AUTO_APPROVE_PERMISSIONS = %q in e2e; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_NEEDS_YOU_INBOX"); v != "true" {
		t.Errorf("KANDEV_FEATURES_NEEDS_YOU_INBOX = %q in e2e; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING"); v != "true" {
		t.Errorf("KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING = %q in e2e; want %q", v, "true")
	}
	if v := os.Getenv("KANDEV_FEATURES_USAGE_HISTORY"); v != "true" {
		t.Errorf("KANDEV_FEATURES_USAGE_HISTORY = %q in e2e; want %q", v, "true")
	}
	if _, ok := os.LookupEnv("KANDEV_WEB_TITLE_PREFIX"); ok {
		t.Errorf("KANDEV_WEB_TITLE_PREFIX is set in e2e; want it unset")
	}
}

// TestApplyProfile_ExistingEnvWins is the precedence guarantee that
// makes per-spec overrides work: if a launcher or spec already set a
// var, ApplyProfile must not overwrite it. Without this, an e2e spec
// like permission-approval.spec.ts couldn't set
// AGENTCTL_AUTO_APPROVE_PERMISSIONS=false to exercise the real flow.
func TestApplyProfile_ExistingEnvWins(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_E2E_MOCK", "true")
	// Spec opts out of auto-approve before the backend starts.
	t.Setenv("AGENTCTL_AUTO_APPROVE_PERMISSIONS", "false")

	if _, _, err := ApplyProfile(); err != nil {
		t.Fatalf("ApplyProfile: %v", err)
	}
	if v := os.Getenv("AGENTCTL_AUTO_APPROVE_PERMISSIONS"); v != "false" {
		t.Errorf("ApplyProfile clobbered an already-set var: AGENTCTL_AUTO_APPROVE_PERMISSIONS = %q; want %q", v, "false")
	}
}

// TestApplyProfile_Idempotent calls ApplyProfile twice and verifies
// the second call writes nothing. Documents that startup retries (or
// surprising double-init paths) are safe.
func TestApplyProfile_Idempotent(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	t.Setenv("KANDEV_DEBUG_DEV_MODE", "true")

	if _, _, err := ApplyProfile(); err != nil {
		t.Fatalf("first ApplyProfile: %v", err)
	}
	count, _, err := ApplyProfile()
	if err != nil {
		t.Fatalf("second ApplyProfile: %v", err)
	}
	if count != 0 {
		t.Errorf("second ApplyProfile wrote %d vars; want 0 (idempotency broken)", count)
	}
}

// TestFeatureFlagDefaults_LowercasesShortName verifies the mapping
// from env-var-style keys (KANDEV_FEATURES_OFFICE) to Viper-style
// short names (office). The config package depends on this exact
// transform for SetDefault to land on the right key.
func TestFeatureFlagDefaults_LowercasesShortName(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)
	defaults, err := FeatureFlagDefaults()
	if err != nil {
		t.Fatalf("FeatureFlagDefaults: %v", err)
	}
	if _, ok := defaults["office"]; !ok {
		t.Errorf("FeatureFlagDefaults missing %q key; got %#v", "office", defaults)
	}
	if _, ok := defaults["app_status_bar"]; ok {
		t.Errorf("FeatureFlagDefaults includes retired %q key", "app_status_bar")
	}
	for _, retired := range []string{
		"claude_background_prompt_handoff",
		"claude_mid_turn_steering",
		"provider_keyword_context",
		"integrated_control",
	} {
		if _, ok := defaults[retired]; ok {
			t.Errorf("FeatureFlagDefaults includes retired %q key", retired)
		}
	}
}

func TestShippedProfilesOmitBackgroundWorkFlag(t *testing.T) {
	clearProfileSelectors(t)
	clearProfilesYAMLVars(t)

	for _, selector := range []struct {
		name  string
		env   string
		value string
	}{
		{"prod", "", ""},
		{"dev", "KANDEV_DEBUG_DEV_MODE", "true"},
		{"e2e", "KANDEV_E2E_MOCK", "true"},
	} {
		t.Run(selector.name, func(t *testing.T) {
			if selector.env != "" {
				t.Setenv(selector.env, selector.value)
			}
			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatalf("EnvironmentDefaults: %v", err)
			}
			if _, ok := defaults["KANDEV_FEATURES_AGENT_BACKGROUND_WORK"]; ok {
				t.Fatal("retired background work flag in profile")
			}
		})
	}
}

func TestProfilesYAMLFeatureKeysUseRequiredPrefix(t *testing.T) {
	file, err := parse(profilesYAML)
	if err != nil {
		t.Fatalf("parse profiles YAML: %v", err)
	}
	for envVar := range file["features"] {
		if _, ok := stripFeaturePrefix(envVar); !ok {
			t.Errorf("profiles.yaml feature key %q must start with %q and include a name", envVar, featurePrefix)
		}
	}
}

func TestMarkApplied_OnlyAllowsKnownDerivedEnvVars(t *testing.T) {
	clearAppliedEnvVars(t)

	MarkApplied("KANDEV_DEBUG_AGENT_MESSAGES")
	if !WasApplied("KANDEV_DEBUG_AGENT_MESSAGES") {
		t.Fatal("KANDEV_DEBUG_AGENT_MESSAGES was not marked applied")
	}
	MarkApplied("KANDEV_DEBUG_PPROF_ENABLED")
	if !WasApplied("KANDEV_DEBUG_PPROF_ENABLED") {
		t.Fatal("KANDEV_DEBUG_PPROF_ENABLED was not marked applied")
	}

	MarkApplied("KANDEV_UNRELATED")
	if WasApplied("KANDEV_UNRELATED") {
		t.Fatal("KANDEV_UNRELATED was marked applied")
	}
}

// TestProfilesYAML_ContainsRequiredSections is a smoke test that
// catches a zero-byte or truncated embed — an embed that silently
// picks up an empty file would make every var default to empty,
// which would look like "prod" semantics even in e2e and confuse the
// hell out of whoever debugs it.
func TestProfilesYAML_ContainsRequiredSections(t *testing.T) {
	yaml := string(ProfilesYAML())
	for _, section := range []string{
		"features:",
		"mocks:",
		"debug:",
		"KANDEV_FEATURES_OFFICE:",
		"KANDEV_FEATURES_NEEDS_YOU_INBOX:",
		"KANDEV_WEB_TITLE_PREFIX:",
	} {
		if !strings.Contains(yaml, section) {
			t.Errorf("embedded profiles.yaml missing section/key %q; embed broken or file truncated", section)
		}
	}
	for _, retired := range []string{
		"KANDEV_FEATURES_APP_STATUS_BAR:",
		"KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF:",
		"KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING:",
		"KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT:",
		"KANDEV_FEATURES_INTEGRATED_CONTROL:",
	} {
		if strings.Contains(yaml, retired) {
			t.Errorf("embedded profiles.yaml still declares retired %s", retired)
		}
	}
}

// clearProfileSelectors unsets the env vars DetectEnvironment
// inspects, so a test runs against a clean slate regardless of the
// host shell's settings.
func clearProfileSelectors(t *testing.T) {
	t.Helper()
	for _, n := range []string{"KANDEV_E2E_MOCK", "KANDEV_DEBUG_DEV_MODE", "KANDEV_DEBUG_PPROF_ENABLED"} {
		_ = os.Unsetenv(n)
		t.Cleanup(func() { _ = os.Unsetenv(n) })
	}
}

// clearProfilesYAMLVars unsets every env var ApplyProfile might
// write, so each test starts from a clean baseline. Discovered from
// the YAML itself so it can't drift.
func clearProfilesYAMLVars(t *testing.T) {
	t.Helper()
	names, err := SortedEnvVars()
	if err != nil {
		t.Fatalf("SortedEnvVars: %v", err)
	}
	for _, n := range names {
		name := n
		_ = os.Unsetenv(name)
		t.Cleanup(func() { _ = os.Unsetenv(name) })
	}
}

func clearAppliedEnvVars(t *testing.T) {
	t.Helper()
	appliedEnvVars.Lock()
	previous := appliedEnvVars.names
	appliedEnvVars.names = map[string]bool{}
	appliedEnvVars.Unlock()
	t.Cleanup(func() {
		appliedEnvVars.Lock()
		appliedEnvVars.names = previous
		appliedEnvVars.Unlock()
	})
}

func TestEnvironmentDefaults_CoordinatorPhase2PerProfile(t *testing.T) {
	cases := []struct {
		name     string
		selector map[string]string
		want     string
	}{
		{"prod", nil, "false"},
		{"dev", map[string]string{"KANDEV_DEBUG_DEV_MODE": "true"}, "false"},
		{"e2e", map[string]string{"KANDEV_E2E_MOCK": "true"}, "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for k, v := range tc.selector {
				t.Setenv(k, v)
			}
			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatal(err)
			}
			if got := defaults["KANDEV_FEATURES_COORDINATOR_PHASE2"]; got != tc.want {
				t.Fatalf("KANDEV_FEATURES_COORDINATOR_PHASE2 = %q in %s, want %q", got, tc.name, tc.want)
			}
		})
	}
}

func TestEnvironmentDefaults_CoordinatorPhase3PerProfile(t *testing.T) {
	cases := []struct {
		name     string
		selector map[string]string
		want     string
	}{
		{"prod", nil, "false"},
		{"dev", map[string]string{"KANDEV_DEBUG_DEV_MODE": "true"}, "false"},
		{"e2e", map[string]string{"KANDEV_E2E_MOCK": "true"}, "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for k, v := range tc.selector {
				t.Setenv(k, v)
			}
			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatal(err)
			}
			if got := defaults["KANDEV_FEATURES_COORDINATOR_PHASE3"]; got != tc.want {
				t.Fatalf("KANDEV_FEATURES_COORDINATOR_PHASE3 = %q in %s, want %q", got, tc.name, tc.want)
			}
		})
	}
}

func TestEnvironmentDefaults_CoordinatorPhase31PerProfile(t *testing.T) {
	cases := []struct {
		name     string
		selector map[string]string
		want     string
	}{
		{"prod", nil, "false"},
		{"dev", map[string]string{"KANDEV_DEBUG_DEV_MODE": "true"}, "false"},
		{"e2e", map[string]string{"KANDEV_E2E_MOCK": "true"}, "false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearProfileSelectors(t)
			clearProfilesYAMLVars(t)
			for k, v := range tc.selector {
				t.Setenv(k, v)
			}
			defaults, err := EnvironmentDefaults()
			if err != nil {
				t.Fatal(err)
			}
			if got := defaults["KANDEV_FEATURES_COORDINATOR_PHASE31"]; got != tc.want {
				t.Fatalf("KANDEV_FEATURES_COORDINATOR_PHASE31 = %q in %s, want %q", got, tc.name, tc.want)
			}
		})
	}
}
