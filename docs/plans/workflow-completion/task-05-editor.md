---
id: "05-editor"
specification_version: 1
title: "Build the natural-language step editor and explain blocked steps"
status: done
wave: 3
depends_on:
  - 02-conditions
  - 04-commit
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-005
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-005.1
  - AC-TASKS-STEP-AUTHORITY-005.2
  - AC-TASKS-STEP-AUTHORITY-005.3
  - AC-TASKS-STEP-AUTHORITY-005.4
  - AC-TASKS-STEP-AUTHORITY-005.5
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 05 — Build the natural-language step editor and explain blocked steps

## Summary

Rebuild the selected step as editable sentences using the [visual contract](editor-guide.md). Wire boot, WS and the saved workflow through existing editor primitives. Render recovery at task level, localize, update public usage and test draft equality.

## In scope

Build in three passes. First preserve action and draft round trips with tests for every table row in the guide. Then compose the inline panel, phrase menus, phone sheets and five groups using shared controls. Finally exercise conflict repair, permission changes and focus across breakpoints. Update selectors in the workflow settings page object and directly affected specs in this order so existing tests stay runnable. Run the combined managed journeys in 11.

Deliver the common workflow_completion row using 04 condition data. Exercise create, edit, duplicate, boot, kanban WS and reload, including rejected saves. Test recovery client conflicts and wait precedence. 06 and 08 populate and clear the same shape for durable waits. 11 verifies them on both layouts.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-005. Follow mobile parity and i18next guidance for all locales.

## Out of scope

New routing semantics and workflow stages.

## Acceptance

- Match UI-01a–k on both layouts and round-trip all applicable fields without losing unrelated data.
- Preserve keyboard, touch and read-only access. Keep invalid drafts repairable and reset only the policy.
- Show expected and observed state, link and safe action near the task, refresh once without duplicate announcements.

## ASCII UI preview

UI-01 | Step editor | AC-TASKS-STEP-AUTHORITY-005.1, 005.3, 005.4, 005.5

[Implementation guide and 11 paired states](editor-guide.md) · [Desktop](references/overview-desktop.png) · [Phone](references/overview-phone.png)

```text
In Progress [pencil]  Start step                      [...]
Start [automatically v] with [the default agent v]
Instructions                                    Templates
[Implement the requested changes and run the relevant tests.]
When [PR is ready and checks pass v] move to [Review v]
+ Add rule
> Step settings                             Limit 3 tasks

Phone
In Progress [pencil] Start step [...]
Start [automatically v]
with [the default agent v]
Instructions                Templates
[Implement the requested changes ...]
When [PR is ready and checks pass v]
move to [Review v]
+ Add rule
> Step settings         Limit 3 tasks
```

UI-01a shows an example saved rule. Untouched steps keep their actual values. UI-01b–e cover agent, presets, Custom conditions and Add rule. Open a desktop popover or phone sheet from the selected phrase. Done closes Custom conditions. Reset clears only the PR policy. UI-01f–j expose five settings groups. UI-01k keeps a conflict visible and unsaved until repaired. Follow the PNGs and guide for copy, geometry and interaction.

