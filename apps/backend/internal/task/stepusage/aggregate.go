package stepusage

import (
	"sort"
	"time"
)

// Scope selects what a workspace report covers.
type Scope struct {
	Options
	// WorkflowID keeps only work in steps of one workflow.
	WorkflowID string
	// TaskStep collects one row per task for this step key.
	TaskStep string
	// Monthly buckets the completion trend by month instead of by day.
	Monthly bool
}

// TaskInfo names the task behind a piece of evidence.
type TaskInfo struct {
	ID    string
	Title string
}

// StepStats is one step's totals across tasks.
type StepStats struct {
	Step    StepName
	Measure Measure
	Tasks   int
	Visits  int
	// Median and P90 are full agent milliseconds of visits with agent work that
	// ended in the range. They are nil with no sample.
	Median  *int64
	P90     *int64
	Samples int
}

// TaskContribution is one task's share of a step row.
type TaskContribution struct {
	TaskInfo
	Measure Measure
	Visits  int
}

// CompletionPoint is the lifetime usage of the tasks completed in one bucket.
type CompletionPoint struct {
	Start time.Time
	Tasks int
	Usage Usage
}

// Aggregate is a workspace report.
type Aggregate struct {
	Totals Measure
	// Tasks counts tasks with work in scope and ReturnTasks those that entered
	// a step again.
	Tasks       int
	ReturnTasks int
	// Repeat is the usage spent on return visits.
	Repeat Usage
	// Completed is the lifetime usage of tasks whose completion is in range.
	Completed      Usage
	CompletedTasks int
	Trend          []CompletionPoint
	Steps          []StepStats
	Unattributed   *StepStats
	TaskRows       []TaskContribution

	// Filter options, taken before the workflow, profile and model filters.
	Workflows map[string]string
	Profiles  map[string]bool
	// ModelCost ranks models independently of the profile and model filters.
	ModelCost map[string]int64
}

// Aggregator folds task reports one at a time.
type Aggregator struct {
	scope Scope
	out   Aggregate
	steps map[string]*StepStats
	trend map[time.Time]*CompletionPoint
	// samples holds finished visits' agent time by step key.
	samples map[string][]int64
}

// NewAggregator starts an empty report.
func NewAggregator(scope Scope) *Aggregator {
	return &Aggregator{
		scope: scope, steps: map[string]*StepStats{}, trend: map[time.Time]*CompletionPoint{},
		samples: map[string][]int64{},
		out: Aggregate{
			Workflows: map[string]string{}, Profiles: map[string]bool{}, ModelCost: map[string]int64{},
		},
	}
}

// Options collects the task's filter options without counting its work. It is
// used for tasks outside the repository filter.
func (a *Aggregator) Options(evidence *Evidence) {
	input := evidence.UsageInput(a.scope.Window)
	a.collectOptions(input, Build(input, Options{Window: a.scope.Window}))
}

// Add folds one task into the report.
func (a *Aggregator) Add(task TaskInfo, evidence *Evidence) error {
	full := Build(evidence.Input, Options{})
	if err := evidence.Reconcile(full); err != nil {
		return err
	}
	input := evidence.UsageInput(a.scope.Window)
	windowed := Build(input, a.scope.Options)
	a.collectOptions(input, windowed)
	lifetimeInput := evidence.UsageInput(Window{})
	lifetime := full
	if a.scope.Filtered() || evidence.Selected != nil {
		lifetime = Build(lifetimeInput, Options{Profile: a.scope.Profile, Model: a.scope.Model})
	}
	a.addSteps(task, windowed)
	a.addSamples(lifetime)
	a.addCompletion(lifetimeInput, lifetime)
	return nil
}

