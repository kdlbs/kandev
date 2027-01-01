---
status: draft
system: agents
created: 2026-08-24
updated: 2026-11-08
owners:
  - kandev
---

# Managed npm runtime recovery requirements

## Overview

Managed npm runtimes use exact reviewed package versions. Stale npm metadata
can hide a published version and stop the agent before ACP initialization.
Missing execution metadata can also stop a cached runtime before initialization.

Kandev retries recoverable setup failures without requiring the end user to operate npm. Strict ETARGET recovery applies to host capability probes and task launches.
Broader bounded setup recovery applies to task launches on local PC, local Docker,
and remote SSH executors.

Managed runtime package resolution is independent of the task repository's
project npm configuration. A repository release-age policy must not prevent an
operator-selected, successfully validated runtime from starting.

Requirements 001 through 004 retain the existing contract. Requirement 005
adds recovery of a missing bundled Codex platform dependency. [Requirement 006](managed-npm-cache-recovery.md)
adds recovery of incomplete npm execution trees after an upgrade or restart.
Each delivery package records its own implementation status.

[Requirement 007](managed-npm-repair-reuse.md) extends verified cache
recovery with reuse across launches. It preserves the shared-tree protection rule.

## Terminology

- **Managed npm runtime:** A registered agent runtime that Kandev launches through an exact npm package version. This includes ACP and managed native Codex app-server.
- **Execution tree:** The deterministic npm `_npx` directory for one exact package specification.
- **Executor-local:** An operation that runs in the environment that hosts the agent process and its npm cache.

## Requirements

### REQ-AGENTS-MANAGED-RUNTIME-RECOVERY-001: Transparent executor recovery

**Intent:** Restore a managed runtime after stale npm metadata without changing the selected package, version, executor, or session.

**User story:** As a Kandev user, I want runtime repair to occur automatically, so that I do not operate npm on an execution host.

#### Acceptance criteria

- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.1:** When a supported executor reports strict npm `ETARGET` evidence before ACP initialization, Kandev shall retry the same runtime once. This includes a stable exact dependency version reported by the managed npm process when complete startup evidence identifies the failed process generation and the original command preferred cached metadata. Prerelease versions, version ranges, and release-age policy refusals do not qualify.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.2:** The supported executors shall be local PC, local Docker, and remote SSH.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.3:** A successful retry shall continue the original session without a failure card or user action.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.4:** The retry shall preserve the trusted package, exact version, registry, command prefix, ACP arguments, model, permissions, executor, and session identity.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.5:** When the retry fails, Kandev shall report the npm preparation error and offer one **Retry runtime** action.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.6:** When a host capability probe reports the same strict npm `ETARGET` evidence, Kandev shall retry the same probe once with online-preferred metadata, without deleting its shared execution tree before it publishes a failed capability status.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.7:** Capability-probe recovery and failure shall not change a persisted profile's selected model, fallback model, mode, active runtime version, or enabled state.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.8:** When the host capability-probe retry succeeds, Kandev shall publish the recovered capability catalogue without requiring a task launch, restart, or user action.

### REQ-AGENTS-MANAGED-RUNTIME-RECOVERY-002: Scoped executor-local repair

**Intent:** Repair only the cache entry that belongs to the failed trusted runtime.

#### Acceptance criteria

- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.1:** Kandev shall resolve the npm cache with the failed agent process environment on its execution host.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.2:** When an explicit maintenance operation removes cached files, Kandev shall remove only the deterministic execution tree for the trusted exact package specification. Automatic startup and capability-probe retries shall not delete an execution tree.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.3:** Kandev shall preserve the configured npm registry, the global npm cache, and unrelated execution trees.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.4:** Cache repair shall reject broad roots, path-like package values, symbolic links, and paths outside the npm execution cache.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.5:** Cancellation and backend shutdown shall stop repair before a replacement process starts.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-002.6:** On Windows, cache repair and the execution-tree inventory shall open an ordinary npm cache directory below a drive letter or UNC share root, and shall still reject a symbolic link or junction at any component below the volume root.

### REQ-AGENTS-MANAGED-RUNTIME-RECOVERY-003: Project-independent resolution and policy errors

