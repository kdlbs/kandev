package sqlite

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	ownershipAggregateSemantics = "usage-ownership-aggregate-v1"
	sessionCostUsageSource      = "plugin:kandev-session-cost"
)

type ownershipAggregateDimensions struct {
	BindingID             string                     `json:"binding_id"`
	ModelID               *string                    `json:"model_id,omitempty"`
	ModelProvider         *string                    `json:"model_provider,omitempty"`
	AgentClient           *string                    `json:"agent_client,omitempty"`
	RawSourceLabels       map[string]string          `json:"raw_source_labels,omitempty"`
	TokensPresent         bool                       `json:"tokens_present"`
	InputTokensPresent    bool                       `json:"input_tokens_present"`
	OutputTokensPresent   bool                       `json:"output_tokens_present"`
	CacheReadPresent      bool                       `json:"cache_read_present"`
	CacheWritePresent     bool                       `json:"cache_write_present"`
	ReasoningPresent      bool                       `json:"reasoning_present"`
	TotalTokensPresent    bool                       `json:"total_tokens_present"`
	TokenCoverageComplete bool                       `json:"token_coverage_complete"`
	CostCoverageComplete  bool                       `json:"cost_coverage_complete"`
	CostPresent           bool                       `json:"cost_present"`
	CostAmountPresent     bool                       `json:"cost_amount_present"`
	CostCurrency          *string                    `json:"cost_currency,omitempty"`
	CostBasis             pluginsdk.UsageCostBasisV1 `json:"cost_basis,omitempty"`
	CostPricingProvenance *string                    `json:"cost_pricing_provenance,omitempty"`
	Coverage              *pluginsdk.UsageCoverageV1 `json:"coverage,omitempty"`
}

type ownershipUsageAggregate struct {
	IdentityKey       string
	BindingID         string
	SourceHandle      string
	CostAmountPresent bool
	CostContributions []ownershipCostContribution
	Contributions     []ownershipSplitContribution
	Observation       pluginsdk.UsageObservationV1
}

type ownershipCostContribution struct {
	Rank     int64
	Ordinal  int64
	Identity string
	ExactUSD float64
}

func addOwnershipWinnerToAggregate(groups map[string]*ownershipUsageAggregate, winner ownershipPublishWinner, claim pluginsdk.UsageOwnershipClaimV1, itemID string) error {
	claimForObservation := claim
	if claim.Cost != nil {
		cost := *claim.Cost
		cost.ExactUSD = nil
		claimForObservation.Cost = &cost
	}
	observation, err := ownershipClaimObservation(winner, claimForObservation, itemID, 1)
	if err != nil {
		return err
	}
	if claim.Cost != nil && claim.Cost.ExactUSD != nil && observation.Cost != nil {
		basis, provenance, err := ownershipClaimCostMetadata(claim.Cost, true)
		if err != nil {
			return err
		}
		observation.Cost.Basis, observation.Cost.PricingProvenance = basis, provenance
	}
	if claim.Cost != nil && claim.Cost.ExactUSD != nil {
		observation.Cost.Currency = stringPointer(ownershipCostCurrencyUSD)
	}
	dimensions := ownershipAggregateDimensionsFor(winner.BindingID, observation, claim.Cost != nil && claim.Cost.ExactUSD != nil)
	encoded, err := json.Marshal(dimensions)
	if err != nil {
		return errors.New("usage ownership aggregate dimensions could not be encoded")
	}
	digest := sha256.Sum256(encoded)
	identityKey := "g:" + ownershipHexDigest(digest[:])
	aggregate, found := groups[identityKey]
	if !found {
		authority := ownershipAggregateSemantics
		observation.ItemID = ""
		observation.SourceRecordID = ""
		observation.SourceVersion = ownershipAggregateSemantics
		observation.Revision = 1
		observation.PayloadDigest = ""
		observation.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "ownership_key", Authority: &authority, ID: identityKey}
		aggregate = &ownershipUsageAggregate{
			IdentityKey: identityKey, BindingID: winner.BindingID,
			SourceHandle: winner.SourceHandle, CostAmountPresent: dimensions.CostAmountPresent,
			Observation: cloneOwnershipObservation(observation),
		}
		groups[identityKey] = aggregate
	} else {
		if aggregate.BindingID != winner.BindingID {
			return errors.New("usage ownership aggregate crosses subject bindings")
		}
		if err := mergeOwnershipAggregateObservation(&aggregate.Observation, observation); err != nil {
			return err
		}
	}
	if claim.Cost != nil && claim.Cost.ExactUSD != nil {
		aggregate.CostContributions = append(aggregate.CostContributions, ownershipCostContribution{
			Rank: winner.Rank, Ordinal: winner.SourceOrdinal, Identity: winner.IdentityKey, ExactUSD: *claim.Cost.ExactUSD,
		})
	}
	var exact *float64
	if claim.Cost != nil && claim.Cost.ExactUSD != nil {
		value := *claim.Cost.ExactUSD
		exact = &value
	}
	aggregate.Contributions = append(aggregate.Contributions, ownershipSplitContribution{
		Stamp: winner.SplitStamp, Tokens: claim.Tokens, ExactUSD: exact,
		Rank: winner.Rank, Ordinal: winner.SourceOrdinal, Identity: winner.IdentityKey,
	})
	return nil
}

