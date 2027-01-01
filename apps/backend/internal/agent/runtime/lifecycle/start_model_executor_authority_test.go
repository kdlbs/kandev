package lifecycle

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestApplyStartModelPolicyExecutorAuthority(t *testing.T) {
	tests := []struct {
		name          string
		state         *CachedModelState
		policy        StartModelPolicy
		applierErrors []error
		wantCalls     []string
		wantOutcome   ModelSelectionOutcome
		wantReason    string
		wantEffective string
		wantWarning   bool
		wantErr       string
	}{
		{
			name:    "exact model absent fails without calling executor",
			state:   modelState("executor-default"),
			policy:  StartModelPolicy{Model: "host-only-model", RequireExactModel: true},
			wantErr: `requested model "host-only-model" is unavailable (reason: requested_not_advertised)`,
		},
		{
			name:    "exact model with empty catalog fails without calling executor",
			state:   &CachedModelState{},
			policy:  StartModelPolicy{Model: "host-only-model", FallbackModel: "fallback", RequireExactModel: true},
			wantErr: `requested model "host-only-model" is unavailable (reason: catalog_empty)`,
		},
		{
			name:    "exact model with nil catalog state fails without calling executor",
			state:   nil,
			policy:  StartModelPolicy{Model: "host-only-model", RequireExactModel: true},
			wantErr: `requested model "host-only-model" is unavailable (reason: catalog_empty)`,
		},
		{
			name:          "advertised fallback is applied",
			state:         modelState("fallback"),
			policy:        StartModelPolicy{Model: "host-only-model", FallbackModel: "fallback"},
			wantCalls:     []string{"fallback"},
			wantOutcome:   ModelSelectionOutcomeExplicitFallback,
			wantReason:    ModelSelectionReasonRequestedNotAdvertised,
			wantEffective: "fallback",
			wantWarning:   true,
		},
		{
			name:          "compatible advertised fallback method not supported uses provider default",
			state:         modelState("fallback"),
			policy:        StartModelPolicy{Model: "host-only-model", FallbackModel: "fallback"},
			applierErrors: []error{methodNotFoundErr()},
			wantCalls:     []string{"fallback"},
			wantOutcome:   ModelSelectionOutcomeProviderDefault,
			wantReason:    ModelSelectionReasonSelectionUnsupported,
			wantWarning:   true,
		},
		{
			name:    "unadvertised fallback fails",
			state:   modelState("executor-default"),
			policy:  StartModelPolicy{Model: "host-only-model", FallbackModel: "host-fallback", RequireExactModel: true},
			wantErr: `requested model "host-only-model" is unavailable (reason: requested_not_advertised)`,
		},
		{
			name:          "advertised requested model is applied",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", RequireExactModel: true},
			wantCalls:     []string{"requested"},
			wantOutcome:   ModelSelectionOutcomeApplied,
			wantEffective: "requested",
		},
		{
			name:          "exact model selection unsupported fails",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", RequireExactModel: true},
			applierErrors: []error{methodNotFoundErr()},
			wantCalls:     []string{"requested"},
			wantErr:       `requested model "requested" is unavailable (reason: selection_unsupported)`,
		},
		{
			name:          "auto fallback allows unsupported model selection",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", AutoFallback: true},
			applierErrors: []error{methodNotFoundErr()},
			wantCalls:     []string{"requested"},
			wantOutcome:   ModelSelectionOutcomeProviderDefault,
			wantReason:    ModelSelectionReasonSelectionUnsupported,
			wantWarning:   true,
		},
		{
			name:        "auto fallback allows absent requested model",
			state:       modelState("executor-default"),
			policy:      StartModelPolicy{Model: "host-only-model", AutoFallback: true},
			wantOutcome: ModelSelectionOutcomeProviderDefault,
			wantReason:  ModelSelectionReasonRequestedNotAdvertised,
			wantWarning: true,
		},
		{
			name:        "auto fallback ignores configured fallback model",
			state:       modelState("executor-default", "fallback"),
			policy:      StartModelPolicy{Model: "host-only-model", FallbackModel: "fallback", AutoFallback: true},
			wantOutcome: ModelSelectionOutcomeProviderDefault,
			wantReason:  ModelSelectionReasonRequestedNotAdvertised,
			wantWarning: true,
		},
		{
			name:          "advertised apply error is explicit",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", FallbackModel: "fallback", RequireExactModel: true},
			applierErrors: []error{errors.New("rejected")},
			wantCalls:     []string{"requested"},
			wantErr:       `failed to set start model "requested"`,
		},
		{
			name:          "exact selection overrides auto fallback after advertised apply error",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", AutoFallback: true, RequireExactModel: true},
			applierErrors: []error{errors.New("rejected")},
			wantCalls:     []string{"requested"},
			wantErr:       `failed to set start model "requested"`,
		},
		{
			name:          "auto fallback warns after advertised apply error",
			state:         modelState("requested"),
			policy:        StartModelPolicy{Model: "requested", AutoFallback: true},
			applierErrors: []error{errors.New("rejected")},
			wantCalls:     []string{"requested"},
			wantOutcome:   ModelSelectionOutcomeProviderDefault,
			wantReason:    ModelSelectionReasonSelectionFailedAutoFallback,
			wantWarning:   true,
		},
		{
			name:          "compatible profile selects one advertised variation",
			state:         modelState("executor-default", "requested[1m]"),
			policy:        StartModelPolicy{Model: "requested"},
			wantCalls:     []string{"requested[1m]"},
			wantOutcome:   ModelSelectionOutcomeUniqueVariation,
			wantReason:    ModelSelectionReasonUniqueVariationApplied,
			wantEffective: "requested[1m]",
			wantWarning:   true,
		},
		{
			name:    "strict profile rejects advertised variation",
			state:   modelState("executor-default", "requested[1m]"),
			policy:  StartModelPolicy{Model: "requested", RequireExactModel: true},
			wantErr: `requested model "requested" is unavailable (reason: requested_not_advertised)`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applier := &fakeModelApplier{errs: tt.applierErrors}
			decision, err := applyStartModelPolicy(
				context.Background(), newPolicyTestLogger(), applier, tt.state, tt.policy,
			)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want substring %q", err, tt.wantErr)
				}
			}
			if !reflect.DeepEqual(applier.calls, tt.wantCalls) {
				t.Errorf("SetModel calls = %v, want %v", applier.calls, tt.wantCalls)
			}
			if tt.wantErr != "" {
				return
			}
			if decision.Outcome != tt.wantOutcome {
				t.Errorf("outcome = %q, want %q", decision.Outcome, tt.wantOutcome)
			}
			if decision.Reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", decision.Reason, tt.wantReason)
			}
			if decision.EffectiveModel != tt.wantEffective {
				t.Errorf("effective model = %q, want %q", decision.EffectiveModel, tt.wantEffective)
			}
			if decision.Warning != tt.wantWarning {
				t.Errorf("warning = %v, want %v", decision.Warning, tt.wantWarning)
			}
			if tt.policy.AutoFallback && decision.FallbackModel != "" {
				t.Errorf("auto-fallback fallback model = %q, want empty", decision.FallbackModel)
			}
		})
	}
}
