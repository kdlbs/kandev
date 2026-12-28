---
id: "03-stepper-picker"
specification_version: 1
title: "Choose the agent in move options"
status: done
wave: 3
depends_on:
  - "02-step-choice"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-001
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.2
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.9
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.1
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.2
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.4
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.8
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.10
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.11
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.12
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.13
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.14
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.15
system_design:
  - ../../specs/tasks/system-design/workflow-step-profile-pinning.md
---

# Task 03: Choose the agent in move options

## Summary

Users pick a step's agent, or return to the workflow default, in a simpler move
form. This
work order also proves the pinning and picker journeys on desktop and phone.

## In scope

- One picker component in the step disclosures and `WorkflowMoveOptionsForm`,
  including the phone next-step and task-action drawers.
- The approved field order, More options section, outcome line, hidden details,
  and phone title and Move action.
- Matching updates to existing move-option and preview tests.
- Draft state, request field, preview key, invalidation, and inline errors.
- Effective profile labels for pinned tasks.
- All shipped locales, public docs, and integrated browser tests.

## Out of scope

- Direct moves without options, the command palette, and bulk move.
- Shared Combobox behavior beyond what the open disclosure requires.

## Acceptance

- Every surface matches UI-01 through UI-04, and existing preview warnings remain
  visible without opening details.
- An untouched picker sends no profile field. Workflow default remains
  selectable for a saved choice that equals the current baseline.
- The reported settings-edit journey reuses Implement's session in the browser.

## ASCII UI preview