func ownershipAggregateDimensionsFor(binding string, observation pluginsdk.UsageObservationV1, costAmountPresent bool) ownershipAggregateDimensions {
	dimensions := ownershipAggregateDimensions{
		BindingID: binding, ModelID: observation.ModelID, ModelProvider: observation.ModelProvider,
		AgentClient: observation.AgentClient, RawSourceLabels: observation.RawSourceLabels,
		TokensPresent: observation.Tokens != nil, CostPresent: observation.Cost != nil,
		Coverage: observation.Coverage,
	}
	if observation.Tokens != nil {
		dimensions.InputTokensPresent = observation.Tokens.InputTokens != nil
		dimensions.OutputTokensPresent = observation.Tokens.OutputTokens != nil
		dimensions.CacheReadPresent = observation.Tokens.CacheReadTokens != nil
		dimensions.CacheWritePresent = observation.Tokens.CacheWriteTokens != nil
		dimensions.ReasoningPresent = observation.Tokens.ReasoningTokens != nil
		dimensions.TotalTokensPresent = observation.Tokens.TotalTokens != nil
	}
	if observation.Quality != nil {
		dimensions.TokenCoverageComplete = observation.Quality.TokenCoverageComplete
		dimensions.CostCoverageComplete = observation.Quality.CostCoverageComplete
	}
	if observation.Cost != nil {
		dimensions.CostAmountPresent = costAmountPresent
		dimensions.CostCurrency = observation.Cost.Currency
		dimensions.CostBasis = observation.Cost.Basis
		dimensions.CostPricingProvenance = observation.Cost.PricingProvenance
	}
	return dimensions
}

func isSessionCostTranscriptAggregate(source string, identity *pluginsdk.UsageWorkIdentityV1) bool {
	return source == sessionCostUsageSource && identity != nil && identity.Scheme == "ownership_key" &&
		identity.Authority != nil && *identity.Authority == ownershipAggregateSemantics && identity.ID != ""
}

func ownershipAggregateSegment(observation pluginsdk.UsageObservationV1) (*pluginsdk.UsageSegmentIdentityV1, error) {
	dimensions := ownershipAggregateDimensionsFor(observation.SubjectBinding, observation, observation.Cost != nil && observation.Cost.Amount != nil)
	// Each disjoint series keeps its segment across dated and lifetime coverage.
	dimensions.Coverage = nil
	encoded, err := json.Marshal(dimensions)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	return &pluginsdk.UsageSegmentIdentityV1{DecompositionID: ownershipAggregateSemantics, SegmentID: ownershipHexDigest(digest[:])}, nil
}

func ownershipClaimCostMetadata(input *pluginsdk.UsageOwnershipCostV1, amountPresent bool) (pluginsdk.UsageCostBasisV1, *string, error) {
	basis := pluginsdk.UsageCostBasisUnknown
	switch input.Source {
	case pluginsdk.UsageOwnershipCostProviderReportedV1:
		if amountPresent {
			basis = pluginsdk.UsageCostBasisReported
		}
	case pluginsdk.UsageOwnershipCostEstimatedV1:
		if amountPresent {
			basis = pluginsdk.UsageCostBasisEstimated
		}
	case pluginsdk.UsageOwnershipCostUnknownV1:
	default:
		return "", nil, errors.New("ownership claim cost source is unsupported")
	}
	if !amountPresent {
		return basis, nil, nil
	}
	return basis, cloneOwnershipString(input.PriceVersion), nil
}

func mergeOwnershipAggregateObservation(destination *pluginsdk.UsageObservationV1, incoming pluginsdk.UsageObservationV1) error {
	if destination.Tokens != nil && incoming.Tokens != nil {
		for _, pair := range [][2]*int64{
			{destination.Tokens.InputTokens, incoming.Tokens.InputTokens},
			{destination.Tokens.OutputTokens, incoming.Tokens.OutputTokens},
			{destination.Tokens.CacheReadTokens, incoming.Tokens.CacheReadTokens},
			{destination.Tokens.CacheWriteTokens, incoming.Tokens.CacheWriteTokens},
			{destination.Tokens.ReasoningTokens, incoming.Tokens.ReasoningTokens},
			{destination.Tokens.TotalTokens, incoming.Tokens.TotalTokens},
		} {
			if err := addOwnershipAggregateInt64(pair[0], pair[1]); err != nil {
				return err
			}
		}
	} else if destination.Tokens != nil || incoming.Tokens != nil {
		return errors.New("usage ownership aggregate token dimensions changed")
	}
	if destination.Cost != nil && incoming.Cost != nil {
		if err := addOwnershipAggregateInt64(destination.Cost.Amount, incoming.Cost.Amount); err != nil {
			return err
		}
	} else if destination.Cost != nil || incoming.Cost != nil {
		return errors.New("usage ownership aggregate cost dimensions changed")
	}
	return nil
}

