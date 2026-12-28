// Package stepusage turns recorded step evidence into visits and
// measurements. It is pure: rows and a clock in, a report out. The task
// breakdown and workspace statistics both use it, so they cannot define a
// metric differently.
package stepusage

import "time"

// Closure kinds as recorded on task closure events.
const (
	closureCompleted = "completed"
	closureReopened  = "reopened"
)

// Waiting reasons with a recorded source. Remaining waiting is unclassified.
const (
	ReasonUserInput  = "user_input"
	ReasonPermission = "permission"
	ReasonExternal   = "external"
)

const (
	// NativeScopeChild marks usage reported by a child agent.
	NativeScopeChild = "child"
	// CostSourceUnpriced marks usage with no known price.
	CostSourceUnpriced = "unpriced"
)

// Stamp is the step ownership recorded for a turn or a usage contribution.
type Stamp struct {
	StepID       string
	TransitionID int64
}

func (s Stamp) empty() bool { return s.StepID == "" && s.TransitionID == 0 }

// Transition is one step ledger row, oldest first.
type Transition struct {
	ID           int64
	WorkflowID   string
	StepID       string
	WorkspaceID  string
	WorkflowName string
	StepName     string
	OccurredAt   time.Time
}

// Closure is one task closure or reopening event, oldest first.
type Closure struct {
	Kind string
	At   time.Time
}

// TaskStatus is the task's current closed status.
type TaskStatus struct {
	// Closed is true for a completed, cancelled or archived task.
	Closed bool
	// ArchivedOnly is true when only archived_at closes the task.
	ArchivedOnly bool
	ArchivedAt   *time.Time
}

// Turn is one counted turn, live or retained from a deleted session.
type Turn struct {
	ID         string
	SessionID  string
	ProfileID  string
	Stamp      Stamp
	StartedAt  time.Time
	EndedAt    *time.Time
	EndUnknown bool
	// Live is true while the turn's session can still be running it.
	Live bool
}

// Child is one child agent interval inside a turn.
type Child struct {
	TurnID    string
	SessionID string
	ProfileID string
	StartedAt time.Time
	EndedAt   *time.Time
}

// Pause is a recorded interval in which a turn waited for a person.
type Pause struct {
	TurnID    string
	Kind      string
	StartedAt time.Time
	EndedAt   *time.Time
}

// Wait is a recorded external workflow wait.
type Wait struct {
	StartedAt time.Time
	EndedAt   *time.Time
}

// Tokens holds integer token categories.
type Tokens struct {
	In          int64
	CachedRead  int64
	CachedWrite int64
	Out         int64
	Thought     int64
	Total       int64
	// Reasoning is already part of Out and is not added to Total.
	Reasoning int64
}

func (t *Tokens) add(o Tokens) {
	t.In += o.In
	t.CachedRead += o.CachedRead
	t.CachedWrite += o.CachedWrite
	t.Out += o.Out
	t.Thought += o.Thought
	t.Total += o.Total
	t.Reasoning += o.Reasoning
}

// Event is one effective accepted usage contribution, corrections applied.
type Event struct {
	TurnID      string
	SessionID   string
	ProfileID   string
	Model       string
	NativeScope string
	Stamp       Stamp
	Tokens      Tokens
	Cost        int64
	CostSource  string
	Estimated   bool
	OccurredAt  time.Time
}

// LiveStep is a step that still exists, with its workflow's current owner.
type LiveStep struct {
	Name        string
	WorkflowID  string
	WorkspaceID string
	Position    int
}

// LiveWorkflow is a workflow that still exists.
type LiveWorkflow struct {
	Name        string
	WorkspaceID string
}

// Input is everything the calculator reads for one task.
type Input struct {
	Now time.Time
	// WorkspaceID is the workspace that authorized the read.
	WorkspaceID       string
	CurrentWorkflowID string
	Status            TaskStatus
	Transitions       []Transition
	Closures          []Closure
	Turns             []Turn
	Children          []Child
	Pauses            []Pause
	Waits             []Wait
	Events            []Event
	Steps             map[string]LiveStep
	Workflows         map[string]LiveWorkflow
}

// Window bounds a report to [From, To). A zero bound is open.
type Window struct {
	From time.Time
	To   time.Time
}

func (w Window) contains(at time.Time) bool {
	return (w.From.IsZero() || !at.Before(w.From)) && (w.To.IsZero() || at.Before(w.To))
}

// overlaps reports whether work from start to end touches the window.
func (w Window) overlaps(start, end time.Time) bool {
	return w.contains(start) || (start.Before(w.From) && end.After(w.From))
}

// Options narrows a report. The task breakdown uses the zero value.
type Options struct {
	Window  Window
	Profile string
	Model   string
}

// Filtered reports whether an agent or model filter applies. Elapsed and
// waiting are unavailable then.
func (o Options) Filtered() bool { return o.Profile != "" || o.Model != "" }
