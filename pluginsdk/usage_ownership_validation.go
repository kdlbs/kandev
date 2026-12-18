package pluginsdk

import (
	"crypto/hmac"
	"errors"
	"fmt"
	"github.com/google/uuid"
	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"time"
)

func validateUsageOwnershipGenerationID(generationID string) error {
	if generationID == "" {
		return errors.New("usage ownership generation id is required")
	}
	if len(generationID) > 256 {
		return errors.New("usage ownership generation id exceeds the size limit")
	}
	return nil
}

func validateUsageOwnershipSealRequest(request UsageOwnershipSealRequestV1) error {
	if err := validateUsageOwnershipGenerationID(request.GenerationID); err != nil {
		return err
	}
	if request.ManifestPageCount > UsageOwnershipMaxManifestPagesV1 || request.SourceCount > UsageOwnershipMaxSourcesV1 {
		return errors.New("usage ownership seal counts exceed the protocol limits")
	}
	return validateUsageOwnershipDigest(request.ManifestDigest)
}

func validateUsageOwnershipGenerationResult(result UsageOwnershipGenerationV1) error {
	if err := result.validate(); err != nil {
		return err
	}
	if result.SupportedSchemaVersion > UsageOwnershipSchemaVersionV1 {
		return fmt.Errorf("Host reports unsupported future usage ownership schema %d", result.SupportedSchemaVersion)
	}
	return nil
}

func validateUsageOwnershipReceipt(receipt *UsageOwnershipGenerationReceiptV1) error {
	if receipt == nil {
		return nil
	}
	if err := validateUsageOwnershipGenerationID(receipt.GenerationID); err != nil {
		return err
	}
	if receipt.ReceiptID == "" || receipt.BaseScopeGeneration < 0 {
		return errors.New("usage ownership receipt identity is invalid")
	}
	if err := validateUsageOwnershipDigest(receipt.ManifestDigest); err != nil {
		return err
	}
	if err := validateUsageOwnershipReceiptPublication(receipt); err != nil {
		return err
	}
	return validateUsageOwnershipReceiptTimestamps(receipt)
}

func validateUsageOwnershipReceiptPublication(receipt *UsageOwnershipGenerationReceiptV1) error {
	if receipt.PublishedScopeGeneration != nil && *receipt.PublishedScopeGeneration < 0 {
		return errors.New("published ownership generation cannot be negative")
	}
	switch receipt.State {
	case UsageOwnershipReceiptStatePendingV1, UsageOwnershipReceiptStateSealedV1, UsageOwnershipReceiptStateCommittedV1,
		UsageOwnershipReceiptStateRejectedV1, UsageOwnershipReceiptStateAbortedV1:
	default:
		return errors.New("usage ownership receipt state is unsupported")
	}
	if receipt.State == UsageOwnershipReceiptStateCommittedV1 && receipt.PublishedScopeGeneration == nil {
		return errors.New("committed usage ownership receipt is missing its published scope generation")
	}
	if receipt.State != UsageOwnershipReceiptStateCommittedV1 && receipt.PublishedScopeGeneration != nil {
		return errors.New("uncommitted usage ownership receipt cannot report a published scope generation")
	}
	return nil
}

func validateUsageOwnershipReceiptTimestamps(receipt *UsageOwnershipGenerationReceiptV1) error {
	if err := validateUsageOwnershipTimestamp(receipt.CreatedAt); err != nil {
		return err
	}
	return validateUsageOwnershipTimestamp(receipt.CompletedAt)
}

func (v UsageOwnershipManifestPageV1) requestProto() (*pluginv1.StageUsageOwnershipManifestV1Request, error) {
	digest, err := v.ComputeDigestV1()
	if err != nil {
		return nil, err
	}
	request := v.toProto()
	request.PageDigest = digest
	return request, nil
}

func (v UsageOwnershipClaimChunkV1) requestProto() (*pluginv1.StageUsageOwnershipClaimsV1Request, error) {
	digest, err := v.ComputeDigestV1()
	if err != nil {
		return nil, err
	}
	request := v.toProto()
	request.ChunkDigest = digest
	return request, nil
}

func validateUsageOwnershipStatusVersion(status string, supportedVersion uint32) error {
	if status == "" {
		return errors.New("Host returned an empty usage ownership status")
	}
	if supportedVersion != UsageOwnershipSchemaVersionV1 {
		return fmt.Errorf("Host reports unsupported usage ownership schema %d", supportedVersion)
	}
	if status == UsageOwnershipStatusAcceptedV1 && supportedVersion != UsageOwnershipSchemaVersionV1 {
		return errors.New("Host accepted an unsupported usage ownership schema version")
	}
	return nil
}

func validateUsageOwnershipGenerationRequestIDs(requestID string) error {
	parsed, err := uuid.Parse(requestID)
	if err != nil || parsed == uuid.Nil {
		return errors.New("usage ownership request id must be a nonzero UUID")
	}
	return nil
}

func validateUsageOwnershipManifestRequest(request *pluginv1.StageUsageOwnershipManifestV1Request, page UsageOwnershipManifestPageV1) error {
	if request == nil || request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return errors.New("usage ownership manifest schema version is unsupported")
	}
	if err := validateUsageOwnershipGenerationID(page.GenerationID); err != nil {
		return err
	}
	digest, err := page.ComputeDigestV1()
	if err != nil {
		return err
	}
	if !hmac.Equal(digest, request.GetPageDigest()) {
		return errors.New("usage ownership manifest page digest does not match its contents")
	}
	return nil
}

func validateUsageOwnershipClaimRequest(request *pluginv1.StageUsageOwnershipClaimsV1Request, chunk UsageOwnershipClaimChunkV1) error {
	if request == nil || request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return errors.New("usage ownership claim schema version is unsupported")
	}
	digest, err := chunk.ComputeDigestV1()
	if err != nil {
		return err
	}
	if !hmac.Equal(digest, request.GetChunkDigest()) {
		return errors.New("usage ownership claim chunk digest does not match its contents")
	}
	return nil
}

func validateUsageOwnershipTimestamp(value *string) error {
	if value == nil {
		return nil
	}
	if len(*value) > 64 {
		return errors.New("usage ownership receipt timestamp exceeds the size limit")
	}
	if _, err := time.Parse(time.RFC3339Nano, *value); err != nil {
		return errors.New("usage ownership receipt timestamp must be RFC3339")
	}
	return nil
}
