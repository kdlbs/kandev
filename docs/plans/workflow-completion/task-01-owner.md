---
id: "01-owner"
specification_version: 1
title: "Enforce the routed completion owner"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.1
  - AC-TASKS-STEP-AUTHORITY-001.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 01 — Enforce the routed completion owner

## Summary

Bind committed routing to the entry at creation and promotion. Extend authenticated handler admission and the existing transactional completion guard together. Include the correction sequence at enqueue from the first release.

## In scope

Bind trusted invocation context to the persisted turn through launch and endpoint dispatch. Extend transition generation and executor creation together. Prove late closed-turn acceptance before a successor, rejection after replacement and unchanged receipt retrieval. Include same-step re-entry and an uncorrelated transport.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-001. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Provider predicates and automatic publication.

## Acceptance

- Reject before claim, publication or handoff changes. The owner can still signal once on each entry.
- Only the committed recipient can advance. Preserve exact receipts, legitimate retries, manual moves and legacy opt-outs.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/ceiling_spawn_binding_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/web/e2e/tests/chat/acp-v2-preview.spec.ts",
    "apps/backend/internal/agent/agents/agent.go",
    "apps/backend/internal/agent/agents/codex_acp.go",
    "apps/backend/internal/agent/agents/codex_app_server.go",
    "apps/backend/internal/agent/agents/opencode_acp.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_mcp_host_test.go",
    "apps/backend/internal/agentctl/server/api/agent_test.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go",
    "apps/backend/internal/agentctl/server/api/provider_replacement_test.go",
    "apps/backend/internal/agentctl/server/config/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/server/builtin_package_transport_test.go",
    "apps/backend/internal/mcp/server/builtin_packages.go",
    "apps/backend/internal/mcp/server/core_registration.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/step_complete_outcomes_test.go",
    "apps/backend/internal/mcp/server/workflow_invocation.go",
    "apps/backend/internal/mcp/server/workflow_invocation_test.go",
    "apps/backend/internal/mcp/server/workflow_owner_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_queue.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/messagequeue/admission.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/step_completion_handoff_entry_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_test.go",
    "apps/backend/internal/orchestrator/stuck_signal_watchdog.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/turn_lifecycle_test.go",
    "apps/backend/internal/orchestrator/workflow_entry_before_advance_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_clients_model_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_clients_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_test.go",
    "apps/backend/internal/orchestrator/workflow_profile_session_lifecycle.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_session_target_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/step_completion_entry.go",
    "apps/backend/internal/task/models/step_completion_outcomes.go",
    "apps/backend/internal/task/models/step_completion_outcomes_test.go",
    "apps/backend/internal/task/models/workflow_step_transition_guard.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_primary.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/step_transitions.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_entry_stamp_test.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_stamp_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_owner_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/workflow/engine/engine.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "docs/public/automation-and-mcp.md"
  ],
  "scenarios": [
    {
      "id": "owner-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-001.1"
      ],
      "owner": "01-owner",
      "setup": "Two sessions share entry 11946, then 11952 with roles reversed",
      "action": "Send evidence and attempt peer completion on each entry through session-bound MCP",
      "expected": "Reject before claim, publication or handoff changes. The owner can still signal once on each entry",
      "check": "Go race test TestWorkflowOwner/owner-1. Inspect independent readback and side-effect counts with the Verification command. Replay both UTC peer signals with only 01 installed. Use Codex ACP and OpenCode ACP in both role assignments. Reuse an initial conversation then resume the referenced implementer. Record failed peer attempts and one legitimate success per recipient, before adding any policy.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "owner-2",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-001.2"
      ],
      "owner": "01-owner",
      "setup": "Initial, referenced, fixed, inherited, new and resumed routes with identical profiles",
      "action": "Race replacement, missing destination, re-entry and restart against claim, turn end, late retry and WIP admission",
      "expected": "Only the committed recipient can advance. Preserve exact receipts, legitimate retries, manual moves and legacy opt-outs",
      "check": "Go race test TestWorkflowOwner/owner-2. Inspect independent readback and side-effect counts with the Verification command. Exercise signal-off turn end, late closed-turn success, a retired endpoint after resume, concurrent old/new calls, replay after crash and stale deferred promotion. Demonstrate visible upgrade recovery for unsupported clients.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