UI-02 | Selected task, near conversation status | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks   [PR #42]   [Check again]
Expected a ready PR. This PR is a draft. [View PR]
Cannot read checks. Ask a maintainer for access. [Retry]
Several PRs match. [Choose linked PR v]
Checking...   [Retry disabled]
Checks passed
```

UI-03 | Phone task recovery | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks
[PR #42]   [Check again]
```

Wrap status above reachable actions. Announce each change once and preserve focus. Check both themes at 1250×910 and 390×844, plus a short phone viewport.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.tsx",
    "apps/web/components/settings/workflow-step-draft-equality.ts",
    "apps/web/components/settings/workflow-step-equality.ts",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/workflow-completion-status.tsx",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/ssr/mapper.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/app/settings/workspace/workflow-duplication.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-tips.md",
    "apps/web/components/settings/workflow-step-equality.test.ts",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/web/components/settings/workflow-card-actions.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.ts",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/lib/types/task-status-summary.ts",
    "apps/web/lib/ui/waiting-reason.tsx",
    "apps/web/lib/api/domains/workflow-completion-api.ts",
    "apps/web/lib/ws/handlers/task-status-summary.ts",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.test.tsx",
    "apps/web/components/settings/workflow-card-actions.test.ts",
    "apps/web/components/task/workflow-completion-status.test.tsx",
    "apps/web/lib/ui/waiting-reason.test.ts",
    "apps/web/lib/api/domains/workflow-completion-api.test.ts",
    "apps/web/lib/ws/handlers/tasks-status-summary.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts",
    "docs/plans/workflow-completion/editor-guide.md",
    "docs/plans/workflow-completion/references/advanced-desktop.png",
    "docs/plans/workflow-completion/references/advanced-phone.png",
    "docs/plans/workflow-completion/references/agent-desktop.png",
    "docs/plans/workflow-completion/references/agent-phone.png",
    "docs/plans/workflow-completion/references/archive-desktop.png",
    "docs/plans/workflow-completion/references/archive-phone.png",
    "docs/plans/workflow-completion/references/board-desktop.png",
    "docs/plans/workflow-completion/references/board-phone.png",
    "docs/plans/workflow-completion/references/completion-desktop.png",
    "docs/plans/workflow-completion/references/completion-phone.png",
    "docs/plans/workflow-completion/references/conflict-desktop.png",
    "docs/plans/workflow-completion/references/conflict-phone.png",
    "docs/plans/workflow-completion/references/custom-desktop.png",
    "docs/plans/workflow-completion/references/custom-phone.png",
    "docs/plans/workflow-completion/references/exit-desktop.png",
    "docs/plans/workflow-completion/references/exit-phone.png",
    "docs/plans/workflow-completion/references/overview-desktop.png",
    "docs/plans/workflow-completion/references/overview-phone.png",
    "docs/plans/workflow-completion/references/rules-desktop.png",
    "docs/plans/workflow-completion/references/rules-phone.png",
    "docs/plans/workflow-completion/references/session-desktop.png",
    "docs/plans/workflow-completion/references/session-phone.png",
    "apps/web/components/settings/workflow-pipeline-editor.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-settings-sections.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-wip-controls.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/settings/workflow-session-config-shared.ts",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-session-target-validation.ts",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.tsx",
    "apps/web/components/settings/workflow-dirty-state.ts",
    "apps/web/components/settings/workflow-pipeline-editor-event-transitions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.test.tsx",
    "apps/web/components/settings/workflow-dirty-state.test.ts",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-session-target-validation.test.ts",
    "apps/web/components/settings/workflow-step-prompt-section.test.tsx",
    "apps/web/components/settings/workflow-step-editor.test.tsx",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/helpers/workflow-completion-fixture.ts",
    "apps/web/e2e/tests/workflow/workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/app/actions/workspaces.test.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.test.ts",
    "apps/web/app/settings/workspace/workflow-duplication.test.ts",
    "apps/web/components/task/workflow-step-disclosure.tsx",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts",
    "apps/web/lib/api/domains/workflow-api.test.ts",
    "apps/web/lib/ssr/mapper.test.ts",
    "apps/web/components/settings/workflow-step-panel-header.tsx",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "docs/public/automation-and-mcp.md",
    "docs/public/workflow-import-export.md",
    "apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts"
  ],
  "scenarios": [
    {
      "id": "editor-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-005.1"
      ],
      "owner": "05-editor",
      "setup": "Editable and read-only steps on desktop and phone",
      "action": "Open the completion phrase, exercise both local choices, each PR preset, independent checks, Back, Done and Reset. Reload and compare the payload after each valid edit.",
      "expected": "Opening a menu never writes. Valid edits autosave. Done only closes. Reset preserves signal timing and routing. No PR options on unrelated or terminal steps except for repair.",
      "check": "Vitest editor-1 plus rendered UI-01a,c,d. Confirm read-only, save failure, retry and persisted state with independent API reads. Verify signal on and off.",
      "surfaces": [
        "desktop/default",
        "desktop/expanded",
        "desktop/invalid",
        "desktop/saved",
        "desktop/readonly",
        "desktop/reset",
        "phone/default",
        "phone/expanded",
        "phone/invalid",
        "phone/saved",
        "phone/readonly",
        "phone/reset",
        "phone/unrelated",
        "phone/conflicting-trigger",
        "desktop/unrelated",
        "desktop/conflicting-trigger",
        "desktop/overview",
        "desktop/completion",
        "desktop/custom",
        "phone/overview",
        "phone/completion",
        "phone/custom"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "editor-2",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-005.2"
      ],
      "owner": "05-editor",
      "setup": "Task waiting for checks with restricted access",
      "action": "Reload, inspect reason, recover access and retry while offline then reconnect",
      "expected": "Show expected and observed state, link and safe action near the task, refresh once without duplicate announcements",
      "check": "Vitest editor-2 and rendered UI-02 and UI-03. Check link selection, stale response, waiting-reason precedence and one live announcement per change.",
      "surfaces": [
        "desktop/blocked",
        "desktop/offline",
        "desktop/checking",
        "desktop/recovered",
        "phone/blocked",
        "phone/offline",
        "phone/checking",
        "phone/recovered"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "editor-routing",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-005.3"
      ],
      "owner": "05-editor",
      "setup": "Reference workflow, prior direct session, named profile and final step",
      "action": "Edit name, color, start, agent, templates and instructions. Expand each settings group. Edit eligible fields, switch steps during debounce, duplicate and reload with stale WS and failed saves.",
      "expected": "Correct step retains draft. Missing targets are repairable. Only final steps show complete on entry. Unrelated fields survive.",
      "check": "Vitest editor-routing and UI-01b,f–j. Compare the full saved payload to the per-field mapping before and after each change.",
      "surfaces": [
        "desktop/agent",
        "desktop/session",
        "desktop/exit",
        "desktop/advanced",
        "desktop/board",
        "desktop/archive",
        "phone/agent",
        "phone/session",
        "phone/exit",
        "phone/advanced",
        "phone/board",
        "phone/archive"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "editor-rules",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-005.4"
      ],
      "owner": "05-editor",
      "setup": "Reference three-move workflow and separate ready policy fixture",
      "action": "Add, cancel, remove and reorder targets. Try a duplicate, mixed exits, closed PR and missing destination. Exercise both repairs.",
      "expected": "Invalid drafts stay visible without writes. Relative targets, non-move actions, unknown fields and signal settings survive.",
      "check": "Vitest editor-rules and UI-01e,k. Count saves before repair and inspect stored actions after reload.",
      "surfaces": [
        "desktop/rules",
        "desktop/conflict",
        "phone/rules",
        "phone/conflict"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "editor-responsive",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-005.5"
      ],
      "owner": "05-editor",
      "setup": "Long localized labels, read-only and editable workflows in both themes",
      "action": "Use Enter, arrow keys, Escape and touch. Resize open menus at 320, 639/640 and 767/768 widths, including a 568×320 short viewport and the 625×455 200%-zoom equivalent, then dismiss.",
      "expected": "Anchored menus become contained sheets with stable selection and focus. No clipping or horizontal overflow; phone targets remain at least 44px high and read-only state never writes.",
      "check": "Run focused Vitest and desktop/phone E2E. Record ARIA menu and checked state, keyboard focus navigation and return, target bounds, screenshots and independent persisted readback.",
      "surfaces": [
        "desktop/localized",
        "desktop/zoom",
        "desktop/short-viewport",
        "phone/localized",
        "phone/zoom",
        "phone/short-viewport"
      ],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Start with the failing case in `apps/web/components/settings/workflow-step-equality.test.ts`. Silent autosave loss or a hidden action on a short phone. Compare independent API readback with reload, resize with a phrase menu open and recover failed saves. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). Use the isolated development instance to exercise each listed state at both sizes with keyboard, touch and screen reader. Record screenshots and focus order.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/settings/workflow-step-equality.test.ts components/settings/workflow-pipeline-editor-step-actions.test.tsx components/settings/workflow-card-actions.test.ts components/task/workflow-completion-status.test.tsx lib/ui/waiting-reason.test.ts lib/api/domains/workflow-completion-api.test.ts lib/ws/handlers/tasks-status-summary.test.ts hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts components/settings/workflow-pipeline-editor-event-transitions.test.tsx components/settings/workflow-pipeline-editor-helpers.test.tsx components/settings/workflow-dirty-state.test.ts components/settings/workflow-session-config-editor.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx components/settings/workflow-session-target-validation.test.ts components/settings/workflow-step-prompt-section.test.tsx components/settings/workflow-step-editor.test.tsx components/settings/workflow-step-rules.test.ts && pnpm run i18n:check && pnpm run lint:i18n && pnpm run typecheck && pnpm run lint)
