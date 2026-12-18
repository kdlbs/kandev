package lifecycle

import "strings"

// Metadata keys recording where a remote owner's durable delivery journal is
// retained and which retention promise it made. Older rows omit these keys and
// retain their legacy classification.
const (
	MetadataKeyDurableJournalPath        = "durable_journal_path"
	MetadataKeyDurableJournalOwnerID     = "durable_journal_owner_id"
	MetadataKeyDeliveryStreamID          = "delivery_stream_id"
	MetadataKeyDeliveryIncarnationID     = "delivery_incarnation_id"
	MetadataKeyDeliveryHarnessGeneration = "delivery_harness_generation"
	MetadataKeyDeliveryRetention         = "delivery_retention"

	DeliveryRetentionJournaled = "journaled"
	DeliveryRetentionLimited   = "limited"
	DeliveryRetentionUnknown   = "unknown"
)

// recordRequiresDurableDelivery reports whether a persisted remote owner was
// created with a durable journal promise. Such an owner must never silently
// fall back to legacy acceptance when its route or storage response changes.
func recordRequiresDurableDelivery(metadata map[string]interface{}) bool {
	if strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalPath)) != "" ||
		strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalOwnerID)) != "" ||
		strings.TrimSpace(getMetadataString(metadata, MetadataKeyDeliveryStreamID)) != "" {
		return true
	}
	return strings.EqualFold(
		strings.TrimSpace(getMetadataString(metadata, MetadataKeyDeliveryRetention)),
		DeliveryRetentionJournaled,
	)
}
