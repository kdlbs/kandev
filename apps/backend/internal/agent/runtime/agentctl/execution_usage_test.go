package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/usage"
)

func TestExecutionUsageAdmissionErrorRefusesOnlyMeasuredLimits(t *testing.T) {
	if err := ExecutionUsageAdmissionError(nil); err != nil {
		t.Fatalf("missing report must admit: %v", err)
	}
	if err := ExecutionUsageAdmissionError(&usage.ExecutionUsageReport{Reason: "account_unknown"}); err != nil {
		t.Fatalf("unknown usage must admit: %v", err)
	}
	if err := ExecutionUsageAdmissionError(&usage.ExecutionUsageReport{BindingChanged: true, Reason: "binding_changed"}); err != nil {
		t.Fatalf("a changed binding is unknown usage and must admit: %v", err)
	}
	reset := time.Now().Add(time.Hour)
	err := ExecutionUsageAdmissionError(&usage.ExecutionUsageReport{SourceKnown: true, Limited: true, BlockingWindow: "5h", ResetAt: &reset})
	var routing *routingerr.Error
	if !errors.As(err, &routing) || routing.Code != routingerr.CodeQuotaLimited || !routing.FallbackAllowed || !routing.AutoRetryable || routing.ResetHint == nil {
		t.Fatalf("measured limit error = %#v", err)
	}
	err = ExecutionUsageAdmissionError(&usage.ExecutionUsageReport{SourceKnown: true, Limited: true})
	if !errors.As(err, &routing) || routing.AutoRetryable {
		t.Fatalf("a limit without a proved reset must not be auto-retryable: %#v", err)
	}
}

func TestExecutionUsagePolicyTravelsOnlyWhenAttached(t *testing.T) {
	if policy := executionUsagePolicyFromContext(context.Background()); policy != nil {
		t.Fatalf("plain context carried policy %+v", policy)
	}
	if ctx := WithExecutionUsagePolicy(context.Background(), nil); executionUsagePolicyFromContext(ctx) != nil {
		t.Fatal("a nil policy must keep the legacy configure payload")
	}
	source := &usage.ExecutionUsagePolicy{ProfileID: "p", AgentID: "codex-acp", ExecutorType: "local"}
	ctx := WithExecutionUsagePolicy(context.Background(), source)
	source.ProfileID = "mutated"
	if got := executionUsagePolicyFromContext(ctx); got == nil || got.ProfileID != "p" {
		t.Fatalf("attached policy = %+v", got)
	}
}
