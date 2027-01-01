package pluginsdk

import (
	"github.com/google/uuid"
	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
)

func (v UsageOwnershipGenerationBeginRequestV1) toProto() *pluginv1.BeginUsageOwnershipGenerationV1Request {
	requestID, _ := uuid.Parse(v.RequestID)
	return &pluginv1.BeginUsageOwnershipGenerationV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1, RequestId: requestID.String(), WorkspaceId: v.WorkspaceID,
		TargetSnapshotId: v.TargetSnapshotID, TargetSnapshotUpperBound: v.TargetSnapshotUpperBound,
		ReconstructLegacyObservations: v.ReconstructLegacyObservations,
		DeltaGeneration:               v.DeltaGeneration,
	}
}

func usageOwnershipGenerationBeginRequestV1FromProto(v *pluginv1.BeginUsageOwnershipGenerationV1Request) UsageOwnershipGenerationBeginRequestV1 {
	if v == nil {
		return UsageOwnershipGenerationBeginRequestV1{}
	}
	return UsageOwnershipGenerationBeginRequestV1{
		RequestID: v.GetRequestId(), WorkspaceID: v.GetWorkspaceId(), TargetSnapshotID: v.GetTargetSnapshotId(),
		TargetSnapshotUpperBound: v.GetTargetSnapshotUpperBound(), ReconstructLegacyObservations: v.GetReconstructLegacyObservations(),
		DeltaGeneration: v.GetDeltaGeneration(),
	}
}

func (v UsageOwnershipGenerationV1) toProto() *pluginv1.BeginUsageOwnershipGenerationV1Response {
	return &pluginv1.BeginUsageOwnershipGenerationV1Response{
		Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion, GenerationId: v.GenerationID,
		NamespaceKey: cloneUsageOwnershipBytes(v.NamespaceKey), BaseScopeGeneration: v.BaseScopeGeneration,
		LegacyReconstructionRequired: v.LegacyReconstructionRequired,
		MaxClaimsPerChunk:            v.Limits.MaxClaimsPerChunk, MaxChunkBytes: v.Limits.MaxChunkBytes,
		MaxManifestPageBytes:      v.Limits.MaxManifestPageBytes,
		MaxManifestSourcesPerPage: v.Limits.MaxSourcesPerPage, MaxManifestPages: v.Limits.MaxManifestPages,
		MaxManifestSources: v.Limits.MaxSources, MaxGenerationChunks: v.Limits.MaxChunks,
		MaxGenerationBytes: v.Limits.MaxGenerationBytes,
	}
}

func (v UsageOwnershipManifestPageResultV1) toProto() *pluginv1.StageUsageOwnershipManifestV1Response {
	return &pluginv1.StageUsageOwnershipManifestV1Response{
		Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion, AcceptedPageIndex: v.AcceptedPageIndex,
	}
}

func (v UsageOwnershipClaimChunkResultV1) toProto() *pluginv1.StageUsageOwnershipClaimsV1Response {
	return &pluginv1.StageUsageOwnershipClaimsV1Response{
		Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion,
		SourceHandle: cloneUsageOwnershipBytes(v.SourceHandle), SubjectBinding: v.SubjectBinding, AcceptedChunkIndex: v.AcceptedChunkIndex,
	}
}

func (v UsageOwnershipGenerationReceiptV1) toProto() *pluginv1.UsageOwnershipGenerationReceiptV1 {
	return &pluginv1.UsageOwnershipGenerationReceiptV1{
		GenerationId: v.GenerationID, ReceiptId: v.ReceiptID, State: v.State,
		BaseScopeGeneration: v.BaseScopeGeneration, PublishedScopeGeneration: v.PublishedScopeGeneration,
		ManifestDigest: cloneUsageOwnershipBytes(v.ManifestDigest), CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt,
	}
}

func (v UsageOwnershipSealResultV1) toProto() *pluginv1.SealUsageOwnershipGenerationV1Response {
	return &pluginv1.SealUsageOwnershipGenerationV1Response{
		Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion, Receipt: v.Receipt.toProtoIfPresent(),
	}
}

