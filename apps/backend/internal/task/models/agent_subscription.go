package models

import (
	"encoding/json"
	"time"
)

const AgentSubscriptionSeenKeyLimit = 128

type AgentSubscriptionTargetKind string

const (
	AgentSubscriptionTargetSession       AgentSubscriptionTargetKind = "session"
	AgentSubscriptionTargetTask          AgentSubscriptionTargetKind = "task"
	AgentSubscriptionTargetChangeRequest AgentSubscriptionTargetKind = "change_request"
	AgentSubscriptionTargetPlugin        AgentSubscriptionTargetKind = "plugin"
)

type AgentSubscriptionMode string

const (
	AgentSubscriptionModeObserve AgentSubscriptionMode = "observe"
	AgentSubscriptionModeWait    AgentSubscriptionMode = "wait"
)

type AgentSubscriptionStatus string

const (
	AgentSubscriptionStatusActive AgentSubscriptionStatus = "active"
	AgentSubscriptionStatusEnded  AgentSubscriptionStatus = "ended"
)

type AgentSubscriptionEndReason string

const (
	AgentSubscriptionEndUnsubscribed           AgentSubscriptionEndReason = "unsubscribed"
	AgentSubscriptionEndRemovedByUser          AgentSubscriptionEndReason = "removed_by_user"
	AgentSubscriptionEndTargetEnded            AgentSubscriptionEndReason = "target_ended"
	AgentSubscriptionEndMerged                 AgentSubscriptionEndReason = "merged"
	AgentSubscriptionEndClosed                 AgentSubscriptionEndReason = "closed"
	AgentSubscriptionEndUnlinked               AgentSubscriptionEndReason = "unlinked"
	AgentSubscriptionEndSubscriberTaskArchived AgentSubscriptionEndReason = "subscriber_task_archived"
	AgentSubscriptionEndTaskTransferred        AgentSubscriptionEndReason = "task_transferred"
	AgentSubscriptionEndSourceRemoved          AgentSubscriptionEndReason = "source_removed"
)

type AgentSubscriptionPendingState string

const (
	AgentSubscriptionPendingStatePending AgentSubscriptionPendingState = "pending"
	AgentSubscriptionPendingStateQueued  AgentSubscriptionPendingState = "queued"
)

type AgentSubscriptionPendingOccurrence struct {
	OccurrenceID       string                        `json:"occurrence_id"`
	State              AgentSubscriptionPendingState `json:"state"`
	RecipientSessionID string                        `json:"recipient_session_id,omitempty"`
	EntryID            string                        `json:"entry_id,omitempty"`
	Detail             string                        `json:"detail,omitempty"`
	Terminal           bool                          `json:"terminal,omitempty"`
	RetryAttempt       int                           `json:"retry_attempt,omitempty"`
	NextRetryAt        *time.Time                    `json:"next_retry_at,omitempty"`
	FirstRetryAt       *time.Time                    `json:"first_retry_at,omitempty"`
	LastRetryCode      string                        `json:"last_retry_code,omitempty"`
}

type AgentSubscriptionOccurrence struct {
	LastKey  string                              `json:"last_key,omitempty"`
	SeenKeys []string                            `json:"seen_keys,omitempty"`
	Pending  *AgentSubscriptionPendingOccurrence `json:"pending,omitempty"`
}

type AgentSubscription struct {
	ID                     string                                 `json:"id"`
	WorkspaceID            string                                 `json:"workspace_id"`
	SubscriberTaskID       string                                 `json:"subscriber_task_id"`
	SubscriberSessionID    string                                 `json:"subscriber_session_id"`
	TargetKind             AgentSubscriptionTargetKind            `json:"target_kind"`
	TargetKey              string                                 `json:"target_key"`
	TargetTaskID           string                                 `json:"target_task_id"`
	TargetSessionID        string                                 `json:"target_session_id,omitempty"`
	TargetURL              string                                 `json:"target_url,omitempty"`
	TargetLabel            string                                 `json:"target_label,omitempty"`
	TargetRef              json.RawMessage                        `json:"target_ref,omitempty"`
	PluginInstallationID   string                                 `json:"plugin_installation_id,omitempty"`
	Mode                   AgentSubscriptionMode                  `json:"mode"`
	Events                 []string                               `json:"events"`
	Status                 AgentSubscriptionStatus                `json:"status"`
	EndReason              AgentSubscriptionEndReason             `json:"end_reason,omitempty"`
	Occurrences            map[string]AgentSubscriptionOccurrence `json:"occurrences,omitempty"`
	Revision               int64                                  `json:"revision"`
	LastEvent              string                                 `json:"last_event,omitempty"`
	LastWakeAt             *time.Time                             `json:"last_wake_at,omitempty"`
	LastRecipientSessionID string                                 `json:"last_recipient_session_id,omitempty"`
	WakeCount              int64                                  `json:"wake_count"`
	LastObservedAt         *time.Time                             `json:"last_observed_at,omitempty"`
	CreatedAt              time.Time                              `json:"created_at"`
	UpdatedAt              time.Time                              `json:"updated_at"`
	EndedAt                *time.Time                             `json:"ended_at,omitempty"`
}
