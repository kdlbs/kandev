---
created: 2026-12-30
status: draft
requirements:
  - REQ-PLUGINS-CHAT-001
  - REQ-PLUGINS-CHAT-002
  - REQ-PLUGINS-CHAT-003
  - REQ-PLUGINS-CHAT-004
  - REQ-PLUGINS-HOMECARD-001
  - REQ-PLUGINS-HOMECARD-002
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
  - ../../specs/plugins/system-design/chat-home-cards.md
legacy_specs: []
---

# Implementation plan · From chat to a live agent card

## Overview

Read the [requirements](../../specs/plugins/requirements/chat-plugins.md) and [design with main evidence](../../specs/plugins/system-design/chat-plugins.md). Review the seven slices below as separate PRs. This assignment ends at local design review.

## Scope

Ship typed data first. Demonstrate one private live card, a rename and Undo, then sharing. Defer the board and domain mutations. Home and app visibility belong to the shell.

## Technical approach

**Before #6281** deliver 01–04. Exercise the SDK through a normal installed fixture, independent of Home. Check produces source and an immutable compiled candidate without claiming installability. Draft tools require a bound private chat. Local and remote MCP both use the same execution stream. Hide tools when profile, identity or transport cannot prove that binding.

**After #6281** reconcile 05 with its merged schema and supported minimum. Add scoped selection to uiRecord before wiring either mutation. 06 also requires the app layer and blank Home. Block shared use until 07 proves correct delivery, including a join during a solo trial. No temporary global activation.

## Compiler delivery

The compiler is downloaded on first use, not shipped. See the [design](../../specs/plugins/system-design/chat-plugins.md). An earlier experiment with the preview native build showed that a host process can compile the starter with an empty PATH and no network, about 0.4 s per run. The shipped path uses the stable native TypeScript 7.1.2 package and needs no release packaging change. Signed desktop launch, remote MCP and browser activation still need proof.

## ASCII UI preview

**UI-01 · Home after Apply**

```text
Desktop                                  Phone
Picker | Chat          My agent [Undo]   [Back] My agent  [Undo]
       | [Ask] [Send]  Alex  [Running]   Alex  [Running]
       |               [Open chat]       [Open chat]
Loading... / No chat [Start] / Offline [Retry]
Applying... / Failed [Recover] / Removed [Back to chat]
```

**UI-02 · Home and Plugins settings**

```text
Desktop dialog                  Phone bottom drawer
Only me [Review]                Only me [Review]
Team / v2 / Changes             Team / v2 / Changes
Runs with your access           Runs with your access
[Cancel] [Share]                [Cancel] [Share]
Shared v2 [Withdraw] / Changed [Review again]
Plugins > Go live   (Instant) (Confirm before running)
```

UI-01 covers 003.2. UI-02 covers 004.1. The order and independent core actions are required. Labels are illustrative. Desktop keeps chat beside one framed tool. Phone pushes one scrolling view with fixed Back and Undo, returning focus to chat above the keyboard. Use a safe-area drawer for review and 44px touch targets. Localize shell text and announce changes without moving focus.

## Tests

Suffixes below identify AC-PLUGINS-CHAT-00N.n. Work orders name proposed files and exact commands. Keep package tests focused, with no assumed CI waiver.

| AC suffix | Evidence |
| --- | --- |
| 1.1 | Compare host-data.test.ts “selection” snapshots and TestStatusScope denials, then typecheck the isolated recipe |
| 1.2 | Assert TestSummaryScope responses and host-summaries.test.ts “navigation” counts |
| 2.1 | Inspect TestRecipeCompiler diagnostics and run the fixture-server download tests and one opt-in real compile |
| 2.2 | Compare TestDraftReplay persisted revisions and TestAuthorTools profile, wire and peer denials |
| 3.1 | Inspect TestPrivateTrial journal and direct asset denials and host-lifecycle.test.ts “private trial” registration order |
| 3.2 | Run the solo specs “edit and undo” in light and dark with keyboard, long labels and a render crash, compare visible title to List after restart |
| 4.1 | Run the share specs “join during apply” with separate browser identities and compare member entry bytes, direct links and owner inventory |

## E2E tests

Under apps/web/e2e/tests/auth use chat-plugin-solo.spec.ts (003.2) and chat-plugin-share.spec.ts (004.1) in auth and their mobile- counterparts in mobile-chrome. Use isolated accounts and real server readback. Require coordinator review of actual screenshots for both layouts. Static drawings cannot establish visual quality.

## Work orders

- [x] [Task 01 · Typed live status](task-01-status.md)
- [x] [Task 02 · Task and session summaries](task-02-summaries.md)
- [x] [Task 03 · Recipe checker](task-03-compiler.md)
- [x] [Task 04 · Create, check and list from chat](task-04-drafts.md)
- [x] [Task 05 · Private trial and recovery](task-05-selection.md)
- [x] [Task 06 · Apply and undo the first card](task-06-solo.md)
- [ ] [Task 07 · Approve one workspace version](task-07-share.md)
- [x] [Task 08 · Upgrade the journal and remove a card](task-08-remove.md)
- [x] [Task 09 · Several cards on Home](task-09-several.md)

## Verification results

Tasks 08 and 09 are complete; their journal, removal, multiple-card, browser,
and visual evidence is recorded in [Task 08](task-08-remove.md#results) and
[Task 09](task-09-several.md#results). Task 07 remains pending.

## Risks

A private URL can still leak through a generic loader or chat transcript. The pinned compiler can diverge from SDK author CI. Neither typed props nor rollback contain hostile native code.

## Open questions

Decided on 30 Dec 2026: the answers below are approved.

1. **Who can author?** Start with a trusted install administrator who manages the workspace. Allow the same human to approve sharing. Require sign-in wherever single-user identity cannot be proved.
2. **What is included by default?** Include only the viewer's existing selected status and Open chat with trusted authoring. Require explicit human approval for any expanded access.
3. **Which compiler runs?** Decided: the pinned stable native TypeScript 7.1.2, downloaded and verified on first use. Check is unavailable on unsupported platforms.