func (v UsageOwnershipReceiptResultV1) toProto() *pluginv1.GetUsageOwnershipGenerationReceiptV1Response {
	return &pluginv1.GetUsageOwnershipGenerationReceiptV1Response{
		Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion, Receipt: v.Receipt.toProtoIfPresent(),
	}
}

func (v *UsageOwnershipGenerationReceiptV1) toProtoIfPresent() *pluginv1.UsageOwnershipGenerationReceiptV1 {
	if v == nil {
		return nil
	}
	return v.toProto()
}

func (v UsageOwnershipAbortResultV1) toProto() *pluginv1.AbortUsageOwnershipGenerationV1Response {
	return &pluginv1.AbortUsageOwnershipGenerationV1Response{Status: v.Status, SupportedSchemaVersion: v.SupportedSchemaVersion}
}

func usageOwnershipGenerationV1FromProto(v *pluginv1.BeginUsageOwnershipGenerationV1Response) UsageOwnershipGenerationV1 {
	if v == nil {
		return UsageOwnershipGenerationV1{}
	}
	return UsageOwnershipGenerationV1{
		Status: v.GetStatus(), SupportedSchemaVersion: v.GetSupportedSchemaVersion(),
		LegacyReconstructionRequired: v.GetLegacyReconstructionRequired(), GenerationID: v.GetGenerationId(),
		NamespaceKey: cloneUsageOwnershipBytes(v.GetNamespaceKey()), BaseScopeGeneration: v.GetBaseScopeGeneration(),
		Limits: UsageOwnershipGenerationLimitsV1{
			MaxClaimsPerChunk: v.GetMaxClaimsPerChunk(), MaxChunkBytes: v.GetMaxChunkBytes(),
			MaxManifestPageBytes: v.GetMaxManifestPageBytes(),
			MaxSourcesPerPage:    v.GetMaxManifestSourcesPerPage(), MaxManifestPages: v.GetMaxManifestPages(),
			MaxSources: v.GetMaxManifestSources(), MaxChunks: v.GetMaxGenerationChunks(), MaxGenerationBytes: v.GetMaxGenerationBytes(),
		},
	}
}

func (v UsageOwnershipSourceManifestV1) toProto() *pluginv1.UsageOwnershipSourceManifestV1 {
	return &pluginv1.UsageOwnershipSourceManifestV1{
		SourceHandle: cloneUsageOwnershipBytes(v.SourceHandle), SubjectBinding: v.SubjectBinding, SourceOrderRank: v.SourceOrderRank,
		SourceFingerprint: v.SourceFingerprint, ReaderSemanticsVersion: v.ReaderSemanticsVersion,
		Operation: usageOwnershipSourceOperationV1ToProto(v.Operation), ExpectedClaimCount: v.ExpectedClaimCount,
		ExpectedChunkCount: v.ExpectedChunkCount, ExpectedPriorSourceRevision: v.ExpectedPriorSourceRevision,
		DailyCoverage: usageOwnershipDayRangesToProto(v.DailyCoverage),
	}
}

func usageOwnershipSourceManifestV1FromProto(v *pluginv1.UsageOwnershipSourceManifestV1) UsageOwnershipSourceManifestV1 {
	if v == nil {
		return UsageOwnershipSourceManifestV1{}
	}
	return UsageOwnershipSourceManifestV1{
		SourceHandle: cloneUsageOwnershipBytes(v.GetSourceHandle()), SubjectBinding: v.GetSubjectBinding(), SourceOrderRank: v.GetSourceOrderRank(),
		SourceFingerprint: v.GetSourceFingerprint(), ReaderSemanticsVersion: v.GetReaderSemanticsVersion(),
		Operation: usageOwnershipSourceOperationV1FromProto(v.GetOperation()), ExpectedClaimCount: v.GetExpectedClaimCount(),
		ExpectedChunkCount: v.GetExpectedChunkCount(), ExpectedPriorSourceRevision: v.GetExpectedPriorSourceRevision(),
		DailyCoverage: usageOwnershipDayRangesFromProto(v.GetDailyCoverage()),
	}
}

