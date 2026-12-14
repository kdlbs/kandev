package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/sessionmodel"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"go.uber.org/zap"
)

func modelSelectionBootstrapFailure(
	policy StartModelPolicy,
	state *CachedModelState,
	effectiveModel, reason, attemptedModel string,
	cause error,
) *BootstrapFailure {
	code := models.AgentErrorCauseCodeModelSelectionFailed
	if reason == ModelSelectionReasonRequestedNotAdvertised {
		code = models.AgentErrorCauseCodeModelUnavailable
	}
	if effectiveModel == "" && state != nil {
		effectiveModel = state.CurrentModelID
	}
	promptNotSent := true
	return &BootstrapFailure{
		Code:           code,
		Reason:         reason,
		Detail:         bootstrapFailureDetail(code),
		RequestedModel: policy.Model,
		EffectiveModel: effectiveModel,
		AttemptedModel: attemptedModel,
		PromptNotSent:  &promptNotSent,
		Cause:          cause,
	}
}

// StartModelPolicy carries the profile's model-selection settings for the
// executor-authoritative policy applied at session start and when a fresh ACP
// session is created.
type StartModelPolicy struct {
	// Model is the configured start model (ACP model ID). Empty means "use
	// the agent's default" and does not produce a selection decision.
	Model string
	// FallbackModel is the optional single model to switch to when Model is
	// not advertised. It is used only when the executor advertises it.
	FallbackModel string
	// AutoFallback keeps selection best-effort after an advertised model
	// rejects SetModel. It does not bypass the executor catalog.
	AutoFallback bool
	// RequireExactModel makes the configured model an explicit identity
	// requirement. Dormant fallback settings and advertised variations do not
	// satisfy this policy.
	RequireExactModel bool
}

// ModelSelectionOutcome describes the executor-authoritative result.
type ModelSelectionOutcome string

const (
	ModelSelectionOutcomeNone             ModelSelectionOutcome = ""
	ModelSelectionOutcomeApplied          ModelSelectionOutcome = "applied"
	ModelSelectionOutcomeExplicitFallback ModelSelectionOutcome = "explicit_fallback"
	ModelSelectionOutcomeUniqueVariation  ModelSelectionOutcome = "unique_variation"
	ModelSelectionOutcomeProviderDefault  ModelSelectionOutcome = "provider_default"
)

// Reasons are stable values stored in warning metadata and consumed by the
// frontend. Keep them provider-neutral.
const (
	ModelSelectionReasonRequestedNotAdvertised      = "requested_not_advertised"
	ModelSelectionReasonFallbackNotAdvertised       = "fallback_not_advertised"
	ModelSelectionReasonCatalogEmpty                = "catalog_empty"
	ModelSelectionReasonSelectionUnsupported        = "selection_unsupported"
	ModelSelectionReasonSelectionFailedAutoFallback = "selection_failed_auto_fallback"
	ModelSelectionReasonUniqueVariationApplied      = "unique_variation_applied"
)

// ModelSelectionDecision is the single model-selection result shared by
// initial launch, context reset, and workspace rebind.
type ModelSelectionDecision struct {
	RequestedModel string                `json:"requested_model,omitempty"`
	FallbackModel  string                `json:"fallback_model,omitempty"`
	EffectiveModel string                `json:"effective_model,omitempty"`
	Outcome        ModelSelectionOutcome `json:"outcome"`
	Reason         string                `json:"reason,omitempty"`
	Warning        bool                  `json:"warning"`
	SetModelCalled bool                  `json:"set_model_called"`
}

// modelApplier abstracts the agentctl surface applyStartModelPolicy needs so
// tests can script SetModel without a live agentctl server.
type modelApplier interface {
	SetModel(ctx context.Context, modelID string) error
}

// advertisedModelIDs returns the session's currently advertised model IDs.
// An empty slice means the executor has no usable model catalog.
func advertisedModelIDs(state *CachedModelState) []string {
	if state == nil {
		return nil
	}
	ids := make([]string, 0, len(state.Models))
	for _, m := range state.Models {
		ids = append(ids, m.ModelID)
	}
	return ids
}

func containsModel(ids []string, id string) bool {
	for _, existing := range ids {
		if existing == id {
			return true
		}
	}
	return false
}

