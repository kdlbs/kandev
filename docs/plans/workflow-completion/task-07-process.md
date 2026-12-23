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
    "apps/backend/internal/agent/agents/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_process.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/lock_observer.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/process_runner.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_mcp_host_test.go",
    "apps/backend/internal/agentctl/server/api/agent_test.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/instance_guard.go",
    "apps/backend/internal/agentctl/server/api/processes.go",
    "apps/backend/internal/agentctl/server/api/processes_test.go",
    "apps/backend/internal/agentctl/server/api/workflow_process_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_observation.go",
    "apps/backend/internal/agentctl/types/process_observation.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/backendapp/workflow_conditions_test.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_registration_retry_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_process.go",
    "apps/backend/internal/orchestrator/workflow_process_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/workflow_verification.go",
    "apps/backend/internal/orchestrator/workflow_verification_test.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_hint_burst_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_short_deadline_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/handlers/process_handlers.go",
    "apps/backend/internal/task/handlers/workflow_process_test.go",
    "apps/backend/internal/task/models/workflow_process.go",
    "apps/backend/internal/task/models/workflow_verification.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/service/completion_gates.go",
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
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/agentctl/server/api ./internal/task/handlers ./internal/mcp/handlers -run '^(TestWorkflowProcess|TestWorkflowWait(ProcessRegistrationRetriesPendingTerminalHint|PendingRetriesSettleExhaustedBudget))$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/backendapp -run '^TestWorkflowCompletionPublicTools$/^public-process')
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
  },
  {
    "id": "process-1",
    "attempt": 4,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "68a557f4e515e3f5cb572e25bb8044263db60c246cfe787d2070bf8529fe2666",
    "command": "Race-enabled TestWorkflowProcess selector, public managed-process discover/register/restart/exit tools and changed-package lint from Verification",
    "observed": "TestWorkflowProcess race selectors passed and the public tools test started a real managed process, observed exact reads across reconnect/exit, released the job, woke once and returned unsupported fallback without direct references; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order07-process.log": "8e9875af2230f2399d3222a76289fa179bd2cedde31fa08598b886a713cdfa58"
    }
  },
  {
    "id": "process-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "1c829bdcbc55d39c2ef9b4ee77a81da474cfadab28e9afd485972b5a52dfb6d4",
    "command": "Race-enabled TestWorkflowProcess selector, public managed-process discover/register/restart/exit tools and changed-package lint from Verification",
    "observed": "After helper refactors, TestWorkflowProcess race selectors and public managed-process discover/register/restart/exit/unsupported flows passed again; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order07-process.log": "b7a040a28d9cd2fb6236846557c7bfd34bdc2d823345451b53edc171466fd096"
    }
  },
  {
    "id": "process-1",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "3591dae21a3de0d826a17705f560b58e64e519f87c04bef53ff565dc72703966",
    "command": "Three-package TestWorkflowProcess race selector and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API and task handlers, including short-deadline scheduled recovery preserving the event slot and an in-flight read observing terminal exit once with no duplicate wake; public discover/register/reconnect/exit/unsupported flows passed; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order07-process.log": "f6ad2fc717612e11e6de83dd107b45f90a3d5546094faf4f3cfe0fdf04b71b78"
    }
  },
  {
    "id": "process-1",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "a724686902be512d1fde0fa5d516bef341096b3466a7b83a48c8f8017264cb07",
    "command": "Three-package TestWorkflowProcess race selector and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API and task handlers, including short-deadline startup/scheduled recovery, a stale scheduled snapshot re-read after a terminal hint, and an in-flight read observing terminal exit once with no duplicate wake; public discover/register/reconnect/exit/unsupported flows passed; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order07-process.log": "e99cf8f4d053d1e38d4119d80dd8ce0465ad4379d253367ee838e2dccfe8bc70"
    }
  },
  {
    "id": "process-1",
    "attempt": 8,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "6c259ee79adec6055a45b76a6cfb29f85f9bd0e7a5aa9276837d911ac2b3f23d",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration retry and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API, task handlers and MCP handlers, including stale-instance filtering, running/replayed process hints preserving terminal capacity, repeated startup coalescing with registration charged, actual exit wake once and pending hints surviving competing lease release; public discover/register/reconnect/exit/unsupported flows passed; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order07-process.log": "9c9b4376105993569055442a1b9f19096861c68df620fb5377c1b34ebd9f0b1b"
    }
  },
  {
    "id": "process-1",
    "attempt": 9,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "021af5f9c71e10457066d8690f2129025f8f64b6dd86108b3ecaa4f048af791f",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration/retry settlement and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API, task handlers and MCP handlers, including stale-instance filtering, running/replayed process hints preserving terminal capacity, repeated startup coalescing with registration charged, process running plus replayed stale terminal hints plus real exit delivering actual exit once continuous and restarted, pending hints surviving competing lease release, and exhausted pending retries settling consistently; public discover/register/reconnect/exit/unsupported flows passed; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicate verification/process observations before terminal budget spend, retained authoritative revalidation and bounded capacity, settled pending retries consistently, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order07-process.log": "d16acbc30141112ad7e3eb9e12d07851377f0299f2836a7ed155491538d31226"
    }
  },
  {
    "id": "process-1",
    "attempt": 10,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "559b94d541ef3713c012f4c40773ccb5a0f926a56c0eeeb3a3e6cf82b62c0200",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration/retry settlement and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API, task handlers and MCP handlers, including 32-replay continuous healthy/transient bursts with one actual observer Get and one eventual actual exit wake, concurrent bursts sharing one observation lease, durable replay across restart, stable event-ID distinction for genuine changes, and fresh unversioned fallback bounded by actual observer calls with pending recovery delivering the real exit once; public managed-process flows and Go lint passed with 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order07-process.log": "e8ca3fd097f169003d5e28638db448ea6f04af2c45768b7bd93cdc1dec60e253"
    }
  },
  {
    "id": "process-1",
    "attempt": 11,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "cc000bb651fb4f58b4e3ac41aacdbb24507d870572b14a34f5ca5f2045bbca9f",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration/retry settlement and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API, task handlers and MCP handlers including pending terminal refresh after actual startup/registration+probe/replay, stable legacy hint identities, bounded observer calls and actual exit delivery once. Expired process waits now report that the process may still be running and never claim a finished exit or log result. Public managed-process flows and Go lint passed with 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log": "408454bd41c6d0ea69b22a650a4892705e07770b4da6fb4fa4eef2f03175dff1"
    }
  },
  {
    "id": "process-1",
    "attempt": 12,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "8e908d14b12cf0595875f98e7c19c274bf49788a416005f7ea8378ede33eda76",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration/retry settlement and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race after merging current origin/main, including pending terminal refresh, stable hint identities, deadline timeout messages and actual exit delivery once; public process flows and Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log": "9f4c6becad45e3befcbcff5ca02fe98d454ed0b8dccf7d1200028bf259b51daf"
    }
  },
  {
    "id": "process-1",
    "attempt": 13,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "ee88ef9763a9eb0089d077f755113086b2d723cb972a8a603c080a9bc3497605",
    "command": "Four-package TestWorkflowProcess race selector including MCP registration/retry settlement and public managed-process selector from Verification",
    "observed": "TestWorkflowProcess passed under race across orchestrator, agentctl API, task handlers and MCP handlers. Duplicate same-key process hints after a running observation coalesce without scheduling a reserved refresh; interleaved continuous/restart cases deliver process:exited:0 after the fresh event with bounded actual reads and unchanged-tick evaluation capacity preserved. Failed/in-flight observations still mark pending retry, transient restart and no-new-hint recovery remain green, prechecked terminal results survive exhausted budget, and duplicate wake bounds hold. Public process flows and Go lint passed with 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order07-process.log": "13a1145bf161aa55db31abff14a94831adf8c879ccb37abbb2aae670599440ca"
    }
  },
  {
    "id": "process-1",
    "attempt": 14,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "687d3cac1b58f397bd105a0d4ff467ffb794a357ac02e4b1974421b9867cdc32",
    "command": "Orchestrator, agentctl API, task handler and MCP TestWorkflowProcess race selectors from Verification",
    "observed": "Process ownership, instance identity, terminal result/log retention and MCP registration retry selectors passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed process evidence against the current owner and wait inputs.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "process-1",
    "attempt": 15,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "3441975ea561ab747b9ee5109ce90d718cd98cc5ed547945c0aad60013691532",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "Managed process identity, public process tools and registration versus terminal-event races passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked against main 4efb6ccd6a16.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log": "e78f2ca9088c77f319bb524aa901f46922cf523eee4b46a7e014ef680c96af0c"
    }
  }
]
```
