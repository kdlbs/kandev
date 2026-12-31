---
status: draft
system: agents
created: 2026-10-28
owners:
  - kandev
---

# Kandev integration plugin for OpenCode v2

The [qualified command wait extension](../../disambiguate-waiting/system-design/command-wait.md)
supersedes the terminal-only, explicit background input and liveness limits
below for negotiated ACP 1 shell claims. A foreground timeout can supply a
candidate. Live status additionally requires the native snapshot. All other
paths retain the baseline contract below.


## Overview

Kandev supplies one integration plugin when it launches an eligible OpenCode v2
runtime. Users do not install or start this plugin separately. The first behavior
reports native shell outcomes that OpenCode does not publish through ACP.

Agents owns this contract because it defines provider integration and capability
ownership. Tasks stores its observations. Platform transports them. The existing
background-work viewer shows their results.

The integration is an OpenCode server plugin. It is separate from marketplace
plugins that extend the Kandev host. Future behaviors extend this integration
through explicit modules with their own contracts.

## Terms

- **Integration plugin:** the single Kandev-supplied OpenCode server extension.
- **Behavior:** an independently enabled capability inside that extension.
- **Launch lease:** the integration identity for one Kandev-owned agent process.
- **Claim:** Kandev's association between a confirmed background launch and a
  native session, shell, and origin turn.
- **Eligible runtime:** a managed or native OpenCode v2 runtime with a verified
  stable version of at least 2.2.0.
- **Supported runtime:** an eligible runtime where the plugin completes its
  startup handshake and confirms the requested behavior.

## Requirements

### REQ-AGENTS-OPENCODE-PLUGIN-001: Automatic launch integration

**Intent:** Supply the integration with the runtime that owns the conversation.

- **AC-AGENTS-OPENCODE-PLUGIN-001.1:** Kandev shall automatically supply the integration for eligible OpenCode v2 task sessions over either ACP version.
- **AC-AGENTS-OPENCODE-PLUGIN-001.2:** When Kandev supplies the integration, users shall not need a separate plugin installation, npm command, or start action.
- **AC-AGENTS-OPENCODE-PLUGIN-001.3:** When an eligible session starts on another executor, that executor shall supply the same reviewed integration artifact and launch contract.
- **AC-AGENTS-OPENCODE-PLUGIN-001.4:** When Kandev supplies the integration, existing user plugins, configuration precedence, credentials, and MCP configuration shall retain their meanings.
- **AC-AGENTS-OPENCODE-PLUGIN-001.5:** When a session starts again, Kandev shall supply one integration instance for its new process. Repeated preparation shall not duplicate plugin entries.
- **AC-AGENTS-OPENCODE-PLUGIN-001.6:** When Kandev adopts a retained process, it shall retain that process's integration ownership. It shall not install another plugin into the live process.
- **AC-AGENTS-OPENCODE-PLUGIN-001.7:** When v1, an ineligible runtime, a probe, a utility, or CLI passthrough starts, Kandev shall preserve its current launch without this integration.

### REQ-AGENTS-OPENCODE-PLUGIN-002: Explicit behavior modules

**Intent:** Add future Kandev behaviors without a second integration lifecycle.

- **AC-AGENTS-OPENCODE-PLUGIN-002.1:** When Kandev adds a compatible behavior, it shall reuse plugin installation, ownership, authentication, delivery, and cleanup.
- **AC-AGENTS-OPENCODE-PLUGIN-002.2:** When one behavior is disabled or unsupported, the integration shall not activate it. Independently supported behaviors shall remain available.
- **AC-AGENTS-OPENCODE-PLUGIN-002.3:** When a behavior or its contract version is unknown, the receiver shall reject its effects without granting another capability.
- **AC-AGENTS-OPENCODE-PLUGIN-002.4:** The plugin shall expose only negotiated shell outcomes, scheduled turn observations, and context window measurements. Extension support shall not expose arbitrary commands, scripts, prompts, or host mutations.
- **AC-AGENTS-OPENCODE-PLUGIN-002.5:** When a behavior reports an error, ordinary ACP conversation shall remain available. The integration shall report the affected capability as unavailable.

### REQ-AGENTS-OPENCODE-PLUGIN-003: Owned and reliable observations

