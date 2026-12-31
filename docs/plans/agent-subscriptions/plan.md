---
created: 2026-12-24
status: draft
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-003
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-001
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-002
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-003
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-004
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-005
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscriptions-change-requests.md
  - ../../specs/plugins/system-design/agent-subscription-sources.md
legacy_specs: []
---

# Implementation Plan: Agent Subscriptions

## Overview

Agents can subscribe through MCP to a task session, a task, or a linked
GitHub pull request or GitLab merge request, or to a target kind contributed
by a plugin. Kandev wakes the subscribing session with a durable queued
message when the subscribed event happens. A task panel shows which session
watches what.

## Current PR scope

PR 6188 ships subscriptions to task sessions and tasks only. GitHub and GitLab
change-request events remain in Task 03 for a later PR. Plugin subscription
sources are not shipped; Tasks 06 to 08 remain pending. The Task 06 protocol
implementation is preserved locally on
`feature/agent-subscription-plugin-sources`.

On 2026-12-30 the user approved building change-request events and simplified
the stuck-CI rule: report that CI had no updates for ten minutes, stay quiet
until something changes, and let the agent investigate. This replaced
required-check lookups and separate label and approval rules. GitHub (Task 03)
comes first, then GitLab (Task 09). The user also authorized one additional
Kandev session as the implementation worker; the primary session reviews it.

Order:

1. Core service, storage, session and task evaluation, and delivery. Every
   other order builds on these.
2. MCP tools, so agents can create subscriptions.
3. Change-request events, extending the subscribe target and both provider
   pollers.
4. Read API, live event and the Subscriptions panel on desktop and phone.
5. One integrated journey: a mock agent subscribes, another session settles,
   the subscriber is woken, and the user sees and removes the subscription on
   desktop and phone.
6. Plugin source protocol: manifest contribution, proto, SDK and the fixture
   plugin. It touches no task files, so it can run beside task 01.
7. Plugin sources inside Kandev: availability, describe-on-subscribe, the
   report and list Host commands, reconciliation and plugin lifecycle.
8. Plugin rows in the panel and one plugin journey through the fixture on
   desktop and phone.

Plugins come after the built-in path because they reuse its admission,
delivery and panel unchanged; only the target kind is new.

The design reuses the lifecycle queue (`queueAndDrainLifecyclePrompt`),
existing bus events and provider update events. It adds no scheduler,
poller or transport. See
[ADR 2026-12-24](../../decisions/2026-12-24-session-owned-agent-subscriptions.md).

## Approved architecture corrections (2026-12-26)

[Mode and delivery corrections](../agent-subscription-reliability/plan.md)
owns observe/wait migration, full cycle admission, automatic retry and explicit
coalescing semantics. The prior all-subscriptions-block and no-retry-loop
statements above describe the initial implementation. Existing Tasks 01, 02,
04 and 05 require fresh affected evidence after this package is implemented;
old Results remain historical. Change-request and plugin deferrals are unchanged.
Future Tasks 07 and 08 must inherit the revised mode and delivery contract.

## Scope

### In scope

- `agent_subscriptions` table and store on SQLite and PostgreSQL.
- Subscription service, session and task evaluator, held settled, delivery
  with fallback, cleanup on archive, delete and transfer, and startup
  reconciliation.
- `subscribe_kandev`, `unsubscribe_kandev` and `list_subscriptions_kandev`.
- Change-request events on GitHub and GitLab, and candidate hooks in both
  pollers.
- `GET /api/v1/tasks/:id/subscriptions`,
  `DELETE /api/v1/agent-subscriptions/:id` and the
  `agent_subscription.changed` event.
- The desktop dockview panel, phone area, bell indicators and localized copy.
- Public docs for the MCP tools and the panel.
- Plugin `subscription_sources`, `DescribeSubscriptionTarget`,
  `ReportSubscriptionOccurrenceExact`, `ListSubscriptionTargetsExact`, the
  `agent_subscription_sources` capability, the `sources` option of
  `list_subscriptions_kandev`,
  plugin rows in the panel, the fixture source and plugin author docs.