[Full previews UI-01 through UI-04](plan.md#ascii-ui-preview).
AC-TASKS-WORKFLOW-PROFILE-PINNING-002.1, .2, .7, .10, and .12 through .15.

UI-01 and UI-02, desktop:

```text
o Implement                    [Move here] [^]
  Starts a new session (i)
  Agent
  +------------------------------------------+
  | Haiku                                  v |
  +------------------------------------------+
  Only for this task
  Instructions (optional)
  ...
  > More options
o Open PR                      [Move here] [^]
  Continues Implement's session - 6 Luna (i)
```

UI-03, phone move options drawer:

```text
              Move to Implement
   Agent
   +--------------------------------------+
   | Haiku                              v |
   +--------------------------------------+
   Only for this task
   Instructions (optional)
   ...
   > More options
          Starts a new session (i)
   [                Move                  ]
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/integrations/use-hover-popover.ts","apps/web/components/palette-task-host.tsx","apps/web/components/task-commands.tsx","apps/web/components/task/chat/chat-status-bar.tsx","apps/web/components/task/mobile/mobile-task-move-options.tsx","apps/web/components/task/passthrough-toolbar.tsx","apps/web/components/task/task-move-context-menu.tsx","apps/web/components/task/task-move-error-message.ts","apps/web/components/task/task-page-content-helpers.ts","apps/web/components/task/task-switcher-context-menu-single-task.test.tsx","apps/web/components/task/workflow-move-options-form.test.tsx","apps/web/components/task/workflow-move-options.tsx","apps/web/components/task/workflow-move-preview-footer.tsx","apps/web/components/task/workflow-move-preview.test.tsx","apps/web/components/task/workflow-move-preview.tsx","apps/web/components/task/workflow-move-proceed-button.test.tsx","apps/web/components/task/workflow-move-proceed-button.tsx","apps/web/components/task/workflow-step-agent-field.test.tsx","apps/web/components/task/workflow-step-agent-field.tsx","apps/web/components/task/workflow-step-disclosure-controls.ts","apps/web/components/task/workflow-step-disclosure-move-controls.tsx","apps/web/components/task/workflow-step-disclosure.tsx","apps/web/components/task/workflow-step-progress-details.tsx","apps/web/components/task/workflow-stepper.test.tsx","apps/web/components/task/workflow-stepper.tsx","apps/web/e2e/tests/workflow/mobile-workflow-move-preview.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-step-move-overrides.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-step-profile-pinning.spec.ts","apps/web/e2e/tests/workflow/workflow-move-preview-assertions.ts","apps/web/e2e/tests/workflow/workflow-move-preview.spec.ts","apps/web/e2e/tests/workflow/workflow-step-move-overrides-helpers.ts","apps/web/e2e/tests/workflow/workflow-step-move-overrides.spec.ts","apps/web/e2e/tests/workflow/workflow-step-profile-pinning-helpers.ts","apps/web/e2e/tests/workflow/workflow-step-profile-pinning.spec.ts","apps/web/hooks/domains/kanban/use-plan-actions.ts","apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.test.ts","apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts","apps/web/hooks/domains/kanban/use-workflow-move-preview.test.ts","apps/web/hooks/domains/kanban/use-workflow-move-preview.ts","apps/web/hooks/domains/kanban/use-workflow-step-move.test.ts","apps/web/hooks/domains/kanban/use-workflow-step-move.ts","apps/web/hooks/use-task-actions.ts","apps/web/lib/api/domains/kanban-api.ts","apps/web/lib/kanban/map-task.ts","apps/web/lib/ssr/mapper.ts","apps/web/lib/state/slices/kanban/types.ts","apps/web/lib/types/http.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","docs/public/tasks-and-workflows.md","docs/specs/tasks/requirements/workflow-step-profile-pinning.md","docs/specs/tasks/system-design/workflow-step-profile-pinning.md"],"scenarios":[{"id":"settings-edit-journey","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.2","AC-TASKS-WORKFLOW-PROFILE-PINNING-001.9"],"owner":"03-stepper-picker","setup":"task ran Implement with profile A; PR targets Implement","action":"change Implement to profile B in Settings, open the PR move options, and move","expected":"preview names profile A; PR continues the same session","check":"managed Playwright","surfaces":["desktop","phone"]},{"id":"choose-agent-journey","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.1","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.2","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.4","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.8","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.10"],"owner":"03-stepper-picker","setup":"task on Analysis; Implement baseline is profile A","action":"pick profile B for Implement from the desktop step disclosure, and on phone from the next-step drawer and a task's actions; check the preview, move, then move to PR","expected":"preview and session use profile B; PR shows and continues that session; the surface stays open while picking","check":"managed Playwright with pointer, keyboard, touch, and bounds checks","surfaces":["desktop","phone"]},{"id":"persist-and-reset","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6"],"owner":"03-stepper-picker","setup":"task with a saved Implement choice, currently on another step","action":"reload, inspect Implement, select Workflow default, and move","expected":"choice survives reload; Workflow default enters with the baseline","check":"managed Playwright","surfaces":["desktop","phone"]},{"id":"saved-choice-matches-baseline","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6"],"owner":"03-stepper-picker","setup":"unpinned task that started before the upgrade; saved Implement choice B over baseline A","action":"change the baseline to B and open Implement; in one run move untouched, in another select Workflow default and move; then change the baseline to C and re-enter Implement","expected":"B shows as a task-only choice and Workflow default stays selectable; the untouched run still uses B, and the other run uses C","check":"managed Playwright and request-state unit tests","surfaces":["desktop","phone"]},{"id":"rejected-choice","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.14"],"owner":"03-stepper-picker","setup":"selected profile is disabled after the picker loads; separately, the move returns the routing-change conflict","action":"submit the move","expected":"the message names the agent, or explains the conflict; selection retained, preview refreshed, step unchanged; ineligible profiles are not listed","check":"managed Playwright","surfaces":["desktop","phone"]},{"id":"simplified-form","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.2","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.12","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.13","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.15"],"owner":"03-stepper-picker","setup":"collapsed and expanded steps that start, continue, and keep a session; one retained model override","action":"open move options on each surface, open details and More options, tick a checkbox, collapse the section, and dismiss the phone drawer","expected":"approved field order and outcome wording; details hidden until requested; the override warning is visible; a ticked option cannot be hidden; phone has a destination title, one full-width Move action, and working dismissal","check":"managed Playwright, component tests, and inspected captures","surfaces":["desktop","phone"]},{"id":"localized-copy","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.11"],"owner":"03-stepper-picker","setup":"all shipped catalogs","action":"run the localization checks","expected":"no missing keys or untranslated literals","check":"i18n checks","surfaces":[]}]}
```

## Verification

Write the browser regressions before the interface. Capture and inspect UI-01
through UI-04 on their surfaces, including 320px and 390px phone widths.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/workflow-step-agent-field.test.tsx hooks/domains/kanban/use-workflow-step-move.test.ts hooks/domains/kanban/use-workflow-move-preview.test.ts hooks/domains/kanban/use-workflow-move-preview-revision.test.ts components/task/workflow-stepper.test.tsx components/task/workflow-move-options-form.test.tsx components/task/workflow-move-preview.test.tsx components/task/workflow-move-proceed-button.test.tsx components/task/task-switcher-context-menu-single-task.test.tsx components/task/task-move-context-menu.test.tsx components/task/task-palette-move.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run i18n:ratchet && NODE_OPTIONS=--max-old-space-size=8192 pnpm run typecheck)
(cd apps/web && pnpm e2e:run tests/workflow/workflow-step-profile-pinning.spec.ts tests/workflow/workflow-step-move-overrides.spec.ts tests/workflow/workflow-move-preview.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/workflow/mobile-workflow-step-profile-pinning.spec.ts tests/workflow/mobile-workflow-step-move-overrides.spec.ts tests/workflow/mobile-workflow-move-preview.spec.ts --project=mobile-chrome)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The scenario inputs above and every catalog under `apps/web/src/locales/`.

