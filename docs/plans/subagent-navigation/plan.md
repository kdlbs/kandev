---
created: 2026-12-30
status: draft
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
  - REQ-AGENTS-SUBAGENT-NAVIGATION-002
  - REQ-AGENTS-SUBAGENT-NAVIGATION-003
  - REQ-AGENTS-SUBAGENT-NAVIGATION-004
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
legacy_specs: []
---

# Implementation Plan: Subagent Navigation

## Overview

Users get one chip for running agents and background jobs, a one-line chat row,
a tab with each agent's messages, and an Agents panel. The roster comes first
because every view reads it. The row and details follow as the first usable
slice, then the chip and the panel. The Grok and Antigravity mappings run beside
this work and follow captured frames.

## Scope

### In scope

- The five requirements above on desktop, tablet and phone.
- Every provider path in the system design's coverage table.
- Public docs.

### Out of scope

- Messaging a subagent, new token accounting and board changes.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Roster:** read `task_session_subagents` through two new session endpoints
  and one event. This is simpler than adding workloads for every provider,
  which would change prompt admission and liveness.
- **State:** one pure web function joins launches with existing workloads. All
  views call it, so they cannot disagree.
- **Views:** reuse the chip surface, chat message adapters, side-panel action,
  phone surface and the Todos panel sync pattern.
- **Providers:** add dialect mappings for Grok and Antigravity. Captures showed
  that no unmapped provider sends the standard ACP v1 update, so it is not built.

| Provider | Transport | Identity | Intended result | Evidence | Fallback |
| --- | --- | --- | --- | --- | --- |
| Claude | ACP v1 | Task call | Full | Existing fixtures | Row without details |
| Codex | ACP v1, native | Thread | Full on ACP, status and usage on native | Existing fixtures | State only |
| OpenCode | ACP v1 | Child session | Full | Existing fixtures | State only |
| Copilot, Auggie, Cursor | ACP v1 | Extension | What each reports | Existing fixtures | State and result |
| Any | ACP v2 | `subagent_update` | Live messages and state | Task 01 test | State only |
| Grok | ACP v1 | `x.ai` extension | Full | Task 05 fixtures | State only |
| Antigravity | ACP v1 | `invoke_subagent` call | Launch, role and prompt | Task 05 fixture | Started |

Two short read-only prompts per provider on 2026-12-30 supplied the frames. The
sanitized fixtures are in the ACP adapter's `testdata` folder.

## ASCII UI preview

```text
UI-01 desktop, chip open above the composer
+----------------------------------------------------+
| Agents                                    View all |
| (o) Review auth changes   Reading auth.go   1m 12s >|
| (o) Map API callers       Searching         0m 40s >|
| [x] Check migrations      Failed: no access 0m 18s >|
|----------------------------------------------------|
| Background jobs                           View all |
| (o) pnpm test --watch                       3m 05s >|
| (o) make dev                                9m 41s >|
+----------------------------------------------------+
 [ 2 agents · 2 background · ! 1 failed ]
+----------------------------------------------------+
| Message the agent...                               |
+----------------------------------------------------+
```

```text
UI-02 chat row (running, finished, nothing to open)
 (o) Review auth changes   Reading auth.go     1m 12s  Open >
 [v] Map API callers       Found 14 callers    2m 03s  Open >
 [?] Lint docs             Status unknown

 A pending permission stays directly below its row:
 (o) Review auth changes   Waiting for you     1m 20s  Open >
     | Run "make test"?            [Deny] [Allow] |
```

```text
UI-03 desktop, agent tab beside the chat
+--------+------------------------+------------------+
| Agent  | Review auth changes  x |                  |
+--------+------------------------+                  |
| (o) Running  1m 12s  Explore    [Show in chat][Stop]|
|-----------------------------------------------------|
| > Prompt                                            |
| Read internal/auth/auth.go                          |
| The token check skips expired sessions...           |
| (o) Verify expiry path          Reading      Open > |
+-----------------------------------------------------+
```

```text
UI-04 desktop, right panel
+-------+---------+----------+
| Files | Changes | Agents 2 |
+-------+---------+----------+
| (o) Review auth changes    |
|     Reading auth.go  1m 12s|
|     (o) Verify expiry path |
|         Reading      0m 09s|
| (o) Map API callers        |
|     Searching        0m 40s|
| [x] Check migrations       |
|     Failed           0m 18s|
+----------------------------+
```

