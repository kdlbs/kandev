package stepusage

import "testing"

// aggregateEvidence is two tasks: A returns to Implement and is still open, B
// completed in Review at minute 50.
func aggregateEvidence() map[string]*Evidence {
	a := fixture()
	a.Turns = []Turn{turn("a", 1, 0, 20), turn("d", 3, 60, 80)}
	a.Events = []Event{
		{TurnID: "a", Model: "m1", Cost: 100, CostSource: "list", OccurredAt: at(5)},
		{TurnID: "d", Model: "m2", Cost: 50, CostSource: "list", OccurredAt: at(61)},
	}
	b := fixture()
	b.Transitions = b.Transitions[:2]
	b.Transitions[1].OccurredAt = at(30)
	b.Status = TaskStatus{Closed: true}
	b.Closures = []Closure{{Kind: "completed", At: at(50)}}
	b.Turns = []Turn{turn("e", 1, 10, 30), turn("f", 2, 30, 40)}
	b.Events = []Event{
		{TurnID: "e", Model: "m1", Cost: 200, CostSource: "list", OccurredAt: at(10)},
		{TurnID: "f", Model: "m1", Cost: 40, CostSource: "list", OccurredAt: at(35)},
	}
	evidence := func(in Input) *Evidence {
		ledger := Ledger{Turns: len(in.Turns), Events: int64(len(in.Events))}
		for _, e := range in.Events {
			ledger.CostSubcents += e.Cost
		}
		return &Evidence{Input: in, Ledger: ledger}
	}
	return map[string]*Evidence{"A": evidence(a), "B": evidence(b)}
}

func aggregate(t *testing.T, scope Scope) Aggregate {
	t.Helper()
	aggregator := NewAggregator(scope)
	evidence := aggregateEvidence()
	for _, id := range []string{"A", "B"} {
		if err := aggregator.Add(TaskInfo{ID: id}, evidence[id]); err != nil {
			t.Fatal(err)
		}
	}
	return aggregator.Result()
}

func TestWorkflowUsageAggregate(t *testing.T) {
	window := Window{From: at(25), To: at(90)}

	t.Run("range", func(t *testing.T) {
		got := aggregate(t, Scope{Options: Options{Window: window}, TaskStep: "impl"})
		impl, review := got.Steps[0], got.Steps[1]
		if impl.Step.Key != "impl" || impl.Tasks != 2 || impl.Visits != 2 || impl.Measure.Turns != 1 ||
			impl.Measure.AgentTime.Value != minutes(25) ||
			impl.Measure.Usage.CostSum != 50 {
			t.Fatalf("implement = %+v", impl)
		}
		// Full agent time of visits that ended in range. A's work predates it.
		if impl.Samples != 2 || *impl.Median != minutes(20) || *impl.P90 != minutes(20) {
			t.Fatalf("implement percentiles = %d %v %v", impl.Samples, impl.Median, impl.P90)
		}
		// A only passed through Review, so it adds no sample.
		if review.Tasks != 2 || review.Measure.AgentTime.Value != minutes(10) || review.Samples != 1 ||
			*review.Median != minutes(10) {
			t.Fatalf("review = %+v", review)
		}
		if got.Totals.Usage.CostSum != 90 || got.Tasks != 2 || got.ReturnTasks != 1 || got.Repeat.CostSum != 50 {
			t.Fatalf("summary = %+v", got)
		}
		if got.CompletedTasks != 1 || got.Completed.CostSum != 240 || len(got.Trend) != 1 ||
			got.Trend[0].Tasks != 1 || !got.Trend[0].Start.Equal(t0.Truncate(24*60*60*1e9)) {
			t.Fatalf("cohort = %+v %+v", got.Completed, got.Trend)
		}
		if len(got.TaskRows) != 2 || got.TaskRows[0].ID != "A" ||
			got.TaskRows[0].Measure.Usage.CostSum+got.TaskRows[1].Measure.Usage.CostSum != impl.Measure.Usage.CostSum ||
			got.TaskRows[0].Visits+got.TaskRows[1].Visits != impl.Visits {
			t.Fatalf("task rows = %+v", got.TaskRows)
		}
	})

	t.Run("model filter", func(t *testing.T) {
		got := aggregate(t, Scope{Options: Options{Window: window, Model: "m2"}})
		if len(got.Steps) != 1 || got.Tasks != 1 || got.Totals.Usage.CostSum != 50 || got.Totals.Turns != 1 {
			t.Fatalf("filtered = %+v", got)
		}
		impl := got.Steps[0]
		// The only m2 visit is still open.
		if impl.Measure.AgentTime.Value != minutes(20) || impl.Median != nil {
			t.Fatalf("filtered times = %+v", impl)
		}
		if m1 := aggregate(t, Scope{Options: Options{Window: window, Model: "m1"}}).Steps[0]; m1.Samples != 2 ||
			*m1.Median != minutes(20) {
			t.Fatalf("filtered percentiles = %+v", m1)
		}
		// B never used m2, so it is not part of the cohort.
		if got.CompletedTasks != 0 || got.ModelCost["m1"] != 40 || got.ModelCost["m2"] != 50 {
			t.Fatalf("filtered cohort = %d %v", got.CompletedTasks, got.ModelCost)
		}
	})

	t.Run("workflow filter", func(t *testing.T) {
		got := aggregate(t, Scope{Options: Options{Window: window}, WorkflowID: "elsewhere"})
		if len(got.Steps) != 0 || got.Tasks != 0 || got.CompletedTasks != 0 || got.Workflows["wf"] != "Feature" {
			t.Fatalf("other workflow = %+v", got)
		}
	})

	t.Run("percentiles", func(t *testing.T) {
		var stats StepStats
		stats.summarize([]int64{10, 1, 9, 2, 8, 3, 7, 4, 6, 5, 11})
		if *stats.Median != 6 || *stats.P90 != 10 {
			t.Fatalf("median = %d p90 = %d", *stats.Median, *stats.P90)
		}
	})
}

