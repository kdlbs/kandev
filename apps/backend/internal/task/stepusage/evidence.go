package stepusage

import (
	"errors"
	"fmt"
)

// ErrMismatch reports a breakdown that disagrees with the task's accepted
// usage or turn count. Rows are never adjusted to match.
var ErrMismatch = errors.New("workflow step usage does not reconcile")

// Ledger holds amounts computed independently of the calculator.
type Ledger struct {
	Tokens       int64
	CostSubcents int64
	Events       int64
	// Turns is a separate distinct count of filtered live and retained turns.
	Turns int
}

// Evidence is one task's calculator input and the amounts its report must
// reconcile with, read from the same snapshot.
type Evidence struct {
	Input    Input
	Ledger   Ledger
	Selected *Selection
}

type Selection struct {
	Lifetime []Event
	Dated    []Event
}

// UsageInput selects published metrics for the requested period. Turn and
// timing evidence remains the task ledger's own.
func (e Evidence) UsageInput(window Window) Input {
	in := e.Input
	if e.Selected != nil {
		in.NativeEvents = in.Events
		in.Events = e.Selected.Lifetime
		if !window.From.IsZero() || !window.To.IsZero() {
			in.Events = e.Selected.Dated
		}
	}
	return in
}

// Reconcile compares an unfiltered, unwindowed report with the ledger.
func (e Evidence) Reconcile(report Report) error {
	usage := report.Totals.Usage
	if usage.Tokens.Total != e.Ledger.Tokens || usage.CostSum != e.Ledger.CostSubcents ||
		int64(usage.Events) != e.Ledger.Events || report.Totals.Turns != e.Ledger.Turns {
		return fmt.Errorf("%w: report tokens=%d cost=%d events=%d turns=%d, ledger tokens=%d cost=%d events=%d turns=%d",
			ErrMismatch, usage.Tokens.Total, usage.CostSum, usage.Events, report.Totals.Turns,
			e.Ledger.Tokens, e.Ledger.CostSubcents, e.Ledger.Events, e.Ledger.Turns)
	}
	return nil
}
