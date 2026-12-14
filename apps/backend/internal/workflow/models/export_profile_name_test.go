package models

import (
	"testing"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestPortableProfileNameRoundTrips(t *testing.T) {
	options := map[string]string{}
	workflow := &taskmodels.Workflow{ID: "wf", Name: "Flow", AgentProfileID: "default"}
	step := &WorkflowStep{ID: "step", Name: "Work", Position: 0, Color: "blue", AgentProfileID: "step"}
	review := &WorkflowStep{
		ID: "review", Name: "Review", Position: 1, Color: "blue",
		Events: StepEvents{OnEnter: []OnEnterAction{{
			Type:   OnEnterRunCodeReview,
			Config: map[string]interface{}{ReviewAgentProfileConfigKey: "review"},
		}}},
	}
	profiles := map[string]*AgentProfilePortable{
		"default": {AgentName: "Dynamic", ProfileName: "Default Route", ConfigOptions: &options},
		"step":    {AgentName: "Dynamic", ProfileName: "Planning Route", ConfigOptions: &options},
		"review":  {AgentName: "Dynamic", ProfileName: "Review Route", ConfigOptions: &options},
	}
	export := BuildWorkflowExport(
		[]*taskmodels.Workflow{workflow},
		map[string][]*WorkflowStep{"wf": {step, review}},
		func(id string) *AgentProfilePortable { return profiles[id] },
	)
	require.NotNil(t, export)

	data, err := yaml.Marshal(export)
	require.NoError(t, err)
	require.Contains(t, string(data), "profile_name: Default Route")
	require.Contains(t, string(data), "profile_name: Planning Route")
	require.Contains(t, string(data), "profile_name: Review Route")

	var decoded WorkflowExport
	require.NoError(t, yaml.Unmarshal(data, &decoded))
	require.NoError(t, decoded.Validate())
	require.Equal(t, "Default Route", decoded.Workflows[0].AgentProfile.ProfileName)
	require.Equal(t, "Planning Route", decoded.Workflows[0].Steps[0].AgentProfile.ProfileName)
	descriptor, err := ParsePortableProfile(
		reviewActionConfig(t, decoded.Workflows[0].Steps[1].Events)[ReviewAgentProfilePortableKey],
	)
	require.NoError(t, err)
	require.Equal(t, "Review Route", descriptor.ProfileName)
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestPortableProfileNameRejectsWhitespaceOnly(t *testing.T) {
	options := map[string]string{}
	export := &WorkflowExport{
		Version: ProfileOptionsExportVersion,
		Type:    ExportType,
		Workflows: []WorkflowPortable{{
			Name: "Flow",
			Steps: []StepPortable{{
				Name:     "Work",
				Position: 0,
				AgentProfile: &AgentProfilePortable{
					AgentName:     "Dynamic",
					ProfileName:   "   ",
					ConfigOptions: &options,
				},
			}},
		}},
	}
	require.ErrorContains(t, export.Validate(), "profile_name")
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestConvertReviewProfileToPortableEmitsProfileName(t *testing.T) {
	events := ConvertReviewProfileToPortable(
		reviewStepEvents(map[string]any{ReviewAgentProfileConfigKey: "profile-local"}),
		func(string) *AgentProfilePortable {
			return &AgentProfilePortable{AgentName: "Dynamic", ProfileName: "Review Route"}
		})

	descriptor, ok := reviewActionConfig(t, events)[ReviewAgentProfilePortableKey].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Review Route", descriptor["profile_name"])
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestConvertReviewProfileToPortableOmitsEmptyProfileName(t *testing.T) {
	events := ConvertReviewProfileToPortable(
		reviewStepEvents(map[string]any{ReviewAgentProfileConfigKey: "profile-local"}),
		func(string) *AgentProfilePortable {
			return &AgentProfilePortable{AgentName: "Codex"}
		})

	descriptor, ok := reviewActionConfig(t, events)[ReviewAgentProfilePortableKey].(map[string]any)
	require.True(t, ok)
	require.NotContains(t, descriptor, "profile_name")
}

// @covers AC-TASKS-PORTABLE-PROFILE-001.8
func TestPortableProfileNameIsOptionalForOlderVersions(t *testing.T) {
	for _, version := range []int{LegacyExportVersion, ExportVersion} {
		export := &WorkflowExport{
			Version: version,
			Type:    ExportType,
			Workflows: []WorkflowPortable{{
				Name: "Flow",
				Steps: []StepPortable{{
					Name:         "Work",
					Position:     0,
					AgentProfile: &AgentProfilePortable{AgentName: "Dynamic", ProfileName: "Planning Route"},
				}},
			}},
		}
		require.NoError(t, export.Validate())
		data, err := yaml.Marshal(export)
		require.NoError(t, err)
		require.Contains(t, string(data), "profile_name: Planning Route")
	}
}
