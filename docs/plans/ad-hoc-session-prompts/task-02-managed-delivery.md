---
id: "02-managed-delivery"
specification_version: 1
title: "Route workflow prompts independently of the triggering tab"
status: done
wave: 2
depends_on: ["01-direct-launch"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-001
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-002
system_design:
  - ../../specs/tasks/system-design/ad-hoc-session-prompts.md
acceptance_criteria:
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.1
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.3
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.4
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.5
---

# Task 02 - Route workflow prompts independently of the triggering tab

## Summary

Use the persisted purpose to protect assignment and validate actual recipients before reset, queueing and dispatch. Exercise both transition sources and verify the full New session journey on desktop and phone.

## In scope

- Focus helper, trigger automatic entry while reviewer is busy, drain twice. Repeat with deletion, missing target and same-step reentry.
- Test permitted helper completion on an owner-free step and rejected non-owner completion on a routed step, including automatic actions and stale turns.
- Run template, skip, plan, description fallback and move handoff variants.

- Compare manual move preflight, preview, publication and dispatch. Cover profile reuse, initial snapshot and legacy selection, promotion and auxiliary-only tasks.
- Keep ProcessOnTurnStart attribution independent of profile switching and Chat delivery. Preserve MCP and transaction owner guards as read-only controls.

## Out of scope

Historical transcript repair, permission changes and new UI controls.

## Acceptance

- Only current managed target receives one prompt. Missing target creates eligible replacement or reports failure. No unrelated reset, lost handoff or stale dispatch.
- Only permitted helper events advance an owner-free step. Routed owner checks remain enforced.
- Workflow starts keep configured text once, skipped content stays absent, spawned helper receives direct input and preserves source binding.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/tasks/requirements/workflow-step-agent-start-ownership.md",
    "docs/specs/tasks/system-design/workflow-task-start-context.md",
    "apps/backend/internal/task/models/workflow_recipient.go",
    "apps/backend/internal/task/models/workflow_recipient_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_prepared_election_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/dependency_prepared_session.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_callbacks.go",
    "apps/backend/internal/orchestrator/workflow_auto_start_admission.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/spawn_session_workflow_binding_test.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_fencing_test.go",
    "apps/web/e2e/tests/session/new-session-dialog.spec.ts",
    "apps/web/e2e/tests/session/mobile-new-session-dialog.spec.ts",
    "apps/web/e2e/tests/session/new-session-acceptance-helpers.ts",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_event_source_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/workflow_turn_start_profile_error_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/message_handlers_initial_task_brief_test.go",
    "apps/backend/internal/task/handlers/message_handlers_ad_hoc_test.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/completion_guidance.go",
    "apps/backend/internal/mcp/handlers/step_complete_self_started_test.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go"
  ],
  "scenarios": [
    {
      "id": "destination",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.1"
      ],
      "owner": "02-managed-delivery",
      "setup": "A managed reviewer and a newer primary helper with identical profiles",
      "action": "Focus helper, trigger automatic entry while reviewer is busy, drain twice. Repeat with deletion, missing target and same-step reentry",
      "expected": "Only current managed target receives one prompt. Missing target creates eligible replacement or reports failure. No unrelated reset, lost handoff or stale dispatch",
      "check": "TestAdHocDestination",
      "surfaces": []
    },
    {
      "id": "completion",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2"
      ],
      "owner": "02-managed-delivery",
      "setup": "An unrouted step requiring no owner and a routed step with a committed managed owner, each with a helper and managed next destination",
      "action": "Signal and settle on the unrouted step; repeat automatic completion on legacy and engine paths. Then attempt helper signal and automatic completion on the routed step",
      "expected": "The unrouted step advances once with helper attribution and sends one prompt to the managed destination. Existing owner guards reject both helper completion paths on the routed step",
      "check": "TestAdHocCompletion, TestAdHocOwnerGuard and TestSelfStartedOwnerRefusals",
      "surfaces": []
    },
    {
      "id": "controls",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.3"
      ],
      "owner": "02-managed-delivery",
      "setup": "Ordinary and explicit starts, managed reuse, replacement and MCP spawn",
      "action": "Run template, skip, plan, description fallback and move handoff variants",
      "expected": "Workflow starts keep configured text once, skipped content stays absent, spawned helper receives direct input and preserves source binding",
      "check": "TestAdHocControls",
      "surfaces": []
    },
    {
      "id": "new-session",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1"
      ],
      "owner": "02-managed-delivery",
      "setup": "Mock reviewer with replacement template and visible workflow heading",
      "action": "Open New session, attach image and request UI suggestions, wait for mock input and reload Chat",
      "expected": "Request and image persist once on both clients. Reviewer instructions absent from auxiliary transcript and mock input",
      "check": "Playwright new-session-dialog and mobile-new-session-dialog with UI review of sent and reloaded chat",
      "surfaces": [
        "desktop/chat",
        "phone/chat"
      ]
    },
    {
      "id": "owner",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2"
      ],
      "owner": "02-managed-delivery",
      "setup": "Committed reviewer route, helper and owner turns",
      "action": "Attempt helper signal and automatic completion, stale epoch, missing required route for signal, then current owner completion",
      "expected": "Helper cannot advance routed step. Owner guidance and stale rejection remain intact. Only authorized owner advances once",
      "check": "TestAdHocOwnerGuard and TestSelfStartedOwnerRefusals",
      "surfaces": []
    },
    {
      "id": "selection",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.4"
      ],
      "owner": "02-managed-delivery",
      "setup": "First and newest auxiliary rows, same-profile managed candidate and auxiliary-only task",
      "action": "Preview and perform manual move. Compare preflight, event session and actual input. Repeat for initial snapshot, legacy fallback and WIP promotion",
      "expected": "Preview and delivery agree. Explicit target remains exact. Implicit route uses current route, binding, managed reuse then permitted creation or visible failure. No auxiliary reset",
      "check": "TestAdHocMove and TestAdHocSelection",
      "surfaces": []
    },
    {
      "id": "turn-start",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-002.5"
      ],
      "owner": "02-managed-delivery",
      "setup": "CREATED and waiting auxiliary Chat with same-profile and different-profile destination",
      "action": "Send first message through on_turn_start with allowed move, failed move and concurrent terminalization",
      "expected": "User input stays on auxiliary tab exactly once or fails without redirect. The managed prompt expands task_prompt from the task description and reaches only the managed session. No auxiliary binding, parking or promotion",
      "check": "TestAdHocChat and TestAdHocTurnStart",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the failing TestAdHocDestination regression. An auxiliary primary with the same profile can pass profile validation. Distinguish the actor from the destination and preserve move handoffs on failed admission.
