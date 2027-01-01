---
id: "01-name-mobile-send"
title: "Name the mobile Send button"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPOSER-SEND-A11Y-001
acceptance_criteria:
  - AC-UI-COMPOSER-SEND-A11Y-001.1
  - AC-UI-COMPOSER-SEND-A11Y-001.2
system_design:
  - ../../specs/ui/system-design/composer-send-accessibility.md
---

# Task 01. Name the Mobile Send Button

## Summary

Name the mobile chat composer's existing native submit button for its
current action. Preserve its draft submission and focus behavior.

## In scope

- Extend the existing mobile submit target and focus-after-send cases.
- Attach the existing localized action name to the native button in the
  mobile presentation. Queue takes precedence when plan mode is also active.

## Out of scope

Other composer controls, desktop shortcuts, touch layout, and delivery or
queue behavior.

## Acceptance

- With a draft in a mobile task chat, the enabled native button exposes
  “Send,” “Queue message,” or “Request plan changes” for its current action.
- Tapping that button submits the draft once and retains composer focus.

## ASCII UI preview

UI-01. Mobile task Chat, with a draft. See the [plan](plan.md#ascii-ui-preview).

```text
| Draft text                       |
| [Composer controls]          [^] |
  [^] native button name
  Current   (empty)
  Proposed  Send [ordinary action]
```

The queue and plan action variants use the same button position and name
their corresponding actions.

## Verification

Run the component test before and after the edit. The pre-change
named-button assertions must fail. Run the targeted mobile browser case
after the edit to prove the touch result.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/chat-submit-touch.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-composer-focus-after-send.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/chat-input-toolbar-primitives.tsx`
- `apps/web/components/task/chat/chat-submit-touch.test.tsx`
- `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts`

## Dependencies

None.

## Risks

Use an accessible name on the actual mobile button. Its desktop shortcut
tooltip does not provide identification on mobile.

## Parallelism

Sequential.

## Inputs

- [Requirement](../../specs/ui/requirements/composer-send-accessibility.md)
- [System design](../../specs/ui/system-design/composer-send-accessibility.md)

## Results

- RED and GREEN ran `pnpm exec vitest run components/task/chat/chat-submit-touch.test.tsx`
  from `apps/web`. Before the edit, four action-name cases failed and the
  existing readiness case passed. After the edit, all five cases passed.
- `pnpm --filter @kandev/web run build:e2e` passed from `apps`.
- The mobile browser run passed with one test, no retries, and 10.2 seconds
  of total run time. The scoped config reused `mobile-chrome`, the normal
  worker fixtures, and backend fixtures prepared separately by the scope.
  With the scoped config and output folders set, the runner used:

  ```bash
  CAPTURE_PR_ASSETS=true ./node_modules/.bin/playwright test \
    --config "$QA_E2E_CONFIG" --workers=1 --reporter=list \
    --output "$QA_OUTPUT_DIR" --project=mobile-chrome \
    tests/chat/mobile-composer-focus-after-send.spec.ts
  ```

- The mobile browser run captured `mobile-composer-focus-after-send--mobile-send.png`.
- Specification lint, specification catalog validation, PR documentation
  coverage preflight, and `git diff --check` passed.
