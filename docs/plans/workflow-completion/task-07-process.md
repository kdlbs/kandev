---
id: "07-process"
specification_version: 1
title: "Recover owned job waits"
status: done
wave: 3
depends_on:
  - 06-wait
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-007
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-007.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 07 — Recover owned job waits

## Summary

Connect capability-tested job exit and lock grant events. Preserve identity and bounded log pointers while disconnected. Offer explicit unsupported results for shell-only work.

## In scope

Bind GetProcess to the lifecycle instance and require an exact instance header on supported reads. Simulate recycled ports and missing identity. Test the optional ticket observer with a fake and unsupported default. No new lock queue.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-007. Use deterministic fakes at external boundaries and the real consuming service.

## Out of scope

Stopping jobs or granting executor access.

## Acceptance

- Recover by stable handle with bounded result and authorized log reference. No relaunch, invented success or orphan wait.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/process_handlers.go",
    "apps/backend/internal/agent/runtime/agentctl/client_process.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_process_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/instance_guard.go",
    "apps/backend/internal/agentctl/server/api/processes.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agentctl/server/api/workflow_process_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/task/handlers/workflow_process_test.go",
    "apps/backend/internal/agentctl/server/api/processes_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_mcp_host_test.go",
    "apps/backend/internal/agentctl/server/api/agent_test.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_observation.go",
    "apps/backend/internal/agentctl/types/process_observation.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/lock_observer.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/process_runner.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_conditions_test.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_process.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/models/workflow_process.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/workflow/service/service.go"
  ],
  "scenarios": [
    {
      "id": "process-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-007.1"
      ],
      "owner": "07-process",
      "setup": "Managed test handle, queued lock, remote disconnect and unsupported executor",
      "action": "Observe exit before registration and after restart, reuse PID and lose capability",
      "expected": "Recover by stable handle with bounded result and authorized log reference. No relaunch, invented success or orphan wait",
      "check": "Go race test TestWorkflowProcess/process-1. Inspect independent readback and side-effect counts with the Verification command. Run a harmless custom repository test through the real local session process HTTP routes and agentctl. Discover its source via MCP, yield, restart the backend, release the job and verify one exit wake. Assert unsupported for ordinary OpenCode shell output.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowProcess with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_process_test.go`. A reused PID or a lock contender could wake the wrong session. Change instance and ticket independently, count starts and inspect ownership on log reads. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/agentctl/server/api ./internal/task/handlers -run '^TestWorkflowProcess$')
```

## Files likely touched

- `apps/backend/internal/task/handlers/process_handlers.go`
- `apps/backend/internal/agent/runtime/agentctl/client_process.go`
- `apps/backend/internal/orchestrator/workflow_wait.go`
- `apps/backend/internal/orchestrator/process_wait.go`
- `apps/backend/internal/orchestrator/workflow_process_test.go`

- `apps/backend/internal/agentctl/server/api/identity.go`
- `apps/backend/internal/agentctl/server/api/instance_guard.go`
- `apps/backend/internal/agentctl/server/api/processes.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agentctl/server/api/workflow_process_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/mcp/server/workflow_wait.go`
- `apps/backend/internal/task/handlers/workflow_process_test.go`
- `apps/backend/internal/agentctl/server/api/processes_test.go`

## Dependencies

06-wait

## Risks

A reused PID or a lock contender could wake the wrong session. Change instance and ticket independently, count starts and inspect ownership on log reads.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results





Pending.

```json
[
  {
    "id": "process-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "499b4877f81bb4be2cbbe55b5a89d0f10a5f2f34b9177049bf69992c35ab99f7",
    "command": "Three-package TestWorkflowProcess race selector from Verification",
    "observed": "The orchestrator, agentctl API and task handler packages reported TestWorkflowProcess/process-1 passing under race, covering early exit after restart, recycled PID/instance rejection, unsupported/lost recovery, exact-instance HTTP reads, bus/CAS dispatch and optional lock observer default unsupported.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order07-process-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order07-process-final.log": "54c73384d947e26e7a668a19124a84df2a83408c84d1dedf1f58b41cfae39398"
    },
    "verdict": "pass"
  },
  {
    "id": "process-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "7aa8c3d0efb41738ffc7167cc953851a37fc1b8970076f23084b0dc5ac781093",
    "command": "Three-package TestWorkflowProcess race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact three-package TestWorkflowProcess race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order07-process.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order07-process.log": "060ff7f3e3f4fd5c5d400ca2484db2dc9b4809f02aac25672d32fc8c5896182c"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "process-1",
    "attempt": 3,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "8ce727c09d16ca3568f7db05b6ff62a19960d53359d427d54d61ec92a098e818",
    "command": "Race-enabled TestWorkflowProcess selector from Verification",
    "observed": "The orchestrator, agentctl API and task handler TestWorkflowProcess race selector passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order07-process.log": "7f9043dc2fbf85929e34c4224ba97c6a7d476a62a06c45f320b68056d391e4b6"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  }
]
```
