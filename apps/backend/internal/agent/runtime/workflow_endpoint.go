package runtime

import (
	"context"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
)

// WorkflowEndpointUnattachedError reports why a routed prompt has no completion endpoint.
type WorkflowEndpointUnattachedError = lifecycle.WorkflowEndpointUnattachedError

// WithUnpromptedConversationReplacement grants an endpoint bind permission to
// replace a native conversation that never received a prompt. Only a caller
// that commits the new identity before the prompt may grant it.
func WithUnpromptedConversationReplacement(ctx context.Context) context.Context {
	return lifecycle.WithUnpromptedConversationReplacement(ctx)
}
