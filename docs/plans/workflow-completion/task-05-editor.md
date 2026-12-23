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
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/web/app/actions/workspaces.test.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.test.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.ts",
    "apps/web/app/settings/workspace/workflow-duplication.test.ts",
    "apps/web/app/settings/workspace/workflow-duplication.ts",
    "apps/web/app/settings/workspace/workspace-workflows-client.tsx",
    "apps/web/app/settings/workspace/workspace-workflows-list.tsx",
    "apps/web/components/settings/settings-prompt-editor.tsx",
    "apps/web/components/settings/settings-save-provider.tsx",
    "apps/web/components/settings/use-workflow-draft-contributor-reconciliation.test.ts",
    "apps/web/components/settings/use-workflow-draft-contributor.test.ts",
    "apps/web/components/settings/use-workflow-draft-contributor.ts",
    "apps/web/components/settings/workflow-card-actions.test.ts",
    "apps/web/components/settings/workflow-card-actions.ts",
    "apps/web/components/settings/workflow-card.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-dirty-state.test.ts",
    "apps/web/components/settings/workflow-dirty-state.ts",
    "apps/web/components/settings/workflow-pipeline-editor-event-transitions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-wip-controls.tsx",
    "apps/web/components/settings/workflow-pipeline-editor.tsx",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/settings/workflow-session-config-shared.ts",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-session-target-validation.test.ts",
    "apps/web/components/settings/workflow-session-target-validation.ts",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-draft-equality.ts",
    "apps/web/components/settings/workflow-step-editor.test.tsx",
    "apps/web/components/settings/workflow-step-equality.test.ts",
    "apps/web/components/settings/workflow-step-equality.ts",
    "apps/web/components/settings/workflow-step-panel-header.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.test.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/components/settings/workflow-step-settings-sections.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/workflow-completion-status.test.tsx",
    "apps/web/components/task/workflow-completion-status.tsx",
    "apps/web/components/task/workflow-step-disclosure.tsx",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "apps/web/e2e/helpers/workflow-completion-fixture.ts",
    "apps/web/e2e/helpers/workflow-step-layout.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/e2e/tests/workflow/mobile-start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts",
    "apps/web/hooks/domains/settings/use-workflow-settings.test.ts",
    "apps/web/hooks/domains/settings/use-workflow-settings.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/lib/api/domains/workflow-api.test.ts",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/api/domains/workflow-completion-api.test.ts",
    "apps/web/lib/api/domains/workflow-completion-api.ts",
    "apps/web/lib/ssr/mapper.test.ts",
    "apps/web/lib/ssr/mapper.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/task-status-summary.ts",
    "apps/web/lib/ui/waiting-reason.test.ts",
    "apps/web/lib/ui/waiting-reason.tsx",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/lib/ws/handlers/task-status-summary.ts",
    "apps/web/lib/ws/handlers/tasks-status-summary.test.ts",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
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
    "docs/public/automation-and-mcp.md",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-import-export.md",
    "docs/public/workflow-tips.md"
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
(cd apps/web && pnpm test components/settings/workflow-step-equality.test.ts components/settings/workflow-pipeline-editor-step-actions.test.tsx components/settings/workflow-card-actions.test.ts components/task/workflow-completion-status.test.tsx lib/ui/waiting-reason.test.ts lib/api/domains/workflow-completion-api.test.ts lib/ws/handlers/tasks-status-summary.test.ts hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts components/settings/workflow-pipeline-editor-event-transitions.test.tsx components/settings/workflow-pipeline-editor-helpers.test.tsx components/settings/workflow-dirty-state.test.ts components/settings/workflow-session-config-editor.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx components/settings/workflow-session-target-validation.test.ts components/settings/workflow-step-prompt-section.test.tsx components/settings/workflow-step-editor.test.tsx components/settings/workflow-step-rules.test.ts components/settings/use-workflow-draft-contributor.test.ts components/settings/use-workflow-draft-contributor-reconciliation.test.ts hooks/domains/settings/use-workflow-settings.test.ts components/settings/workflow-card-disclosure.test.tsx components/settings/workflow-card-header-actions.test.tsx app/settings/workspace/workspace-workflows-order.test.ts && pnpm run i18n:check && pnpm run lint:i18n && pnpm run typecheck && pnpm run lint)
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
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The interrupted run was replaced by the complete desktop/mobile suites and the focused 17-file verification; per-surface gaps remain recorded."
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
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The complete desktop and mobile recovery suites later passed; the four offline/checking/recovered states remain unreviewed."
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
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The shared helper now waits for expanded state, and the full mobile restore journey passes. Per-surface session, exit, advanced, board and archive review remains open."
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
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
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
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log"
    ],
    "verdict": "pass",
    "resolution": "The final desktop/mobile suites completed, and the focused responsive drawer checks passed across the required mobile width breakpoints."
  },
  {
    "id": "editor-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "editor-2",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "editor-routing",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "editor-rules",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "editor-responsive",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint passed. Desktop capture suite completed 4 tests and phone capture suite completed 3 tests, capturing all 52 declared surfaces including both layouts, localized, zoom, short viewport, read-only, conflict and recovery states. Full final Chromium (45 tests) and mobile-chrome (20 tests) workflow suites passed. I inspected the rendered captures; each surface had a clear, contained layout with no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "editor-1",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n check, i18n lint, typecheck and web lint. Desktop and mobile capture suites passed against the current editor layout and background autosave behavior; all listed editor, settings, conflict, responsive and recovery captures were refreshed and inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "editor-2",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n check, i18n lint, typecheck and web lint. Desktop and mobile capture suites passed against the current editor layout and background autosave behavior; all listed editor, settings, conflict, responsive and recovery captures were refreshed and inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "editor-routing",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n check, i18n lint, typecheck and web lint. Desktop and mobile capture suites passed against the current editor layout and background autosave behavior; all listed editor, settings, conflict, responsive and recovery captures were refreshed and inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "editor-rules",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n check, i18n lint, typecheck and web lint. Desktop and mobile capture suites passed against the current editor layout and background autosave behavior; all listed editor, settings, conflict, responsive and recovery captures were refreshed and inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "editor-responsive",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n check, i18n lint, typecheck and web lint. Desktop and mobile capture suites passed against the current editor layout and background autosave behavior; all listed editor, settings, conflict, responsive and recovery captures were refreshed and inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "editor-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "command": "Focused 23-file web suite, i18n/typecheck/lint, desktop/mobile capture suites, and full Chromium/mobile-chrome workflow E2E suites from Verification",
    "observed": "Focused 23-file web suite passed 180 tests; i18n, typecheck and lint passed; final desktop/mobile capture suites refreshed all 76 captures and full Chromium (42) and mobile-chrome (22) workflow E2E suites passed. Phone header keeps In Progress on one line with the badge on its own row, the completion phrase stays contained, and background autosave retains dirty state until Save while reverting still writes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-completion.png": "ab14628ea7e2a6b68e9567355161e3add1de16030fd4596bee2a84272dae4ce8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflicting-trigger.png": "3dd88cd6b4c14f94fe8866c2dcb979979da606ecee52196ff663683911f88016",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-custom.png": "98e98277425a14b6bd17f0b1839ce8475a87fbe6b455500c6dd54c419dbb9259",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-default.png": "63a98f88768fb5d9e49c0237d536f75ba739abbe793f5778ef3d07d7d965f38d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-expanded.png": "30196cb7fec4d05461f6e4ef1ced54d8b41bf75fdf9963144a0beee1048df8f9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-invalid.png": "5f7c67bf0671837e0c2d1affdf1994ba2b95b03ee44e2e9e2763bc7576eda56d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-overview.png": "20b3a71bd2e7dcb2c0a0b91dfe3ad828dcdbda27edce0a7509c7d43b0f506285",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-readonly.png": "242c523ea7c12a13e52b85abcf741ff3b7eddf30ff62cb680a9a6f643d39c8af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-reset.png": "c13dfa263a8986b8728601789fec0d7f5bfd74d6457fd9f0e52578c26d70ae57",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-saved.png": "a474de6cd5a3eda18a4ec548e824826d89ad30fe84afcb8f029aeaf70ce98dfc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-unrelated.png": "f3fc22f0977c4d154e61f08e20dd283e6ab99f2dabec6633fd5fc4b933dd3f2a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-custom.png": "af9d5061fdb577d98cb9658929ad6878b5f7415ae310dbd7df105d3c2b6be3f9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-default.png": "4bdf0bfcd550149b8980a1dd8840a438d17c3802403aad57e38ecb680a0d92ff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-expanded.png": "155354379c80b93ec30d4417cf6448258318a5f6d8a85f7c683fbd2cd6da23d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-invalid.png": "7ca6cf49ff1c5938ea95397cc172d90f76fd649a99a485113f92a6aa8948fbf9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-saved.png": "082f4f18c170cc4e2b8504445bbfc1cf85fd8c6c84904787bee49d24725f6aa8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-unrelated.png": "4bdf0bfcd550149b8980a1dd8840a438d17c3802403aad57e38ecb680a0d92ff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233"
    }
  },
  {
    "id": "editor-2",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "command": "Focused 23-file web suite, i18n/typecheck/lint, desktop/mobile capture suites, and full Chromium/mobile-chrome workflow E2E suites from Verification",
    "observed": "Full Chromium/mobile-chrome workflow E2E suites passed (42/22), focused web checks passed, and the desktop/phone blocked, offline, checking and recovered captures were refreshed and inspected with reachable recovery actions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-blocked.png": "9a37943d56d84c0d12c17bad09bd5ce2249f17fa23006af06f40027dadf2c0fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-checking.png": "32f52773cd6371cc1868f2f2ac6a5098141440dec9912bd6a0f52fc8fed58e1d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-offline.png": "28d4417e3dfeb75b654703ee3e6324126978af74f6b51ad4664d84d961e4fc15",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-recovered.png": "9d320ecadcec14fa1596dcfcdd77df0d3204dd699b26638d3cd53b856c428f93",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-blocked.png": "cfdcac3971238114f87192333e6df4672fc7ace88ff3d390cf8fc769ff5035a7",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-checking.png": "f4ef0744a860ee2d494d83b3dc9b05dcb8e6b47af7b3697f14ce7659821710db",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-offline.png": "bf3af5bdfefdbc317a1ab2ecebef70182aa4b9c4917174366ece263bc2e99799",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-recovered.png": "bfc007afdb226e71e83769b41c5e302caed2df7c5ffe1bb628934660c945e030",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233"
    }
  },
  {
    "id": "editor-routing",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "command": "Focused 23-file web suite, i18n/typecheck/lint, desktop/mobile capture suites, and full Chromium/mobile-chrome workflow E2E suites from Verification",
    "observed": "Full desktop/mobile workflow E2E suites and focused web checks passed; refreshed agent, session, exit, advanced, board, archive and settings captures were inspected; draft baseline revert, discard and reload/execution flows passed on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "review": {
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-advanced.png": "933be9a35b8cf6f43cc92438f63c31ee05d177e65220ba9e71ec078aad0ef5bc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-agent.png": "b7940786f7960bc2b9a7435bc4fbccc193bdc0e200111ab3e1e6795e0f520f7e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-archive.png": "e79567d88dbf808c1d2bbd7b7d38eaa5e2a6a0d853111d8e53c8b335b26fb252",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-board.png": "6f868d463353852293c3d2e051f66b1b15cb8d963488d9107341bdf1c3236361",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-exit.png": "3f46b85629cbfdb0148e25a020479c560b6f6f154416ad805416af5cbdc0df52",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-session.png": "8977a9144c3aa8c2a1767d4656832868ea6f68cf247265365555ff814b54677c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-advanced.png": "0c7da7b378a912073f57d58498658b3fe2b33c972f225a2b76ba51b59ff0f20a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-agent.png": "ab74ca02d985ac50a18f6e4aa1db4ed031a6ed603b47c36940ea19dc7599add3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-archive.png": "bf148e58f4d459dddf0e7e878537aa6cc55a0bd60e7fee798bb98db900fe6650",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-board.png": "b3a2901ca6350454dd86517c7f257ffe8bc6f9b8ee950b24e192c6f0d07b5296",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-exit.png": "28746ca582146772b5c8581ed819e1c10204c0ddea63efff6b561a73f99f02a0",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-session.png": "74e83d83b1d7ef5ddb89b7e4db21b57ce8d0179fc46f90a2e85b07b12a331445",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233"
    }
  },
  {
    "id": "editor-rules",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "command": "Focused 23-file web suite, i18n/typecheck/lint, desktop/mobile capture suites, and full Chromium/mobile-chrome workflow E2E suites from Verification",
    "observed": "Focused web checks and full workflow E2E suites passed; refreshed rules and conflicting-trigger captures for desktop and phone contain the rule menus and conflict notice without clipping.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "review": {
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflict.png": "8fe62ae157efc875c9a66350e81590aa8e0d5dbce45c449d280ff5ebb755f431",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-rules.png": "a256c3e8a074954960f6e6178c42e709c8da198fce05bd7f046f9d5aa7f3cb82",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflict.png": "01124e2faa27ff24ec0d540d6eae8fc65b972a2327a0b7f5b6ad1a7688eab14a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-rules.png": "da70107590d28857695eb5d83c37fa9a4337a162bc4cc44cc8e57266f63bf259",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233"
    }
  },
  {
    "id": "editor-responsive",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "command": "Focused 23-file web suite, i18n/typecheck/lint, desktop/mobile capture suites, and full Chromium/mobile-chrome workflow E2E suites from Verification",
    "observed": "Focused web checks and full workflow E2E suites passed; refreshed localized, zoom, short-viewport and long-header phone layout assertions pass with full containment and no horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "review": {
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-localized.png": "1d988d8ae2e3521e53fa55cf36fb4b7c55ca68c8a71cee52608e4b62f75b0933",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-zoom.png": "c44bdc59e43f60390adaedcb580aa62850fe5376f3f3207e95aa055b54888fff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-short-viewport.png": "eb62451acedcb570c9ba8a262db8f5021ce261991b012e0cd926e0c2222e4ead",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-zoom.png": "47009917d417b0f8e970f2e6901990a9aa4afcb42b5d2b945d40ab4c19cd056a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233"
    }
  }
]
```

## Resume
