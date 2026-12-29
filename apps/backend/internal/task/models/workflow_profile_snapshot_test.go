package models

import (
	"errors"
	"testing"
)

func TestWorkflowProfileSnapshotEncodeDecodeAndLookup(t *testing.T) {
	snapshot := &WorkflowProfileSnapshot{
		WorkflowID:       " wf-1 ",
		DefaultProfileID: " profile-default ",
		Steps: []WorkflowProfileSnapshotStep{
			{StepID: " implement ", ProfileID: " profile-luna "},
			{StepID: "review", ProfileID: ""},
		},
	}
	raw, err := EncodeWorkflowProfileSnapshot(snapshot)
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	decoded, err := DecodeWorkflowProfileSnapshot(raw)
	if err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if decoded.WorkflowID != "wf-1" || decoded.DefaultProfileID != "profile-default" {
		t.Fatalf("decoded = %#v", decoded)
	}
	if profile, ok := decoded.StepProfile("implement"); !ok || profile != "profile-luna" {
		t.Fatalf("implement = %q, %v", profile, ok)
	}
	if profile, ok := decoded.StepProfile("review"); !ok || profile != "" {
		t.Fatalf("review = %q, %v; want recorded empty profile", profile, ok)
	}
	if _, ok := decoded.StepProfile("later"); ok {
		t.Fatal("unrecorded step reported as recorded")
	}
}

func TestWorkflowProfileSnapshotRejectsMalformedRecords(t *testing.T) {
	for _, raw := range []string{`{"workflow_id":""}`, `{"workflow_id":"wf","steps":[{"step_id":""}]}`, `{"workflow_id":"wf","steps":[{"step_id":"a"},{"step_id":"a"}]}`} {
		if _, err := DecodeWorkflowProfileSnapshot(raw); !errors.Is(err, ErrMalformedWorkflowProfileSnapshot) {
			t.Fatalf("DecodeWorkflowProfileSnapshot(%s) error = %v", raw, err)
		}
	}
	empty, err := DecodeWorkflowProfileSnapshot("null")
	if err != nil || empty != nil {
		t.Fatalf("null decode = %#v, %v; want nil, nil", empty, err)
	}
}