func TestWorkflowUsageAggregateOffersStampOnlyWorkflows(t *testing.T) {
	in := fixture()
	in.Transitions = nil
	in.Events = []Event{{Stamp: Stamp{StepID: "impl"}, Cost: 3, CostSource: "list", OccurredAt: at(5)}}
	aggregator := NewAggregator(Scope{})
	if err := aggregator.Add(TaskInfo{ID: "A"}, &Evidence{Input: in, Ledger: Ledger{Events: 1, CostSubcents: 3}}); err != nil {
		t.Fatal(err)
	}
	if got := aggregator.Result().Workflows["wf"]; got != "Feature" {
		t.Fatalf("workflow option = %q", got)
	}
}

func TestWorkflowUsageAggregateOffersProfilesWorkingInRange(t *testing.T) {
	in := fixture()
	crossing := turn("a", 1, 0, 20)
	crossing.ProfileID = "crossing"
	in.Turns = []Turn{crossing}
	// An unsettled child runs to the end of its turn.
	in.Children = []Child{{TurnID: "a", ProfileID: "child", StartedAt: at(5)}}
	in.Events = []Event{{ProfileID: "event-only", Stamp: Stamp{TransitionID: 1}, Cost: 3, CostSource: "list",
		OccurredAt: at(15)}}
	evidence := &Evidence{Input: in, Ledger: Ledger{Turns: 1, Events: 1, CostSubcents: 3}}
	scope := Scope{Options: Options{Window: Window{From: at(10), To: at(90)}}, TaskStep: "impl"}
	report := func(profile string) Aggregate {
		scope.Profile = profile
		aggregator := NewAggregator(scope)
		if err := aggregator.Add(TaskInfo{ID: "A"}, evidence); err != nil {
			t.Fatal(err)
		}
		return aggregator.Result()
	}
	if got := report("").Profiles; !got["crossing"] || !got["event-only"] || !got["child"] {
		t.Fatalf("profiles = %v", got)
	}
	if got := report("crossing").TaskRows; len(got) != 1 || got[0].Measure.AgentTime.Value != minutes(10) {
		t.Fatalf("crossing rows = %+v", got)
	}
	if got := report("child").TaskRows; len(got) != 1 || got[0].Measure.AgentTime.Value != minutes(10) {
		t.Fatalf("child rows = %+v", got)
	}
	if got := report("event-only").TaskRows; len(got) != 1 || got[0].Measure.Usage.CostSum != 3 {
		t.Fatalf("event rows = %+v", got)
	}
}
