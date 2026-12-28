package models

import "time"

// SSHWorkspaceScan is an on-demand snapshot; remote directories remain authoritative.
type SSHWorkspaceScan struct {
	ConnectionStamp string             `json:"connection_stamp"`
	ScannedAt       time.Time          `json:"scanned_at"`
	Roots           []SSHWorkspaceRoot `json:"roots"`
	Workspaces      []SSHWorkspace     `json:"workspaces"`
}

type SSHWorkspaceRoot struct {
	Path    string   `json:"path"`
	Error   string   `json:"error,omitempty"`
	Aliases []string `json:"-"`
}

type SSHWorkspace struct {
	Root          string               `json:"root"`
	Name          string               `json:"name"`
	SizeBytes     *int64               `json:"size_bytes"`
	ModifiedAt    time.Time            `json:"modified_at"`
	State         string               `json:"state"`
	Task          *SSHWorkspaceTask    `json:"task,omitempty"`
	LastCleanup   *SSHWorkspaceCleanup `json:"last_cleanup,omitempty"`
	BlockedReason string               `json:"blocked_reason,omitempty"`
	RemovalID     string               `json:"removal_id,omitempty"`
	OwnerTaskID   string               `json:"-"`
}

type SSHWorkspaceTask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type SSHWorkspaceCleanup struct {
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	At      time.Time `json:"at"`
}
