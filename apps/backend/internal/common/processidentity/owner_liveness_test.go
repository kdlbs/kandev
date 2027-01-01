package processidentity

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestWindowsOriginalOwnerConfirmedAliveSeparatesLegacyExitsFromLiveOwners(t *testing.T) {
	legacy := Identity{PID: 42, BirthToken: "windows:100"}
	named := Identity{PID: 42, BirthToken: "windows:100",
		WindowsJobName: WindowsJobNamePrefix + uuid.NewString()}
	notFound := func(error) bool { return true }

	tests := []struct {
		name           string
		identity       Identity
		state          State
		inspectErr     error
		active         uint32
		activeErr      error
		isNotFound     func(error) bool
		wantAlive      bool
		wantErr        bool
		wantJobQueried bool
	}{
		{name: "alive process", identity: legacy, state: StateAlive, wantAlive: true},
		{name: "legacy exited", identity: legacy, state: StateExited},
		{name: "legacy reused", identity: legacy, state: StateReused},
		{name: "unverifiable inspection", identity: legacy, state: StateUnknown, inspectErr: ErrUnverifiableIdentity},
		{name: "named job active", identity: named, state: StateExited, active: 2, wantAlive: true, wantJobQueried: true},
		{name: "named job empty", identity: named, state: StateExited, active: 0, wantJobQueried: true},
		{name: "named job closed", identity: named, state: StateExited, activeErr: errors.New("gone"),
			isNotFound: notFound, wantJobQueried: true},
		{name: "named job query fails", identity: named, state: StateExited, activeErr: errors.New("denied"),
			wantErr: true, wantJobQueried: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queried := false
			alive, err := windowsOriginalOwnerConfirmedAlive(tt.identity,
				func(Identity) (State, error) { return tt.state, tt.inspectErr },
				func(string) (uint32, error) {
					queried = true
					return tt.active, tt.activeErr
				},
				tt.isNotFound)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %t", err, tt.wantErr)
			}
			if alive != tt.wantAlive {
				t.Fatalf("alive = %t, want %t", alive, tt.wantAlive)
			}
			if queried != tt.wantJobQueried {
				t.Fatalf("job queried = %t, want %t", queried, tt.wantJobQueried)
			}
		})
	}
}

func TestWindowsOriginalOwnerConfirmedAliveRejectsMalformedJobName(t *testing.T) {
	identity := Identity{PID: 42, BirthToken: "windows:100", WindowsJobName: "unrelated-job"}
	alive, err := windowsOriginalOwnerConfirmedAlive(identity,
		func(Identity) (State, error) { return StateExited, nil },
		func(string) (uint32, error) {
			t.Fatal("malformed job name must not be opened")
			return 0, nil
		},
		nil)
	if err != nil || alive {
		t.Fatalf("alive = %t, err = %v; want false, nil", alive, err)
	}
}
