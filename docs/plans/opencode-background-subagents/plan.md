---
created: 2026-12-21
status: implemented
requirements:
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
system_design:
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
legacy_specs: []
---

# Follow OpenCode background subagents

## Overview

[Issue #6057](https://github.com/kdlbs/kandev/issues/6057) reports nested output
50 seconds after the root prompt returned. The [Agents contract](../../specs/agents/requirements/subagent-provider-lifecycle.md)
owns this gap because the provider supplies child identity and lifecycle.

Read-only reproduction on d0fa72d3ed against the published
`@opencode/cli-linux-x64@2.6.6` bundle, without a live model session:

1. Trace `subagent` with agent, description and prompt through
   `isSubagentSignal`. It misses the legacy task check. The OpenCode dialect
   supplies no alternative. The launch receipt reports background execution
   while the tool result itself is completed.
2. Follow the absent child capability through the bundle's child forwarding
   branch. During the originating turn, child updates use ordinary session
   delivery. Afterwards the branch yields no output. Kandev's extension
   allowlist also lacks the method needed after opt-in. The Claude/mock
   workload helper cannot supply the missing evidence.
3. Even with correct data, `message-renderer.tsx` drops the parent index for
   children. A grandchild's calls cannot expand. Fix both boundaries in order.

## Scope and technical approach

Use the [provider design](../../specs/agents/system-design/subagent-provider-lifecycle.md#opencode-background-children).
First preserve identity and late events through the existing transport,
message and workload paths. Then carry the index through nested cards and
exercise real storage and reload via the mock provider. No new schema, SDK
fork, polling, model pin, shell support, controls or foreground policy changes.
Publication is deferred to the assigned PR step.

| Provider and transport | Evidence | Expected handling and fallback | Check |
| --- | --- | --- | --- |
| OpenCode ACP v1, 2.6.6 | opted-in child envelope and launch | track by bound IDs, discard foreign reports | wire, journey |
| Older OpenCode ACP | task or no child evidence | retain legacy task and shell behavior, infer no live job | isolation |
| Cursor and other ACP peers | own capabilities or similar tool names | preserve dialects, ignore OpenCode reports | isolation |

## ASCII UI preview

UI-01. Expand both cards in chat after the parent returns. Desktop and phone
share this scrolling hierarchy. Wrap long descriptions within the available
width. Keep the existing composer and job viewer navigation. Status wording is
illustrative. Expansion, attribution and live updates are required for
AC-AGENTS-SUBAGENT-LIFECYCLE-006.1 through .3.

```text
Before                     After
subagent   completed       v Explore   completed
(no late calls)              v Check   running
                                Read file
                           [1 active job]  [Send]

After interruption and reload
v Explore   completed
  v Check   cancelled
      Read file
[History]  [Send]
```

## Work orders

- [x] [Task 01. Route and persist child events](task-01-child-events.md)
- [x] [Task 02. Inspect nested activity](task-02-nested-activity.md)

## Tests and E2E tests

Order 01 owns .1 to .4 in `opencode_child_test.go` (TestOpenCodeChildWire,
TestOpenCodeChildIsolation) and `opencode_child_delivery_test.go`
(TestOpenCodeChildDelivery, split out of the size-limited
`late_subagent_delivery_test.go`). Review regressions for unrelated result
evidence, invalid child update metadata/call IDs, follow-up failure and replay,
and failed launch visibility live in `opencode_child_guard_test.go`.
Order 02 owns .1 to .3 in the desktop and
mobile OpenCode Background Work specs on chromium and mobile-chrome.
Keep focused evidence local. The main risk is attaching late activity to
a successor. Simulated transport proves the checked shapes only. Confirm
the precise launch correlation against the published provider before
relying on it. Do not require access to the reporter's deployment.

## Verification results

All implement-gated scenarios passed on the final working tree.

- Order 01: focused ACP tests (`TestOpenCodeChildWire`, `TestOpenCodeChildIsolation`, Cursor and OpenCode launch/background controls), orchestrator (`TestOpenCodeChildDelivery`, `TestLateSubagentDelivery`), SQLite turn-completion predicate tests, mock-agent fixture tests, and per-package changed-Go lint passed. The PostgreSQL test branch was skipped because `KANDEV_TEST_POSTGRES_DSN` was unset; SQL generation is shared and covered by the dialect expressions.
- Order 02: 83 Vitest tests, oxlint, Prettier, and web typecheck passed; `pnpm install --frozen-lockfile` and `make -C apps/backend build` passed. Final host E2E runs passed 3/3 on `chromium` (`tests/task/opencode-background-work.spec.ts`) and 2/2 on `mobile-chrome` (`tests/task/mobile-opencode-background-work.spec.ts`). Four refreshed captures were inspected for desktop/phone running and reloaded states with pass verdicts for simplicity and visual quality.
- Earlier failures retained in the Results records: nested fixture description stripping, and backend/frontend turn-completion safety nets closing an active child card. Both were corrected and rechecked.
- Review correction on PR #6061: corrected four reviewer-confirmed failures in OpenCode launch/result handling. Unrelated tool results now stay on the ordinary path unless positive subagent identity and valid evidence are present; invalid child update metadata or child-prefixed call IDs are rejected before child activation or pending launch resolution; failed follow-ups clear tentative target state so stale running reports cannot reopen finished children; and failed launches remain inspectable failed tool outcomes with no job on root, nested and unmatched paths. Added focused regressions in `opencode_child_guard_test.go` and reran ACP, orchestrator, SQLite, mock-agent, web, docs/spec, and desktop/mobile OpenCode journeys.
- Second review correction on PR #6061: duplicate resolved follow-up call IDs are rejected before target mutation, foreign child message chunks are rejected before activation or accumulation while matching chunks pass, and explicit non-subagent name/title keeps structured-input tools on the ordinary path including nested tools. Added focused regressions and reran the combined review probes, focused Go/web tests, docs/spec checks, and desktop/mobile OpenCode journeys.
- Delivery CI correction on PR #6061: restored background-work observation recording when a child or background origin cannot be resolved, while still using the resolved origin when available. This corrected the Backend Tests shard 4 failures in existing Claude background accounting tests and the failing Claude background terminal/shell desktop and mobile journeys. Focused local Go tests and those E2E specs passed on the corrected candidate.
- Delivery renewal correction on PR #6061: ambiguous child observations with a missing parent or conflicting durable origin still record and settle, but leave an unset workload origin instead of borrowing the active successor turn. Existing row origins, validated durable origins, normal foreground behavior and Claude controls remain unchanged. Added `TestOpenCodeChildAmbiguousOriginStaysUnset` covering call and update paths and reran the reviewer probes and focused Go checks.
- Delivery review correction on PR #6061: reconciled `origin/main` (including the message-renderer conflict) while preserving nested activity rendering. Added launch-result pending descendant drain and trailing event dispatch, protected child-owned tool calls from prompt-end cancellation and turn sweeps, preserved completed-without-evidence and failed launch fallbacks, fixed UTF-8 truncation and launch pruning, added E2E persistence snapshots and unique card checks, and added a neutral Unknown card/job retirement state with generation-transition serialization. A second review correction shared live detached card and direct-parent exemptions between turn sweeps and receipt-time message settlement, including queued parent updates partitioned by session, while preserving foreground, unknown and terminal settlement. Focused ACP/orchestrator/SQLite/component tests, lint, docs validation and both OpenCode E2E journeys passed on the corrected candidate.
- Raw logs and captures are retained under `~/.cache/kdev-control/runs/opencode-background-subagents/`; exact revisions, digests and SHA-256 maps are in each work order's Results block. Publication is deferred to the PR step.
