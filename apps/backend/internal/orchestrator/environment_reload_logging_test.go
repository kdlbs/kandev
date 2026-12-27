package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
)

// A reload failure can carry helper error text that echoes a value or a
// secret identifier; the result, events, and logs keep only codes and keys.
func TestEnvironmentReloadFailureKeepsValuesAndSecretIDsPrivate(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code string
		key  string
	}{
		{
			name: "restart failure",
			err:  fmt.Errorf("configure rejected NPM_TOKEN=sentinel-value-7c1 for secret sec-9f2: %w", agentruntime.ErrEnvironmentReloadRestartFailed),
			code: EnvironmentReloadCodeRestartFailed,
		},
		{
			name: "unavailable secret",
			err:  fmt.Errorf("secret sec-9f2 sentinel-value-7c1: %w", &runtimeenv.SecretError{Key: "NPM_TOKEN", Origin: "repository"}),
			code: EnvironmentReloadCodeSecretUnavailable, key: "NPM_TOKEN",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnvironmentReloadFixture(t)
			log, observed := observingTestLogger(t)
			f.svc.logger = log
			f.agents.err = tc.err

			err := f.svc.RequestEnvironmentReload(context.Background(), "session1", "execution1")

			requireReloadCode(t, err, tc.code)
			if reloadErr := err.(*EnvironmentReloadError); reloadErr.Key != tc.key {
				t.Fatalf("failure key = %q, want %q", reloadErr.Key, tc.key)
			}
			captured := []string{err.Error()}
			for _, recorded := range f.events.events {
				payload, _ := json.Marshal(recorded.event.Data)
				captured = append(captured, string(payload))
			}
			logged := false
			for _, entry := range observed.All() {
				logged = logged || entry.Message == "environment reload failed"
				fields, _ := json.Marshal(entry.ContextMap())
				captured = append(captured, entry.Message+" "+string(fields))
			}
			if !logged {
				t.Fatal("the reload failure was not logged")
			}
			for _, text := range captured {
				if strings.Contains(text, "sentinel-value-7c1") || strings.Contains(text, "sec-9f2") {
					t.Fatalf("reload output exposes a value or secret ID: %s", text)
				}
			}
		})
	}
}
