---
id: "02-reconciliation"
specification_version: 1
title: Reconcile timeline and member reads
status: in_progress
wave: 3
depends_on: ["01-projection"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
acceptance_criteria:
  - AC-UI-CONVERSATION-FIRST-001.1
  - AC-UI-CONVERSATION-FIRST-001.2
  - AC-UI-CONVERSATION-FIRST-001.3
  - AC-UI-CONVERSATION-FIRST-001.4
  - AC-UI-CONVERSATION-FIRST-001.5
  - AC-UI-CONVERSATION-FIRST-001.7
  - AC-UI-CONVERSATION-FIRST-001.8
  - AC-UI-CONVERSATION-FIRST-001.9
  - AC-UI-CONVERSATION-FIRST-001.12
  - AC-UI-CONVERSATION-FIRST-001.13
  - AC-UI-CONVERSATION-FIRST-001.14
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
---

# Task 02: Reconcile timeline and member reads

## Summary

Provide a typed, opt-in session reader with independent timeline and operation
cursors. Prove it against the live message path before switching the renderer.

## In scope

Adapt the session API and domain hooks for the marked response, hydration,
overlapping windows, in-flight sharing, visit generation and targeted reads.
Route active-session notifications to the projection alongside existing raw
consumers. Coalesce refreshes and keep actions, prose and terminal state fresh.
Support explicit legacy negotiation, not silent fallback on errors. Check
the Go examples from raw inputs through permission and child maps,
`filterVisibleMessages`, grouping, pairing and status, not just grouping.
Implement distinct raw and projected hydration flags, scoped context
selectors and bounded prompt, setup and recovery reads for the consumer
inventory. Own the repository-wide web reader audit before closing this
order. Keep the active UI on legacy selectors until Task 04.

## Out of scope

Rendered changes, activation, new subscription types and retaining output bodies.

## Acceptance

1. Initial, cached, older and around reads never poison raw freshness or
   trigger raw backfill on the projected path.
2. Live updates survive older snapshots, reconnect and visit changes exactly
   once; settled groups do not resume spinning.
3. Member reads share only matching pages, reject late results and recover
   from structural conflicts or errors independently of the transcript.

## Scenarios

```json
{"version":1,"inputs":["apps/web/lib/state/slices/session/timeline.ts","apps/web/lib/state/slices/session/session-slice.ts","apps/web/lib/types/session-timeline.ts","apps/web/lib/ws/handlers/turns.test.ts",
"apps/backend/internal/task/service/testdata/timeline.json","apps/web/hooks/chat-activity.ts","apps/web/hooks/chat-activity.test.ts","apps/web/hooks/domains/session/use-session-messages.ts","apps/web/hooks/domains/session/use-session-timeline.ts","apps/web/hooks/domains/session/use-session-timeline.test.ts","apps/web/hooks/domains/session/timeline-pages.ts","apps/web/lib/api/domains/session-api.ts","apps/web/lib/ws/handlers/messages.ts","apps/web/lib/ws/handlers/messages.test.ts",
"apps/web/hooks/use-continue-turn-error.ts","apps/web/components/task/chat/messages/action-message-state.ts","apps/web/components/task/chat/background-work/wakeup-chip.tsx","apps/web/hooks/use-message-navigation.ts","apps/web/lib/ws/handlers/turns.ts","apps/web/lib/ws/handlers/empty-turn-notice.ts","apps/web/components/task/chat/message-renderer.tsx","apps/web/hooks/domains/session/use-clarification-group.ts","apps/web/hooks/use-late-clarification-message.ts","apps/web/components/task/chat/messages/use-assistant-sandbox-references.ts","apps/web/components/task/chat/messages/assistant-sandbox-references.ts","apps/web/components/task/chat/messages/git-push-error-dismiss-button.tsx",
"apps/web/hooks/use-task-pending-input.ts","apps/web/components/task/chat/message-history.ts","apps/web/components/task/chat/tiptap-input.tsx","apps/web/components/task/dockview-todo-panel-sync.ts","apps/web/components/task/todos-panel-content.tsx","apps/web/components/session/prepare-progress.tsx","apps/web/components/task/new-session-dialog.tsx","apps/web/components/task/new-subtask-dialog.tsx","apps/web/hooks/use-prompt-suggestion.ts","apps/web/hooks/domains/session/use-automatic-recovery-chat-owner.ts","apps/web/components/task/chat/messages/action-message-recovery-history.tsx","apps/web/components/task/chat/messages/agent-status.tsx",
"apps/web/hooks/domains/session/use-session-messages.test.ts","apps/web/hooks/processed-message-filtering.ts","apps/web/hooks/processed-message-filtering.test.ts","apps/web/hooks/use-processed-messages.ts","apps/web/lib/state/slices/session/types.ts"],"scenarios":[
{"id":"reader-audit","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.4","AC-UI-CONVERSATION-FIRST-001.7","AC-UI-CONVERSATION-FIRST-001.9","AC-UI-CONVERSATION-FIRST-001.12","AC-UI-CONVERSATION-FIRST-001.13","AC-UI-CONVERSATION-FIRST-001.14"],"setup":"Task Chat and Quick Chat entry points and session WS handlers","action":"Trace raw selector, alias, imperative store and history fetch matches through their callers","expected":"Every reachable reader has an explicit source and test or a documented live-only justification; no unknowns","check":"Review search matches against Consumer migration and record a file-by-file disposition in Results","surfaces":[]},
{"id":"pipeline","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.1"],"setup":"Raw Go fixture with hidden rows across every chunk cut","action":"Run native filtering, grouping, pairing and status over the full source","expected":"Go and TS agree on order, operation owners, facts and boundaries independent of chunking","check":"Vitest processed-message-filtering and chat-activity shared examples","surfaces":[]},
{"id":"context","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.7","AC-UI-CONVERSATION-FIRST-001.8","AC-UI-CONVERSATION-FIRST-001.12","AC-UI-CONVERSATION-FIRST-001.13","AC-UI-CONVERSATION-FIRST-001.14"],"setup":"One live tool before hydration with older pending action, prompt, todo and setup outside the page","action":"Fail, retry and hydrate projected context, then switch sessions","expected":"No implicit raw initialization, no lost pending fallback or stale context; scoped reads only","check":"Vitest consumer context and actual selector assertions","surfaces":[]},
{"id":"continuous","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.2","AC-UI-CONVERSATION-FIRST-001.4","AC-UI-CONVERSATION-FIRST-001.9"],"setup":"2000-operation active run, controlled clock and healthy transport","action":"Deliver 600 changes in 30 seconds while paging; split then resolve surviving original ID","expected":"At most 120 periodic refreshes plus one settle, no starvation or ordinary conflicts, surviving ID resolved","check":"Vitest live reconciliation with 250 ms windows, measured lag at most one second and member cursor assertions","surfaces":[]},
{"id":"entry","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.3"],"setup":"Shared fixture, cached boot, delayed subscription and old-server response","action":"Enter, refresh, paginate, simulate unsupported projection then transport failure","expected":"Reference groups agree, no raw drain, fallback only on incompatibility, cached rows retained","check":"Vitest entry and shared grouping fixture assertions at store and request boundary","surfaces":[]},
{"id":"live","owner":"02-reconciliation","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.4"],"setup":"Hold a refresh open across duplicate updates, permission, deletion and terminal transition","action":"Reconnect and complete responses out of order","expected":"One current summary, newest prose and actions, no resurrection, one trailing refresh per burst","check":"Vitest live reconciliation using actual WS reducers and request spies","surfaces":[]},
{"id":"details","owner":"02-reconciliation","ac":["AC-UI-CONVERSATION-FIRST-001.5"],"setup":"Two waiters for one page and a second session","action":"Detach first then last, deliver late results, change structural epoch and retry around an ID","expected":"Remaining waiter succeeds, last aborts, no cross-visit write or output request, bounded retry","check":"Vitest member isolation with controlled response order","surfaces":[]}
]}
```

## Verification

Use workspace dependencies (`make install` on a fresh checkout lacking them).
Retain test output and sanitized ordered request assertions for each scenario.
For `reader-audit`, follow destructured aliases and indirect selector calls,
including turn settlement and late clarification. Categorize each match as
projected, scoped read, live-only with rationale, write-only or out of mode.
Update the inventory and both input lists for discoveries; missing source
facts block this order until supplied and tested. Repeat after activation
if these inputs change.

```bash
rg -n 'bySession|historyInitialized|listTaskSessionMessages|requestOlderMessages|useSessionMessages|useDrainOlderMessages' apps/web -g '*.{ts,tsx}' -g '!*.test.*' -g '!**/e2e/**'
(cd apps && pnpm --filter @kandev/web exec vitest run hooks/processed-message-filtering.test.ts hooks/chat-activity.test.ts hooks/domains/session/use-session-timeline.test.ts hooks/domains/session/use-session-messages.test.ts lib/ws/handlers/messages.test.ts)
```

## Files likely touched

`apps/web/hooks/domains/session/use-session-timeline.ts`, `use-session-messages.ts`,
`apps/web/lib/api/domains/session-api.ts`, `apps/web/lib/ws/handlers/messages.ts`
and their scenario tests. Record actual store and API paths before proof.

## Dependencies

01-projection supplies wire shape, cursor semantics and reference fixture.

## Risks

Sharing hydration flags between raw and projected consumers can suppress a
required read. A new revision must not erase a currently inspected operation.

## Parallelism

`sequential`

## Inputs

Design Live reconciliation and Inspection, existing latest-window freshness tests.

## Results

159 tests passed across the six focused suites including the turns handler.
Reader dispositions: the design's Consumer migration table covers the
named readers. In addition, `preview-plan-recovery.tsx` needs projected
recovery facts; `task-chat-panel.tsx` and `load-message-window.ts` need
projected targeting. `turn-actions.ts` retains raw coverage only; projected
turns use their own coverage. `use-session-prompts.ts` is already user-only.
`use-summarize-session.ts` is an explicit separate operation. Coordinator,
office, simple chat, plugin consumers and their host APIs remain raw.
`session-slice.ts`, hydration and WS handlers remain raw writers; raw
pagination and initial hydration must be disabled for compact consumers.
Recheck these dispositions with the activated renderer.

```json
[
  {
    "id": "reader-audit",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Scoped search and call paths classified above; activation remains separate.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "pipeline",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Shared run sizes and hidden rows produce one group with the expected count; native pairing and visibility suites passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "context",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Isolated projected state preserves pending and setup facts without raw initialization.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "continuous",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Controlled 600-event burst stayed within the periodic request budget; member paging covered separately in Task 01.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "entry",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Independent cursor sequence, cached failure and closed visit tested.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "live",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Real message handlers retained live additions and deletions over a delayed snapshot.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "details",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "a6e2433f0d82e34f7f0678264dcea2695679f96ce43d1510483e10a8d8cd7633",
    "observed": "Shared member request survived first release and aborted on final release.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step02-final.log": "96725c5f0012e35693e72c77b179406517383693c9b00cb3a69a7e05822e613e"
    }
  },
  {
    "id": "reader-audit",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Reviewed prompt, session and WS read sites against the inventory; legacy paths and scoped projections remain separate.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "pipeline",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Visibility, grouping, status and pairing suites passed with the shared recipe.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "context",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Pending action and setup context remained readable independently of the raw session cache.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "continuous",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "600 controlled updates stayed within the periodic read bound.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "entry",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Cursor sequence, cached failure and delayed result after release passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "live",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Delayed snapshot retained real WS handler additions and deletions.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "details",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "2561a04bfd2549eb7625ada1c37d05654b2af27890d1b05d33e9edb7c52395ba",
    "observed": "Two listeners shared a request and final release cancelled it.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "reader-audit",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Reviewed prompt, session and WS read sites against the inventory; legacy paths and scoped projections remain separate.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "pipeline",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Visibility, grouping, status and pairing suites passed with the shared recipe.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "context",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Pending action and setup context remained readable independently of the raw session cache.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "continuous",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "600 controlled updates stayed within the periodic read bound.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "entry",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Cursor sequence, cached failure and delayed result after release passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "live",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Delayed snapshot retained real WS handler additions and deletions.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "details",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "1c73452764230ba702b7ab2c550e269c3c7e9558193130924e372e6846693545",
    "observed": "Two listeners shared a request and final release cancelled it.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/reader-review.log": "e8f46de68d358279691e3133b750cf3d169548133bdc55567a42ef5b6965d7a4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "reader-audit",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Reviewed prompt, session and WS read sites against the inventory; legacy paths and scoped projections remain separate.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "pipeline",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Visibility, grouping, status and pairing suites passed with the shared recipe.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "context",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Pending action and setup context remained readable independently of the raw session cache.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "continuous",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "600 controlled updates stayed within the periodic read bound.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "entry",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Cursor sequence, cached failure and delayed result after release passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "live",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Delayed snapshot retained real WS handler additions and deletions.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "details",
    "attempt": 4,
    "revision": "4852921e10 + working tree",
    "digest": "3b9fe2a6e25b8ff482a790d1b3c4d1f4bf6c3941516aff2478c2f20fb27995f4",
    "observed": "Two listeners shared a request and final release cancelled it.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-reconciliation.log": "7c4ee9110d8e98bd7ff13bd2aeb04144ddc2bc2f247f250465273d8419ce1903"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
{"id":"reader-audit","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Re-audit after parity fixes on readers.","verdict":"pass","observed":"Reviewed read sites against the inventory; fixed todo indicator, client notices and earlier-turn sandbox references.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/audit.txt","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/audit.txt":"c57cbceabc5631855aad505473328d5f666115ded02ced25b5a3b94d4cdb4948","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"pipeline","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"Visibility, grouping, status and pairing suites passed with the shared recipe.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"context","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"Pending action and setup context stayed readable without the raw cache.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"continuous","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"600 controlled updates stayed within the periodic read bound.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"entry","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"Cursor sequence, cached failure and late result after release passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"live","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun after refresh began preserving the target path.","verdict":"pass","observed":"Delayed snapshot retained live additions and deletions.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}},
{"id":"details","attempt":5,"revision":"4852921e10 + working tree","digest":"91b6dc2108ad3300f5b52c6d3cfd74bec78452f24f2a24850a101cc8d0373d78","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"Two listeners shared a request and the final release cancelled it.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u02.log":"4198d3ea74979e55db6a3ee1200bf786b976536be0b4a41711f206b3f8f3be10"}}
]
```