### Out of scope

- The exclusions listed in the requirement: user-created subscriptions,
  cross-workspace targets, timers, spawn/create shortcuts, changes to the five
  per-PR switches, and task-list "waiting on a watch" states.
- The plugin exclusions: plugin events on built-in targets, plugin-created
  subscriptions, web-app-only plugin sources, and changes to any official
  plugin repository. Official plugins adopt the contribution in their own
  repositories after release.
- Publication is deferred to the assigned PR step.

## Technical approach

### Backend core (task 01)

- `apps/backend/internal/task/models/agent_subscription.go`: model and enums.
- `apps/backend/internal/task/repository/sqlite/agent_subscriptions.go`:
  - `AdmitAgentSubscription`: one transaction under the workspace advisory
    lock on PostgreSQL. Unique key `(subscriber_session_id, target_key)`
    for active rows.
  - `EndAgentSubscription`, `RecordOccurrence` and `MarkOccurrenceQueued`:
    conditional on `status` and `revision`.
  - `ListActiveByTargetKey`, `ListForTaskPanel`, `DeleteBySubscriberTask`.
  - Table in `base_schema.go`, indexes in `base_migrations.go`.
- `apps/backend/internal/orchestrator/agent_subscriptions*.go`:
  - Service, the current-state settled predicate re-checked on every
    blocker-clear signal, cycle keys, delivery and reconcile.
  - Wired in the orchestrator's event subscription setup next to the GitHub
    and GitLab handlers.
  - Occurrence extractors for clarification and permission requests are
    shared with `backendapp` notification wiring, not duplicated.
- `queueAndDrainLifecyclePrompt` splits into `queueLifecyclePrompt` and
  `drainLifecyclePrompt`; existing callers keep calling both in order.
- Delivery records the occurrence, queues with coalesce key
  `agent-subscription:<id>:<event>`, marks it queued, and only then drains.
  It falls back to `resolveTaskPRAgentSession` and leaves the occurrence
  pending when no session is eligible.
- `guardAgentSubscriptionDispatch` runs in both
  `executeQueuedMessageWithReservation` and
  `executeQueuedPassthroughMessageWithReservation`. It discards wakes of
  ended, superseded or transferred rows through
  `DiscardLifecycleReservation`. Terminal notices pass.
- Settled re-checks listen to session state, queue status, clarification,
  pending action and `task_session.activity_changed` events. A failed latest
  turn and an undelivered terminal notice both block settled.
- Rows end inside `Repository.TransferTask`. Expvar metrics live in
  `orchestrator/agent_subscriptions_metrics.go`.

### MCP tools (task 02)

The new `kandev-subscriptions` package: `mcp/profile/builtin_packages.go`,
`mcp/profile/builtin_descriptors.go`, `mcp/profile/builtin_catalog.go`,
`mcp/server/builtin_registration.go`, `mcp/server/tool_argument_validation.go`,
`pkg/websocket/actions.go`, `mcp/handlers/agent_subscriptions.go`, the
`subscriptions_section` in `sysprompt/builtin_packages.go` and
`config/prompts/kandev-context.md`, and the package label in every web
locale. The subscriber comes from `scope.Principal`. Definitions, responses,
error codes and budgets follow the
[MCP contract](../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md).

### Change requests (tasks 03 and 09)

- The change-request evaluator consumes `github.task_pr.updated` and
  `gitlab.task_mr.updated`. GitHub rules read the new `CheckSummary.Settlement`,
  which separates running checks from unfinished ones that nobody is running.
- Link deletion ends rows through per-task reconciliation on the PR and MR
  delete events, which carry only the task and association IDs.
- GitLab `Poller.runMRLifecycleSync` merges a `SubscribedMRProvider` into
  its candidates. Switchless MRs with `new_feedback` fetch
  `GetMRAutomationSnapshot` and persist discussions with
  `UpdateTaskMRUnresolvedDiscussions`.
