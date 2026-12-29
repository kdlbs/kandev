package stepusage

import (
	"sort"
	"time"
)

// Visit is one accepted entry into a step and its measurements.
type Visit struct {
	ID     int64
	StepID string
	// Number counts visits to this step from 1; a number above 1 is a return.
	Number    int
	EnteredAt time.Time
	// ExitedAt is nil while the task is still in the step.
	ExitedAt *time.Time
	// ClosedAt ends a visit that the task's closing ended, when recorded.
	ClosedAt *time.Time
	// Current marks the visit of an open task's present step.
	Current  bool
	Measure  Measure
	Sessions []string
	Profiles []string
	Models   []string
	Child    Usage
}

// Row is one step, or the combined unverified row, across its visits.
type Row struct {
	Step StepName
	// current and entered order rows: current workflow steps, then first entry.
	current bool
	entered time.Time

	Measure    Measure
	Visits     []Visit
	VisitCount int
	// Unresolved is work known to belong to the step but to no visit.
	Unresolved Measure
}

// Report is one task's breakdown.
type Report struct {
	AsOf         time.Time
	UsageSource  string
	UsagePending bool
	// Activity is empty when no agent runs and nothing waits for a person.
	Activity     Activity
	WorkflowName string
	SessionCount int
	ClosedAt     *time.Time
	Totals       Measure
	Steps        []Row
	// Unattributed is nil when all work has step evidence.
	Unattributed *Measure
	VisitCount   int
	// HiddenVisits counts visits outside the returned page and NextBefore is
	// the cursor for the next older page.
	HiddenVisits int
	NextBefore   int64
}

// Activity tells whether agent time is growing at the report time.
type Activity string

const (
	ActivityRunning        Activity = "running"
	ActivityWaitingForUser Activity = "waiting_for_user"
)

type visitState struct {
	visit Visit
	// bounds are the open periods in which intervals count.
	bounds     []Span
	transition Transition
	legacy     bool
	timeGap    bool
	sessions   map[string]bool
	profiles   map[string]bool
	models     map[string]bool
	exit       time.Time
}

type interval struct {
	span    Span
	session string
	profile string
}

type builder struct {
	in   Input
	opts Options

	visits  []*visitState
	byID    map[int64]*visitState
	turns   map[string]Turn
	pauses  map[string][]Pause
	unknown map[string]bool
	// unknownUntil bounds how late a turn with an unknown end can have run.
	unknownUntil map[string]time.Time
	turnUse      map[string]*turnUsage
	active       []Span
	agent        []interval
	unres        map[string]*Measure
	unattrib     Measure
	hasUn        bool
	gapSteps     map[string]bool
	// unknownEnd is set when a closed task has no recorded closing time.
	unknownEnd bool
	closedAt   *time.Time
}

type turnUsage struct {
	events, unpriced int
	models           map[string]bool
}

// Build calculates one task's report.
func Build(in Input, opts Options) Report {
	b := &builder{
		in: in, opts: opts,
		byID: map[int64]*visitState{}, turns: map[string]Turn{}, pauses: map[string][]Pause{},
		unknown: map[string]bool{}, turnUse: map[string]*turnUsage{},
		unres: map[string]*Measure{}, gapSteps: map[string]bool{},
		unknownUntil: map[string]time.Time{},
	}
	b.buildVisits()
	b.indexEvents()
	b.indexPauses()
	b.buildIntervals()
	b.assignEvents()
	b.assignTurns()
	b.measureTime()
	return b.report()
}

// closedPeriods replays closure events into cut spans.
func (b *builder) closedPeriods() (cuts []Span) {
	var since *time.Time
	for _, closure := range b.in.Closures {
		at := closure.At
		switch {
		case closure.Kind != closureReopened:
			if since == nil {
				since = &at
			}
		case since != nil:
			cuts = append(cuts, Span{*since, at})
			since = nil
		}
	}
	status := b.in.Status
	if !status.Closed {
		return cuts
	}
	if since == nil && status.ArchivedOnly && status.ArchivedAt != nil {
		since = status.ArchivedAt
	}
	if since == nil {
		b.unknownEnd = true
		return cuts
	}
	b.closedAt = since
	return append(cuts, Span{*since, b.in.Now})
}

