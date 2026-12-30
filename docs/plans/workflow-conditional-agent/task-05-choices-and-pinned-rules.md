---
id: "05-choices-and-pinned-rules"
specification_version: 1
title: "Combine rules with step choices and pinned profiles"
status: done
wave: 4
depends_on: ["04-initial-run-and-step-summary"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.10
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
---

# Task 05: Combine rules with step choices and pinned profiles

## Summary

Step profile pinning and the Agent picker in move options arrived on `main` with their own routing order. Combine both features so a picked agent wins over a rule and a pinned task keeps its rules.

## In scope

- The marker that separates a step choice from a creation-time replacement.
- Rules recorded in the workflow profile snapshot.
- One routing order for every reader, and the preview baseline.

## Out of scope

- Changes to the Agent picker itself.
- Conditions on anything other than the initial agent.

## Acceptance

- Picking an agent during a move always runs that agent.
- Editing a rule does not change the reviewer of a task in progress.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/workspace_clone.go",
    "apps/backend/internal/backendapp/workspace_clone_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/primary_session_candidate.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_ensure.go",
    "apps/backend/internal/orchestrator/session_ensure_test.go",
    "apps/backend/internal/orchestrator/task_launch_recovery.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/watcher_dispatch_wiring.go",
    "apps/backend/internal/orchestrator/workflow_agent_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_choice_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_cross_workflow_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_test.go",
    "apps/backend/internal/orchestrator/workflow_completing_step_session_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_profile_pinning.go",
    "apps/backend/internal/orchestrator/workflow_profile_pinning_test.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_test.go",
    "apps/backend/internal/orchestrator/workflow_step_agent_preview.go",
    "apps/backend/internal/task/agentprofile/resolve.go",
    "apps/backend/internal/task/agentprofile/resolve_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/workflow_agent_overrides.go",
    "apps/backend/internal/task/models/workflow_profile_snapshot.go",
    "apps/backend/internal/task/models/workflow_step_choice.go",
    "apps/backend/internal/task/models/workflow_step_choice_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_test.go",
    "apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go",
    "apps/backend/internal/task/repository/sqlite/task_hierarchy_admission.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_rules.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_lane_policy_test.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_profiles.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot.go",
    "apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot_test.go",
    "apps/backend/internal/workflow/controller/agent_rules_test.go",
    "apps/backend/internal/workflow/engine/entrydispatch_test.go",
    "apps/backend/internal/workflow/models/agent_rules.go",
    "apps/backend/internal/workflow/models/agent_rules_test.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_agent_rules.go",
    "apps/backend/internal/workflow/models/export_agent_rules_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/service/agent_rules_portability.go",
    "apps/backend/internal/workflow/service/agent_rules_portability_test.go",
    "apps/backend/internal/workflow/service/import_exclusion_advisor.go",
    "apps/backend/internal/workflow/service/import_profile_selection.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_profile_preflight.go",
    "apps/backend/internal/workflow/stepentry/stepentry.go",
    "apps/backend/internal/workflow/stepentry/stepentry_test.go",
    "apps/web/app/settings/workspace/use-workflow-import.ts",
    "apps/web/components/author-exclusion-warning-list.test.tsx",
    "apps/web/components/author-exclusion-warning-list.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-agent-rules-shared.ts",
    "apps/web/components/settings/workflow-step-agent-rules.test.tsx",
    "apps/web/components/settings/workflow-step-agent-rules.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-options-section.tsx",
    "apps/web/components/settings/workflow-step-options-section.test.tsx",
    "apps/web/components/settings/workflow-step-overrides.tsx",
    "apps/web/components/step-capability-icons.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-conditional-agent.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-initial.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent.spec.ts",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview-revision-draft.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts",
    "apps/web/lib/types/author-exclusion.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/workflow-actions.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-import-export.md",
    "docs/specs/office/system-design/step-entry-dispatch-convergence.md",
    "docs/specs/tasks/requirements/workflow-agent-overrides.md",
    "docs/specs/tasks/requirements/workflow-step-profile-pinning.md",
    "docs/specs/tasks/system-design/workflow-step-fixed-profile-routing.md",
    "docs/specs/tasks/system-design/workflow-step-profile-pinning.md"
  ],
  "scenarios": [
    {
      "id": "choice-over-rule",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8"
      ],
      "owner": "05-choices-and-pinned-rules",
      "setup": "a matching rule with a creation-time replacement, a step choice, and a reset choice",
      "action": "resolve and preview the step",
      "expected": "the choice wins, the rule beats the replacement, and the preview names the rule profile as the baseline",
      "check": "go test orchestrator and task/models",
      "surfaces": []
    },
    {
      "id": "pinned-rules",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.10"
      ],
      "owner": "05-choices-and-pinned-rules",
      "setup": "a task pinned with a rule, then edited, removed and added rules",
      "action": "capture, reload and resolve",
      "expected": "recorded steps keep their rules; new steps and unpinned tasks use live rules",
      "check": "go test task/repository/sqlite and orchestrator, vitest",
      "surfaces": []
    },
    {
      "id": "pinned-choice-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.10"
      ],
      "owner": "05-choices-and-pinned-rules",
      "setup": "a running task whose review rule is then removed from the workflow",
      "action": "preview the review step, then move there with another agent picked",
      "expected": "the preview keeps the recorded rule and the move runs the picked agent",
      "check": "managed Playwright, chromium",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'AgentRule|AgentChosen|Pinned|StepAgent')
(cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run 'Snapshot|StepChoice')
(cd apps/web && pnpm exec vitest run hooks/domains/kanban/use-workflow-move-preview-revision-draft.test.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-conditional-agent-initial.spec.ts)
```

## Files likely touched

- `apps/backend/internal/workflow/engine/entrydispatch_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules_choice_test.go`
- `apps/backend/internal/orchestrator/workflow_move_preview.go`
- `apps/backend/internal/orchestrator/workflow_profile_pinning.go`
- `apps/backend/internal/orchestrator/workflow_profile_pinning_test.go`
- `apps/backend/internal/orchestrator/workflow_revision.go`
- `apps/backend/internal/orchestrator/workflow_step_agent_preview.go`
- `apps/backend/internal/task/models/workflow_agent_overrides.go`
- `apps/backend/internal/task/models/workflow_profile_snapshot.go`
- `apps/backend/internal/task/models/workflow_step_choice.go`
- `apps/backend/internal/task/models/workflow_step_choice_test.go`
- `apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot.go`
- `apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot_test.go`
- `apps/backend/internal/workflow/models/agent_rules.go`
- `apps/web/e2e/tests/workflow/workflow-conditional-agent-initial.spec.ts`
- `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision-draft.test.ts`
- `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts`
- `apps/web/lib/types/http.ts`
- `docs/public/tasks-and-workflows.md`
- `docs/specs/tasks/requirements/workflow-step-profile-pinning.md`
- `docs/specs/tasks/system-design/workflow-step-profile-pinning.md`

## Dependencies

Task 04.

## Risks

- A reader that checks live rules would disagree with a pinned task, so every reader asks the shared helper.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)
- [Step profile pinning](../../specs/tasks/system-design/workflow-step-profile-pinning.md)

## Results

```json
[
  {
    "id": "choice-over-rule",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "d1fc1cec4ee83a37b8dd826332697c20e4e9f03e16e1e4110f359f8dc6e6f329",
    "observed": "A picked agent won over a matching rule. The rule won over a creation-time replacement and after a reset. The preview named the rule profile as the baseline.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df"
    }
  },
  {
    "id": "pinned-rules",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "d1fc1cec4ee83a37b8dd826332697c20e4e9f03e16e1e4110f359f8dc6e6f329",
    "observed": "Capture stored the rules once, on SQLite and PostgreSQL. Edited, removed and added rules left a pinned task unchanged; a step added later and an unpinned task used live rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository": "d0c138f7753b2b688cf95e2683f1ce135417d482a9ec5b28b9740aa21dca4038",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest": "5fcc52784916330db43eac06b7b0a0034e73470e357ec248b2512d3ecf1a1c20"
    }
  },
  {
    "id": "pinned-choice-journey",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "d1fc1cec4ee83a37b8dd826332697c20e4e9f03e16e1e4110f359f8dc6e6f329",
    "observed": "After the workflow rule was removed, the preview still named the recorded reviewer. Moving with another agent picked ran the review prompt in that agent and left the other session untouched. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-initial": "631c2a775b59cdc3a174e5a54622353bd7456cf4a671f904def1b6fe35d1a176"
    }
  },
  {
    "id": "choice-over-rule",
    "attempt": 2,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "d716bf3baf6f2772113c2e7ae85d6a431b9cb492654597bb05e8d1e1bdf3e4c3",
    "observed": "A picked agent won over a matching rule. The rule won over a creation-time replacement and after a reset. The preview named the rule profile as the baseline.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator": "adcdda4f798e8534837d2f98ed60a6ae9633a35712dbe9c4f4d2b185b689f367",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/packages": "adcdda4f798e8534837d2f98ed60a6ae9633a35712dbe9c4f4d2b185b689f367"
    }
  },
  {
    "id": "pinned-rules",
    "attempt": 2,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "d716bf3baf6f2772113c2e7ae85d6a431b9cb492654597bb05e8d1e1bdf3e4c3",
    "observed": "Capture stored the rules once, on SQLite and PostgreSQL. Edited, removed and added rules left a pinned task unchanged; a step added later and an unpinned task used live rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/repository": "a863b48d5cca5838076394a08b18ddd5da7d4591f4160d79b3c531260661f2b7",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/orchestrator": "adcdda4f798e8534837d2f98ed60a6ae9633a35712dbe9c4f4d2b185b689f367",
      "~/.cache/kdev-control/runs/conditional-review/work/pr/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460"
    }
  },
  {
    "id": "pinned-choice-journey",
    "attempt": 2,
    "resolution": "Rechecked on a newer main that changed a shared browser-test helper.",
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8",
    "digest": "d716bf3baf6f2772113c2e7ae85d6a431b9cb492654597bb05e8d1e1bdf3e4c3",
    "observed": "After the workflow rule was removed, the preview still named the recorded reviewer. Moving with another agent picked ran the review prompt in that agent and left the other session untouched. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr/e2e-initial": "983dfbd9897385b733bc1ae1acb3395245fa1a58480bc7e8abb89733d4f3b6a9"
    }
  },
  {
    "id": "choice-over-rule",
    "attempt": 3,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "e927fb155f4af4f8668783be35f5443ceff88839fcf74a07ffb8ee1dcae5937b",
    "observed": "A picked agent won over a matching rule. The rule won over a creation-time replacement and after a reset. The preview named the rule profile as the baseline.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a"
    }
  },
  {
    "id": "pinned-rules",
    "attempt": 3,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "e927fb155f4af4f8668783be35f5443ceff88839fcf74a07ffb8ee1dcae5937b",
    "observed": "Capture stored the rules once, on SQLite and PostgreSQL. Edited, removed and added rules left a pinned task unchanged; a step added later and an unpinned task used live rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository": "fd332604e59497ba3915284d8856ab5b995273edf0298b83a4e80b54658fc5d1",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460"
    }
  },
  {
    "id": "pinned-choice-journey",
    "attempt": 3,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "e927fb155f4af4f8668783be35f5443ceff88839fcf74a07ffb8ee1dcae5937b",
    "observed": "After the workflow rule was removed, the preview still named the recorded reviewer. Moving with another agent picked ran the review prompt in that agent and left the other session untouched. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-initial": "afe4d9c74d8a2955781139ae044904689ea745c8a98bfa4e177559f63054f8b3"
    }
  },
  {
    "id": "choice-over-rule",
    "attempt": 4,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "71ce2978c0ddbb020606f7061a26cc2aaaba86b3b341526c4253b624cc7059bb",
    "observed": "A picked agent won over a matching rule. The rule won over a creation-time replacement and after a reset. The preview named the rule profile as the baseline.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "pinned-rules",
    "attempt": 4,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "71ce2978c0ddbb020606f7061a26cc2aaaba86b3b341526c4253b624cc7059bb",
    "observed": "Capture stored the rules once, on SQLite and PostgreSQL. Edited, removed and added rules left a pinned task unchanged; a step added later and an unpinned task used live rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd"
    }
  },
  {
    "id": "pinned-choice-journey",
    "attempt": 4,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "71ce2978c0ddbb020606f7061a26cc2aaaba86b3b341526c4253b624cc7059bb",
    "observed": "After the workflow rule was removed, the preview still named the recorded reviewer. Moving with another agent picked ran the review prompt in that agent and left the other session untouched. Agents were mock binaries.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-initial"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-initial": "3ea28a914812ee0dd7cfb009e08f1964e0297065a855264bc0d9f9386d6b92cf"
    }
  }
]
```
