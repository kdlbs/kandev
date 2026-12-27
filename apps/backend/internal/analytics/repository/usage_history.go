package repository

import (
	"context"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
)

var ErrUsageNotVisible = usagehistory.ErrNotVisible
var ErrInvalidUsageBatch = usagehistory.ErrInvalidBatch

type UsageHistoryRepository interface {
	ListUsageCollectionTargets(context.Context, string, pluginsdk.UsageCollectionTargetQueryV1) (pluginsdk.UsageCollectionTargetPageV1, error)
	ReportUsageObservations(context.Context, string, pluginsdk.UsageObservationBatchV1) (pluginsdk.UsageObservationBatchResultV1, error)
}

type UsageOwnershipRepository interface {
	BeginUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error)
	StageUsageOwnershipManifestPage(context.Context, string, pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error)
	StageUsageOwnershipClaimChunk(context.Context, string, pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error)
	SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error)
	GetUsageOwnershipGenerationReceipt(context.Context, string, string) (pluginsdk.UsageOwnershipReceiptResultV1, error)
	AbortUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipAbortResultV1, error)
}

type UsageOwnershipPublisher interface {
	PublishUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error)
}

type LiveUsageSourceReader interface {
	ReadLiveUsageSource(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error)
}

type UsageProjectionReader interface {
	ListCanonicalUsagePage(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, models.UsageProjectionState, error)
}

type RetainedUsagePageReader interface {
	ListRetainedCanonicalUsagePage(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, models.UsageProjectionState, error)
}

type UsageSummaryReader interface {
	ListUsageDailySummaries(context.Context, models.SessionUsageFilter) ([]models.UsageDailySummary, models.UsageProjectionMetadata, error)
}

type UsageFactReader interface {
	ListUsageCanonicalFacts(context.Context, models.SessionUsageFilter) ([]models.UsageCanonicalFact, models.UsageProjectionMetadata, error)
}
