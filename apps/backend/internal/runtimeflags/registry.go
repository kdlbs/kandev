package runtimeflags

import (
	"runtime"

	"github.com/kandev/kandev/internal/common/config"
)

// ReasonPlatformUnsupported is the stable, machine-readable reason code for a
// flag that requires a host platform this install does not run on. The
// frontend translates it; it is never shown to the operator as raw text.
const ReasonPlatformUnsupported = "platform_unsupported"

// agentSurvivalAvailability implements the platform scope decision in
// system-design/agent-survival-across-restart-02.md: survival is supported on
// macOS and Linux, and unavailable on Windows, where it would trade the
// platform's kill-on-job-close safeguard for an untested adoption handshake.
func agentSurvivalAvailability() (bool, string) {
	if runtime.GOOS == "windows" {
		return false, ReasonPlatformUnsupported
	}
	return true, ""
}

// runtimeFlagRegistration keeps the public metadata and the typed config
// binding for a flag together. The function fields stay internal so the HTTP
// registry response remains metadata-only.
type runtimeFlagRegistration struct {
	definition RuntimeFlagDefinition
	read       func(*config.Config) bool
	apply      func(*config.Config, bool)
}

type runtimeFlagIdentity struct {
	key    string
	envVar string
}

const (
	keyACPV2                                      = "features.acpV2"
	envACPV2                                      = "KANDEV_FEATURES_ACP_V2"
	keyCodexAppServer                             = "features.codexAppServer"
	envCodexAppServer                             = "KANDEV_FEATURES_CODEX_APP_SERVER"
	retiredAppStatusBarKey                        = "features.appStatusBar"
	retiredAppStatusBarEnvVar                     = "KANDEV_FEATURES_APP_STATUS_BAR"
	retiredOfficeSessionIdentityKey               = "features.officeSessionIdentity"
	retiredOfficeSessionIdentityEnvVar            = "KANDEV_FEATURES_OFFICE_SESSION_IDENTITY"
	retiredProviderInterruptionContinuationKey    = "features.providerInterruptionContinuation"
	retiredProviderInterruptionContinuationEnvVar = "KANDEV_FEATURES_PROVIDER_INTERRUPTION_CONTINUATION"
)

// retiredRuntimeFlagIdentities is append-only. When a flag graduates, remove
// its active registration and move its identity here. Persisted overrides for
// unknown keys are intentionally retained, so neither the key nor environment
// variable may ever be reused for a different flag.
var retiredRuntimeFlagIdentities = []runtimeFlagIdentity{
	{key: "features.plugins", envVar: "KANDEV_FEATURES_PLUGINS"},
	{key: retiredAppStatusBarKey, envVar: retiredAppStatusBarEnvVar},
	{key: retiredOfficeSessionIdentityKey, envVar: retiredOfficeSessionIdentityEnvVar},
	{key: "features.remoteExecutorPlugins", envVar: "KANDEV_FEATURES_REMOTE_EXECUTOR_PLUGINS"},
	{key: retiredProviderInterruptionContinuationKey, envVar: retiredProviderInterruptionContinuationEnvVar},
	{key: "features.dynamicCircuitBackoffEscalation", envVar: "KANDEV_FEATURES_DYNAMIC_CIRCUIT_BACKOFF_ESCALATION"},
	{key: "features.lspBrowserContinuity", envVar: "KANDEV_FEATURES_LSP_BROWSER_CONTINUITY"},
}

