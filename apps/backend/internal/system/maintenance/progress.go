package maintenance

import (
	"math"
	"sync"
	"time"
)

// longRunThreshold is how long a run must stay active before it counts as a
// long run. Shorter runs never report running or waiting.
const longRunThreshold = 30 * time.Second

// maxPercent keeps the percentage below 100 until the operation finishes.
const maxPercent = 99

// State is the progress state of one maintenance operation.
type State string

const (
	StateChecking State = "checking"
	StateRunning  State = "running"
	StateWaiting  State = "waiting"
	StateIdle     State = "idle"
)

// Status is the JSON view of one operation. A value that cannot be measured is null.
type Status struct {
	Kind                      string     `json:"kind"`
	State                     State      `json:"state"`
	StartedAt                 *time.Time `json:"started_at"`
	Processed                 int64      `json:"processed"`
	Remaining                 *int64     `json:"remaining"`
	Percent                   *int       `json:"percent"`
	EstimatedSecondsRemaining *int64     `json:"estimated_seconds_remaining"`
}

// Registry holds the in-memory progress of every registered operation. It
// keeps no history and no database state, so a restart measures again.
type Registry struct {
	mu                sync.Mutex
	now               func() time.Time
	operations        []*Operation
	byKind            map[string]*Operation
	hasLongRun        bool
	longRunFinishedAt time.Time
	onChange          func()
}

// Operation reports the progress of one kind of maintenance. A nil Operation
// ignores every call.
type Operation struct {
	registry   *Registry
	kind       string
	finished   bool
	active     bool
	waiting    bool
	startedAt  time.Time
	reportedAt time.Time
	processed  int64
	remaining  *int64
	percent    int
}

// NewRegistry returns an empty registry that reads time from now.
func NewRegistry(now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	return &Registry{now: now, byKind: make(map[string]*Operation)}
}

// Register returns the operation for kind and creates it on the first call. A
// nil registry returns a nil operation.
func (r *Registry) Register(kind string) *Operation {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.byKind[kind]; ok {
		return existing
	}
	operation := &Operation{registry: r, kind: kind}
	r.operations = append(r.operations, operation)
	r.byKind[kind] = operation
	return operation
}

// SetOnChange installs an optional callback run after Start begins a run and
// after Finish ends one. The callback runs outside the registry mutex, so it
// may read the registry.
func (r *Registry) SetOnChange(callback func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.onChange = callback
	r.mu.Unlock()
}

// LastLongRunFinishedAt returns when the latest run of any operation that lasted
// at least the long-run threshold finished. It reports false before the first one.
func (r *Registry) LastLongRunFinishedAt() (time.Time, bool) {
	if r == nil {
		return time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.longRunFinishedAt, r.hasLongRun
}

// Statuses returns every registered operation in registration order.
func (r *Registry) Statuses() []Status {
	statuses := []Status{}
	if r == nil {
		return statuses
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	for _, operation := range r.operations {
		statuses = append(statuses, operation.statusAt(now))
	}
	return statuses
}

// Start begins a run at the given time. It has no effect while a run is
// active, so a retry keeps the original start time and counts.
func (o *Operation) Start(at time.Time) {
	if o == nil {
		return
	}
	o.registry.mu.Lock()
	if o.active {
		o.registry.mu.Unlock()
		return
	}
	o.active = true
	o.waiting = false
	o.startedAt = at
	o.reportedAt = at
	o.processed = 0
	o.remaining = nil
	o.percent = 0
	callback := o.registry.onChange
	o.registry.mu.Unlock()
	if callback != nil {
		callback()
	}
}

// Report adds the items processed since the previous report and sets the
// remaining count. A nil remaining count means it could not be measured, so the
// previous count is reduced by the processed items instead.
func (o *Operation) Report(processed int64, remaining *int64) {
	if o == nil {
		return
	}
	o.registry.mu.Lock()
	defer o.registry.mu.Unlock()
	if !o.active {
		return
	}
	o.waiting = false
	o.processed += processed
	o.reportedAt = o.registry.now()
	switch {
	case remaining != nil:
		value := max(*remaining, 0)
		o.remaining = &value
	case o.remaining != nil:
		value := max(*o.remaining-processed, 0)
		o.remaining = &value
	}
	if o.remaining != nil {
		o.percent = max(o.percent, percentOf(o.processed, *o.remaining))
	}
}

// Wait records that the run met an error or a busy database and will retry.
// The next Report resumes it.
func (o *Operation) Wait() {
	if o == nil {
		return
	}
	o.registry.mu.Lock()
	defer o.registry.mu.Unlock()
	if o.active {
		o.waiting = true
	}
}

// Finish records that no work is left and clears the run. A run that lasted at
// least the long-run threshold also becomes the registry's latest long run.
func (o *Operation) Finish() {
	if o == nil {
		return
	}
	o.registry.mu.Lock()
	endedRun := o.active
	now := o.registry.now()
	if endedRun && now.Sub(o.startedAt) >= longRunThreshold {
		o.registry.hasLongRun = true
		o.registry.longRunFinishedAt = now
	}
	o.finished = true
	o.active = false
	o.waiting = false
	o.startedAt = time.Time{}
	o.reportedAt = time.Time{}
	o.processed = 0
	o.remaining = nil
	o.percent = 0
	callback := o.registry.onChange
	o.registry.mu.Unlock()
	if endedRun && callback != nil {
		callback()
	}
}

func (o *Operation) statusAt(now time.Time) Status {
	status := Status{Kind: o.kind, State: o.stateAt(now), Processed: o.processed}
	if !o.active {
		return status
	}
	started := o.startedAt.UTC()
	status.StartedAt = &started
	if o.remaining == nil || o.processed+*o.remaining == 0 {
		return status
	}
	remaining := *o.remaining
	percent := o.percent
	status.Remaining = &remaining
	status.Percent = &percent
	status.EstimatedSecondsRemaining = o.estimateSeconds()
	return status
}

func (o *Operation) stateAt(now time.Time) State {
	if !o.active {
		if o.finished {
			return StateIdle
		}
		return StateChecking
	}
	if now.Sub(o.startedAt) < longRunThreshold {
		return StateChecking
	}
	if o.waiting {
		return StateWaiting
	}
	return StateRunning
}

// estimateSeconds returns remaining * elapsed / processed. Elapsed time ends at
// the latest report, so the estimate does not grow while no work is reported.
func (o *Operation) estimateSeconds() *int64 {
	if o.remaining == nil || o.processed <= 0 {
		return nil
	}
	elapsed := o.reportedAt.Sub(o.startedAt).Seconds()
	seconds := int64(math.Round(float64(*o.remaining) * elapsed / float64(o.processed)))
	return &seconds
}

// percentOf rounds processed / (processed + remaining) down and caps it below 100.
func percentOf(processed, remaining int64) int {
	total := processed + remaining
	if total <= 0 {
		return 0
	}
	return int(min(processed*100/total, maxPercent))
}
