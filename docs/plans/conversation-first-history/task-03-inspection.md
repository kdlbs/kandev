---
id: "03-inspection"
specification_version: 1
title: Inspect activity and navigate by original ID
status: in_progress
wave: 4
depends_on: ["02-reconciliation"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
acceptance_criteria:
  - AC-UI-CONVERSATION-FIRST-001.2
  - AC-UI-CONVERSATION-FIRST-001.5
  - AC-UI-CONVERSATION-FIRST-001.9
  - AC-UI-CONVERSATION-FIRST-001.10
  - AC-UI-CONVERSATION-FIRST-001.13
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
---

# Task 03: Inspect activity and navigate by original ID

## Summary

Make summary rows fully inspectable through an opt-in component entry point.
Exercise that entry point in the component suite before native activation.

## In scope

Implement group and subagent disclosure, local loading, localized recovery,
ancestor lookup and focus transfer. Route projected search, links, unread,
scroll-to-start and Ctrl+R to their design-specific readers. Keep raw drains
only on the legacy branch. Use the existing output control.

## Out of scope

Boot selection, default activation, placement policy or changing raw search.

## Acceptance

1. Page an open, growing run without conflict or losing the inspected member.
2. Resolve child targets directly, including after reparenting or removal
   of the first member, without pulling in sibling histories.
3. Preserve prompt search, draft and keyboard focus with user-only reads.

## ASCII UI preview

[UI-02](plan.md#ascii-ui-preview) (.5, .9-.10): inline desktop and phone
disclosure; keep touch targets at least 44px and focus on the active row.

```text
v 300 tools   Testing
  Loading operations...  |  Unavailable [Retry]
  > Run checks              [Show output]
  [Older operations]
v Subagent   300 children   Reading files
  > Nested agent            Testing
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/timeline-inspection.tsx","apps/web/components/task/chat/messages/activity-label.ts","apps/web/components/task/chat/message-history.ts","apps/web/components/task/chat/message-list-native-scroll.ts","apps/web/components/task/chat/use-prompt-history-pages.ts","apps/web/hooks/domains/session/load-message-window.ts","apps/web/components/task/chat/messages/turn-group-message.test.tsx","apps/web/components/task/chat/message-history.test.ts",
"apps/web/hooks/domains/session/use-session-timeline.ts","apps/web/components/task/chat/messages/turn-group-message.tsx","apps/web/components/task/chat/messages/tool-subagent-message.tsx","apps/web/components/task/chat/messages/activity-disclosure.tsx","apps/web/components/task/chat/timeline-inspection.test.tsx","apps/web/components/task/task-chat-panel.tsx","apps/web/components/task/chat/tiptap-input.tsx","apps/web/components/task/chat/use-drain-older-messages.ts","apps/web/components/task/chat/use-drain-older-messages.test.ts","apps/web/hooks/domains/session/use-session-search.ts","apps/web/hooks/domains/session/use-session-search.test.ts","apps/web/components/task/chat/messages/tool-subagent-message.nested.test.tsx"],"scenarios":[
{"id":"live-paging","owner":"03-inspection","ac":["AC-UI-CONVERSATION-FIRST-001.2","AC-UI-CONVERSATION-FIRST-001.5"],"setup":"Mounted disclosure with pending operation reads","action":"Page during appends and status changes, delete first member, split, fail and retry, collapse","expected":"No normal conflict, surviving inspection transferred, retry local, no output request or stale reopen","check":"Vitest live paging component states and request ledger; rendered review in Task 04","surfaces":[]},
{"id":"nested-target","owner":"03-inspection","ac":["AC-UI-CONVERSATION-FIRST-001.9","AC-UI-CONVERSATION-FIRST-001.10"],"setup":"300 children, nested subagent and unrelated sibling","action":"Resolve a hit through closed ancestors then remove the target","expected":"Only target path requested; no top-level child duplicate; missing target unavailable","check":"Vitest nested target ownership and member-page calls; rendered review in Task 04","surfaces":[]},
{"id":"prompt-navigation","owner":"03-inspection","ac":["AC-UI-CONVERSATION-FIRST-001.9","AC-UI-CONVERSATION-FIRST-001.13"],"setup":"Partial prompt history with identical separated prompts","action":"Jump to start, use reverse search and dismiss","expected":"First prompt resolved, separated duplicates retained, draft and focus restored, no raw drain","check":"Vitest prompt navigation selector and transport calls; rendered review in Task 04","surfaces":[]}
]}
```

## Verification

Record component assertions and scoped request sequences. No route exposes
the opt-in branch yet; Task 04 owns all browser captures.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/timeline-inspection.test.tsx components/task/chat/messages/tool-subagent-message.nested.test.tsx components/task/chat/use-drain-older-messages.test.ts hooks/domains/session/use-session-search.test.ts)
```

## Files likely touched

`turn-group-message.tsx`, `tool-subagent-message.tsx`, `activity-disclosure.tsx`,
`task-chat-panel.tsx`, `tiptap-input.tsx`, `use-session-search.ts` and locale
catalogs. Add actual changed catalogs to evidence inputs before verification.

## Dependencies

02-reconciliation provides the scoped data and cancellation contract.

## Risks

Row indices and first-member IDs can become invalid during live delivery.

## Parallelism

`sequential`

## Inputs

Design Inspection and Member reads. Existing nested subagent and search tests.

## Results



```json
[
  {
    "id": "live-paging",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "cb5c2e23670c31f729e1518ed33bd87a6972ec50b3198b5ea8e41ad11a07a38a",
    "observed": "Inline retry loaded the selected activity and prepended the earlier page; existing activity cases passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    }
  },
  {
    "id": "nested-target",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "cb5c2e23670c31f729e1518ed33bd87a6972ec50b3198b5ea8e41ad11a07a38a",
    "observed": "Nested lookup requested only the next ancestor and preserved native recursive rendering.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    }
  },
  {
    "id": "prompt-navigation",
    "attempt": 1,
    "revision": "4852921e10 + working tree",
    "digest": "cb5c2e23670c31f729e1518ed33bd87a6972ec50b3198b5ea8e41ad11a07a38a",
    "observed": "Separated duplicate prompts retained; prompt recall and session search regressions passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step03.log": "51045001a6070cb23358c7f75f81496ad85aeafb8288c69fa22b1f9d475c21f1"
    }
  },
  {
    "id": "live-paging",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "24fbb2cc3162a3a40b236781c4355f3d16d3781b64ab36cb0ec68d046c84e670",
    "observed": "Inline retry loaded the selected activity and prepended the earlier page; existing activity cases passed.",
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
    "id": "nested-target",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "24fbb2cc3162a3a40b236781c4355f3d16d3781b64ab36cb0ec68d046c84e670",
    "observed": "Nested lookup requested only the next ancestor and preserved native recursive rendering.",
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
    "id": "prompt-navigation",
    "attempt": 2,
    "revision": "4852921e10 + working tree",
    "digest": "24fbb2cc3162a3a40b236781c4355f3d16d3781b64ab36cb0ec68d046c84e670",
    "observed": "Separated duplicate prompts retained; prompt recall and session search regressions passed.",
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
    "id": "live-paging",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "29b37d07fec41612f8697bf2aa9c8d8c92b654585a5ec65254fe3decd49b6ff9",
    "observed": "Inline retry loaded the selected activity and prepended the earlier page; existing activity cases passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log": "f2b52253eb0456b83cede8398a83c009756564f1bc3095f57229eda43fde37b4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "nested-target",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "29b37d07fec41612f8697bf2aa9c8d8c92b654585a5ec65254fe3decd49b6ff9",
    "observed": "Nested lookup requested only the next ancestor and preserved native recursive rendering.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log": "f2b52253eb0456b83cede8398a83c009756564f1bc3095f57229eda43fde37b4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
  {
    "id": "prompt-navigation",
    "attempt": 3,
    "revision": "4852921e10 + working tree",
    "digest": "29b37d07fec41612f8697bf2aa9c8d8c92b654585a5ec65254fe3decd49b6ff9",
    "observed": "Separated duplicate prompts retained; prompt recall and session search regressions passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-inspection-final.log": "f2b52253eb0456b83cede8398a83c009756564f1bc3095f57229eda43fde37b4"
    },
    "resolution": "Reran all focused suites on changed shared inputs."
  },
{"id":"live-paging","attempt":4,"revision":"4852921e10 + working tree","digest":"021c00101df3002665815ba636f053f0170521852c6fcabf3a7b5cebabc54cb8","resolution":"Fixed lazily loaded disclosures closing on a live update.","verdict":"pass","observed":"Paging, retry and the new disclosure regression passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log":"dca17e09d7615d38dbcbee22f52bdf9b97a9d63078cd905d21cdd7800de81597"}},
{"id":"nested-target","attempt":4,"revision":"4852921e10 + working tree","digest":"021c00101df3002665815ba636f053f0170521852c6fcabf3a7b5cebabc54cb8","resolution":"The browser journey showed a nested hit never scrolled into view; fixed and asserted in the transcript.","verdict":"pass","observed":"Nested lookup requests only the next ancestor; desktop and phone show the highlighted hit.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log":"dca17e09d7615d38dbcbee22f52bdf9b97a9d63078cd905d21cdd7800de81597","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log":"6b278e23b5d33a36a98afa1752a1c836620c05a1baf4207036eae566ff856c16","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log":"af56da87fd96f50f01a0abbff7a3f40e7183bf90dde1f4eb926e8c63fe412aeb"}},
{"id":"prompt-navigation","attempt":4,"revision":"4852921e10 + working tree","digest":"021c00101df3002665815ba636f053f0170521852c6fcabf3a7b5cebabc54cb8","resolution":"Rerun on changed inputs.","verdict":"pass","observed":"Duplicate prompts retained; recall and session search regressions passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/u03.log":"dca17e09d7615d38dbcbee22f52bdf9b97a9d63078cd905d21cdd7800de81597"}}
]
```