- GitHub `syncInboxUnwatchedTargets` takes a `SubscribedPRProvider` and
  feeds subscribed URL-only PRs to `refreshInboxAssociations` ahead of the
  bounded cursor.

| Provider            | Identity                 | Checks signal                        | Feedback fingerprint                                | Unobserved fallback                                         |
| ------------------- | ------------------------ | ------------------------------------ | --------------------------------------------------- | ----------------------------------------------------------- |
| GitHub, watched PR  | host, owner/repo, number | `CheckSummary.Settlement` for `HeadSHA` | reviews, comments, unresolved threads, review state | none needed                                                 |
| GitHub, URL-only PR | same                     | same, via full-status refresh        | same                                                | subscription stays active without wakes until refreshed     |
| GitLab MR           | host, project path, IID  | `PipelineState` for `HeadSHA`        | approvals, approval state, unresolved discussions   | subscription stays active without wakes until the next poll |

### Panel (task 04)

- `apps/backend/internal/task/handlers/agent_subscriptions_handlers.go` for
  the read and remove routes.
- `apps/web/lib/api/domains/agent-subscriptions-api.ts` and
  `apps/web/hooks/domains/task/use-task-subscriptions.ts`.
- `apps/web/components/task/subscriptions/` holds the panel, rows, tabs and
  mobile area.
- Registered in `dockview-panel-content.tsx`, `dockview-add-panel-items.tsx`,
  `mobile/plugin-panel-picker.tsx`, `mobile/session-mobile-layout.tsx` and
  `mobile/mobile-plugin-panel-lifecycle.ts`. Bell indicators go in
  `session-tab.tsx` and `mobile/mobile-sessions-section.tsx`, derived from
  the task subscription read held in a store slice.

### Plugin sources (tasks 06 to 08)

- Task 06: `manifest/subscription_sources.go` (validation reuses
  `validAutomationSchema` and `actionKeyPattern`), the new messages and RPCs in
  `plugin.proto` regenerated with `make -C pluginsdk proto`,
  `pluginsdk/subscription_sources.go` (`SubscriptionSource`,
  `HostSubscriptionSources`), `host_call_classification.go`, and a `deploy`
  source in `cmd/plugin-fixture`.
- Task 07: `plugins/subscription_sources.go` (availability, describe under
  `beginPluginDispatch`, lifecycle hooks in `setStatus`, `Uninstall` and the
  upgrade review), `plugins/host_exact_subscription_sources.go` (modelled on
  `sendTaskMessageExact`), and `orchestrator/agent_subscriptions_eval_plugin.go`
  for admission, reports, reconciliation and source removal. The MCP handler
  gains the `plugin:<plugin_id>/<source_key>` target with `ref` and the
  `sources` option of `list_subscriptions_kandev`.
- Task 08: the `plugin` block in the task read API through
  `PluginSubscriptionSourceReader`, the plugin row variant, locale keys, and
  the fixture journey.

| Plugin shape                                                         | Sources             | Behavior                                | Evidence                                    |
| -------------------------------------------------------------------- | ------------------- | --------------------------------------- | ------------------------------------------- |
| Binary runtime, implements `SubscriptionSource`, capability approved | available           | Subscribe, report, reconcile            | Tasks 07 and 08                             |
| Binary runtime, no `DescribeSubscriptionTarget`                      | unavailable         | Loads normally; not listed              | Task 06 SDK test, task 07 availability test |
| Capability not approved in the workspace                             | unavailable there   | Reports denied; rows marked unavailable | Task 07 authorization test                  |
| Web-app-only or legacy remote runtime                                | rejected at install | Manifest error                          | Task 06 manifest test                       |

This is the simplest sufficient approach. Every wake goes through an existing
durable path, and every event comes from a signal Kandev already publishes.
Only the GitLab candidate list and the GitHub URL-only refresh need a new
input.

