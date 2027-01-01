package pluginsdk

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/google/uuid"
)

// UsageOwnershipSchemaVersionV1 is the first private claim-staging contract.
const (
	UsageOwnershipSchemaVersionV1              uint32 = 1
	UsageOwnershipNamespaceKeySizeV1                  = 32
	UsageOwnershipDigestSizeV1                        = sha256.Size
	UsageOwnershipMaxClaimsPerChunkV1                 = 200
	UsageOwnershipMaxChunkBytesV1                     = 1 << 20
	UsageOwnershipMaxManifestPageBytesV1              = 1 << 20
	UsageOwnershipMaxCoverageRangesPerSourceV1        = 4096
	UsageOwnershipMaxSourcesPerPageV1                 = 100
	UsageOwnershipMaxManifestPagesV1                  = 10_000
	UsageOwnershipMaxSourcesV1                        = 1_000_000
	UsageOwnershipMaxChunksV1                         = 1_000_000
	UsageOwnershipMaxGenerationBytesV1                = 512 << 20
)

const (
	UsageOwnershipStatusAcceptedV1                     = "accepted"
	UsageOwnershipStatusUnsupportedVersionV1           = "unsupported_version"
	UsageOwnershipStatusGenerationOverflowV1           = "generation_overflow"
	UsageOwnershipStatusSourceOverflowV1               = "source_overflow"
	UsageOwnershipStatusScopeChangedV1                 = "scope_changed"
	UsageOwnershipStatusAuthorizationChangedV1         = "authorization_changed"
	UsageOwnershipStatusLegacyReconstructionRequiredV1 = "legacy_reconstruction_required"
	UsageOwnershipStatusIncompleteV1                   = "incomplete"
	UsageOwnershipStatusConflictV1                     = "conflict"
	UsageOwnershipStatusSealedV1                       = "sealed"
	UsageOwnershipStatusCommittedV1                    = "committed"
	UsageOwnershipStatusAbortedV1                      = "aborted"
	UsageOwnershipStatusAlreadyAbortedV1               = "already_aborted"
	UsageOwnershipStatusNotFoundV1                     = "not_found"
	UsageOwnershipStatusFoundV1                        = "found"
	UsageOwnershipSourcePreserveV1                     = "preserve"
	UsageOwnershipSourceReplaceV1                      = "replace"
	UsageOwnershipSourceRetireV1                       = "retire"
	UsageOwnershipCostUnknownV1                        = "unknown"
	UsageOwnershipCostProviderReportedV1               = "provider_reported"
	UsageOwnershipCostEstimatedV1                      = "estimated"
	UsageOwnershipReceiptStatePendingV1                = "pending"
	UsageOwnershipReceiptStateSealedV1                 = "sealed"
	UsageOwnershipReceiptStateCommittedV1              = "committed"
	UsageOwnershipReceiptStateRejectedV1               = "rejected"
	UsageOwnershipReceiptStateAbortedV1                = "aborted"
)

const (
	usageOwnershipSourceHandleDomainV1 = "kandev.session_cost.source_handle.v1"
	usageOwnershipDedupKeyDomainV1     = "kandev.session_cost.dedup_key.v1"
)

var (
	errUsageOwnershipNamespaceKey = errors.New("usage ownership namespace key must be 32 bytes")
	errUsageOwnershipDigest       = errors.New("usage ownership digest must be 32 bytes")
)

// UsageOwnershipGenerationBeginRequestV1 binds one retryable generation to a
// Host-issued workspace target snapshot.
type UsageOwnershipGenerationBeginRequestV1 struct {
	RequestID                     string
	WorkspaceID                   string
	TargetSnapshotID              string
	TargetSnapshotUpperBound      int64
	ReconstructLegacyObservations bool
	// DeltaGeneration names only changed sources in the manifest. The Host
	// keeps existing source ranks fixed and appends new sources after them.
	DeltaGeneration bool
}

// UsageOwnershipGenerationLimitsV1 contains Host-negotiated staging bounds.
type UsageOwnershipGenerationLimitsV1 struct {
	MaxClaimsPerChunk    uint32
	MaxChunkBytes        uint32
	MaxManifestPageBytes uint32
	MaxSourcesPerPage    uint32
	MaxManifestPages     uint32
	MaxSources           uint64
	MaxChunks            uint64
	MaxGenerationBytes   uint64
}

// UsageOwnershipGenerationV1 contains the private identity and base revision
// issued for one staged generation.
type UsageOwnershipGenerationV1 struct {
	Status                       string
	SupportedSchemaVersion       uint32
	LegacyReconstructionRequired bool
	GenerationID                 string
	NamespaceKey                 []byte
	BaseScopeGeneration          int64
	Limits                       UsageOwnershipGenerationLimitsV1
}

// UsageOwnershipSourceManifestV1 describes one complete source replacement or
// preservation operation inside a generation.
type UsageOwnershipSourceManifestV1 struct {
	SourceHandle                []byte
	SubjectBinding              string
	SourceOrderRank             uint64
	SourceFingerprint           string
	ReaderSemanticsVersion      string
	Operation                   string
	ExpectedClaimCount          uint64
	ExpectedChunkCount          uint32
	ExpectedPriorSourceRevision int64
	DailyCoverage               []UsageOwnershipDayRangeV1
}

// UsageOwnershipDayRangeV1 is an inclusive source-calendar interval for daily
// publication. Ranges are sorted by timezone, start day, then end day.
type UsageOwnershipDayRangeV1 struct {
	StartDay       string
	EndDay         string
	SourceTimezone string
}

// UsageOwnershipManifestPageV1 is an idempotent, digest-bound manifest page.
type UsageOwnershipManifestPageV1 struct {
	GenerationID string
	PageIndex    uint32
	Sources      []UsageOwnershipSourceManifestV1
}

