package stepusage

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func at(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }

func atp(minutes int) *time.Time { v := at(minutes); return &v }

func minutes(n int) int64 { return int64(n) * 60_000 }

// fixture is impl (0-40), review (40-60), impl again (60-now=90).
func fixture() Input {
	return Input{
		Now: at(90), WorkspaceID: "ws", CurrentWorkflowID: "wf",
		Transitions: []Transition{
			{ID: 1, WorkflowID: "wf", StepID: "impl", WorkspaceID: "ws", StepName: "Implement", OccurredAt: at(0)},
			{ID: 2, WorkflowID: "wf", StepID: "review", WorkspaceID: "ws", StepName: "Review", OccurredAt: at(40)},
			{ID: 3, WorkflowID: "wf", StepID: "impl", WorkspaceID: "ws", StepName: "Implement", OccurredAt: at(60)},
		},
		Steps: map[string]LiveStep{
			"impl":   {Name: "Implement", WorkflowID: "wf", WorkspaceID: "ws", Position: 0},
			"review": {Name: "Review", WorkflowID: "wf", WorkspaceID: "ws", Position: 1},
		},
		Workflows: map[string]LiveWorkflow{"wf": {Name: "Feature", WorkspaceID: "ws"}},
	}
}

func turn(id string, visit int64, start, end int) Turn {
	return Turn{ID: id, SessionID: "s-" + id, ProfileID: "p", Stamp: Stamp{TransitionID: visit},
		StartedAt: at(start), EndedAt: atp(end)}
}

func row(t *testing.T, r Report, key string) Row {
	t.Helper()
	for _, row := range r.Steps {
		if row.Step.Key == key {
			return row
		}
	}
	t.Fatalf("no row %q", key)
	return Row{}
}

func TestStepUsageReport(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{
		turn("a", 1, 0, 20), turn("b", 1, 10, 30), // parallel: 30 minutes together
		turn("c", 1, 35, 45), // crosses into review
		turn("d", 3, 60, 80),
	}
	in.Pauses = []Pause{{TurnID: "d", StartedAt: at(65), EndedAt: atp(70)}}
	in.Events = []Event{
		{TurnID: "c", Cost: 100, CostSource: "list", Tokens: Tokens{Total: 10}, OccurredAt: at(45)},
		{TurnID: "c", Cost: 0, CostSource: CostSourceUnpriced, NativeScope: NativeScopeChild, OccurredAt: at(45)},
	}
	report := Build(in, Options{})

	impl := row(t, report, "impl")
	if impl.VisitCount != 2 || impl.Visits[1].Number != 2 || !impl.Visits[1].Current {
		t.Fatalf("visits = %+v", impl.Visits)
	}
	first, second := impl.Visits[0].Measure, impl.Visits[1].Measure
	if first.AgentTime.Value != minutes(35) || first.Turns != 3 {
		t.Fatalf("first visit = %+v", first)
	}
	if second.AgentTime.Value != minutes(15) {
		t.Fatalf("second visit = %+v", second)
	}
	// Usage follows the originating turn while time splits at the boundary.
	review := row(t, report, "review")
	if review.Measure.AgentTime.Value != minutes(5) || review.Measure.Turns != 0 || review.Measure.Usage.Events != 0 {
		t.Fatalf("review = %+v", review.Measure)
	}
	cost := impl.Measure.Usage.Cost()
	if cost.Value != 100 || !cost.IsPartial() || impl.Visits[0].Child.Events != 1 || impl.Measure.UnpricedTurns != 1 {
		t.Fatalf("cost = %+v child = %+v", cost, impl.Visits[0].Child)
	}
	if report.Totals.Turns != 4 || report.Totals.Usage.Events != 2 || report.WorkflowName != "Feature" {
		t.Fatalf("totals = %+v", report.Totals)
	}
}