```

## Files likely touched

- `apps/web/components/settings/workflow-pipeline-editor.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-panels.tsx`
- `apps/web/components/settings/workflow-completion-condition-control.tsx`
- `apps/web/components/settings/workflow-step-rules-editor.tsx`
- `apps/web/components/settings/workflow-step-settings-sections.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-helpers.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-wip-controls.tsx`
- `apps/web/components/settings/workflow-session-config-editor.tsx`
- `apps/web/components/settings/workflow-session-config-rule-card.tsx`
- `apps/web/components/settings/workflow-session-config-shared.ts`
- `apps/web/components/settings/workflow-session-target-surfaces.tsx`
- `apps/web/components/settings/workflow-session-target-validation.ts`
- `apps/web/components/settings/workflow-step-agent-profile-selector.tsx`
- `apps/web/components/settings/workflow-step-prompt-section.tsx`
- `apps/web/components/settings/workflow-dirty-state.ts`
- `apps/web/components/settings/workflow-pipeline-editor-event-transitions.test.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-helpers.test.tsx`
- `apps/web/components/settings/workflow-dirty-state.test.ts`
- `apps/web/components/settings/workflow-session-config-editor.test.tsx`
- `apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx`
- `apps/web/components/settings/workflow-session-target-validation.test.ts`
- `apps/web/components/settings/workflow-step-prompt-section.test.tsx`
- `apps/web/components/settings/workflow-step-editor.test.tsx`
- `apps/web/components/settings/workflow-step-rules.test.ts`
- `apps/web/components/settings/workflow-step-rules.ts`
- `apps/web/hooks/use-responsive-breakpoint.ts`

- `apps/web/components/settings/workflow-pipeline-editor-step-actions.tsx`
- `apps/web/components/settings/workflow-step-draft-equality.ts`
- `apps/web/components/settings/workflow-step-equality.ts`
- `apps/web/components/task/task-state-icon.tsx`
- `apps/web/components/task/workflow-completion-status.tsx`
- `apps/web/lib/api/domains/workflow-api.ts`
- `apps/web/lib/types/backend.ts`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/ssr/mapper.ts`
- `apps/web/lib/ws/handlers/workflows.ts`
- `apps/web/lib/state/slices/kanban/types.ts`
- `apps/web/app/settings/workspace/workflow-duplication.ts`
- `apps/web/src/locales/en/workflows.json`
- `apps/web/src/locales/fr/workflows.json`
- `apps/web/src/locales/ja/workflows.json`
- `apps/web/src/locales/ko/workflows.json`
- `apps/web/src/locales/pseudo/workflows.json`
- `apps/web/src/locales/pt-pt/workflows.json`
- `apps/web/src/locales/zh-cn/workflows.json`
- `apps/web/src/locales/zh-hk/workflows.json`
- `apps/web/src/locales/zh-tw/workflows.json`
- `docs/public/tasks-and-workflows.md`
- `apps/web/components/settings/workflow-step-equality.test.ts`

