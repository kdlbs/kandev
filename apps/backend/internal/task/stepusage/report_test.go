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
		turn("a", 1, 0, 20), turn("b", 1, 10, 30), // parallel: 30 active, 40 agent
		turn("c", 1, 35, 45), // crosses into review
		turn("d", 3, 60, 80),
	}
	in.Pauses = []Pause{{TurnID: "d", Kind: ReasonUserInput, StartedAt: at(65), EndedAt: atp(70)}}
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
	if first.Elapsed.Value != minutes(40) || first.Active.Value != minutes(35) ||
		first.Agent.Value != minutes(45) || first.Waiting.Value != minutes(5) || first.Turns != 3 {
		t.Fatalf("first visit = %+v", first)
	}
	if second.Elapsed.Value != minutes(30) || second.Active.Value != minutes(15) ||
		second.Waiting.Value != minutes(15) || impl.Visits[1].Reasons[ReasonUserInput] != minutes(5) {
		t.Fatalf("second visit = %+v reasons %v", second, impl.Visits[1].Reasons)
	}
	// Usage follows the originating turn while time splits at the boundary.
	review := row(t, report, "review")
	if review.Measure.Active.Value != minutes(5) || review.Measure.Turns != 0 || review.Measure.Usage.Events != 0 {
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
	in.Closures = []Closure{{Kind: "cancelled", At: at(70)}, {Kind: "reopened", At: at(80)}}
	report := Build(in, Options{})
	visit := row(t, report, "impl").Visits[1]
	if visit.Measure.Elapsed.Value != minutes(20) || len(visit.Segments) != 2 {
		t.Fatalf("visit = %+v", visit)
	}
	report.Page(0, 2)
	if report.HiddenVisits != 1 || report.NextBefore != 2 || report.Totals.Elapsed.Value != minutes(80) ||
		row(t, report, "impl").VisitCount != 2 || len(row(t, report, "impl").Visits) != 1 {
		t.Fatalf("page = %+v", report)
	}
}

func TestStepUsageReportUnknownTime(t *testing.T) {
	legacy := func() Input {
		in := fixture()
		for i := range in.Transitions {
			in.Transitions[i].WorkspaceID = ""
		}
		return in
	}
	t.Run("completed without a closing event", func(t *testing.T) {
		in := fixture()
		in.Status = TaskStatus{Closed: true}
		in.Turns = []Turn{{ID: "open", Stamp: Stamp{TransitionID: 3}, StartedAt: at(60), Live: true}}
		first := Build(in, Options{})
		in.Now = at(90 + 24*60)
		second := Build(in, Options{})
		last := row(t, second, "impl").Visits[1].Measure
		if last.Elapsed.Known || last.Waiting.Known || last.Active.Value != 0 || !last.Active.Partial {
			t.Fatalf("last visit = %+v", last)
		}
		if first.Totals.Elapsed != second.Totals.Elapsed || !second.Totals.Elapsed.IsPartial() ||
			first.Totals.Active.Value != second.Totals.Active.Value {
			t.Fatalf("closed report moved: %+v %+v", first.Totals, second.Totals)
		}
	})
	t.Run("reopened after an unrecorded closing", func(t *testing.T) {
		in := fixture()
		in.Closures = []Closure{{Kind: closureReopened, At: at(50)}}
		report := Build(in, Options{})
		if row(t, report, "review").Measure.Elapsed.Known || !row(t, report, "impl").Measure.Elapsed.Known {
			t.Fatalf("report = %+v", report.Steps)
		}
	})
	t.Run("archived only", func(t *testing.T) {
		in := fixture()
		in.Status = TaskStatus{Closed: true, ArchivedOnly: true, ArchivedAt: atp(75)}
		report := Build(in, Options{})
		if got := row(t, report, "impl").Visits[1].Measure.Elapsed.Value; got != minutes(15) {
			t.Fatalf("elapsed = %d", got)
		}
	})
	t.Run("legacy visit and lost turn", func(t *testing.T) {
		in := legacy()
		in.Events = []Event{{TurnID: "gone", Stamp: Stamp{StepID: "review"}, Cost: 5, CostSource: "list"}}
		report := Build(in, Options{})
		review := row(t, report, "review")
		if review.Measure.Waiting.Known || !review.Measure.Active.IsPartial() ||
			!report.Totals.Elapsed.IsPartial() || review.Unresolved.Usage.CostSum != 5 {
			t.Fatalf("review = %+v", review.Measure)
		}
	})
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
	if filtered.Totals.Usage.CostSum != 2 || filtered.Totals.Active.Value != minutes(20) || filtered.Totals.Elapsed.Known {
		t.Fatalf("filtered = %+v", filtered.Totals)
	}
	windowed := Build(in, Options{Window: Window{From: at(10), To: at(30)}})
	if windowed.Totals.Elapsed.Value != minutes(20) || windowed.Totals.Active.Value != minutes(10) ||
		windowed.Totals.Turns != 0 || windowed.Totals.Usage.CostSum != 2 || windowed.VisitCount != 1 {
		t.Fatalf("windowed = %+v", windowed.Totals)
	}
}

