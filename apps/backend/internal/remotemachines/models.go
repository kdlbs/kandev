// Package remotemachines registers machines that connect outbound to Kandev.
// An expiring link with a shared secret authorizes pending claims only; each
// machine is identified by the Ed25519 key its helper generated for the claim.
package remotemachines

import (
	"errors"
	"time"
)

// Persisted machine statuses. The projected State adds online, disconnected,
// and expired-by-link, which are derived at read time.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusDenied   = "denied"
	StatusExpired  = "expired"
	StatusRevoked  = "revoked"
	StatusEnded    = "ended"
)

// Projected machine states shown to administrators and helpers.
const (
	StateOnline       = "online"
	StateDisconnected = "disconnected"
)

// Link states.
const (
	LinkActive  = "active"
	LinkExpired = "expired"
	LinkClosed  = "closed"
)

const (
	// PresenceWindow is how long a heartbeat keeps a connected machine online.
	PresenceWindow  = 45 * time.Second
	minLinkLifetime = 15 * time.Minute
	maxLinkLifetime = 7 * 24 * time.Hour
	maxLabelLength  = 80
)

var (
	ErrForbidden = errors.New("remote_machines_forbidden")
	ErrNotFound  = errors.New("remote_machines_not_found")
	ErrInvalid   = errors.New("remote_machines_invalid_request")
	ErrWorkspace = errors.New("remote_machines_invalid_workspace")
)

// StateConflict reports a decision that the machine's current state does not
// allow. The handler returns it as 409 with the current state.
type StateConflict struct{ State string }

func (e *StateConflict) Error() string { return "remote_machines_state_conflict" }

// Link is the administrator projection of an enrollment link. The secret
// digest never leaves the store.
type Link struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	WorkspaceID  string     `json:"workspace_id"`
	Label        string     `json:"label"`
	PairingURL   string     `json:"pairing_url"`
	ControlURL   string     `json:"control_url"`
	ExpiresAt    time.Time  `json:"expires_at"`
	ClosedAt     *time.Time `json:"closed_at,omitempty"`
	State        string     `json:"state"`
	MachineCount int        `json:"machine_count"`
	CreatedAt    time.Time  `json:"created_at"`
}

// Machine is the administrator projection of one enrolled machine.
type Machine struct {
	ID          string     `json:"id"`
	LinkID      string     `json:"link_id"`
	LinkLabel   string     `json:"link_label"`
	WorkspaceID string     `json:"workspace_id"`
	Fingerprint string     `json:"fingerprint"`
	Hostname    string     `json:"hostname"`
	OS          string     `json:"os"`
	Arch        string     `json:"arch"`
	LocalUser   string     `json:"local_user"`
	ProjectDir  string     `json:"project_dir"`
	State       string     `json:"state"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
}

// Overview is the list response for the settings page.
type Overview struct {
	Links    []Link    `json:"links"`
	Machines []Machine `json:"machines"`
}

// HelperDownload is one verified helper binary offered by a link.
type HelperDownload struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
}

// CreateLinkRequest is the administrator's link creation input.
type CreateLinkRequest struct {
	RequestID        string `json:"request_id"`
	WorkspaceID      string `json:"workspace_id"`
	Label            string `json:"label"`
	ExpiresInSeconds int64  `json:"expires_in_seconds"`
	Address          string `json:"address"`
}

// CreatedLink is returned once. Secret is empty when a retried request
// returns an existing link.
type CreatedLink struct {
	Link    Link             `json:"link"`
	Command string           `json:"command"`
	LinkURL string           `json:"link_url"`
	Secret  string           `json:"secret,omitempty"`
	Helpers []HelperDownload `json:"helpers"`
}

func linkState(expiresAt time.Time, closedAt *time.Time, now time.Time) string {
	if closedAt != nil {
		return LinkClosed
	}
	if !now.Before(expiresAt) {
		return LinkExpired
	}
	return LinkActive
}

// projectState derives the visible state from the persisted status, link
// activity, and heartbeat freshness.
func projectState(status string, linkActive, connected bool, lastSeen *time.Time, now time.Time) string {
	switch status {
	case StatusPending:
		if !linkActive {
			return StatusExpired
		}
		return StatusPending
	case StatusApproved:
		if connected && lastSeen != nil && now.Sub(*lastSeen) < PresenceWindow {
			return StateOnline
		}
		return StateDisconnected
	default:
		return status
	}
}

func linkURL(pairingURL, code string) string { return pairingURL + "/m/" + code }

func bootstrapCommand(pairingURL, code string) string {
	return "curl -fsS " + linkURL(pairingURL, code) + " | sh"
}