func (b *builder) buildVisits() {
	cuts := b.closedPeriods()
	counts := map[string]int{}
	for i, t := range b.in.Transitions {
		if t.StepID == "" {
			continue
		}
		counts[t.StepID]++
		v := &visitState{
			visit:      Visit{ID: t.ID, StepID: t.StepID, Number: counts[t.StepID], EnteredAt: t.OccurredAt},
			transition: t, legacy: t.WorkspaceID == "",
			sessions: map[string]bool{}, profiles: map[string]bool{}, models: map[string]bool{},
			exit: b.in.Now,
		}
		if i+1 < len(b.in.Transitions) {
			exit := b.in.Transitions[i+1].OccurredAt
			v.visit.ExitedAt, v.exit = &exit, exit
		} else {
			v.visit.Current = !b.in.Status.Closed
			v.visit.ClosedAt = b.closedAt
		}
		v.bounds = subtract([]Span{{t.OccurredAt, v.exit}}, cuts)
		if w := b.opts.Window; !w.From.IsZero() || !w.To.IsZero() {
			from, to := w.From, w.To
			if to.IsZero() {
				to = b.in.Now
			}
			v.bounds = intersect(v.bounds, []Span{{from, to}})
		}
		b.visits = append(b.visits, v)
		b.byID[t.ID] = v
	}
}

func (b *builder) indexEvents() {
	events := b.in.Events
	if b.in.NativeEvents != nil {
		events = b.in.NativeEvents
	}
	for _, e := range events {
		if e.TurnID == "" {
			continue
		}
		use := b.turnUse[e.TurnID]
		if use == nil {
			use = &turnUsage{models: map[string]bool{}}
			b.turnUse[e.TurnID] = use
		}
		use.events++
		use.models[e.Model] = true
		if e.CostSource == CostSourceUnpriced {
			use.unpriced++
		}
	}
}

func (b *builder) turnMatches(turnID, profile string) bool {
	if b.opts.Profile != "" && profile != b.opts.Profile {
		return false
	}
	if b.opts.Model == "" {
		return true
	}
	use := b.turnUse[turnID]
	return use != nil && use.models[b.opts.Model]
}

// turnSpan resolves a turn's interval. An unrecorded end has no duration. An
// open turn runs to now only while its session does; a session waiting for
// input stopped it at its open pause.
func (b *builder) turnSpan(t Turn) (Span, bool) {
	unknown := Span{t.StartedAt, t.StartedAt}
	if t.EndUnknown {
		return unknown, true
	}
	if t.EndedAt != nil {
		return Span{t.StartedAt, *t.EndedAt}, false
	}
	if b.unknownEnd {
		return unknown, true
	}
	if t.Live {
		return Span{t.StartedAt, b.in.Now}, false
	}
	if paused := b.openPause(t.ID); paused != nil && t.Waiting {
		return Span{t.StartedAt, *paused}, false
	}
	return unknown, true
}

// openPause returns the start of the turn's earliest unresolved pause.
func (b *builder) openPause(turnID string) *time.Time {
	var earliest *time.Time
	for _, p := range b.pauses[turnID] {
		if p.EndedAt == nil && (earliest == nil || p.StartedAt.Before(*earliest)) {
			earliest = &p.StartedAt
		}
	}
	return earliest
}

// activity reports what the task is doing at the report time.
func (b *builder) activity() Activity {
	if b.in.Status.Closed {
		return ""
	}
	running := func(t Turn) bool { return t.EndedAt == nil && !t.EndUnknown && t.Live }
	waiting := b.in.WaitingForInput
	for _, t := range b.in.Turns {
		if !running(t) {
			continue
		}
		if b.openPause(t.ID) == nil {
			return ActivityRunning
		}
		waiting = true
	}
	for _, c := range b.in.Children {
		if t, ok := b.turns[c.TurnID]; ok && c.EndedAt == nil && running(t) {
			return ActivityRunning
		}
	}
	if waiting {
		return ActivityWaitingForUser
	}
	return ""
}

// childSpan resolves a child agent's interval. An unsettled child runs as long
// as its turn does, and has no interval without one.
func childSpan(c Child, turnEnds map[string]time.Time) (Span, bool) {
	if c.EndedAt != nil {
		return Span{c.StartedAt, *c.EndedAt}, true
	}
	end, ok := turnEnds[c.TurnID]
	return Span{c.StartedAt, end}, ok
}

func (b *builder) indexPauses() {
	for _, p := range b.in.Pauses {
		b.pauses[p.TurnID] = append(b.pauses[p.TurnID], p)
	}
}

// buildIntervals collects execution intervals with their pauses removed.
func (b *builder) buildIntervals() {
	ends := map[string]time.Time{}
	for _, t := range b.in.Turns {
		b.turns[t.ID] = t
		span, unknown := b.turnSpan(t)
		b.unknown[t.ID] = unknown
		ends[t.ID] = span.End
		// Only the turn itself waits during its pauses; its children keep running.
		b.addInterval(t.ID, t.SessionID, t.ProfileID, subtract([]Span{span}, b.pauseSpans(t.ID, span.End)))
	}
	b.boundUnknownTurns()
	for _, c := range b.in.Children {
		if span, ok := childSpan(c, ends); ok {
			b.addInterval(c.TurnID, c.SessionID, c.ProfileID, []Span{span})
		}
	}
	b.active = union(b.active)
}