func finalizeOwnershipAggregateCost(aggregate *ownershipUsageAggregate) error {
	if !aggregate.CostAmountPresent {
		if len(aggregate.CostContributions) != 0 {
			return errors.New("usage ownership aggregate has unexpected cost contributions")
		}
		return nil
	}
	if aggregate.Observation.Cost == nil || len(aggregate.CostContributions) == 0 {
		return errors.New("usage ownership aggregate is missing exact cost contributions")
	}
	sort.SliceStable(aggregate.CostContributions, func(i, j int) bool {
		left, right := aggregate.CostContributions[i], aggregate.CostContributions[j]
		if left.Rank != right.Rank {
			return left.Rank < right.Rank
		}
		if left.Ordinal != right.Ordinal {
			return left.Ordinal < right.Ordinal
		}
		return left.Identity < right.Identity
	})
	var total float64
	for _, contribution := range aggregate.CostContributions {
		total += contribution.ExactUSD
		if math.IsNaN(total) || math.IsInf(total, 0) {
			return errors.New("usage ownership aggregate cost exceeds retained precision")
		}
	}
	amount := math.Round(total * 10_000)
	limit := math.Ldexp(1, 63)
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount >= limit || amount < -limit {
		return errors.New("usage ownership aggregate cost exceeds retained precision")
	}
	fixed := int64(amount)
	aggregate.Observation.Cost.Amount = &fixed
	return nil
}

func addOwnershipAggregateInt64(destination, incoming *int64) error {
	if destination == nil && incoming == nil {
		return nil
	}
	if destination == nil || incoming == nil {
		return errors.New("usage ownership aggregate metric presence changed")
	}
	if (*incoming > 0 && *destination > math.MaxInt64-*incoming) || (*incoming < 0 && *destination < math.MinInt64-*incoming) {
		return errors.New("usage ownership aggregate metric exceeds retained precision")
	}
	*destination += *incoming
	return nil
}

func cloneOwnershipObservation(input pluginsdk.UsageObservationV1) pluginsdk.UsageObservationV1 {
	result := input
	if input.Tokens != nil {
		result.Tokens = &pluginsdk.UsageTokenAmountsV1{
			InputTokens:      cloneOwnershipInt64(input.Tokens.InputTokens),
			OutputTokens:     cloneOwnershipInt64(input.Tokens.OutputTokens),
			CacheReadTokens:  cloneOwnershipInt64(input.Tokens.CacheReadTokens),
			CacheWriteTokens: cloneOwnershipInt64(input.Tokens.CacheWriteTokens),
			ReasoningTokens:  cloneOwnershipInt64(input.Tokens.ReasoningTokens),
			TotalTokens:      cloneOwnershipInt64(input.Tokens.TotalTokens),
		}
	}
	if input.Cost != nil {
		result.Cost = &pluginsdk.UsageCostV1{
			Amount: cloneOwnershipInt64(input.Cost.Amount), Currency: cloneOwnershipString(input.Cost.Currency),
			Basis: input.Cost.Basis, PricingProvenance: cloneOwnershipString(input.Cost.PricingProvenance),
		}
	}
	if input.Quality != nil {
		quality := *input.Quality
		result.Quality = &quality
	}
	if input.Coverage != nil {
		coverage := *input.Coverage
		coverage.OccurrenceAt = cloneOwnershipString(input.Coverage.OccurrenceAt)
		coverage.CoverageStart = cloneOwnershipString(input.Coverage.CoverageStart)
		coverage.CoverageEnd = cloneOwnershipString(input.Coverage.CoverageEnd)
		coverage.SourceDate = cloneOwnershipString(input.Coverage.SourceDate)
		coverage.SourceTimezone = cloneOwnershipString(input.Coverage.SourceTimezone)
		result.Coverage = &coverage
	}
	if input.RawSourceLabels != nil {
		result.RawSourceLabels = make(map[string]string, len(input.RawSourceLabels))
		for key, value := range input.RawSourceLabels {
			result.RawSourceLabels[key] = value
		}
	}
	return result
}

func cloneOwnershipInt64(input *int64) *int64 {
	if input == nil {
		return nil
	}
	value := *input
	return &value
}

func cloneOwnershipString(input *string) *string {
	if input == nil {
		return nil
	}
	value := *input
	return &value
}
