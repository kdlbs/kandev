package journal

const CurrentProtocolVersion uint32 = 2
const DeliveryProtocolHeader = "X-Kandev-Delivery-Version"
const RichOutputProjectionHeader = "X-Kandev-Rich-Output-Projection"
const RichOutputProjectionVersion = "1"

// SupportsDeliveryVersion accepts retained snapshot runtimes and compact-output runtimes.
func SupportsDeliveryVersion(version uint32) bool {
	return version == 1 || version == CurrentProtocolVersion
}
