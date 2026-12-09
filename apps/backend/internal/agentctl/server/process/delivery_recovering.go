package process

import (
	"errors"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

// IsDeliveryRecovering reports whether a submission was refused only because
// the delivery journal is reopening or still holds output awaiting recovery.
// Such a refusal records nothing, so the submission may be offered again.
func IsDeliveryRecovering(err error) bool {
	return errors.Is(err, errDeliveryPressure) || errors.Is(err, journal.ErrJournalClosed)
}
