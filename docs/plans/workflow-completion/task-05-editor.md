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

[Implementation guide and 11 paired states](editor-guide.md) · [Desktop](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-desktop.png) · [Phone](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-phone.png)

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
    "apps/web/e2e/tests/workflow/mobile-workflow-cycle-guardrails.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-cycle-guardrails.spec.ts",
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
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "blocked",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
  "observed": "The focused 17-file suite passed 117 tests and the full desktop/mobile",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 1,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
  "observed": "The first complete mobile suite was interrupted after four passing tes",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "blocked",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
  "observed": "Desktop and phone recovery E2E passed. Inspected the blocked status an",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 1,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
  "observed": "The mobile restore round-trip timed out while opening the Agent & conv",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "fail",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
  "observed": "The full desktop/mobile workflow suites and focused checks pass. The w",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 1,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
  "observed": "The mobile child-completion transition test timed out checking a stand",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "fail",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
  "observed": "The child-completion settings case passes with the current step-action",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 1,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "120da395d43176131be5121a7377d6c1d4233492e6ec767e209ffef88708c0ca",
  "observed": "The mobile suite was interrupted after four passing tests; the remaini",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "blocked",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree",
  "digest": "f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95",
  "observed": "Desktop and mobile workflow suites pass. The mobile completion drawer ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
  "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
  "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
  "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
  "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
  "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
  "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
  "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
  "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
  "digest": "e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3",
  "observed": "17 focused Vitest files (118 tests), i18n checks, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
  "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
  "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
  "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
  "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "117f20c5a19691429bf6102f2f4593817dee8f8d1091a5c9dc16b9614432b674",
  "observed": "The focused 19-file Vitest suite passed 152 tests, followed by i18n ch",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
  "observed": "Focused 23-file web suite passed 180 tests; i18n, typecheck and lint p",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
  "observed": "Full Chromium/mobile-chrome workflow E2E suites passed (42/22), focuse",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
  "observed": "Full desktop/mobile workflow E2E suites and focused web checks passed;",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
  "observed": "Focused web checks and full workflow E2E suites passed; refreshed rule",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4",
  "observed": "Focused web checks and full workflow E2E suites passed; refreshed loca",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 6,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
  "observed": "Focused 24-file web suite passed 182 tests including both delayed-auto",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 6,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
  "observed": "Web checks passed 182 tests; full desktop (42) and mobile-chrome (22) ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 6,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
  "observed": "All web and E2E checks passed; refreshed agent/session/exit/advanced/b",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 6,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
  "observed": "Focused web suite and full E2E suites passed; refreshed rules and conf",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 6,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7",
  "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshe",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 7,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
  "observed": "Focused 24-file web suite passed 184 tests including both first-PUT an",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 7,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
  "observed": "Web checks passed 184 tests; full desktop (42) and mobile-chrome (22) ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 7,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
  "observed": "All web and E2E checks passed; refreshed agent/session/exit/advanced/b",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 7,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
  "observed": "Focused web suite and full E2E suites passed; refreshed rules and conf",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 7,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58",
  "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshe",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 8,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
  "observed": "Opening Custom conditions no longer writes the default policy into the d…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 8,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
  "observed": "Web checks passed 184 tests and full desktop (42) and mobile-chrome (22)…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 8,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
  "observed": "All web and E2E checks passed with fresh captures; agent/session/exit/ad…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 8,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
  "observed": "Focused web suite and full E2E suites passed; refreshed rules and confli…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 8,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8",
  "observed": "Focused web suite, typecheck/lint and full E2E suites passed; refreshed …",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 9,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "7a3d6c8fe4f4e9f3c01f8758145200031c1dc62808b61ff34dc84fdf3bfc1142",
  "observed": "Freshly loaded workflows stayed clean, the saved rule survived reload an…",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ]
 },
 {
  "id": "editor-2",
  "attempt": 9,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "7a3d6c8fe4f4e9f3c01f8758145200031c1dc62808b61ff34dc84fdf3bfc1142",
  "observed": "Blocked, checking, offline and recovered task states retained their acti…",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ]
 },
 {
  "id": "editor-routing",
  "attempt": 9,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "7a3d6c8fe4f4e9f3c01f8758145200031c1dc62808b61ff34dc84fdf3bfc1142",
  "observed": "Agent, lifecycle and the advanced groups remained reachable on both layo…",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ]
 },
 {
  "id": "editor-rules",
  "attempt": 9,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "7a3d6c8fe4f4e9f3c01f8758145200031c1dc62808b61ff34dc84fdf3bfc1142",
  "observed": "Conflicting rules identified the relevant trigger; the separate rules st…",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ]
 },
 {
  "id": "editor-responsive",
  "attempt": 9,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "7a3d6c8fe4f4e9f3c01f8758145200031c1dc62808b61ff34dc84fdf3bfc1142",
  "observed": "Narrow and pseudo-localized layouts kept the active chooser usable.",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ]
 },
 {
  "id": "editor-1",
  "attempt": 10,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "aa1a3713e85523b4e9895f87ea63f24c1aa47352ba2dc89c104b235d7a38f9fb",
  "observed": "Freshly loaded workflows stayed clean, the saved rule survived reload an…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-2",
  "attempt": 10,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "aa1a3713e85523b4e9895f87ea63f24c1aa47352ba2dc89c104b235d7a38f9fb",
  "observed": "Blocked, checking, offline and recovered task states retained their acti…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-routing",
  "attempt": 10,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "aa1a3713e85523b4e9895f87ea63f24c1aa47352ba2dc89c104b235d7a38f9fb",
  "observed": "Agent, lifecycle and the advanced groups remained reachable on both layo…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-rules",
  "attempt": 10,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "aa1a3713e85523b4e9895f87ea63f24c1aa47352ba2dc89c104b235d7a38f9fb",
  "observed": "Conflicting rules identified the relevant trigger; the separate rules st…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-responsive",
  "attempt": 10,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "aa1a3713e85523b4e9895f87ea63f24c1aa47352ba2dc89c104b235d7a38f9fb",
  "observed": "Narrow and pseudo-localized layouts kept the active chooser usable. The …",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/05-editor-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "editor-1",
  "attempt": 11,
  "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Current public docs, focused frontend, typecheck and desktop/phone Playwright. Current frontend, documentation and browser checks.",
  "observed": "Freshly loaded workflows stayed clean, the saved rule survived reload and the invalid rule stayed local. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-types.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-lint.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-public-docs.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
  "review": {
   "desktop/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "desktop/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "desktop/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "desktop/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "desktop/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "desktop/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "phone/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "phone/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "phone/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "phone/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "phone/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "phone/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "desktop/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "desktop/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "desktop/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-custom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
    "visual_verdict": "pass",
    "visual": "The selection, independent checkboxes, Reset and Done are readable."
   },
   "phone/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "phone/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "phone/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-custom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
    "visual_verdict": "pass",
    "visual": "The selection, independent checkboxes, Reset and Done are readable."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-lint.log": "1564485b02fc492c53a2588b81cf507ec4eccbda36b2519b178a43dfa3013c1b",
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log": "f059ef8f6945cd0392da3e948a544233d8a7d62df93df33c752348d61a66d663",
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-types.log": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f",
   "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-mobile-chrome.log": "686e646d5e205f5c40270c653edc95f2e0fe225c563e4f322349f9907d3c88cc",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-completion.png": "f7705d8949006b904c52c2e2b83eada1ada7a198a2f7a5bae35440256e185df1",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflicting-trigger.png": "38352f97e0269457da0ac4233a3fb038e32a8d27a00aa79f3a3c3f1fdc652ab7",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-custom.png": "930d1c005c7e618a3396d2293f0f1a6df4ef60f98c2c99a6201c1571c2cc6cea",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-default.png": "178badabd8a4d131d86d5574f4b4b66d34bc30b36a80e7096dde50fea2268396",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-expanded.png": "8089308db174b650f57293e5fd6f675570f28c0416300852762f5ab70953a16f",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-invalid.png": "5a5d089cd1c4c430bfa9647c9f060d1d87f2efc7a218fd3cdf6bb8c0b83d0131",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-overview.png": "25198d9cfd08e03a5d4cec00aeb1932b653d1d47064c4ecc8c402e66e1999684",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-readonly.png": "6729b4aaa21692b6383b6f5b83f63e359716a6d38da9f0f30f7df885c51c3419",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-reset.png": "9cbade138a746a53c7d44044c02d341913267f40d69cae4eb49e2086e08fea43",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-saved.png": "025ec31872a797c9b0a0da674920b960e6d230a9351f060d4ca04e3a799a65f2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-unrelated.png": "d6c327387a745bb0449845d2cb8d031ea87bbf98521a16290ce94a061ed56093",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-custom.png": "af9d5061fdb577d98cb9658929ad6878b5f7415ae310dbd7df105d3c2b6be3f9",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-default.png": "b54da1e5f3b02ce8862b65523d4af789f55fe91ae2c0948b85545dc8e8a248c0",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-expanded.png": "a21ce207b95a20de5ea6dfbb42d3192304b6088e2d9c8cd6378afd0d35e32471",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-invalid.png": "99b72cd3eb6b261c4b4c0d83c727f1ec9acac4e18ca57fb53e47a757a2a10d0b",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-reset.png": "64c46887bf8777b4a6a4551d3d7489662215fa92734d2139e55e3826fc2980f0",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-saved.png": "b875b204ff2973f056e83888f2f835029ed176638de72198807789879319cdbc",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-unrelated.png": "b54da1e5f3b02ce8862b65523d4af789f55fe91ae2c0948b85545dc8e8a248c0",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log": "4d9329d89cda542433e6c7a99d9118fbb3424efb22d5ec6e107475855b733721",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-public-docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log": "bbdc9be2a6bd3fe07a0e7c84ac1aa8e92661850a9d984cea10db26d7c844c2f6",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log": "efee380c2d15a0fc44665eb8c098c896501f90c7dd72c0723ececa84f23c8e84",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log": "d817d02a4bcacb827b3e6ddf697a3981f93bed7d61a1649b68300522afb94675",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log": "4fa29693b4165a780cfc71eeda4baed1d571f5bc209af8cda6b3b87b76cb413b"
  }
 },
 {
  "id": "editor-2",
  "attempt": 11,
  "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Current public docs, focused frontend, typecheck and desktop/phone Playwright. Current frontend, documentation and browser checks.",
  "observed": "Blocked, checking, offline and recovered task states retained their action and status hierarchy. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/journey-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/journey-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-tests.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-usage.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
  "review": {
   "desktop/blocked": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png",
    "simplicity_verdict": "pass",
    "simplicity": "Expected and observed evidence explain the blocker beside its recovery actions.",
    "visual_verdict": "pass",
    "visual": "The action row and evidence appear above the conversation."
   },
   "desktop/offline": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png",
    "simplicity_verdict": "pass",
    "simplicity": "The offline message tells the user to reconnect.",
    "visual_verdict": "pass",
    "visual": "Recovery feedback sits with its status and actions."
   },
   "desktop/checking": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png",
    "simplicity_verdict": "pass",
    "simplicity": "A checking message replaces the retry decision while the request runs.",
    "visual_verdict": "pass",
    "visual": "The status and expected/observed rows share one region."
   },
   "desktop/recovered": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png",
    "simplicity_verdict": "pass",
    "simplicity": "The recovery row confirms the checks passed after retry.",
    "visual_verdict": "pass",
    "visual": "The PR link accompanies the confirmed result."
   },
   "phone/blocked": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png",
    "simplicity_verdict": "pass",
    "simplicity": "Expected and observed evidence explain the blocker beside its recovery actions.",
    "visual_verdict": "pass",
    "visual": "The action row and evidence appear above the conversation."
   },
   "phone/offline": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png",
    "simplicity_verdict": "pass",
    "simplicity": "The offline message tells the user to reconnect.",
    "visual_verdict": "pass",
    "visual": "Recovery feedback sits with its status and actions."
   },
   "phone/checking": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png",
    "simplicity_verdict": "pass",
    "simplicity": "A checking message replaces the retry decision while the request runs.",
    "visual_verdict": "pass",
    "visual": "The status and expected/observed rows share one region."
   },
   "phone/recovered": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png",
    "simplicity_verdict": "pass",
    "simplicity": "The recovery row confirms the checks passed after retry.",
    "visual_verdict": "pass",
    "visual": "The PR link accompanies the confirmed result."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log": "f059ef8f6945cd0392da3e948a544233d8a7d62df93df33c752348d61a66d663",
   "/root/.cache/kdev-control/runs/pr6088-rebase/journey-chromium.log": "3d7c9c7d7351fb3ae35caf9b4d8e81d25a1f9d87aa40038c4963d51baf8bf8a2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/journey-mobile-chrome.log": "b92ca34be6275977b86d04446543295f9b3f188350a7bd0c7cd376efa86385bd",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png": "be6ce608e28a2fa828b437f5a1f9370ecbcedd8d74769d6523fe0127d4c3b61c",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png": "e928aa3d9bdebce3789182197ce6589fae215b9def3267e5827ebb4001740a7e",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png": "4c6be3171ac9cbfd1031d7521bd540ac6a9eaee947c947735ef59f0f852d8798",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png": "17eadc2b870b4a76f0b2fb51c1e56d5c4d8fb81d3f92c83549cd199f082c3b91",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png": "3401ea5d4301d5ba534ed5ea5eb0d3220318712ed381e00cd6dd68121f749265",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png": "75438167fb138736367351666fcd5c9fcba9a3729d2fb4435b6b5e7bd6d981e2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png": "cd16b2059898042735109e0dc9b392174cd4f461853cbb038f5322a7ad203b72",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png": "2df3f92396945d7a309ea06317229322f4e38fe2bd1ed67c66c0f8d0744abff5",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log": "7c2cbcd94a692a4082ba1a3136ee5208149eedec26e34b87f78c9877ce37d01a",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log": "bbdc9be2a6bd3fe07a0e7c84ac1aa8e92661850a9d984cea10db26d7c844c2f6",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-tests.log": "30e8a94427ef702f0a02e8b69464346e6d08cf5badf74f9da070a52b5480138d",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-usage.log": "6c44673ca498d0334a3c203a53ef69a23fbaa5d05c61ff1bf32361fda189ee7e",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log": "4fa29693b4165a780cfc71eeda4baed1d571f5bc209af8cda6b3b87b76cb413b"
  }
 },
 {
  "id": "editor-routing",
  "attempt": 11,
  "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Current public docs, focused frontend, typecheck and desktop/phone Playwright. Current frontend, documentation and browser checks.",
  "observed": "Agent, lifecycle and the advanced groups remained reachable on both layouts. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/desktop-r2.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/mobile.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-types.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-typecheck.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
  "review": {
   "desktop/agent": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "desktop/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "desktop/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Transition settings are available through the completion disclosure.",
    "visual_verdict": "pass",
    "visual": "Trigger labels remain associated with their selectors."
   },
   "desktop/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "desktop/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "desktop/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   },
   "phone/agent": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "phone/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "phone/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Transition settings are available through the completion disclosure.",
    "visual_verdict": "pass",
    "visual": "Trigger labels remain associated with their selectors."
   },
   "phone/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "phone/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "phone/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-advanced.png": "7317835fc08d868acc69e7aa20a3e5a51476c91041bbabb6a492856bc69e16c8",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-agent.png": "3176214085ff3001b77f31aa4f462e72964a2e8d7ea328920b6c29d25010b82e",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-archive.png": "e019d040a8e243849d6701a9b9961b6fa6c096f1d94ce594d3000e3772e085c1",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-board.png": "f35ed4ec06d08680296a2c580f508f856b449024c3d50c2ab35f8c3e5de2d9e1",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-exit.png": "c77b54b57a854d17467669f97acd11266e9903990c4b2952f35a50f7512379f6",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-session.png": "756c2b7ac344353e701782e75fa4f47a6bd92da131553aea5a6af8ecfbdeb1b0",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-advanced.png": "fa2807728ebcee5fffa2da0f4454b66c09c2d523fc67d90ce299638d4e91b33d",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-agent.png": "fd14f49668a052f11003f599628ef615509b9521e735a10a752483a5c590d6d4",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-archive.png": "fd0748c78555466cd39a2f87d26af7649548cf6cc4088fb2c680ed95ef8b5246",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-board.png": "8f1404e355441a9142a32eed2e0ce0f40a034044ad0a65134582d12963b947bd",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-exit.png": "a95d01046d6eb3e948b4f667f8d730fafa317ea345da8b902948eb3450870ab8",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-session.png": "a54ef12577c339a1b9e70cd19eeada70d85c1e3a7a14a6b64aff24401662712f",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log": "4d9329d89cda542433e6c7a99d9118fbb3424efb22d5ec6e107475855b733721",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log": "f11b6a29a7eca9401fc370cf3fea2b6474c317c4890be65f9ed62e65df19a69d",
   "/root/.cache/kdev-control/runs/pr6088-rebase/desktop-r2.log": "dfc8dd3eab341ba6bb6eef8e409ce938166ffc98309b02df491db203332cdc3d",
   "/root/.cache/kdev-control/runs/pr6088-rebase/mobile.log": "40c9c162be3d8f7dd94375f5326b792f708e7e5f1a0766b70313457d668ee0a1",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log": "efee380c2d15a0fc44665eb8c098c896501f90c7dd72c0723ececa84f23c8e84",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-types.log": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log": "d817d02a4bcacb827b3e6ddf697a3981f93bed7d61a1649b68300522afb94675",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-typecheck.log": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f"
  }
 },
 {
  "id": "editor-rules",
  "attempt": 11,
  "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Current public docs, focused frontend, typecheck and desktop/phone Playwright. Current frontend, documentation and browser checks.",
  "observed": "Conflicting rules identified the relevant trigger; the separate rules stayed visible. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/mobile.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/desktop-cycles.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-tests.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
  "review": {
   "desktop/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "desktop/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   },
   "phone/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "phone/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log": "f059ef8f6945cd0392da3e948a544233d8a7d62df93df33c752348d61a66d663",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflict.png": "113323354dc6327e650440cf2f1b696009ffdb4c600fd21480d0e937cca13b0b",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-rules.png": "066d5c31f1e86e81364bd9e3bb784ac9f604d554190cc55811b90b6c336d41e7",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflict.png": "970bcceb6bf85d633baf3b8b3812def75f722759e72f1bbdc48f3ba0e3557b9c",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-rules.png": "da70107590d28857695eb5d83c37fa9a4337a162bc4cc44cc8e57266f63bf259",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log": "4d9329d89cda542433e6c7a99d9118fbb3424efb22d5ec6e107475855b733721",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log": "f11b6a29a7eca9401fc370cf3fea2b6474c317c4890be65f9ed62e65df19a69d",
   "/root/.cache/kdev-control/runs/pr6088-rebase/mobile.log": "40c9c162be3d8f7dd94375f5326b792f708e7e5f1a0766b70313457d668ee0a1",
   "/root/.cache/kdev-control/runs/pr6088-rebase/desktop-cycles.log": "4807e9f6cd69554ebef15353a82e78d7de8957c5e90b65bd0142820c4fec985a",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log": "efee380c2d15a0fc44665eb8c098c896501f90c7dd72c0723ececa84f23c8e84",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log": "7c2cbcd94a692a4082ba1a3136ee5208149eedec26e34b87f78c9877ce37d01a",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/web-tests.log": "30e8a94427ef702f0a02e8b69464346e6d08cf5badf74f9da070a52b5480138d",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log": "d817d02a4bcacb827b3e6ddf697a3981f93bed7d61a1649b68300522afb94675"
  }
 },
 {
  "id": "editor-responsive",
  "attempt": 11,
  "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Current public docs, focused frontend, typecheck and desktop/phone Playwright. Current frontend, documentation and browser checks.",
  "observed": "Narrow and pseudo-localized layouts kept the active chooser usable. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
  "review": {
   "desktop/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "desktop/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "desktop/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-short-viewport.png",
    "simplicity_verdict": "pass",
    "simplicity": "The completion chooser keeps its final custom choice reachable.",
    "visual_verdict": "pass",
    "visual": "The shortened viewport contains the active menu or sheet."
   },
   "phone/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "phone/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "phone/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-short-viewport.png",
    "simplicity_verdict": "pass",
    "simplicity": "The completion chooser keeps its final custom choice reachable.",
    "visual_verdict": "pass",
    "visual": "The shortened viewport contains the active menu or sheet."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-localized.png": "2e6a7d25ae96cd2008e6f94f4eb128c152bfe3a5e17db7d8b830c3b7674724a7",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-zoom.png": "310753768920d974482556ae0574feb9f0fa26692c0f2f7c49fc5881394c6591",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-short-viewport.png": "be8a3e739f60582e644208322db715a0c438869646ae2614af0e27ccac50a4ab",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log": "4d9329d89cda542433e6c7a99d9118fbb3424efb22d5ec6e107475855b733721",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log": "f11b6a29a7eca9401fc370cf3fea2b6474c317c4890be65f9ed62e65df19a69d",
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log": "bbdc9be2a6bd3fe07a0e7c84ac1aa8e92661850a9d984cea10db26d7c844c2f6",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log": "4fa29693b4165a780cfc71eeda4baed1d571f5bc209af8cda6b3b87b76cb413b"
  }
 }
]
```