func (a *Aggregator) collectOptions(in Input, report Report) {
	for _, t := range in.Transitions {
		if t.StepID == "" {
			continue
		}
		name := ResolveStep(in.WorkspaceID, t.StepID, t, in.Steps, in.Workflows)
		if name.WorkflowID != "" {
			a.out.Workflows[name.WorkflowID] = name.WorkflowName
		}
	}
	// A step known only from a stamp has no transition above.
	for _, row := range report.Steps {
		if row.Step.WorkflowID != "" {
			a.out.Workflows[row.Step.WorkflowID] = row.Step.WorkflowName
		}
	}
	a.collectProfiles(in)
	for _, e := range in.Events {
		if a.scope.Window.contains(e.OccurredAt) {
			a.out.ModelCost[e.Model] += e.Cost
		}
	}
}

// collectProfiles offers every profile whose filter would match work in range:
// usage recorded there, or a turn or child agent that ran during it.
func (a *Aggregator) collectProfiles(in Input) {
	add := func(profile string, matches bool) {
		if profile != "" && matches {
			a.out.Profiles[profile] = true
		}
	}
	window := a.scope.Window
	// Interval ends follow the calculator, which needs the closing evidence.
	resolver := &builder{in: in, pauses: map[string][]Pause{}}
	resolver.closedPeriods()
	resolver.indexPauses()
	ends := map[string]time.Time{}
	for _, turn := range in.Turns {
		span, _ := resolver.turnSpan(turn)
		ends[turn.ID] = span.End
		add(turn.ProfileID, window.overlaps(span.Start, span.End))
	}
	for _, child := range in.Children {
		if span, ok := childSpan(child, ends); ok {
			add(child.ProfileID, window.overlaps(span.Start, span.End))
		}
	}
	for _, event := range in.Events {
		add(event.ProfileID, window.contains(event.OccurredAt))
	}
}

func (a *Aggregator) inWorkflow(row Row) bool {
	return a.scope.WorkflowID == "" || row.Step.WorkflowID == a.scope.WorkflowID
}

func (a *Aggregator) step(name StepName) *StepStats {
	stats := a.steps[name.Key]
	if stats == nil {
		stats = &StepStats{Step: name}
		a.steps[name.Key] = stats
	} else if stats.Step.Position < 0 && name.Position >= 0 {
		stats.Step = name
	}
	return stats
}

func (a *Aggregator) addSteps(task TaskInfo, windowed Report) {
	counted, returned := false, false
	for _, row := range windowed.Steps {
		if !a.inWorkflow(row) || (len(row.Visits) == 0 && !hasWork(row.Measure)) {
			continue
		}
		counted = true
		stats := a.step(row.Step)
		stats.Measure.Add(row.Measure)
		stats.Tasks++
		stats.Visits += len(row.Visits)
		for _, visit := range row.Visits {
			if visit.Number > 1 {
				returned = true
				a.out.Repeat.Add(visit.Measure.Usage)
			}
		}
		a.addTaskRow(task, row.Step.Key, row.Measure, len(row.Visits))
		a.out.Totals.Add(row.Measure)
	}
	if un := windowed.Unattributed; un != nil && a.scope.WorkflowID == "" && hasWork(*un) {
		counted = true
		if a.out.Unattributed == nil {
			a.out.Unattributed = &StepStats{Step: StepName{Key: UnattributedStepKey, Position: -1}}
		}
		a.out.Unattributed.Measure.Add(*un)
		a.out.Unattributed.Tasks++
		a.addTaskRow(task, UnattributedStepKey, *un, 0)
		a.out.Totals.Add(*un)
	}
	if counted {
		a.out.Tasks++
	}
	if returned {
		a.out.ReturnTasks++
	}
}

func (a *Aggregator) addTaskRow(task TaskInfo, key string, measure Measure, visits int) {
	if a.scope.TaskStep != key {
		return
	}
	a.out.TaskRows = append(a.out.TaskRows, TaskContribution{TaskInfo: task, Measure: measure, Visits: visits})
}

