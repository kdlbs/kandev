package deliveryretention

import "github.com/kandev/kandev/internal/task/models"

// Batches alternate between the payload and receipt sources, so each source had a
// turn after this many batches.
const discoverySources = 2

type discoveryProgress struct {
	initialized bool
	// productive reports a removal in the current receipt sweep.
	productive bool
	// empty counts consecutive batches that neither removed nor discovered data.
	empty int
	high  models.AgentDeliveryRetentionDiscovery
}

// advance reports whether another batch can find new work. Each stream gives up
// one share per receipt sweep, so a productive sweep starts another. Payload
// pages that hold only protected rows end the phase only when the receipt source
// is empty too.
func (p *discoveryProgress) advance(result models.AgentDeliveryRetentionBatchResult) bool {
	before, after := result.DiscoveryBefore, result.DiscoveryAfter
	moved := p.moveForward(before, after)
	removed := result.EventRowsRetired+result.EventRowsRetained.Total()+result.EventPayloadsPruned+result.PromptPayloadsPruned > 0
	p.productive = p.productive || removed
	wrapped := before.ReceiptStreamID != "" && after.ReceiptStreamID == ""
	switch {
	case wrapped && p.productive:
		p.productive = false
		p.high.ReceiptStreamID, p.high.ReceiptSequence = "", 0
		p.empty = 0
		return true
	case moved || removed:
		p.empty = 0
		return moved
	case before == after && result.Candidates == 0:
		return false
	}
	p.empty++
	return p.empty < discoverySources
}

func (p *discoveryProgress) moveForward(before, after models.AgentDeliveryRetentionDiscovery) bool {
	if !p.initialized {
		p.high = before
		p.initialized = true
	}
	advanced := false
	if after.CompactionValid && (!p.high.CompactionValid || after.CompactionAt.After(p.high.CompactionAt) ||
		(after.CompactionAt.Equal(p.high.CompactionAt) && frontierAfter(after.CompactionStreamID, after.CompactionSequence, p.high.CompactionStreamID, p.high.CompactionSequence))) {
		p.high.CompactionAt = after.CompactionAt
		p.high.CompactionValid = true
		p.high.CompactionStreamID = after.CompactionStreamID
		p.high.CompactionSequence = after.CompactionSequence
		advanced = true
	}
	if frontierAfter(after.ReceiptStreamID, after.ReceiptSequence, p.high.ReceiptStreamID, p.high.ReceiptSequence) {
		p.high.ReceiptStreamID = after.ReceiptStreamID
		p.high.ReceiptSequence = after.ReceiptSequence
		advanced = true
	}
	if after.SubmissionID > p.high.SubmissionID {
		p.high.SubmissionID = after.SubmissionID
		advanced = true
	}
	return advanced
}

func frontierAfter(stream string, sequence int64, previousStream string, previousSequence int64) bool {
	return stream > previousStream || (stream == previousStream && sequence > previousSequence)
}
