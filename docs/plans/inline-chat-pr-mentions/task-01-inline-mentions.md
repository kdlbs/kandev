---
id: "01-inline-mentions"
title: "Keep chat stable with inline PR mentions"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-001.1
  - AC-INTEGRATIONS-CHAT-PR-001.2
  - AC-INTEGRATIONS-CHAT-PR-001.3
  - AC-INTEGRATIONS-CHAT-PR-001.4
  - AC-INTEGRATIONS-CHAT-PR-001.5
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---

# Inline PR mentions

## Summary

Reproduce the delayed layout shift, then replace trailing cards with inline mentions and portalled details.

## In scope

Both prose renderers, scoped metadata reuse, localized details and desktop and phone regression tests.

## Out of scope

Backend changes, scroll anchoring workarounds and new providers.

## Acceptance

1. Each eligible link renders in place without a footer. Keep original destinations and descriptive prose (.1).
2. Desktop and touch expose accessible details with current colors and safe fallback (.2 through .4).
3. Pass the delayed response and live update measurements in both reading positions (.5).

## ASCII UI preview

### UI-01 Desktop chat, before and after lookup

```text
Before lookup   [o #5908] is open for review.
After lookup    [* #5908] is open for review.

Hover or focus  +-----------------------------------+
                | kdlbs/kandev #5908                |
                | Slow the Tasks counter pulse      |
                | Open    Checks running            |
                +-----------------------------------+
```

The two lines show successive states of one sentence. The symbols represent a neutral then colored PR glyph in the same slot. Click opens the original destination. The tooltip floats over the scrolling transcript.

### UI-02 Touch chat, after tapping the chip

```text
[* #5908] is open for review.
Both checks passed on retry.

+--------------------------------+
| kdlbs/kandev #5908     [Close] |
| Slow the Tasks counter pulse   |
| Open    Checks running         |
| [Open on GitHub]               |
+--------------------------------+
```

The sheet overlays the transcript. Only long details scroll inside it. In both views the fixed inline geometry, number and absence of a footer are required. Wording and spacing are illustrative. Missing metadata leaves identity and navigation available. Both views cover AC-INTEGRATIONS-CHAT-PR-001.1 through .5.

Compare both views with the [combined preview](plan.md#ascii-ui-preview).

## Verification

From the repository root run the [mapped scenarios](plan.md#e2e-tests).

```sh
make install-web
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/chat-pr-cards.spec.ts tests/chat/task-pr-observations.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-chat-pr-cards.spec.ts tests/chat/mobile-task-pr-observations.spec.ts)
```

## Files likely touched

Under apps/web/components/task/chat/messages, update user-message-body.tsx, agent-message-content.tsx, chat-pr-cards.tsx, chat-pr-links.ts and chat-pr-cards.test.tsx. Compose with agent-task-reference-components.tsx and prompt-mention-components.tsx. Update apps/web/e2e/tests/chat/chat-pr-cards-helpers.ts, task-pr-observations-helpers.ts and the four specs above. Use apps/web/src/locales for any new labels.

## Dependencies

Existing chat-pr-card-lookup.ts, PRStatusGlyph, Markdown component cache, Tooltip and Drawer. No prior work order.

## Risks

Avoid nested links, stale metadata across workspace changes and loss of URL fragments. Keep the chip small without shrinking the drawer actions.

## Parallelism

Sequential.

## Inputs

[Requirements](../../specs/integrations/requirements/chat-pr-links.md) and [design](../../specs/integrations/system-design/chat-pr-links.md).

## Resume

Work order complete. Reuse the commands above for regression checks.

## Results

Implemented ChatPrMarkdown for visible user and assistant prose. The existing
metadata join now feeds repeated inline references through context. Portal
content carries the title, localized state and checks. The neutral icon and
number stay in place while metadata loads or fails.

The initial four role and loading assertions failed against the footer.
The updated chat suite passed 813 tests across 75 files, including 29 PR
mention cases. Type checking, i18n checks, Prettier and changed-file Oxlint
passed. The managed host build passed. Both chat PR and observation flows
passed on Chromium and mobile Chrome, reusing that build with --no-build
for subsequent runs.

UI-01 and UI-02 were inspected in browser captures. The status details open
outside the transcript. The delayed long title left the chip dimensions,
message height, following text and scroll offset unchanged both at the
bottom and 120 pixels above it on replay. The icon and number centers
aligned within one CSS pixel. The tests also exercised keyboard activation,
touch navigation, live state changes, theme colors and unlinking.

### Review remediation

Kept the message mention provider and Markdown subtree mounted for both empty
and non-empty reference lists, so an existing prose link keeps focus when the
first PR mention appears; added a regression test and retained the no-store
fallback. Raised the phone and coarse-pointer trigger to a 44px minimum hit
height while preserving the chip, and added a mobile bounding-box assertion.
Desktop keyboard coverage now reaches the mention with sequential Tab input
before checking details and activating with Enter. Added `make install-web` to
the verification block.

Focused chat suite passed 814 tests across 75 files. Type checking, i18n
checks, Prettier and changed-file Oxlint passed. Desktop Chromium chat PR and
task-observation flows passed, as did the mobile Chrome chat PR and
task-observation flows.
