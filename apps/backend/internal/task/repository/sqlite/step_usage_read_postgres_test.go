package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/testutil"
)

// TestPostgresStepUsage runs the SQLite step usage evidence and read cases
// against PostgreSQL, whose triggers and snapshot reads differ.
func TestPostgresStepUsage(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	cases := map[string]func(*testing.T, *Repository){
		"UsageStepAttribution":                 testUsageStepAttribution,
		"UsageStepAttributionSurvivesDeletion": testUsageStepAttributionSurvivesDeletion,
		"StepTransitionNames":                  testStepTransitionNames,
		"TaskClosureEvents":                    testTaskClosureEvents,
		"TaskTurnPauses":                       testTaskTurnPauses,
		"DeletedSessionIntervals":              testDeletedSessionIntervals,
		"AbandonTurnMarksUnknownEnd":           testAbandonTurnMarksUnknownEnd,
		"StepUsageReadDeletedSession":          testStepUsageReadDeletedSession,
		"StepUsageReadCorrections":             testStepUsageReadCorrections,
		"StepUsageReadProvenance":              testStepUsageReadProvenance,
		"StepUsageReadStampedStepNames":        testStepUsageReadStampedStepNames,
		"StepUsageReadChainedMoves":            testStepUsageReadChainedMoves,
		"StepUsageReadActivity":                testStepUsageReadActivity,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			db := testutil.OpenIsolatedPostgres(t, dsn)
			repo, err := NewWithDB(db, db, nil)
			if err != nil {
				t.Fatalf("initialize schema: %v", err)
			}
			run(t, repo)
		})
	}
}