func uniqueAdvertisedModelVariation(requested string, advertised []string) string {
	if requested == "" || strings.ContainsAny(requested, "[]") {
		return ""
	}
	prefix := requested + "["
	candidates := make(map[string]struct{})
	for _, id := range advertised {
		if !strings.HasPrefix(id, prefix) || !strings.HasSuffix(id, "]") {
			continue
		}
		variant := strings.TrimSuffix(strings.TrimPrefix(id, prefix), "]")
		if variant == "" || strings.ContainsAny(variant, "[]") {
			continue
		}
		candidates[id] = struct{}{}
		if len(candidates) > 1 {
			return ""
		}
	}
	for candidate := range candidates {
		return candidate
	}
	return ""
}

func providerDefaultDecision(state *CachedModelState, policy StartModelPolicy, reason string) ModelSelectionDecision {
	decision := ModelSelectionDecision{
		RequestedModel: policy.Model,
		FallbackModel:  policy.FallbackModel,
		Outcome:        ModelSelectionOutcomeProviderDefault,
		Reason:         reason,
		Warning:        policy.Model != "",
	}
	if state != nil {
		decision.EffectiveModel = state.CurrentModelID
	}
	return decision
}

// isStartModelTransportError recognizes caller cancellation and typed loss of
// the backend's agent stream. Opaque ACP replies cannot attest transport loss:
// their messages can describe a provider-side model application failure.
func isStartModelTransportError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, agentctl.ErrAgentStreamNotConnected)
}

// applyStartModelPolicy applies the profile model only when the executor's
// ACP catalog advertises it. An exact profile fails closed when the requested
// model cannot be attested before inference. Compatible profiles preserve the
// legacy fallback order and may continue on the provider default with a
// warning when no authorized alternate model is available.
func applyStartModelPolicy(
	ctx context.Context,
	log *logger.Logger,
	applier modelApplier,
	state *CachedModelState,
	policy StartModelPolicy,
) (ModelSelectionDecision, error) {
	if strings.TrimSpace(policy.Model) == "" {
		if policy.RequireExactModel {
			cause := fmt.Errorf("exact model is required when RequireExactModel is enabled")
			return ModelSelectionDecision{}, modelSelectionBootstrapFailure(
				policy, state, "", models.AgentErrorCauseReasonSelectionMissing, "", cause,
			)
		}
		return ModelSelectionDecision{Outcome: ModelSelectionOutcomeNone}, nil
	}
	if policy.RequireExactModel || policy.AutoFallback {
		policy.FallbackModel = ""
	}

	decision := ModelSelectionDecision{
		RequestedModel: policy.Model,
		FallbackModel:  policy.FallbackModel,
	}
	advertised := advertisedModelIDs(state)
	if len(advertised) == 0 {
		return unavailableStartModel(state, policy, ModelSelectionReasonCatalogEmpty)
	}

	if !containsModel(advertised, policy.Model) {
		if policy.RequireExactModel {
			return unavailableStartModel(state, policy, ModelSelectionReasonRequestedNotAdvertised)
		}
		if !policy.AutoFallback && policy.FallbackModel != "" && containsModel(advertised, policy.FallbackModel) {
			return applyAdvertisedFallback(ctx, log, applier, state, policy, decision)
		}
		if variation := uniqueAdvertisedModelVariation(policy.Model, advertised); variation != "" {
			return applyUniqueAdvertisedVariation(ctx, log, applier, state, policy, decision, variation)
		}
		reason := ModelSelectionReasonRequestedNotAdvertised
		if !policy.AutoFallback && policy.FallbackModel != "" {
			reason = ModelSelectionReasonFallbackNotAdvertised
		}
		return unavailableStartModel(state, policy, reason)
	}

	decision.SetModelCalled = true
	if err := applier.SetModel(ctx, policy.Model); err != nil {
		if sessionmodel.IsMethodNotFound(err) {
			if policy.RequireExactModel {
				unsupported, unavailableErr := unavailableStartModel(state, policy, ModelSelectionReasonSelectionUnsupported)
				unsupported.SetModelCalled = true
				return unsupported, unavailableErr
			}
			if policy.AutoFallback {
				log.Debug("agent does not support model selection, continuing on provider default",
					zap.String("model", policy.Model), zap.Error(err))
				decision = providerDefaultDecision(state, policy, ModelSelectionReasonSelectionUnsupported)
				decision.SetModelCalled = true
				return decision, nil
			}
			unsupported, unavailableErr := unavailableStartModel(state, policy, ModelSelectionReasonSelectionUnsupported)
			unsupported.SetModelCalled = true
			return unsupported, unavailableErr
		}
		if policy.AutoFallback {
			log.Warn("failed to set profile model via ACP (auto-fallback)",
				zap.String("model", policy.Model), zap.Error(err))
			decision = providerDefaultDecision(state, policy, ModelSelectionReasonSelectionFailedAutoFallback)
			decision.SetModelCalled = true
			return decision, nil
		}
		if isStartModelTransportError(err) {
			return decision, err
		}
		return decision, modelSelectionBootstrapFailure(
			policy, state, "", models.AgentErrorCauseReasonApplicationFailed, policy.Model,
			fmt.Errorf("failed to set start model %q: %w", policy.Model, err),
		)
	}

	decision.EffectiveModel = policy.Model
	decision.Outcome = ModelSelectionOutcomeApplied
	return decision, nil
}

