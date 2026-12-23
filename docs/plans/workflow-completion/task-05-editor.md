---
id: "05-editor"
specification_version: 1
title: "Build the natural-language step editor and explain blocked steps"
status: in_progress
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
    "apps/web/components/settings/use-workflow-draft-contributor-in-flight.test.ts",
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
    "apps/web/e2e/helpers/workflow-completion-autosave.ts",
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
(cd apps/web && pnpm test components/settings/workflow-step-equality.test.ts components/settings/workflow-pipeline-editor-step-actions.test.tsx components/settings/workflow-card-actions.test.ts components/task/workflow-completion-status.test.tsx lib/ui/waiting-reason.test.ts lib/api/domains/workflow-completion-api.test.ts lib/ws/handlers/tasks-status-summary.test.ts hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts components/settings/workflow-pipeline-editor-event-transitions.test.tsx components/settings/workflow-pipeline-editor-helpers.test.tsx components/settings/workflow-dirty-state.test.ts components/settings/workflow-session-config-editor.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx components/settings/workflow-session-target-validation.test.ts components/settings/workflow-step-prompt-section.test.tsx components/settings/workflow-step-editor.test.tsx components/settings/workflow-step-rules.test.ts components/settings/use-workflow-draft-contributor.test.ts components/settings/use-workflow-draft-contributor-in-flight.test.ts components/settings/use-workflow-draft-contributor-reconciliation.test.ts hooks/domains/settings/use-workflow-settings.test.ts components/settings/workflow-card-disclosure.test.tsx components/settings/workflow-card-header-actions.test.tsx app/settings/workspace/workspace-workflows-order.test.ts && pnpm run i18n:check && pnpm run lint:i18n && pnpm run typecheck && pnpm run lint)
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
    "observed": "The first complete mobile suite was interrupted after four passing tes",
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
    "observed": "The focused 17-file suite passed 117 tests and the full desktop/mobile",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The interrupted run was repl"
  },
  {
    "id": "editor-2",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The first complete mobile suite was interrupted after four passing tes",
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
    "observed": "Desktop and phone recovery E2E passed. Inspected the blocked status an",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The complete desktop and mob"
  },
  {
    "id": "editor-routing",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile restore round-trip timed out while opening the Agent & conv",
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
    "observed": "The full desktop/mobile workflow suites and focused checks pass. The w",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "The shared helper now waits "
  },
  {
    "id": "editor-rules",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile child-completion transition test timed out checking a stand",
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
    "observed": "The child-completion settings case passes with the current step-action",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-targeted-20261222-attempt3.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "Replaced the nonexistent Del"
  },
  {
    "id": "editor-responsive",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
    "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
    "observed": "The mobile suite was interrupted after four passing tests; the remaini",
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
    "observed": "Desktop and mobile workflow suites pass. The mobile completion drawer ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log"
    ],
    "verdict": "pass",
    "resolution": "The final desktop/mobile sui"
  },
  {
    "id": "editor-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "editor-2",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "editor-routing",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "editor-rules",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "editor-responsive",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
    "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order05-web-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order05-editor-captures-desktop-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "editor-1",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-2",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-routing",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-rules",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-responsive",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
    "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order05-captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "observed": "Focused 23-file web suite passed 180 tests; i18n, typecheck and lint p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-2",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "observed": "Full Chromium/mobile-chrome workflow E2E suites passed (42/22), focuse",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-routing",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "observed": "Full desktop/mobile workflow E2E suites and focused web checks passed;",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-rules",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "observed": "Focused web checks and full workflow E2E suites passed; refreshed rule",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-responsive",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
    "observed": "Focused web checks and full workflow E2E suites passed; refreshed loca",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "editor-1",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
    "observed": "Focused 24-file web suite passed 182 tests including both delayed-auto",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "editor-2",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
    "observed": "Web checks passed 182 tests; full desktop (42) and mobile-chrome (22) ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "editor-routing",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
    "observed": "All web and E2E checks passed; refreshed agent/session/exit/advanced/b",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "editor-rules",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
    "observed": "Focused web suite and full E2E suites passed; refreshed rules and conf",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "editor-responsive",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
    "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshe",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "editor-1",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
    "observed": "Focused 24-file web suite passed 184 tests including both first-PUT an",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "editor-2",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
    "observed": "Web checks passed 184 tests; full desktop (42) and mobile-chrome (22) ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "editor-routing",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
    "observed": "All web and E2E checks passed; refreshed agent/session/exit/advanced/b",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "editor-rules",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
    "observed": "Focused web suite and full E2E suites passed; refreshed rules and conf",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "editor-responsive",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
    "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshe",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order05-web.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "editor-1",
    "attempt": 8,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
    "command": "Focused 24-file web suite, i18n/typecheck/lint, fresh Chromium and mobile-chrome workflow E2E suites and refreshed desktop/phone captures from Verification",
    "observed": "Opening Custom conditions no longer writes the default policy into the draft before a field changes; the updated editor regression proves opening and Back make no update and only a field edit or reset writes, while autosave revert/discard baseline reconciliation tests remain green. Focused suite passed 184 tests; i18n/typecheck/lint passed; full Chromium (42) and mobile-chrome (22) suites passed with fresh captures for all 76 surfaces.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-completion.png": "469374dfc8ba883d1909670a854c78ddcfa6f64b9993f02ac2a97148a1da80bf",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflicting-trigger.png": "6c9c4613fd80e2512d41055d0b8902f0f84c435dedfa1d92acbc7cb4c0dfcbfd",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-custom.png": "01e757125c38fa9d30cf9678277d0e7788bc0d29cfdf2f48d4f8bc969381f19c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-default.png": "38d39c5e9db55204700136f84da70776c15d41d1a8ffd3cb22064b9a3cb1f751",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-expanded.png": "1817bed304857222db7c5972ac4f6fb282e7a7fa2543446e8f9985834e0aa35e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-invalid.png": "02b0f02381a380467241d66457d5c5d0f8565310e10b5cbdf503468ec75a87eb",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-overview.png": "a051c4c349e6d17efaf1f1f0418656d3dddb545d87992b9989742c01865d0734",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-readonly.png": "d5fd27eb8978dde585be76fd3b96d45c0439006df936fbdc10ef2eaf532e426e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-reset.png": "d3bbf41180d8971fdbd4da35db35bac77efb5f7434054f2ca8e1c9fd954655d3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-saved.png": "d0f9163c32eebac8f6f1c3b1e2ac6ff46db3214e7f2fd2adb9577f95e6cc3fee",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-unrelated.png": "206dfe88f331fce2ca57186436982537503414c3a547559438441a52c10f3468",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-custom.png": "d48c60eda792cfa52802be4d4903356ec36cdf242effaa3c5cb8e3480c594da5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-default.png": "dcc4136db880363f2c9d535ee67dd51bc5d953d531ba82bd0cf668fb4593a5b4",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-expanded.png": "155354379c80b93ec30d4417cf6448258318a5f6d8a85f7c683fbd2cd6da23d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-invalid.png": "8c0ce5581c20af2ada2ec5fece45f6592c50bafc2e4cf4473bb5bb27d6424315",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-overview.png": "dcb809b855b8737dc5dca14e7be83f55ba64f32d66465515ad72ae0eb2fc29d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-saved.png": "0c6ce4fdacd135da9be6899f6a6ff328624de9cb2e544e340fe635375da6282d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-unrelated.png": "11e4a37cad2f2237a3cf11e5b5368912f372c38edec26de5a9c1edf5b9017a4b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4"
    }
  },
  {
    "id": "editor-2",
    "attempt": 8,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
    "command": "Focused web suite, i18n/typecheck/lint, full Chromium/mobile-chrome workflow E2E suites and fresh desktop/phone captures from Verification",
    "observed": "Web checks passed 184 tests and full desktop (42) and mobile-chrome (22) E2E suites passed; refreshed blocked, offline, checking and recovered captures remain reachable and readable after the Custom-open no-write correction.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-blocked.png": "af538c64476348f5318964d0c1782c0de4fa8ab592122f468425908d2536baad",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-checking.png": "f8babbf2e96d100509a8ee2ef0ac9dd0f3c2a86a6be65dfdb0e9cb796fe5d0ec",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-offline.png": "42f1eef0a394eea3f0a6b88fad2d4ca67c30d2517414dc3fc9917f705f310fc6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-recovered.png": "723b985627c533ee0e17bcb80dbaedd5578c2b1a26ea13ab93f69f9f31212bf3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-blocked.png": "0172745d6b006d2804bd2cd5d89b4655f19af975da2ece70ca1bb4c58460870d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-checking.png": "c228272e632a9e742dc2df88647bbb679cbf79440d310817cdd9ae27778cfc08",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-offline.png": "d0d4a9336af396cf53d84005eef175a05cd3871394c2eeae16dfb7d53401d003",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-recovered.png": "1b55cbc16ef08a83e1081cc9dcf2e647ba36ff7b142191819759c6583bc3822d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4"
    }
  },
  {
    "id": "editor-routing",
    "attempt": 8,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
    "command": "Focused web suite, full Chromium/mobile-chrome workflow E2E suites and fresh captures from Verification",
    "observed": "All web and E2E checks passed with fresh captures; agent/session/exit/advanced/board/archive and settings surfaces remain unchanged and readable while Custom menu opening no longer mutates the draft.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "review": {
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-advanced.png": "23e3e1bf8c38676fbec6efc4cd2cbefa620e7390017c36ede18cd03df5070591",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-agent.png": "c716a33c1f2d0e81397ef803997e8505324c063c8fe01c087ad3b762bf9f6b08",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-archive.png": "e79567d88dbf808c1d2bbd7b7d38eaa5e2a6a0d853111d8e53c8b335b26fb252",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-board.png": "6f868d463353852293c3d2e051f66b1b15cb8d963488d9107341bdf1c3236361",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-exit.png": "3f46b85629cbfdb0148e25a020479c560b6f6f154416ad805416af5cbdc0df52",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-session.png": "8977a9144c3aa8c2a1767d4656832868ea6f68cf247265365555ff814b54677c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-advanced.png": "5c07cc4667ef64b2ce0e7888761cc8f9fb9c930f6b6716b1c021c3c7f00d27d8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-agent.png": "ab74ca02d985ac50a18f6e4aa1db4ed031a6ed603b47c36940ea19dc7599add3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-archive.png": "3c1ebe9691367753bf8fbf34b92518e31fee461bad454b5959cb043ab398227b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-board.png": "b3a2901ca6350454dd86517c7f257ffe8bc6f9b8ee950b24e192c6f0d07b5296",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-exit.png": "57d7887ade611479dfd7e228cbcd8e56ee672e8bb3d599dd2ee8af6d4d306878",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-session.png": "74e83d83b1d7ef5ddb89b7e4db21b57ce8d0179fc46f90a2e85b07b12a331445",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4"
    }
  },
  {
    "id": "editor-rules",
    "attempt": 8,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
    "command": "Focused web suite, full Chromium/mobile-chrome workflow E2E suites and fresh captures from Verification",
    "observed": "Focused web suite and full E2E suites passed; refreshed rules and conflicting-trigger captures show valid rules, repairs and preserved signal settings, and the editor regression confirms Custom opening and Back do not create a PR requirement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "review": {
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflict.png": "266f1b117f787910e8ca89c2d4a7fa7fb0253d8c1fba0789e51b52600fca7e9b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-rules.png": "761c2f27c7b8d5430471f249414d11c3936f99315001837554aec4496da86de0",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflict.png": "01124e2faa27ff24ec0d540d6eae8fc65b972a2327a0b7f5b6ad1a7688eab14a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-rules.png": "aee6a29573dc59161864eca9514698ce7f5324219af0de9c069db67a02c8035d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4"
    }
  },
  {
    "id": "editor-responsive",
    "attempt": 8,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
    "command": "Focused web suite, full Chromium/mobile-chrome workflow E2E suites and fresh captures from Verification",
    "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshed localized, zoom, short-viewport and long-header phone assertions and captures remain contained with 44px targets, including Custom menu open/dismiss without mutation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "review": {
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-localized.png": "d6718aa26c05039c7ef38c4147729c7e2bda93da70a97b5d91ffbcfb1c1cbc88",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-short-viewport.png": "44f65729ab81a075ed1d32ed2fe9e8c59f09e1ce09bcbd91b04e275b96b0f8a7",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-zoom.png": "c44bdc59e43f60390adaedcb580aa62850fe5376f3f3207e95aa055b54888fff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-short-viewport.png": "eb62451acedcb570c9ba8a262db8f5021ce261991b012e0cd926e0c2222e4ead",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4"
    }
  }
]
```

## Resume

```json
{
  "progress": "Implementation and review fixes are committed at 135bcdae76e7ada616600f7cc9a94ff63d3a1b41.",
  "files": "See the declared scenario inputs and the diff against main 4efb6ccd6a16.",
  "evidence": "/root/.cache/kdev-control/runs/pr6088-rebase: hydration-tests-scoped.log (185 tests), hydration-green.log, hydration-chromium-assets, postfix-mobile-chrome-assets, grouped-race*.log, pty-race.log, storeconformance.log and the journey logs.",
  "remaining": "Independent review of the revised editor and integrated journey, including the declared surfaces and pending hosted checks.",
  "next": "Reuse the current source-matched checks and compare the affected rendered states with the approved designs before issuing the remaining scenario receipts."
}
```
