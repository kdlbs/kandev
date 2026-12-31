package pluginsdk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

func ValidUsageTranscriptID(id string) bool {
	return id != "" && len(id) <= 1024 && !strings.ContainsAny(id, "\x00\r\n") && strings.TrimSpace(id) == id
}

// ComputeUsageTranscriptHandle preserves existing UUID handles. Other clients
// use case-sensitive opaque IDs, never filesystem paths.
func ComputeUsageTranscriptHandle(key []byte, id string) ([]byte, error) {
	if err := validateUsageOwnershipNamespaceKey(key); err != nil {
		return nil, err
	}
	if !ValidUsageTranscriptID(id) {
		return nil, errors.New("invalid usage transcript ID")
	}
	if parsed, err := uuid.Parse(id); err == nil && strings.EqualFold(id, parsed.String()) {
		return ComputeUsageOwnershipSourceHandleV1(key, id)
	}
	return usageOwnershipHMACV1(key, []byte(usageOwnershipSourceHandleDomainV1), []byte("opaque"), []byte(id)), nil
}

func ComputeUsageOwnershipSourceHandleV1(namespaceKey []byte, transcriptID string) ([]byte, error) {
	if err := validateUsageOwnershipNamespaceKey(namespaceKey); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(transcriptID)
	if err != nil {
		return nil, fmt.Errorf("transcript id must be a UUID: %w", err)
	}
	return usageOwnershipHMACV1(namespaceKey, []byte(usageOwnershipSourceHandleDomainV1), []byte(id.String())), nil
}

// ComputeUsageOwnershipKeyDigestV1 keeps an absent key distinct from a
// present empty key. Raw keys stay in the local reader and are never serialized.
func ComputeUsageOwnershipKeyDigestV1(namespaceKey []byte, semanticsVersion string, dedupKey []byte, keyPresent bool) ([]byte, error) {
	if err := validateUsageOwnershipNamespaceKey(namespaceKey); err != nil {
		return nil, err
	}
	if semanticsVersion == "" {
		return nil, errors.New("usage ownership reader semantics version is required")
	}
	if len(semanticsVersion) > 1024 || len(dedupKey) > 1<<20 {
		return nil, errors.New("usage ownership identity field exceeds the size limit")
	}
	if !keyPresent {
		if len(dedupKey) != 0 {
			return nil, errors.New("an absent usage ownership key cannot contain bytes")
		}
		return nil, nil
	}
	return usageOwnershipHMACV1(namespaceKey, []byte(usageOwnershipDedupKeyDomainV1), []byte(semanticsVersion), dedupKey), nil
}

func validateUsageOwnershipNamespaceKey(namespaceKey []byte) error {
	if len(namespaceKey) != UsageOwnershipNamespaceKeySizeV1 {
		return errUsageOwnershipNamespaceKey
	}
	return nil
}

func usageOwnershipHMACV1(namespaceKey []byte, fields ...[]byte) []byte {
	hasher := hmac.New(sha256.New, namespaceKey)
	var length [8]byte
	for _, field := range fields {
		binary.BigEndian.PutUint64(length[:], uint64(len(field)))
		_, _ = hasher.Write(length[:])
		_, _ = hasher.Write(field)
	}
	return hasher.Sum(nil)
}

func (v UsageOwnershipGenerationBeginRequestV1) validate() error {
	if err := validateUsageOwnershipGenerationRequestIDs(v.RequestID); err != nil {
		return err
	}
	if v.WorkspaceID == "" || v.TargetSnapshotID == "" {
		return errors.New("usage ownership workspace and target snapshot are required")
	}
	if v.TargetSnapshotUpperBound < 0 {
		return errors.New("usage ownership target snapshot upper bound cannot be negative")
	}
	return nil
}

func (v UsageOwnershipGenerationV1) validate() error {
	if v.Status != UsageOwnershipStatusAcceptedV1 && v.Status != UsageOwnershipStatusCommittedV1 {
		return nil
	}
	if v.GenerationID == "" {
		return errors.New("accepted usage ownership generation is missing its id")
	}
	if err := validateUsageOwnershipNamespaceKey(v.NamespaceKey); err != nil {
		return err
	}
	if v.BaseScopeGeneration < 0 {
		return errors.New("usage ownership base scope generation cannot be negative")
	}
	return validateUsageOwnershipLimits(v.Limits)
}

