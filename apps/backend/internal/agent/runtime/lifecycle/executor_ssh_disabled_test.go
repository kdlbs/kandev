package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/sshconnections"
)

// A disabled connection manager wires no resolver, so a saved SSH profile must
// fail closed before any dial.
// @covers AC-PLATFORM-ROLLOUT-003.2
func TestSSHDisabledManagerRefusesToDial(t *testing.T) {
	executor := &SSHExecutor{}
	for _, tc := range []struct {
		name     string
		metadata map[string]interface{}
		admit    bool
		want     error
	}{
		{"disabled-launch", map[string]interface{}{MetadataKeySSHConnectionID: "saved"}, true, sshconnections.ErrDisabled},
		{"disabled-recovery", map[string]interface{}{MetadataKeySSHConnectionID: "saved"}, false, sshconnections.ErrDisabled},
		{"disabled-legacy-launch", map[string]interface{}{}, true, sshconnections.ErrInvalidRoute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, client, abandon, err := executor.dialSession(context.Background(), "session", tc.metadata, tc.admit)
			if !errors.Is(err, tc.want) || client != nil || abandon != nil {
				t.Fatalf("dialSession = (client %v, err %v), want %v without a connection", client, err, tc.want)
			}
		})
	}
}
