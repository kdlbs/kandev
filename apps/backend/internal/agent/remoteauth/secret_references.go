package remoteauth

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SecretReferences indexes direct selected credentials by their delivery slot.
// Protected handles have their own reference and authorization lifecycle.
func SecretReferences(config map[string]string) (map[string]string, error) {
	refs := make(map[string]string)
	raw := strings.TrimSpace(config["remote_auth_secrets"])
	if raw != "" {
		var selected map[string]string
		if err := json.Unmarshal([]byte(raw), &selected); err != nil {
			return nil, fmt.Errorf("invalid remote_auth_secrets")
		}
		for method, id := range selected {
			if strings.TrimSpace(id) != "" {
				refs["remote_auth:"+strings.TrimSpace(method)] = strings.TrimSpace(id)
			}
		}
	}
	bindings, err := ProxyBindingsFromConfig(config)
	if err != nil {
		return nil, err
	}
	for agent, binding := range bindings {
		for _, credential := range binding.Credentials {
			if credential.SecretID == "" {
				continue
			}
			slot, _ := json.Marshal([]string{agent, credential.RouteID, string(credential.AuthKind), credential.WorkspaceID})
			refs["proxy:"+string(slot)] = credential.SecretID
		}
	}
	return refs, nil
}
