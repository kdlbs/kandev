---
id: "08-compact-actions"
specification_version: 1
title: "Draw phone actions at compact size"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-005
acceptance_criteria:
  - AC-UI-MOBILE-TASK-NAVIGATION-005.1
system_design:
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 08: Draw phone actions at compact size

## Summary

Approve, Deny, Open diff, New session and the clarification actions stop drawing 44px boxes. Tap targets stay 44px.

## In scope

- Face size and resting fill of the named actions.

## Out of scope

- Desktop sizes, dialog footers, menu rows and option cards.

## Acceptance

- faces at most 36px and targets at least 44px.

## UI mocks

View `ui-05` in `mocks.html`: 36px painted faces inside 44px tap areas (AC 005.1).

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/task/chat/messages/permission-action-row.tsx", "apps/web/components/task/chat/turn-changed-files-card.tsx", "apps/web/components/task/mobile/mobile-sessions-section.tsx", "apps/web/components/task/chat/clarification-overlay-header.tsx", "apps/web/components/task/chat/clarification-overlay-parts.tsx", "apps/web/e2e/tests/chat/mobile-permission-offered-choices.spec.ts", "apps/web/e2e/tests/git/mobile-turn-changed-files.spec.ts", "apps/web/e2e/tests/session/mobile-session-context.spec.ts", "apps/web/e2e/tests/chat/mobile-clarification.spec.ts"], "scenarios": [{"id": "faces", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-005.1"], "owner": "08-compact-actions", "setup": "a phone task with a permission request, a changed-files card, the session list and a pending question", "action": "measure each named action's painted face and hit area", "expected": "faces at most 36px and targets at least 44px", "check": "extend the four listed phone specs", "surfaces": ["phone/chat"]}]}
```

## Verification

- faces (AC-UI-MOBILE-TASK-NAVIGATION-005.1): a phone task with a permission request, a changed-files card, the session list and a pending question; measure each named action's painted face and hit area; expect faces at most 36px and targets at least 44px. Check: extend the four listed phone specs.

```bash
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-permission-offered-choices.spec.ts tests/git/mobile-turn-changed-files.spec.ts tests/session/mobile-session-context.spec.ts tests/chat/mobile-clarification.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/messages/permission-action-row.tsx`
- `apps/web/components/task/chat/turn-changed-files-card.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.tsx`
- `apps/web/components/task/chat/clarification-overlay-header.tsx`
- `apps/web/components/task/chat/clarification-overlay-parts.tsx`
- `apps/web/e2e/tests/chat/mobile-permission-offered-choices.spec.ts`
- `apps/web/e2e/tests/git/mobile-turn-changed-files.spec.ts`
- `apps/web/e2e/tests/session/mobile-session-context.spec.ts`
- `apps/web/e2e/tests/chat/mobile-clarification.spec.ts`

## Dependencies

None.

## Risks

- Existing phone specs may assert 44px element boxes; assert the hit area, not the painted face.

## Parallelism

`sequential`

## Inputs

- `.agents/skills/mobile-parity/references/control-sizing.md`.

## Results

Completed. Mobile Chrome E2E measured action hit areas separately from their painted faces for permission choices, New session, changed-file actions, and clarification controls. Targeted 320px/393px light and dark screenshots were reviewed.
