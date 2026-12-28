package models

import "time"

// SSHWorkspaceRemoval records a checked directory until deletion is confirmed.
type SSHWorkspaceRemoval struct {
	ID              string    `db:"id"`
	HostFingerprint string    `db:"host_fingerprint"`
	Host            string    `db:"host"`
	Port            int       `db:"port"`
	SSHUser         string    `db:"ssh_user"`
	Root            string    `db:"root"`
	Name            string    `db:"name"`
	TaskID          string    `db:"task_id"`
	Phase           string    `db:"phase"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

const (
	SSHWorkspaceRemovalChecked  = "checked"
	SSHWorkspaceRemovalDeleting = "deleting"
)

// SSHWorkspaceRemovalHost is the pinned endpoint for an open removal.
type SSHWorkspaceRemovalHost struct {
	HostFingerprint string
	Host            string
	Port            int
	SSHUser         string
}
