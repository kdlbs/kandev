package models

import "time"

type InboxItemKind string

const (
	InboxItemKindPermission  InboxItemKind = "permission"
	InboxItemKindRecovery    InboxItemKind = "recovery"
	InboxItemKindFailed      InboxItemKind = "failed"
	InboxItemKindPullRequest InboxItemKind = "pull_request"
)

type InboxItemSidecarState string

const (
	InboxItemSidecarSnoozed   InboxItemSidecarState = "snoozed"
	InboxItemSidecarDismissed InboxItemSidecarState = "dismissed"
)

type InboxItemSidecar struct {
	UserID      string                `db:"user_id"`
	WorkspaceID string                `db:"workspace_id"`
	Kind        InboxItemKind         `db:"item_kind"`
	Key         string                `db:"item_key"`
	Revision    string                `db:"revision"`
	State       InboxItemSidecarState `db:"state"`
	SnoozeUntil *time.Time            `db:"snooze_until"`
	UpdatedAt   time.Time             `db:"updated_at"`
}