func TestStepUsageReportClosedPeriodsAndPages(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{turn("d", 3, 60, 85)}
	in.Closures = []Closure{{Kind: "cancelled", At: at(70)}, {Kind: "reopened", At: at(80)}}
	report := Build(in, Options{})
	if got := row(t, report, "impl").Visits[1].Measure.AgentTime.Value; got != minutes(15) {
		t.Fatalf("agent time = %d", got)
	}
	report.Page(0, 2)
	if report.HiddenVisits != 1 || report.NextBefore != 2 || report.Totals.AgentTime.Value != minutes(15) ||
		row(t, report, "impl").VisitCount != 2 || len(row(t, report, "impl").Visits) != 1 {
		t.Fatalf("page = %+v", report)
	}
}

func TestStepUsageReportUnknownTime(t *testing.T) {
	t.Run("completed without a closing event", func(t *testing.T) {
		in := fixture()
		in.Status = TaskStatus{Closed: true}
		in.Turns = []Turn{{ID: "open", Stamp: Stamp{TransitionID: 3}, StartedAt: at(60), Live: true}}
		report := Build(in, Options{})
		last := row(t, report, "impl").Visits[1]
		if last.Measure.AgentTime.Value != 0 || !last.Measure.AgentTime.Partial || last.Current ||
			!report.Totals.AgentTime.IsPartial() || report.Activity != "" {
			t.Fatalf("last visit = %+v", last)
		}
	})
	t.Run("archived only", func(t *testing.T) {
		in := fixture()
		in.Status = TaskStatus{Closed: true, ArchivedOnly: true, ArchivedAt: atp(75)}
		in.Turns = []Turn{{ID: "open", Stamp: Stamp{TransitionID: 3}, StartedAt: at(60), Live: true}}
		if got := Build(in, Options{}).Totals.AgentTime.Value; got != minutes(15) {
			t.Fatalf("agent time = %d", got)
		}
	})
	t.Run("legacy visit and lost turn", func(t *testing.T) {
		in := fixture()
		in.Transitions[0].WorkspaceID = ""
		in.Events = []Event{{TurnID: "gone", Stamp: Stamp{StepID: "review"}, Cost: 5, CostSource: "list"}}
		report := Build(in, Options{})
		review, impl := row(t, report, "review"), row(t, report, "impl")
		if !review.Measure.AgentTime.IsPartial() || review.Unresolved.Usage.CostSum != 5 ||
			!impl.Visits[0].Measure.AgentTime.IsPartial() || impl.Visits[1].Measure.AgentTime.IsPartial() {
			t.Fatalf("review = %+v impl = %+v", review.Measure, impl.Visits)
		}
	})
}

// Agent time and activity at the report time for an open turn that started 30
// minutes ago.
func TestStepUsageReportOpenTurn(t *testing.T) {
	open := func(edit func(*Turn)) Turn {
		turn := Turn{ID: "open", SessionID: "s", Stamp: Stamp{TransitionID: 3}, StartedAt: at(60)}
		edit(&turn)
		return turn
	}
	live, waiting := func(t *Turn) { t.Live = true }, func(t *Turn) { t.Waiting = true }
	asked := []Pause{{TurnID: "open", StartedAt: at(70)}}
	answered := []Pause{{TurnID: "open", StartedAt: at(70), EndedAt: atp(75)}}
	for _, test := range []struct {
		name     string
		in       Input
		minutes  int
		partial  bool
		activity Activity
	}{
		{"running", Input{Turns: []Turn{open(live)}}, 30, false, ActivityRunning},
		{"answered", Input{Turns: []Turn{open(live)}, Pauses: answered}, 25, false, ActivityRunning},
		{"asking", Input{Turns: []Turn{open(live)}, Pauses: asked}, 10, false, ActivityWaitingForUser},
		{"waiting session", Input{Turns: []Turn{open(waiting)}, Pauses: asked, WaitingForInput: true}, 10, false,
			ActivityWaitingForUser},
		{"waiting without a recorded pause", Input{Turns: []Turn{open(waiting)}, WaitingForInput: true}, 0, true,
			ActivityWaitingForUser},
		{"child works while asking", Input{Turns: []Turn{open(live)}, Pauses: asked,
			Children: []Child{{TurnID: "open", StartedAt: at(65)}}}, 30, false, ActivityRunning},
		{"another agent works", Input{Turns: []Turn{open(waiting), {ID: "other", SessionID: "s2", StartedAt: at(80),
			Live: true}}, Pauses: asked, WaitingForInput: true}, 20, false, ActivityRunning},
		{"idle session", Input{Turns: []Turn{turn("done", 3, 60, 65)}, WaitingForInput: true}, 5, false,
			ActivityWaitingForUser},
		{"queued", Input{}, 0, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := fixture()
			in.Turns, in.Pauses, in.Children = test.in.Turns, test.in.Pauses, test.in.Children
			in.WaitingForInput = test.in.WaitingForInput
			report := Build(in, Options{})
			got := row(t, report, "impl").Visits[1].Measure.AgentTime
			if got.Value != minutes(test.minutes) || got.IsPartial() != test.partial || report.Activity != test.activity {
				t.Fatalf("agent time = %+v activity = %q", got, report.Activity)
			}
		})
	}
}

