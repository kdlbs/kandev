package lifecycle

import "context"

type unpromptedReplacementKey struct{}

// WithUnpromptedConversationReplacement permits an endpoint bind to replace a
// native conversation that never received a prompt. Only a caller that can
// commit the new native identity before the prompt may grant it.
func WithUnpromptedConversationReplacement(ctx context.Context) context.Context {
	return context.WithValue(ctx, unpromptedReplacementKey{}, true)
}

// UnpromptedConversationReplacementAllowed reports whether ctx carries that permission.
func UnpromptedConversationReplacementAllowed(ctx context.Context) bool {
	allowed, _ := ctx.Value(unpromptedReplacementKey{}).(bool)
	return allowed
}