// unavailableStartModel permits provider-default inference only for profiles
// that explicitly authorize it. The error contains stable, provider-neutral
// evidence and never includes executor configuration or transport details.
func unavailableStartModel(
	state *CachedModelState,
	policy StartModelPolicy,
	reason string,
) (ModelSelectionDecision, error) {
	decision := providerDefaultDecision(state, policy, reason)
	if !policy.RequireExactModel {
		return decision, nil
	}
	causeText := fmt.Sprintf("requested model %q is unavailable (reason: %s)", policy.Model, reason)
	if decision.EffectiveModel == "" {
		return decision, modelSelectionBootstrapFailure(
			policy, state, "", reason, "", fmt.Errorf("%s", causeText),
		)
	}
	return decision, modelSelectionBootstrapFailure(
		policy, state, decision.EffectiveModel, reason, "",
		fmt.Errorf("requested model %q is unavailable (reason: %s, effective model: %q)",
			policy.Model, reason, decision.EffectiveModel),
	)
}

func applyUniqueAdvertisedVariation(
	ctx context.Context,
	log *logger.Logger,
	applier modelApplier,
	state *CachedModelState,
	policy StartModelPolicy,
	decision ModelSelectionDecision,
	variation string,
) (ModelSelectionDecision, error) {
	decision.FallbackModel = ""
	decision.SetModelCalled = true
	if err := applier.SetModel(ctx, variation); err != nil {
		if sessionmodel.IsMethodNotFound(err) || policy.AutoFallback {
			decision = providerDefaultDecision(state, policy, ModelSelectionReasonSelectionUnsupported)
			decision.SetModelCalled = true
			return decision, nil
		}
		if isStartModelTransportError(err) {
			return decision, err
		}
		return decision, modelSelectionBootstrapFailure(
			policy, state, "", models.AgentErrorCauseReasonApplicationFailed, variation,
			fmt.Errorf("failed to set unique model variation %q: %w", variation, err),
		)
	}
	decision.EffectiveModel = variation
	decision.Outcome = ModelSelectionOutcomeUniqueVariation
	decision.Reason = ModelSelectionReasonUniqueVariationApplied
	decision.Warning = true
	log.Info("start model unavailable, using unique advertised variation",
		zap.String("start_model", policy.Model),
		zap.String("variation_model", variation))
	return decision, nil
}

func applyAdvertisedFallback(
	ctx context.Context,
	log *logger.Logger,
	applier modelApplier,
	state *CachedModelState,
	policy StartModelPolicy,
	decision ModelSelectionDecision,
) (ModelSelectionDecision, error) {
	decision.SetModelCalled = true
	if err := applier.SetModel(ctx, policy.FallbackModel); err != nil {
		if sessionmodel.IsMethodNotFound(err) {
			if policy.RequireExactModel {
				unsupported, unavailableErr := unavailableStartModel(state, policy, ModelSelectionReasonSelectionUnsupported)
				unsupported.SetModelCalled = true
				return unsupported, unavailableErr
			}
			return providerDefaultDecision(state, policy, ModelSelectionReasonSelectionUnsupported), nil
		}
		if isStartModelTransportError(err) {
			return decision, err
		}
		return decision, modelSelectionBootstrapFailure(
			policy, state, "", models.AgentErrorCauseReasonApplicationFailed, policy.FallbackModel,
			fmt.Errorf("failed to set fallback model %q: %w", policy.FallbackModel, err),
		)
	}
	decision.EffectiveModel = policy.FallbackModel
	decision.Outcome = ModelSelectionOutcomeExplicitFallback
	decision.Reason = ModelSelectionReasonRequestedNotAdvertised
	decision.Warning = true
	log.Info("start model unavailable, using advertised fallback model",
		zap.String("start_model", policy.Model),
		zap.String("fallback_model", policy.FallbackModel))
	return decision, nil
}
