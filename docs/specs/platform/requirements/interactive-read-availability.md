---
status: active
system: platform
created: 2026-09-12
updated: 2026-11-25
owners:
  - kandev
---

# Interactive Read Availability Requirements

## Overview

Platform owns shared read capacity and operational availability across callers.
Statistics consumes task history but must not exhaust normal navigation reads.
Task and workspace systems retain authority over their records and permissions.

## Requirements

### REQ-PLATFORM-INTERACTIVE-READS-001: Efficient statistics

**Intent:** Users can load statistics from substantial histories without unnecessary delay or changed totals.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-001.1:** Equivalent input records shall produce equivalent statistics, date buckets, ordering, and pagination before and after optimization on SQLite and PostgreSQL.
- **AC-PLATFORM-INTERACTIVE-READS-001.2:** Statistics shall preserve workspace authorization, range boundaries, and existing exclusions for ephemeral and automation tasks.
- **AC-PLATFORM-INTERACTIVE-READS-001.3:** On the documented reference workload, all seven statistics sections shall complete within five seconds at the 95th percentile of ten warm runs. The workload and machine shall be recorded with results.

### REQ-PLATFORM-INTERACTIVE-READS-002: Shared read capacity

**Intent:** Statistics load does not prevent unrelated reads or falsely indicate unavailable persistence.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-002.1:** When statistics requests exceed their execution capacity, excess work shall wait outside database execution or receive a bounded retryable failure.
- **AC-PLATFORM-INTERACTIVE-READS-002.2:** With healthy storage and concurrent statistics load alone, ordinary workspace reads and persistence probes shall continue to succeed.
- **AC-PLATFORM-INTERACTIVE-READS-002.3:** Cancelled or expired statistics requests shall release their capacity and shall not start deferred database work.
- **AC-PLATFORM-INTERACTIVE-READS-002.4:** Actual required-store failures shall retain the existing readiness, diagnostics, stateful-request rejection, and recovery behavior.

### REQ-PLATFORM-INTERACTIVE-READS-003: Statistics recovery

**Intent:** A temporary failure does not leave statistics permanently stuck or erase successfully loaded sections.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-003.1:** When one section fails, successful sections shall remain usable. The failed section shall show a localized error with retry access.
- **AC-PLATFORM-INTERACTIVE-READS-003.2:** After a transient failure, bounded retry or foreground recovery shall reload failed sections without a page reload. Repeated failures shall not cause continuous requests.
- **AC-PLATFORM-INTERACTIVE-READS-003.3:** Changing workspace or range shall cancel prior requests and retries. Data from a different selection shall never appear in the new selection.
- **AC-PLATFORM-INTERACTIVE-READS-003.4:** Desktop and phone users shall be able to retry by keyboard or touch. Loading, failure, and retry status shall be accessible.
- **AC-PLATFORM-INTERACTIVE-READS-003.5:** Copy Stats shall remain unavailable while any required section lacks current-selection data.

### REQ-PLATFORM-INTERACTIVE-READS-004: Bounded clarification reads

**Intent:** Background inbox refreshes preserve capacity for navigation and persistence checks.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-004.1:** Concurrent clarification listing and count requests shall execute within a shared capacity limit. Excess requests shall wait outside database execution and respect cancellation.
- **AC-PLATFORM-INTERACTIVE-READS-004.2:** With healthy storage and clarification reads alone, task reads and persistence probes shall continue to succeed.
- **AC-PLATFORM-INTERACTIVE-READS-004.3:** Equivalent clarification records shall retain visibility, ordering, pagination, current-turn ownership, and hidden-count results on SQLite and PostgreSQL.
- **AC-PLATFORM-INTERACTIVE-READS-004.4:** Within one active browser workspace, all inbox refresh triggers shall share one request. Events during that request shall schedule at most one subsequent refresh.
- **AC-PLATFORM-INTERACTIVE-READS-004.5:** Temporary inbox failures shall impose a retry delay on every trigger. Repeated events shall not bypass that delay.
- **AC-PLATFORM-INTERACTIVE-READS-004.6:** Changing workspace or authentication shall cancel obsolete inbox requests and timers. Obsolete results shall not update the new selection.
- **AC-PLATFORM-INTERACTIVE-READS-004.7:** Unresolved clarification listing and hidden-count query plans and benchmark costs shall be measured before and after optimization on SQLite and PostgreSQL with substantial unrelated completed history; optimization shall reduce scan cost over unrelated history without schema migrations, shall not regress long-lived active sessions, and shall preserve `AC-PLATFORM-INTERACTIVE-READS-004.3` parity and shared non-terminal session authority with `claimActiveClarificationBundle`.
- **AC-PLATFORM-INTERACTIVE-READS-004.8:** Within the browser Needs-you Inbox controller, metadata-only `session.state_changed` notifications carrying no non-empty `new_state` (such as `context_window` or compaction-metadata updates) shall not trigger `GET /api/v1/clarification-inbox`, while real state transitions and `session.pending_action_changed` shall retain coalesced refresh behavior and other controllers sharing `useInboxWsRefresh` shall remain unaffected.

