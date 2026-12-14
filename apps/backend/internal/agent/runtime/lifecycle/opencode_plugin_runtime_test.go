package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	commonopencodeplugin "github.com/kdlbs/kandev/apps/backend/internal/common/opencodeplugin"
)

func TestOpenCodePluginRuntimeEligibility(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	claude := agents.NewClaudeACP()
	cases := []struct {
		name        string
		agent       agents.Agent
		options     agents.CommandOptions
		enabled     bool
		want        bool
		wantReason  string
		wantSource  string
		wantVersion string
	}{
		{
			name:  "managed minimum",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: commonopencodeplugin.MinimumRuntimeVersion,
			},
			want: true, wantSource: "managed", wantVersion: commonopencodeplugin.MinimumRuntimeVersion,
		},
		{
			name:  "managed later release",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "2.4.2",
			},
			want: true, wantSource: "managed", wantVersion: "2.4.2",
		},
		{
			name:  "managed patch release",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "2.2.1",
			},
			want: true, wantSource: "managed", wantVersion: "2.2.1",
		},
		{
			name:  "native uses the detected version",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				PreferNativeBinary:           true,
				ManagedRuntimeFamily:         managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:         managedruntime.OpenCodeSourceNative,
				ManagedRuntimeVersion:        "2.1.0",
				NativeRuntimeVersion:         "2.4.2",
				NativeRuntimeVersionEvidence: "2.4.2",
			},
			want: true, wantSource: "native", wantVersion: "2.4.2",
		},
		{
			name:  "native selection uses the managed command remotely",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceNative,
				ManagedRuntimeVersion: "2.4.2",
			},
			want: true, wantSource: "native", wantVersion: "2.4.2",
		},
		{
			name:  "native command fallback is not observed evidence",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				PreferNativeBinary:    true,
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceNative,
				ManagedRuntimeVersion: "2.4.2",
				NativeRuntimeVersion:  "2.4.2",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionMissing,
		},
		{
			name:  "native missing detected version does not use the managed pin",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				PreferNativeBinary:    true,
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceNative,
				ManagedRuntimeVersion: "2.4.2",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionMissing,
		},
		{
			name:  "managed below the minimum",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "2.1.9",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionIneligible,
		},
		{
			name:  "managed invalid version",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "2.2",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionIneligible,
		},
		{
			name:  "managed prerelease",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "2.4.2-beta.1",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionIneligible,
		},
		{
			name:  "managed missing version",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily: managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource: managedruntime.OpenCodeSourceManaged,
			},
			wantReason: commonopencodeplugin.ReasonRuntimeVersionMissing,
		},
		{
			name:  "v1 stays legacy",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV1,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: "1.19.4",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeFamilyIneligible,
		},
		{
			name:  "custom source stays legacy",
			agent: openCode, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  "custom",
				ManagedRuntimeVersion: "2.4.2",
			},
			wantReason: commonopencodeplugin.ReasonRuntimeSourceIneligible,
		},
		{
			name:  "flag disabled",
			agent: openCode, enabled: false,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: commonopencodeplugin.MinimumRuntimeVersion,
			},
		},
		{
			name:  "other provider",
			agent: claude, enabled: true,
			options: agents.CommandOptions{
				ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
				ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
				ManagedRuntimeVersion: commonopencodeplugin.MinimumRuntimeVersion,
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			evidence, reason := openCodePluginRuntimeFor(testCase.agent, testCase.options, testCase.enabled)
			require.Equal(t, testCase.wantReason, reason)
			if !testCase.want {
				require.Nil(t, evidence)
				return
			}
			require.NotNil(t, evidence)
			require.Equal(t, "v2", evidence.Family)
			require.Equal(t, testCase.wantSource, evidence.Source)
			require.Equal(t, testCase.wantVersion, evidence.Version)
		})
	}
}
