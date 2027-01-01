package dataretention

import (
	"maps"
	"time"
)

type Preparation struct {
	State  string `json:"state"`
	Choice string `json:"choice"`
	Error  string `json:"error,omitempty"`
}

// TargetResult keeps one target's counters, including its skipped-data counts,
// so one target's result is never reported as another's.
type TargetResult struct {
	Rows       int64            `json:"rows"`
	Reduced    int64            `json:"reduced"`
	Bytes      int64            `json:"bytes"`
	Eligible   int64            `json:"eligible"`
	Oversized  int64            `json:"oversized"`
	TotalBytes int64            `json:"total_bytes"`
	Skipped    map[string]int64 `json:"skipped"`
	// Complete is set once the target's cursor reached its captured upper bound.
	Complete bool `json:"complete,omitempty"`
}

// SkippedTotal is the number of rows this target left untouched.
func (t *TargetResult) SkippedTotal() int64 {
	var total int64
	for _, count := range t.Skipped {
		total += count
	}
	return total
}

func (t *TargetResult) clone() *TargetResult {
	c := *t
	c.Skipped = maps.Clone(t.Skipped)
	return &c
}

// Operation is one analysis, backup preparation, or cleanup pass. Targets lists
// what the operation covers: every target for an analysis, and only the enabled
// targets for a cleanup pass.
type Operation struct {
	ID             string                   `json:"id"`
	Kind           string                   `json:"kind"`
	State          string                   `json:"state"`
	Targets        []string                 `json:"targets"`
	Results        map[string]*TargetResult `json:"results"`
	Cutoffs        map[string]time.Time     `json:"cutoffs"`
	PolicyRevision int64                    `json:"policy_revision"`
	StartedAt      time.Time                `json:"started_at"`
	FinishedAt     *time.Time               `json:"finished_at,omitempty"`
	Error          string                   `json:"error,omitempty"`
}

func (op *Operation) result(target string) *TargetResult {
	if op.Results == nil {
		op.Results = map[string]*TargetResult{}
	}
	r := op.Results[target]
	if r == nil {
		r = &TargetResult{}
		op.Results[target] = r
	}
	if r.Skipped == nil {
		r.Skipped = map[string]int64{}
	}
	return r
}

// clone copies the counters so a dry run cannot leak into the stored operation.
func (op *Operation) clone() *Operation {
	c := *op
	c.Results = make(map[string]*TargetResult, len(op.Results))
	for name, result := range op.Results {
		c.Results[name] = result.clone()
	}
	return &c
}

func (op *Operation) totals() (reduced, eligible int64) {
	for _, result := range op.Results {
		reduced += result.Reduced
		eligible += result.Eligible
	}
	return reduced, eligible
}

type Status struct {
	Policy       Policy      `json:"policy"`
	Supported    bool        `json:"supported"`
	Preparation  Preparation `json:"preparation"`
	Operation    *Operation  `json:"operation,omitempty"`
	LastAnalysis *Operation  `json:"last_analysis,omitempty"`
	LastRun      *Operation  `json:"last_run,omitempty"`
	NextDueAt    *time.Time  `json:"next_due_at,omitempty"`
	// Active reports whether the saved policy is armed: some target is enabled
	// and the backup-or-skip preparation for this revision succeeded.
	Active bool `json:"active"`
	// StoredPolicyReset reports that the stored record could not be read and
	// the defaults (every target off) are shown in its place. The next save
	// replaces the unreadable record. It is never written back.
	StoredPolicyReset bool `json:"stored_policy_reset,omitempty"`
}

// Update is a draft policy. For a save, Revision must match the stored revision.
type Update struct {
	Policy
	BackupChoice string `json:"backup_choice,omitempty"`
}

// progress is the resumable cursor of one pass. Each target keeps its own
// keyset so finishing one never loses another's position.
type progress struct {
	SchemaVersion int    `json:"schema_version"`
	Phase         string `json:"phase"`
	Job           string `json:"job"`
	JobAfter      string `json:"job_after"`
	UpperJob      string `json:"upper_job"`
	Task          string `json:"task"`
	TaskAfter     string `json:"task_after"`
	UpperTask     string `json:"upper_task"`
	Session       string `json:"session"`
	SessionAfter  string `json:"session_after"`
	Message       int64  `json:"message"`
	UpperMessage  int64  `json:"upper_message"`
	// UpperMessageRow is the highest message rowid when the pass started; every
	// session's UpperMessage is clamped to it. UpperMessageID identifies that row.
	UpperMessageRow int64  `json:"upper_message_row"`
	UpperMessageID  string `json:"upper_message_id,omitempty"`
	Revision        int64  `json:"revision"`
	Started         bool   `json:"started"`
}

type record struct {
	Status
	Version          int      `json:"version"`
	ApprovedRevision int64    `json:"approved_revision"`
	Receipt          string   `json:"receipt,omitempty"`
	FirstMutation    bool     `json:"first_mutation"`
	Progress         progress `json:"progress"`
	// PreparationDetail keeps the last preparation failure cause for diagnosis.
	// It sits outside the embedded Status, so the status endpoint never returns
	// raw internal error text.
	PreparationDetail string `json:"preparation_detail,omitempty"`
}

const recordVersion = 1

func defaultRecord() record {
	return record{Status: Status{Policy: DefaultPolicy(), Supported: true, Preparation: Preparation{State: stateNone}}, Version: recordVersion}
}
