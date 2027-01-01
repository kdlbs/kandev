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

Keep transition editing in one rule list and label the pipeline from those rules. Verify the saved Feature Dev graph, including both publication gates, and remove redundant advanced controls on desktop and phone.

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
  "revision": "ea6256e615e7",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "editor-2",
  "attempt": 11,
  "revision": "ea6256e615e7",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "editor-routing",
  "attempt": 11,
  "revision": "ea6256e615e7",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "editor-rules",
  "attempt": 11,
  "revision": "ea6256e615e7",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "editor-responsive",
  "attempt": 11,
  "revision": "ea6256e615e7",
  "digest": "293a9dcbcf51addb0f59918e2acf9d5cc7e2b3e2d4835618445f6a6a5acfcf21",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "editor-1",
  "attempt": 12,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "3fb21594bf424751297492d12b8e61dfde0a36eec60104532a6430f55b7fe9b2",
  "command": "Reused e91053be7f51 evidence for unchanged behavior. Targeted Playwright workflow specs, chromium and mobile-chrome. See browser.sh and capture.sh in the run directory. Focused Vitest, typecheck, oxlint and i18n checks.",
  "observed": "Freshly loaded workflows stayed clean, the saved rule survived reload and the invalid rule stayed local. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log"
  ],
  "verdict": "pass",
  "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
  "review": {
   "desktop/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "desktop/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "desktop/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "desktop/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "desktop/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "desktop/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "phone/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "phone/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "phone/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "phone/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "phone/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "phone/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "desktop/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "desktop/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "desktop/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-custom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
    "visual_verdict": "pass",
    "visual": "The selection, independent checkboxes, Reset and Done are readable."
   },
   "phone/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "phone/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "phone/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-custom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
    "visual_verdict": "pass",
    "visual": "The selection, independent checkboxes, Reset and Done are readable."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-default.png": "b9517d62379a5d03e797c4e309909fca75cdd8e2c744953a6aeba70984311454",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-expanded.png": "c9582ec20815ee0470583f48f458304c28520753b5e2b5ccbe5d5ed3e18ca77f",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-invalid.png": "252484ea7b8764ca2d1cd41799cb88ffffbc6a8d30a5883b0744994174cc0b17",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-saved.png": "f81a3063e1b163a20be2a76ff4c03b1387a2d617b6363a0c9fb84a01501e056b",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-readonly.png": "e810a7b41de57984fb996c022845f207715de63919a9858c9e02286403993957",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-reset.png": "6106ba9962ce305d38f49020705d59b1b5a31bcc327efd3748180af474c3a9cb",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-default.png": "6183cdc25eceb5006ca1124fc70cdb149909d959308361fcdfd76938eb095372",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-expanded.png": "d73c4b81963e8cd47c33cdab57b384df8ab9d270a866cbb6aee939b5567310cd",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-invalid.png": "7034d0fb0d8329dab8baf1aa29702dda7fd2cac027971f7164f00ab14699bb1b",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-saved.png": "b875b204ff2973f056e83888f2f835029ed176638de72198807789879319cdbc",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-readonly.png": "22f122f2fceae14b7aa62d98f46962e5e90b3f74163ccca6238d8cda6d59f3ed",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-reset.png": "64c46887bf8777b4a6a4551d3d7489662215fa92734d2139e55e3826fc2980f0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-unrelated.png": "6183cdc25eceb5006ca1124fc70cdb149909d959308361fcdfd76938eb095372",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflicting-trigger.png": "2db9a90587aabc1a8577f2f312bcccafdb4d19fe137fd0d68e8b50042cd56832",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-unrelated.png": "5c59c376976a6e284a31a36d53e795e527eda868c50694ef58fa81e7284e7397",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflicting-trigger.png": "cfda0fd8dba2b549207caf2ddc8082b2bac1353215bb078c76226ffc1632fc3d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-overview.png": "f6eb75462f880c763fd7c393a54f6e70a7328588fb2e3b64fd77b61111010e5d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-completion.png": "27337fd5d29c6016fdb89be8a51724680cf940a0c9686076ec59f28dd0c7bace",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-custom.png": "fefcb5a83a0f60ca4465a8e445944098af0615db06fffd3ccb46a50e56666460",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-custom.png": "68ab2715e801b039a09a45365ae8cf3842e9a36a8274c5aa456331f8710d3caf",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log": "6ed70e282f1dd7da57c0b82dda3ec8eeb6e92ec9fa326c9271ebf59648c9bb79",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log": "518fbb820a14f90c47291eef90fb5838a92018d8814146de82f4323d3143c558",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log": "764168924b2b3874f0706cdb4d184846f8c32d118adddcdfff43424df36dc461",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log": "e64842b0166ab806bff3d0f28cb50eef38cacac256a2a6c796931c542cc249d0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log": "75d1f32feb1c68967524747b49b9a7fecda8255ce8ca9bd39c08a40c584a1788"
  }
 },
 {
  "id": "editor-2",
  "attempt": 12,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "3fb21594bf424751297492d12b8e61dfde0a36eec60104532a6430f55b7fe9b2",
  "command": "Reused e91053be7f51 evidence for unchanged behavior. Targeted Playwright workflow specs, chromium and mobile-chrome. See browser.sh and capture.sh in the run directory. Focused Vitest, typecheck, oxlint and i18n checks.",
  "observed": "Blocked, checking, offline and recovered task states retained their action and status hierarchy. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-defaults/web2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/i18n",
   "/root/.cache/kdev-control/runs/pr6088-defaults/typecheck",
   "/root/.cache/kdev-control/runs/pr6088-defaults/lint2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/validate-public-docs.mjs.log"
  ],
  "verdict": "pass",
  "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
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
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png": "be6ce608e28a2fa828b437f5a1f9370ecbcedd8d74769d6523fe0127d4c3b61c",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png": "4c6be3171ac9cbfd1031d7521bd540ac6a9eaee947c947735ef59f0f852d8798",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png": "e928aa3d9bdebce3789182197ce6589fae215b9def3267e5827ebb4001740a7e",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png": "17eadc2b870b4a76f0b2fb51c1e56d5c4d8fb81d3f92c83549cd199f082c3b91",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png": "3401ea5d4301d5ba534ed5ea5eb0d3220318712ed381e00cd6dd68121f749265",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png": "cd16b2059898042735109e0dc9b392174cd4f461853cbb038f5322a7ad203b72",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png": "75438167fb138736367351666fcd5c9fcba9a3729d2fb4435b6b5e7bd6d981e2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png": "2df3f92396945d7a309ea06317229322f4e38fe2bd1ed67c66c0f8d0744abff5",
   "/root/.cache/kdev-control/runs/pr6088-defaults/web2": "8c14094ca4a393dee0a6e228246084bc533f3aa714aedec1f725b9fd6d1a03d2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/i18n": "b167974c4a2646beb26840368f0cb4d29bde96e53fd98bb4065ef71350d1f93e",
   "/root/.cache/kdev-control/runs/pr6088-defaults/typecheck": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f",
   "/root/.cache/kdev-control/runs/pr6088-defaults/lint2": "f743381987a5faf33cecc95ddd1affbaf4d196bb09634141146b024258d737e5",
   "/root/.cache/kdev-control/runs/pr6088-defaults/validate-public-docs.mjs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
  }
 },
 {
  "id": "editor-routing",
  "attempt": 12,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "3fb21594bf424751297492d12b8e61dfde0a36eec60104532a6430f55b7fe9b2",
  "command": "Reused e91053be7f51 evidence for unchanged behavior. Targeted Playwright workflow specs, chromium and mobile-chrome. See browser.sh and capture.sh in the run directory. Focused Vitest, typecheck, oxlint and i18n checks.",
  "observed": "The Step behavior disclosure keeps cancellation accessible without repeating transition selectors.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log"
  ],
  "verdict": "pass",
  "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
  "review": {
   "desktop/agent": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "desktop/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "desktop/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Cancellation has one location. Rule destinations stay in the sentence list.",
    "visual_verdict": "pass",
    "visual": "The Step behavior label and cancellation control fit the accordion."
   },
   "desktop/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "desktop/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "desktop/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   },
   "phone/agent": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "phone/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "phone/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Cancellation has one location. Rule destinations stay in the sentence list.",
    "visual_verdict": "pass",
    "visual": "The Step behavior label and cancellation control fit the accordion."
   },
   "phone/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "phone/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "phone/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-agent.png": "ca020be7b6306cd6ad7a67cdc9bde7a215be3fdcc57247bba9d39059b6671ffe",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-session.png": "8993a549f98dd59dfd721681def99353ca9786998dce58abbe5a9ba41b3052b3",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-exit.png": "0334108daeaa692ae20db7a4ba55ffaf5d2f4fdf10fab6f64ffd66e5e07b7c18",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-advanced.png": "ba191da6d46299c428873a6475ec386acfcc840a5077d2ed8803cc80efa51f49",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-board.png": "f60968e6e415f39e4e7ae697fcd4eedde37cffcebc5466687f5f73be2cac09cb",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-archive.png": "818be544639821e90032ca9c8b3b4acde9d3ab6eeae7a4f9d6828a2f2b6cf745",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-agent.png": "d0929830386556ba1eca2ec970350fcf82b75958dc635f9f3aa5c16b871f4a76",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-session.png": "700692adbedd6d9817e9192deb839a40b7ca9a19b223ec2b96c8afd1ec7fae67",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-exit.png": "5fa5485c552b3c1e5e554d0e2b15e9b1fd8e3d714f42d16e819b07e98442829c",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-advanced.png": "d690c48ee6db3346315e48be122b67656124c85f87e6565cb71e3ca56c22cf61",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-board.png": "49896c0eee0a028c5ae52ce89b06d961d85c1141ed3dc499691ca5c6b8492a6e",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-archive.png": "aa45a8f11a3d7d14d5199c9cc28cafde88e7f564314be3cac0817edaffb8aa05",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log": "6ed70e282f1dd7da57c0b82dda3ec8eeb6e92ec9fa326c9271ebf59648c9bb79",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log": "518fbb820a14f90c47291eef90fb5838a92018d8814146de82f4323d3143c558",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log": "764168924b2b3874f0706cdb4d184846f8c32d118adddcdfff43424df36dc461",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log": "e64842b0166ab806bff3d0f28cb50eef38cacac256a2a6c796931c542cc249d0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log": "75d1f32feb1c68967524747b49b9a7fecda8255ce8ca9bd39c08a40c584a1788"
  }
 },
 {
  "id": "editor-rules",
  "attempt": 12,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "3fb21594bf424751297492d12b8e61dfde0a36eec60104532a6430f55b7fe9b2",
  "command": "Reused e91053be7f51 evidence for unchanged behavior. Targeted Playwright workflow specs, chromium and mobile-chrome. See browser.sh and capture.sh in the run directory. Focused Vitest, typecheck, oxlint and i18n checks.",
  "observed": "One list for standard and additional triggers. Feature Dev retained owner signals and both PR gates after Save.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-defaults/web2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log"
  ],
  "verdict": "pass",
  "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
  "review": {
   "desktop/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "desktop/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   },
   "phone/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "phone/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-rules.png": "7cfc689ef5c5247ab393441e41bc63e259f097848b4ca1fbb6b468b90e1b0360",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflict.png": "5b8464bc3bc229402a2c6a74576d4454ac3d0729706e540354bdd734e7526169",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-rules.png": "e60157e06a828be9abe9312a7de1c44e32f0e2e1773d4c95d556b1dcaffd2814",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflict.png": "685f2d0a22a63580e8ef3c4dc3d0e7df1b8d8ccf907830a443183e68b737552e",
   "/root/.cache/kdev-control/runs/pr6088-defaults/web2": "8c14094ca4a393dee0a6e228246084bc533f3aa714aedec1f725b9fd6d1a03d2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log": "6ed70e282f1dd7da57c0b82dda3ec8eeb6e92ec9fa326c9271ebf59648c9bb79",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log": "518fbb820a14f90c47291eef90fb5838a92018d8814146de82f4323d3143c558"
  }
 },
 {
  "id": "editor-responsive",
  "attempt": 12,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "3fb21594bf424751297492d12b8e61dfde0a36eec60104532a6430f55b7fe9b2",
  "command": "Reused e91053be7f51 evidence for unchanged behavior. Targeted Playwright workflow specs, chromium and mobile-chrome. See browser.sh and capture.sh in the run directory. Focused Vitest, typecheck, oxlint and i18n checks.",
  "observed": "Narrow and pseudo-localized layouts kept the active chooser usable. The phone and desktop browser tests now wait for acknowledgement before reloading the saved settings.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log"
  ],
  "verdict": "pass",
  "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
  "review": {
   "desktop/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "desktop/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "desktop/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-short-viewport.png",
    "simplicity_verdict": "pass",
    "simplicity": "The completion chooser keeps its final custom choice reachable.",
    "visual_verdict": "pass",
    "visual": "The shortened viewport contains the active menu or sheet."
   },
   "phone/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "phone/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "phone/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-short-viewport.png",
    "simplicity_verdict": "pass",
    "simplicity": "The completion chooser keeps its final custom choice reachable.",
    "visual_verdict": "pass",
    "visual": "The shortened viewport contains the active menu or sheet."
   }
  },
  "sha256": {
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-localized.png": "986dda9c63242686f7d81dc0170a5dc3b3a6c2878643194aac3278f7ef3b0c4c",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-zoom.png": "310753768920d974482556ae0574feb9f0fa26692c0f2f7c49fc5881394c6591",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-localized.png": "06b409c564861dab7886652854b56ca609fbfe6fc84633499e989d347e6d89a4",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-short-viewport.png": "be8a3e739f60582e644208322db715a0c438869646ae2614af0e27ccac50a4ab",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log": "6ed70e282f1dd7da57c0b82dda3ec8eeb6e92ec9fa326c9271ebf59648c9bb79",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log": "518fbb820a14f90c47291eef90fb5838a92018d8814146de82f4323d3143c558",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log": "764168924b2b3874f0706cdb4d184846f8c32d118adddcdfff43424df36dc461",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log": "e64842b0166ab806bff3d0f28cb50eef38cacac256a2a6c796931c542cc249d0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log": "75d1f32feb1c68967524747b49b9a7fecda8255ce8ca9bd39c08a40c584a1788"
  }
 }
]
```