func (b *builder) pauseSpans(turnID string, fallbackEnd time.Time) []Span {
	var spans []Span
	for _, p := range b.pauses[turnID] {
		end := fallbackEnd
		if p.EndedAt != nil {
			end = *p.EndedAt
		}
		spans = append(spans, Span{p.StartedAt, end})
	}
	return spans
}

// boundUnknownTurns limits each turn without a recorded end to the start of
// its session's next turn, which proves the turn had stopped.
func (b *builder) boundUnknownTurns() {
	for id, unknown := range b.unknown {
		if !unknown {
			continue
		}
		t, until := b.turns[id], b.in.Now
		for _, next := range b.in.Turns {
			if next.SessionID == t.SessionID && next.StartedAt.After(t.StartedAt) && next.StartedAt.Before(until) {
				until = next.StartedAt
			}
		}
		b.unknownUntil[id] = until
	}
}

func (b *builder) addInterval(turnID, session, profile string, spans []Span) {
	if !b.turnMatches(turnID, profile) {
		return
	}
	for _, s := range spans {
		b.active = append(b.active, s)
		b.agent = append(b.agent, interval{span: s, session: session, profile: profile})
	}
}

// owner resolves a stamp to a visit, to a step with no visit, or to nothing.
func (b *builder) owner(stamp Stamp) (*visitState, string) {
	if v, ok := b.byID[stamp.TransitionID]; ok {
		return v, v.visit.StepID
	}
	return nil, stamp.StepID
}

func (b *builder) unresolved(stepID string) *Measure {
	if stepID == "" {
		b.hasUn = true
		return &b.unattrib
	}
	m := b.unres[stepID]
	if m == nil {
		m = &Measure{}
		b.unres[stepID] = m
	}
	return m
}

func (b *builder) assignEvents() {
	for _, e := range b.in.Events {
		turn, hasTurn := b.turns[e.TurnID]
		stamp := e.Stamp
		if stamp.empty() && hasTurn {
			stamp = turn.Stamp
		}
		v, stepID := b.owner(stamp)
		if e.TurnID != "" && !hasTurn {
			// The turn's timing is gone, so its step's agent time is incomplete.
			if v != nil {
				v.timeGap = true
			} else if stepID != "" {
				b.gapSteps[stepID] = true
			}
		}
		if !b.opts.Window.contains(e.OccurredAt) ||
			(b.opts.Profile != "" && e.ProfileID != b.opts.Profile) ||
			(b.opts.Model != "" && e.Model != b.opts.Model) {
			continue
		}
		var measure *Measure
		if v != nil {
			measure = &v.visit.Measure
			addName(v.sessions, e.SessionID)
			addName(v.profiles, e.ProfileID)
			addName(v.models, e.Model)
			if e.NativeScope == NativeScopeChild {
				v.visit.Child.addEvent(e)
			}
		} else {
			measure = b.unresolved(stepID)
		}
		measure.Usage.addEvent(e)
	}
}

func (b *builder) assignTurns() {
	for _, t := range b.in.Turns {
		if !b.opts.Window.contains(t.StartedAt) || !b.turnMatches(t.ID, t.ProfileID) {
			continue
		}
		v, stepID := b.owner(t.Stamp)
		var measure *Measure
		if v != nil {
			measure = &v.visit.Measure
			addName(v.sessions, t.SessionID)
			addName(v.profiles, t.ProfileID)
		} else {
			measure = b.unresolved(stepID)
		}
		measure.Turns++
		use := b.turnUse[t.ID]
		if use != nil && use.unpriced > 0 {
			measure.UnpricedTurns++
		}
		if use != nil && use.unpriced == 0 && !b.unknown[t.ID] {
			measure.CoveredTurns++
		}
	}
}

// overlapsUnknown reports whether a turn without a recorded end may have run
// during v.
func (b *builder) overlapsUnknown(v *visitState) bool {
	for id, until := range b.unknownUntil {
		t := b.turns[id]
		if t.StartedAt.Before(v.exit) && b.turnMatches(id, t.ProfileID) &&
			(until.After(v.visit.EnteredAt) || !t.StartedAt.Before(v.visit.EnteredAt)) {
			return true
		}
	}
	return false
}

func (b *builder) measureTime() {
	for _, v := range b.visits {
		agentTime := known(millis(intersect(b.active, v.bounds)))
		agentTime.Partial = v.legacy || v.timeGap || b.gapSteps[v.visit.StepID] || b.overlapsUnknown(v)
		v.visit.Measure.AgentTime = agentTime
		for _, iv := range b.agent {
			if len(intersect([]Span{iv.span}, v.bounds)) > 0 {
				addName(v.sessions, iv.session)
				addName(v.profiles, iv.profile)
			}
		}
	}
}