**Intent:** Apply genuine observations to the original job without changing turn ownership.

- **AC-AGENTS-OPENCODE-PLUGIN-003.1:** When an observation arrives, Kandev shall accept its effects only for the current launch lease and an owned native-session claim.
- **AC-AGENTS-OPENCODE-PLUGIN-003.2:** When a callback has a foreign execution, stale lease, removed claim, or superseded native session, it shall have no effects.
- **AC-AGENTS-OPENCODE-PLUGIN-003.3:** When delivery retries an accepted observation, Kandev shall retain one logical result. A delayed observation shall not reverse a terminal outcome.
- **AC-AGENTS-OPENCODE-PLUGIN-003.4:** When a sender receives an acceptance acknowledgement, the observation shall have crossed Kandev's durable delivery boundary.
- **AC-AGENTS-OPENCODE-PLUGIN-003.5:** When a result precedes its launch association, bounded correlation shall preserve the result or report uncertainty. It shall not invent an association.
- **AC-AGENTS-OPENCODE-PLUGIN-003.6:** When a stream gap, capacity limit, or runtime loss removes evidence, Kandev shall preserve known history and leave unproved outcomes unknown.
- **AC-AGENTS-OPENCODE-PLUGIN-003.7:** When the plugin reports a job outcome, it shall preserve conversation turns, workflow placement, tasks, and prompt admission.
- **AC-AGENTS-OPENCODE-PLUGIN-003.8:** When diagnostics describe the integration, they shall exclude callback credentials, prompts, command output, and private environment values.

### REQ-AGENTS-OPENCODE-PLUGIN-004: Controlled activation and compatibility

**Intent:** Activate reviewed provider support without changing runtime selection.

- **AC-AGENTS-OPENCODE-PLUGIN-004.1:** All shipped profiles shall supply the integration without operator setup. Desktop and phone Feature Toggles shall omit the plugin switch. Earlier environment and stored overrides shall have no effect.
- **AC-AGENTS-OPENCODE-PLUGIN-004.2:** Ineligible launches shall receive no integration files, listeners, credentials, subscriptions or observations.
- **AC-AGENTS-OPENCODE-PLUGIN-004.3:** When runtime or plugin compatibility cannot be established, Kandev shall retain ordinary ACP behavior and the existing unknown-job fallback.
- **AC-AGENTS-OPENCODE-PLUGIN-004.4:** When the selected runtime is incompatible, the integration shall not migrate, upgrade, replace, or downgrade OpenCode automatically.
- **AC-AGENTS-OPENCODE-PLUGIN-004.5:** When shared background-work support is disabled, the shell-outcomes behavior shall not claim jobs or publish workload observations.
- **AC-AGENTS-OPENCODE-PLUGIN-004.6:** When equivalent upstream capability becomes available, Kandev shall select one proven observation source for each behavior. It shall not publish duplicate results from two sources.
- **AC-AGENTS-OPENCODE-PLUGIN-004.7:** Attempt startup once per new eligible process, including a fresh ACP compatibility fallback.
- **AC-AGENTS-OPENCODE-PLUGIN-004.8:** When a process is eligible, Kandev shall enable a plugin behavior only after that process starts its event subscription and confirms the behavior contract.
- **AC-AGENTS-OPENCODE-PLUGIN-004.9:** When Kandev evaluates an enabled integration launch, diagnostics shall distinguish version eligibility from plugin readiness and identify the reason for a skip or startup error.

### REQ-AGENTS-OPENCODE-PLUGIN-005: Scheduled execution visibility

**Intent:** Observe native scheduled activity under the shared automatic turn contract.

- **AC-AGENTS-OPENCODE-PLUGIN-005.1:** When a supported native automation starts a new execution in the bound root session, desktop and phone shall show one active turn with its tools and assistant output in that conversation, even over ACP v1. The system shall never resubmit the automation prompt.
- **AC-AGENTS-OPENCODE-PLUGIN-005.2:** Success, interruption or failure shall settle only the matching run once. Reopening the conversation shall preserve committed history. Automatic observations alone shall never advance workflow placement or answer permission requests.

### REQ-AGENTS-OPENCODE-PLUGIN-006: Context during a running turn

**Intent:** A user following a long tool sequence can see the latest measured context before the assistant finishes.

