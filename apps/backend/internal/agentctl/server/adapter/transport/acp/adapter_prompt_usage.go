package acp

import (
	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const acpCounterModeCumulative = "cumulative"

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

	sample := a.consumeUsageSample(sessionID)
	usage = terminalUsageFromSample(usage, sample, failed)
	if !failed && a.agentID == openCodeAgentID && !sample.cumulativePresent && (usage == nil || !usage.ProviderReportedCostPresent) {
		usage = addMissingOpenCodeCounterGap(a, sessionID, usage)
	}
	if usage != nil && sample.cumulativePresent {
		usage = addCumulativeCounterUsage(a, sessionID, usage, sample)
	}
	return usage
}

// usageBySession tracks cumulative context-window occupancy as a fallback
// signal when a successful response has no typed usage frame. A failed
// response must never turn that context growth into token estimates.
func terminalUsageFromSample(
	usage *streams.PromptUsage,
	sample usageSample,
	failed bool,
) *streams.PromptUsage {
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
		return usage
	}
	if usage == nil {
		return fallbackUsageForNilTypedUsage(sample.deltaUsed, sample.deltaCostSubcents, sample.costPresent)
	}
	if sample.costPresent {
		usage.ProviderReportedCostSubcents = sample.deltaCostSubcents
		usage.ProviderReportedCostPresent = true
	}
	return usage
}

func addMissingOpenCodeCounterGap(a *Adapter, sessionID string, usage *streams.PromptUsage) *streams.PromptUsage {
	counterKey, epoch, verified := a.usageCounterIdentity(sessionID, acpUSDCurrency)
	if !verified {
		return usage
	}
	if usage == nil {
		usage = &streams.PromptUsage{}
	}
	usage.CounterGapReason = "missing_counter_endpoint"
	usage.CounterKey, usage.CounterMode = counterKey, acpCounterModeCumulative
	usage.CostCurrency, usage.CounterEpoch = acpUSDCurrency, epoch
	return usage
}

func addCumulativeCounterUsage(a *Adapter, sessionID string, usage *streams.PromptUsage, sample usageSample) *streams.PromptUsage {
	currency := sample.costCurrency
	if currency == "" {
		currency = acpUSDCurrency
	}
	counterKey, epoch, verified := a.usageCounterIdentity(sessionID, currency)
	if !verified {
		usage.ProviderReportedCostSubcents = 0
		usage.ProviderReportedCostPresent = false
		usage.ProviderReportedCostCumulativeSubcents = 0
		usage.ProviderReportedCostCumulativePresent = false
		usage.CostCurrency = ""
		usage.CounterKey = ""
		usage.CounterMode = ""
		usage.CounterEpoch = ""
		usage.CounterGapReason = "missing_counter_identity"
	} else {
		usage.ProviderReportedCostCumulativeSubcents = sample.cumulativeSubcents
		usage.ProviderReportedCostCumulativePresent = true
		usage.CostCurrency = currency
		usage.CounterKey = counterKey
		usage.CounterMode = acpCounterModeCumulative
		usage.CounterEpoch = epoch
		usage.CounterStartMode = sample.startMode
		usage.CounterBaselinePresent = sample.baselinePresent
		usage.CounterBaselineSubcents = sample.baselineSubcents
	}
	usage.UsageTransport = "acp"
	usage.UsageLifecycle = a.usageLifecycleEvidence()
	usage.CorrelationID = acpOpaqueCorrelationID(sessionID)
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
