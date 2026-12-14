---
id: "03-navigation"
title: "Improve task switching under mixed traffic"
status: in_progress
wave: 2
depends_on: ["02-delivery-timing"]
plan: "plan.md"
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-002
acceptance_criteria:
  - AC-TASKS-INTERACTION-LATENCY-002.2
  - AC-TASKS-INTERACTION-LATENCY-002.3
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
---

# Task 03 · Improve task switching under mixed traffic

## Summary

Fix the measured delay and avoid duplicate optional work during task entry. Compare the same profile with the 02 baseline.

## In scope

Use the trace to select the smallest effective change. Compare producer
suppression, handler timing and dispatch cost. For competing file reads,
schedule the visible file before inactive restoration, respect dirty buffers
and abandon stale visits. For duplicate PR, diff or commit flights, join
only equal requests at the resource owner. Include host constraints, branch,
workspace, generation, connection and authorization in equivalence. If the
browser dominates, reduce redundant updates at the measured handler.
Instrument identifiers only in isolated tests. For an external bottleneck
record the boundary and leave the unmet criterion open.

Use held responses to verify desktop and phone A to B to A, queued changes,
rapid task moves and reconnect during a stream. Count actual requests by
action, target and cursor. Exercise detach of the initiating reader while a
second waits, late error after replacement, explicit retry and host change.

## Out of scope

No shared cache across stores or credentials. Preserve forced settlement refresh, reconnect repair, running backfill and directional pagination. No drop policy, protocol or layout changes.

## Acceptance

- With optional responses held, current history and queue state settle independently. Obsolete subscribers cannot publish after a switch, disconnect or access loss.
- Concurrent equal optional requests have one transport owner. Distinct scopes and directional pages stay independent. The remaining waiter settles after the first detaches.
- Lower the preselected interactive p95 under the 02 workload. Report timeout counts, missed responses, reconnect rate and marker timing alongside it. Verify no lost semantic update or replayed side effect.

## Verification

