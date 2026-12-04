// Package processidentity records and verifies host process ownership without
// treating a PID or port alone as proof of identity.
package processidentity

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

var ErrUnverifiableIdentity = errors.New("process identity is incomplete or unsupported")

// WindowsJobNamePrefix identifies launcher-created containment objects.
const WindowsJobNamePrefix = `Local\kandev-agentctl-`

// WindowsJobNameEnv carries the launcher-owned job to its suspended child.
// The child takes it with TakeWindowsJobNameFromEnv at startup, which removes
// it from the environment so the child's descendants never inherit it.
const WindowsJobNameEnv = "KANDEV_INTERNAL_WINDOWS_JOB_NAME"

var ownWindowsJobName struct {
	sync.Mutex
	name  string
	taken bool
}

// TakeWindowsJobNameFromEnv reads the job name the launcher passed to this
// process, removes it from the process environment, and keeps it for Capture
// of this process. agentctl calls it first at startup, before it starts any
// process, so agents, scripts and nested agentctl processes do not inherit the
// outer job name and cannot record the outer job as their own. Only the first
// call that finds the variable is kept. A variable that cannot be removed is
// reported so startup does not continue while descendants could inherit it.
func TakeWindowsJobNameFromEnv() error {
	name, ok := os.LookupEnv(WindowsJobNameEnv)
	if !ok {
		return nil
	}
	if err := os.Unsetenv(WindowsJobNameEnv); err != nil {
		return fmt.Errorf("remove %s from the process environment: %w", WindowsJobNameEnv, err)
	}
	ownWindowsJobName.Lock()
	defer ownWindowsJobName.Unlock()
	if !ownWindowsJobName.taken {
		ownWindowsJobName.name = name
		ownWindowsJobName.taken = true
	}
	return nil
}

// takenWindowsJobName returns the job name taken at startup, or empty.
func takenWindowsJobName() string {
	ownWindowsJobName.Lock()
	defer ownWindowsJobName.Unlock()
	return ownWindowsJobName.name
}

type State string

const (
	StateAlive   State = "alive"
	StateExited  State = "exited"
	StateReused  State = "reused"
	StateUnknown State = "unknown"
)

// Identity binds a process ID and its containment group to an OS-specific
// birth token. Empty birth tokens represent legacy or unsupported evidence.
type Identity struct {
	PID            int    `json:"pid"`
	GroupID        int    `json:"group_id,omitempty"`
	SessionID      int    `json:"session_id,omitempty"`
	BirthToken     string `json:"birth_token,omitempty"`
	WindowsJobName string `json:"windows_job_name,omitempty"`
	// AgentGroupID and AgentBirthToken optionally name the agent process group
	// hosted by this runtime when a durable prompt was bound.
	AgentGroupID    int    `json:"agent_group_id,omitempty"`
	AgentBirthToken string `json:"agent_birth_token,omitempty"`
}

func (identity Identity) Validate() error {
	if identity.PID <= 0 || identity.BirthToken == "" {
		return ErrUnverifiableIdentity
	}
	return nil
}

func (identity Identity) String() string {
	if identity.PID <= 0 {
		return "unknown"
	}
	return fmt.Sprintf("pid=%d group=%d session=%d", identity.PID, identity.GroupID, identity.SessionID)
}

// WithAgentGroup records the process group of the agent child that this
// runtime hosted. Only a group leader with a birth token is recorded, so an
// unverifiable agent leaves the runtime-only identity unchanged.
func (identity Identity) WithAgentGroup(agent Identity) Identity {
	if agent.Validate() != nil || agent.GroupID != agent.PID {
		return identity
	}
	identity.AgentGroupID = agent.GroupID
	identity.AgentBirthToken = agent.BirthToken
	return identity
}

// OriginalOwnerConfirmedAlive reports whether evidence proves that a recorded
// historical owner is still running its work. An identity that cannot be
// verified is not a confirmed-live owner. A proven exited or reused root
// remains confirmed alive while its recorded session or agent group still has
// live members. Callers may recover a resumable native conversation only after
// this returns false.
func OriginalOwnerConfirmedAlive(identity Identity) (bool, error) {
	return originalOwnerConfirmedAliveFromState(identity, Inspect, originalOwnerDescendantsAlive)
}

// AgentGroupTerminated reports whether the recorded agent group has no live
// members. A shared runtime can outlive one session's agent, so a live root PID
// alone does not prove the session's owner is still running.
func AgentGroupTerminated(identity Identity) bool {
	if identity.AgentGroupID <= 0 || identity.AgentBirthToken == "" {
		return false
	}
	terminated, err := OwnedGroupTerminated(Identity{
		PID: identity.AgentGroupID, GroupID: identity.AgentGroupID, BirthToken: identity.AgentBirthToken,
	})
	return err == nil && terminated
}

// OriginalOwnerTerminated proves that the recorded owner stopped writing: the
// runtime's owned OS session ended, or every process in the recorded agent
// group exited. A shared runtime can outlive one session's agent, so either
// proof is sufficient. Unverifiable group evidence never proves termination.
func OriginalOwnerTerminated(identity Identity) (bool, error) {
	terminated, err := OwnedSessionTerminated(identity)
	if terminated || identity.AgentGroupID <= 0 || identity.AgentBirthToken == "" {
		return terminated, err
	}
	groupTerminated, groupErr := OwnedGroupTerminated(Identity{
		PID: identity.AgentGroupID, GroupID: identity.AgentGroupID, BirthToken: identity.AgentBirthToken,
	})
	if groupErr == nil && groupTerminated {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if errors.Is(groupErr, ErrUnverifiableIdentity) {
		return false, nil
	}
	return false, groupErr
}