func validateUsageOwnershipLimits(limits UsageOwnershipGenerationLimitsV1) error {
	values := []struct {
		value uint64
		limit uint64
		name  string
	}{
		{uint64(limits.MaxClaimsPerChunk), UsageOwnershipMaxClaimsPerChunkV1, "claims-per-chunk"},
		{uint64(limits.MaxChunkBytes), UsageOwnershipMaxChunkBytesV1, "chunk byte"},
		{uint64(limits.MaxManifestPageBytes), UsageOwnershipMaxManifestPageBytesV1, "manifest page byte"},
		{uint64(limits.MaxSourcesPerPage), UsageOwnershipMaxSourcesPerPageV1, "sources-per-page"},
		{uint64(limits.MaxManifestPages), UsageOwnershipMaxManifestPagesV1, "manifest page"},
		{limits.MaxSources, UsageOwnershipMaxSourcesV1, "source"},
		{limits.MaxChunks, UsageOwnershipMaxChunksV1, "chunk count"},
		{limits.MaxGenerationBytes, UsageOwnershipMaxGenerationBytesV1, "generation byte"},
	}
	for _, value := range values {
		if value.value == 0 || value.value > value.limit {
			return fmt.Errorf("Host returned invalid usage ownership %s limit", value.name)
		}
	}
	return nil
}

func (v UsageOwnershipSourceManifestV1) validate() error {
	if err := validateUsageOwnershipSourceManifestIdentity(v); err != nil {
		return err
	}
	if err := validateUsageOwnershipSourceManifestOperation(v); err != nil {
		return err
	}
	if err := validateUsageOwnershipSourceManifestFields(v); err != nil {
		return err
	}
	if err := validateUsageOwnershipDayRanges(v.DailyCoverage); err != nil {
		return err
	}
	if v.Operation == UsageOwnershipSourceRetireV1 && len(v.DailyCoverage) != 0 {
		return errors.New("retired usage ownership source cannot declare daily coverage")
	}
	return nil
}

func validateUsageOwnershipSourceManifestIdentity(v UsageOwnershipSourceManifestV1) error {
	if err := validateUsageOwnershipDigest(v.SourceHandle); err != nil {
		return fmt.Errorf("source handle: %w", err)
	}
	if v.SubjectBinding == "" || v.SourceFingerprint == "" || v.ReaderSemanticsVersion == "" {
		return errors.New("usage ownership manifest binding, fingerprint, and reader semantics are required")
	}
	if v.ExpectedPriorSourceRevision < 0 {
		return errors.New("usage ownership prior source revision cannot be negative")
	}
	return nil
}

func validateUsageOwnershipSourceManifestOperation(v UsageOwnershipSourceManifestV1) error {
	switch v.Operation {
	case UsageOwnershipSourcePreserveV1:
		if v.ExpectedClaimCount != 0 || v.ExpectedChunkCount != 0 || v.ExpectedPriorSourceRevision == 0 {
			return errors.New("preserved usage ownership source requires a prior revision and no replacement claims")
		}
	case UsageOwnershipSourceReplaceV1:
		if v.ExpectedPriorSourceRevision == 0 && v.ExpectedClaimCount == 0 && v.ExpectedChunkCount != 0 {
			return errors.New("empty replacement source cannot declare claim chunks")
		}
		if (v.ExpectedClaimCount == 0) != (v.ExpectedChunkCount == 0) {
			return errors.New("usage ownership replacement claim and chunk counts must both be zero or nonzero")
		}
	case UsageOwnershipSourceRetireV1:
		if v.ExpectedPriorSourceRevision == 0 || v.ExpectedClaimCount != 0 || v.ExpectedChunkCount != 0 {
			return errors.New("retired usage ownership source requires a prior revision and no replacement claims")
		}
	default:
		return errors.New("usage ownership manifest has an unsupported source operation")
	}
	return nil
}

func validateUsageOwnershipSourceManifestFields(v UsageOwnershipSourceManifestV1) error {
	if len(v.ReaderSemanticsVersion) > 1024 || len(v.SourceFingerprint) > 1024 || len(v.SubjectBinding) > 512 {
		return errors.New("usage ownership manifest field exceeds the size limit")
	}
	return nil
}

