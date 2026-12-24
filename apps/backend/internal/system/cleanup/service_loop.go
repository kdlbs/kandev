package cleanup

import (
	"time"

	"github.com/google/uuid"
)

func buildAnalysisOperation(
	id string,
	normalized NormalizedSelection,
	capabilities []CategoryCapability,
	now time.Time,
	generation uint64,
) *Operation {
	expires := now.Add(previewLifetime)
	operation := &Operation{
		ID: id, PreviewID: id, Kind: operationKindAnalysis, State: stateRunning, Phase: "analyzing",
		Scope: normalized.Scope, SelectionDigest: normalized.Digest,
		Selection: normalized, StartedAt: now, UpdatedAt: now, ExpiresAt: &expires,
		Skipped: map[string]int64{}, Generation: generation,
	}
	capabilityByID := make(map[string]CategoryCapability, len(capabilities))
	for _, capability := range capabilities {
		capabilityByID[capability.ID] = capability
	}
	for _, category := range normalized.Categories {
		if !category.Enabled {
			continue
		}
		estimate := CategoryEstimate{
			ID: category.ID, Enabled: true, Age: category.Age, Cutoff: category.Cutoff,
			Available: true, Skipped: map[string]int64{},
		}
		if capability, known := capabilityByID[category.ID]; known && !capability.Available {
			estimate.Available = false
			estimate.Reason = capability.Reason
		}
		operation.Categories = append(operation.Categories, estimate)
	}
	return operation
}

func newOperationID() string { return uuid.NewString() }