func TestStepUsageReportChildRunsThroughParentPause(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{turn("d", 3, 60, 80)}
	in.Children = []Child{{TurnID: "d", SessionID: "s-d", ProfileID: "p", StartedAt: at(60), EndedAt: atp(80)}}
	in.Pauses = []Pause{{TurnID: "d", Kind: ReasonUserInput, StartedAt: at(65), EndedAt: atp(75)}}
	visit := row(t, Build(in, Options{}), "impl").Visits[1]
	if visit.Measure.Active.Value != minutes(20) || visit.Measure.Waiting.Value != minutes(10) ||
		visit.Reasons[ReasonUserInput] != 0 {
		t.Fatalf("visit = %+v reasons %v", visit.Measure, visit.Reasons)
	}
}

func TestStepUsageReportUnknownTurnReachesLaterVisits(t *testing.T) {
	in := fixture()
	in.Turns = []Turn{{ID: "lost", SessionID: "s", Stamp: Stamp{TransitionID: 1}, StartedAt: at(10), EndUnknown: true}}
	review := row(t, Build(in, Options{}), "review").Measure
	if review.Waiting.Known || !review.Active.IsPartial() {
		t.Fatalf("review = %+v", review)
	}
	// The session's next turn proves the lost one had stopped.
	next := turn("next", 1, 30, 35)
	next.SessionID = "s"
	in.Turns = append(in.Turns, next)
	review = row(t, Build(in, Options{}), "review").Measure
	if !review.Waiting.Known || review.Active.IsPartial() {
		t.Fatalf("bounded review = %+v", review)
	}
}

func TestStepUsageReportUnrecordedClosing(t *testing.T) {
	in := fixture()
	in.Status = TaskStatus{Closed: true}
	report := Build(in, Options{})
	last := row(t, report, "impl").Visits[1]
	if len(last.Segments) != 0 || !last.Measure.ClosingUnknown || !report.Totals.ClosingUnknown {
		t.Fatalf("last visit = %+v", last)
	}
	// Time up to now does not place the visit in a later range.
	later := Build(in, Options{Window: Window{From: at(70), To: at(90)}})
	if later.VisitCount != 0 {
		t.Fatalf("later range = %+v", later.Steps)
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

func TestStepUsageReportClosedAtEntry(t *testing.T) {
	in := fixture()
	in.Status = TaskStatus{Closed: true}
	in.Closures = []Closure{{Kind: "completed", At: at(60)}}
	window := Window{From: at(50), To: in.Now}
	aggregator := NewAggregator(Scope{Options: Options{Window: window}})
	if err := aggregator.Add(TaskInfo{ID: "A"}, &Evidence{Input: in}); err != nil {
		t.Fatal(err)
	}
	for _, step := range aggregator.Result().Steps {
		if step.Step.Key == "impl" && step.Visits == 1 && step.Samples == 1 && *step.Median == 0 {
			return
		}
	}
	t.Fatalf("steps = %+v", aggregator.Result().Steps)
}
