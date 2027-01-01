package environment

import (
	"context"
	"testing"
)

func TestResolveSkipsUnusedIndexedSecretsAndTracksIncludedPairs(t *testing.T) {
	slot := Definition{Key: "GIT_CONFIG_VALUE_0", WorkspaceSecretSlotID: "slot-0", Origin: OriginExecutorProfile}
	countZero := []Definition{
		{Key: "GIT_CONFIG_COUNT", Literal: "0", Origin: OriginExecutorProfile},
		{Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginExecutorProfile},
		slot,
	}
	calls := 0
	env, _, err := Resolve(context.Background(), countZero, func(context.Context, Definition) (string, error) {
		calls++
		return "secret-value", nil
	})
	if err != nil {
		t.Fatalf("Resolve(count zero) error = %v", err)
	}
	if calls != 0 {
		t.Fatalf("unused indexed secret revealed %d times, want 0", calls)
	}
	if len(env) != 0 {
		t.Fatalf("count zero environment = %v, want empty", env)
	}

	countOne := []Definition{
		{Key: "GIT_CONFIG_COUNT", Literal: "1", Origin: OriginExecutorProfile},
		{Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginExecutorProfile},
		slot,
	}
	env, _, err = Resolve(context.Background(), countOne, func(context.Context, Definition) (string, error) {
		calls++
		return "secret-value", nil
	})
	if err != nil {
		t.Fatalf("Resolve(count one) error = %v", err)
	}
	if calls != 1 || env["GIT_CONFIG_COUNT"] != "1" || env["GIT_CONFIG_VALUE_0"] != "secret-value" {
		t.Fatalf("included indexed secret calls=%d env=%v", calls, env)
	}
}