func TestStepUsageReportProvenance(t *testing.T) {
	in := fixture()
	in.Workflows = nil
	in.Steps = nil
	in.Transitions[1].WorkspaceID = "elsewhere"
	in.Events = []Event{{Cost: 7, CostSource: "list"}}
	report := Build(in, Options{})
	other := row(t, report, OtherStepKey)
	if other.Step.Name != "" || other.VisitCount != 1 || row(t, report, "impl").Step.Name != "Implement" {
		t.Fatalf("rows = %+v", report.Steps)
	}
	if report.Unattributed == nil || report.Unattributed.Usage.CostSum != 7 {
		t.Fatalf("unattributed = %+v", report.Unattributed)
	}
}

func TestStepUsageReportFilteredWindow(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{turn("a", 1, 0, 20), turn("d", 3, 60, 80)}
	in.Events = []Event{
		{TurnID: "a", Model: "m1", Cost: 2, CostSource: "list", OccurredAt: at(20)},
		{TurnID: "d", Model: "m2", Cost: 3, CostSource: "list", OccurredAt: at(80)},
	}
	filtered := Build(in, Options{Model: "m1"})
	if filtered.Totals.Usage.CostSum != 2 || filtered.Totals.AgentTime.Value != minutes(20) {
		t.Fatalf("filtered = %+v", filtered.Totals)
	}
	windowed := Build(in, Options{Window: Window{From: at(10), To: at(30)}})
	if windowed.Totals.AgentTime.Value != minutes(10) ||
		windowed.Totals.Turns != 0 || windowed.Totals.Usage.CostSum != 2 || windowed.VisitCount != 1 {
		t.Fatalf("windowed = %+v", windowed.Totals)
	}
}

func TestStepUsageReportChildRunsThroughParentPause(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{turn("d", 3, 60, 80)}
	in.Children = []Child{{TurnID: "d", SessionID: "s-d", ProfileID: "p", StartedAt: at(60), EndedAt: atp(80)}}
	in.Pauses = []Pause{{TurnID: "d", StartedAt: at(65), EndedAt: atp(75)}}
	visit := row(t, Build(in, Options{}), "impl").Visits[1]
	if visit.Measure.AgentTime.Value != minutes(20) {
		t.Fatalf("visit = %+v", visit.Measure)
	}
}

func TestStepUsageReportUnknownTurnReachesLaterVisits(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{{ID: "lost", SessionID: "s", Stamp: Stamp{TransitionID: 1}, StartedAt: at(10), EndUnknown: true}}
	review := row(t, Build(in, Options{}), "review").Measure
	if !review.AgentTime.IsPartial() {
		t.Fatalf("review = %+v", review)
	}
	// The session's next turn proves the lost one had stopped.
	next := turn("next", 1, 30, 35)
	next.SessionID = "s"
	in.Turns = append(in.Turns, next)
	review = row(t, Build(in, Options{}), "review").Measure
	if review.AgentTime.IsPartial() {
		t.Fatalf("bounded review = %+v", review)
	}
}

func TestStepUsageReportZeroLengthVisitInRange(t *testing.T) {
	in := fixture()
	in.Transitions[2].OccurredAt = at(40) // Review is entered and left at once.
	report := Build(in, Options{Window: Window{From: at(30), To: at(90)}})
	if got := row(t, report, "review").VisitCount; got != 1 {
		t.Fatalf("visits = %d", got)
	}
}
