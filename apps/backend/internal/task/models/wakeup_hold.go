package models

import "time"

const SessionMetaKeyWakeupHold = "wakeup_hold"
const WakeupHoldLegacyRevisionPrefix = "legacy-"

type WakeupHoldState string

const (
	WakeupHoldStateArming  WakeupHoldState = "arming"
	WakeupHoldStateHeld    WakeupHoldState = "held"
	WakeupHoldStateBlocked WakeupHoldState = "blocked"
)

type WakeupHold struct {
	Revision                string             `json:"revision"`
	TurnID                  string             `json:"turn_id,omitempty"`
	StoppedPromptGeneration uint64             `json:"stopped_prompt_generation,omitempty"`
	TurnStartedAt           time.Time          `json:"turn_started_at"`
	State                   WakeupHoldState    `json:"state"`
	ResumeRequested         bool               `json:"resume_requested,omitempty"`
	Blocked                 *BlockedWakeupInfo `json:"blocked,omitempty"`
}

type BlockedWakeupInfo struct {
	At             time.Time `json:"at"`
	Cause          string    `json:"cause,omitempty"`
	WorkID         string    `json:"work_id,omitempty"`
	Title          string    `json:"title,omitempty"`
	ExitCode       *int      `json:"exit_code,omitempty"`
	FirstToolTitle string    `json:"first_tool_title,omitempty"`
	Resumable      bool      `json:"resumable"`
	Gap            bool      `json:"gap,omitempty"`
}