TestWorkflowOwnerClients is an early release gate with locally installed managed Codex ACP and OpenCode ACP runtimes in an isolated test workspace. Use an isolated deterministic model endpoint where supported. Exercise real adapter initialization, prompt, MCP HTTP, native session resume and registered completion handlers. Record runtime versions, call origins with routes redacted, attachment acknowledgment, retained conversation ID, readback and replay latency. Include app-server and ACP v2 adapter protocol fixtures. No pretrusted handler ID, fallback replacement session, skipped client or production provider access counts as proof. Missing prerequisites block release. Test a stale client retaining its first MCP connection.

Use TestWorkflowOwner with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_owner_test.go`. A prepared route or a session-only late call could masquerade as the owner. Pause dispatch before promotion and replay the old source after A to B to A replacement. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
(cd apps/backend && KANDEV_WORKFLOW_OWNER_CLIENTS=1 go test -trimpath -tags fts5 -p 1 -count=1 -v ./internal/orchestrator -run '^TestWorkflowOwner(Clients|LegacyBindingOptOut)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -count=1 -v ./internal/agent/runtime/lifecycle -run '^TestSetWorkflowInvocationIDResumesCodexOnFreshTransport$')
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/server ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver -run '^TestWorkflowOwner$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/task/repository/sqlite ./internal/mcp/handlers ./internal/mcp/server ./internal/orchestrator -run '^Test(WorkflowOwner|HandleStepComplete|PostgresStepCompletionEntry|StepCompletionEntry|StepComplete|StepCompletionOutcome_|OnStepCompletionSignaled)')
```

## Files likely touched