func usageOwnershipDayRangesToProto(ranges []UsageOwnershipDayRangeV1) []*pluginv1.UsageOwnershipDayRangeV1 {
	if len(ranges) == 0 {
		return nil
	}
	out := make([]*pluginv1.UsageOwnershipDayRangeV1, len(ranges))
	for i, dayRange := range ranges {
		out[i] = &pluginv1.UsageOwnershipDayRangeV1{StartDay: dayRange.StartDay, EndDay: dayRange.EndDay, SourceTimezone: dayRange.SourceTimezone}
	}
	return out
}

func usageOwnershipDayRangesFromProto(ranges []*pluginv1.UsageOwnershipDayRangeV1) []UsageOwnershipDayRangeV1 {
	if len(ranges) == 0 {
		return nil
	}
	out := make([]UsageOwnershipDayRangeV1, len(ranges))
	for i, dayRange := range ranges {
		if dayRange != nil {
			out[i] = UsageOwnershipDayRangeV1{StartDay: dayRange.GetStartDay(), EndDay: dayRange.GetEndDay(), SourceTimezone: dayRange.GetSourceTimezone()}
		}
	}
	return out
}

func (v UsageOwnershipManifestPageV1) toProto() *pluginv1.StageUsageOwnershipManifestV1Request {
	out := &pluginv1.StageUsageOwnershipManifestV1Request{SchemaVersion: UsageOwnershipSchemaVersionV1, GenerationId: v.GenerationID, PageIndex: v.PageIndex}
	if len(v.Sources) > 0 {
		out.Sources = make([]*pluginv1.UsageOwnershipSourceManifestV1, len(v.Sources))
		for i := range v.Sources {
			out.Sources[i] = v.Sources[i].toProto()
		}
	}
	return out
}

func usageOwnershipManifestPageV1FromProto(v *pluginv1.StageUsageOwnershipManifestV1Request) UsageOwnershipManifestPageV1 {
	if v == nil {
		return UsageOwnershipManifestPageV1{}
	}
	out := UsageOwnershipManifestPageV1{GenerationID: v.GetGenerationId(), PageIndex: v.GetPageIndex()}
	if len(v.GetSources()) > 0 {
		out.Sources = make([]UsageOwnershipSourceManifestV1, len(v.GetSources()))
		for i := range v.GetSources() {
			out.Sources[i] = usageOwnershipSourceManifestV1FromProto(v.GetSources()[i])
		}
	}
	return out
}

func (v UsageOwnershipCostV1) toProto() *pluginv1.UsageOwnershipCostV1 {
	return &pluginv1.UsageOwnershipCostV1{
		ExactUsd: v.ExactUSD, Source: usageOwnershipCostSourceV1ToProto(v.Source),
		PriceVersion: v.PriceVersion, PriceCoverageComplete: v.PriceCoverageComplete,
	}
}

func usageOwnershipCostV1FromProto(v *pluginv1.UsageOwnershipCostV1) *UsageOwnershipCostV1 {
	if v == nil {
		return nil
	}
	return &UsageOwnershipCostV1{
		ExactUSD: v.ExactUsd, Source: usageOwnershipCostSourceV1FromProto(v.GetSource()),
		PriceVersion: v.PriceVersion, PriceCoverageComplete: v.GetPriceCoverageComplete(),
	}
}

func (v UsageOwnershipClaimV1) toProto() *pluginv1.UsageOwnershipClaimV1 {
	var tokens *pluginv1.UsageTokenAmountsV1
	if v.Tokens != nil {
		tokens = v.Tokens.toProto()
	}
	var cost *pluginv1.UsageOwnershipCostV1
	if v.Cost != nil {
		cost = v.Cost.toProto()
	}
	return &pluginv1.UsageOwnershipClaimV1{
		SourceOrdinal: v.SourceOrdinal, MessageCount: v.MessageCount, KeyPresent: v.KeyPresent,
		KeyDigest: cloneUsageOwnershipBytes(v.KeyDigest), ModelGroup: v.ModelGroup, RawModelId: v.RawModelID,
		ModelProvider: v.ModelProvider, Client: v.Client, SourceDay: v.SourceDay, Undated: v.Undated,
		Tokens: tokens, Cost: cost, ServiceTier: v.ServiceTier, SourceTimezone: v.SourceTimezone,
		FirstOccurrenceAt: v.FirstOccurrenceAt, LastOccurrenceAt: v.LastOccurrenceAt,
	}
}

