package environment

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreflightKnownAndDeferredGitValues(t *testing.T) {
	for _, source := range []string{"direct", "slot"} {
		for _, field := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0"} {
			for _, scenario := range []string{"deferred", "known valid", "known invalid"} {
				if field == "GIT_CONFIG_VALUE_0" && scenario == "known invalid" {
					continue
				}
				t.Run(source+"/"+field+"/"+scenario, func(t *testing.T) { testPreflightGitValue(t, source, field, scenario) })
			}
		}
	}
}

func testPreflightGitValue(t *testing.T, source, field, scenario string) {
	t.Helper()
	definitions := []Definition{{Key: "GIT_CONFIG_COUNT", Literal: "1", Origin: OriginAgentProfile}, {Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginAgentProfile}, {Key: "GIT_CONFIG_VALUE_0", Literal: "HTTP/1.1", Origin: OriginAgentProfile}}
	value := ""
	for i := range definitions {
		if definitions[i].Key != field {
			continue
		}
		value = definitions[i].Literal
		if source == "slot" {
			definitions[i].WorkspaceSecretSlotID = "slot"
		} else {
			definitions[i].SecretID = "secret"
		}
		definitions[i].Literal = ""
	}
	if scenario == "known invalid" {
		value = ""
		if field == "GIT_CONFIG_COUNT" {
			value = "invalid-count"
		}
	}
	calls := 0
	checkSource := func(d Definition) {
		calls++
		if source == "slot" {
			require.Equal(t, "slot", d.WorkspaceSecretSlotID)
			require.Empty(t, d.SecretID)
		} else {
			require.Equal(t, "secret", d.SecretID)
		}
	}
	availability, err := Preflight(t.Context(), definitions, func(_ context.Context, d Definition) (string, bool, error) {
		checkSource(d)
		if scenario == "deferred" {
			return "", false, nil
		}
		return value, true, nil
	})
	require.Equal(t, 1, calls)
	if scenario == "known invalid" {
		require.Error(t, err)
		require.Nil(t, availability)
	} else {
		require.NoError(t, err)
		require.True(t, availability[field])
	}
	calls = 0
	got, _, err := Resolve(t.Context(), definitions, func(_ context.Context, d Definition) (string, error) { checkSource(d); return value, nil })
	require.Equal(t, 1, calls)
	if scenario == "known invalid" {
		require.Error(t, err)
		require.Nil(t, got)
	} else {
		require.NoError(t, err)
		require.Equal(t, value, got[field])
	}
}

func TestPreflightSelectionConflictsAndSafeErrors(t *testing.T) {
	a := Definition{Key: "TOKEN", SecretID: "private-id", Origin: OriginAgentProfile}
	b := a
	b.Origin = OriginExecutorProfile
	calls := 0
	check := func(context.Context, Definition) (string, bool, error) { calls++; return "", false, nil }
	availability, err := Preflight(t.Context(), []Definition{a, b}, check)
	require.NoError(t, err)
	require.True(t, availability["TOKEN"])
	require.Equal(t, 1, calls)
	b.SecretID = "other-id"
	calls = 0
	_, err = Preflight(t.Context(), []Definition{a, b}, check)
	var conflict *ConflictError
	require.ErrorAs(t, err, &conflict)
	require.Zero(t, calls)
	_, err = Preflight(t.Context(), []Definition{a, {Key: "GIT_CONFIG_COUNT", Literal: "1", Origin: OriginAgentProfile}}, check)
	require.Error(t, err)
	require.Zero(t, calls)
	_, err = Preflight(t.Context(), []Definition{a}, func(context.Context, Definition) (string, bool, error) {
		return "", false, errors.Join(context.Canceled, errors.New("private-value"))
	})
	require.ErrorIs(t, err, context.Canceled)
	require.False(t, strings.Contains(err.Error(), "private-"))
}