Use the real saved policy and projected task status from 02 and 04 for rendered readback. Do not rely on a UI-only mock.

- `apps/backend/internal/task/handlers/workflow_completion.go`
- `apps/web/components/settings/workflow-card-actions.ts`
- `apps/web/app/actions/workspaces.ts`
- `apps/web/app/settings/workspace/use-workflow-creation.ts`
- `apps/web/lib/ws/handlers/kanban.ts`
- `apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts`
- `apps/web/components/task/task-chat-panel.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/lib/types/task-status-summary.ts`
- `apps/web/lib/ui/waiting-reason.tsx`
- `apps/web/lib/api/domains/workflow-completion-api.ts`
- `apps/web/lib/ws/handlers/task-status-summary.ts`
- `apps/web/lib/ws/handlers/tasks.ts`
- `apps/web/components/settings/workflow-pipeline-editor-step-actions.test.tsx`
- `apps/web/components/settings/workflow-card-actions.test.ts`
- `apps/web/components/task/workflow-completion-status.test.tsx`
- `apps/web/lib/ui/waiting-reason.test.ts`
- `apps/web/lib/api/domains/workflow-completion-api.test.ts`
- `apps/web/lib/ws/handlers/tasks-status-summary.test.ts`
- `apps/web/hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts`

## Dependencies

02-conditions, 04-commit

## Risks

Silent autosave loss or a hidden action on a short phone. Compare independent API readback with reload, resize with a phrase menu open and recover failed saves.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results







### Attempts — 2026-12-22

- The first managed mobile run was interrupted after four passing tests; log `/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log`, SHA-256 `c9344b2815cd3c62514e551bc61770412df9aba1eca55b8f3788eafd68ad7291`. The next complete run passed 9 of 11 tests; it exposed an obsolete Delete-button locator in the child-completion test and a timeout while reopening the Agent & conversation section in the shared restore helper. The child test now checks the step-actions menu, and the helper verifies each accordion expansion. Both previously failing tests pass in the focused rerun.
- Final managed E2E: desktop 22/22 and mobile 11/11 pass. Focused web checks pass 17 Vitest files and 117 tests, `i18n:check`, `lint:i18n`, `typecheck`, `lint`, `verification_format.py`, and `git diff --check`.
- Visually inspected the available default, completion-menu, custom-condition desktop, blocked-recovery, and short-phone-menu captures in light/dark where available. These representative captures are readable and contained. The per-surface review matrix is still incomplete, so the five scenario attempts below do not close order 05.