func usageOwnershipClaimV1FromProto(v *pluginv1.UsageOwnershipClaimV1) UsageOwnershipClaimV1 {
	if v == nil {
		return UsageOwnershipClaimV1{}
	}
	return UsageOwnershipClaimV1{
		SourceOrdinal: v.GetSourceOrdinal(), MessageCount: v.GetMessageCount(), KeyPresent: v.GetKeyPresent(),
		KeyDigest: cloneUsageOwnershipBytes(v.GetKeyDigest()), ModelGroup: v.GetModelGroup(), RawModelID: v.GetRawModelId(),
		ModelProvider: v.GetModelProvider(), Client: v.GetClient(), SourceDay: v.SourceDay, Undated: v.GetUndated(),
		Tokens: usageTokenAmountsV1FromProto(v.GetTokens()), Cost: usageOwnershipCostV1FromProto(v.GetCost()), ServiceTier: v.ServiceTier, SourceTimezone: v.GetSourceTimezone(),
		FirstOccurrenceAt: v.FirstOccurrenceAt, LastOccurrenceAt: v.LastOccurrenceAt,
	}
}

func (v UsageOwnershipClaimChunkV1) toProto() *pluginv1.StageUsageOwnershipClaimsV1Request {
	out := &pluginv1.StageUsageOwnershipClaimsV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1, GenerationId: v.GenerationID,
		SourceHandle: cloneUsageOwnershipBytes(v.SourceHandle), ChunkIndex: v.ChunkIndex, SubjectBinding: v.SubjectBinding,
	}
	if len(v.Claims) > 0 {
		out.Claims = make([]*pluginv1.UsageOwnershipClaimV1, len(v.Claims))
		for i := range v.Claims {
			out.Claims[i] = v.Claims[i].toProto()
		}
	}
	return out
}

func usageOwnershipClaimChunkV1FromProto(v *pluginv1.StageUsageOwnershipClaimsV1Request) UsageOwnershipClaimChunkV1 {
	if v == nil {
		return UsageOwnershipClaimChunkV1{}
	}
	out := UsageOwnershipClaimChunkV1{
		GenerationID: v.GetGenerationId(), SourceHandle: cloneUsageOwnershipBytes(v.GetSourceHandle()),
		SubjectBinding: v.GetSubjectBinding(), ChunkIndex: v.GetChunkIndex(),
	}
	if len(v.GetClaims()) > 0 {
		out.Claims = make([]UsageOwnershipClaimV1, len(v.GetClaims()))
		for i := range v.GetClaims() {
			out.Claims[i] = usageOwnershipClaimV1FromProto(v.GetClaims()[i])
		}
	}
	return out
}

func (v UsageOwnershipSealRequestV1) toProto() *pluginv1.SealUsageOwnershipGenerationV1Request {
	return &pluginv1.SealUsageOwnershipGenerationV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1, GenerationId: v.GenerationID,
		ManifestPageCount: v.ManifestPageCount, SourceCount: v.SourceCount, ManifestDigest: cloneUsageOwnershipBytes(v.ManifestDigest),
	}
}

func usageOwnershipSealRequestV1FromProto(v *pluginv1.SealUsageOwnershipGenerationV1Request) UsageOwnershipSealRequestV1 {
	if v == nil {
		return UsageOwnershipSealRequestV1{}
	}
	return UsageOwnershipSealRequestV1{
		GenerationID: v.GetGenerationId(), ManifestPageCount: v.GetManifestPageCount(), SourceCount: v.GetSourceCount(),
		ManifestDigest: cloneUsageOwnershipBytes(v.GetManifestDigest()),
	}
}

func usageOwnershipGenerationReceiptV1FromProto(v *pluginv1.UsageOwnershipGenerationReceiptV1) *UsageOwnershipGenerationReceiptV1 {
	if v == nil {
		return nil
	}
	return &UsageOwnershipGenerationReceiptV1{
		GenerationID: v.GetGenerationId(), ReceiptID: v.GetReceiptId(), State: v.GetState(),
		BaseScopeGeneration: v.GetBaseScopeGeneration(), PublishedScopeGeneration: v.PublishedScopeGeneration,
		ManifestDigest: cloneUsageOwnershipBytes(v.GetManifestDigest()), CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt,
	}
}

