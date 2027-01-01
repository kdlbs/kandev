package models

import (
	"context"
	"sync/atomic"
	"time"
)

// TurnMetaKeyWorkflowInvocationTurnID names the prompted turn whose completion
// endpoint a self-started turn continues. Prompted turns never carry it.
const TurnMetaKeyWorkflowInvocationTurnID = "workflow_invocation_turn_id"

// TurnDeliveryOrigin is the durable stream position that opened a turn without
// a prompt.
type TurnDeliveryOrigin struct {
	StreamID  string
	Sequence  uint64
	EventTime time.Time
}

// Valid reports whether the origin identifies a stream position.
func (o TurnDeliveryOrigin) Valid() bool {
	return o.StreamID != "" && o.Sequence > 0
}

type turnDeliveryOriginKey struct{}

// WithTurnDeliveryOrigin carries the stream position to turn creation, so the
// turn and its workflow stamps commit together.
func WithTurnDeliveryOrigin(ctx context.Context, origin TurnDeliveryOrigin) context.Context {
	if !origin.Valid() {
		return ctx
	}
	return context.WithValue(ctx, turnDeliveryOriginKey{}, origin)
}

// TurnDeliveryOriginFromContext returns the stream position opening a turn.
func TurnDeliveryOriginFromContext(ctx context.Context) TurnDeliveryOrigin {
	origin, _ := ctx.Value(turnDeliveryOriginKey{}).(TurnDeliveryOrigin)
	return origin
}

type deliveryEventTimeKey struct{}

type deliveryEventTime struct {
	base   time.Time
	offset atomic.Int64
}

// WithDeliveryEventTime carries the production time of a stream event to the
// records created while handling it. Each row created from one event receives
// the next microsecond slot so creation order remains deterministic.
func WithDeliveryEventTime(ctx context.Context, eventTime time.Time) context.Context {
	if eventTime.IsZero() {
		return ctx
	}
	return context.WithValue(ctx, deliveryEventTimeKey{}, &deliveryEventTime{base: eventTime.UTC()})
}

// DeliveryEventTimeFromContext returns the production time of the stream event
// being handled, or the zero time when none was supplied.
func DeliveryEventTimeFromContext(ctx context.Context) time.Time {
	cursor, _ := ctx.Value(deliveryEventTimeKey{}).(*deliveryEventTime)
	if cursor == nil {
		return time.Time{}
	}
	return cursor.base
}

// NextDeliveryRowTimeFromContext allocates the next ordered row time for one
// stream event. Callers creating multiple rows from the same event consume
// consecutive microsecond slots while turn bounds keep the base event time.
func NextDeliveryRowTimeFromContext(ctx context.Context) time.Time {
	cursor, _ := ctx.Value(deliveryEventTimeKey{}).(*deliveryEventTime)
	if cursor == nil {
		return time.Time{}
	}
	offset := cursor.offset.Add(1) - 1
	return cursor.base.Add(time.Duration(offset) * time.Microsecond)
}

// SameWorkflowOwnerVisit reports whether two turns were stamped with the same
// step, workflow entry and session-owner epoch.
func SameWorkflowOwnerVisit(a, b map[string]interface{}) bool {
	step := StringFromAny(a[TurnMetaKeyWorkflowStepIDAtStart])
	if step == "" || step != StringFromAny(b[TurnMetaKeyWorkflowStepIDAtStart]) {
		return false
	}
	epochA, validA := WorkflowSessionOwnerEpochFromAny(a[TurnMetaKeyWorkflowSessionOwnerEpochAtStart])
	epochB, validB := WorkflowSessionOwnerEpochFromAny(b[TurnMetaKeyWorkflowSessionOwnerEpochAtStart])
	if !validA || !validB || epochA != epochB {
		return false
	}
	entryA, knownA := workflowEntryStamp(a)
	entryB, knownB := workflowEntryStamp(b)
	return knownA && knownB && entryA == entryB
}

// workflowEntryStamp reads a turn's entry. An absent stamp is the initial zero
// entry; a malformed one is unknown.
func workflowEntryStamp(metadata map[string]interface{}) (int64, bool) {
	raw, present := metadata[TurnMetaKeyWorkflowStepTransitionIDAtStart]
	if !present {
		return 0, true
	}
	return WorkflowEntryIDFromAny(raw)
}