Keep the failing and passing traces, dispatch counts, session IDs and independent
message readback for each scenario. Capture the source receipt and destination input separately. Keep desktop and phone screenshots after send and reload. Check the image, text and absence of duplicate rows. Run on the integrated build.
Install dependencies with pnpm --dir apps install --frozen-lockfile in a fresh checkout.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestAdHocSelection|TestAdHocTurnStart|TestAdHocOwnerGuard|TestAdHocDestination|TestAdHocCompletion|TestAdHocControls|TestLaunchSpawnPreservesWorkflowSourceBinding|TestSpawnThenEnterSourceTargetUsesBoundSession|TestQueuedWorkflowPromptRejectsMoveAfterInsertAndKeepsHandoff)$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/task/service ./internal/task/handlers ./internal/mcp/handlers -run '^(TestAdHocMove|TestAdHocChat|TestSelfStartedOwnerRefusals|TestSelfStartedOwnerCompletion)$' -count=1 -v)
(cd apps/backend && go test -race ./internal/task/repository/sqlite -run '^TestAdHocInitialRuntimeSeed$' -count=1)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/new-session-dialog.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-new-session-dialog.spec.ts
git diff --check
```

## Files likely touched

- apps/backend/internal/task/models/workflow_recipient.go
- apps/backend/internal/task/models/workflow_recipient_test.go
- apps/backend/internal/task/repository/sqlite/session.go
- apps/backend/internal/task/repository/sqlite/session_prepared_election_test.go
- apps/backend/internal/orchestrator/event_handlers_agent.go
- apps/backend/internal/orchestrator/dependency_prepared_session.go
- apps/backend/internal/orchestrator/task_operations.go
- apps/backend/internal/orchestrator/workflow_session_target.go
- apps/backend/internal/orchestrator/workflow_callbacks.go
- apps/backend/internal/orchestrator/workflow_auto_start_admission.go
- apps/backend/internal/orchestrator/event_handlers_workflow.go
- apps/backend/internal/orchestrator/spawn_session_workflow_binding_test.go
- apps/backend/internal/orchestrator/workflow_start_prompt_fencing_test.go
- apps/web/e2e/tests/session/new-session-dialog.spec.ts
- apps/web/e2e/tests/session/mobile-new-session-dialog.spec.ts
- apps/web/e2e/tests/session/new-session-acceptance-helpers.ts
- apps/backend/internal/task/service/service_workflow.go
- apps/backend/internal/task/service/service_workflow_event_source_test.go
- apps/backend/internal/orchestrator/workflow_move_preview.go
- apps/backend/internal/orchestrator/workflow_session_config.go
- apps/backend/internal/orchestrator/workflow_turn_start_profile_error_test.go
- apps/backend/internal/task/handlers/message_handlers.go
- apps/backend/internal/task/handlers/message_handlers_initial_task_brief_test.go
- apps/backend/internal/task/handlers/message_handlers_ad_hoc_test.go
- apps/backend/internal/orchestrator/step_completion_entry.go
- apps/backend/internal/mcp/handlers/step_completion_entry.go
- apps/backend/internal/mcp/handlers/completion_guidance.go
- apps/backend/internal/mcp/handlers/step_complete_self_started_test.go
- apps/backend/internal/task/repository/sqlite/step_completion_entry.go

## Dependencies

01-direct-launch supplies the creation marker and direct launch path.

## Risks

An auxiliary primary with the same profile can pass profile validation. Distinguish the actor from the destination and preserve move handoffs on failed admission.

## Parallelism

sequential

## Inputs

Use the linked design and the existing current-step, spawn binding and queued handoff fixtures.

## Results

```json
[
  {
    "id": "destination",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "Same-profile helper rejected at prompt validation and handoff admission. Queue controls passed for stale moves, busy drain and reentry.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "completion",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "TestAdHocCompletion advanced to step-b in all four legacy, engine, signal and automatic combinations. The managed prompt reached execution-a.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "controls",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "Spawn preserved the source binding. Later explicit targeting used the bound agent. Template, fallback, plan and skip controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "new-session",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "The mock echoed the user request. API readback found one user row with layout.png and no reviewer text. Both clients showed the same request and image after reopening the exact session.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/desktop2",
      "/root/.cache/kdev-control/runs/adhoc141/phone2",
      "/root/.cache/kdev-control/runs/adhoc141/capture-desktop",
      "/root/.cache/kdev-control/runs/adhoc141/capture-desktop-final",
      "/root/.cache/kdev-control/runs/adhoc141/capture-phone-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/desktop2": "3cba8cf974aad811e7936153b7058109e10ffd5e50a5f5e9c6ef9c43827ad846",
      "/root/.cache/kdev-control/runs/adhoc141/phone2": "d3e9c52a701e4bccd8e97cad7a1c491dfa105a4b7c6ba1d815d2d75ec1d37dde",
      "/root/.cache/kdev-control/runs/adhoc141/capture-desktop": "e891c526569713ae9c5af0039cf2ce4ef92b0e281cd7e8820eef311d6b58f10d",
      "/root/.cache/kdev-control/runs/adhoc141/capture-desktop-final": "8ec3d64203f4823f56f44c204bbaaae341eadc36e499dfaaaaa6b8d062b452fb",
      "/root/.cache/kdev-control/runs/adhoc141/capture-phone-final": "b2692319e588d3c3cdcb451b9c81a8a506e7d17ccf0d48571150e384cb6fd808",
      "/root/.kandev/tasks/task-id141d95e4-a030_qboyto6f/kandev/apps/web/.pr-assets/new-session-dialog--independent-desktop.png": "29cf7f892935bb0fa30468537b21d490a81deb68ffd6eada488d96c32b4b3e8e",
      "/root/.kandev/tasks/task-id141d95e4-a030_qboyto6f/kandev/apps/web/.pr-assets/mobile-new-session-dialog--independent-phone.png": "ced161aa8d9a85b7074e9c3340108d76bc9d77a775d86ff3e107b6bfc0e97833"
    },
    "verdict": "pass",
    "review": {
      "desktop/chat": {
        "capture": "/root/.kandev/tasks/task-id141d95e4-a030_qboyto6f/kandev/apps/web/.pr-assets/new-session-dialog--independent-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The request stays readable beside its screenshot and the mock response.",
        "visual_verdict": "pass",
        "visual": "One user request, its image and one response remain visible after reload."
      },
      "phone/chat": {
        "capture": "/root/.kandev/tasks/task-id141d95e4-a030_qboyto6f/kandev/apps/web/.pr-assets/mobile-new-session-dialog--independent-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session switcher returns to the same conversation after reload.",
        "visual_verdict": "pass",
        "visual": "The request, attached image and response fit the phone chat after reload."
      }
    },
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "owner",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "An eligible helper passed the unrouted guard. Committed route rejected the helper. MCP owner and peer controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "selection",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "Manual move lookup and preview skipped the helper. SQLite and PostgreSQL preserved the original settings after an auxiliary first tab. Queue promotion controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2",
      "/root/.cache/kdev-control/runs/adhoc141/red3",
      "/root/.cache/kdev-control/runs/adhoc141/store"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb",
      "/root/.cache/kdev-control/runs/adhoc141/red3": "ce2a44b6a9702cf6cffb0d183eefef0463dd1d4486c42ee6c38d274903cda27e",
      "/root/.cache/kdev-control/runs/adhoc141/store": "f990d3d324b0b53f5ea8dc68061974aa61496c0ff9fbc85d2af98cf38e01af80"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  },
  {
    "id": "turn-start",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "84397bf55986820c492b07ad46a606e9f5ad9139808012efc33dbd106a7772ca",
    "observed": "Both engines delivered the managed prompt to execution-a and left the helper waiting. A completed helper did not redirect Chat input.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/red2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/red2": "84da39503d3eaf0b8a19efe6dc1fe0c2185dcbb4a3a362331fdb26e6b24dd1cb"
    },
    "verdict": "pass",
    "resolution": "Initial failing traces are retained with the passing integrated verification."
  }
]
```
