---
id: "02-frontend-cases"
specification_version: 1
title: "Consolidate repeated frontend assertions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.2
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 02 — Consolidate repeated frontend assertions

## Summary

Every removal has a mapped surviving assertion, with the same initial conditions and a demonstrated failure for the named regression.

## In scope

Review each listed pair against the current source, scoped guidance, history, production owner, project and setup. Keep the Node selector coverage. Transfer AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.9 to the exact-fit check before removing its copy. Keep independent branches and explain any retained candidates.

## Out of scope

Changing application logic, test projects, runtime flags, language or provider coverage.

## Acceptance

- Every removal has a mapped surviving assertion, with the same initial conditions and a demonstrated failure for the named regression.
- Record the identity delta across all 24 files. Preserve every other title and outcome.

## Candidate map

Paths are relative to apps/web at b5d683e292. Lines locate candidates. The first four pairs match directly. The others repeat initial assertions in a longer journey. Look up the current titles and record both in Results. The prior 414-case run and 391-case filtered replay are discovery evidence only.

| File | Candidate | Keeper | Behavior |
|---|---:|---|---|
| components/automations/automation-payload.test.ts | 283 | 188 | creates a disabled automation when Enabled is off |
| components/kanban-card-status-icon.test.tsx | 285 | 219 | renders nothing for a resting task with the marker absent |
| lib/state/slices/session/message-signature.test.ts | 27 | 87 | differs when content changes |
| lib/session-recovery-actions.test.ts | 53 | lib/session-recovery-priority.test.ts:11 | prefers connection recovery before actions that submit another prompt |
| app/office/routines/[id]/routine-detail-view.test.tsx | 132 | 118 | keeps showing the next-fire countdown for a routine loaded as active |
| components/settings/profile-form-fields.test.tsx | 240 | 277 | shows the agent fallback row when auto-fallback is off |
| components/task/chat/chat-input-area-docked-layout.test.ts | 13 | 21 | reduces transcript space on a short viewport to keep the full composer visible |
| components/task/chat/queued-ghost-message-overflow.test.tsx | 247 | 331 | omits disclosure for long content that exactly fits |
| components/task/preview-session-tabs.test.tsx | 605 | 665 | shows the unseen indicator for an agent-authored plan the user hasn't seen |
| components/task/task-plan-panel-draft.test.ts | 144 | 252 | an explicit save (attemptSave) resubmits even unchanged content |
| hooks/domains/github/use-github-enabled.test.ts | 25 | 48 | defaults to enabled=true when no localStorage entry exists |
| hooks/domains/gitlab/use-gitlab-enabled.test.ts | 25 | 48 | defaults to enabled=true when no localStorage entry exists |
| hooks/domains/integrations/use-hide-disabled-integrations-in-nav.test.ts | 23 | 43 | defaults to hideDisabled=false when no localStorage entry exists |
| hooks/domains/linear/use-linear-enabled.test.ts | 46 | 95 | defaults to enabled=true when no localStorage entry exists |
| hooks/domains/sentry/use-sentry-enabled.test.ts | 42 | 75 | defaults to enabled=true when no localStorage entry exists |
| hooks/domains/session/use-clarification-group.test.ts | 192 | 464 | submitState transitions to 'error' when fetch returns non-OK |
| hooks/domains/settings/use-hide-disabled-agent-profiles-in-nav.test.ts | 23 | 43 | defaults to hideDisabled=false when no localStorage entry exists |
| hooks/use-is-title-truncated.test.tsx | 76 | 85 | reports truncated when scrollHeight exceeds clientHeight (line-clamp clips vertically, not horizontally) |
| hooks/use-local-storage-boolean.test.ts | 29 | 44 | defaults to false when no entry exists and defaultValue is omitted |
| hooks/use-pipeline-overflow-stage.test.tsx | 84 | 95 | enters the terminus once the status strip alone no longer fits the combined region |
| hooks/use-queue-pinned.test.ts | 24 | 48 | defaults to false when no pin entry exists for the session |
| lib/coordinator/attention.test.ts | 111 | 189 | classifies a task with pull_request.aggregate_state ready as ready_to_merge |
| lib/state/slices/ui/ui-slice.test.ts | 445 | 540 | hydrates collapsed flag from localStorage |

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/state/slices/ui/ui-slice.test.ts",
    "apps/web/components/automations/automation-payload.test.ts",
    "apps/web/components/kanban-card-status-icon.test.tsx",
    "apps/web/lib/state/slices/session/message-signature.test.ts",
    "apps/web/lib/session-recovery-actions.test.ts",
    "apps/web/app/office/routines/[id]/routine-detail-view.test.tsx",
    "apps/web/components/settings/profile-form-fields.test.tsx",
    "apps/web/components/task/chat/chat-input-area-docked-layout.test.ts",
    "apps/web/components/task/chat/queued-ghost-message-overflow.test.tsx",
    "apps/web/components/task/preview-session-tabs.test.tsx",
    "apps/web/components/task/task-plan-panel-draft.test.ts",
    "apps/web/hooks/domains/github/use-github-enabled.test.ts",
    "apps/web/hooks/domains/gitlab/use-gitlab-enabled.test.ts",
    "apps/web/hooks/domains/integrations/use-hide-disabled-integrations-in-nav.test.ts",
    "apps/web/hooks/domains/linear/use-linear-enabled.test.ts",
    "apps/web/hooks/domains/sentry/use-sentry-enabled.test.ts",
    "apps/web/hooks/domains/session/use-clarification-group.test.ts",
    "apps/web/hooks/domains/settings/use-hide-disabled-agent-profiles-in-nav.test.ts",
    "apps/web/hooks/use-is-title-truncated.test.tsx",
    "apps/web/hooks/use-local-storage-boolean.test.ts",
    "apps/web/hooks/use-pipeline-overflow-stage.test.tsx",
    "apps/web/hooks/use-queue-pinned.test.ts",
    "apps/web/lib/coordinator/attention.test.ts",
    "apps/web/lib/session-recovery-priority.test.ts",
    "apps/web/vitest.config.ts",
    "apps/web/scripts/vitest-reviewed-projects.json"
  ],
  "scenarios": [
    {
      "id": "keeper-proof",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.2"
      ],
      "owner": "02-frontend-cases",
      "setup": "Collect all 24 files and the current behavior of each pair.",
      "action": "For each consolidation, expose its named regression with a reversible mutation and run the keeper. Restore the original bytes before proceeding.",
      "expected": "The intended assertion fails for the mutation and passes after restoration. Retain the original case whenever proof is missing.",
      "check": "Run the focused Vitest selection below before and after. Compare full names, projects, skips and assertion failures. Record mutation outcomes per pair.",
      "surfaces": [],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
(cd apps && pnpm --filter @kandev/web exec vitest run 'lib/state/slices/ui/ui-slice.test.ts' \
  'components/automations/automation-payload.test.ts' \
  'components/kanban-card-status-icon.test.tsx' \
  'lib/state/slices/session/message-signature.test.ts' \
  'lib/session-recovery-actions.test.ts' \
  'app/office/routines/[id]/routine-detail-view.test.tsx' \
  'components/settings/profile-form-fields.test.tsx' \
  'components/task/chat/chat-input-area-docked-layout.test.ts' \
  'components/task/chat/queued-ghost-message-overflow.test.tsx' \
  'components/task/preview-session-tabs.test.tsx' \
  'components/task/task-plan-panel-draft.test.ts' \
  'hooks/domains/github/use-github-enabled.test.ts' \
  'hooks/domains/gitlab/use-gitlab-enabled.test.ts' \
  'hooks/domains/integrations/use-hide-disabled-integrations-in-nav.test.ts' \
  'hooks/domains/linear/use-linear-enabled.test.ts' \
  'hooks/domains/sentry/use-sentry-enabled.test.ts' \
  'hooks/domains/session/use-clarification-group.test.ts' \
  'hooks/domains/settings/use-hide-disabled-agent-profiles-in-nav.test.ts' \
  'hooks/use-is-title-truncated.test.tsx' \
  'hooks/use-local-storage-boolean.test.ts' \
  'hooks/use-pipeline-overflow-stage.test.tsx' \
  'hooks/use-queue-pinned.test.ts' \
  'lib/coordinator/attention.test.ts' \
  'lib/session-recovery-priority.test.ts')
git diff --check
```

## Files likely touched

- `apps/web/lib/state/slices/ui/ui-slice.test.ts`
- `apps/web/components/automations/automation-payload.test.ts`
- `apps/web/components/kanban-card-status-icon.test.tsx`
- `apps/web/lib/state/slices/session/message-signature.test.ts`
- `apps/web/lib/session-recovery-actions.test.ts`
- `apps/web/app/office/routines/[id]/routine-detail-view.test.tsx`
- `apps/web/components/settings/profile-form-fields.test.tsx`
- `apps/web/components/task/chat/chat-input-area-docked-layout.test.ts`
- `apps/web/components/task/chat/queued-ghost-message-overflow.test.tsx`
- `apps/web/components/task/preview-session-tabs.test.tsx`
- `apps/web/components/task/task-plan-panel-draft.test.ts`
- `apps/web/hooks/domains/github/use-github-enabled.test.ts`
- `apps/web/hooks/domains/gitlab/use-gitlab-enabled.test.ts`
- `apps/web/hooks/domains/integrations/use-hide-disabled-integrations-in-nav.test.ts`
- `apps/web/hooks/domains/linear/use-linear-enabled.test.ts`
- `apps/web/hooks/domains/sentry/use-sentry-enabled.test.ts`
- `apps/web/hooks/domains/session/use-clarification-group.test.ts`
- `apps/web/hooks/domains/settings/use-hide-disabled-agent-profiles-in-nav.test.ts`
- `apps/web/hooks/use-is-title-truncated.test.tsx`
- `apps/web/hooks/use-local-storage-boolean.test.ts`
- `apps/web/hooks/use-pipeline-overflow-stage.test.tsx`
- `apps/web/hooks/use-queue-pinned.test.ts`
- `apps/web/lib/coordinator/attention.test.ts`
- `apps/web/lib/session-recovery-priority.test.ts`
- `apps/web/vitest.config.ts`
- `apps/web/scripts/vitest-reviewed-projects.json`

## Dependencies

None

## Risks

Similar titles can mask different hooks. Compare direct inputs and do not count a test filtered out by the runner as deleted coverage.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Consolidated 23 repeated frontend cases into mapped keepers; transferred the AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.9 tag to the exact-fit keeper; preserved all other titles/outcomes.

```json
[
  {
    "id": "keeper-proof",
    "attempt": 1,
    "revision": "review reconciliation with retained project allocation on 2026-12-19 audit implementation",
    "digest": "e2716f0e3eb7b35a99b05922d900f97a5993512aa4f39327779b9de0be398b6f",
    "observed": "Focused 24-file suite fell from 414 to 391 passed tests with no failures or skips. All 23 keeper mutation proofs failed under a reversible production mutation and passed after exact source restoration; pair map and sha256 restoration recorded. After restoring reviewed project mapping to b5d683e292, the 24-file focused suite reran 391/391 passed (14.54s).",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-02/keeper-proof.json",
      "docs/plans/verification-efficiency/evidence/task-02/retained-project-selection.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-02/keeper-proof.json": "c6fb126c6bf08bab0e29baefd5257ff00c61c0c254154c086ed371d1750ff380",
      "docs/plans/verification-efficiency/evidence/task-02/retained-project-selection.txt": "0776f29d2711bbfd0fdd63feba66aa81abdb4f6d3705b768526a62f3612eb04c"
    }
  }
]
```