// addSamples records the full agent time of visits that ended in range. A
// visit whose work all predates the range still counts.
func (a *Aggregator) addSamples(lifetime Report) {
	for _, row := range lifetime.Steps {
		for _, visit := range row.Visits {
			end := visit.ExitedAt
			if end == nil {
				end = visit.ClosedAt
			}
			spent := visit.Measure.AgentTime
			if end != nil && a.scope.Window.contains(*end) && spent.Value > 0 && !spent.IsPartial() {
				a.samples[row.Step.Key] = append(a.samples[row.Step.Key], spent.Value)
			}
		}
	}
}

// completedAt is the latest completion that no later closure change undid.
func completedAt(closures []Closure) (time.Time, bool) {
	var at time.Time
	found := false
	for _, closure := range closures {
		if closure.Kind == closureCompleted {
			at, found = closure.At, true
		} else {
			found = false
		}
	}
	return at, found
}

func (a *Aggregator) addCompletion(in Input, lifetime Report) {
	at, ok := completedAt(in.Closures)
	if !ok || !a.scope.Window.contains(at) {
		return
	}
	var usage Usage
	// With a filter, only tasks with matching work belong to the cohort.
	matched := a.scope.WorkflowID == "" && !a.scope.Filtered()
	for _, row := range lifetime.Steps {
		if a.inWorkflow(row) {
			matched = true
			usage.Add(row.Measure.Usage)
		}
	}
	if a.scope.WorkflowID == "" && lifetime.Unattributed != nil {
		matched = true
		usage.Add(lifetime.Unattributed.Usage)
	}
	if !matched {
		return
	}
	a.out.Completed.Add(usage)
	a.out.CompletedTasks++
	bucket := a.bucket(at)
	point := a.trend[bucket]
	if point == nil {
		point = &CompletionPoint{Start: bucket}
		a.trend[bucket] = point
	}
	point.Tasks++
	point.Usage.Add(usage)
}

func (a *Aggregator) bucket(at time.Time) time.Time {
	year, month, day := at.UTC().Date()
	if a.scope.Monthly {
		day = 1
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Result orders the report. Call it once.
func (a *Aggregator) Result() Aggregate {
	out := a.out
	for key, stats := range a.steps {
		stats.summarize(a.samples[key])
		out.Steps = append(out.Steps, *stats)
	}
	sort.Slice(out.Steps, func(i, j int) bool { return stepLess(out.Steps[i].Step, out.Steps[j].Step) })
	for _, point := range a.trend {
		out.Trend = append(out.Trend, *point)
	}
	sort.Slice(out.Trend, func(i, j int) bool { return out.Trend[i].Start.Before(out.Trend[j].Start) })
	sort.Slice(out.TaskRows, func(i, j int) bool {
		a, z := out.TaskRows[i], out.TaskRows[j]
		if a.Measure.Usage.CostSum != z.Measure.Usage.CostSum {
			return a.Measure.Usage.CostSum > z.Measure.Usage.CostSum
		}
		return a.ID < z.ID
	})
	return out
}

// stepLess orders live steps by workflow and position, then removed steps by
// name, then the unverified row.
func stepLess(a, z StepName) bool {
	if a.Other != z.Other {
		return z.Other
	}
	if (a.Position >= 0) != (z.Position >= 0) {
		return a.Position >= 0
	}
	if a.WorkflowName != z.WorkflowName {
		return a.WorkflowName < z.WorkflowName
	}
	if a.WorkflowID != z.WorkflowID {
		return a.WorkflowID < z.WorkflowID
	}
	if a.Position != z.Position {
		return a.Position < z.Position
	}
	if a.Name != z.Name {
		return a.Name < z.Name
	}
	return a.Key < z.Key
}

// summarize computes the median and the nearest-rank P90.
func (s *StepStats) summarize(samples []int64) {
	n := len(samples)
	s.Samples = n
	if n == 0 {
		return
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	median := (samples[(n-1)/2] + samples[n/2]) / 2
	p90 := samples[(9*n+9)/10-1]
	s.Median, s.P90 = &median, &p90
}
