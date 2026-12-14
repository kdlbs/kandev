package backendapp

import (
	"context"
	"testing"

	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// @covers AC-TASKS-PORTABLE-PROFILE-001.1
func TestAgentProfileResolverExportsOptions(t *testing.T) {
	repos, db := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	profile := createMatcherTestProfile(t, repos, agent, "Codex", "luna", "")
	_, err := db.Exec(`UPDATE agent_profiles SET settings = ? WHERE id = ?`, `{"config_options":{"reasoning_effort":"low"}}`, profile.ID)
	require.NoError(t, err)
	portable := buildAgentProfileResolver(repos)(profile.ID)
	encoded, err := yaml.Marshal(portable)
	require.NoError(t, err)
	require.Contains(t, string(encoded), "reasoning_effort: low")
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.2
func TestAgentProfileLookupDistinguishesOptionsAndReportsAmbiguity(t *testing.T) {
	repos, db := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	low := createMatcherTestProfile(t, repos, agent, "Codex", "luna", "")
	high := createMatcherTestProfile(t, repos, agent, "Codex", "luna", "")
	for id, value := range map[string]string{low.ID: "low", high.ID: "high"} {
		_, err := db.Exec(`UPDATE agent_profiles SET settings = ? WHERE id = ?`, `{"config_options":{"reasoning_effort":"`+value+`"}}`, id)
		require.NoError(t, err)
	}
	lookup := buildAgentProfileLookup(repos)
	options := map[string]string{"reasoning_effort": "low"}
	profile := &wfmodels.AgentProfilePortable{AgentName: "Codex", Model: "luna", ConfigOptions: &options}
	require.Equal(t, wfmodels.ProfileMatch{ID: low.ID}, lookup(profile, ""))
	require.Equal(t, wfmodels.ProfileMatch{ID: low.ID, Reason: "multiple matching profiles"}, lookup(&wfmodels.AgentProfilePortable{AgentName: "Codex", Model: "luna"}, low.ID))
	options["reasoning_effort"] = "missing"
	require.Equal(t, "no matching profile", lookup(profile, low.ID).Reason)
	options["reasoning_effort"] = "low"
	_, err := repos.AgentSettings.UpdateAgentProfileEnabled(context.Background(), low.ID, false)
	require.NoError(t, err)
	require.Equal(t, wfmodels.ProfileMatch{ID: low.ID}, lookup(profile, low.ID))
	require.Equal(t, "no matching profile", lookup(profile, "").Reason)
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestAgentProfileResolverExportsProfileName(t *testing.T) {
	repos, _ := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	profile := createMatcherTestProfile(t, repos, agent, "Codex", "luna", "")
	portable := buildAgentProfileResolver(repos)(profile.ID)
	require.Equal(t, profile.Name, portable.ProfileName)
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.9
func TestAgentProfileLookupDisambiguatesByProfileName(t *testing.T) {
	repos, _ := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	planning := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	coding := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	renameMatcherTestProfile(t, repos, planning.ID, "Planning Route")
	renameMatcherTestProfile(t, repos, coding.ID, "Coding Route")
	lookup := buildAgentProfileLookup(repos)
	named := func(name string) *wfmodels.AgentProfilePortable {
		return &wfmodels.AgentProfilePortable{AgentName: "Dynamic", ProfileName: name}
	}
	require.Equal(t, wfmodels.ProfileMatch{ID: planning.ID}, lookup(named("Planning Route"), ""))
	require.Equal(t, wfmodels.ProfileMatch{ID: coding.ID}, lookup(named("Coding Route"), ""))
	require.Equal(t, "no matching profile", lookup(named("planning route"), "").Reason)
	require.Equal(t, "no matching profile", lookup(named("Renamed Route"), "").Reason)
	require.Equal(t, "multiple matching profiles",
		lookup(&wfmodels.AgentProfilePortable{AgentName: "Dynamic"}, "").Reason)
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.9
func TestAgentProfileLookupKeepsUniquelyNamedDisabledBinding(t *testing.T) {
	repos, _ := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	bound := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	other := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	renameMatcherTestProfile(t, repos, bound.ID, "Planning Route")
	renameMatcherTestProfile(t, repos, other.ID, "Coding Route")
	_, err := repos.AgentSettings.UpdateAgentProfileEnabled(context.Background(), bound.ID, false)
	require.NoError(t, err)
	lookup := buildAgentProfileLookup(repos)
	named := func(name string) *wfmodels.AgentProfilePortable {
		return &wfmodels.AgentProfilePortable{AgentName: "Dynamic", ProfileName: name}
	}
	require.Equal(t, wfmodels.ProfileMatch{ID: bound.ID}, lookup(named("Planning Route"), bound.ID))
	require.Equal(t, "no matching profile", lookup(named("Planning Route"), "").Reason)
	require.Equal(t, "no matching profile", lookup(named("Old Route"), bound.ID).Reason)
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.9
func TestAgentProfileLookupReportsDuplicateProfileNames(t *testing.T) {
	repos, _ := newMatcherTestRepos(t)
	agent := createMatcherTestAgent(t, repos)
	first := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	second := createMatcherTestProfile(t, repos, agent, "Dynamic", "", "")
	renameMatcherTestProfile(t, repos, first.ID, "Shared Route")
	renameMatcherTestProfile(t, repos, second.ID, "Shared Route")
	result := buildAgentProfileLookup(repos)(
		&wfmodels.AgentProfilePortable{AgentName: "Dynamic", ProfileName: "Shared Route"}, "")
	require.Equal(t, "multiple matching profiles", result.Reason)
	require.NotEmpty(t, result.ID)
}

func renameMatcherTestProfile(t *testing.T, repos *Repositories, id, name string) {
	t.Helper()
	profile, err := repos.AgentSettings.GetAgentProfile(context.Background(), id)
	require.NoError(t, err)
	profile.Name = name
	require.NoError(t, repos.AgentSettings.UpdateAgentProfile(context.Background(), profile))
}

func TestAgentProfileLookupReportsReadFailure(t *testing.T) {
	repos, db := newMatcherTestRepos(t)
	require.NoError(t, db.Close())
	result := buildAgentProfileLookup(repos)(&wfmodels.AgentProfilePortable{AgentName: "Codex"}, "")
	require.Equal(t, "profile lookup failed", result.Reason)
	require.Empty(t, result.ID)
}
