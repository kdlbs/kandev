package opencodeplugin

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// CommandWaitEnabled reports successful registration of the qualified idle hook.
func (h *Host) CommandWaitEnabled() bool { return h.commandWaitEnabled.Load() }

// The plugin aborts its configuration loop when its native subscription ends.
// Use the authenticated long poll as one coverage lease for all active shells.
func (h *Host) renewCommandLeaseLocked() {
	if h.commandLease != nil {
		h.commandLease.Stop()
		h.commandLease = nil
	}
	if len(h.liveCommands) == 0 || h.isClosed() {
		return
	}
	h.commandEpoch++
	epoch := h.commandEpoch
	h.commandLease = time.AfterFunc(2*ConfigPollTimeout, func() { h.expireCommandLease(epoch) })
}

func (h *Host) trackCommandLocked(a Admission) {
	if a.BehaviorID != BehaviorShellOutcomes {
		return
	}
	if a.Observation.CommandWait == streams.CommandWaitLive || a.Observation.CommandWait == streams.CommandWaitConfirmed {
		if h.liveCommands == nil {
			h.liveCommands = make(map[string]Admission)
		}
		h.liveCommands[a.ClaimKey] = a
	} else {
		delete(h.liveCommands, a.ClaimKey)
	}
	h.renewCommandLeaseLocked()
}

func (h *Host) expireCommandLease(epoch uint64) {
	h.fence.Lock()
	if h.commandLease == nil || epoch != h.commandEpoch || h.isClosed() {
		h.fence.Unlock()
		return
	}
	publications := h.expireLiveCommandsLocked()
	h.fence.Unlock()
	for _, publish := range publications {
		publish()
	}
}

func (h *Host) expireLiveCommandsLocked() []func() {
	admissionEpoch := h.admissionEpoch.Load()
	var publications []func()
	for key, a := range h.liveCommands {
		a.Check = func() bool { return h.admissionEpoch.Load() == admissionEpoch }
		a.EventID += ":lost"
		a.Observation.CommandWait = streams.CommandWaitLost
		a.Observation.State = streams.RunStateUnknown
		ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
		publish, err := h.options.Committer.CommitOpenCodePluginObservation(ctx, a)
		cancel()
		if err != nil && (!errors.Is(err, ErrAdmissionRevoked) || h.admissionEpoch.Load() != admissionEpoch) {
			continue
		}
		delete(h.liveCommands, key)
		if publish != nil {
			publications = append(publications, publish)
		}
	}
	h.renewCommandLeaseLocked()
	return publications
}