## ASCII UI preview

Structural requirements: the entry point, the three tabs, grouping by
subscriber session, the remove action with confirmation, PR automation rows
that link to the existing popover, the phone full-height area and the bell
indicators. Spacing, icons and exact copy are illustrative. Copy is
localized.

UI-01: Add-panel menu entry (desktop, task view "+" menu). AC 005.1.

```text
+---------------------------+
| Terminal                  |
| Browser                   |
| Background Work           |
| Subscriptions        (new)|
| Environment               |
+---------------------------+
```

UI-02: Subscriptions panel, Watching tab (desktop dockview panel, populated).
AC 005.2, 005.5, 005.6.

```text
+--------------------------------------------------------------+
| Subscriptions                                                |
| [Watching (3)]  Watched by (1)  History                      |
+--------------------------------------------------------------+
| Coordinator (Claude)                          2 active       |
|   Session "API worker"        settled, failed                |
|     last wake 4m ago                                  [x]    |
|   PR #812 kdlbs/kandev        checks finished, new feedback  |
|     no wake yet, last checked 1m ago                  [x]    |
|--------------------------------------------------------------|
| API worker (Codex)                            1 active       |
|   Task "Billing docs"         settled                        |
|     (!) wake pending: no session can receive it       [x]    |
|--------------------------------------------------------------|
| PR automation on this task                                   |
|   PR #812  Prompt on merged, Auto-fix          [Open PR menu]|
+--------------------------------------------------------------+
```

- Header and tabs stay fixed. The list scrolls.
- `[x]` opens a confirmation dialog: "Remove this subscription? The agent
  will not be woken by it again." with Cancel and Remove.
- Empty state: "No agent in this task is watching anything. Agents create
  subscriptions with the subscribe tool."
- Error state: "Couldn't load subscriptions." with a Retry button.

UI-03: Watched by and History tabs (desktop). AC 005.3, 005.4.

```text
| Watching (3)  [Watched by (1)]  History                      |
|   Task "Release prep" > Session "Planner"                    |
|     watches Session "API worker": settled            [x]     |

| Watching (3)  Watched by (1)  [History]                      |
|   PR #790   ended: merged               yesterday 16:02      |
|   Session "Spike"  ended: unsubscribed  yesterday 11:40      |
```

UI-06: Plugin rows in the Watching tab (desktop and phone). Plugin AC
005.1 and 005.2.

```text
desktop:
|   [plugin] Acme Deploy · Deployment "prod/api"  failed     |
|     last wake 2m ago, last report 2m ago              [x]    |
|   [plugin] Acme Deploy · Deployment "staging/web" succeeded|
|     (!) Acme Deploy is unavailable                    [x]    |

history:
|   [plugin] Deployment "qa/api"  ended: plugin removed  09:14 |

phone card:
| +-------------------------+ |
| | [plugin] Acme Deploy    | |
| | Deployment "prod/api"   | |
| | failed                  | |
| | (!) unavailable         | |
| |              [ Remove ] | |
| +-------------------------+ |
```

- Plugin, source and target labels are plain text. The unavailable badge
  uses the same warning style as the pending-wake badge.

UI-04: Session tab bell (desktop) and phone session row. AC 005.7.

```text
desktop tabs:  [ Coordinator (bell) 2 ] [ API worker (bell) 1 ] [ + ]
phone row:     Coordinator   Waiting for input    (bell) 2
```

UI-05: Phone (375px), opened from the task views sheet. AC 005.8.

```text
+-----------------------------+
| <  Subscriptions            |
| [Watching] Watched by  Hist.|
+-----------------------------+
| Coordinator (Claude)        |
| +-------------------------+ |
| | Session "API worker"    | |
| | settled, failed         | |
| | last wake 4m ago        | |
| |              [ Remove ] | |
| +-------------------------+ |
| +-------------------------+ |
| | PR #812                 | |
| | checks, feedback        | |
| |              [ Remove ] | |
| +-------------------------+ |
+-----------------------------+
```

