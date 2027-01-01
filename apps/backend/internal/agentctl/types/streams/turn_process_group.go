package streams

import (
	"strings"
	"time"
)

const turnProcessGroupStopDataPrefix = "kandev_process_group:"

type TurnProcessGroupListStatus string

const (
	TurnProcessGroupListNotApplicable TurnProcessGroupListStatus = "not_applicable"
	TurnProcessGroupListKnown         TurnProcessGroupListStatus = "known"
	TurnProcessGroupListUnknown       TurnProcessGroupListStatus = "unknown"
)

type TurnProcessGroupMatchCandidate struct {
	WorkID    string    `json:"work_id"`
	Command   string    `json:"command"`
	StartedAt time.Time `json:"started_at"`
}

type TurnProcessGroupListRequest struct {
	TurnStartedAt time.Time                        `json:"turn_started_at"`
	Candidates    []TurnProcessGroupMatchCandidate `json:"candidates,omitempty"`
}

type TurnProcessGroup struct {
	Handle        string    `json:"handle"`
	Command       string    `json:"command"`
	StartedAt     time.Time `json:"started_at"`
	MatchedWorkID string    `json:"matched_work_id,omitempty"`
	StopAvailable bool      `json:"stop_available"`
}

type TurnProcessGroupListResponse struct {
	Status       TurnProcessGroupListStatus `json:"status"`
	HoldRevision string                     `json:"hold_revision,omitempty"`
	Groups       []TurnProcessGroup         `json:"groups,omitempty"`
}

func TurnProcessGroupStopData(handle string) string {
	return turnProcessGroupStopDataPrefix + strings.TrimSpace(handle)
}

func ParseTurnProcessGroupStopData(data string) (string, bool) {
	handle, ok := strings.CutPrefix(data, turnProcessGroupStopDataPrefix)
	handle = strings.TrimSpace(handle)
	return handle, ok && handle != ""
}

// ResourceAgentNotRunningCode marks a counters response of an instance that has
// no live agent.
const ResourceAgentNotRunningCode = "agent_not_running"

// ResourceCountersRequest asks agentctl for the processes one execution owns.
type ResourceCountersRequest struct {
	// Candidates let agentctl label processes of a background workload.
	Candidates []TurnProcessGroupMatchCandidate `json:"candidates,omitempty"`
	// Commands adds command lines with likely secrets masked.
	Commands bool `json:"commands,omitempty"`
}
