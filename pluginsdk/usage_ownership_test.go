package pluginsdk

import (
	"bytes"
	"encoding/hex"
	"testing"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipProtocolV1Contract(t *testing.T) {
	file := pluginv1.File_kandev_plugin_v1_plugin_proto
	host := file.Services().ByName("Host")
	require.NotNil(t, host)
	for _, method := range []protoreflect.Name{
		"BeginUsageOwnershipGenerationV1",
		"StageUsageOwnershipManifestV1",
		"StageUsageOwnershipClaimsV1",
		"SealUsageOwnershipGenerationV1",
		"GetUsageOwnershipGenerationReceiptV1",
		"AbortUsageOwnershipGenerationV1",
	} {
		require.NotNil(t, host.Methods().ByName(method), "missing Host RPC %s", method)
	}

	target := (&pluginv1.UsageCollectionTargetV1{}).ProtoReflect().Descriptor()
	assertField(t, target, "ownership_source_handle", protoreflect.BytesKind)
	priorField := target.Fields().ByName("prior_ownership_source")
	require.NotNil(t, priorField)
	require.EqualValues(t, 13, priorField.Number())
	require.Equal(t, protoreflect.MessageKind, priorField.Kind())
	priorSource := messageDescriptor(t, file, "UsageOwnershipPriorSourceV1")
	assertField(t, priorSource, "source_order_rank", protoreflect.Uint64Kind)
	assertField(t, priorSource, "source_fingerprint", protoreflect.StringKind)
	assertField(t, priorSource, "reader_semantics_version", protoreflect.StringKind)
	assertField(t, priorSource, "source_revision", protoreflect.Int64Kind)

	begin := messageDescriptor(t, file, "BeginUsageOwnershipGenerationV1Request")
	assertField(t, begin, "schema_version", protoreflect.Uint32Kind)
	assertField(t, begin, "request_id", protoreflect.StringKind)
	assertField(t, begin, "workspace_id", protoreflect.StringKind)
	assertField(t, begin, "target_snapshot_id", protoreflect.StringKind)
	assertField(t, begin, "target_snapshot_upper_bound", protoreflect.Int64Kind)
	for _, forbidden := range []protoreflect.Name{"organization_id", "actor_id", "collector_namespace"} {
		require.Nil(t, begin.Fields().ByName(forbidden), "caller must not choose %s", forbidden)
	}
	beginResponse := messageDescriptor(t, file, "BeginUsageOwnershipGenerationV1Response")
	assertField(t, beginResponse, "namespace_key", protoreflect.BytesKind)
	assertField(t, beginResponse, "base_scope_generation", protoreflect.Int64Kind)
	assertField(t, beginResponse, "max_generation_bytes", protoreflect.Uint64Kind)

	manifest := messageDescriptor(t, file, "UsageOwnershipSourceManifestV1")
	assertField(t, manifest, "source_handle", protoreflect.BytesKind)
	assertField(t, manifest, "subject_binding", protoreflect.StringKind)
	assertField(t, manifest, "source_order_rank", protoreflect.Uint64Kind)
	assertField(t, manifest, "expected_prior_source_revision", protoreflect.Int64Kind)

	claim := messageDescriptor(t, file, "UsageOwnershipClaimV1")
	assertField(t, claim, "source_ordinal", protoreflect.Uint64Kind)
	assertField(t, claim, "key_present", protoreflect.BoolKind)
	assertField(t, claim, "key_digest", protoreflect.BytesKind)
	assertField(t, claim, "tokens", protoreflect.MessageKind)
	assertField(t, claim, "cost", protoreflect.MessageKind)
	cost := messageDescriptor(t, file, "UsageOwnershipCostV1")
	exactCost := cost.Fields().ByName("exact_usd")
	require.NotNil(t, exactCost)
	require.Equal(t, protoreflect.DoubleKind, exactCost.Kind())
	require.True(t, exactCost.HasPresence(), "known zero must differ from unknown cost")
	assertField(t, cost, "source", protoreflect.EnumKind)

	page := messageDescriptor(t, file, "StageUsageOwnershipManifestV1Request")
	assertField(t, page, "page_index", protoreflect.Uint32Kind)
	assertField(t, page, "page_digest", protoreflect.BytesKind)
	chunk := messageDescriptor(t, file, "StageUsageOwnershipClaimsV1Request")
	assertField(t, chunk, "chunk_index", protoreflect.Uint32Kind)
	assertField(t, chunk, "chunk_digest", protoreflect.BytesKind)
	assertField(t, chunk, "subject_binding", protoreflect.StringKind)
	seal := messageDescriptor(t, file, "SealUsageOwnershipGenerationV1Request")
	assertField(t, seal, "manifest_digest", protoreflect.BytesKind)
	receipt := messageDescriptor(t, file, "UsageOwnershipGenerationReceiptV1")
	assertField(t, receipt, "receipt_id", protoreflect.StringKind)
	assertField(t, receipt, "state", protoreflect.StringKind)
	assertField(t, receipt, "base_scope_generation", protoreflect.Int64Kind)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipIdentityDigestsV1(t *testing.T) {
	namespaceKey := make([]byte, 32)
	for i := range namespaceKey {
		namespaceKey[i] = byte(i)
	}
	semantics := "codex-rollout-claims-v1/tokscale-core-4.23.0+5569a0397b52c6c445e346814747a772fc3c0a11"

	sourceHandle, err := ComputeUsageOwnershipSourceHandleV1(namespaceKey, "550E8400-E29B-41D4-A716-446655440000")
	require.NoError(t, err)
	require.Equal(t, "d9fda0aa46ff692159914b821a2dc895750813315fdd1fc27c19570310fda366", hex.EncodeToString(sourceHandle))

	presentKey, err := ComputeUsageOwnershipKeyDigestV1(namespaceKey, semantics, []byte{'d', 'e', 'd', 'u', 'p', '-', 'k', 'e', 'y', 0x00, 0xff}, true)
	require.NoError(t, err)
	require.Equal(t, "f64edea832ee5f19ff0c98fe3dd7a8249479ceba2df594d599a3727e5e01a989", hex.EncodeToString(presentKey))

	presentEmptyKey, err := ComputeUsageOwnershipKeyDigestV1(namespaceKey, semantics, []byte{}, true)
	require.NoError(t, err)
	require.Equal(t, "012b0d0c3cfd45fc88ec08096e01d1e86ff8a2388cd7fae2d3c393e678fc7927", hex.EncodeToString(presentEmptyKey))

	absentKey, err := ComputeUsageOwnershipKeyDigestV1(namespaceKey, semantics, nil, false)
	require.NoError(t, err)
	require.Empty(t, absentKey)
	require.NotEqual(t, presentEmptyKey, absentKey, "absent and present-empty upstream keys must remain distinct")

	_, err = ComputeUsageOwnershipSourceHandleV1(namespaceKey[:31], "550e8400-e29b-41d4-a716-446655440000")
	require.Error(t, err)
	_, err = ComputeUsageOwnershipSourceHandleV1(namespaceKey, "not-a-uuid")
	require.Error(t, err)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipClaimChunkPreservesKeylessAggregatesAndOptionalCost(t *testing.T) {
	zero := float64(0)
	zeroTokens := int64(0)
	day := "2026-12-15"
	dayTimezone := "Europe/Lisbon"
	priceVersion := "toksale-2026-12"
	chunk := UsageOwnershipClaimChunkV1{
		GenerationID:   "generation-1",
		SourceHandle:   bytes.Repeat([]byte{0x5a}, UsageOwnershipDigestSizeV1),
		SubjectBinding: "binding-1",
		ChunkIndex:     0,
		Claims: []UsageOwnershipClaimV1{
			{
				SourceOrdinal: 12, MessageCount: 1, KeyPresent: true,
				KeyDigest:  bytes.Repeat([]byte{0x11}, UsageOwnershipDigestSizeV1),
				ModelGroup: "gpt-5.1", RawModelID: "gpt-5.1-2026-12-01", ModelProvider: "openai",
				Client: "codex", SourceDay: &day, SourceTimezone: dayTimezone,
				Tokens: &UsageTokenAmountsV1{InputTokens: &zeroTokens},
				Cost:   &UsageOwnershipCostV1{ExactUSD: &zero, Source: UsageOwnershipCostEstimatedV1, PriceVersion: &priceVersion, PriceCoverageComplete: true},
			},
			{
				SourceOrdinal: 19, MessageCount: 2, KeyPresent: false,
				ModelGroup: "gpt-5.1", ModelProvider: "openai", Client: "codex", Undated: true,
				Tokens: &UsageTokenAmountsV1{InputTokens: &zeroTokens},
				Cost:   &UsageOwnershipCostV1{Source: UsageOwnershipCostUnknownV1},
			},
		},
	}

	request, err := chunk.requestProto()
	require.NoError(t, err)
	require.Len(t, request.GetChunkDigest(), UsageOwnershipDigestSizeV1)
	reversed := chunk
	reversed.Claims = append([]UsageOwnershipClaimV1(nil), chunk.Claims...)
	reversed.Claims[0], reversed.Claims[1] = reversed.Claims[1], reversed.Claims[0]
	reversedDigest, err := reversed.ComputeDigestV1()
	require.NoError(t, err, "source ordinals let the Host restore order after streamed keyless aggregates finalize")
	require.NotEqual(t, request.GetChunkDigest(), reversedDigest)
	otherBinding := chunk
	otherBinding.SubjectBinding = "binding-2"
	otherBindingDigest, err := otherBinding.ComputeDigestV1()
	require.NoError(t, err)
	require.NotEqual(t, request.GetChunkDigest(), otherBindingDigest, "chunk retries are bound to one Host-issued membership")
	encoded, err := proto.Marshal(request)
	require.NoError(t, err)
	decoded := &pluginv1.StageUsageOwnershipClaimsV1Request{}
	require.NoError(t, proto.Unmarshal(encoded, decoded))
	got := usageOwnershipClaimChunkV1FromProto(decoded)
	require.Equal(t, chunk, got)

	knownZero := decoded.GetClaims()[0].GetCost()
	require.NotNil(t, knownZero.ExactUsd)
	require.Zero(t, knownZero.GetExactUsd())
	require.True(t, knownZero.GetPriceCoverageComplete())
	unknown := decoded.GetClaims()[1].GetCost()
	require.Nil(t, unknown.ExactUsd)
	require.False(t, unknown.GetPriceCoverageComplete())
	require.False(t, decoded.GetClaims()[1].GetKeyPresent())
	require.Empty(t, decoded.GetClaims()[1].GetKeyDigest())
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipManifestDigestIsStableAndCoversOrdering(t *testing.T) {
	first := UsageOwnershipManifestPageV1{
		GenerationID: "generation-1", PageIndex: 0,
		Sources: []UsageOwnershipSourceManifestV1{{
			SourceHandle: bytes.Repeat([]byte{0x01}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-1",
			SourceOrderRank: 0, SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "codex-rollout-claims-v1/tokscale-core-4.23.0",
			Operation: UsageOwnershipSourcePreserveV1, ExpectedPriorSourceRevision: 7,
		}},
	}
	second := UsageOwnershipManifestPageV1{
		GenerationID: "generation-1", PageIndex: 1,
		Sources: []UsageOwnershipSourceManifestV1{{
			SourceHandle: bytes.Repeat([]byte{0x02}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-2",
			SourceOrderRank: 1, SourceFingerprint: "size:99;mtime:1734282010", ReaderSemanticsVersion: "codex-rollout-claims-v1/tokscale-core-4.23.0",
			Operation: UsageOwnershipSourceReplaceV1, ExpectedClaimCount: 1, ExpectedChunkCount: 1,
			DailyCoverage: []UsageOwnershipDayRangeV1{{StartDay: "2026-12-10", EndDay: "2026-12-15", SourceTimezone: "Europe/Lisbon"}},
		}},
	}
	firstDigest, err := first.ComputeDigestV1()
	require.NoError(t, err)
	secondDigest, err := second.ComputeDigestV1()
	require.NoError(t, err)
	request, err := second.requestProto()
	require.NoError(t, err)
	roundTrip := usageOwnershipManifestPageV1FromProto(request)
	require.Equal(t, second, roundTrip)
	forward, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{first, second})
	require.NoError(t, err)
	reverse, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{second, first})
	require.NoError(t, err)
	require.Equal(t, forward, reverse)
	require.Len(t, firstDigest, UsageOwnershipDigestSizeV1)
	require.Len(t, secondDigest, UsageOwnershipDigestSizeV1)

	changed := first
	changed.Sources = append([]UsageOwnershipSourceManifestV1(nil), first.Sources...)
	changed.Sources[0].SourceOrderRank = 2
	changedDigest, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{changed, second})
	require.NoError(t, err)
	require.NotEqual(t, forward, changedDigest)
	changedCoverage := second
	changedCoverage.Sources = append([]UsageOwnershipSourceManifestV1(nil), second.Sources...)
	changedCoverage.Sources[0].DailyCoverage = []UsageOwnershipDayRangeV1{{StartDay: "2026-12-11", EndDay: "2026-12-15", SourceTimezone: "Europe/Lisbon"}}
	coverageDigest, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{first, changedCoverage})
	require.NoError(t, err)
	require.NotEqual(t, forward, coverageDigest, "daily eligibility ranges are part of the complete manifest digest")
	_, err = ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{first, second, {GenerationID: "generation-1", PageIndex: 3, Sources: first.Sources}})
	require.Error(t, err)
}

func TestUsageOwnershipManifestValidatesCoverageRanges(t *testing.T) {
	page := UsageOwnershipManifestPageV1{
		GenerationID: "generation-1", PageIndex: 0,
		Sources: []UsageOwnershipSourceManifestV1{{
			SourceHandle: bytes.Repeat([]byte{0x01}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-1",
			SourceOrderRank: 0, SourceFingerprint: "fingerprint", ReaderSemanticsVersion: "reader-v1",
			Operation: UsageOwnershipSourceReplaceV1,
			DailyCoverage: []UsageOwnershipDayRangeV1{
				{StartDay: "2026-12-01", EndDay: "2026-12-03", SourceTimezone: "UTC"},
				{StartDay: "2026-12-05", EndDay: "2026-12-08", SourceTimezone: "UTC"},
			},
		}},
	}
	_, err := page.ComputeDigestV1()
	require.NoError(t, err)

	overlap := page
	overlap.Sources = append([]UsageOwnershipSourceManifestV1(nil), page.Sources...)
	overlap.Sources[0].DailyCoverage = append([]UsageOwnershipDayRangeV1(nil), page.Sources[0].DailyCoverage...)
	overlap.Sources[0].DailyCoverage[1].StartDay = "2026-12-03"
	_, err = overlap.ComputeDigestV1()
	require.Error(t, err)

	badTimezone := page
	badTimezone.Sources = append([]UsageOwnershipSourceManifestV1(nil), page.Sources...)
	badTimezone.Sources[0].DailyCoverage = append([]UsageOwnershipDayRangeV1(nil), page.Sources[0].DailyCoverage...)
	badTimezone.Sources[0].DailyCoverage[0].SourceTimezone = "Invalid/Timezone"
	_, err = badTimezone.ComputeDigestV1()
	require.Error(t, err)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipManifestRetainsAliasesForOneTranscript(t *testing.T) {
	handle := bytes.Repeat([]byte{0x44}, UsageOwnershipDigestSizeV1)
	page := UsageOwnershipManifestPageV1{
		GenerationID: "generation-1", PageIndex: 0,
		Sources: []UsageOwnershipSourceManifestV1{
			{
				SourceHandle: handle, SubjectBinding: "binding-1", SourceOrderRank: 0,
				SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "codex-rollout-claims-v1/tokscale-core-4.23.0",
				Operation: UsageOwnershipSourcePreserveV1, ExpectedPriorSourceRevision: 7,
			},
			{
				SourceHandle: cloneUsageOwnershipBytes(handle), SubjectBinding: "binding-2", SourceOrderRank: 0,
				SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "codex-rollout-claims-v1/tokscale-core-4.23.0",
				Operation: UsageOwnershipSourceReplaceV1, ExpectedClaimCount: 1, ExpectedChunkCount: 1,
			},
		},
	}
	digest, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{page})
	require.NoError(t, err)
	require.Len(t, digest, UsageOwnershipDigestSizeV1)
	require.EqualValues(t, 1, CountUsageOwnershipSourceHandlesV1([]UsageOwnershipManifestPageV1{page}))

	duplicate := page
	duplicate.Sources = append([]UsageOwnershipSourceManifestV1(nil), page.Sources...)
	duplicate.Sources[1].SubjectBinding = "binding-1"
	_, err = ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{duplicate})
	require.Error(t, err)

	changedRank := page
	changedRank.Sources = append([]UsageOwnershipSourceManifestV1(nil), page.Sources...)
	changedRank.Sources[1].SourceOrderRank = 1
	_, err = ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{changedRank})
	require.Error(t, err)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipTargetRoundTripClonesOpaqueSourceHandle(t *testing.T) {
	handle := bytes.Repeat([]byte{0xa5}, UsageOwnershipDigestSizeV1)
	target := UsageCollectionTargetV1{SubjectBinding: "binding-1", OwnershipSourceHandle: handle, PriorOwnershipSource: &UsageOwnershipPriorSourceV1{
		SourceOrderRank: 7, SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "reader-v1", SourceRevision: 3,
	}}
	decoded := usageCollectionTargetV1FromProto(target.toProto())
	require.Equal(t, target, decoded)
	decoded.OwnershipSourceHandle[0] = 0
	require.Equal(t, byte(0xa5), handle[0], "caller handle bytes remain private from the SDK adapter")
	decoded.PriorOwnershipSource.SourceFingerprint = "changed"
	require.Equal(t, "size:42;mtime:1734282000", target.PriorOwnershipSource.SourceFingerprint, "prior metadata is copied by the SDK adapter")
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipTargetRejectsMalformedHostHandle(t *testing.T) {
	err := validateUsageCurrentTargetPage(UsageCollectionTargetQueryV1{}, UsageCollectionTargetPageV1{
		Targets: []UsageCollectionTargetV1{{OwnershipSourceHandle: []byte{0x01}}},
	})
	require.Error(t, err)
}

func TestUsageOwnershipTargetRejectsPriorSourceWithoutOpaqueHandle(t *testing.T) {
	err := validateUsageCurrentTargetPage(UsageCollectionTargetQueryV1{}, UsageCollectionTargetPageV1{
		Targets: []UsageCollectionTargetV1{{PriorOwnershipSource: &UsageOwnershipPriorSourceV1{
			SourceOrderRank: 1, SourceFingerprint: "fingerprint", ReaderSemanticsVersion: "reader-v1", SourceRevision: 2,
		}}},
	})
	require.Error(t, err)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipClaimChunkRejectsMalformedEvidenceAndOverflow(t *testing.T) {
	valid := usageOwnershipTestChunk("generation-1")

	absentWithDigest := valid
	absentWithDigest.Claims = append([]UsageOwnershipClaimV1(nil), valid.Claims...)
	absentWithDigest.Claims[0].KeyPresent = false
	_, err := absentWithDigest.ComputeDigestV1()
	require.Error(t, err)

	negativeToken := valid
	negativeToken.Claims = append([]UsageOwnershipClaimV1(nil), valid.Claims...)
	negativeToken.Claims[0].Tokens = &UsageTokenAmountsV1{InputTokens: int64Pointer(-1)}
	_, err = negativeToken.ComputeDigestV1()
	require.Error(t, err)

	completeUnknownCost := valid
	completeUnknownCost.Claims = append([]UsageOwnershipClaimV1(nil), valid.Claims...)
	completeUnknownCost.Claims[0].Cost = &UsageOwnershipCostV1{Source: UsageOwnershipCostUnknownV1, PriceCoverageComplete: true}
	_, err = completeUnknownCost.ComputeDigestV1()
	require.Error(t, err)

	invalidSourceDay := valid
	invalidSourceDay.Claims = append([]UsageOwnershipClaimV1(nil), valid.Claims...)
	invalidSourceDay.Claims[0].SourceDay = stringPointer("not-a-date")
	_, err = invalidSourceDay.ComputeDigestV1()
	require.Error(t, err)

	missingTimezone := valid
	missingTimezone.Claims = append([]UsageOwnershipClaimV1(nil), valid.Claims...)
	missingTimezone.Claims[0].SourceTimezone = ""
	_, err = missingTimezone.ComputeDigestV1()
	require.Error(t, err)

	tooMany := valid
	tooMany.Claims = make([]UsageOwnershipClaimV1, UsageOwnershipMaxClaimsPerChunkV1+1)
	for i := range tooMany.Claims {
		tooMany.Claims[i] = valid.Claims[0]
		tooMany.Claims[i].SourceOrdinal = uint64(i)
	}
	_, err = tooMany.ComputeDigestV1()
	require.Error(t, err)
}

func messageDescriptor(t *testing.T, file protoreflect.FileDescriptor, name protoreflect.Name) protoreflect.MessageDescriptor {
	t.Helper()
	message := file.Messages().ByName(name)
	require.NotNil(t, message, "missing message %s", name)
	return message
}

func assertField(t *testing.T, message protoreflect.MessageDescriptor, name protoreflect.Name, kind protoreflect.Kind) {
	t.Helper()
	field := message.Fields().ByName(name)
	require.NotNil(t, field, "missing field %s.%s", message.Name(), name)
	require.Equal(t, kind, field.Kind(), "field %s.%s has an incompatible kind", message.Name(), name)
}