func validateUsageOwnershipDayRanges(ranges []UsageOwnershipDayRangeV1) error {
	if len(ranges) > UsageOwnershipMaxCoverageRangesPerSourceV1 {
		return errors.New("usage ownership daily coverage range count exceeds the limit")
	}
	var previous UsageOwnershipDayRangeV1
	for i, dayRange := range ranges {
		if err := validateUsageOwnershipDayRange(dayRange); err != nil {
			return err
		}
		if i > 0 {
			if dayRange.SourceTimezone < previous.SourceTimezone ||
				(dayRange.SourceTimezone == previous.SourceTimezone && dayRange.StartDay <= previous.EndDay) {
				return errors.New("usage ownership daily coverage ranges must be sorted and disjoint")
			}
		}
		previous = dayRange
	}
	return nil
}

func validateUsageOwnershipDayRange(dayRange UsageOwnershipDayRangeV1) error {
	if len(dayRange.StartDay) != len("2006-01-02") || len(dayRange.EndDay) != len("2006-01-02") ||
		len(dayRange.SourceTimezone) > 128 || strings.TrimSpace(dayRange.SourceTimezone) != dayRange.SourceTimezone || dayRange.SourceTimezone == "" {
		return errors.New("usage ownership daily coverage range identity is invalid")
	}
	start, startErr := time.Parse(time.DateOnly, dayRange.StartDay)
	end, endErr := time.Parse(time.DateOnly, dayRange.EndDay)
	if startErr != nil || endErr != nil || end.Before(start) {
		return errors.New("usage ownership daily coverage range must be an inclusive YYYY-MM-DD interval")
	}
	if _, err := time.LoadLocation(dayRange.SourceTimezone); err != nil {
		return errors.New("usage ownership daily coverage timezone is unsupported")
	}
	return nil
}

func validateUsageOwnershipDigest(digest []byte) error {
	if len(digest) != UsageOwnershipDigestSizeV1 {
		return errUsageOwnershipDigest
	}
	return nil
}

func (v UsageOwnershipManifestPageV1) ComputeDigestV1() ([]byte, error) {
	if v.GenerationID == "" || v.PageIndex >= UsageOwnershipMaxManifestPagesV1 {
		return nil, errors.New("usage ownership manifest page identity is invalid")
	}
	if len(v.Sources) == 0 || len(v.Sources) > UsageOwnershipMaxSourcesPerPageV1 {
		return nil, errors.New("usage ownership manifest page source count is out of bounds")
	}
	seen := make(map[string]struct{}, len(v.Sources))
	for _, source := range v.Sources {
		if err := source.validate(); err != nil {
			return nil, err
		}
		membership := usageOwnershipMembershipKeyV1(source.SourceHandle, source.SubjectBinding)
		if _, ok := seen[membership]; ok {
			return nil, errors.New("usage ownership manifest page contains a duplicate source binding")
		}
		seen[membership] = struct{}{}
	}
	message := v.toProto()
	message.PageDigest = nil
	if proto.Size(message)+UsageOwnershipDigestSizeV1 > UsageOwnershipMaxManifestPageBytesV1 {
		return nil, errors.New("usage ownership manifest page exceeds the byte limit")
	}
	return deterministicUsageOwnershipDigestV1(message)
}

