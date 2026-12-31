package opencodeplugin

import "time"

const (
	// ProtocolVersion is the current bootstrap and wire contract.
	ProtocolVersion = 1

	// BehaviorShellOutcomes reports native shell terminal outcomes.
	BehaviorShellOutcomes = "shell-outcomes"
	// ShellOutcomesVersion is the reviewed shell behavior version.
	ShellOutcomesVersion = 1
	// BehaviorScheduledTurns observes attributed native scheduled root runs.
	BehaviorScheduledTurns = "scheduled-turns"
	// ScheduledTurnsVersion is the reviewed scheduled turns behavior version.
	ScheduledTurnsVersion = 1
	// ScheduledTurnKindUncertain reports that an owned scheduled run lost
	// ordered evidence and must remain uncertain.
	ScheduledTurnKindUncertain = "scheduled.turn.uncertain"
	// ScheduledLostOwnershipReason explains uncertainty after a restart loses
	// scheduled ownership before the committed start is replayed.
	ScheduledLostOwnershipReason = "scheduled turn ownership was lost before replay"
	// BehaviorContextWindow reports measured context usage for a bound turn.
	BehaviorContextWindow = "context-window"
	// ContextWindowVersion is the reviewed context window behavior version.
	ContextWindowVersion = 1
	// ContextWindowKind identifies one context window observation payload.
	ContextWindowKind = "context.window"
	// MaxContextValueBytes bounds identity and model fields in a context payload.
	MaxContextValueBytes = 256

	// MaxScheduledTextBytes bounds one assistant text delta chunk.
	MaxScheduledTextBytes = 16 << 10
	// MaxScheduledToolInputBytes bounds one tool input payload.
	MaxScheduledToolInputBytes = 32 << 10
	// MaxScheduledToolOutputBytes bounds one tool output payload.
	MaxScheduledToolOutputBytes = 32 << 10
	// MaxScheduledOpenTools bounds concurrently tracked tools per run.
	MaxScheduledOpenTools = 128
	// MaxScheduledRecoveredRuns bounds durable open runs reconciled at binding.
	MaxScheduledRecoveredRuns = 8
	// MaxScheduledRecoveredTextParts bounds reconstructed assistant text parts.
	MaxScheduledRecoveredTextParts = 1024
	// MaxScheduledRecoveredTextBytes bounds reconstructed assistant output.
	MaxScheduledRecoveredTextBytes = 8 << 20
	// MaxScheduledValueBytes bounds identity and text metadata fields.
	MaxScheduledValueBytes = 1024
	// MaxScheduledErrorBytes bounds a terminal error message.
	MaxScheduledErrorBytes = 4 << 10

	// MaxEventRequestBytes bounds one event batch body.
	MaxEventRequestBytes = 64 << 10
	// MaxEventsPerRequest bounds observations in one batch.
	MaxEventsPerRequest = 64
	// MaxClaims bounds the owned shell claim set for one launch.
	MaxClaims = 256
	// MaxIdentityBytes bounds a stable event identity.
	MaxIdentityBytes = 256
	// MaxHelloRequestBytes bounds the hello body.
	MaxHelloRequestBytes = 16 << 10

	// ConfigPollTimeout is the long-poll ceiling.
	ConfigPollTimeout = 15 * time.Second
	// InstanceStaleTimeout is how long a ready instance may have no
	// configuration poll before a replacement may take its place.
	InstanceStaleTimeout = 10 * time.Second
	// RequestTimeout bounds ordinary event/hello requests.
	RequestTimeout = 5 * time.Second
	// ReadinessBudget bounds the handshake after the plugin first contacts the
	// host. CLI boot is not part of this budget.
	ReadinessBudget = 5 * time.Second
	// BootBudget bounds how long a prepared launch waits for the plugin's first
	// callback before the integration is disabled for that process.
	BootBudget = 30 * time.Second
	// ConfigApplyBudget bounds the binding-before-prompt lookup wait when the
	// plugin configuration loop is delayed or retrying.
	ConfigApplyBudget = 2 * time.Second
)
