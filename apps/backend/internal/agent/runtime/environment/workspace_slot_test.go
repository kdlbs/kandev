package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWorkspaceSlotSelection(t *testing.T) {
	for _, scenario := range []struct {
		name, slot, workspace string
		conflict              bool
	}{
		{name: "same slot and workspace", slot: "slot-a", workspace: "ws-a"},
		{name: "different slot", slot: "slot-b", workspace: "ws-a", conflict: true},
		{name: "different workspace", slot: "slot-a", workspace: "ws-b", conflict: true},
		{name: "literal collision", conflict: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			a := Definition{Key: "TOKEN", WorkspaceSecretSlotID: "slot-a", WorkspaceID: "ws-a", Origin: OriginAgentProfile}
			b := Definition{Key: "TOKEN", WorkspaceSecretSlotID: scenario.slot, WorkspaceID: scenario.workspace, Origin: OriginExecutorProfile}
			calls := 0
			reveal := func(_ context.Context, d Definition) (string, error) {
				calls++
				require.Equal(t, "slot-a", d.WorkspaceSecretSlotID)
				require.Equal(t, "ws-a", d.WorkspaceID)
				require.Empty(t, d.SecretID)
				return "workspace-value", nil
			}
			got, _, err := Resolve(t.Context(), []Definition{b, a}, reveal)
			if scenario.conflict {
				var conflict *ConflictError
				require.ErrorAs(t, err, &conflict)
				require.Nil(t, got)
				require.Zero(t, calls)
			} else {
				require.NoError(t, err)
				require.Equal(t, "workspace-value", got["TOKEN"])
				require.Equal(t, 1, calls)
			}
			calls = 0
			available, err := Preflight(t.Context(), []Definition{a, b}, func(ctx context.Context, d Definition) (string, bool, error) {
				_, err := reveal(ctx, d)
				return "", false, err
			})
			if scenario.conflict {
				var conflict *ConflictError
				require.ErrorAs(t, err, &conflict)
				require.Nil(t, available)
				require.Zero(t, calls)
			} else {
				require.NoError(t, err)
				require.True(t, available["TOKEN"])
				require.Equal(t, 1, calls)
			}
		})
	}
}

func TestWorkspaceSlotProviderPrecedence(t *testing.T) {
	for _, slotOrigin := range []string{OriginAgentProfile, OriginExecutorProfile} {
		t.Run(slotOrigin, func(t *testing.T) {
			literalOrigin := OriginAgentProfile
			if slotOrigin == OriginAgentProfile {
				literalOrigin = OriginExecutorProfile
			}
			definitions := []Definition{{Key: "TOKEN", WorkspaceSecretSlotID: "slot", Origin: slotOrigin}, {Key: "TOKEN", Literal: "value", Origin: literalOrigin}}
			filtered := PreferAgentProviderLiterals(definitions, map[string]struct{}{"TOKEN": {}})
			calls := 0
			_, _, err := Resolve(t.Context(), filtered, func(context.Context, Definition) (string, error) { calls++; return "unexpected", nil })
			var conflict *ConflictError
			require.ErrorAs(t, err, &conflict)
			require.Zero(t, calls)
		})
	}
}