- Phone uses stacked cards rather than desktop rows. Remove is a 44 pixel
  text button. Tabs are a segmented control. There is no horizontal scroll.
- The views sheet lists "Subscriptions" under other views, next to
  Background Work.

## Tests

| AC                    | Evidence                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 001.1 to 001.6, 001.8 | `apps/backend/internal/mcp/handlers/agent_subscriptions_test.go`: `TestSubscribeKandev*`, `TestUnsubscribeKandev*`, `TestListSubscriptionsKandev`, `TestSubscriptionToolErrorCodes`                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| 001.7, 001.9          | `apps/backend/internal/mcp/server/builtin_catalog_test.go`: `TestSubscriptionsPackage*`, `TestSubscriptionToolDefinitionBudget`; `apps/backend/internal/mcp/profile/builtin_packages_test.go`; `apps/backend/internal/sysprompt/builtin_packages_test.go`                                                                                                                                                                                                                                                                                                                                                                     |
| 001.4 atomicity       | `apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go`: `TestAgentSubscriptionAdmission*`, PostgreSQL-gated `TestAgentSubscriptionAdmissionPostgres`                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 002.1 to 002.6        | `apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go`: `TestAgentSubscriptionSettledCycles`, `TestAgentSubscriptionSettledBlockers`, `TestAgentSubscriptionSettledSuperseded`, `TestAgentSubscriptionNeedsInputAndFailed`, `TestAgentSubscriptionEnded`, `TestAgentSubscriptionTaskTarget`                                                                                                                                                                                                                                                                                                            |
| 003.1 to 003.10       | `apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go`: `TestAgentSubscriptionGitHubChecksFinished`, `TestAgentSubscriptionGitLabChecksFinished`, `TestAgentSubscriptionNewFeedback`, `TestAgentSubscriptionChangeRequestTerminal`, `TestAgentSubscriptionChangeRequestUnlink`, `TestAgentSubscriptionGitLabSwitchlessFeedback`, `TestAgentSubscriptionReconcileChangeRequests`, `TestAgentSubscriptionCIStalled`, `TestAgentSubscriptionCICycle`; `apps/backend/internal/github/check_settlement_test.go`: `TestCheckSettlement*`; `apps/backend/internal/gitlab/poller_lifecycle_test.go`: `TestRunMRLifecycleSyncIncludesSubscribedMRs`; `apps/backend/internal/github/service_pr_unwatched_test.go`: `TestUnwatchedSubscribedPRUsesFullStatus` |
| 004.1 to 004.7        | `apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go`: `TestAgentSubscriptionDelivery*`, `TestAgentSubscriptionFencing*`, `TestAgentSubscriptionNoRecipient`, `TestAgentSubscriptionTaskTransfer` (structured and passthrough consumers), existing `TestQueuedLifecycleDelivery*`; `agent_subscriptions_reconcile_test.go`: `TestAgentSubscriptionReconcile` (crash points, offline target loss, second run); `task/repository/sqlite`: `TestTransferTaskEndsAgentSubscriptions`                                                                                                                          |
| Store                 | `apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go` and the PostgreSQL-gated `TestAgentSubscriptionStorePostgres`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 005.x API             | `apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go`; `apps/backend/internal/gateway/websocket`: `TestAgentSubscriptionChangedForwarding`; `apps/web/lib/api/domains/agent-subscriptions-api.test.ts`; `apps/web/hooks/domains/task/use-task-subscriptions.test.ts`                                                                                                                                                                                                                                                                                                                                     |
| 005.7 counts          | `apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts` bell-count selector cases                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Plugin 001.x          | `apps/backend/internal/plugins/manifest/subscription_sources_test.go`: `TestSubscriptionSources*`; `pluginsdk/subscription_sources_test.go`: `TestSubscriptionSource*`                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Plugin 002.x          | `apps/backend/internal/mcp/handlers/agent_subscriptions_test.go`: `TestSubscribeKandevPluginSource*`, `TestListSubscriptionsKandevSources`; `apps/backend/internal/orchestrator/agent_subscriptions_eval_plugin_test.go`: `TestPluginSubscriptionAdmission*`                                                                                                                                                                                                                                                                                                                                                                  |
| Plugin 003.x          | `apps/backend/internal/plugins/host_exact_subscription_sources_test.go`: `TestReportSubscriptionOccurrenceExact*`, `TestListSubscriptionTargetsExact*`; `agent_subscriptions_eval_plugin_test.go`: `TestPluginSubscriptionReport*`                                                                                                                                                                                                                                                                                                                                                                                            |
| Plugin 004.x          | `apps/backend/internal/plugins/subscription_sources_test.go`: `TestSubscriptionSourceLifecycle*`; `agent_subscriptions_eval_plugin_test.go`: `TestPluginSubscriptionReconcile*`, `TestPluginSubscriptionSourceRemoved*`                                                                                                                                                                                                                                                                                                                                                                                                       |
| Plugin 005.x          | `agent_subscriptions_handlers_test.go`: `TestAgentSubscriptionsHandlersPluginRows`; `agent-subscriptions-slice.test.ts` plugin row cases                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |

## E2E tests

| Flow                                                                 | AC                                                                   | File and project                                                                                                                                             |
| -------------------------------------------------------------------- | -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Panel empty, error and retry states                                  | 005.1, 005.6, 005.9                                                  | `apps/web/e2e/tests/chat/subscriptions-panel.spec.ts` (chromium), `apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts` (mobile-chrome)               |
| Subscribe, settle, wake, panel, remove                               | 001.1, 002.1, 004.1, 004.2, 005.2, 005.3, 005.4, 005.5, 005.7, 005.8 | `apps/web/e2e/tests/chat/agent-subscriptions.spec.ts` (chromium), `apps/web/e2e/tests/chat/mobile-agent-subscriptions.spec.ts` (mobile-chrome)               |
| Fixture plugin source: subscribe, report, wake, unavailable, removal | Plugin 002.2, 003.1, 004.2, 004.3, 005.1, 005.2                      | `apps/web/e2e/tests/chat/plugin-agent-subscriptions.spec.ts` (chromium), `apps/web/e2e/tests/chat/mobile-plugin-agent-subscriptions.spec.ts` (mobile-chrome) |

## Work orders

- [ ] [Task 01: Subscription core and session events](task-01-subscription-core.md)
- [ ] [Task 02: Subscription MCP tools](task-02-mcp-tools.md)
- [ ] [Task 03: GitHub pull request events](task-03-change-request-events.md)
- [ ] [Task 04: Subscriptions panel](task-04-subscriptions-panel.md)
- [ ] [Task 05: Integrated subscription journey](task-05-integrated-journey.md)
- [ ] [Task 06: Plugin subscription source protocol](task-06-plugin-source-protocol.md)
- [ ] [Task 07: Plugin sources in Kandev](task-07-plugin-sources-host.md)
- [ ] [Task 08: Plugin subscription rows and journey](task-08-plugin-subscription-panel.md)
- [ ] [Task 09: GitLab merge request events](task-09-gitlab-merge-request-events.md)
- [ ] [Task 10: Wake recipient loop and message text](task-10-wake-recipient-and-text.md)
- [ ] [Task 11: Readable wake messages](task-11-readable-wake-messages.md)
- [ ] [Task 12: Code review fixes](task-12-review-fixes.md)

## Verification results

Focused local verification for Task 02 and Task 04 passed. MCP package, handler,
API, state, hook, backend WebSocket, typecheck, lint, localization and public
documentation checks passed. Desktop and phone automation MCP E2E passed
(8 and 5 tests); the latest subscriptions-panel E2E passed 2 desktop and 2
phone tests. The populated-panel cases stub both subscription GET and DELETE,
so they prove the UI confirmation and History presentation, not storage,
authorization or live-update behavior. Task 05's integrated mock-agent journey
now passes on desktop and phone with real subscription GET and DELETE routes;
it remains open because Task 03 is still a finish dependency. The phone
tab-divider geometry regression passed. Fresh error, empty, populated and
History captures were reviewed on desktop and phone.