### REQ-PLATFORM-INTERACTIVE-READS-005: Task navigation recovery

**Intent:** Users can recover a task read after a temporary backend failure without reloading the application.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-005.1:** Exhausted temporary task reads shall show localized availability copy and Retry. Automatic recovery follows the quiet presentation in REQ-PLATFORM-INTERACTIVE-READS-007. Copy shall not imply deletion or lost access.
- **AC-PLATFORM-INTERACTIVE-READS-005.2:** Each task-navigation read attempt shall finish within ten seconds. Timeouts shall remain temporary errors. One recovery cycle shall permit at most four automatic retries within thirty seconds of visible-tab time. Exhausted recovery shall retain manual Retry and the task-overview link.
- **AC-PLATFORM-INTERACTIVE-READS-005.3:** Concurrent recovery triggers shall share one read. Navigation, authentication changes, and unmount shall invalidate obsolete recovery work.
- **AC-PLATFORM-INTERACTIVE-READS-005.4:** Successful recovery shall open the selected task and retain its valid selected session. It shall not select a task from an earlier request.
- **AC-PLATFORM-INTERACTIVE-READS-005.5:** Missing or inaccessible tasks shall retain the existing generic unavailable state. Authorization errors shall not receive automatic retries.
- **AC-PLATFORM-INTERACTIVE-READS-005.6:** Desktop and phone users shall have equivalent keyboard and touch recovery actions. Phone targets shall measure at least 44px without horizontal overflow.
- **AC-PLATFORM-INTERACTIVE-READS-005.7:** When a temporary task read fails after content appears, the current task content and valid selected session shall remain visible during recovery and exhaustion. This applies to loaded details and the current authorized task projection. Recovery presentation follows REQ-PLATFORM-INTERACTIVE-READS-007 without claiming that retained data is newly verified. A different task, changed identity or workspace, or permanent failure shall not reuse that content.
- **AC-PLATFORM-INTERACTIVE-READS-005.8:** When a temporary outage lasts up to fifteen seconds and each read settles within one second, task navigation shall recover automatically. Recovery shall not require another click, focus event, navigation, or page reload.
- **AC-PLATFORM-INTERACTIVE-READS-005.9:** Hidden tabs shall pause automatic retry delays and the visible-time budget. Returning to the tab shall resume the remaining cycle. Concurrent foreground triggers shall not reset an active cycle's budget or duplicate its requests.
- **AC-PLATFORM-INTERACTIVE-READS-005.10:** During recovery, the page shall announce progress and retain a reachable task-overview action. Retry shall keep its accessible name and remain disabled while the shared cycle runs. A server retry delay shall never be shortened to fit the remaining budget. When no compliant retry fits, the cycle shall stop within its budget.

### REQ-PLATFORM-INTERACTIVE-READS-006: Navigation reads without writer reservation

**Intent:** Users can inspect boards and tasks while an unrelated database write remains active.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-006.1:** With current summaries and healthy storage, homepage, board snapshot, and standalone completion-gate reads shall complete before an unrelated held write is released.
- **AC-PLATFORM-INTERACTIVE-READS-006.2:** Inspection shall return a coherent completion-gate observation without acquiring mutation authority. Completion decisions shall still reject stale evidence atomically.
- **AC-PLATFORM-INTERACTIVE-READS-006.3:** SQLite and PostgreSQL shall retain equivalent completion, status, missing-task, and authorization outcomes after optimization.
- **AC-PLATFORM-INTERACTIVE-READS-006.4:** On the reference workload, navigation read work shall grow with requested task summaries and bounded batches, not full session metadata or unrelated transcript history.
- **AC-PLATFORM-INTERACTIVE-READS-006.5:** Missing or stale summaries shall converge from authoritative state. Cancellation, failed repair, and concurrent updates shall not publish fabricated status or overwrite a newer summary.

The [journey loading design](../system-design/journey-data-loading.md) owns this extension. Criteria 006.1–006.2 concern inspection, not mutation admission or a guarantee during storage failure.