- `apps/backend/internal/orchestrator/workflow_session_target.go`
- `apps/backend/internal/orchestrator/workflow_profile_session_lifecycle.go`
- `apps/backend/internal/orchestrator/step_completion_entry.go`
- `apps/backend/internal/orchestrator/event_handlers_step_completion.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/native_async_step_completion.go`
- `apps/backend/internal/orchestrator/stuck_signal_watchdog.go`
- `apps/backend/internal/orchestrator/workflow_store.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/step_completion_entry.go`
- `apps/backend/internal/mcp/server/handlers.go`
- `apps/backend/internal/task/models/step_completion_entry.go`
- `apps/backend/internal/task/models/step_completion_outcomes.go`
- `apps/backend/internal/task/repository/sqlite/session_primary.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/step_completion_entry.go`
- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/repository/sqlite/step_completion_entry_postgres_test.go`
- `apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go`
- `apps/backend/internal/mcp/handlers/step_complete_outcomes_test.go`
- `apps/backend/internal/orchestrator/workflow_owner_test.go`

- `apps/backend/internal/task/repository/sqlite/step_transitions.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/agentctl/server/api/builtin_mcp.go`
- `apps/backend/internal/mcp/server/workflow_invocation.go`
- `apps/backend/internal/task/repository/sqlite/turn_step_entry_stamp_test.go`
- `apps/backend/internal/mcp/server/workflow_owner_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/agent/agents/codex_acp.go`
- `apps/backend/internal/agent/agents/codex_app_server.go`
- `apps/backend/internal/agent/agents/opencode_acp.go`
- `apps/backend/internal/agentctl/server/config/builtin_mcp.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_queue.go`
- `apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go`
- `apps/backend/internal/workflow/engine/engine.go`
- `apps/backend/internal/orchestrator/workflow_owner_clients_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go`

## Dependencies

None

## Risks

A prepared route or a session-only late call could masquerade as the owner. Pause dispatch before promotion and replay the old source after A to B to A replacement.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
### Attempts — 2026-12-21

- Baseline revision `094fe7eb06a286b64d2766059f86cd2fa2dbb707`; dirty fingerprint `04aa998c719f93997cf859dd1205b90b7a42aaf4b628c9d0247856be5823887b`. The independent owner race suite passed in all five packages, including both orchestrator owner scenarios and the ACP, ACP v2, app-server and MCP server boundaries. Log: `/tmp/kandev-workflow-owner-current-race-20261221.log`, SHA-256 `bddc083406b500e03ab2d5cfeb823f9a9a145aa9987b2bf0ce05b5948d82cc30`.
- Baseline revision `094fe7eb06a286b64d2766059f86cd2fa2dbb707`; dirty fingerprint `26f21972164b0edf67ee23b0813c8f715172815f6d046d616b3bd0b9cf1aa326`. The managed-client gate passed for Codex ACP 2.14.1 and OpenCode 2.6.3 in owner and peer roles. The output shows runtime MCP tool discovery, stable native conversation ID across resume, rejection through the first turn endpoint, acceptance on the resumed endpoint, handler readbacks and call latencies. The isolated PostgreSQL and focused owner/receipt/handler race gate also passed with `TestPostgresStepCompletionEntry`, its concurrent claim and transition cases, entry rebasing, owner-1/owner-2 and the corrected `mcp/handlers` selector. No package reported “no tests to run” in this attempt. Log: `/tmp/kandev-workflow-step-completion-current-postgres-20261221.log`, SHA-256 `36448f9b91ae7e9afe8fa9a9f0fc29eb96c56f2d322da257083efab2e32232f26`.
- The first PostgreSQL command selector omitted `TestHandleStepComplete` and matched no tests in `internal/mcp/handlers`. Its output was superseded before evidence capture; the selector now includes `WorkflowOwner` and `HandleStepComplete`, and the rerun above exercised that package.
- Formatting passed with the repository formatter for the changed owner fixtures. The current order-scoped Go lint run found seven violations in order 04 completion-proof files; order 01 remains in progress until those are fixed in dependency order and its lint is rerun.
- `bash scripts/lint-go-changed` over the 86 declared Go inputs reported cyclop 20 for `runWorkflowCompletionRetry`, cyclop 56 and unchecked `rows.Close` for `workflowCompletionProofMatchesTx`/its query, cognitive complexity 36 for `verifyAutomaticWorkflowCompletion`, cognitive complexity 42 and 38 plus nestif 15 for `RequestWorkflowCompletion` and `SaveWorkflowCompletionEvaluation`. These are in order 04 inputs, not order 01-owned behavior. Log: `/root/.cache/kdev-control/runs/workflow-completion/lint-owner-current-20261221.log`, SHA-256 `0dab8bb37b8218883d76798f76a22b9fef18ffce38c1c0f0d4eac6b095288a51`.
- After the order 04 refactors, the current 19-package changed-code lint passed with 0 issues. Log: `/root/.cache/kdev-control/runs/workflow-completion/lint-order01-current-final4-20261221.log`, SHA-256 `e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47`.
- On 2026-12-22, a PostgreSQL owner-gate refresh first found that `workflow_waits` was initialized before `task_sessions`. The failing run is retained at `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.0YkKcxEM.log`, SHA-256 `3ebb8b5da1edfd2d27bba7279746983cedc68a494633dda6302e24ed73c208f2`. Moving wait schema initialization after session schema creation resolved it; the exact gate passed at the then-current digest in `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.icBPu34w.log`, SHA-256 `1621deecbb727331ac7da4cd0fad03073453017a65c681b7d36ec9d7ec0280e8`.
- The new wait helpers initially exceeded cyclop limits. Extracting session, turn, identity and replay helpers resolved the four findings. The first changed-file lint log is `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.HSo1sKiT.log`, SHA-256 `b30ecf13d8d0a966d41dc36785891b8d3651101d54ed299e97267270b9d5b102`; the passing rerun is `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.FgNN3Xvg.log`, SHA-256 `e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47`. The first post-refactor focused test caught a missing helper argument in `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.MyvUycC3.log`, SHA-256 `808fcedca084be7d5b5e1a484043b81aed8abcd2d16024cff073635e8b08fb7a`; it was corrected and the SQLite store plus orchestrator wait tests passed in `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.BkjgJ8pi.log`, SHA-256 `9e4238b9b8ee959c3db25ba1e991b564b8f4079aa569b9ea294f365af1614c16`.
- At current digest `f76c647ac5ff863333c1931ac6e7a9fa47fb09949354d8fea114a0f2b2d4910b`, the combined exact owner command hit missing shared Go cache artifacts while compiling `mcp/handlers`. The failed log is `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.RyGTqkqa.log`, SHA-256 `38b0ca72bff9506d13ed709b728cb1f79e472ae65e50f285cd76d5aaf9c2f9e2`. The first two commands passed; the third selector passed on its own after the cache rebuilt, with log `/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.dwMSwbXB.log`, SHA-256 `adc31a878ca149816dccb604b3c1172b6cfeb364f3af73cc7cd5e137c1292a3b`.

```json
[
  {
    "id": "owner-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "0f3b543414548523b5ed113a09458bd184c3e6cee9ca7f6130bfb1c0098e63be",
    "observed": "TestWorkflowOwner/owner-1 passed in the orchestrator and all four adap",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-current-final3-20261221.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "owner-2",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "0f3b543414548523b5ed113a09458bd184c3e6cee9ca7f6130bfb1c0098e63be",
    "observed": "TestWorkflowOwner/owner-2 passed under -race in the orchestrator and e",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-current-final3-20261221.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "owner-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree d1ddcf77635412000b4527b79218b9c33850e9e2ae2022d055cb8d6dd59a5bf6 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "0bef7b33d1f546ed1f30157af39da0e476149203e349d8f751bc5f388fb25131",
    "observed": "The owner-1 scenario passed under -race in the orchestrator and all fo",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-digest-current-20261221.log"
    ],
    "verdict": "pass",
    "resolution": "The exact gates were rerun a"
  },
  {
    "id": "owner-2",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree d1ddcf77635412000b4527b79218b9c33850e9e2ae2022d055cb8d6dd59a5bf6 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "0bef7b33d1f546ed1f30157af39da0e476149203e349d8f751bc5f388fb25131",
    "observed": "The owner-2 scenario passed under -race in the orchestrator, SQLite re",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-digest-current-20261221.log"
    ],
    "verdict": "pass",
    "resolution": "The exact gates were rerun a"
  },
  {
    "id": "owner-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; scenario digest binds all order 01 inputs",
    "digest": "6b62a52a3f8ced49eafe3a7ea199d20fcfb6e60ff66b920fcbb5383055992eb2",
    "observed": "The owner-1 scenario passed under -race in the orchestrator and all fo",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-current-final4-20261221.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the stale owner re"
  },
  {
    "id": "owner-2",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; scenario digest binds all order 01 inputs",
    "digest": "6b62a52a3f8ced49eafe3a7ea199d20fcfb6e60ff66b920fcbb5383055992eb2",
    "observed": "The owner-2 scenario passed under -race in the orchestrator and throug",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-current-final4-20261221.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the stale owner re"
  },
  {
    "id": "owner-1",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree before schema-order fix; the declared input digest was later reconciled",
    "digest": "2aa3a94bfdd22778a19d634e4d4506129e622172c188042671fc6831cd278d76",
    "observed": "The owner-1 and owner-2 cases passed, but the PostgreSQL receipt selec",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.0YkKcxEM.log"
    ],
    "verdict": "fail",
    "resolution": "Moved workflow-wait schema c"
  },
  {
    "id": "owner-2",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree before schema-order fix; the declared input digest was later reconciled",
    "digest": "2aa3a94bfdd22778a19d634e4d4506129e622172c188042671fc6831cd278d76",
    "observed": "The owner-1 and owner-2 cases passed, but the PostgreSQL receipt selec",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.0YkKcxEM.log"
    ],
    "verdict": "fail",
    "resolution": "Moved workflow-wait schema c"
  },
  {
    "id": "owner-1",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; schema-order fix applied",
    "digest": "61e72189c6f8951da5415e7d09bca3a1b86df6d162d21abe1683e3ba3b08459e",
    "observed": "The managed client, owner race and PostgreSQL receipt/handler selector",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.icBPu34w.log"
    ],
    "verdict": "pass",
    "resolution": "The scenario passed after th"
  },
  {
    "id": "owner-2",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; schema-order fix applied",
    "digest": "61e72189c6f8951da5415e7d09bca3a1b86df6d162d21abe1683e3ba3b08459e",
    "observed": "The managed client, owner race and PostgreSQL receipt/handler selector",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.icBPu34w.log"
    ],
    "verdict": "pass",
    "resolution": "The scenario passed after th"
  },
  {
    "id": "owner-1",
    "attempt": 6,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree after wait-helper refactor",
    "digest": "f76c647ac5ff863333c1931ac6e7a9fa47fb09949354d8fea114a0f2b2d4910b",
    "observed": "The managed clients, owner race and SQLite/PostgreSQL receipt cases pa",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.RyGTqkqa.log"
    ],
    "verdict": "fail",
    "resolution": "Reran the exact third Postgr"
  },
  {
    "id": "owner-2",
    "attempt": 6,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree after wait-helper refactor",
    "digest": "f76c647ac5ff863333c1931ac6e7a9fa47fb09949354d8fea114a0f2b2d4910b",
    "observed": "The managed clients, owner race and SQLite/PostgreSQL receipt cases pa",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.RyGTqkqa.log"
    ],
    "verdict": "fail",
    "resolution": "Reran the exact third Postgr"
  },
  {
    "id": "owner-1",
    "attempt": 7,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds declared owner inputs",
    "digest": "f76c647ac5ff863333c1931ac6e7a9fa47fb09949354d8fea114a0f2b2d4910b",
    "observed": "Owner-1 passed in the orchestrator and all four adapter/MCP boundary p",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.RyGTqkqa.log"
    ],
    "verdict": "pass",
    "resolution": "The current-digest owner com"
  },
  {
    "id": "owner-2",
    "attempt": 7,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds declared owner inputs",
    "digest": "f76c647ac5ff863333c1931ac6e7a9fa47fb09949354d8fea114a0f2b2d4910b",
    "observed": "Owner-2 passed under -race in the orchestrator, SQLite repository, MCP",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.RyGTqkqa.log"
    ],
    "verdict": "pass",
    "resolution": "The current-digest owner com"
  },
  {
    "id": "owner-1",
    "attempt": 8,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds current declared owner inputs",
    "digest": "171091d20d9550f6a9e4ffb782e5e0315dbb6cdad199a76d594b62bdf19adf60",
    "observed": "The managed Codex ACP and OpenCode ACP owner/peer cases passed. The fi",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked owner and receipt "
  },
  {
    "id": "owner-2",
    "attempt": 8,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds current declared owner inputs",
    "digest": "171091d20d9550f6a9e4ffb782e5e0315dbb6cdad199a76d594b62bdf19adf60",
    "observed": "The managed Codex ACP and OpenCode ACP owner/peer cases passed. The fi",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/owner-managed-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked owner and receipt "
  },
  {
    "id": "owner-1",
    "attempt": 9,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "746f4e02f303feae5588aae8400e7dfc0e3c404738c26b0a5acaf53f4526575a",
    "observed": "Managed Codex ACP and OpenCode ACP owner/peer journeys passed with ret",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order01-owner-clients-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "owner-2",
    "attempt": 9,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "746f4e02f303feae5588aae8400e7dfc0e3c404738c26b0a5acaf53f4526575a",
    "observed": "Managed Codex ACP and OpenCode ACP owner/peer journeys passed with ret",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order01-owner-clients-final.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed current evidence a"
  },
  {
    "id": "owner-1",
    "attempt": 10,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "3475e1db92e318cbd75a05296aaa8e6b2ef71a82858dd2be96bbf8b2b13951b9",
    "observed": "After the lint-only refactor of shared workflow code, the managed Code",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order01-owner-clients.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-o"
  },
  {
    "id": "owner-2",
    "attempt": 10,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "3475e1db92e318cbd75a05296aaa8e6b2ef71a82858dd2be96bbf8b2b13951b9",
    "observed": "After the lint-only refactor of shared workflow code, the managed Code",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order01-owner-clients.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-o"
  },
  {
    "id": "owner-1",
    "attempt": 11,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "f814c6ff597c4f0fcaca9ada8fd21e4c81519a0b328dcafc5b20bdfaa8aa8197",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 issued real step compl",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order01-postgres.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "owner-2",
    "attempt": 11,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "f814c6ff597c4f0fcaca9ada8fd21e4c81519a0b328dcafc5b20bdfaa8aa8197",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 issued real step compl",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order01-postgres.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "owner-1",
    "attempt": 12,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "abb375ebc534fd2f095bdfca87a7eb53b2151e0a90842469f5402b2b9d0120a6",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "owner-2",
    "attempt": 12,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "abb375ebc534fd2f095bdfca87a7eb53b2151e0a90842469f5402b2b9d0120a6",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "owner-1",
    "attempt": 13,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "83047c81e22f3bc79056204475d8617b342ea8b71289bf8374359559af33dbe1",
    "observed": "After the cyclop helper refactor, managed Codex ACP 2.14.1 and OpenCod",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged compl"
  },
  {
    "id": "owner-2",
    "attempt": 13,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "83047c81e22f3bc79056204475d8617b342ea8b71289bf8374359559af33dbe1",
    "observed": "After the cyclop helper refactor, managed Codex ACP 2.14.1 and OpenCod",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged compl"
  },
  {
    "id": "owner-1",
    "attempt": 14,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "2e2f70d0063bccae7b06b802ec76cf32df8fcb820b77431fe3860c17cba28757",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "owner-2",
    "attempt": 14,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "2e2f70d0063bccae7b06b802ec76cf32df8fcb820b77431fe3860c17cba28757",
    "observed": "Both routed owner scenarios and peer handling passed with the current ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "owner-1",
    "attempt": 15,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "c0cc2c5f277d6b9e7a90942094de2d8970898c9e2745db87681d1e3891133109",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "owner-2",
    "attempt": 15,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "c0cc2c5f277d6b9e7a90942094de2d8970898c9e2745db87681d1e3891133109",
    "observed": "Both routed owner scenarios and peer handling passed with the current ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "owner-1",
    "attempt": 16,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "158ac674663196e79d42df4325e6a0f8c80a0d35b2f072d85f287bb4c0057d5b",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 termi"
  },
  {
    "id": "owner-2",
    "attempt": 16,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "158ac674663196e79d42df4325e6a0f8c80a0d35b2f072d85f287bb4c0057d5b",
    "observed": "Both routed owner scenarios and peer handling passed with the current ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 termi"
  },
  {
    "id": "owner-1",
    "attempt": 17,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "c57e397f9ce31cf1a96101309e6fafbaf7844b61e01a26cb435c222ba08b8474",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesce"
  },
  {
    "id": "owner-2",
    "attempt": 17,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "c57e397f9ce31cf1a96101309e6fafbaf7844b61e01a26cb435c222ba08b8474",
    "observed": "Both routed owner scenarios and peer handling passed with the current ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order01-owner.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesce"
  },
  {
    "id": "owner-1",
    "attempt": 18,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "66cd7569c5a5a8f8c90451b0b2fa75282b5f387dc3f60393a3328fc83d708c1d",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order01-owner.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conf"
  },
  {
    "id": "owner-2",
    "attempt": 18,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "66cd7569c5a5a8f8c90451b0b2fa75282b5f387dc3f60393a3328fc83d708c1d",
    "observed": "Both routed owner scenarios and peer handling passed with the merged b",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order01-owner.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conf"
  },
  {
    "id": "owner-1",
    "attempt": 19,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "a7103395f255361e6edf5b509f21f782dbdbd0b48f655dec95fa30e0bb68bbf0",
    "observed": "Owner clients, lifecycle resume, five-package race and PostgreSQL receipt/handler selectors passed after merging current origin/main, with merged agentctl API built-in package/provider-replacement selectors and Go lint at 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-2",
    "attempt": 19,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "a7103395f255361e6edf5b509f21f782dbdbd0b48f655dec95fa30e0bb68bbf0",
    "observed": "Both routed owner scenarios and peer handling passed with the current merged base and shared wait/model/repository inputs; agentctl API merge selectors and Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-1",
    "attempt": 20,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "d741aab3f8cd2751d8852d486c3499f493f666858f58f06180d4effb7d096cc7",
    "observed": "Owner clients, lifecycle resume, five-package race and PostgreSQL receipt/handler selectors passed with the interleaved duplicate-tick hint claim fix and current declared inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-2",
    "attempt": 20,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "d741aab3f8cd2751d8852d486c3499f493f666858f58f06180d4effb7d096cc7",
    "observed": "Both routed owner scenarios and peer handling passed with the current shared wait claim/recovery inputs after the duplicate-tick fix; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-1",
    "attempt": 21,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "859ab95e62fa46ab5ce7b1b27b4f5bdaca5611a7e09885a07b6a15e034acef3b",
    "observed": "Managed Codex ACP 2.14.1 and OpenCode 2.6.3 owner journeys, fresh-transport lifecycle resume, owner-1/owner-2 and peer race cases, SQLite/PostgreSQL receipt-handler cases, and both same-step re-entry cases passed; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-2",
    "attempt": 21,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "859ab95e62fa46ab5ce7b1b27b4f5bdaca5611a7e09885a07b6a15e034acef3b",
    "observed": "Both owner scenarios passed in managed Codex ACP and OpenCode journeys, lifecycle resume, the five-package race, PostgreSQL receipt/handler coverage and same-step re-entry tests; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-1",
    "attempt": 22,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "68e0f5881880c2aa585edd1ff973a370671cbe0df055581116a81d93457ec17b",
    "observed": "Installed Codex ACP and OpenCode ACP exercised the initial owner, referenced owner, peer and retained conversation. Stale calls and legacy opt-outs behaved as expected. Both PTY cascades completed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-2",
    "attempt": 22,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "68e0f5881880c2aa585edd1ff973a370671cbe0df055581116a81d93457ec17b",
    "observed": "Installed Codex ACP and OpenCode ACP exercised the initial owner, referenced owner, peer and retained conversation. Stale calls and legacy opt-outs behaved as expected. Both PTY cascades completed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "owner-1",
    "attempt": 23,
    "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
    "digest": "463bfe95e3e2448fb27360641be7c6165d1be4d228f657f10d4162216da655e5",
    "observed": "Installed Codex ACP and OpenCode ACP exercised the initial owner, referenced owner, peer and retained conversation. Stale calls and legacy opt-outs behaved as expected. Both PTY cascades completed.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ]
  },
  {
    "id": "owner-2",
    "attempt": 23,
    "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
    "digest": "463bfe95e3e2448fb27360641be7c6165d1be4d228f657f10d4162216da655e5",
    "observed": "Installed Codex ACP and OpenCode ACP exercised the initial owner, referenced owner, peer and retained conversation. Stale calls and legacy opt-outs behaved as expected. Both PTY cascades completed.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/01-owner-pre-rebase-results.json"
    ]
  },
  {
    "id": "owner-1",
    "attempt": 24,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "1716faa90fbe987e7a4d7f251735e96127b3c051c7f03fd960af440af3c12a79",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Real Codex/OpenCode clients, lifecycle and PTY browser fixtures. Current scoped Go race selectors and changed-file lint.",
    "observed": "Routed owners, native reuse and replay remain covered. Both historical route cases passed with committed entry IDs and the same recipient assertions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-2",
    "attempt": 24,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "1716faa90fbe987e7a4d7f251735e96127b3c051c7f03fd960af440af3c12a79",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Real Codex/OpenCode clients, lifecycle and PTY browser fixtures. Current scoped Go race selectors and changed-file lint.",
    "observed": "Routed owners, native reuse and replay remain covered. Both historical route cases passed with committed entry IDs and the same recipient assertions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-1",
    "attempt": 25,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "3698be8745e816b9970c64e90f0f306085672c10446ab23ec50d78dc31cfa469",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Real Codex/OpenCode clients, lifecycle and PTY browser fixtures. Current scoped Go race selectors and changed-file lint. Current scoped Go verification on the rebased tree.",
    "observed": "The runtime fixture retains both catalog-event and workflow-invocation support. Managed Codex and OpenCode and the routed ownership checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-2",
    "attempt": 25,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "3698be8745e816b9970c64e90f0f306085672c10446ab23ec50d78dc31cfa469",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Real Codex/OpenCode clients, lifecycle and PTY browser fixtures. Current scoped Go race selectors and changed-file lint. Current scoped Go verification on the rebased tree.",
    "observed": "The runtime fixture retains both catalog-event and workflow-invocation support. Managed Codex and OpenCode and the routed ownership checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-1",
    "attempt": 26,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "6f5e2d4369c6b2329e51be7e978c5019f20f2a51bc54264b4176e3f8ee089371",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "The runtime fixture retains both catalog-event and workflow-invocation support. Managed Codex and OpenCode and the routed ownership checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-2",
    "attempt": 26,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "6f5e2d4369c6b2329e51be7e978c5019f20f2a51bc54264b4176e3f8ee089371",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "The runtime fixture retains both catalog-event and workflow-invocation support. Managed Codex and OpenCode and the routed ownership checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "owner-1",
    "attempt": 27,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "2d6593c88a6d2151e4a257f936a4659c7762b309aed14f9d3ccdbc677ea0aa72",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Existing ownership evidence was retained. The focused engine suite and repeated lifecycle race checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log": "53b5300ec545ea64d1e04678dd3eb12b4c028f5309c4019fd6df0dfc8e870aac"
    }
  },
  {
    "id": "owner-2",
    "attempt": 27,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "2d6593c88a6d2151e4a257f936a4659c7762b309aed14f9d3ccdbc677ea0aa72",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Existing ownership evidence was retained. The focused engine suite and repeated lifecycle race checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/managed-clients-final.log": "45062991e130e27330f997b300bb977d728f6adfa94fff0d50d8c285912f7e80",
      "/root/.cache/kdev-control/runs/pr6088-rebase/runtime-capability-final.log": "288d688bffb375c8dcb8e111d92805e5cec5b3ace45a8e81e21f3b795159c93c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-browser-receipt.log": "bc14b04e69e351e6d4be6fb9656f38747766f3bac2e23407dd58c0a98486c42a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-chromium.log": "c5b31c845eac10e246150977c635af7977c6b31dc2494e9ceb912ef6edc58c42",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-clients.log": "84dae573da4c104c65de9cf2d00d9d6e5f99a78346651a42750e17bcc4e58e5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-catalog.log": "8817a73ac6126a4af038852208aec024088a0e7806043b0e7275b52c6b06df3e",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log": "53b5300ec545ea64d1e04678dd3eb12b4c028f5309c4019fd6df0dfc8e870aac"
    }
  }
]
```