// ComputeUsageOwnershipManifestDigestV1 hashes every ordered manifest page.
// Page indexes must be contiguous even when staging requests arrive out of order.
func ComputeUsageOwnershipManifestDigestV1(pages []UsageOwnershipManifestPageV1) ([]byte, error) {
	ordered := append([]UsageOwnershipManifestPageV1(nil), pages...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].PageIndex < ordered[j].PageIndex })
	hasher := sha256.New()
	writeDigestFieldV1(hasher, []byte("kandev.session_cost.ownership_manifest.v1"))
	writeDigestUint64V1(hasher, uint64(len(ordered)))
	seenMembership := make(map[string]struct{})
	sourceMetadata := make(map[string]UsageOwnershipSourceManifestV1)
	generationID := ""
	for i, page := range ordered {
		if page.PageIndex != uint32(i) {
			return nil, errors.New("usage ownership manifest page indexes must be contiguous from zero")
		}
		if i == 0 {
			generationID = page.GenerationID
		} else if page.GenerationID != generationID {
			return nil, errors.New("usage ownership manifest pages must share one generation")
		}
		digest, err := page.ComputeDigestV1()
		if err != nil {
			return nil, err
		}
		for _, source := range page.Sources {
			membership := usageOwnershipMembershipKeyV1(source.SourceHandle, source.SubjectBinding)
			if _, ok := seenMembership[membership]; ok {
				return nil, errors.New("usage ownership manifest contains a duplicate source binding")
			}
			seenMembership[membership] = struct{}{}
			handle := string(source.SourceHandle)
			if previous, ok := sourceMetadata[handle]; ok && (previous.SourceOrderRank != source.SourceOrderRank || previous.SourceFingerprint != source.SourceFingerprint || previous.ReaderSemanticsVersion != source.ReaderSemanticsVersion) {
				return nil, errors.New("source aliases must share rank, fingerprint, and reader semantics")
			}
			sourceMetadata[handle] = source
		}
		writeDigestUint64V1(hasher, uint64(page.PageIndex))
		writeDigestFieldV1(hasher, digest)
	}
	return hasher.Sum(nil), nil
}

// CountUsageOwnershipSourceHandlesV1 counts unique transcript handles across
// binding manifests for the Seal request.
func CountUsageOwnershipSourceHandlesV1(pages []UsageOwnershipManifestPageV1) uint64 {
	seen := make(map[string]struct{})
	for _, page := range pages {
		for _, source := range page.Sources {
			seen[string(source.SourceHandle)] = struct{}{}
		}
	}
	return uint64(len(seen))
}

func usageOwnershipMembershipKeyV1(sourceHandle []byte, subjectBinding string) string {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(subjectBinding)))
	return string(sourceHandle) + string(length[:]) + subjectBinding
}

func (v UsageOwnershipClaimV1) validate() error {
	if err := validateUsageOwnershipClaimIdentity(v); err != nil {
		return err
	}
	if err := validateUsageOwnershipClaimEvidence(v); err != nil {
		return err
	}
	if v.SourceDay != nil && len(*v.SourceDay) > 16 {
		return errors.New("usage ownership source day exceeds the size limit")
	}
	if v.SourceDay != nil {
		if err := validateUsageOwnershipClaimDate(v.SourceDay, v.SourceTimezone); err != nil {
			return err
		}
	} else if v.SourceTimezone != "" {
		return errors.New("undated usage ownership claims cannot declare a source timezone")
	}
	if len(v.ModelGroup) > 512 || len(v.RawModelID) > 512 || len(v.ModelProvider) > 256 || len(v.Client) > 256 {
		return errors.New("usage ownership claim dimension exceeds the size limit")
	}
	return nil
}

func validateUsageOwnershipClaimIdentity(v UsageOwnershipClaimV1) error {
	if v.MessageCount == 0 {
		return errors.New("usage ownership claim message count must be positive")
	}
	if v.KeyPresent {
		if err := validateUsageOwnershipDigest(v.KeyDigest); err != nil {
			return fmt.Errorf("key digest: %w", err)
		}
		if v.MessageCount != 1 {
			return errors.New("keyed usage ownership claims represent one occurrence")
		}
	} else if len(v.KeyDigest) != 0 {
		return errors.New("keyless usage ownership claim cannot contain a key digest")
	}
	return nil
}

func validateUsageOwnershipClaimEvidence(v UsageOwnershipClaimV1) error {
	if v.Tokens == nil || v.Cost == nil {
		return errors.New("usage ownership claim requires token and cost evidence")
	}
	if err := validateUsageOwnershipTokens(v.Tokens); err != nil {
		return err
	}
	if (v.SourceDay == nil) == !v.Undated {
		return errors.New("usage ownership claim must provide a source day or explicit undated state")
	}
	if err := validateUsageOwnershipClaimOccurrenceTimes(v); err != nil {
		return err
	}
	return v.Cost.validate()
}

