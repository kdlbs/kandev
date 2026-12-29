package sqlite

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// agentDeliveryExpiryWindow holds the fixed cutoffs of one retention batch.
type agentDeliveryExpiryWindow struct {
	ageCutoff       time.Time
	graceCutoff     time.Time
	replayEvents    int64
	maxPayloadBytes int64
}

func newAgentDeliveryExpiryWindow(options models.AgentDeliveryRetentionBatchOptions, now time.Time) agentDeliveryExpiryWindow {
	return agentDeliveryExpiryWindow{
		ageCutoff:       now.Add(-options.ReplayAge),
		graceCutoff:     now.Add(-options.PayloadGrace),
		replayEvents:    int64(options.ReplayEvents),
		maxPayloadBytes: options.MaxPayloadBytes,
	}
}

type agentDeliveryExpiryOutcome int

const (
	// agentDeliveryExpiryStop leaves the checkpoint before the position. Every
	// condition that can still change by itself must use this outcome.
	agentDeliveryExpiryStop agentDeliveryExpiryOutcome = iota
	agentDeliveryExpiryRemove
	agentDeliveryExpiryRetain
)

// agentDeliveryStreamExpiry is the decision for one contiguous stream page.
type agentDeliveryStreamExpiry struct {
	checkpoint int64
	removed    []*agentDeliveryRetentionCandidate
	retained   models.AgentDeliveryRetainedReceipts
}

func (e agentDeliveryStreamExpiry) advances(from int64) bool { return e.checkpoint > from }

// planAgentDeliveryStreamExpiry decides each position after the checkpoint in
// order. Rows at or below the checkpoint are retained evidence and do not take
// part in the decision.
func planAgentDeliveryStreamExpiry(group []agentDeliveryRetentionCandidate, window agentDeliveryExpiryWindow) agentDeliveryStreamExpiry {
	if len(group) == 0 {
		return agentDeliveryStreamExpiry{}
	}
	plan := agentDeliveryStreamExpiry{checkpoint: group[0].retiredSequence}
	for index := range group {
		candidate := &group[index]
		if candidate.event.Sequence <= group[0].retiredSequence {
			continue
		}
		if candidate.event.Sequence != plan.checkpoint+1 {
			break
		}
		outcome := window.outcome(candidate)
		if outcome == agentDeliveryExpiryStop {
			break
		}
		if outcome == agentDeliveryExpiryRemove {
			plan.removed = append(plan.removed, candidate)
		} else {
			countRetainedAgentDeliveryReceipt(&plan.retained, candidate, window)
		}
		plan.checkpoint = candidate.event.Sequence
	}
	return plan
}

func (w agentDeliveryExpiryWindow) outcome(candidate *agentDeliveryRetentionCandidate) agentDeliveryExpiryOutcome {
	if !candidate.cursorIdentityValid || !w.expired(candidate) {
		return agentDeliveryExpiryStop
	}
	if candidate.canRetire {
		switch {
		case candidate.payloadPrunedAt.Valid && agentDeliveryReceiptCompact(candidate):
			return agentDeliveryExpiryRemove
		case !candidate.payloadPrunedAt.Valid && w.awaitsCompaction(candidate):
			return agentDeliveryExpiryStop
		}
	}
	// Settlement and accounting can still arrive during the payload grace.
	if candidate.projectedAt.Time.After(w.graceCutoff) {
		return agentDeliveryExpiryStop
	}
	return agentDeliveryExpiryRetain
}

func (w agentDeliveryExpiryWindow) expired(candidate *agentDeliveryRetentionCandidate) bool {
	if !candidate.projectedAt.Valid || candidate.event.Sequence > candidate.projectedSequence {
		return false
	}
	return !candidate.projectedAt.Time.After(w.ageCutoff) ||
		candidate.event.Sequence <= candidate.projectedSequence-w.replayEvents
}

// awaitsCompaction reports that a removable raw row only waits for its payload
// grace or for byte capacity in a later batch.
func (w agentDeliveryExpiryWindow) awaitsCompaction(candidate *agentDeliveryRetentionCandidate) bool {
	if !candidate.canPrune {
		return true
	}
	return !candidate.payloadLoaded && candidate.payloadLength <= w.maxPayloadBytes
}

func agentDeliveryReceiptCompact(candidate *agentDeliveryRetentionCandidate) bool {
	return candidate.event.HashVersion == agentDeliveryPayloadHashVersion &&
		candidate.event.ContentHash != "" && candidate.event.PayloadBytes >= 0
}

func agentDeliveryEffectsProven(candidate *agentDeliveryRetentionCandidate) bool {
	return candidate.genericEffectComplete && !candidate.hasPendingEffect && !candidate.hasUnknownEffect
}

func countRetainedAgentDeliveryReceipt(
	counts *models.AgentDeliveryRetainedReceipts,
	candidate *agentDeliveryRetentionCandidate,
	window agentDeliveryExpiryWindow,
) {
	eventType := candidate.event.EventType
	switch {
	case eventType == streams.EventTypePermissionRequest || eventType == streams.EventTypePermissionCancelled:
		counts.Permission++
	case eventType == streams.EventTypeContextCompactionObservation ||
		!retentionEventPayloadSupported(eventType, candidate.event.Terminal):
		counts.Unsupported++
	case candidate.accountingProtected:
		counts.Accounting++
	case candidate.canRetire && !candidate.payloadPrunedAt.Valid && candidate.payloadLength > window.maxPayloadBytes:
		counts.Oversize++
	case candidate.canRetire:
		counts.Unsupported++
	case candidate.event.Terminal:
		counts.Terminal++
	case !agentDeliveryEffectsProven(candidate) || candidate.event.SubmissionID == "":
		counts.Effect++
	default:
		counts.Submission++
	}
}
