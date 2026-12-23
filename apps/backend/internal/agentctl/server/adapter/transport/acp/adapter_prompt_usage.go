package acp

import (
	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// promptUsageForTerminal consumes usage_update data at a prompt boundary. A
// failed prompt only carries provider-reported cost; context occupancy is not
// evidence of token usage for an incomplete response.
func (a *Adapter) promptUsageForTerminal(
	sessionID string,
	response *acp.PromptResponse,
	failed bool,
) *streams.PromptUsage {
	var usage *streams.PromptUsage
	if response != nil {
		usage = a.dialect.promptUsage(extractUsage(response), response.Meta)
	}

	// usageBySession tracks cumulative context-window occupancy as a fallback
	// signal when a successful response has no typed usage frame. A failed
	// response must never turn that context growth into token estimates.
	sample := a.consumeUsageSample(sessionID)
	if failed {
		if usage == nil && !sample.costPresent && !sample.cumulativePresent {
			return nil
		}
		if usage == nil {
			usage = &streams.PromptUsage{}
		}
		if sample.costPresent {
			usage.ProviderReportedCostSubcents = sample.deltaCostSubcents
			usage.ProviderReportedCostPresent = true
		}
	} else if usage == nil {
		usage = fallbackUsageForNilTypedUsage(sample.deltaUsed, sample.deltaCostSubcents, sample.costPresent)
	} else if sample.costPresent {
		usage.ProviderReportedCostSubcents = sample.deltaCostSubcents
		usage.ProviderReportedCostPresent = true
	}

	if !failed && a.agentID == openCodeAgentID && !sample.cumulativePresent && (usage == nil || !usage.ProviderReportedCostPresent) {
		if counterKey, epoch, verified := a.usageCounterIdentity(sessionID, acpUSDCurrency); verified {
			if usage == nil {
				usage = &streams.PromptUsage{}
			}
			usage.CounterGapReason = "missing_counter_endpoint"
			usage.CounterKey, usage.CounterMode = counterKey, "cumulative"
			usage.CostCurrency, usage.CounterEpoch = acpUSDCurrency, epoch
		}
	}
	if usage != nil && sample.cumulativePresent {
		currency := sample.costCurrency
		if currency == "" {
			currency = acpUSDCurrency
		}
		if counterKey, epoch, verified := a.usageCounterIdentity(sessionID, currency); verified {
			usage.ProviderReportedCostCumulativeSubcents = sample.cumulativeSubcents
			usage.ProviderReportedCostCumulativePresent = true
			usage.CostCurrency = currency
			usage.CounterKey = counterKey
			usage.CounterMode = "cumulative"
			usage.CounterEpoch = epoch
			usage.CounterStartMode = sample.startMode
			usage.CounterBaselinePresent = sample.baselinePresent
			usage.CounterBaselineSubcents = sample.baselineSubcents
		} else {
			usage.ProviderReportedCostSubcents = 0
			usage.ProviderReportedCostPresent = false
			usage.ProviderReportedCostCumulativeSubcents = 0
			usage.ProviderReportedCostCumulativePresent = false
			usage.CostCurrency = ""
			usage.CounterKey = ""
			usage.CounterMode = ""
			usage.CounterEpoch = ""
			usage.CounterGapReason = "missing_counter_identity"
		}
		usage.UsageTransport = "acp"
		usage.UsageLifecycle = a.usageLifecycleEvidence()
		usage.CorrelationID = acpOpaqueCorrelationID(sessionID)
	}
	return usage
}

type promptUsageError struct {
	cause error
	usage *streams.PromptUsage
}

func (e *promptUsageError) Error() string {
	if e == nil || e.cause == nil {
		return "prompt failed"
	}
	return e.cause.Error()
}

func (e *promptUsageError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *promptUsageError) PromptUsage() *streams.PromptUsage {
	if e == nil {
		return nil
	}
	return e.usage
}
