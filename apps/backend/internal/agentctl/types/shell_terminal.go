package types

const ShellTerminalSettingsCapability = "shell-terminal-settings.v1"

// ShellTerminalScope comes from the gateway's verified terminal owner.
// TaskID is empty for an environment-scoped terminal.
type ShellTerminalScope struct {
	TaskID        string `json:"task_id,omitempty"`
	EnvironmentID string `json:"environment_id,omitempty"`
}

type ShellTerminalStartRequest struct {
	TerminalID     string             `json:"terminal_id"`
	Cols           int                `json:"cols"`
	Rows           int                `json:"rows"`
	Scope          ShellTerminalScope `json:"scope,omitzero"`
	WorkingDir     string             `json:"working_dir,omitempty"`
	InitialCommand string             `json:"initial_command,omitempty"`
	AttachOnly     bool               `json:"attach_only,omitempty"`
}

type ShellTerminalStartResult struct {
	Created            bool `json:"created"`
	InitialCommandSent bool `json:"initial_command_sent"`
}

type ShellTerminalState struct {
	TerminalID string             `json:"terminal_id"`
	Scope      ShellTerminalScope `json:"scope"`
	Running    bool               `json:"running"`
}
