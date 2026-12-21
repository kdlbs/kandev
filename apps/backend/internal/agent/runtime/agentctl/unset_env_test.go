package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/opencode"
)

func TestConfigureUnsetEnvRequiresCapability(t *testing.T) {
	for _, tc := range []struct {
		name         string
		capabilities []string
		unset        []string
		wantErr      bool
	}{
		{name: "no removal on old helper", capabilities: []string{"agent-survival.v1"}},
		{name: "removal on old helper", capabilities: []string{"agent-survival.v1"}, unset: []string{"OLD"}, wantErr: true},
		{name: "removal on supported helper", capabilities: []string{types.AgentUnsetEnvCapability}, unset: []string{"OLD"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configured := false
			var sent struct {
				UnsetEnv []string `json:"unset_env"`
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/identity":
					_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": tc.capabilities})
				case "/api/v1/agent/configure":
					configured = true
					require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
					_, _ = w.Write([]byte(`{"success":true}`))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(server.Close)
			err := newHTTPOnlyClient(server.URL).ConfigureAgentRuntimeWithAuthPolicy(
				context.Background(), "agent", nil, nil, "", nil, nil, nil,
				opencode.Runtime{}, launchwrapper.Spec{}, false, "", false, nil, nil, tc.unset...,
			)
			if tc.wantErr {
				require.ErrorContains(t, err, types.AgentUnsetEnvCapability)
				require.False(t, configured, "configure must not run without removal support")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.unset, sent.UnsetEnv)
		})
	}
}
