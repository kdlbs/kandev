---
id: "10-pr-review-findings"
specification_version: 1
title: "Fix the PR review findings in validation, deferred starts, the preview, and the form"
status: done
wave: 10
depends_on:
  - "09-move-menus-and-empty-entry"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 10: Fix the PR review findings in validation, deferred starts, the preview, and the form

## Summary

An independent review of the PR and CodeRabbit's review found eleven gaps.
See the 2026-12-18 entry under Decisions in the plan.

## In scope

- Reject an override profile from another workspace, and one that cannot run
  on the task's selected executor, in the move and in the preview.
- Cancel a start-when-unblocked start when an idle move's entry resumes
  through queue promotion.
- Bind a deferred start to the step entry it claimed, so a move committed
  after the claim wins and the start goes to the current entry.
- Keep Start agent in the defaults passes, read prompt history once per
  recipient, and warn when a pre-launch lookup drops a move's model settings.
- Hold full-stepper moves until step settings settle, and reconcile them in
  the draft's owner so a collapsed section still settles.
- Correct the public **Restore original** wording and the requirement's
  recipient order.

## Out of scope

- A transactional guard that also covers a move committed between the
  supersession check and session creation.

## Acceptance

- A move or preview with a foreign or executor-incompatible profile returns a
  validation error and leaves the task unchanged.
- An idle move resumed through queue promotion, and a move committed after a
  deferred start's claim, launch nothing for the replaced entry.