- **AC-AGENTS-OPENCODE-PLUGIN-006.1:** On a supported root conversation without ACP usage, the first completed model step with valid usage and a known window shall populate the desktop and phone composer ring. Show it without waiting for a refresh interval, even with shell inspection unavailable.
- **AC-AGENTS-OPENCODE-PLUGIN-006.2:** The details shall reflect the latest published step and its model limit, including cache and reasoning once. A model change or compaction may lower usage. Child sessions, stale deliveries, duplicates and obsolete generations shall never overwrite the current measurement.
- **AC-AGENTS-OPENCODE-PLUGIN-006.3:** A current native ACP report shall take precedence over overlapping plugin data. Reopening shall retain the latest accepted measurement. Plugin observations shall leave billing, usage history totals, compaction counts and turn completion unchanged.
- **AC-AGENTS-OPENCODE-PLUGIN-006.4:** With missing or invalid evidence, unsupported events or plugin failure, chat and independent behaviors shall remain usable. Show no fabricated reading. A later valid report shall restore updates without requiring a new conversation.
- **AC-AGENTS-OPENCODE-PLUGIN-006.5:** During a healthy running turn, combine bursty steps into the newest changed reading. Space successive plugin submissions at least 10 seconds apart per bound turn. Submit a pending change at the next deadline even if steps pause. Identical readings and idle periods shall generate no additional updates. Native ACP reports, Stop and completion shall never wait for the deadline.

### REQ-AGENTS-OPENCODE-PLUGIN-007: Continuity after a plugin reload

**Intent:** Job tracking survives when OpenCode unloads and reloads a workspace.

- **AC-AGENTS-OPENCODE-PLUGIN-007.1:** When OpenCode reloads the workspace of a running session, for example after a long idle period, the reloaded integration shall resume all negotiated behaviors without a new session or user action. Jobs started after that shall show their running state and outcome.
- **AC-AGENTS-OPENCODE-PLUGIN-007.2:** One integration instance shall report for a session at a time. An instance from another process or workspace shall not replace it, also when that instance has the launch configuration. A replaced instance shall have no further effects.
- **AC-AGENTS-OPENCODE-PLUGIN-007.3:** A reload shall not delay or block the conversation. A job whose evidence was lost during the reload shall stay unknown. Earlier results shall not change or repeat.
- **AC-AGENTS-OPENCODE-PLUGIN-007.4:** When a ready integration stops responding, diagnostics shall record the loss once, and record the recovery when it occurs.

### REQ-AGENTS-OPENCODE-PLUGIN-008: Visible uncertainty

**Intent:** A user can see that jobs were started when Kandev cannot confirm their state.

This extends the running count in
[AC-AGENTS-BACKGROUND-WORK-005.1](background-work.md).

- **AC-AGENTS-OPENCODE-PLUGIN-008.1:** In an idle OpenCode session with no running job or command wait to show, the area above the input shall show the number of unknown jobs started since the latest user message. The label shall say that their status is unknown. It shall not say that they are running.
- **AC-AGENTS-OPENCODE-PLUGIN-008.2:** The label shall open the job History on desktop and phone. It shall disappear when the user sends a message, or when no such job is unknown. Page reload shall keep it.

## Initial behavior and related requirements

[Background-work requirements](background-work.md) own shell outcomes, history,
desktop and phone results, and truthful unknown activity. In particular,
AC-AGENTS-BACKGROUND-WORK-007.6 through .9 define this module's initial outcome.
This document does not duplicate those criteria.

## Out of scope

The [automatic delivery contract](background-work.md) covers scheduled turns.
Unrelated automatic responses, detached shell liveness, process
controls, live output, transcript recovery, historical backfill, and OpenCode v1
plugins remain outside this package. The plugin does not become a general remote
command service. Future behaviors require explicit requirements and evidence.

- [System design](../system-design/opencode-kandev-plugin.md)
- [Implementation package](../../../plans/opencode-kandev-plugin/plan.md)
- [Version compatibility update](../../../plans/opencode-plugin-compatibility/plan.md)

- [Reload design](../system-design/opencode-plugin-reload.md)
- [Context and automatic negotiation](../../../plans/opencode-context-and-acp-defaults/plan.md)