**Intent:** A task repository shall not control how Kandev resolves its managed agent runtime, and a remaining npm release-date restriction shall have an actionable failure.

#### Acceptance criteria

- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-003.1:** When Kandev prepares, probes, or launches a built-in managed npm runtime, the task repository's project `.npmrc`, including `min-release-age` and `before`, shall not affect runtime package resolution. The npm project root shall stay outside the task workspace and mounted agent session state. This shall hold for host utility probes and local PC, local Docker, and remote SSH launches.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-003.2:** Isolation shall preserve the agent's workspace working directory, exact selected package and version, configured registry, explicit npm environment overrides, ACP arguments, and existing npm execution-cache identity. Native and passthrough commands shall remain unchanged.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-003.3:** When npm reports a release-date-qualified `ETARGET` for the exact selected managed package from configuration that still applies, during startup, a capability probe, or a Settings update, Kandev shall report a distinct, actionable npm policy failure. It shall not invalidate the execution cache or attempt an online-preferred retry for that failure.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-003.4:** The release-date failure shall retain bounded, sanitized technical details and one recovery explanation on desktop and phone. The explanation shall identify `min-release-age` or `before` as settings to check without claiming that cache repair was attempted. A Settings update error shall identify the policy without exposing the raw npm date. Unrelated packages, malformed diagnostics, and generic ACP disconnects shall not receive this classification.

### REQ-AGENTS-MANAGED-RUNTIME-RECOVERY-004: Bounded startup recovery

**Intent:** Bursts of managed agent launches recover from temporary setup failures without leaving otherwise recoverable sessions FAILED.

#### Acceptance criteria

- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.1:** Before conversation creation or restoration, a supported managed npm launch shall retry once after a recognized transient npm setup failure. This includes temporary network, registry, installation-contention, and download-integrity failures. The selected package, version, environment, registry, workspace, and session shall remain unchanged.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.2:** A managed npm process that exits unexpectedly before the initialize handshake completes shall qualify for the same single retry. Only complete, genuinely empty stderr may use the unexplained-exit path; an unclassified npm code or incomplete diagnostic collection shall prevent automatic retry. A closed-pipe message alone shall not establish eligibility. Unknown process ownership or exit evidence shall prevent automatic retry.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.3:** Authentication, authorization, release-age policy, incompatible runtime, unavailable disk space, and invalid configuration failures shall not trigger automatic retry. Intentional stop, cancellation, shutdown, and deadline expiration shall take precedence. Failure after conversation creation, restoration, or prompt dispatch shall not use this setup retry.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.4:** All eligible setup failure categories shall share one retry budget per launch operation. Retry shall use a short randomized delay and the existing deadline. Confirmed cleanup of the failed process tree shall precede replacement. Cleanup failure shall prevent replacement. Concurrent healthy launches shall remain independent.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.5:** During recovery, the task and session shall retain their startup state and expose retry progress. Success shall continue the same session and send its accepted prompt once. Exhaustion shall produce one actionable failure with the sanitized final cause and attempt count, while preserving authentication recovery and normal later-phase failure handling. Desktop and phone shall provide the same recovery outcome.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.6:** Automatic recovery shall preserve shared npm execution trees and sibling processes. An exact-package ETARGET retry shall refresh online metadata without Kandev deleting the shared tree. Capability-probe ETARGET recovery shall follow the same non-destructive rule.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.7:** Delayed exit, error, and disconnect events from a failed attempt shall not fail or stop its replacement. Concurrent launch tests shall include a healthy sibling, a recovered sibling, and an exhausted sibling.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-004.8:** Diagnostics shall distinguish npm setup failure from an unexplained early process exit. They shall record attempt, outcome, and bounded exit evidence without exposing credentials or registry URLs. Final UI text shall not attribute an unexplained exit to npm or claim unperformed cache repair.

### REQ-AGENTS-MANAGED-RUNTIME-RECOVERY-005: Missing bundled dependency recovery

**Intent:** A missing required platform dependency in Kandev's managed Codex ACP
installation shall recover without terminal commands or a change of runtime
selection.

#### Acceptance criteria

- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.1:** When a managed Codex ACP launch or host capability probe fails before initialization completes, and Kandev confirms that its bundled Codex installation lacks the required dependency for the execution host's supported platform, Kandev shall attempt automatic preparation and retry once. An error string alone shall not establish eligibility.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.2:** The repair shall use the same exact selected ACP package version, execution host, configured registry, authorized launch settings, and original task/session identity. It shall not select a global Codex installation, change `CODEX_PATH`, switch models, update a saved runtime selection, or reset the conversation. A fresh installation can resolve transitive versions within that exact ACP package's declared dependency constraints; recovered runtime observations shall reflect the actual bundled CLI.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.3:** Automatic preparation shall not modify or remove the failed shared execution tree, unrelated caches, or files used by any healthy session. A concurrent healthy sibling shall continue working while another launch repairs and a third exhausts recovery.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.4:** Preparation shall include the required platform dependency, validate it before retry, and remain isolated from repository npm configuration. Any optional-dependency inclusion override shall apply only to the isolated managed-runtime operation, never to user npm configuration or project installs.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.5:** Task launch, task resume, agent-wide host discovery, profile capability discovery, and profile model-option resolution shall provide the same bounded recovery for eligible managed Codex ACP contexts. Profile repair shall preserve saved settings, draft values, and context-generation isolation; it shall not publish a profile result into the agent-wide catalogue. Supported task executors remain local PC, local Docker, and remote SSH.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.6:** Missing-dependency recovery shall consume the operation's existing single replacement budget rather than add another retry after ETARGET or transient recovery. Cleanup, preparation, validation, and replacement shall share a maximum 90-second recovery budget and the caller's earlier deadline. Stop, cancellation, shutdown, failure to reap the old process, or a changed runtime/profile context shall prevent replacement. Recovery shall never replay a prompt or a conversation-creation/restoration operation.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.7:** Successful recovery shall continue the original operation without a failure card or user intervention, deliver any accepted task prompt once, and publish the recovered capability result only to its matching context. The prepared runtime's files shall remain available for as long as its subprocess can use them, including supported backend detach/adoption, and shall become removable only after owned subprocess cleanup.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.8:** Exhaustion, unsupported repair, missing evidence, or preparation failure shall remain visible through existing localized startup/probe error surfaces on desktop and phone. Task failure shall retain one **Retry runtime** action and bounded sanitized details. Details shall distinguish missing dependencies, preparation failure, and replacement failure without claiming that an unperformed repair succeeded.
- **AC-AGENTS-MANAGED-RUNTIME-RECOVERY-005.9:** Kandev shall not use this repair for native or passthrough commands, externally supplied Codex binaries, arbitrary missing modules, unsupported executors, or a failure after initialization. Authentication, release-age policy, permission, disk-space, invalid-configuration, and intentional termination failures shall retain their existing precedence. Older agentctl peers without the repair capability shall fail visibly without destructive fallback.

## Incomplete execution-tree recovery

[Requirement 006](managed-npm-cache-recovery.md) owns verified missing npm
execution metadata and automatic recovery after upgrade or restart.
Its separate document keeps that delivery lifecycle independent from the
pending bundled-dependency extension above.

## Out of scope

- Automatic version rollback or selection of another package version.
- Registry replacement, dependency substitution, or global npm cache cleanup.
- Direct native binaries, passthrough commands, unclassified npm errors without verified cache or eligible early-exit evidence, and a second automatic retry.
- General-purpose dependency repair, installation of a package named only in stderr, and guarantees against npm or registry outages.
- Persistent repair reuse outside the verified-cache extension defined by [requirement 007](managed-npm-repair-reuse.md).
- Automatic cache repair and retry for Sprites, remote Docker, Kubernetes, and future executors without a validated executor-local launch and stop contract. Kandev still classifies a policy failure when bounded diagnostics are available for the exact trusted package.

## Implementation package

- [Managed npm startup resilience](../../../plans/managed-npm-startup-resilience/plan.md)
- [Missing Codex dependency recovery](../../../plans/managed-codex-dependency-recovery/plan.md)
- [Incomplete npm cache recovery](../../../plans/managed-npm-cache-recovery/plan.md)
- [Reusable managed npm repairs](../../../plans/managed-npm-repair-reuse/plan.md)
