package models

import (
	"errors"
	"strings"
	"testing"
)

func TestSetWorkflowStepChoiceKeepsEqualBaselineAndPersistsAcrossValidation(t *testing.T) {
	chosen, err := SetWorkflowStepChoice(nil, "wf-1", "implement", "profile-a", "profile-b")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice: %v", err)
	}
	binding, ok := chosen.BindingFor("wf-1", "implement")
	if !ok || binding.SourceProfileID != "profile-a" || binding.ReplacementProfileID != "profile-b" {
		t.Fatalf("binding = %#v, %v", binding, ok)
	}
	if !binding.Chosen {
		t.Fatalf("move choice is not marked as chosen: %#v", binding)
	}
	if replacement, ok := chosen.ReplacementFor("wf-1", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("ReplacementFor = %q, %v", replacement, ok)
	}

	// Older readers validate a stored map containing an explicit choice equal
	// to its baseline; create-time normalization would have dropped it.
	savedSame, err := SetWorkflowStepChoice(chosen, "wf-1", "implement", "profile-b", "profile-b")
	if err != nil {
		t.Fatalf("equal choice: %v", err)
	}
	source, ok := savedSame.BindingFor("wf-1", "implement")
	if !ok || source.SourceProfileID != "profile-b" || source.ReplacementProfileID != "profile-b" {
		t.Fatalf("equal binding = %#v, %v", source, ok)
	}
	encoded, err := EncodeWorkflowAgentOverrides(savedSame)
	if err != nil {
		t.Fatalf("encode stored map: %v", err)
	}
	decoded, err := DecodeWorkflowAgentOverrides(encoded)
	if err != nil {
		t.Fatalf("older reader rejected stored map: %v", err)
	}
	if replacement, ok := decoded.ReplacementFor("wf-1", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("older reader replacement = %q, %v", replacement, ok)
	}

	// A step with no baseline stores the choice in both fields so an older
	// reader never sees an empty source profile.
	noBaseline, err := SetWorkflowStepChoice(nil, "wf-1", "review", "", "profile-c")
	if err != nil {
		t.Fatalf("no-baseline choice: %v", err)
	}
	binding, ok = noBaseline.BindingFor("wf-1", "review")
	if !ok || binding.SourceProfileID != "profile-c" || binding.ReplacementProfileID != "profile-c" {
		t.Fatalf("no-baseline binding = %#v, %v", binding, ok)
	}
	if encodedRaw, err := EncodeWorkflowAgentOverrides(noBaseline); err != nil || strings.Contains(encodedRaw, `"source_profile_id":""`) {
		t.Fatalf("encoded no-baseline map = %q, %v", encodedRaw, err)
	}
}

func TestSetWorkflowStepChoicePreservesOtherStepsReplacesOtherWorkflowAndClearsOnlyTarget(t *testing.T) {
	twoSteps, err := SetWorkflowStepChoice(nil, "wf-1", "analysis", "profile-a", "profile-b")
	if err != nil {
		t.Fatalf("analysis choice: %v", err)
	}
	twoSteps, err = SetWorkflowStepChoice(twoSteps, "wf-1", "implement", "profile-a", "profile-c")
	if err != nil {
		t.Fatalf("implement choice: %v", err)
	}
	if len(twoSteps.Steps) != 2 || twoSteps.Steps[0].StepID != "analysis" || twoSteps.Steps[1].StepID != "implement" {
		t.Fatalf("sorted steps = %#v", twoSteps.Steps)
	}
	cleared, err := SetWorkflowStepChoice(twoSteps, "wf-1", "implement", "", "")
	if err != nil {
		t.Fatalf("clear implement: %v", err)
	}
	if len(cleared.Steps) != 1 || cleared.Steps[0].StepID != "analysis" || cleared.Steps[0].ReplacementProfileID != "profile-b" {
		t.Fatalf("cleared steps = %#v", cleared.Steps)
	}
	replaced, err := SetWorkflowStepChoice(cleared, "wf-2", "review", "profile-d", "profile-e")
	if err != nil {
		t.Fatalf("replace workflow map: %v", err)
	}
	if replaced.WorkflowID != "wf-2" || len(replaced.Steps) != 1 || replaced.Steps[0].StepID != "review" ||
		replaced.Steps[0].ReplacementProfileID != "profile-e" {
		t.Fatalf("replaced map = %#v", replaced)
	}
	removed, err := SetWorkflowStepChoice(replaced, "wf-2", "review", "", "")
	if err != nil || removed != nil {
		t.Fatalf("remove last choice = %#v, %v", removed, err)
	}
}

func TestSetWorkflowStepChoiceRejectsMissingKeysAndNormalizesWhitespace(t *testing.T) {
	if _, err := SetWorkflowStepChoice(nil, "", "implement", "profile-a", "profile-b"); !errors.Is(err, ErrInvalidWorkflowAgentOverrides) {
		t.Fatalf("missing workflow error = %v", err)
	}
	if _, err := SetWorkflowStepChoice(nil, "wf-1", "", "profile-a", "profile-b"); !errors.Is(err, ErrInvalidWorkflowAgentOverrides) {
		t.Fatalf("missing step error = %v", err)
	}
	trimmed, err := SetWorkflowStepChoice(nil, "  wf-1  ", " implement ", " profile-a ", " profile-b ")
	if err != nil {
		t.Fatalf("trimmed choice: %v", err)
	}
	if trimmed.WorkflowID != "wf-1" || len(trimmed.Steps) != 1 ||
		trimmed.Steps[0].StepID != "implement" || trimmed.Steps[0].SourceProfileID != "profile-a" ||
		trimmed.Steps[0].ReplacementProfileID != "profile-b" {
		t.Fatalf("trimmed map = %#v", trimmed)
	}
}
