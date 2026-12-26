// Package origin carries trusted, process-local MCP transport attestations.
// Wire payloads cannot create these markers.
package origin

import (
	"context"
	"strconv"

	ws "github.com/kandev/kandev/pkg/websocket"
)

type externalTransportKey struct{}
type internalCallKey struct{}
type deliveryOriginKey struct{}

// DeliveryOrigin identifies the committed delivery-stream position that
// preceded a bridge request. Only the agentctl bridge may attach it.
type DeliveryOrigin struct {
	StreamID string
	Sequence uint64
}

func (o DeliveryOrigin) Valid() bool {
	return o.StreamID != "" && o.Sequence > 0
}

const (
	trustedInternalCallMetadataKey = "kandev_internal_call"
	deliveryStreamIDMetadataKey    = "kandev_delivery_stream_id"
	deliverySequenceMetadataKey    = "kandev_delivery_sequence"
)

// WithTrustedInternalCall marks a server-originated dispatch that is not
// reachable from an MCP client payload.
func WithTrustedInternalCall(ctx context.Context) context.Context {
	return context.WithValue(ctx, internalCallKey{}, true)
}

func IsTrustedInternalCall(ctx context.Context) bool {
	trusted, _ := ctx.Value(internalCallKey{}).(bool)
	return trusted
}

// AttachTrustedInternalCall carries a server-created attestation over the
// agentctl bridge. Only ChannelBackendClient calls this for its own internal
// follow-up requests; inbound MCP tool payloads cannot create it.
func AttachTrustedInternalCall(msg *ws.Message) {
	msg.EnsureMetadata()[trustedInternalCallMetadataKey] = "1"
}

// MessageCarriesTrustedInternalCall reports whether a bridge request carries
// the server-created internal attestation.
func MessageCarriesTrustedInternalCall(msg *ws.Message) bool {
	return msg != nil && msg.Metadata[trustedInternalCallMetadataKey] == "1"
}

// WithTrustedExternalTransport marks a context after it enters through the
// backend's external MCP transport boundary.
func WithTrustedExternalTransport(ctx context.Context) context.Context {
	return context.WithValue(ctx, externalTransportKey{}, true)
}

// IsTrustedExternalTransport reports whether the external MCP boundary marked
// the context in-process.
func IsTrustedExternalTransport(ctx context.Context) bool {
	trusted, _ := ctx.Value(externalTransportKey{}).(bool)
	return trusted
}

// WithDeliveryOrigin records a server-observed delivery origin for a bridge
// request created while that origin is current.
func WithDeliveryOrigin(ctx context.Context, origin DeliveryOrigin) context.Context {
	if !origin.Valid() {
		return ctx
	}
	return context.WithValue(ctx, deliveryOriginKey{}, origin)
}

// DeliveryOriginFromContext returns the server-observed bridge delivery origin.
func DeliveryOriginFromContext(ctx context.Context) (DeliveryOrigin, bool) {
	origin, ok := ctx.Value(deliveryOriginKey{}).(DeliveryOrigin)
	return origin, ok && origin.Valid()
}

// AttachDeliveryOrigin carries the server-observed origin over the agentctl
// bridge as envelope metadata. MCP payloads cannot create or alter it.
func AttachDeliveryOrigin(msg *ws.Message, origin DeliveryOrigin) {
	if msg == nil || !origin.Valid() {
		return
	}
	metadata := msg.EnsureMetadata()
	metadata[deliveryStreamIDMetadataKey] = origin.StreamID
	metadata[deliverySequenceMetadataKey] = strconv.FormatUint(origin.Sequence, 10)
}

// DeliveryOriginFromMessage reads the bridge-origin metadata attached by
// ChannelBackendClient.
func DeliveryOriginFromMessage(msg *ws.Message) (DeliveryOrigin, bool) {
	if msg == nil {
		return DeliveryOrigin{}, false
	}
	sequence, err := strconv.ParseUint(msg.Metadata[deliverySequenceMetadataKey], 10, 64)
	if err != nil {
		return DeliveryOrigin{}, false
	}
	origin := DeliveryOrigin{
		StreamID: msg.Metadata[deliveryStreamIDMetadataKey],
		Sequence: sequence,
	}
	return origin, origin.Valid()
}
