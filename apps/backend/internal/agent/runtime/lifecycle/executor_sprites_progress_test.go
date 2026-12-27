package lifecycle

import "testing"

// @covers AC-TASKS-SESSION-PREPARATION-PROGRESS-001.1
func TestSpritesProgressReporterTagsControllerUploadStage(t *testing.T) {
	var (
		gotStep  PrepareStep
		gotIndex int
		gotTotal int
	)
	report := newSpritesStepReporter(func(step PrepareStep, index, total int) {
		gotStep = step
		gotIndex = index
		gotTotal = total
	}, newSpritesProgressPlan(false))

	report(spriteStepUploadAgentctl, PrepareStep{
		Name:   "Uploading agent controller",
		Status: PrepareStepRunning,
	})

	if gotStep.Kind != string(spriteStepUploadAgentctl) {
		t.Fatalf("step kind = %q, want %q", gotStep.Kind, spriteStepUploadAgentctl)
	}
	if gotIndex != 3 || gotTotal != 8 {
		t.Fatalf("step index and total = %d/%d, want 3/8", gotIndex, gotTotal)
	}
}
