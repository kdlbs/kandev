package client

// A suspended binding is one whose server stopped answering without any proof
// that it exited or changed hands. It refuses new leases and requests, but
// keeps its epoch, leases and open streams so the same server can resume.

// Suspend publishes the candidate's binding as unavailable with the
// not_responding reason, without retiring it. It reports false unless the
// binding is published and available.
func (candidate *RuntimeBindingCandidate) Suspend() bool {
	return candidate.transition(AvailabilityStatusAvailable,
		AvailabilityStatusUnavailable, AvailabilityReasonNotResponding)
}

// Resume publishes a suspended binding as available again at the same epoch.
func (candidate *RuntimeBindingCandidate) Resume() bool {
	return candidate.transition(AvailabilityStatusUnavailable, AvailabilityStatusAvailable, "")
}

func (candidate *RuntimeBindingCandidate) transition(from, to, reason string) bool {
	if candidate == nil || candidate.owner == nil {
		return false
	}
	o := candidate.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopping || candidate.state != runtimeCandidateCommitted || o.active != candidate.binding ||
		o.snapshot.Status != from {
		return false
	}
	o.queuePublicationLocked(o.setSnapshotLocked(to, reason, candidate.epoch))
	return true
}

// IsEpochBound reports whether epoch still identifies the retained runtime
// binding, whether it is available or suspended.
func (o *RuntimeOwner) IsEpochBound(epoch uint64) bool {
	if epoch == 0 {
		return false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return !o.stopping && o.active != nil && o.active.epoch == epoch
}
