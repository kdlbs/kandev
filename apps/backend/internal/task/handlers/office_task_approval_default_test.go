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
	metadata := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if got, ok := metadata[OfficeTaskApprovalMetadataKey]; !ok || got != true {
		t.Fatalf("metadata = %v, want %s=true", metadata, OfficeTaskApprovalMetadataKey)
	}
}

func TestApplyOfficeTaskApprovalDefault_PreservesExplicitOverride(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{required: true}}
	metadata := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", map[string]interface{}{
		OfficeTaskApprovalMetadataKey: false,
	})
	if got := metadata[OfficeTaskApprovalMetadataKey]; got != false {
		t.Fatalf("override = %v, want false", got)
	}
}

func TestApplyOfficeTaskApprovalDefault_DisabledPolicyAddsNothing(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{required: false}}
	metadata := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if _, ok := metadata[OfficeTaskApprovalMetadataKey]; ok {
		t.Fatalf("metadata = %v, want no approval snapshot", metadata)
	}
}

func TestApplyOfficeTaskApprovalDefault_ReadFailureDoesNotPublishPolicy(t *testing.T) {
	h := &TaskHandlers{officeTaskPolicy: &stubOfficeTaskPolicy{err: errors.New("read failed")}}
	metadata := h.applyOfficeTaskApprovalDefault(context.Background(), "ws-1", nil)
	if _, ok := metadata[OfficeTaskApprovalMetadataKey]; ok {
		t.Fatalf("metadata = %v, want no approval snapshot on read failure", metadata)
	}
}
