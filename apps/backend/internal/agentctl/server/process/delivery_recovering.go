package process

import (
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
)

// errDeliveryBlockedSticky marks a delivery admission block caused by a sticky
// storage or cancellation failure that cannot clear through journal draining.
var errDeliveryBlockedSticky = errors.New("durable delivery is blocked by a sticky storage or cancellation failure")

func (m *Manager) deliveryBlockedErrorLocked() error {
	if !m.deliveryBlocked {
		return nil
	}
	if m.deliveryHealth.Failure != nil || m.deliveryCancellationFailed ||
		m.deliveryHealth.State == deliveryStorageError || m.deliveryHealth.State == "cancellation_failed" {
		return fmt.Errorf("%w: %w", errDeliveryPressure, errDeliveryBlockedSticky)
	}
	return errDeliveryPressure
}

// IsDeliveryRecovering reports whether a submission was refused only because
// the delivery journal is reopening or still holds output awaiting recovery.
// Sticky storage or cancellation failures are excluded. Such a refusal records
// nothing, so the submission may be offered again.
func IsDeliveryRecovering(err error) bool {
	if errors.Is(err, errDeliveryBlockedSticky) {
		return false
	}
	return errors.Is(err, errDeliveryPressure) || errors.Is(err, journal.ErrJournalClosed)
}
