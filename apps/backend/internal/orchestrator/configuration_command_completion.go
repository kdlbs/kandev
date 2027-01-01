package orchestrator

import (
	"context"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type configurationCommandResultContextKey struct{}

type replyDispositionContextKey struct{}

type configurationCommandTurnCompleter interface {
	CompleteTurnWithConfigurationResult(context.Context, string, *streams.ConfigurationCommandResult) error
}

// turnOutcomeCompleter atomically completes a turn with its normalized
// transport outcome. It is optional so existing turn service fakes keep their
// message-only completion path.
type turnOutcomeCompleter interface {
	CompleteTurnWithOutcome(
		context.Context,
		string,
		*streams.ConfigurationCommandResult,
		streams.ReplyDisposition,
	) error
}

func withConfigurationCommandResult(
	ctx context.Context,
	result *streams.ConfigurationCommandResult,
) context.Context {
	if result == nil {
		return ctx
	}
	return context.WithValue(ctx, configurationCommandResultContextKey{}, result)
}

func configurationCommandResultFromContext(ctx context.Context) *streams.ConfigurationCommandResult {
	result, _ := ctx.Value(configurationCommandResultContextKey{}).(*streams.ConfigurationCommandResult)
	return result
}

func withReplyDisposition(
	ctx context.Context,
	disposition streams.ReplyDisposition,
) context.Context {
	if disposition == "" || !disposition.Valid() {
		return ctx
	}
	return context.WithValue(ctx, replyDispositionContextKey{}, disposition)
}

func replyDispositionFromContext(ctx context.Context) streams.ReplyDisposition {
	disposition, _ := ctx.Value(replyDispositionContextKey{}).(streams.ReplyDisposition)
	if !disposition.Valid() {
		return ""
	}
	return disposition
}
