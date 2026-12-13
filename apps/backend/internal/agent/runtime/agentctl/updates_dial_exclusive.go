package client

import (
	"context"
	"errors"
)

// ErrUpdatesStreamAlreadyActive reports that an exclusive updates-stream dial
// found a connected stream or another dial in progress on the same client.
var ErrUpdatesStreamAlreadyActive = errors.New("agent updates stream is already connected or being dialed")

type exclusiveUpdatesDialKey struct{}

// WithExclusiveUpdatesDial marks ctx so StreamUpdatesFromWithOwner refuses with
// ErrUpdatesStreamAlreadyActive instead of replacing a connected stream or
// cancelling a pending dial. The check and the dial registration happen under
// one client lock, so two exclusive callers never both dial.
func WithExclusiveUpdatesDial(ctx context.Context) context.Context {
	return context.WithValue(ctx, exclusiveUpdatesDialKey{}, true)
}

func exclusiveUpdatesDial(ctx context.Context) bool {
	exclusive, _ := ctx.Value(exclusiveUpdatesDialKey{}).(bool)
	return exclusive
}