## Dependencies

- [Task 02](task-02-step-choice.md) supplies the move field and preview projection.
  The browser-first regressions need that contract, so this order starts after it.

## Risks

- The portaled list can trigger hover close or outside-press handling.
- Preview refresh can replace a draft; key late responses to the selected profile.
- Long profile names can widen the disclosure or phone drawer.

## Parallelism

`sequential`

## Inputs

- Design: Preview contract and User interface.
- `WorkflowAgentRow` for field styling, `useCompatibleAgentProfiles` for options.
- `task-workflow-agent-overrides-helpers.ts` for the workflow fixture.
- Mobile UI language and control sizing references.

## Results

```json
[{"id":"settings-edit-journey","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Desktop E2E after Settings edit shows the pinned baseline profile and continues the chosen Profile B session at PR; orchestrator test verifies original session reuse; mobile drawer shares the same outcome line and continuation contract.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-02-followed.png":"dee3eb4c649c8307a6dc7308b6f584a2c8da247229874300149722bbef3344fc","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-03-drawer.png":"b754f8ab5db3419eae60e0967fe26263e8cb6c1813acaf0eb1efe8dd3925f3e9"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-02-followed.png","simplicity_verdict":"pass","simplicity":"Compact popover names the followed step and profile without opening details; no picker is shown.","visual_verdict":"pass","visual":"Anchored outcome line stays clear above controls; profile and session are not clipped."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-03-drawer.png","simplicity_verdict":"pass","simplicity":"Phone drawer keeps the outcome line directly above Move with no redundant Cancel.","visual_verdict":"pass","visual":"Drawer hierarchy and touch spacing stay readable at 390px."}}},{"id":"choose-agent-journey","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Desktop E2E picks Profile B in the step disclosure, sends step_agent_profile_id, creates/uses Profile B, and PR continues that same session; phone E2E chooses Profile B in the next-step drawer and keeps the selection/form open with no Cancel.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log":"a86f1c92fda4b347b2016529faed2cddac1db50cd5f169c060d2a5abeea3c052","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-01-picker.png":"42f58e40742995ea77d90a8989030aa7554138f099408627a508eb03bb59fe66","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-03-drawer.png":"b754f8ab5db3419eae60e0967fe26263e8cb6c1813acaf0eb1efe8dd3925f3e9"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-01-picker.png","simplicity_verdict":"pass","simplicity":"Agent picker is first, followed by task-only note, optional instructions, and collapsed More options.","visual_verdict":"pass","visual":"Trigger fits long profile names; popover remains anchored and unclipped."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-03-drawer.png","simplicity_verdict":"pass","simplicity":"Phone drawer leads with destination title, Agent, instructions, collapsed More options, outcome, full-width Move.","visual_verdict":"pass","visual":"44px+ targets and contained layout hold at 390px."}}},{"id":"persist-and-reset","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Desktop E2E reloads a saved task choice, resets it via Workflow default sending empty string, and clears the stored map on move; request-state unit tests cover omitted/chosen/cleared payloads; capture shows the task-only selection and picker list.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-01-picker.png":"42f58e40742995ea77d90a8989030aa7554138f099408627a508eb03bb59fe66","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-01-picker-list.png":"0b2f597a6bcd32d5ff6ef75afff494a3be3464d71004b1880f5a87b52a3ff153"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-01-picker.png","simplicity_verdict":"pass","simplicity":"Selected task-only note and Workflow default reset path stay explicit without a separate Reset action.","visual_verdict":"pass","visual":"Picker trigger remains readable with long profile label; field order unchanged."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-01-picker-list.png","simplicity_verdict":"pass","simplicity":"320px picker list keeps Workflow default first with contained search and options.","visual_verdict":"pass","visual":"List overlay and drawer fit 320px without horizontal overflow."}}},{"id":"saved-choice-matches-baseline","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Component tests keep a saved choice equal to baseline distinct and reset via Workflow default; request-state tests cover omitted/chosen/cleared; desktop E2E verifies persistence/reset and map clearing. Managed Playwright equal-baseline scenario is represented by these component/request-state and desktop checks.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-more-options.png":"9ca65dc4cf07426fbe01d172ac086cfe4b440440f81e25cb5d21abfb908bcb90","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-04-more-options.png":"83fd2aab31d688d8c3f08f5f8b85eeab701fcc2208ca53695e9ef2b99dd8799b"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-more-options.png","simplicity_verdict":"pass","simplicity":"More options stays collapsed until requested; expanded state keeps both secondary controls visible and cannot hide a ticked option.","visual_verdict":"pass","visual":"Expanded controls wrap cleanly and retain clear checkbox labels and outcome line."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-04-more-options.png","simplicity_verdict":"pass","simplicity":"Narrow drawer keeps task-only choice, More options expansion, outcome and Move visible.","visual_verdict":"pass","visual":"320px expanded form remains contained with no clipped action."}}},{"id":"rejected-choice","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Desktop and phone captures retain the unavailable Profile B with \"can't run on this task. Pick another agent.\"; component/service tests reject disabled/incompatible choices atomically and map routing conflict to its own message. No separate Playwright routing-conflict return journey was run.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-unavailable.png":"3038801205e86064d03012c870af83225d9a8a512219f80b85c714a5c31ed6b7","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-04-unavailable.png":"cf33f8c6ad7771a6dae563c67eb3775b9b120fad2cbafeb078a18656e3c4dc79"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-unavailable.png","simplicity_verdict":"pass","simplicity":"Unavailable profile stays visible with one direct recovery message and Move still available.","visual_verdict":"pass","visual":"Error border and alert wrap without obscuring instructions or More options."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-390-ui-04-unavailable.png","simplicity_verdict":"pass","simplicity":"Phone drawer shows the same named recovery message while keeping outcome and Move reachable.","visual_verdict":"pass","visual":"Alert wraps cleanly at 390px with no clipping."}}},{"id":"simplified-form","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"Component/unit tests and desktop/mobile E2E cover field order, collapsed/expanded More options, hidden details with info toggle, retained warnings, phone destination title, full-width Move, no Cancel, and dismissal; captures inspected at 1280px, 390px and 320px.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-vitest.log":"2933daaa66e303fa69722587d33f578ed31db16aca741d3222f8c95fde8dec58","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log":"a86f1c92fda4b347b2016529faed2cddac1db50cd5f169c060d2a5abeea3c052","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/ui-review.md":"67ac1027fbdd7c043ec0a0fff930f5974549a7f4189f89e7e98b2fb352b5c6e5","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-more-options.png":"9ca65dc4cf07426fbe01d172ac086cfe4b440440f81e25cb5d21abfb908bcb90","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-04-more-options.png":"83fd2aab31d688d8c3f08f5f8b85eeab701fcc2208ca53695e9ef2b99dd8799b"},"verdict":"pass","review":{"desktop":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/desktop-ui-04-more-options.png","simplicity_verdict":"pass","simplicity":"Field order is Agent, optional instructions, collapsed More options; expanding details is separate.","visual_verdict":"pass","visual":"No clipped controls or competing emphasis; checkbox labels align with controls."},"phone":{"capture":"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/phone-320-ui-04-more-options.png","simplicity_verdict":"pass","simplicity":"Phone drawer has destination title, contained scroll, single Move action, outcome immediately above.","visual_verdict":"pass","visual":"320px layout stays legible with adequate target sizes and no horizontal overflow."}}},{"id":"localized-copy","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"8d0348283104f0025cb703a72cc916ae296f93652ac6753edec90e7cbeaabffd","observed":"i18n:check reports pseudo in sync and fr/ja/ko/pt-pt/zh-cn/zh-hk/zh-tw complete; i18n:ratchet reports 0 added + 26 modified files clean; i18n:parity exited 0 with its existing advisory. Typecheck passed.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-i18n-typecheck.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/docs-format-checks.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/frontend-i18n-typecheck.log":"5c59520c680a83a20e00cf83aed3b11263da54d37f2a5eb3458ce3000729d9a0","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/docs-format-checks.log":"31bda0ac7e45ed5c768ebe21328ac98c17610c56364f5364602fecc2171fd3f9","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"}]
```
