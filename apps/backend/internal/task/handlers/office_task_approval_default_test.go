package handlers

import (
	"context"
	"errors"
	"testing"
)

type stubOfficeTaskPolicy struct {
	required bool
	err      error
}

func (s *stubOfficeTaskPolicy) GetRequireApprovalForTaskCompletion(
	_ context.Context, _ string,
) (bool, error) {
	return s.required, s.err
}

func TestApplyOfficeTaskApprovalDefault_SnapshotsEnabledPolicy(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{required: true}}
	metadata, err := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if err != nil {
		t.Fatalf("apply default: %v", err)
	}
	if got, ok := metadata[OfficeTaskApprovalMetadataKey]; !ok || got != true {
		t.Fatalf("metadata = %v, want %s=true", metadata, OfficeTaskApprovalMetadataKey)
	}
}

func TestApplyOfficeTaskApprovalDefault_PreservesExplicitOverride(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{required: true}}
	metadata, err := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", map[string]interface{}{
		OfficeTaskApprovalMetadataKey: false,
	})
	if err != nil {
		t.Fatalf("apply default: %v", err)
	}
	if got := metadata[OfficeTaskApprovalMetadataKey]; got != false {
		t.Fatalf("override = %v, want false", got)
	}
}

func TestApplyOfficeTaskApprovalDefault_DisabledPolicyAddsNothing(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{required: false}}
	metadata, err := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if err != nil {
		t.Fatalf("apply default: %v", err)
	}
	if _, ok := metadata[OfficeTaskApprovalMetadataKey]; ok {
		t.Fatalf("metadata = %v, want no approval snapshot", metadata)
	}
}

func TestApplyOfficeTaskApprovalDefault_ReadFailureAbortsCreation(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{err: errors.New("read failed")}}
	metadata, err := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if err == nil {
		t.Fatal("expected policy read failure")
	}
	if metadata != nil {
		t.Fatalf("metadata = %v, want nil on read failure", metadata)
	}
}