Use the [measurement protocol](plan.md#measurement-protocol) and run from the repository root.

```bash
(cd apps/web && pnpm exec vitest run lib/ws/client.test.ts lib/state/session-read-coordinator.test.ts hooks/domains/github/use-pr-diff.test.ts hooks/domains/session/use-session-messages.test.ts hooks/domains/session/use-session-messages.live-refresh.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-responsiveness.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-navigation-responsiveness.spec.ts)
(cd apps/web && KANDEV_NAVIGATION_PROFILE=1 pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-profile.spec.ts)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -count=1)
```

## Files likely touched

- `apps/web/lib/state/session-read-coordinator.ts`
- `apps/web/hooks/domains/github/use-pr-diff.ts`
- `apps/web/hooks/domains/github/use-active-task-pr-files.ts`
- `apps/web/components/task/task-center-panel-restoration.ts`
- `apps/web/hooks/domains/session/use-session-messages.ts`
- `apps/web/lib/state/session-read-coordinator.test.ts`
- `apps/web/e2e/tests/task/task-navigation-responsiveness.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-navigation-responsiveness.spec.ts`

## Dependencies

[02 Delivery timing](task-02-delivery-timing.md) supplies the baseline, failing workload and stage attribution.

## Risks

Identical actions can target different resources. Avoid a general request deduplicator. A slower upstream may remain outside application control.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Start from the [navigation design](../../specs/ui/system-design/task-navigation-responsiveness.md) and SessionRead generation tests. Record extra owner-specific checks for the selected branch.

## Results

Implementation landed 2026-12-13, corrected after review. The changed PR-read
path now carries the full authority through request tracking, cache keys,
publication checks, completion and invalidation:

- Every cache/tracking identity includes `github_host`. A host-only switch for
  the same owner/repo/number/revision is a new request and the old host's reply
  cannot publish.
- `prFilesFlightScope` includes the backend base, auth mode/user, active
  workspace, workspace-context generation, connection status and a reactive
  connection generation incremented on every transport transition. Account or
  workspace changes clear the previous account's files before the new request
  settles, including when it is denied. An unchanged revision refetches after a
  disconnect/reconnect, but replacement reads wait until the socket is
  connected instead of queueing copies while reconnecting.
- `usePRDiff` includes that scope in its view identity, so old patches are not
  rendered while a new authority is loading. The active-task hook stores the
  scope with its cache and clears it on authority change.

The file-tab restoration starts the visible saved tab before inactive tabs and
stops starting reads when the visit is no longer current. Rename, dirty,
deletion, scroll and selection rules are unchanged.

Tests cover equal-request sharing, host/workspace/PR/revision/scope isolation,
waiter settlement after the initiator detaches, release after an error,
reconnect generation independence, a host-only switch with deferred replies,
an account change followed by denial, and reconnect with the same revision in
both hooks. The desktop (5 cases) and phone (1 case) responsiveness E2E pass.

The opt-in navigation profile now passes three scenarios, including a
diagnostics-off control: 100 mixed selections, held optional replies, matched
`message.list`/`message.queue.get` replies and a session-specific marker.
Profile-enabled p95 was 2,022 ms (debug=false, final code) and 2,040 ms
(debug=true) on this machine. No paired before-change baseline was captured, so AC-002.3 remains
open rather than claiming an unmeasured improvement.

```bash
(cd apps/web && pnpm exec vitest run lib/ws/client.test.ts lib/state/session-read-coordinator.test.ts hooks/domains/github/use-pr-diff.test.ts hooks/domains/session/use-session-messages.test.ts hooks/domains/session/use-session-messages.live-refresh.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-responsiveness.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-navigation-responsiveness.spec.ts)
(cd apps/web && KANDEV_NAVIGATION_PROFILE=1 pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-profile.spec.ts)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -count=1)
```

## Files likely touched

- `apps/web/lib/state/session-read-coordinator.ts`
- `apps/web/hooks/domains/github/use-pr-diff.ts`
- `apps/web/hooks/domains/github/use-active-task-pr-files.ts`
- `apps/web/components/task/task-center-panel-restoration.ts`
- `apps/web/hooks/domains/session/use-session-messages.ts`
- `apps/web/lib/state/session-read-coordinator.test.ts`
- `apps/web/e2e/tests/task/task-navigation-responsiveness.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-navigation-responsiveness.spec.ts`

## Dependencies

[02 Delivery timing](task-02-delivery-timing.md) supplies the baseline, failing workload and stage attribution.

## Risks

Identical actions can target different resources. Avoid a general request deduplicator. A slower upstream may remain outside application control.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Start from the [navigation design](../../specs/ui/system-design/task-navigation-responsiveness.md) and SessionRead generation tests. Record extra owner-specific checks for the selected branch.

## Results

Implementation landed 2026-12-13. Live incident replay was unavailable, so the
trace did not distinguish handler, transport or browser cost. The smallest
defensible changes therefore stay at the resource owners named by the design;
no transport, lane, timeout or drop-policy change was made.

- Added a connection-generation and authorization-scoped flight for equal
  `github.pr_files.get` reads. Equality includes client identity, connection
  generation, auth/workspace scope, workspace, expected host, owner, repo, PR
  number, sync revision and deliberate refresh generation. A request without a
  host remains a distinct scope. The first caller owns transport, waiters join,
  late finalizers are fenced by flight identity, and the flight releases on
  success or error. This is not a general request deduplicator.
- `usePRDiff` and `useActiveTaskPRsWithFiles` both use that flight and carry
  the task PR's host and `last_synced_at` revision. Manual refresh uses its own
  generation and stays independent.
- File-tab restoration starts the visible saved tab before inactive tabs and
  stops starting reads when the visit is no longer current. Rename, dirty,
  deletion, scroll and selection rules are unchanged.

Tests cover equal-request sharing, host/workspace/PR/revision/scope isolation,
waiter settlement after the initiator detaches, release after an error, and
reconnect/client-generation independence. The hook integration test verifies
the visible-diff and active-task files hooks issue one transport request for
the same PR identity.

```bash
cd apps/web && pnpm exec vitest run lib/ws/client.test.ts lib/state/session-read-coordinator.test.ts hooks/domains/github/use-pr-diff.test.ts hooks/domains/github/use-pr-authority.test.ts components/task/task-center-panel-restoration.test.ts
cd apps/web && pnpm run typecheck
cd apps/web && pnpm run lint
```

All unit, type, lint and responsiveness checks passed (78 tests; Chromium 5/5;
mobile 1/1). The Chromium case "mounted task panels share pending shell, commit,
and diff requests" passes with the shared flight. The navigation profile passes
three scenarios and records both rings. Remaining open criteria: the paired
before/after p95 (only candidate p95 exists) and a dedicated held-response
desktop/phone A-to-B-to-A journey. Keep AC-TASKS-INTERACTION-LATENCY-002.3 open.