func addName(set map[string]bool, name string) {
	if name != "" {
		set[name] = true
	}
}

func names(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// inScope keeps visits with matching work, and without a filter also those
// entered in the window.
func (b *builder) inScope(v *visitState) bool {
	return hasWork(v.visit.Measure) || (!b.opts.Filtered() && b.opts.Window.contains(v.visit.EnteredAt))
}

func (b *builder) report() Report {
	out := Report{AsOf: b.in.Now, Activity: b.activity(), ClosedAt: b.closedAt}
	if workflow, ok := b.in.Workflows[b.in.CurrentWorkflowID]; ok && workflow.WorkspaceID == b.in.WorkspaceID {
		out.WorkflowName = workflow.Name
	}
	sessions := map[string]bool{}
	for _, t := range b.in.Turns {
		addName(sessions, t.SessionID)
	}
	out.SessionCount = len(sessions)

	rows := b.rows()
	for _, row := range rows {
		out.Totals.Add(row.Measure)
		out.VisitCount += row.VisitCount
		out.Steps = append(out.Steps, *row)
	}
	if b.hasUn {
		un := b.unattrib
		out.Unattributed = &un
		out.Totals.Add(un)
	}
	sort.SliceStable(out.Steps, func(i, j int) bool {
		a, z := out.Steps[i], out.Steps[j]
		if a.current != z.current {
			return a.current
		}
		if a.current && a.Step.Position != z.Step.Position {
			return a.Step.Position < z.Step.Position
		}
		if a.entered.IsZero() != z.entered.IsZero() {
			return z.entered.IsZero()
		}
		if !a.entered.Equal(z.entered) {
			return a.entered.Before(z.entered)
		}
		return a.Step.Key < z.Step.Key
	})
	return out
}

// stepSnapshot finds the latest ledger row for a step with no resolved visit.
func (b *builder) stepSnapshot(stepID string) Transition {
	for i := len(b.in.Transitions) - 1; i >= 0; i-- {
		if b.in.Transitions[i].StepID == stepID {
			return b.in.Transitions[i]
		}
	}
	return Transition{StepID: stepID}
}

func (b *builder) rows() []*Row {
	byKey := map[string]*Row{}
	var order []*Row
	rowFor := func(stepID string, snapshot Transition) *Row {
		name := ResolveStep(b.in.WorkspaceID, stepID, snapshot, b.in.Steps, b.in.Workflows)
		row := byKey[name.Key]
		if row == nil {
			row = &Row{Step: name, current: name.Position >= 0 && name.WorkflowID == b.in.CurrentWorkflowID}
			byKey[name.Key] = row
			order = append(order, row)
		}
		return row
	}
	for _, v := range b.visits {
		if !b.inScope(v) {
			continue
		}
		row := rowFor(v.visit.StepID, v.transition)
		if row.entered.IsZero() {
			row.entered = v.visit.EnteredAt
		}
		v.visit.Sessions, v.visit.Profiles, v.visit.Models = names(v.sessions), names(v.profiles), names(v.models)
		row.Measure.Add(v.visit.Measure)
		// A visit is identified by its row, so a foreign step ID never leaves.
		visit := v.visit
		visit.StepID = row.Step.Key
		row.Visits = append(row.Visits, visit)
		row.VisitCount++
	}
	steps := make([]string, 0, len(b.unres))
	for stepID := range b.unres {
		steps = append(steps, stepID)
	}
	sort.Strings(steps)
	for _, stepID := range steps {
		row := rowFor(stepID, b.stepSnapshot(stepID))
		row.Unresolved.Add(*b.unres[stepID])
		row.Measure.Add(*b.unres[stepID])
	}
	return order
}

// UnresolvedRows counts step rows holding work that no visit can be named
// for.
func (r Report) UnresolvedRows() int {
	count := 0
	for _, row := range r.Steps {
		if u := row.Unresolved; u.Turns > 0 || u.Usage.Events > 0 {
			count++
		}
	}
	return count
}

// Page keeps the newest limit visits older than before (0 means newest) and
// records how many older ones remain. Totals are unaffected.
func (r *Report) Page(before int64, limit int) {
	var ids []int64
	for _, row := range r.Steps {
		for _, v := range row.Visits {
			if before == 0 || v.ID < before {
				ids = append(ids, v.ID)
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
	var oldest int64
	if len(ids) > limit {
		r.HiddenVisits = len(ids) - limit
		oldest = ids[limit-1]
		r.NextBefore = oldest
	}
	for i := range r.Steps {
		kept := r.Steps[i].Visits[:0:0]
		for _, v := range r.Steps[i].Visits {
			if (before == 0 || v.ID < before) && v.ID >= oldest {
				kept = append(kept, v)
			}
		}
		r.Steps[i].Visits = kept
	}
}
