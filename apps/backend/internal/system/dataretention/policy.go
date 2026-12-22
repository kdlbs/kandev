package dataretention

import (
	"errors"
	"time"
)

// Target names. They are persisted in operations and returned by the API.
const (
	// TargetCleanupSnapshots reduces the snapshot of a succeeded resource-cleanup
	// job to its archive source evidence.
	TargetCleanupSnapshots = "cleanup_snapshots"
	// TargetMessages removes tool payload detail from message metadata of
	// finished or archived tasks, including incremental shell output.
	TargetMessages = "message_metadata"
)

// Age is a retention window expressed in whole days.
type Age struct {
	Days int `json:"days"`
}

const maxAgeDays = 3650

func (a Age) Validate() error {
	if a.Days < 1 || a.Days > maxAgeDays {
		return errors.New("invalid_age")
	}
	return nil
}

// Cutoff returns the newest timestamp a pass may touch. The window includes its
// boundary, so a row completed exactly at the cutoff is in scope.
func (a Age) Cutoff(now time.Time) time.Time {
	return now.UTC().AddDate(0, 0, -a.Days)
}

const (
	defaultCleanupSnapshotDays = 7
	defaultMessageDays         = 14
)

// TargetPolicy is one target's own switch and window. Every target is disabled
// by default and is enabled, shortened, or disabled without touching the others.
type TargetPolicy struct {
	Enabled bool `json:"enabled"`
	Age     Age  `json:"age"`
}

// Policy is the administrator's saved choice for every target. Revision makes a
// stale concurrent save a conflict rather than an overwrite.
type Policy struct {
	CleanupSnapshots TargetPolicy `json:"cleanup_snapshots"`
	Messages         TargetPolicy `json:"message_metadata"`
	Revision         int64        `json:"revision"`
}

func DefaultPolicy() Policy {
	return Policy{
		CleanupSnapshots: TargetPolicy{Age: Age{Days: defaultCleanupSnapshotDays}},
		Messages:         TargetPolicy{Age: Age{Days: defaultMessageDays}},
	}
}

type namedTarget struct {
	name   string
	policy TargetPolicy
}

// targets lists every target in pass order. A pass handles the targets in this
// order and shares one batch budget between them.
func (p Policy) targets() []namedTarget {
	return []namedTarget{
		{name: TargetCleanupSnapshots, policy: p.CleanupSnapshots},
		{name: TargetMessages, policy: p.Messages},
	}
}

func (p Policy) target(name string) TargetPolicy {
	for _, t := range p.targets() {
		if t.name == name {
			return t.policy
		}
	}
	return TargetPolicy{}
}

func (p Policy) validate() error {
	for _, t := range p.targets() {
		if err := t.policy.Age.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (p Policy) anyEnabled() bool {
	return len(p.enabledTargets()) > 0
}

func (p Policy) enabledTargets() []string {
	names := []string{}
	for _, t := range p.targets() {
		if t.policy.Enabled {
			names = append(names, t.name)
		}
	}
	return names
}

func (p Policy) allTargets() []string {
	names := []string{}
	for _, t := range p.targets() {
		names = append(names, t.name)
	}
	return names
}

// cutoffs captures every target's cutoff at the start of an operation, so a
// pass that runs past midnight keeps one window per target.
func (p Policy) cutoffs(now time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	for _, t := range p.targets() {
		out[t.name] = t.policy.Age.Cutoff(now)
	}
	return out
}

// widens reports whether next removes data sooner than the approved policy
// current: it enables a target current did not, or moves an enabled target's
// cutoff later. Only such a change needs a fresh backup-or-skip choice.
func widens(current, next Policy, now time.Time) bool {
	for _, t := range next.targets() {
		if !t.policy.Enabled {
			continue
		}
		prev := current.target(t.name)
		if !prev.Enabled || t.policy.Age.Cutoff(now).After(prev.Age.Cutoff(now)) {
			return true
		}
	}
	return false
}
