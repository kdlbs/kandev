package websocket

import (
	"encoding/json"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
)

type secretRouteRecorder struct {
	enforced   bool
	workspaces []string
	identities []string
	broadcasts int
	payloads   []string
}

func (r *secretRouteRecorder) BroadcastToWorkspaceOrDrop(workspaceID string, msg *ws.Message) {
	r.workspaces = append(r.workspaces, workspaceID)
	r.payloads = append(r.payloads, string(msg.Payload))
}

func (r *secretRouteRecorder) SendToIdentity(userID string, msg *ws.Message) int {
	r.identities = append(r.identities, userID)
	r.payloads = append(r.payloads, string(msg.Payload))
	return 1
}

func (r *secretRouteRecorder) Broadcast(msg *ws.Message) {
	r.broadcasts++
	r.payloads = append(r.payloads, string(msg.Payload))
}

func (r *secretRouteRecorder) workspaceScopeEnforced() bool { return r.enforced }

// The bus may deliver a JSON-decoded payload, so routing reads a map.
func jsonDecoded(t *testing.T, data map[string]interface{}) interface{} {
	t.Helper()
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded interface{}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestSecretChangedRoutesByScope(t *testing.T) {
	cases := []struct {
		name       string
		data       map[string]interface{}
		enforced   bool
		workspaces int
		identities int
		broadcasts int
	}{
		{"workspace secret", map[string]interface{}{"secret_id": "s1", "workspace_id": "ws-1", "actor_user_id": "u1"}, true, 1, 0, 0},
		{"personal workspace secret", map[string]interface{}{"secret_id": "s1", "workspace_id": "ws-1", "actor_user_id": "u1", "personal": true}, true, 0, 1, 0},
		{"personal workspace secret without actor", map[string]interface{}{"secret_id": "s1", "workspace_id": "ws-1", "personal": true}, true, 0, 0, 0},
		{"personal secret under auth", map[string]interface{}{"secret_id": "s1", "actor_user_id": "u1"}, true, 0, 1, 0},
		{"no actor under auth", map[string]interface{}{"secret_id": "s1"}, true, 0, 0, 0},
		{"single-user mode", map[string]interface{}{"secret_id": "s1"}, false, 0, 0, 1},
		{"no secret id", map[string]interface{}{"workspace_id": "ws-1"}, true, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hub := &secretRouteRecorder{enforced: tc.enforced}
			routeSecretChanged(hub, jsonDecoded(t, tc.data), testLogger())
			if len(hub.workspaces) != tc.workspaces || len(hub.identities) != tc.identities || hub.broadcasts != tc.broadcasts {
				t.Fatalf("routes = workspaces %v identities %v broadcasts %d", hub.workspaces, hub.identities, hub.broadcasts)
			}
		})
	}
}

func TestSecretChangedPayloadHoldsOnlyIDs(t *testing.T) {
	hub := &secretRouteRecorder{enforced: true}
	routeSecretChanged(hub, jsonDecoded(t, map[string]interface{}{
		"secret_id": "s1", "workspace_id": "ws-1", "actor_user_id": "u1",
	}), testLogger())
	if len(hub.payloads) != 1 || hub.payloads[0] != `{"secret_id":"s1","workspace_id":"ws-1"}` {
		t.Fatalf("payloads = %v", hub.payloads)
	}
}
