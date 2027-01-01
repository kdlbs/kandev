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
		{"workspace-only change", map[string]interface{}{"workspace_id": "ws-1"}, true, 1, 0, 0},
		{"workspace change with actor", map[string]interface{}{"workspace_id": "ws-1", "actor_user_id": "u1"}, true, 1, 0, 0},
		{"personal workspace secret", map[string]interface{}{"workspace_id": "ws-1", "actor_user_id": "u1", "personal": true}, true, 0, 1, 0},
		{"personal workspace secret without actor", map[string]interface{}{"workspace_id": "ws-1", "personal": true}, true, 0, 0, 0},
		{"personal workspace secret single-user", map[string]interface{}{"workspace_id": "ws-1", "personal": true}, false, 0, 0, 1},
		{"personal secret under auth", map[string]interface{}{"actor_user_id": "u1"}, true, 0, 1, 0},
		{"no audience under auth", map[string]interface{}{}, true, 0, 0, 0},
		{"single-user empty payload", map[string]interface{}{}, false, 0, 0, 1},
		{"workspace-less actor single-user", map[string]interface{}{"actor_user_id": "u1"}, false, 0, 1, 0},
		{"malformed workspace id", map[string]interface{}{"workspace_id": 42, "actor_user_id": "u1"}, true, 0, 0, 0},
		{"empty workspace id", map[string]interface{}{"workspace_id": "", "actor_user_id": "u1"}, true, 0, 0, 0},
		{"malformed personal flag", map[string]interface{}{"workspace_id": "ws-1", "personal": "true"}, true, 0, 0, 0},
		{"malformed actor", map[string]interface{}{"actor_user_id": 7}, true, 0, 0, 0},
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

func TestSecretChangedDropsMalformedPayload(t *testing.T) {
	for _, data := range []interface{}{nil, "ws-1", []interface{}{"ws-1"}, map[string]interface{}{"workspace_id": []string{"ws"}}} {
		hub := &secretRouteRecorder{enforced: false}
		routeSecretChanged(hub, data, testLogger())
		if len(hub.workspaces) != 0 || len(hub.identities) != 0 || hub.broadcasts != 0 {
			t.Fatalf("malformed payload %v routed: workspaces %v identities %v broadcasts %d",
				data, hub.workspaces, hub.identities, hub.broadcasts)
		}
	}
}

func TestSecretChangedPayloadHoldsOnlyRedactedWorkspace(t *testing.T) {
	hub := &secretRouteRecorder{enforced: true}
	routeSecretChanged(hub, jsonDecoded(t, map[string]interface{}{
		"workspace_id": "ws-1", "actor_user_id": "u1", "personal": false,
	}), testLogger())
	if len(hub.payloads) != 1 || hub.payloads[0] != `{"workspace_id":"ws-1"}` {
		t.Fatalf("payloads = %v", hub.payloads)
	}
	identityHub := &secretRouteRecorder{enforced: true}
	routeSecretChanged(identityHub, jsonDecoded(t, map[string]interface{}{"actor_user_id": "u1"}), testLogger())
	if len(identityHub.payloads) != 1 || identityHub.payloads[0] != `{}` {
		t.Fatalf("identity payloads = %v", identityHub.payloads)
	}
}
