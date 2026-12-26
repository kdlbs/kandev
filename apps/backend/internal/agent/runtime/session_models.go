package runtime

import "github.com/kandev/kandev/internal/agent/runtime/lifecycle"

type SessionModelsSnapshot = lifecycle.SessionModelsSnapshot

// LoadSessionModelsSnapshot reads provider-derived model state through the runtime boundary.
func LoadSessionModelsSnapshot(raw any) (SessionModelsSnapshot, bool) {
	return lifecycle.LoadSessionModelsSnapshot(raw)
}