```json
[
  {
    "id": "editor-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The first complete mobile suite was interrupted after four passing tests; seven tests were not run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log": "c9344b2815cd3c62514e551bc61770412df9aba1eca55b8f3788eafd68ad7291"
    },
    "verdict": "blocked"
  },
  {
    "id": "editor-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
    "observed": "The focused 17-file suite passed 117 tests and the full desktop/mobile workflow suites passed. Inspected desktop/default, desktop/overview, desktop/completion, desktop/custom, phone/default, phone/overview and phone/completion captures. Remaining editor-1 states are listed in Resume.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log": "cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log": "3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log": "d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png": "495ca231243ba43b82ef2c9c0e820240c5222b097bdbbf58a9b198e85c400d05",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-dark-current.png": "36ef547547d9a70094654cf03ed227c1cc776d73f4046333d4e90eb9154ec2cb",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png": "a6c26db38fbe0bcbec8d5abc16c8192e19cba95de601d940b4d24f03cdf3196e",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-dark-current.png": "8a0aacaa3e764cb2dedf87b61e2512cff2e3f2ae166b0b95c9f94f72542e058f",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-menu-desktop-light-current.png": "acc13348177bc7ced92faff98ca8dc4e2e626e2debb6096250f3578c5383874d",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-menu-phone-light-current.png": "1a3f12e48616780a1e809934213c8437e330d568bf415a82b3ac57bec67e3e4c",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-custom-desktop-light-current.png": "47818e4b997f050d281901dd2891943c91717a38d97134370052a8f716973cf9"
    },
    "verdict": "pass",
    "resolution": "The interrupted run was replaced by the complete desktop/mobile suites and the focused 17-file verification; per-surface gaps remain recorded.",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected step keeps start mode, agent, completion and prompt controls in one clear panel.",
        "visual_verdict": "pass",
        "visual": "At desktop size the workflow map and editor align without overlap or clipping."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The step map remains visible above the selected step controls.",
        "visual_verdict": "pass",
        "visual": "The card hierarchy and selected step are easy to distinguish."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion reads as a single When, condition, move to sentence.",
        "visual_verdict": "pass",
        "visual": "The completion control remains aligned with its destination selector."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-custom-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions expose the PR state and independent checks together with Reset and Done.",
        "visual_verdict": "pass",
        "visual": "The custom editor remains anchored to the phrase control and its actions stay visible."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone editor stacks the start, agent and completion controls in reading order.",
        "visual_verdict": "pass",
        "visual": "The controls remain in the viewport without horizontal overflow."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected workflow step appears below the scrollable workflow map.",
        "visual_verdict": "pass",
        "visual": "The selected step, editor controls and step prompt stay readable at phone width."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion phrase and destination are stacked in one sentence flow.",
        "visual_verdict": "pass",
        "visual": "The completion control has a large touch target and no horizontal overflow."
      }
    }
  },
  {
    "id": "editor-2",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The first complete mobile suite was interrupted after four passing tests; the rest of the phone journey and desktop recovery checks were not run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log": "c9344b2815cd3c62514e551bc61770412df9aba1eca55b8f3788eafd68ad7291"
    },
    "verdict": "blocked"
  },
  {
    "id": "editor-2",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
    "observed": "Desktop and phone recovery E2E passed. Inspected the blocked status and recovery actions in both layouts; offline, checking and recovered surface captures remain outstanding.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log": "cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log": "3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log": "d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-desktop-light-current.png": "24bf0fc1b047a0cd6bf7fee106183ce05059dfda1c165ef6f5e16e6875ea6cf7",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-desktop-dark-current.png": "950ae629cb9c13d5864ad88795e301b229be4964da3f6d70a2180f6e80116ee0",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-phone-light-current.png": "2321947d70f47df32324aedc3cf6e10385b6284e5aa3d0312722b78464fca3c8",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-phone-dark-current.png": "c741506a70e936d1860af4c5b7304f86e6fc87ce737cc45e25785ebf883a9a20"
    },
    "verdict": "pass",
    "resolution": "The complete desktop and mobile recovery suites later passed; the four offline/checking/recovered states remain unreviewed.",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked reason, expected and observed state, linked PR and safe actions appear together.",
        "visual_verdict": "pass",
        "visual": "The desktop recovery banner is readable and the action controls do not overlap."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-completion-recovery-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The status explanation precedes the linked PR and recovery actions.",
        "visual_verdict": "pass",
        "visual": "Text and touch actions fit within the phone layout without horizontal overflow."
      }
    }
  },
  {
    "id": "editor-routing",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile restore round-trip timed out while opening the Agent & conversation accordion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-failed-20261222-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-failed-20261222-attempt2.log": "4519b4283a5e06305176516fe7abc69cd97826a806ee62ebc4a008963e5dbdd8"
    },
    "verdict": "fail"
  },
  {
    "id": "editor-routing",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
    "observed": "The full desktop/mobile workflow suites and focused checks pass. The workflow settings helper now confirms the outer accordion and requested group are expanded before continuing. Only the desktop/agent and phone/agent captures have per-surface review receipts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log": "c6295431b34e267887fa3d24b13cc0b3206b52c98de471cdc3b756067d9d6216",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log": "3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log": "d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log": "cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png": "495ca231243ba43b82ef2c9c0e820240c5222b097bdbbf58a9b198e85c400d05",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png": "a6c26db38fbe0bcbec8d5abc16c8192e19cba95de601d940b4d24f03cdf3196e"
    },
    "verdict": "pass",
    "resolution": "The shared helper now waits for expanded state, and the full mobile restore journey passes. Per-surface session, exit, advanced, board and archive review remains open.",
    "review": {
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-desktop-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected agent and its lifecycle summary appear with the step start control.",
        "visual_verdict": "pass",
        "visual": "The profile selector fits within the desktop step editor."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent selector is stacked below start mode and keeps its lifecycle summary.",
        "visual_verdict": "pass",
        "visual": "The selector fits the phone width and remains touch-sized."
      }
    }
  },
  {
    "id": "editor-rules",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile child-completion transition test timed out checking a standalone Delete button that no longer exists; the rendered step exposes its Delete action through the step-actions menu.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-failed-20261222-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-failed-20261222-attempt2.log": "4519b4283a5e06305176516fe7abc69cd97826a806ee62ebc4a008963e5dbdd8"
    },
    "verdict": "fail"
  },
  {
    "id": "editor-rules",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
    "observed": "The child-completion settings case passes with the current step-actions selector; desktop and mobile suites both pass. The four declared rules/conflict visual surfaces still need captures and review receipts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log": "c6295431b34e267887fa3d24b13cc0b3206b52c98de471cdc3b756067d9d6216",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log": "3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log": "d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log": "cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928"
    },
    "verdict": "pass",
    "resolution": "Replaced the nonexistent Delete button lookup with workflow-step-actions. The focused case and full desktop/mobile suites pass. Rules and conflict surface screenshots remain incomplete."
  },
  {
    "id": "editor-responsive",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile suite was interrupted after four passing tests; the remaining responsive states were not run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-interrupted-20261222-attempt1.log": "c9344b2815cd3c62514e551bc61770412df9aba1eca55b8f3788eafd68ad7291"
    },
    "verdict": "blocked"
  },
  {
    "id": "editor-responsive",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
    "observed": "Desktop and mobile workflow suites pass. The mobile completion drawer remains contained across 320, 639, 640, 767 and 768 px widths and the 568×320 short-phone capture is readable. Localized and zoom surface reviews remain incomplete.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log": "3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log": "d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log": "cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-menu-short-phone-light-current.png": "19baead9234967590ea67faeb820e173c029c9f3606e52965932c7b370565d29"
    },
    "verdict": "pass",
    "resolution": "The final desktop/mobile suites completed, and the focused responsive drawer checks passed across the required mobile width breakpoints.",
    "review": {
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/editor-settings-menu-short-phone-light-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion choices stay in a scrollable sheet with the custom option reachable.",
        "visual_verdict": "pass",
        "visual": "The sheet remains inside the 568×320 phone viewport and its last choice is visible after scrolling."
      }
    }
  },
  {
    "id": "editor-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "command": "Exact focused Vitest list, i18n checks, typecheck and lint plus managed desktop/phone capture suites and full listed E2E suites",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log": "32f744e0206330f989d242ab28a4e0383fea5635459854b95b8d18dd39094d32",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log": "71779e8b32709471f825dfd71dc3fad513f0e8d2d676efb200b1d57716788384",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log": "734123d2270a260b494ab67799e25c4cb3642144d5c8b70bc0cf5b27fa7651a4",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-default.png": "6b31150c21484c31742eb619597340e487951757fcbc3701860a9ff87d72df9f",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-expanded.png": "c8a4125022b83b9b8751a7ed43af797f4871d9166675c3132390aa3cf67597b8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-invalid.png": "1b2750ecbaae874581514d24a9b50196c037760802302b3ce5b943dc16e0f026",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-saved.png": "cc7baeacf6c47d0ae3538dfc9c211af798a99e94a538073a691df5889922d5fe",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-readonly.png": "5f46f6b633ef195c2e30fc507270ce76ebb55b46444f90bc978ecd2b1f3092d7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-reset.png": "40a9f3bd32dab295e30c1f4367e56677222b4182543ffb0b83fbf020506915a0",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-default.png": "9b5882f390d56661a7e9578615ea37192ae905318e525259bfa738009fe5cf44",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-expanded.png": "141d9b547b22445e61651ab678b1e3d6e7fd9ee0faed94d9a22854902c57718e",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-invalid.png": "dda212b55536f8e35259211b5536428231ee96c6cfca346786238e0c18213acd",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-saved.png": "7b31d910f040cba491924eaa365527bc16c4607a01fc4907cefb8c7deec8b958",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-readonly.png": "382afb907fdb6fdd8c93e8df28381a20b169fe34e788631fe1c94a2d854a2b3c",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-reset.png": "4df41b7afdd72eb0fe390d90fe4cbb542f6089b4849f9aa95f19f0cf4330acb4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-unrelated.png": "9b5882f390d56661a7e9578615ea37192ae905318e525259bfa738009fe5cf44",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflicting-trigger.png": "bff0fcc01c7fd6c1ed037c38e9acefd2d8d0f376ac46069f5a84bb058ecc82b7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-unrelated.png": "52b967e8c3b326c2f6b92caaf6edb575200f05ceb638a166751c276c0919bd1e",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflicting-trigger.png": "bcebb1833d61e5963a9156103e9f39db45a6dc94a14f404e609e1a04563d5b36",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-overview.png": "bd5fc166a43789e0851c3bd53532065d8b621b00a3667eb2b94c27e1843d9313",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-completion.png": "f836972cd8157866af8cf91ecaeac0f26bd9d859da5ef735e50e13477692b942",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-custom.png": "d15f49c859f37e430e589c0f9db46c4dff6474e4ce02f33243c552f6e17b025d",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-overview.png": "2584d6cb32b61b00a215fcb582f3c34ad6de9b7e7443987cba3fb2a86b5eca74",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-completion.png": "b90445e5a7c3e534fc03a817cf917f795f9cc25b2bd95765e191269c2f6f09dc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-custom.png": "33a7e4a438e2d166bbe3305203a8ca6f4257592924ef1afc07ecbef5e142bfa2"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest.",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      }
    }
  },
  {
    "id": "editor-2",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "command": "Exact focused Vitest list, i18n checks, typecheck and lint plus managed desktop/phone capture suites and full listed E2E suites",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log": "32f744e0206330f989d242ab28a4e0383fea5635459854b95b8d18dd39094d32",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log": "71779e8b32709471f825dfd71dc3fad513f0e8d2d676efb200b1d57716788384",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log": "734123d2270a260b494ab67799e25c4cb3642144d5c8b70bc0cf5b27fa7651a4",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-blocked.png": "54c7f2a50a596cb94db5ac977a55d2cc73cbe7042dec224a878125d95a654d22",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-offline.png": "801cdc2d215f0e55fdedacc7badf4a466f6c83e5602ad47c357cb4213c3ad965",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-checking.png": "18e47bfadd36cc2860c4401dd9686268d947899c4a59f372e38517f1d1d7f6f4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-recovered.png": "619c3e364c50657b98d122851a09ab19b2fecad9137dac86a8f00722491015d8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-blocked.png": "72f3b5633d9333884aa93fb1ee74ccbcf7a28baffbadaf23c7ccfd25138fd6f7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-offline.png": "d162642cf3a5c6a52de9f3fd9dd7332a01236a541a346a83c8728484c17bd7bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-checking.png": "4b934e5db71bed9ea9c19e9266bc05e533d3e0e5d520a310948367871a062bc1",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-recovered.png": "5d1ead20dedea37cfc40b3c9ac05edf9126b465f70da0f94223dff0d1c7b0cac"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest.",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      }
    }
  },
  {
    "id": "editor-routing",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "command": "Exact focused Vitest list, i18n checks, typecheck and lint plus managed desktop/phone capture suites and full listed E2E suites",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log": "32f744e0206330f989d242ab28a4e0383fea5635459854b95b8d18dd39094d32",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log": "71779e8b32709471f825dfd71dc3fad513f0e8d2d676efb200b1d57716788384",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log": "734123d2270a260b494ab67799e25c4cb3642144d5c8b70bc0cf5b27fa7651a4",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-agent.png": "aa1cf95f70c299f237fc510cadfb36e50fd2571daf58bf1e88eac3a86448d80b",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-session.png": "9e993f94ff68f0558691e20fc62ad1a4fb1c4a52866ed7369e13f19261c56c54",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-exit.png": "29c4986d92e9a123a60fcb9fd7a462af0da2249dc2ccc6c3317e5245f9ab8b1a",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-advanced.png": "53d28200f1dd52eafb7144172e3d166567bd7a953e388f1c09ce6db57d5efd0f",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-board.png": "111b17518e923b656df20349e276277d338012a67f7e9d0aebbd9f492d3b3164",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-archive.png": "b435082515386ed8222f1afb93ac64d956fbc4d1ed8b9df373f20228feb062a4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-agent.png": "c08ece080ce45a56e1f9dde2848e4d6be7f740e8c0e62ceef318d2a2b23baf60",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-session.png": "78afc2579d8bc2f5bc1685863361844bd36332a7a440886e0b29f0f134245147",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-exit.png": "eaf91717f5ea383d739a783b5dcb4b45adfaf593848e22f442173cb00beaf294",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-advanced.png": "baccf9511f22fbcde4e516085dcad6a2a2f7d5cfa0556299edd33807a0f710fd",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-board.png": "b4c3f4a28b36703d28ded8662e634bd9f5f2c13093c8acafd6f0adbbb777d046",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-archive.png": "691c51c20984d1fa4597bbfcc53edde696e31a6f3eb010638d6627b70d2b90c6"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest.",
    "review": {
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      }
    }
  },
  {
    "id": "editor-rules",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "command": "Exact focused Vitest list, i18n checks, typecheck and lint plus managed desktop/phone capture suites and full listed E2E suites",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log": "32f744e0206330f989d242ab28a4e0383fea5635459854b95b8d18dd39094d32",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log": "71779e8b32709471f825dfd71dc3fad513f0e8d2d676efb200b1d57716788384",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log": "734123d2270a260b494ab67799e25c4cb3642144d5c8b70bc0cf5b27fa7651a4",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-rules.png": "496dcb1a66a0fd9e3c8442b38ec2273335b38aa55bbd01564d47631366a56c51",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflict.png": "582d559f05974eb292b02fe58003d514fa20963fbedf95fb6b9a1c40f83fe7f8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-rules.png": "6e69a927ba0b67a5fac03c3b509f103982e73bf1fdc9a65d63d7b1bff9d6e9c9",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflict.png": "7171c871a7bc1653007ca89494632edea175ca895e9ba485c26aea3664f6b04a"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest.",
    "review": {
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      }
    }
  },
  {
    "id": "editor-responsive",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "command": "Exact focused Vitest list, i18n checks, typecheck and lint plus managed desktop/phone capture suites and full listed E2E suites",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log": "32f744e0206330f989d242ab28a4e0383fea5635459854b95b8d18dd39094d32",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log": "71779e8b32709471f825dfd71dc3fad513f0e8d2d676efb200b1d57716788384",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-mobile-final.log": "734123d2270a260b494ab67799e25c4cb3642144d5c8b70bc0cf5b27fa7651a4",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-localized.png": "4ffe25bcd62acce0c2fed4f6b5a3f8a324432aa301c4ec99c1480719935ed668",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-zoom.png": "062559a304bf8e445c793f1fa84d1343608b8a49ee818f129ae3add8a228e0be",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-short-viewport.png": "7d8ec243d7f1dbaba0fa11217387ed6f39f03b22befec23fd42c199382c01996",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-localized.png": "1ac9252f48381e0b6e5b27398f8707548405d5b9a119c56d8dcbf9d5f9d794e4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-zoom.png": "27c0cbb543e4dc0f9e3a7b1bedf5e55ffffaafc7cf21fd397700cc394660eb39",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-short-viewport.png": "f10ac437c5cc18a92e52dedfe417e014284cbb705493cd177505dc3cccc525a8"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest.",
    "review": {
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    }
  }
]
```

## Resume