The initial managed E2E cleanup failure is retained in both affected work
orders. The original temporary log was not preserved, so the exact OS cause is
unconfirmed. Reruns with `TMPDIR` set to the canonical real path passed without
changing cleanup safeguards.

The three late review blockers were reproduced against the earlier candidate
and now have regression coverage: failure-key replay suppression, target
evaluation after admission, and reserved terminal-notice settlement blocking.
Their focused tests pass under the race detector. The follow-up P2 regression
also passes: a FAILED session without a turn keeps its `CompletedAt` occurrence
key stable across unrelated session updates, so reconciliation does not repeat
old wakes. Changed-Go lint reports `0 issues`. The Implement handoff remains
blocked: Task 01's required `admission-postgres` scenario has no local DSN and
no CI result for this working revision. Keep Task 01 paused and Tasks 02 and 04
`in_progress`, with manifest checkboxes open, until the PostgreSQL CI evidence
is available.

## Risks

- **Settled timing.** A missed blocker-clear signal or a wrong cycle key
  either wakes a coordinator too early or never. Task 01 owns early,
  high-risk checkpoints for settled cycles, admission races and dispatch
  fencing before tasks 02 to 05 rely on them.
- **Shared dispatch path.** The dispatch guard sits on both queue consumers,
  structured and passthrough, and the queue helper is split. Neither may
  change other lifecycle origins; task 01 re-runs the existing lifecycle
  delivery tests.
- **GitHub evidence.** `CheckSummary` has no queued or running counters today.
  Task 03 adds settlement evidence and waits on rollup-only failures. A wrong
  rule fires early or never. A label-gated required check is the known never
  case, covered by the `cr-stalled` scenario.
- **Duplicate wakes.** Delivery is at least once. A crash between queueing
  and marking can repeat one wake, which carries the same occurrence ID.
- **Mutual holds.** Admission rejects own-task and direct reciprocal
  `settled` subscriptions at session and task level. Longer cycles through a
  third session still hold, and the panel makes them visible.
- **GitHub URL-only PRs.** These are refreshed only by the lifecycle sweep
  today. Task 03 feeds them to `refreshInboxAssociations` ahead of the
  20-row cursor, which must stay within its budget.
- **GitLab load.** `UnresolvedDiscussions` costs an extra request per MR.
  Subscriptions bound that to at most 20 MRs per session.
- **Cross-workspace transfer.** Rows end inside `Repository.TransferTask`
  (see [cross-workspace task transfer](../../specs/tasks/system-design/cross-workspace-task-transfer.md)),
  in the same transaction as the move.
- **PostgreSQL.** The partial unique index, advisory lock and admission race
  tests need `KANDEV_TEST_POSTGRES_DSN`.
- **Plugin protocol is public.** RPC and message names ship in the SDK and
  cannot be renamed after release. Manifests using `subscription_sources`
  need a `min_kandev_version`, chosen at release time.
- **Plugin trust.** A plugin can still report false events for its own
  targets. Authority is per workspace approval; wake text marks the summary
  as plugin-reported.
- **Unavailable plugins hold watchers.** A subscription to a plugin that stays
  disabled keeps its subscriber from settling until a user removes it. The
  panel badge makes that visible.

## Watch entry point follow-up (2026-12-30)

[Composer watch chip](../subscription-watch-chip/plan.md) now owns the pending
005.7 presentation change and 005.11–005.13. Earlier bell/tab scenarios and
receipts describe the prior UI; they do not prove the composer chip. Preserve
those historical results. New focused desktop/phone and live-journey evidence
belongs to the follow-up package; existing backend obligations are unchanged.
