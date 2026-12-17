---
created: 2026-12-15
status: implemented
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
legacy_specs: []
---

# Chat PR status colors

## Overview

Help readers scan a stack of PR cards. Deliver the icon and label accents together because they share the same metadata and browser checks.

## Scope

### In scope

Color existing user and assistant chat cards on desktop and phone, including replay.

### Out of scope

Inline Markdown styling, new provider requests, association changes and a full review summary.

## Technical approach

In apps/web/components/task/chat/messages/chat-pr-cards.tsx, project getPRStatusColor from the individual task PR into ChatPrCard. Pass it to PRStatusGlyph and apply terminal state and checks accents per the [design](../../specs/integrations/system-design/chat-pr-links.md#card-status-colors). Reuse the existing localized labels and single anchor.

## ASCII UI preview

### UI-01 Chat message with multiple PRs

Shared desktop and phone layout for AC-INTEGRATIONS-CHAT-PR-001.3 and AC-INTEGRATIONS-CHAT-PR-001.4.

```text
[PR] kdlbs/kandev #5830 [Merged]
     Expose workspace controls
[PR] org/repo     #42   [Open]  * Checks running
     Improve search
[PR] org/repo     #43
```

Each row is one link scrolling with the message. Keep the title below the identity and wrap labels on phones. The first icon and badge use purple. The second icon follows task status and the asterisk represents a yellow dot. The last icon stays neutral during lookup or failure. Examples and spacing are illustrative.

## Tests

Extend chat-pr-cards.test.tsx under the same directory. For .3 extend the authorized identity, provider lookup and lookup failure cases with per-card colors, including blue awaiting review and purple merged. For .4 extend the authorized join case with pending, success and failure updates, retaining checks text and checking its absence for provider-only data.

## E2E tests

Extend verifyChatPrCards in apps/web/e2e/tests/chat/chat-pr-cards-helpers.ts for .3 and .4. Check rendered accents, fallback, live and replayed cards, keyboard or touch activation and phone wrapping in chat-pr-cards.spec.ts (chromium) and mobile-chat-pr-cards.spec.ts (mobile-chrome). Inspect UI-01 in both themes.

## Work orders

- [x] [Color chat cards](task-01-color-cards.md)

## Verification results

Implemented the shared task PR palette, provider-only terminal fallback and
independent checks accents. Focused unit coverage includes neutral, awaiting
review, ready, merged, closed, live checks transitions, terminal priority, CI
corner preservation and access-scope invalidation.

- `(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/chat-pr-cards.test.tsx)`: 27 passed.
- Broader chat and PR icon suites: 77 files, 898 tests passed.
- `(cd apps/web && pnpm run typecheck)`: passed.
- `(cd apps/web && pnpm run build)`: production build passed.
- Changed-file Oxlint with `--deny-warnings` and Prettier check: passed.
- `(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/chat-pr-cards.spec.ts)`: 1 passed.
- `(cd apps/web && pnpm e2e:run --host --shards 1 --no-build --project mobile-chrome tests/chat/mobile-chat-pr-cards.spec.ts)`: 1 passed.
- Both themes and accent contracts were asserted in each E2E project. Desktop and phone checks compare the rendered badge foreground colors across themes, including luminance and hue differences. A `CAPTURE_PR_ASSETS` desktop capture of UI-01 was inspected in light and dark themes; accents, neutral fallback and text wrapping matched the preview.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all`: passed.
- The implementation matches the shared requirements and design, so the draft requirement was promoted to `active`, the draft design to `current`, and this plan to `implemented`.

## Risks

CI may disagree with the final PR outcome. Keep the checks accent distinct from the lifecycle badge.