var registrations = []runtimeFlagRegistration{
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.providerKeywordContext",
			EnvVar:          "KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT",
			Kind:            KindFeature,
			Label:           "Provider keyword and context classification",
			Description:     "Classifies unmatched provider diagnostics using structural signals, keyword groups, and invocation context.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskMedium,
			RiskDescription: "May change recovery classification for new provider diagnostics. Existing candidate policies and invocation safety checks still apply.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.ProviderKeywordContext },
		apply: func(cfg *config.Config, value bool) { cfg.Features.ProviderKeywordContext = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key: "features.autoStartPendingWork", EnvVar: "KANDEV_FEATURES_AUTO_START_PENDING_WORK", Kind: KindFeature,
			Label: "Automatically start admitted pending work", Description: "Starts an admitted Autopilot task's primary prepared session using its original, still-pending request when its step and Auto-run permit it.",
			Stability: StabilityExperimental, RiskLevel: RiskMedium,
			RiskDescription: "Can start agent work without another click. Explicit pauses, workflow admission, dependencies, permissions and automatic capacity still apply.", RestartRequired: true, Mutable: true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.AutoStartPendingWork },
		apply: func(cfg *config.Config, value bool) { cfg.Features.AutoStartPendingWork = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key: "features.autoContinueFromHistory", EnvVar: "KANDEV_FEATURES_AUTO_CONTINUE_FROM_HISTORY", Kind: KindFeature,
			Label: "Automatically recover unavailable native conversations", Description: "For a classified current-primary restore failure, tries the original native ID first, including negotiated archive restoration, then permits one history-only fallback per current recovery generation or block.",
			Stability: StabilityExperimental, RiskLevel: RiskMedium,
			RiskDescription: "May unarchive the same native conversation or create a history-preserving replacement under automatic admission. Other live task sessions, pauses and unknown outcomes remain protected; uncertain fallback attempts are not replayed.", RestartRequired: true, Mutable: true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.AutoContinueFromHistory },
		apply: func(cfg *config.Config, value bool) { cfg.Features.AutoContinueFromHistory = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key: "features.autoRetryUnsentRequests", EnvVar: "KANDEV_FEATURES_AUTO_RETRY_UNSENT_REQUESTS", Kind: KindFeature,
			Label: "Automatically retry requests known not to have been sent", Description: "Restores the same durable queued request only when both SQL and the authenticated same-owner native journal confirm pre-dispatch state and the original owner is terminated, preserving its delivery identity and Auto-run policy.",
			Stability: StabilityExperimental, RiskLevel: RiskMedium,
			RiskDescription: "Only proven pre-dispatch requests are selected. Dispatching, interrupted/unknown, terminal and legacy outcomes are never automatically resent.", RestartRequired: true, Mutable: true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.AutoRetryUnsentRequests },
		apply: func(cfg *config.Config, value bool) { cfg.Features.AutoRetryUnsentRequests = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.integratedControl",
			EnvVar:          "KANDEV_FEATURES_INTEGRATED_CONTROL",
			Kind:            KindFeature,
			Label:           "Integrated control",
			Description:     "Adds dedicated navigation across authorized workspaces, coordinators, and existing conversations.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskLow,
			RiskDescription: "Shows existing workspace and coordinator data. Conversation interaction retains native workspace permissions; navigation never starts an agent.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.IntegratedControl },
		apply: func(cfg *config.Config, value bool) { cfg.Features.IntegratedControl = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.workspaceCollaboration",
			EnvVar:          "KANDEV_FEATURES_WORKSPACE_COLLABORATION",
			Kind:            KindFeature,
			Label:           "Workspace collaboration",
			Description:     "Applies workspace grants to native conversation APIs and verified plugin Host callbacks. Disabling restores native permissions and retains saved grants.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskHigh,
			RiskDescription: "Plugin domain callbacks require the current SDK handler context. Unidentified or expired callbacks and grant lookup errors fail closed. Disabling explicitly restores native permissions.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.WorkspaceCollaboration },
		apply: func(cfg *config.Config, value bool) { cfg.Features.WorkspaceCollaboration = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key: "features.dynamicProfileTiers", EnvVar: "KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS",
			Kind: KindFeature, Label: "Dynamic profile tiers",
			Description: "Enables adjacent order, round-robin, and usage-paced candidate tiers with durable no-revisit fallback chains.",
			Stability:   StabilityExperimental, RiskLevel: RiskMedium,
			RiskDescription: "Requires Dynamic agent routing. Changes candidate traversal when enabled. Round-robin uses committed task, native utility, and taskless Office selections for the same dynamic profile. Usage-paced tiers rank candidates using only the last observed provider usage snapshot and never fetch on the selection path.",
			RestartRequired: true, Mutable: true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.DynamicProfileTiers },
		apply: func(cfg *config.Config, value bool) { cfg.Features.DynamicProfileTiers = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key: "features.sshConnectionManager", EnvVar: "KANDEV_FEATURES_SSH_CONNECTION_MANAGER",
			Kind: KindFeature, Label: "SSH connection manager",
			Description: "Enables SSH executors, connection management, and host enrollment. Disabling this blocks SSH executor launches and remote recovery.",
			Stability:   StabilityExperimental, RiskLevel: RiskHigh,
			RiskDescription: "Stores encrypted SSH credentials and authorizes remote access. Back up the database and matching master key together.",
			RestartRequired: true, Mutable: true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.SSHConnectionManager },
		apply: func(cfg *config.Config, value bool) { cfg.Features.SSHConnectionManager = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.office",
			EnvVar:      "KANDEV_FEATURES_OFFICE",
			Kind:        KindFeature,
			Label:       "Office mode",
			Description: "Enables autonomous agent office workflows and related settings.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskMedium,
			RiskDescription: "Office mode is still evolving. Workflows, routes, and background automation " +
				"may change between releases and should be reviewed before relying on them.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.Office },
		apply: func(cfg *config.Config, value bool) { cfg.Features.Office = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.needsYouInbox",
			EnvVar:      "KANDEV_FEATURES_NEEDS_YOU_INBOX",
			Kind:        KindFeature,
			Label:       "Inbox",
			Description: "Enables the workspace Inbox for clarification questions and failed tasks, independent of Office mode.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskLow,
			RiskDescription: "Closing or merging an unanswered question updates the question's inbox metadata. " +
				"Unanswered questions remain in turn history.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.NeedsYouInbox },
		apply: func(cfg *config.Config, value bool) { cfg.Features.NeedsYouInbox = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.auth",
			EnvVar:      "KANDEV_FEATURES_AUTH",
			Kind:        KindFeature,
			Label:       "Authentication & users",
			Description: "Requires every visitor to sign in and gives each user their own private workspaces. The first person to sign in after enabling becomes the admin.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Turning this ON locks the instance behind a login after restart — the first visitor " +
				"completes a setup wizard and becomes the admin, and existing workspaces/secrets are assigned to " +
				"them. Turning it OFF after restart makes the instance open to anyone who can reach it again. " +
				"Enable it before exposing kandev on a shared or public network.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.Auth },
		apply: func(cfg *config.Config, value bool) { cfg.Features.Auth = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.canvases",
			EnvVar:      "KANDEV_FEATURES_CANVASES",
			Kind:        KindFeature,
			Label:       "Agent-authored canvases",
			Description: "Enables isolated agent-authored web application canvases for tasks and workspaces.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Canvas applications execute arbitrary packaged browser code in a sandboxed runtime and " +
				"can access only explicitly granted Kandev data.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.Canvases },
		apply: func(cfg *config.Config, value bool) { cfg.Features.Canvases = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.multiTenancy",
			EnvVar:      "KANDEV_FEATURES_MULTI_TENANCY",
			Kind:        KindFeature,
			Label:       "Organizations",
			Description: "Adds organizations above users: every account belongs to exactly one org, and orgs cannot see each other's workspaces, tasks, or secrets. Requires Authentication & users.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Turning this ON puts every existing user, workspace and secret into a single default " +
				"organization after restart, and adds an instance operator tier that manages organizations. " +
				"It requires Authentication & users: with authentication off the instance refuses to start. " +
				"Filesystem paths and agent CLI credentials are still shared across organizations, so this is " +
				"an application-layer boundary, not a sandbox.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.MultiTenancy },
		apply: func(cfg *config.Config, value bool) { cfg.Features.MultiTenancy = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.dynamicAgentRouting",
			EnvVar:      "KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING",
			Kind:        KindFeature,
			Label:       "Dynamic agent routing",
			Description: "Enables dynamic agent profiles, provider-error routing, and shared circuit admission for fixed profiles, using the default circuit backoff ladder.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Dynamic routing can change the concrete provider used by a logical session and is still experimental. " +
				"Shared resource circuits use a 1-minute to 4-hour backoff ladder, which can delay fixed profiles and dynamic candidates; a later provider reset time can extend it. Account holds require owner release. Enable on a controlled installation.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.DynamicAgentRouting },
		apply: func(cfg *config.Config, value bool) { cfg.Features.DynamicAgentRouting = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             keyACPV2,
			EnvVar:          envACPV2,
			Kind:            KindFeature,
			Label:           "ACP v2 preview",
			Description:     "Use ACP v2 for supported local agents.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskMedium,
			RiskDescription: "After disabling the preview, reconnect running ACP v2 sessions to send new prompts.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.ACPV2 },
		apply: func(cfg *config.Config, value bool) { cfg.Features.ACPV2 = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             keyCodexAppServer,
			EnvVar:          envCodexAppServer,
			Kind:            KindFeature,
			Label:           "Codex app server",
			Description:     "Enables native Codex app-server profiles and conversations, separate from Codex ACP.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskHigh,
			RiskDescription: "Native Codex conversation and background lifecycle support is experimental. Keep Codex ACP for existing sessions and disable this flag if native sessions behave unexpectedly.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.CodexAppServer },
		apply: func(cfg *config.Config, value bool) { cfg.Features.CodexAppServer = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.usageHistory",
			EnvVar:          "KANDEV_FEATURES_USAGE_HISTORY",
			Kind:            KindFeature,
			Label:           "Usage history",
			Description:     "Retains token and cost history for statistics, plugin imports, and session cost details.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskMedium,
			RiskDescription: "Retained usage keeps bounded token and cost facts beyond task and session lifetime. Erasure and deletion completion remain active while this toggle is off.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.UsageHistory },
		apply: func(cfg *config.Config, value bool) { cfg.Features.UsageHistory = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.agentBackgroundWork",
			EnvVar:          "KANDEV_FEATURES_AGENT_BACKGROUND_WORK",
			Kind:            KindFeature,
			Label:           "Agent background work",
			Description:     "Enables normalized background work tracking, interactive controls, and subagent observation.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskMedium,
			RiskDescription: "Background work lifecycle management and UI inspection are experimental.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.AgentBackgroundWork },
		apply: func(cfg *config.Config, value bool) { cfg.Features.AgentBackgroundWork = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:             "features.opencodePlugin",
			EnvVar:          "KANDEV_FEATURES_OPENCODE_PLUGIN",
			Kind:            KindFeature,
			Label:           "OpenCode integration plugin",
			Description:     "Supplies the Kandev integration plugin to eligible OpenCode v2 task launches so native background shell outcomes can settle existing jobs.",
			Stability:       StabilityExperimental,
			RiskLevel:       RiskMedium,
			RiskDescription: "The plugin observes native shell terminal facts through a private loopback callback. Ineligible versions and failed startups keep ordinary ACP behavior.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.OpenCodePlugin },
		apply: func(cfg *config.Config, value bool) { cfg.Features.OpenCodePlugin = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.officeAgentErrorSessionVerdict",
			EnvVar:      "KANDEV_FEATURES_OFFICE_AGENT_ERROR_SESSION_VERDICT",
			Kind:        KindFeature,
			Label:       "Office agent-error session verdict",
			Description: "Waits for the failed session's verdict before failing an Office task run and queueing its on_agent_error replacement, so a successor launched in the same session keeps the work.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskMedium,
			RiskDescription: "A deferred failure is applied only when the session records a failure, or after a bounded re-check. " +
				"A failure parked when the backend restarts stays claimed until stale-claim recovery requeues it.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.OfficeAgentErrorSessionVerdict },
		apply: func(cfg *config.Config, value bool) { cfg.Features.OfficeAgentErrorSessionVerdict = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.claudeBackgroundPromptHandoff",
			EnvVar:      "KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF",
			Kind:        KindFeature,
			Label:       "Claude background prompt handoff",
			Description: "Allows Claude Code to accept a new prompt after its foreground yields while recognized background work remains active.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Claude ACP background lifecycle signals can be missing, delayed, duplicated, or ambiguous. " +
				"Enabling this experiment can misclassify session activity or dispatch overlapping prompts. " +
				"Use it only for controlled testing and disable it if a session behaves unexpectedly.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.ClaudeBackgroundPromptHandoff },
		apply: func(cfg *config.Config, value bool) { cfg.Features.ClaudeBackgroundPromptHandoff = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.claudeMidTurnSteering",
			EnvVar:      "KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING",
			Kind:        KindFeature,
			Label:       "Claude mid-turn steering",
			Description: "Delivers a new prompt into a Claude turn that is still generating, instead of holding it until the turn ends.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Whether the agent folds the delivered prompt into the running turn is decided by the agent CLI and is not advertised over the protocol, " +
				"so the message may instead run as the next turn. Enabling this also lets two prompts overlap on one session, which can misattribute a turn's " +
				"completion, usage, or tool state. Use it for controlled testing and disable it if a session behaves unexpectedly.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.ClaudeMidTurnSteering },
		apply: func(cfg *config.Config, value bool) { cfg.Features.ClaudeMidTurnSteering = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.agentSurvival",
			EnvVar:      "KANDEV_FEATURES_AGENT_SURVIVAL",
			Kind:        KindFeature,
			Label:       "Agent survival across backend restart",
			Description: "Lets a worktree or local-executor agent session survive a backend restart by adopting its still-running standalone control server instead of killing it.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Replaces the standalone control server's kill-on-restart safeguard with an adoption handshake. " +
				"Enable it only after reviewing the recovery and ownership guarantees, since it changes what happens to an agent " +
				"process when the backend restarts unexpectedly. Unavailable on Windows, where the removed safeguard is depended on.",
			RestartRequired: true,
			Mutable:         true,
			Available:       agentSurvivalAvailability,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.AgentSurvival },
		apply: func(cfg *config.Config, value bool) { cfg.Features.AgentSurvival = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.coordinator",
			EnvVar:      "KANDEV_FEATURES_COORDINATOR",
			Kind:        KindFeature,
			Label:       "Workspace coordinators",
			Description: "Enables per-workspace coordinators: a copilot conversation that proposes ordinary, unstarted tasks for a human to approve.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskLow,
			RiskDescription: "Phase 1 only proposes unstarted tasks. With coordinator control enabled, approved resume or move proposals can start an agent on an existing task. " +
				"A person must approve each proposal. Still evolving and should be reviewed before relying on it.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.Coordinator },
		apply: func(cfg *config.Config, value bool) { cfg.Features.Coordinator = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.coordinatorPhase2",
			EnvVar:      "KANDEV_FEATURES_COORDINATOR_PHASE2",
			Kind:        KindFeature,
			Label:       "Coordinator control",
			Description: "Adds per-coordinator permissions, watches, standing orders, goals and an activity log on top of workspace coordinators. Requires Workspace coordinators.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskMedium,
			RiskDescription: "Lets a coordinator act on existing tasks once a human grants the matching permission. Every action stays off until " +
				"granted, and every attempt is recorded in the activity log. Still evolving and should be reviewed before relying on it.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.CoordinatorPhase2 },
		apply: func(cfg *config.Config, value bool) { cfg.Features.CoordinatorPhase2 = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.coordinatorPhase3",
			EnvVar:      "KANDEV_FEATURES_COORDINATOR_PHASE3",
			Kind:        KindFeature,
			Label:       "Coordinator autonomy",
			Description: "Lets a coordinator run unattended within a spend ceiling and decide chosen proposal classes automatically. Requires Workspace coordinators and Coordinator control.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskHigh,
			RiskDescription: "Lets a coordinator start turns and decide proposals without a human present, bounded by a spend ceiling and " +
				"the permissions granted. Autonomy stays off per coordinator until enabled. Still evolving and should be reviewed before relying on it.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.CoordinatorPhase3 },
		apply: func(cfg *config.Config, value bool) { cfg.Features.CoordinatorPhase3 = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "features.coordinatorPhase31",
			EnvVar:      "KANDEV_FEATURES_COORDINATOR_PHASE31",
			Kind:        KindFeature,
			Label:       "Coordinator record and measure",
			Description: "Adds pausing a coordinator, the Projects scope for Watches and the coordinator's read of its own turn history. Turns are recorded whether or not this is on. Requires Workspace coordinators, Coordinator control and Coordinator autonomy.",
			Stability:   StabilityExperimental,
			RiskLevel:   RiskMedium,
			RiskDescription: "Adds controls that stop an unattended coordinator turn and narrow what a coordinator can see and act on by project, " +
				"plus a read-only turn-history tool. A paused coordinator stays paused and a stored Projects scope stays enforced while the controls are off. " +
				"Still evolving and should be reviewed before relying on it.",
			RestartRequired: true,
			Mutable:         true,
		},
		read:  func(cfg *config.Config) bool { return cfg.Features.CoordinatorPhase31 },
		apply: func(cfg *config.Config, value bool) { cfg.Features.CoordinatorPhase31 = value },
	},
	{
		definition: RuntimeFlagDefinition{
			Key:         "debug.devMode",
			EnvVar:      "KANDEV_DEBUG_DEV_MODE",
			Kind:        KindDebug,
			Label:       "Debug mode",
			Description: "Enables local diagnostic endpoints and agent message debug logs for troubleshooting backend, agent, and tool-call behavior.",
			Stability:   StabilityStable,
			RiskLevel:   RiskHigh,
			RiskDescription: "Debug mode can expose local diagnostic endpoints and write prompt, file, " +
				"and tool-call content to local debug logs. Enable it only on trusted machines.",
			RestartRequired: true,
			Mutable:         true,
			ImpliedEnvVars: []string{
				envDebugPprofEnabled,
				envDebugAgentMessages,
			},
		},
		read:  func(cfg *config.Config) bool { return cfg.Debug.DevMode || cfg.Debug.PprofEnabled },
		apply: applyDebugMode,
	},
}

func Definitions() []RuntimeFlagDefinition {
	out := make([]RuntimeFlagDefinition, len(registrations))
	for i, registration := range registrations {
		out[i] = publicDefinition(registration.definition)
	}
	return out
}

func DefinitionByKey(key string) (RuntimeFlagDefinition, bool) {
	registration, ok := registrationByKey(key)
	if !ok {
		return RuntimeFlagDefinition{}, false
	}
	return publicDefinition(registration.definition), true
}

func registrationByKey(key string) (runtimeFlagRegistration, bool) {
	for _, registration := range registrations {
		if registration.definition.Key == key {
			return registration, true
		}
	}
	return runtimeFlagRegistration{}, false
}

func publicDefinition(definition RuntimeFlagDefinition) RuntimeFlagDefinition {
	definition.ImpliedEnvVars = append([]string(nil), definition.ImpliedEnvVars...)
	return definition
}
