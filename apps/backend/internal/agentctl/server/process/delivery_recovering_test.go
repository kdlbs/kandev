package process

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	agenttypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

func TestIsDeliveryRecovering(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"pressure", fmt.Errorf("admit: %w", errDeliveryPressure), true},
		{"sticky pressure", fmt.Errorf("%w: %w", errDeliveryPressure, errDeliveryBlockedSticky), false},
		{"journal closed", fmt.Errorf("admit: %w", journal.ErrJournalClosed), true},
		{"other", errors.New("disk full"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := IsDeliveryRecovering(tc.err); got != tc.want {
			t.Errorf("%s: IsDeliveryRecovering = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDeliveryBlockedErrorClassifiesRecoverableVsSticky(t *testing.T) {
	cases := []struct {
		name           string
		manager        *Manager
		wantRecovering bool
	}{
		{
			name:           "guarded drain is recovering",
			manager:        &Manager{deliveryBlocked: true, deliveryHealth: DeliveryHealth{State: "guarded"}},
			wantRecovering: true,
		},
		{
			name:           "storage error is sticky",
			manager:        &Manager{deliveryBlocked: true, deliveryHealth: DeliveryHealth{State: deliveryStorageError}},
			wantRecovering: false,
		},
		{
			name:           "cancellation failed is sticky",
			manager:        &Manager{deliveryBlocked: true, deliveryCancellationFailed: true, deliveryHealth: DeliveryHealth{State: "cancellation_failed"}},
			wantRecovering: false,
		},
		{
			name: "recorded failure snapshot is sticky",
			manager: &Manager{
				deliveryBlocked: true,
				deliveryHealth:  DeliveryHealth{State: "guarded", Failure: &agenttypes.DeliveryFailureSnapshot{}},
			},
			wantRecovering: false,
		},
	}
	for _, tc := range cases {
		err := tc.manager.deliveryBlockedErrorLocked()
		if !errors.Is(err, errDeliveryPressure) {
			t.Fatalf("%s: expected errDeliveryPressure, got %v", tc.name, err)
		}
		if got := IsDeliveryRecovering(err); got != tc.wantRecovering {
			t.Errorf("%s: IsDeliveryRecovering = %v, want %v", tc.name, got, tc.wantRecovering)
		}
	}
}
