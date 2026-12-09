package process

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

func TestIsDeliveryRecovering(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"pressure", fmt.Errorf("admit: %w", errDeliveryPressure), true},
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
