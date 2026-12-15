---
id: "01-color-cards"
title: "Color chat PR cards"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-001.3
  - AC-INTEGRATIONS-CHAT-PR-001.4
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---

# Color chat PR cards

## Summary

Extend existing tests first, then apply the shared PR palette to each chat card.

## In scope

Task and provider metadata, reactive status colors and desktop and phone evidence.

## Out of scope

Provider API, task linking, polling and changes to message prose.

## Acceptance

1. Match the task icon per PR, color merged and closed badges even on provider-only cards, and leave missing status neutral (.3).
2. Keep localized labels readable and show independent running, passing and failing accents only with known checks (.4).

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

Compare against the [plan preview](plan.md#ascii-ui-preview) in light and dark themes.

## Verification

```sh
make install-web
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/chat-pr-cards.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/chat-pr-cards.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-chat-pr-cards.spec.ts)
```

## Files likely touched

- apps/web/components/task/chat/messages/chat-pr-cards.tsx
- apps/web/components/task/chat/messages/chat-pr-cards.test.tsx
- apps/web/e2e/tests/chat/chat-pr-cards-helpers.ts
- apps/web/e2e/tests/chat/{mobile-,}chat-pr-cards.spec.ts

## Dependencies

Existing getPRStatusColor, PRStatusGlyph and CHANGE_REQUEST_STATUS_COLORS. No prerequisite work orders.

## Risks

Avoid stale color after access changes. Check neutral fallback and terminal priority with old checks.

## Parallelism

Sequential.

## Inputs

[Requirements](../../specs/integrations/requirements/chat-pr-links.md), [design](../../specs/integrations/system-design/chat-pr-links.md#card-status-colors) and [coverage](plan.md#tests).

## Resume

Start with the existing card tests and inspect the current diff.

## Results

Status: done.

- `apps/web/components/task/chat/messages/chat-pr-cards.tsx` now projects
  `getPRStatusColor` from the matching TaskPR, keeps provider-only open and
  unknown cards neutral, colors provider-only merged and closed cards, and adds
  independent checks accents plus readable terminal badge backgrounds.
- `chat-pr-cards.test.tsx` covers neutral lookup failure, awaiting-review blue,
  ready green, pending, passed, failed and unstable checks, live updates,
  terminal priority over old checks, CI corners and access-scope invalidation.
- Desktop and mobile E2E helpers assert provider fallback, live and replayed
  colors, keyboard or touch activation and phone wrapping. Both themes compare
  the rendered merged and closed badge foreground colors, including luminance
  and hue differences. A desktop UI-01 capture was inspected in light and dark
  themes.

Verification:

- Focused Vitest: 27 passed.
- Broader chat and PR icon suites: 77 files, 898 tests passed.
- Web typecheck and production build passed.
- Changed-file Oxlint with `--deny-warnings` and Prettier check passed.
- Desktop Chromium E2E: 1 passed.
- Mobile Chrome E2E: 1 passed.
- Documentation validation and specification lint passed.
- Review remediation added `make install-web` to the verification block.