func validateUsageOwnershipClaimOccurrenceTimes(v UsageOwnershipClaimV1) error {
	if (v.FirstOccurrenceAt == nil) != (v.LastOccurrenceAt == nil) {
		return errors.New("usage ownership claim occurrence range requires both bounds")
	}
	if v.FirstOccurrenceAt == nil {
		return nil
	}
	first, err := time.Parse(time.RFC3339Nano, *v.FirstOccurrenceAt)
	if err != nil || len(*v.FirstOccurrenceAt) > 64 {
		return errors.New("usage ownership first occurrence time must be RFC3339Nano")
	}
	last, err := time.Parse(time.RFC3339Nano, *v.LastOccurrenceAt)
	if err != nil || len(*v.LastOccurrenceAt) > 64 {
		return errors.New("usage ownership last occurrence time must be RFC3339Nano")
	}
	if last.Before(first) {
		return errors.New("usage ownership occurrence range is reversed")
	}
	return nil
}

func validateUsageOwnershipClaimDate(day *string, timezone string) error {
	if _, err := time.Parse("2006-01-02", *day); err != nil {
		return errors.New("usage ownership source day must use YYYY-MM-DD")
	}
	if timezone == "" || len(timezone) > 128 || strings.TrimSpace(timezone) != timezone {
		return errors.New("dated usage ownership claims require a source timezone")
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return errors.New("usage ownership source timezone is unsupported")
	}
	return nil
}

func validateUsageOwnershipTokens(tokens *UsageTokenAmountsV1) error {
	values := []*int64{tokens.InputTokens, tokens.OutputTokens, tokens.CacheReadTokens, tokens.CacheWriteTokens, tokens.ReasoningTokens, tokens.TotalTokens}
	for _, value := range values {
		if value != nil && *value < 0 {
			return errors.New("usage ownership token values cannot be negative")
		}
	}
	return nil
}

func (v UsageOwnershipCostV1) validate() error {
	switch v.Source {
	case UsageOwnershipCostUnknownV1, UsageOwnershipCostProviderReportedV1, UsageOwnershipCostEstimatedV1:
	default:
		return errors.New("usage ownership cost source is unsupported")
	}
	if v.ExactUSD != nil && (math.IsNaN(*v.ExactUSD) || math.IsInf(*v.ExactUSD, 0) || *v.ExactUSD < 0) {
		return errors.New("usage ownership exact USD contribution must be finite and nonnegative")
	}
	if v.Source == UsageOwnershipCostUnknownV1 && v.ExactUSD != nil {
		return errors.New("unknown usage ownership cost cannot have an amount")
	}
	if v.PriceCoverageComplete && v.ExactUSD == nil {
		return errors.New("complete usage ownership cost coverage requires an amount")
	}
	return nil
}

func (v UsageOwnershipClaimChunkV1) ComputeDigestV1() ([]byte, error) {
	if v.GenerationID == "" {
		return nil, errors.New("usage ownership claim generation id is required")
	}
	if v.SubjectBinding == "" {
		return nil, errors.New("usage ownership claim subject binding is required")
	}
	if err := validateUsageOwnershipDigest(v.SourceHandle); err != nil {
		return nil, fmt.Errorf("source handle: %w", err)
	}
	if len(v.Claims) == 0 || len(v.Claims) > UsageOwnershipMaxClaimsPerChunkV1 {
		return nil, errors.New("usage ownership claim chunk count is out of bounds")
	}
	seenOrdinals := make(map[uint64]struct{}, len(v.Claims))
	for i, claim := range v.Claims {
		if err := claim.validate(); err != nil {
			return nil, fmt.Errorf("claim %d: %w", i, err)
		}
		if _, ok := seenOrdinals[claim.SourceOrdinal]; ok {
			return nil, errors.New("usage ownership claim chunk contains a duplicate source ordinal")
		}
		seenOrdinals[claim.SourceOrdinal] = struct{}{}
	}
	message := v.toProto()
	message.ChunkDigest = nil
	if proto.Size(message) > UsageOwnershipMaxChunkBytesV1 {
		return nil, errors.New("usage ownership claim chunk exceeds the encoded byte limit")
	}
	return deterministicUsageOwnershipDigestV1(message)
}

func deterministicUsageOwnershipDigestV1(message proto.Message) ([]byte, error) {
	encoded, err := (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	return digest[:], nil
}

func writeDigestFieldV1(hasher interface{ Write([]byte) (int, error) }, value []byte) {
	writeDigestUint64V1(hasher, uint64(len(value)))
	_, _ = hasher.Write(value)
}

func writeDigestUint64V1(hasher interface{ Write([]byte) (int, error) }, value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	_, _ = hasher.Write(encoded[:])
}