// UsageOwnershipCostV1 preserves the exact cost contribution and its source.
type UsageOwnershipCostV1 struct {
	ExactUSD              *float64
	Source                string
	PriceVersion          *string
	PriceCoverageComplete bool
}

// UsageOwnershipClaimV1 is keyed source evidence or a keyless source aggregate.
type UsageOwnershipClaimV1 struct {
	SourceOrdinal  uint64
	MessageCount   uint64
	KeyPresent     bool
	KeyDigest      []byte
	ModelGroup     string
	RawModelID     string
	ModelProvider  string
	Client         string
	SourceDay      *string
	SourceTimezone string
	Undated        bool
	Tokens         *UsageTokenAmountsV1
	Cost           *UsageOwnershipCostV1
	ServiceTier    *string
	// FirstOccurrenceAt and LastOccurrenceAt are optional RFC3339Nano
	// evidence bounds. They are never part of identity or aggregate dimensions
	// and are sent only when the Host advertises support.
	FirstOccurrenceAt *string
	LastOccurrenceAt  *string
}

// UsageOwnershipCapabilitiesV1 reports optional negotiated ownership features.
type UsageOwnershipCapabilitiesV1 struct {
	DeltaGenerations     bool
	ClaimOccurrenceTimes bool
}

// UsageOwnershipClaimChunkV1 contains a bounded retryable source claim chunk.
type UsageOwnershipClaimChunkV1 struct {
	GenerationID   string
	SourceHandle   []byte
	SubjectBinding string
	ChunkIndex     uint32
	Claims         []UsageOwnershipClaimV1
}

// UsageOwnershipManifestPageResultV1 acknowledges one staged manifest page.
type UsageOwnershipManifestPageResultV1 struct {
	Status                 string
	SupportedSchemaVersion uint32
	AcceptedPageIndex      uint32
}

// UsageOwnershipClaimChunkResultV1 acknowledges one staged claim chunk.
type UsageOwnershipClaimChunkResultV1 struct {
	Status                 string
	SupportedSchemaVersion uint32
	SourceHandle           []byte
	SubjectBinding         string
	AcceptedChunkIndex     uint32
}

// UsageOwnershipSealRequestV1 closes a complete set of staged manifests.
type UsageOwnershipSealRequestV1 struct {
	GenerationID      string
	ManifestPageCount uint32
	SourceCount       uint64
	ManifestDigest    []byte
}

// UsageOwnershipGenerationReceiptV1 records sealing and later publication.
type UsageOwnershipGenerationReceiptV1 struct {
	GenerationID             string
	ReceiptID                string
	State                    string
	BaseScopeGeneration      int64
	PublishedScopeGeneration *int64
	ManifestDigest           []byte
	CreatedAt                *string
	CompletedAt              *string
}

// UsageOwnershipSealResultV1 returns a durable receipt after sealing.
type UsageOwnershipSealResultV1 struct {
	Status                 string
	SupportedSchemaVersion uint32
	Receipt                *UsageOwnershipGenerationReceiptV1
}

// UsageOwnershipReceiptResultV1 returns the current durable generation receipt.
type UsageOwnershipReceiptResultV1 struct {
	Status                 string
	SupportedSchemaVersion uint32
	Receipt                *UsageOwnershipGenerationReceiptV1
}

// UsageOwnershipAbortResultV1 reports whether unsealed staging was removed.
type UsageOwnershipAbortResultV1 struct {
	Status                 string
	SupportedSchemaVersion uint32
}

// UsageOwnershipAPI stages a complete source inventory before the Host seals
// it. Sealing returns a durable receipt; publication may complete afterward.
type UsageOwnershipAPI interface {
	BeginGeneration(ctx context.Context, request UsageOwnershipGenerationBeginRequestV1) (UsageOwnershipGenerationV1, error)
	StageManifestPage(ctx context.Context, page UsageOwnershipManifestPageV1) (UsageOwnershipManifestPageResultV1, error)
	StageClaimChunk(ctx context.Context, chunk UsageOwnershipClaimChunkV1) (UsageOwnershipClaimChunkResultV1, error)
	SealGeneration(ctx context.Context, request UsageOwnershipSealRequestV1) (UsageOwnershipSealResultV1, error)
	GetGenerationReceipt(ctx context.Context, generationID string) (UsageOwnershipReceiptResultV1, error)
	AbortGeneration(ctx context.Context, generationID string) (UsageOwnershipAbortResultV1, error)
}

// UsageOwnershipCapabilityAPI is the optional negotiated capability surface.
// Hosts predating capability negotiation do not implement it and remain
// limited to full generations without occurrence times.
type UsageOwnershipCapabilityAPI interface {
	Capabilities(ctx context.Context) (UsageOwnershipCapabilitiesV1, error)
}

// UsageOwnershipHost is an optional Host extension for atomic retained claims.
type UsageOwnershipHost interface {
	UsageOwnership() UsageOwnershipAPI
}

// HostUsageOwnership returns the optional versioned ownership staging API.
func HostUsageOwnership(host Host) (UsageOwnershipAPI, bool) {
	provider, ok := host.(UsageOwnershipHost)
	if !ok {
		return nil, false
	}
	api := provider.UsageOwnership()
	return api, api != nil
}

// NewUsageOwnershipRequestIDV1 returns a stable identity for one Begin retry sequence.
func NewUsageOwnershipRequestIDV1() string {
	return uuid.NewString()
}

// ComputeUsageOwnershipSourceHandleV1 derives the scoped opaque handle for a
// Codex transcript. The namespace key is private and must not be logged.
