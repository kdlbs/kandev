---
id: '01-respect-reduced-motion'
title: Respect reduced motion in onboarding
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-FIRST-RUN-DIALOG-002
acceptance_criteria:
  - AC-UI-FIRST-RUN-DIALOG-002.1
  - AC-UI-FIRST-RUN-DIALOG-002.2
system_design:
  - ../../specs/ui/system-design/first-run-dialog-availability.md
---

# Task 01. Respect reduced motion in onboarding

## Summary

Make the first-run tour honor the operating system motion preference. The
current tour inherits the shared dialog's 95% scale keyframes, and the step
indicator and disclosure chevron apply spatial transitions unconditionally.

## In scope

- Apply the reduced-motion neutral-scale override to the tour instance for
  both Radix dialog states. Keep the existing opacity fade.
- Use motion-safe transitions for progress-dot width and the agent disclosure
  chevron. Preserve the cues that show progress and expansion.
- Add a browser regression and reuse the responsive tour test for phone and
  touch-tablet coverage.

## Out of scope

- Other dialogs, Office workspace setup, status indicators, layout and size
  changes, new preferences, and changes to existing profile or tour state.

## Acceptance

1. With reduced motion enabled before Home loads, the AI Agents dialog opens
   and closes at its final scale. With normal motion enabled, the existing
   zoom behavior still works.
2. Next, Back, Skip, and agent disclosure remain usable with reduced motion.
   The current indicator and expansion cues update without spatial transition.
3. Phone Home stays available without setting the completion marker. At 768px
   with a coarse pointer, the existing tour remains accessible.

## ASCII UI preview

UI-01. Desktop and tablet first-run tour with reduced motion.

```text
          [ AI Agents ]          fixed header
          [ Agent row      v ]   existing scroll body
                === o o o        direct progress update
          [Skip]      [Next]     fixed footer
```

The panel uses opacity only during entry and exit. On phones, Home shows the
existing task overview without the tour. See [both views in the plan](plan.md#ascii-ui-preview).

## Verification

Use the existing test fixture's onboarding reset pattern to open the dialog.
Emulate reduced motion before navigation. Register an `animationstart` listener
before first paint and inspect the dialog's computed scale or resolved keyframes
while the animation exists. Verify dismissal when narrowing the viewport,
then return to desktop width and use Skip. These transitions can remove the
portal immediately. Avoid timer sleeps or a final-frame assertion. Confirm the scale check fails on the existing
build before changing production code. Then confirm actual final visual state
for Next, Back, and expanding an agent. Inspect the active CSS transitions for
the progress dots and the chevron without asserting specific class names.

Run sequentially from the repository root. The first command builds the branch.
The second command reuses those artifacts.

```sh
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/onboarding-agent-setup.spec.ts --grep 'respects motion preferences in the first-run tour'
pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/office/mobile-onboarding-dialog.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

Capture desktop and coarse-pointer tablet screenshots through the existing
`prCapture` fixture or the isolated browser. Compare the rendered structure
with UI-01 and confirm phone suppression through the existing mobile test.

## Files likely touched

- `apps/web/components/onboarding-dialog.tsx`
- `apps/web/components/onboarding/step-agents.tsx`
- `apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts`
- `apps/web/e2e/tests/office/mobile-onboarding-dialog.spec.ts`

## Dependencies

None.

## Risks

Media-query rule order may differ between development and the production Vite
bundle. The managed browser test exercises the compiled stylesheet. Inspect
PR #5576 before rebasing because it also modifies onboarding code.

## Results

The red Chromium test measured `0.95474` and expected `1` under reduced motion.
The original exit check observed no animation event on a viewport-triggered
removal. The final case verifies the visible dismissal and reopen behavior.

The scoped green run rebuilt the frontend, then ran the following commands
from `apps/web` with a loopback-only browser and backend. `QA_E2E_CONFIG`
imported the repository configuration and omitted global setup for unrelated
fixtures. The standard per-test application and repository fixtures ran.

```sh
pnpm run build:e2e
./node_modules/.bin/playwright test --config "$QA_E2E_CONFIG" --workers=1 --reporter=list --project chromium e2e/tests/settings/onboarding-agent-setup.spec.ts --grep 'respects motion preferences in the first-run tour'
./node_modules/.bin/playwright test --config "$QA_E2E_CONFIG" --workers=1 --reporter=list --project mobile-chrome e2e/tests/office/mobile-onboarding-dialog.spec.ts
```

The build passed. Both Chromium cases passed, and the Pixel 5 resize case
passed. Catalog validation checked 477 decisions and 2197 specifications.
`python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.
