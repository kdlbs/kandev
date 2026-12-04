package processidentity

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

// originalOwnerConfirmedAliveFromState separates a confirmed-live process from
// legacy or reused identities. Descendant ownership is evaluated only after the
// recorded root is proven exited or reused; an inspection error is unknown, not
// proof of a live owner.
func originalOwnerConfirmedAliveFromState(
	identity Identity,
	inspect func(Identity) (State, error),
	descendantsAlive func(Identity) (bool, error),
) (bool, error) {
	state, err := inspect(identity)
	if err != nil {
		if errors.Is(err, ErrUnverifiableIdentity) {
			return false, nil
		}
		return false, err
	}
	if state == StateAlive {
		if AgentGroupTerminated(identity) {
			return false, nil
		}
		return true, nil
	}
	if state != StateExited && state != StateReused {
		return false, nil
	}
	return descendantsAlive(identity)
}

// windowsOriginalOwnerConfirmedAlive keeps the Windows decision pure so Linux
// CI can exercise legacy identities that lack a launcher Job Object name.
func windowsOriginalOwnerConfirmedAlive(
	identity Identity,
	inspect func(Identity) (State, error),
	activeProcesses func(string) (uint32, error),
	isNotFound func(error) bool,
) (bool, error) {
	return originalOwnerConfirmedAliveFromState(identity, inspect, func(Identity) (bool, error) {
		return originalOwnerDescendantsAliveFromJob(identity, activeProcesses, isNotFound)
	})
}

// originalOwnerDescendantsAliveFromJob applies named Job Object containment to
// a proven-exited historical root. A missing job is destroyed only after its
// members terminated; an unreadable job is not proof of a live owner.
func originalOwnerDescendantsAliveFromJob(
	identity Identity,
	activeProcesses func(string) (uint32, error),
	isNotFound func(error) bool,
) (bool, error) {
	if !validWindowsJobName(identity.WindowsJobName) {
		return false, nil
	}
	active, err := activeProcesses(identity.WindowsJobName)
	if err != nil {
		if isNotFound != nil && isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return active > 0, nil
}

func validWindowsJobName(name string) bool {
	if !strings.HasPrefix(name, WindowsJobNamePrefix) {
		return false
	}
	_, err := uuid.Parse(strings.TrimPrefix(name, WindowsJobNamePrefix))
	return err == nil
}
