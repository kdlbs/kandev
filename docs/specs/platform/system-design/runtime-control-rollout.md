---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-ROLLOUT-001
  - REQ-PLATFORM-ROLLOUT-002
  - REQ-PLATFORM-ROLLOUT-003
  - REQ-PLATFORM-ROLLOUT-004
  - REQ-PLATFORM-ROLLOUT-005
  - REQ-PLATFORM-ROLLOUT-006
---

# Runtime control rollout design

## Boundary and requirement mapping

Platform owns configuration and its presentation. Domain services continue to enforce access.

| Requirement | Section |
| --- | --- |
| REQ-PLATFORM-ROLLOUT-001 | [Inbox](#inbox) |
| REQ-PLATFORM-ROLLOUT-002 | [Integrated Control](#integrated-control) |
| REQ-PLATFORM-ROLLOUT-003 | [Installation controls](#installation-controls) |
| REQ-PLATFORM-ROLLOUT-004 | [Usage history](#usage-history) |
| REQ-PLATFORM-ROLLOUT-005 | [Routing classification](#routing-classification) |
| REQ-PLATFORM-ROLLOUT-006 | [Claude input](#claude-input) |

## Startup and rollback

Follow [runtime precedence](../../../decisions/0018-runtime-settings-overrides.md) and [restart supervision](../../../decisions/0019-restart-supervisor.md).
Resolve explicit environment over persisted installation override over profile once at startup. Compare requested and running values via the runtime flags API and confirm the restarted snapshot through the features API. Preserve live control identities. Retired overrides remain inert in SQLite. A failed save keeps the draft for retry. A failed restart leaves the old process authoritative until replacement. Operators can force false and restart independently. Reverting a profile change restores only its fallback.

## Inbox

Set the production value of KANDEV_FEATURES_NEEDS_YOU_INBOX to false in profiles.yaml and keep dev and e2e true. Keep features.needsYouInbox paired across startup route registration and web navigation. Do not couple it to Office. Use existing question identity for answer and reload verification. Cover Failed, history, PR attention and unanswered HTTP routes. Verify include_unanswered in MCP respects workspace scope. backendapp/orchestrator.go wires duplicate detection only when enabled. Persist merged_into without deleting source messages. While off preserve existing metadata and turn history, stop new duplicate merges and ignore include_unanswered. Test absent GitHub, connected PRs and read failures.

## Integrated Control

Consume the normalized running features.coordinator bit from the existing four-key cumulative prefix. Do not derive availability from pending Settings values, a higher phase bit, an individual workspace coordinator count or an old child override. Retain every parent default, lock and restart rule. Remove the child via the retirement contract below.

In spa-routes.tsx reuse coordinatorEnabled for integrated path admission after testing isWorkspaceOverviewPath independently. In both picker branches and IntegratedControlProvider use the same running bit. Keep authentication, authorized native reads, stale-response invalidation and route ownership. With Coordinator disabled, direct /control, all five views and conversation targets fall back to ordinary navigation. Exclude the standalone overview from integrated data subscriptions. Preserve its own authorized counts and minimum state. Do not gate shared browser APIs or chat waits on the new navigation condition. Recheck access after restart and discard old selections when the identity changes.

The [Coordinator contract](../../coordinator/requirements/coordinators.md) owns levels. The [UI design](../../ui/system-design/integrated-control-navigation.md) owns original session identity, workspace permissions and keyboard and touch behavior. No new role, launch, data migration or backend route is introduced.

## Installation controls

Keep features.auth, features.sshConnectionManager and features.canvases in the existing typed runtime registry as StabilityStable with high risk and restart required. Retain KANDEV_FEATURES_AUTH, KANDEV_FEATURES_CANVASES and KANDEV_FEATURES_SSH_CONNECTION_MANAGER. These identities remain live because all three capabilities need an enforceable off state. No schema migration, second writer, new setting identity or retired entry.

Use the existing runtime definition kind and stability to separate stable feature rows from experimental rows in Settings > System. Reuse the feature editor for Installation controls with independent draft scope. Keep the full server snapshot for dependency checks. Scope dirty state, reset and PATCH payloads to the visible group. Evaluate organizationDependencyMissing against the current group draft and the saved effective value of the other group. Never submit hidden drafts. Link to the prerequisite page when blocked. Remove orderChangedFlags and its sorting call because each submission contains only one side of the dependency. Save Auth before enabling Organizations and save Organizations off before disabling Auth. Refresh dependencies on navigation and after rejected writes. Keep Debug and Coordinator level in their existing locations. Show running and requested values separately in the row details, and show Restart needed in the closed row when they differ. Preserve global restart guidance. Add the new Auth confirmation specified below. Preserve focus restoration and accessible lock descriptions. Allow wrapped rows and stacked actions on narrow screens. Server-side administrator checks cover direct writes. Validate canvas startup/tool registration and SSH launch, recovery and local conversion independently of navigation.

Use /settings/system/installation-controls. Leave a localized link from /settings/system/feature-toggles for existing bookmarks. Add a link from blocked Organizations to Authentication and an inverse Auth notice linking to Organizations. Validate with the full snapshot even when one card is hidden. Keep the existing operator configuration category from [feature toggles](../requirements/feature-toggles.md). StabilityStable commits to supporting the three controls. Authentication is a supported opt-in capability. Preserve separate maturity labels for canvas application runtime, Organizations and SSO.

### Authentication safeguards

Add a localized accessible dialog on Save before any PATCH when requested Auth differs from the last saved effective value, including Reset to profile. Toggle and Reset only stage drafts. Block invalid dependencies first. On Cancel or Escape revert only the Auth draft and reset marker, retain other unsaved edits, write nothing and return focus to Save. Confirm submits the reviewed snapshot once. Invalidate confirmation if the source changes. Keep failed edits retryable.

Enable copy should say “After restart, sign-in is required. On first setup, the first visitor becomes administrator and receives existing workspaces and secrets. Keep setup private. Host files and agent credentials may still be shared.” Disable copy should say “After restart, anyone who can reach this installation can access it without signing in. Account ownership is retained.” Use distinct Enable and Disable actions.


Keep the existing off fallback in every profile. Preserve runtimeflags.Service.setAuthBoundaryOverrideTx, the transactional SSO guard, organization validation and startup checks. Recheck direct writes, resets and stale drafts server-side. Preserve first setup access on an unconfigured instance and administrator checks when signed in. Do not change Team SSO rollout, login authority or recovery policy.

Follow the [authentication guide](../../../public/authentication.md). Before enabling, explain that the first visitor can claim administrator access to existing workspaces and secrets. Keep setup private until complete. State that filesystem and agent credentials can remain shared. Before disabling, confirm the loss of sign-in protection. Cancel without persistence. After a successful save, show restart guidance and distinguish first setup from returning login. Preserve account ownership across off/on cycles.

## Usage history

The [Costs design](../../costs/system-design/workflow-usage-consistency.md) owns features.usageHistory via KANDEV_FEATURES_USAGE_HISTORY and the compatible plugin rollout. Follow the [retention decision](../../../decisions/2026-10-28-retained-usage-history.md). By explicit user decision on 2026-12-31, the runtime default is on in production, development, and E2E ahead of the installed-release gate. The Costs installed upgrade gate and compatible plugin default remain open; no installed receipt is claimed. Explicit configured, saved, or environment false stays effective after upgrade. Keep the restart-required kill switch.

The task repository writes accepted task_usage_events and rollups independently of retained admission. SetUsageHistoryEnabled gates RetainNativeUsageTx and the projection worker. Backend composition selects SetLiveUsageSource when disabled and SetUsageSource when enabled. Live estimates carry no saved-charge guarantee. Match native and external coverage per metric using existing selection rules. Check fresh and corrected totals after publication, never sum two displays.

Re-enable by restarting and waiting for eligible surviving history to publish. Missing evidence stays missing. Plugin import requires a separate collection choice and explicit invocation. On rollback, stop new retained work while keeping prior rows and scope erasure active. Compare published totals, import status and scoped row counts on disposable data without logging transcripts.

## Routing classification

The old gate also reaches fixed paths. In orchestrator/event_handlers_transient.go, dynamic attempts return before the service classifier. provider_interruption_continuation.go uses that classifier even for capacity checks requiring !DynamicRouteAttempt. routingerr.Classify consults the prefilter before phase defaults. A global boolean substitution would alter fixed retry decisions.

Use the resolved dynamic routing setting as the only parent. In backendapp/orchestrator.go and orchestrator/service.go remove the child config and resolver setter. Derive candidate eligibility from the enabled resolver and dynamic candidate ownership. Require a verified dynamic attempt for event enrichment in provider_keyword_context.go and dynamic_launch.go. Keep launch-time classification for owned dynamic launches before a stream exists. Fail closed to baseline classification when owner or evidence is unknown. Audit agent/runtime/{keyword_context,dynamic_resolver,dynamic/keyword_context}.go and utility callers. Fixed and non-route paths must skip keyword metadata lookups, history, account binding and escalation. Preserve explicit policy, known status priority, ambiguity, invocation evidence and existing fixed circuit checks. Verify with paired classifications and resulting actions, without logging raw diagnostics.

## Claude input

Remove experimental eligibility and concurrent delivery from turn_activity.go, steer.go, composer handlers and adapter dispatch. Trace all callers before deleting interfaces. Preserve shared foreground bookkeeping, durable submissions, cancellation, generation fencing, queued attachments, promptQueueing negotiation needed elsewhere, parked projection, job inspection and active subagent accounting. A queueing advertisement grants no concurrent admission. Never drain on a background notification alone. Keep task DTO supports_steering omitted when false and WebSocket activity false where already emitted. Preserve other provider capabilities and the independent draft explicit same-turn design.

## Retirement and rollback

For orders 02, 05 and 06 remove the exact live profile entries, FeaturesConfig fields, catalog exceptions, runtime registrations and client defaults atomically per order. Append each pair in the manifest to retiredRuntimeFlagIdentities. Preserve unknown rows, reject old PATCH keys and check collision/completeness. Operator rollback uses the previous binary and prior overrides, which can reactivate old opt-ins. Clear obsolete deployment variables and review saved overrides before downgrading. Keep unrelated feature keys stable.