func usageOwnershipSourceOperationV1ToProto(operation string) pluginv1.UsageOwnershipSourceOperationV1 {
	switch operation {
	case UsageOwnershipSourcePreserveV1:
		return pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_PRESERVE
	case UsageOwnershipSourceReplaceV1:
		return pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_REPLACE
	case UsageOwnershipSourceRetireV1:
		return pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_RETIRE
	default:
		return pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_UNSPECIFIED
	}
}

func usageOwnershipSourceOperationV1FromProto(operation pluginv1.UsageOwnershipSourceOperationV1) string {
	switch operation {
	case pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_PRESERVE:
		return UsageOwnershipSourcePreserveV1
	case pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_REPLACE:
		return UsageOwnershipSourceReplaceV1
	case pluginv1.UsageOwnershipSourceOperationV1_USAGE_OWNERSHIP_SOURCE_OPERATION_RETIRE:
		return UsageOwnershipSourceRetireV1
	default:
		return ""
	}
}

func usageOwnershipCostSourceV1ToProto(source string) pluginv1.UsageOwnershipCostSourceV1 {
	switch source {
	case UsageOwnershipCostUnknownV1:
		return pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_UNKNOWN
	case UsageOwnershipCostProviderReportedV1:
		return pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_PROVIDER_REPORTED
	case UsageOwnershipCostEstimatedV1:
		return pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_ESTIMATED
	default:
		return pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_UNSPECIFIED
	}
}

func usageOwnershipCostSourceV1FromProto(source pluginv1.UsageOwnershipCostSourceV1) string {
	switch source {
	case pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_UNKNOWN:
		return UsageOwnershipCostUnknownV1
	case pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_PROVIDER_REPORTED:
		return UsageOwnershipCostProviderReportedV1
	case pluginv1.UsageOwnershipCostSourceV1_USAGE_OWNERSHIP_COST_SOURCE_ESTIMATED:
		return UsageOwnershipCostEstimatedV1
	default:
		return ""
	}
}

func cloneUsageOwnershipBytes(value []byte) []byte {
	if value == nil {
		return nil
	}
	return append([]byte(nil), value...)
}

func (v UsageOwnershipCapabilitiesV1) toProto() *pluginv1.GetUsageOwnershipCapabilitiesV1Response {
	return &pluginv1.GetUsageOwnershipCapabilitiesV1Response{
		SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		DeltaGenerations:       v.DeltaGenerations, ClaimOccurrenceTimes: v.ClaimOccurrenceTimes,
	}
}

func usageOwnershipCapabilitiesV1FromProto(v *pluginv1.GetUsageOwnershipCapabilitiesV1Response) UsageOwnershipCapabilitiesV1 {
	if v == nil {
		return UsageOwnershipCapabilitiesV1{}
	}
	return UsageOwnershipCapabilitiesV1{DeltaGenerations: v.GetDeltaGenerations(), ClaimOccurrenceTimes: v.GetClaimOccurrenceTimes()}
}

func (v *UsageAgentReportedUsageV1) toProto() *pluginv1.UsageAgentReportedUsageV1 {
	if v == nil {
		return nil
	}
	var tokens *pluginv1.UsageTokenAmountsV1
	if v.Tokens != nil {
		tokens = v.Tokens.toProto()
	}
	return &pluginv1.UsageAgentReportedUsageV1{
		Reported: v.Reported, Tokens: tokens, CostSubcents: v.CostSubcents, Currency: v.Currency,
	}
}

func usageAgentReportedUsageV1FromProto(v *pluginv1.UsageAgentReportedUsageV1) *UsageAgentReportedUsageV1 {
	if v == nil {
		return nil
	}
	return &UsageAgentReportedUsageV1{
		Reported: v.GetReported(), Tokens: usageTokenAmountsV1FromProto(v.GetTokens()),
		CostSubcents: v.GetCostSubcents(), Currency: v.GetCurrency(),
	}
}