- Every move surface waits for step settings to settle before it submits.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/deferred_start_move_options.go",
    "apps/backend/internal/orchestrator/deferred_start_move_promotion_test.go",
    "apps/backend/internal/orchestrator/deferred_start_move_supersede_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_forced_start_defaults_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_prompt_history_test.go",
    "apps/backend/internal/orchestrator/workflow_session_config_lookup_warning_test.go",
    "apps/backend/internal/task/handlers/task_move_preview_handlers.go",
    "apps/backend/internal/task/handlers/task_move_preview_handlers_test.go",
    "apps/backend/internal/task/service/service_workflow_entry_options.go",
    "apps/backend/internal/task/service/service_workflow_step_override_profile_scope_test.go",
    "apps/backend/internal/task/service/workflow_agent_overrides.go",
    "apps/web/components/task/use-settled-value.ts",
    "apps/web/components/task/workflow-move-draft-reconciliation.test.ts",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-step-settings.test.tsx",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/components/task/workflow-step-disclosure-move-controls.tsx",
    "apps/web/components/task/workflow-stepper.test.tsx",
    "apps/web/components/task/workflow-stepper.tsx",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "profile-scope",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4"],
      "owner": "10-pr-review-findings",
      "setup": "Global, same-workspace, other-workspace, and executor-incompatible profiles, plus a task with no selected executor",
      "action": "Move and preview with each profile as the override",
      "expected": "The other-workspace and incompatible profiles are rejected with ErrEntryProfileUnavailable before the task changes; the others are accepted, and without a selected executor the compatibility check is deferred to launch",
      "check": "go test ./internal/task/service -run 'ProfileWorkspaceScope|ValidateMoveOverrideProfile|ProfileExecutorCompatibility|ImplicitExecutorDefersCompatibility' and ./internal/task/handlers -run TestHTTPMoveTaskPreview",
      "surfaces": []
    },
    {
      "id": "promotion-idle",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6"],
      "owner": "10-pr-review-findings",
      "setup": "A blocked task with a start-when-unblocked start and a WIP-queued idle move",
      "action": "Resolve the dependency so the entry resumes through queue promotion, then run the startup sweep",
      "expected": "Nothing launches and the start is cancelled; a WIP-held start without that intent stays",
      "check": "go test ./internal/orchestrator -run 'TestDeferredStart_QueuePromotionHonorsIdleMove|TestIdleWorkflowChange'",
      "surfaces": []
    },
    {
      "id": "superseded-start",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6"],
      "owner": "10-pr-review-findings",
      "setup": "A deferred start whose claim is followed by a committed move, or by leaving and re-entering the step",
      "action": "Let the claimed start run",
      "expected": "The start does not move the task back or create a session; after re-entry the current entry launches once without the earlier move's options",
      "check": "go test ./internal/orchestrator -run 'TestDeferredStart_LaterMove|TestDeferredStart_LeaveAndReturn'",
      "surfaces": []
    },
    {
      "id": "preview-reads",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7"
      ],
      "owner": "10-pr-review-findings",
      "setup": "A sessionless task moved to a manual step with Start agent On, and a task with many sessions",
      "action": "Preview with session overrides",
      "expected": "The profile and model defaults show what the forced start uses, and prompt history is read once for the recipient",
      "check": "go test ./internal/orchestrator -run 'TestPreviewWorkflowMove_ForcedFirstStartKeepsDefaults|TestPreviewWorkflowMove_ReadsPromptHistoryOncePerRecipient'",
      "surfaces": []
    },
    {
      "id": "lookup-warning",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4"],
      "owner": "10-pr-review-findings",
      "setup": "A launch that carries a move's model and options",
      "action": "Fail the step read, then the session read, before launch",
      "expected": "Each failure raises one session-configuration warning naming the move's settings; a launch without them warns nothing",
      "check": "go test ./internal/orchestrator -run TestApplyWorkflowSessionConfigBeforeLaunch_WarnsWhenLookupFails",
      "surfaces": []
    },
    {
      "id": "settle-before-move",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4"],
      "owner": "10-pr-review-findings",
      "setup": "Changed step settings while the preview loads",
      "action": "Click Move here in the full stepper, and reconcile the draft with no section mounted",
      "expected": "The move waits until the settings settle, and the draft's owner reconciles them",
      "check": "vitest workflow-stepper.test.tsx workflow-move-draft-reconciliation.test.ts workflow-move-step-settings.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator/... ./internal/task/...)
(cd apps/web && pnpm exec vitest run components/task/)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

The inputs listed in Scenarios.

## Risks

The supersession check runs before scheduling, not in the transaction that
creates the session, so a move that commits in between still meets a start in
flight. The executor check resolves the task's executor like a workflow
change. When nothing selects an executor, the move skips the check and the
launch validates the profile against the implicit executor it resolves; any
other resolution failure rejects the override.

## Results

```json
[
  {
    "id": "profile-scope",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "Global and same-workspace profiles move the task; the other-workspace and executor-incompatible profiles return ErrEntryProfileUnavailable and the task stays on its step; the preview handler rejects an unavailable profile before previewing.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope.txt": "a2451ee6cd39a0326f5e5f7678ccf408f789b82803c06a0e056f870076795aea"
    },
    "verdict": "pass"
  },
  {
    "id": "promotion-idle",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "Start agent Off and skip without instructions resumed through queue promotion launch nothing, consume the marker, and cancel the start-when-unblocked start, also after the startup sweep; a WIP-held start without that intent stays.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle.txt": "cc2c88344d37cc737f088004766a58b62db5d83354c1ebe2177c763e0ca238b6"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-start",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "A move committed after the claim keeps the task on the later step with no session and returns the start request; after leaving and re-entering, the current entry launches once with the stored profile and without the earlier move's instructions.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start.txt": "07ea14988e07571592cd775ad8b5be65ad36bb862378285a0f345b5e7599be5b"
    },
    "verdict": "pass"
  },
  {
    "id": "preview-reads",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "A forced first start into a manual step reports profile-task and gpt-5.6-luna as defaults with Start agent's own default Off; a task with seven sessions reads prompt history once across all passes.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads.txt": "76e636a08e13925f110786ed4cd4ee58778105a2d2726a105e362286f3baec64"
    },
    "verdict": "pass"
  },
  {
    "id": "lookup-warning",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "A failed step read and a failed session read each raise one warning naming the one-time model and agent settings; a launch with instructions only raises none.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning.txt": "86631d7ed20ac22d49867c6200c1fc65cb3aab608bc4d1014a2b47dbea43824c"
    },
    "verdict": "pass"
  },
  {
    "id": "settle-before-move",
    "attempt": 1,
    "revision": "ceda0744f2",
    "digest": "4a75e9d1c5198690a2141c3e7bd4dbddb6dd810568c7fa3d037830697fe147a5",
    "observed": "A full-stepper Move here waits until the draft is ready and then moves once; the owner hook settles changed settings after the preview loads with no section mounted and drops a mode for a first start.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move.txt": "039e87a1c4f6a5345f1bcf9588e6d6ed3e863e52f8c7cc1a34ae096bd8b4e51f"
    },
    "verdict": "pass"
  },
  {
    "id": "profile-scope",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup5.txt": "b6036eb9cd24b21b396146a32201fdb4d281980050732ebb71d9828ba58ab6b4"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "promotion-idle",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup5.txt": "ae91f6ed22886f7e0b5663015fb11d51d7cd5c9ff96676f60d7c0214d307ca35"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "superseded-start",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup5.txt": "6ff793af590da161dcbe12a06081b1cb00aa216ef39f3ae276fa43daf00823da"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "preview-reads",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup5.txt": "577a076ef968c100798cd9c3cb8a95f04e98dfb6b49c0b2119369a6b97991a85"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "lookup-warning",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup5.txt": "11fe6645b9c8acc861a9baba274bc37276e36934b353c8ace42354a6a71517b4"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "settle-before-move",
    "attempt": 2,
    "revision": "ce9ca82052",
    "digest": "d978b8cb6de45fce8d6410fbef734df4c5b68bcbaa218fd16d14d82be8e7151d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup5.txt": "ac11640b801bc55f8e72c163cbb63c0b289812fbcb81eb0b83e505c6d2bbf633"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "profile-scope",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup6.txt": "739e996973cd59fe9417b45f5b9c9b47861469f884b376d95a4202e23eeb51d3"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "promotion-idle",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup6.txt": "ae91f6ed22886f7e0b5663015fb11d51d7cd5c9ff96676f60d7c0214d307ca35"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "superseded-start",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup6.txt": "2e01382c61605eeed763c40d146a1bda21332f31b5f0cf31badffb478a1bb640"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "preview-reads",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup6.txt": "577a076ef968c100798cd9c3cb8a95f04e98dfb6b49c0b2119369a6b97991a85"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "lookup-warning",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup6.txt": "093705c88671a7e34301733d245d9dbd2a9213b5ac0738eb54ddd24dc9f629cd"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "settle-before-move",
    "attempt": 3,
    "revision": "ed3e6a1ede",
    "digest": "4952c87919c8bc8078a4aa7636a77a7840e799dd066f8e5c356ce34995c79075",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup6.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup6.txt": "923cf711b4272e1651700838dbab399524ffa0ca9cc615671d953122ace62070"
    },
    "verdict": "pass",
    "resolution": "Reran after adding the executor resolution source to the declared inputs."
  },
  {
    "id": "profile-scope",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-profile-scope-fixup7.txt": "be67dc7f40c1f8742503b20673c0a6bef7e3c916c05c2a22bc022b45b9437d74"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "promotion-idle",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-promotion-idle-fixup7.txt": "8fce23b5d9df29c4c5f9c462cff881ed5e9b1bc0bdc02008ee07ee6c6e2518da"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "superseded-start",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-superseded-start-fixup7.txt": "a353053af9fd3d9d118416deeeafdab0a5212702ddac202d79ff31f67656afcb"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "preview-reads",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-preview-reads-fixup7.txt": "81a3cd2d25857d269e09d26dfa2d0f8b679b3fd7c5bfb16b49d9e6b7144dee35"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "lookup-warning",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-lookup-warning-fixup7.txt": "0c2e34607f63a19cc5bac2db5cebcb9da4e00ee357337c418042c9327d4a0755"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "settle-before-move",
    "attempt": 4,
    "revision": "49984bcabe",
    "digest": "d4efb0efdc2490dcb485ab2e0e256f3b5bc6a5dc0e4df575dbf7b30dd923a01e",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/10-settle-before-move-fixup7.txt": "fbbeb912476b54e178297f928b7798b1b4dd127e46139431fe9f39e2139c2a20"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