```text
UI-05 phone: drawer          UI-05 phone: agent details
+------------------------+   +------------------------+
| Activity         Close |   | < Back                 |
| Agents        View all |   | Review auth changes    |
| (o) Review auth chan.. |   | (o) Running  1m 12s    |
|     Reading    1m 12s >|   | [Show in chat] [Stop]  |
| Background    View all |   |------------------------|
| (o) make dev  9m 41s  >|   | > Prompt               |
+------------------------+   | Read auth.go           |
 [2 agents · 1 background]   | The token check skips..|
 | Message...            |   +------------------------+
```

Control order, grouping, the two summary sections, the one-line row, and the
Open, Show in chat, Stop, Close and Back actions are requirements. Example text,
icons and spacing are illustrative. In UI-01 and UI-05 the list scrolls and
the header stays fixed. In UI-03 and phone details the header stays fixed and
the messages scroll. UI-01 maps to 001.1 to 001.4, UI-02 to 002.1 to 002.3,
UI-03 to 003.1 to 003.3, UI-04 to 004.1 to 004.3, and UI-05 to 001.5, 003.4
and 004.5.

## Tests

| Criteria | Task | Evidence |
| --- | --- | --- |
| 005.1, 005.4 | 01 | `roster-list`: TestSubagentRuns in service, handler and gateway packages |
| 003.2 | 01 | `roster-messages`: TestSubagentMessages in repository and handler packages |
| 005.3 | 01 | `roster-v2-identity`: TestProjectSubagentChildSessionID in acpv2 |
| 005.2, 005.3 | 02 | `details-state`: vitest subagent-views and provider-compat tests |
| 002.1, 002.2, 002.3, 002.4 | 02 | `details-row`: vitest tool-subagent-message tests with rendered review |
| 003.1, 003.2, 003.3, 003.4, 003.5, 005.6 | 02 | `details-content`: vitest agent-detail-panel and use-subagents tests with rendered review |
| 001.1, 001.2 | 03 | `chip-counts`: vitest background-work, command-wait-summary and chat-status-bar tests |
| 001.3, 001.4, 001.5 | 03 | `chip-summary`: vitest agent-list and background-work tests with rendered review |
| 004.1, 004.3, 004.4 | 04 | `panel-sync`: vitest dockview-agents-panel-sync tests |
| 004.2, 004.5 | 04 | `panel-list`: vitest agents-panel tests with rendered review |
| 005.1, 005.3, 005.5 | 05 | `grok-replay`: TestGrokSubagent in the acp package |
| 005.1, 005.2, 005.3 | 05 | `antigravity-replay`: TestAntigravitySubagent in the acp package |
| 001.3, 002.2, 003.1, 003.4, 004.1, 004.3, 005.4, 005.6 | 06 | `subagent-navigation-journey`: Playwright subagent-navigation and mobile-subagent-navigation specs with rendered review |

## E2E tests

`apps/web/e2e/tests/chat/subagent-navigation.spec.ts` runs in `chromium` and
`mobile-subagent-navigation.spec.ts` runs in `mobile-chrome`. Task 06 owns both
and updates the existing subagent and background-work specs. CI owns the broad
browser, lint and typecheck suites.

## Work orders

- [x] [Task 01: Agent roster read model](task-01-agent-roster.md)
- [x] [Task 02: One-line row and agent details](task-02-agent-details.md)
- [x] [Task 03: Combined activity chip and summary](task-03-combined-chip.md)
- [x] [Task 04: Agents panel](task-04-agents-panel.md)
- [x] [Task 05: Grok and Antigravity subagents](task-05-provider-subagents.md)
- [x] [Task 06: Integrated journey and public docs](task-06-integrated-journey.md)

Task 02 needs 01, 03 needs 02, and 04 needs 03. Task 06 needs all of them. Tasks 01 and 05 can start independently.

## Verification results

All six orders passed on the final working tree.

- Web: 5,115 chat, session, dock and phone tests, type check, lint and format.
- Go: roster, gateway, permission, ACP v1, ACP v2 and compatibility tests. Lint
  reported no issues on the changed files.
- Browser: 23 desktop and 16 phone journeys on one build, plus a rendered review
  of each surface.
- Two browser tests failed once under heavy machine load. Both passed five of
  five repeats and the final run. One was consistent with a roster read race found in review, now fixed. The
  other, the live background job transition, had no product change.

## Risks

- `kdlbs/kandev#6444` and `kdlbs/acp-go-sdk#11` merged on 2026-12-30 without
  manual testing. This branch includes both. Defects found in them during this
  work are fixed here when they affect subagents and reported otherwise.
- `kdlbs/kandev#5765` may change nearby task views. Recheck before task 04.
- Removing in-place expansion affects search and jump targets for child messages.