### REQ-PLATFORM-INTERACTIVE-READS-007: Quiet task refresh recovery

**Intent:** Short availability failures recover without repeated warnings or disruption to usable task content.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-007.1:** During automatic recovery, eligible retained task details and sidebar pages shall remain visible without a refresh warning or layout shift. Progress shall remain accessible. A successful recovery shall preserve the selected conversation, draft, and list scroll position.
- **AC-PLATFORM-INTERACTIVE-READS-007.2:** Without eligible retained rows, one sidebar recovery cycle shall permit five total attempts within thirty seconds of visible-tab time. With eligible retained rows, one cycle shall permit up to nine total attempts within one hundred fifty seconds of visible-tab time, with retry delays that do not decrease. Each attempt shall finish within ten seconds. A temporary outage of fifteen seconds shall recover automatically when individual attempts settle within one second. With retained rows, a temporary outage of ninety seconds shall recover without a refresh warning.
- **AC-PLATFORM-INTERACTIVE-READS-007.3:** Concurrent consumers of the same sidebar query shall share its recovery cycle. Live updates, provisional results, foreground events, and rerenders shall not shorten retry delays or renew an active cycle's budget.
- **AC-PLATFORM-INTERACTIVE-READS-007.4:** After automatic recovery ends unsuccessfully, the affected surface shall show one stable localized warning and Retry. Manual Retry or a later foreground episode can start one new cycle. A later background event, such as a live task update, can start one new sidebar cycle no sooner than sixty seconds after the previous cycle ended. Background events inside that interval shall not send requests. The warning shall remain until success or scope invalidation.
- **AC-PLATFORM-INTERACTIVE-READS-007.5:** Authorization, missing-resource, invalid-filter, and other permanent failures shall retain immediate handling. Access denial shall clear affected content. Quiet recovery shall not reuse another account, workspace, view, or task's content.
- **AC-PLATFORM-INTERACTIVE-READS-007.6:** Hidden tabs shall pause scheduled retries and the visible-time budget. A server retry delay shall never be shortened. Scope changes and final consumer release shall cancel obsolete requests and timers.
- **AC-PLATFORM-INTERACTIVE-READS-007.7:** Desktop and phone shall share recovery semantics. Phone task pickers and app navigation shall retain touch recovery, contained scrolling, safe areas, and focus return. Each visible surface shall announce progress once per cycle, without announcements for every failed attempt.
- **AC-PLATFORM-INTERACTIVE-READS-007.8:** Without eligible retained content, automatic recovery shall show ordinary loading progress rather than a refresh warning or a successful empty result. Exhausted recovery shall show the applicable unavailable state and recovery actions.

### REQ-PLATFORM-INTERACTIVE-READS-008: Delivery history lookup cost

**Intent:** Background delivery checks remain practical as task history accumulates.
Platform owns the shared read-capacity guarantee. Tasks retains authority over
environment membership and delivery results.

#### Acceptance criteria

- **AC-PLATFORM-INTERACTIVE-READS-008.1:** For a fixed task/repository pair, delivery refresh work shall not grow as snapshot history multiplied by unrelated session history.
- **AC-PLATFORM-INTERACTIVE-READS-008.2:** SQLite and PostgreSQL shall preserve delivery freshness and classification results, including shared environments, deleted capture sessions, and repository exclusions.
- **AC-PLATFORM-INTERACTIVE-READS-008.3:** Fresh installations, supported upgrades, and repeated startups shall receive the efficient lookup automatically without losing existing task, session, or snapshot data.

## Related contracts

- [Required-store health](postgres-domain-store-parity.md), REQ-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007.
- [Workspace read recovery](../../workspaces/requirements/workspace-read-recovery.md).
- [Missing task routes](../../tasks/requirements/missing-task-route-recovery.md) remain authoritative for permanent lookup failures.

## Out of scope

- New statistics, historical rollup storage, approximate counts, or cross-user caches.
- New database pools, health-state semantics, public configuration, or feature flags.
- Guaranteed latency under unrelated write saturation, failed disks, or remote database outages.
- Attribution of every incident to inbox queries without query-level evidence.

## Implementation plans

- [Quiet task refresh recovery](../../../plans/quiet-task-refresh-recovery/plan.md) covers the shared warning policy and bounded sidebar recovery.
- [Delivery environment lookup index](../../../plans/delivery-sweep-environment-index/plan.md) covers REQ-PLATFORM-INTERACTIVE-READS-008.
- [Sustained sidebar recovery](../../../plans/sustained-sidebar-recovery/plan.md) extends quiet sidebar recovery and confirms contention-only health failures.
