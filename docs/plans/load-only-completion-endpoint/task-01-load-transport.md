---
id: "01-load-transport"
specification_version: 1
title: "Attach the endpoint to load-only agents"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
---

# Task 01: Attach the endpoint to load-only agents

## Summary

Let an agent that advertises only `session/load` complete a step from any routed prompt, by restoring its conversation on a fresh process with the new endpoint. Restart only when nothing the process started can still be running, and report attachment only after the client connects.

## In scope

- The new binding path, the replacement probe with its baseline, and the handshake result.
- The typed unattached reason and its warning log.
- Mock agent support for connecting during `session/load`.

## Out of scope

- Holding prompts, notices and refusal messages, which task 02 owns.
- Reattachment for Codex, OpenCode and agents with `session/resume`.

## Acceptance

- A load-only owner and a load-only referenced recipient each complete a step from a reused conversation.
- The process is never stopped while work from any of its turns is live, or when that is unknown.
- Neither a failed restore nor a load without a handshake is recorded as attached.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6390.json",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workflow_invocation_load_test.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/background_probe.go",
    "apps/backend/internal/agent/runtime/agentctl/background_probe_test.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads_linux.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads_windows.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads_test.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads_linux_test.go",
    "apps/backend/internal/agentctl/server/process/provider_workloads_windows_test.go",
    "apps/backend/internal/agentctl/server/process/probe/provider.go",
    "apps/backend/internal/agentctl/server/process/probe/provider_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/provider_replacement.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/turn_started_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/provider_admission.go",
    "apps/backend/internal/agentctl/server/api/provider_admission_test.go",
    "apps/backend/internal/agentctl/server/api/replacement_probe.go",
    "apps/backend/internal/agentctl/server/api/replacement_probe_test.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/mcp/server/workflow_invocation.go",
    "apps/backend/internal/mcp/server/workflow_invocation_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/backend/cmd/mock-agent/SCENARIOS.md",
    "apps/backend/cmd/mock-agent/script.go",
    "apps/backend/cmd/mock-agent/provider_workload.go",
    "apps/backend/cmd/mock-agent/provider_workload_test.go",
    "apps/backend/cmd/mock-agent/mcp_client.go",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/pty-compatibility.yml",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/full-ci-gate.py",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-load-only-completion.helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-load-only-completion.spec.ts"
  ],
  "scenarios": [
    {
      "id": "earlier-work",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "risk": "high",
      "cadence": "early",
      "setup": "Run a real agent process through the ACP v1 adapter. Turn A starts a long job. Repeat with a detached job.",
      "action": "Dispatch turn B, probe before turn C, end the job, then probe again. Also probe with an unreadable marker and with a probe error.",
      "expected": "The probe reports live before B and C while A's job runs, then settled. An unreadable marker and an error are never settled. A process that has had no prompt reports settled.",
      "check": "TestReplacementProbeCoversEarlierTurns",
      "surfaces": []
    },
    {
      "id": "load-only-attach",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "Register a custom ACP agent whose client advertises only session/load, with an idle conversation and a settled probe.",
      "action": "Bind two consecutive turns with SetWorkflowInvocationID.",
      "expected": "Each turn attaches after stop, configure, start and one session/load. Every load carries that turn and the original native conversation ID. session/new is never sent. An agent without native restore returns unsupported and is not restarted.",
      "check": "TestSetWorkflowInvocationIDRestoresLoadOnlyAgent and TestSetWorkflowInvocationIDKeepsUnsupportedConversationUsable",
      "surfaces": []
    },
    {
      "id": "probe-gate",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "Use the same agent with a probe that returns live, unknown, an error, a timeout or unknown action.",
      "action": "Bind a turn for each result, then bind once more after settled.",
      "expected": "Live returns background_work and the others return unverified. None sends a stop or changes the execution. The bind after settled attaches.",
      "check": "TestSetWorkflowInvocationIDKeepsBackgroundWork",
      "surfaces": []
    },
    {
      "id": "handshake",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "Let session/load succeed while the client never connects to the new route, or connects only to the old one.",
      "action": "Bind a turn, then connect to the new route late.",
      "expected": "The bind returns unverified and the turn is not recorded as attached. The late connection still resolves to that turn.",
      "check": "TestSetWorkflowInvocationIDRequiresHandshake and TestWorkflowInvocationHandshake",
      "surfaces": []
    },
    {
      "id": "failed-restore",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "Let the stop succeed and session/load fail.",
      "action": "Bind a turn as part of a prompt dispatch.",
      "expected": "No prompt and no session/new are sent, and nothing is recorded as attached. The session shows the existing recovery state and keeps its native conversation ID.",
      "check": "TestSetWorkflowInvocationIDFailedRestore",
      "surfaces": []
    },
    {
      "id": "task-moves",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "Create Plan with profile A, Implement with profile B, and Review that targets the initial session. All three wait for the completion signal. Use the load-only mock agent.",
      "action": "Complete Plan from its second prompt, complete Implement, then complete Review from its automatic step prompt in the reused session.",
      "expected": "Each signal moves the task once. A signal from Implement's session during Review is refused and does not move it. The native conversation ID is proved by load-only-attach.",
      "check": "workflow-load-only-completion.spec.ts, reused owner test, in the chromium project",
      "surfaces": []
    },
    {
      "id": "work-survives",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-load-transport",
      "setup": "In a routed step, let the mock agent start a long job in turn A.",
      "action": "Send prompts B and C by hand while the job runs. End the job, then send prompt D that signals completion.",
      "expected": "B and C are answered by the same agent process and the job keeps running. D runs in a new process and moves the task.",
      "check": "workflow-load-only-completion.spec.ts, background work test, in the chromium project",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with `earlier-work`, because the whole approach depends on it. Confirm that it fails with the existing `agent.background.probe`, which reports settled before turn C. Then write `load-only-attach` and confirm that the turn stays on the previous endpoint. The most likely mistake is attaching the endpoint in the backend while the agent still uses its old connection. `task-moves` exposes that with a real agent process.

Run the commands in order.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'ReplacementProbe|BackgroundProbe|ProviderReplacement' ./internal/agentctl/server/api)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TurnStart|WorkBaseline' ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'WorkflowInvocation' ./internal/mcp/server)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'WorkflowInvocation|SessionMCP|Restart' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'ReplacementBackgroundWorkloads|ProviderProbe|ProviderWorkload|SessionLoadFlags' ./internal/agent/runtime/agentctl ./internal/agentctl/server/process/probe ./cmd/mock-agent)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-load-only-completion.spec.ts)
git diff --check
```

The CI Windows and macOS jobs cover the platform probes. Confirm that they run these packages before relying on them.

## Files likely touched

- The files listed in the scenario inputs.

## Dependencies

None.

## Risks

- The replacement probe must stay available while other provider operations are blocked, as `agent.background.probe` is.
- Connecting the mock agent during `session/load` can change MCP evidence in existing E2E tests. Provide a flag to turn it off, which task 02 also needs.

## Parallelism

`sequential`

## Inputs

- `workflow-endpoint-reattachment.md`, and "Real adapter boundary and rollout" in `workflow-completion.md`.
- `TestSetWorkflowInvocationIDResumesCodexOnFreshTransport` and `newRestartMockAgentctlServer` for the restart pattern.
- `probe_realtree_test.go` and `provider_workloads_test.go` for tests with real processes.
- `RecordedProviderSettlementStart` in the ACP v2 adapter, which already covers a whole process.
- Move the "cold load only" case, which asserts the old behavior, to the new test. Keep a load-only case without native restore, for example `droid-acp`.
- `createWorkflowPeerResumeScenario` for the Plan, Implement and Review steps, and `e2e:mcp:kandev:<tool>(<json>)` in `apps/backend/cmd/mock-agent/script.go`.

## Results

```json
[
  {
    "id": "earlier-work",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended. ACP turn-start/work-baseline checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/01-api.log": "5dd2210b13afd3dc84d9db05787e5cf7ec154adc7f1047e4ae02ec7859a8785b",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/02-acp.log": "866d5d79b91b019038534840b1aa1994653f5935a726c84380c8b0fb103ea68e"
    },
    "verdict": "pass"
  },
  {
    "id": "load-only-attach",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "Two consecutive turns reattached through session/load and completed the lifecycle tests without creating a new native conversation.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log": "06de4c3307e0a6627eaee56d437eb7e627b90e861add04b64d8ee511ab4d9a48"
    },
    "verdict": "pass"
  },
  {
    "id": "probe-gate",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "71b2e1ab16ca15a96a883a701df526abf6dcc83b8add9fa7a75d3d88a113df48",
    "observed": "The process-level test found KANDEV_PROVIDER_WORKLOAD_ID inherited from the host in the workspace command environment.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-current/05-linux-process-probe-first-failure.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-current/05-linux-process-probe-first-failure.log": "4fcc31b1137326fa35da6685cc9b0f4d06636718fd6e39f550df07a95f277483"
    },
    "verdict": "fail",
    "resolution": "The test inherited the runner's workload marker. Re-running with env -u KANDEV_PROVIDER_WORKLOAD_ID passed; the current manifest also includes that clean-host check."
  },
  {
    "id": "probe-gate",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "71b2e1ab16ca15a96a883a701df526abf6dcc83b8add9fa7a75d3d88a113df48",
    "observed": "With the inherited marker removed, the process probe classified workspace work as settled and an orphaned provider workload as live.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-current/06-linux-process-probe-cleared-env.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-current/06-linux-process-probe-cleared-env.log": "f1f7168b8f0d9354b0bc2abbc7487dc1e23fa421dba18096621726191a37d248"
    },
    "verdict": "pass",
    "resolution": "The first failure was caused by the runner's inherited marker; the same regression passed with that variable removed."
  },
  {
    "id": "probe-gate",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "The API probe, Linux process probe, workflow syntax check and workflow contract tests passed. Windows and macOS jobs now run their platform-specific provider probe tests when the relevant sources change.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/07-workflow-validation.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/08-workflow-contract.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/01-api.log": "5dd2210b13afd3dc84d9db05787e5cf7ec154adc7f1047e4ae02ec7859a8785b",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log": "83544d0a2de6a28ab015518470a29ef160f2e836b5ece0e57b9632f080e2bd80",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/07-workflow-validation.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/08-workflow-contract.log": "82a148f202519a898528fb12c3befcce64246bf095d547bc64314f14e5bda1b5"
    },
    "verdict": "pass",
    "resolution": "Repeated the process-level check and workflow validation after expanding the manifest inputs; both remained green."
  },
  {
    "id": "handshake",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "A load that did not connect returned unverified, and a late connection still resolved to its bound turn.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/03-mcp-server.log": "9b7cd2d9e2b9da28cc9e05be63655d0e8ad5ee67407647e0f6d760d0792b2383",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log": "06de4c3307e0a6627eaee56d437eb7e627b90e861add04b64d8ee511ab4d9a48"
    },
    "verdict": "pass"
  },
  {
    "id": "failed-restore",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "The failed restore did not dispatch the prompt or create a new native conversation, and retained its recovery state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/04-lifecycle.log": "06de4c3307e0a6627eaee56d437eb7e627b90e861add04b64d8ee511ab4d9a48"
    },
    "verdict": "pass"
  },
  {
    "id": "task-moves",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "The reused owner completed Plan, Implement and Review in sequence; a prior step owner could not advance Review.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/06-e2e.log": "1a4378527156cc0db3bb198300d0c47821cbd329070dc4c0d085719d323b539b"
    },
    "verdict": "pass"
  },
  {
    "id": "work-survives",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "b8b0f6c65cc653011e7740f64392839babd526440794caa0b10d85f6bc6a84e3",
    "observed": "Manual prompts B and C were accepted by the same process while its long job stayed live; prompt D ran after settlement and advanced the task.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/06-e2e.log": "1a4378527156cc0db3bb198300d0c47821cbd329070dc4c0d085719d323b539b"
    },
    "verdict": "pass"
  },
  {
    "id": "earlier-work",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended; the ACP turn-start and work-baseline checks passed on the current candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/01-api.log": "a0fb767dba02cdfbce4d64d99f9cba845d688f0021ed195e1fab79b86e484b62",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/02-acp.log": "266fd4af10dee8fc6508a200be53d25a6e378c87c1f427653ee98bcaede9fc54"
    },
    "verdict": "pass",
    "resolution": "Refreshed both transport-boundary checks after the later lifecycle and MCP route changes."
  },
  {
    "id": "load-only-attach",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "Two consecutive routed turns restored through session/load, retained the native conversation, and attached only after the new endpoint handshake.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log": "f861ab4d1e3f4e0a76b3544c757453710e025f5577321cb907e15cc8ba14d097"
    },
    "verdict": "pass",
    "resolution": "Refreshed lifecycle evidence after the typed unattached-session handling change."
  },
  {
    "id": "probe-gate",
    "attempt": 4,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "The API and lifecycle binding cases and the Linux provider workload probe passed; live, unknown, and settled results kept the restart gate fail-closed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/01-api.log": "a0fb767dba02cdfbce4d64d99f9cba845d688f0021ed195e1fab79b86e484b62",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log": "f861ab4d1e3f4e0a76b3544c757453710e025f5577321cb907e15cc8ba14d097",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log": "83544d0a2de6a28ab015518470a29ef160f2e836b5ece0e57b9632f080e2bd80"
    },
    "verdict": "pass",
    "resolution": "Rechecked the binding and provider probe against the current work-order digest; the runner-marker failure and its cleared-environment pass remain in attempts 1 and 2."
  },
  {
    "id": "handshake",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "A load without initialization remained unverified, the old route did not prove the new turn, and the late current-route handshake resolved to its bound turn.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/03-mcp-server.log": "42d48f13750935462bdae4580481d4ad41c5ce32519603add52804a77a9c2711",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log": "f861ab4d1e3f4e0a76b3544c757453710e025f5577321cb907e15cc8ba14d097"
    },
    "verdict": "pass",
    "resolution": "Refreshed MCP route-token and lifecycle handshake checks after adding verified late-connection completion proof."
  },
  {
    "id": "failed-restore",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "A failed restore did not dispatch the prompt or create a new native conversation and kept the existing recovery state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/04-lifecycle.log": "f861ab4d1e3f4e0a76b3544c757453710e025f5577321cb907e15cc8ba14d097"
    },
    "verdict": "pass",
    "resolution": "Refreshed the failure-path lifecycle check after unattached restores were separated from true restore failures."
  },
  {
    "id": "task-moves",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "The reused load-only owner completed Plan, Implement, and Review once each; a prior-step owner could not advance Review.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/06-e2e.log": "364ce4a52fa70a8c428f59400763fbba7b85242d14f4c96efecb5f5d728865bf"
    },
    "verdict": "pass",
    "resolution": "Reran the load-only completion browser journey on the current integrated candidate."
  },
  {
    "id": "work-survives",
    "attempt": 2,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "ec1a2078da8202da9d7097e2d61061ee59ba874ca2967468de1f2991d0ad74aa",
    "observed": "Manual turns B and C were accepted while the same process kept turn A work live; after settlement, prompt D ran in a new process and advanced the task.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-02/06-e2e.log": "364ce4a52fa70a8c428f59400763fbba7b85242d14f4c96efecb5f5d728865bf"
    },
    "verdict": "pass",
    "resolution": "Reran the background-work browser journey on the current integrated candidate."
  },
  {
    "id": "earlier-work",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended; the ACP turn-start and baseline tests passed on the formatted candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/01-api.log": "d06d2972c4df459c45585546511d5c1e9ae3f1b19451d87381c6dfccdd5f3262",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/02-acp.log": "68bb3408c51f769b356a9bd629eebe67453c977a908c79efc176bc7270b0463d"
    },
    "verdict": "pass",
    "resolution": "Refreshed the ordered Task 01 checks after the E2E helper formatting change; the backend files and their assertions were unchanged."
  },
  {
    "id": "load-only-attach",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "Two consecutive routed turns restored through session/load, retained the native conversation, and attached only after handshake.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log": "08022ec086f7f38a31a18c041d5ccaff4dd7b247c108c0cb7fc2fd5071118dc5"
    },
    "verdict": "pass",
    "resolution": "Reran the focused lifecycle package checks on the final Task 01 input set."
  },
  {
    "id": "probe-gate",
    "attempt": 5,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "API binding, lifecycle gate, and Linux provider workload probe checks passed; live, unknown, and settled results kept the restart gate fail-closed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/01-api.log": "d06d2972c4df459c45585546511d5c1e9ae3f1b19451d87381c6dfccdd5f3262",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log": "08022ec086f7f38a31a18c041d5ccaff4dd7b247c108c0cb7fc2fd5071118dc5",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-final/05-linux-process-probe.log": "83544d0a2de6a28ab015518470a29ef160f2e836b5ece0e57b9632f080e2bd80"
    },
    "verdict": "pass",
    "resolution": "Refreshed API and lifecycle checks on final inputs and reused the still-current Linux process probe proof because its inputs were unchanged."
  },
  {
    "id": "handshake",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "A load without initialization remained unverified, the old route did not prove the new turn, and a late current-route handshake resolved to its bound turn.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/03-mcp-server.log": "9155a5a2b58aaa723926694b984aafefed89a7f55f88a1a192c227c5a5c5475a",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log": "08022ec086f7f38a31a18c041d5ccaff4dd7b247c108c0cb7fc2fd5071118dc5"
    },
    "verdict": "pass",
    "resolution": "Reran MCP server and lifecycle handshake checks after final formatting."
  },
  {
    "id": "failed-restore",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "A failed restore did not dispatch the prompt or create a new native conversation and kept the existing recovery state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/04-lifecycle.log": "08022ec086f7f38a31a18c041d5ccaff4dd7b247c108c0cb7fc2fd5071118dc5"
    },
    "verdict": "pass",
    "resolution": "Reran the lifecycle failure-path check on final inputs."
  },
  {
    "id": "task-moves",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "The reused load-only owner completed Plan, Implement, and Review once each; a prior-step owner could not advance Review.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/06-e2e.log": "44bb708ffa88f0431455e1e849eb10b3264a0df04214e893fe6a03a6f2211022"
    },
    "verdict": "pass",
    "resolution": "Reran both load-only browser cases after formatting the declared shared E2E helper."
  },
  {
    "id": "work-survives",
    "attempt": 3,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "39a9179296cc65af383e4185e34013c5f40b8f839d6ca650d8fb76f8bc82a647",
    "observed": "Manual turns B and C were accepted while the same process kept turn A work live; after settlement, prompt D ran in a new process and advanced the task.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/06-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task01-refresh-03/06-e2e.log": "44bb708ffa88f0431455e1e849eb10b3264a0df04214e893fe6a03a6f2211022"
    },
    "verdict": "pass",
    "resolution": "Reran both load-only browser cases after formatting the declared shared E2E helper."
  },
  {
    "id": "earlier-work",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended; the ACP turn-start and baseline regressions passed on the rebased candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/01-api.log": "d5ece64d814de6095ce2514b0d0c225d8d3ff5c09c314863e2c0b1cf9766ba91",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/02-acp.log": "e56515ad729a8a77c9a720005f0d5b6bee137f30052cf85ce84d7c9dc3c5ee24"
    },
    "verdict": "pass",
    "resolution": "Refreshed replacement-probe and ACP evidence after rebasing onto current origin/main."
  },
  {
    "id": "load-only-attach",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "Two consecutive routed turns restored through session/load, retained the native conversation, and attached only after handshake; the load-only mock client tests passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/06-mock-agent.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log": "527f491905950a2862aedab0392b0b217d3e2ea2417ddf6af1676c1ef3209de9",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/06-mock-agent.log": "71fcbbd65a2a927a0d04f4d8255bba7b7ea90dabe043f94e16adb15d05ba424c"
    },
    "verdict": "pass",
    "resolution": "Refreshed load-only lifecycle and mock-agent evidence on the rebased candidate."
  },
  {
    "id": "probe-gate",
    "attempt": 6,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "API, lifecycle, and Linux provider-workload probe checks passed; live, unknown, and settled results kept the restart gate fail-closed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/05-process-probe.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/01-api.log": "d5ece64d814de6095ce2514b0d0c225d8d3ff5c09c314863e2c0b1cf9766ba91",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log": "527f491905950a2862aedab0392b0b217d3e2ea2417ddf6af1676c1ef3209de9",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/05-process-probe.log": "685698b449b6d4bc0177915c280c04350204a85e07e1b343172f7f4b32d3c55f"
    },
    "verdict": "pass",
    "resolution": "Revalidated probe gates and provider-workload detection on current inputs."
  },
  {
    "id": "handshake",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "The MCP server and lifecycle checks confirmed a load without initialization remained unverified, the old route did not prove the new turn, and a late current-route handshake resolved to its bound turn.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/03-mcp-server.log": "33117ced90f420e141c616574646112628e5bca4562e432c9a9fc00ce6231a8c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log": "527f491905950a2862aedab0392b0b217d3e2ea2417ddf6af1676c1ef3209de9"
    },
    "verdict": "pass",
    "resolution": "Refreshed MCP route-token and lifecycle handshake checks after rebasing."
  },
  {
    "id": "failed-restore",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "A failed restore did not dispatch the prompt or create a new native conversation and kept the existing recovery state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log": "527f491905950a2862aedab0392b0b217d3e2ea2417ddf6af1676c1ef3209de9"
    },
    "verdict": "pass",
    "resolution": "Reran the lifecycle failure-path check on the rebased candidate."
  },
  {
    "id": "task-moves",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "The managed Chromium journey moved Plan, Implement, and Review from their owned reused conversations exactly once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log": "50b30b5e8401b9675f3110803a3f7da1c87eaf30064ba24495dc4fc0cb9dd7b6"
    },
    "verdict": "pass",
    "resolution": "Reran the managed load-only workflow journey after rebasing; the desktop build and browser run passed."
  },
  {
    "id": "work-survives",
    "attempt": 4,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "c954491066af4f568f36c08fd22982ba6cebbaf692a49a5a6abdd71f803d3cc5",
    "observed": "Manual turns were accepted while earlier provider work stayed live; after settlement, the next prompt ran in a new process and advanced the task.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log": "50b30b5e8401b9675f3110803a3f7da1c87eaf30064ba24495dc4fc0cb9dd7b6"
    },
    "verdict": "pass",
    "resolution": "Reran the background-work browser journey on the rebased candidate."
  },
  {
    "id": "earlier-work",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended; the ACP turn-start and baseline regressions passed on the latest-main candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/01-api.log": "90a615cd8838b0690e1131bff882940364c1dff098acb3a3dc75b3f6e7793146",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/02-acp.log": "2adeaa9d49bea03db8ad15f4dc7aabfb82bcb0acf13488b5c923820b62d5f7cb"
    },
    "verdict": "pass",
    "resolution": "Refreshed replacement-probe and ACP evidence after integrating the latest workflow changes from origin/main."
  },
  {
    "id": "load-only-attach",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "Two consecutive routed turns restored through session/load, retained the native conversation, and attached only after handshake; load-only mock-agent checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/06-mock-agent.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log": "17a92aa5030e0af20169eb9e66cf3aa4d73e7a672e8cc4c64134cc66af77d3b0",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/06-mock-agent.log": "99f1e9d4da486858c258444dba7054b8a771e5c3ff50cf0f42f79f21c4f10028"
    },
    "verdict": "pass",
    "resolution": "Refreshed load-only lifecycle and mock-agent evidence on the latest-main candidate."
  },
  {
    "id": "probe-gate",
    "attempt": 7,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "API, lifecycle, and Linux provider-workload probe checks passed; live, unknown, and settled results kept the restart gate fail-closed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/05-process-probe.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/01-api.log": "90a615cd8838b0690e1131bff882940364c1dff098acb3a3dc75b3f6e7793146",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log": "17a92aa5030e0af20169eb9e66cf3aa4d73e7a672e8cc4c64134cc66af77d3b0",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/05-process-probe.log": "685698b449b6d4bc0177915c280c04350204a85e07e1b343172f7f4b32d3c55f"
    },
    "verdict": "pass",
    "resolution": "Revalidated probe gates and provider-workload detection on current inputs."
  },
  {
    "id": "handshake",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The MCP server and lifecycle checks confirmed a load without initialization remained unverified, the old route did not prove the new turn, and a late current-route handshake resolved to its bound turn.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/03-mcp-server.log": "baff3016411428b2853154808a010c88f9dbe2bfd1698305e8c058913d7a53bb",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log": "17a92aa5030e0af20169eb9e66cf3aa4d73e7a672e8cc4c64134cc66af77d3b0"
    },
    "verdict": "pass",
    "resolution": "Refreshed MCP route-token and lifecycle handshake checks after integrating latest main."
  },
  {
    "id": "failed-restore",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "A failed restore did not dispatch the prompt or create a new native conversation and kept the existing recovery state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log": "17a92aa5030e0af20169eb9e66cf3aa4d73e7a672e8cc4c64134cc66af77d3b0"
    },
    "verdict": "pass",
    "resolution": "Reran the lifecycle failure-path check on the latest-main candidate."
  },
  {
    "id": "task-moves",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The managed Chromium journey moved Plan, Implement, and Review from their owned reused conversations exactly once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log": "22318492ef6fcb3d5ad32b4e22234a477dec9f2a64c710071d45cfa4891a6a9d"
    },
    "verdict": "pass",
    "resolution": "Reran the managed load-only workflow journey after the latest rebase; desktop builds and browser tests passed."
  },
  {
    "id": "work-survives",
    "attempt": 5,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "Manual turns were accepted while earlier provider work stayed live; after settlement, the next prompt ran in a new process and advanced the task.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log": "22318492ef6fcb3d5ad32b4e22234a477dec9f2a64c710071d45cfa4891a6a9d"
    },
    "verdict": "pass",
    "resolution": "Reran the background-work browser journey against the latest-main candidate."
  },
  {
    "id": "earlier-work",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The replacement probe kept earlier-turn work live and returned settled only after it ended; the ACP work-baseline regressions also passed on the current candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/01-api.log": "5ffbf1f18ac8f4350f148ae63badab13799dadcfa774c9efc2cd700f9657c973",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log": "1f5d8ec0575327234556818bc4074f464e4b7b34333da4842509fdd3e66c93ac"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "load-only-attach",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The ACP transport and lifecycle regressions passed for load-only reattachment, preserving the existing conversation across consecutive turns.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log": "1f5d8ec0575327234556818bc4074f464e4b7b34333da4842509fdd3e66c93ac",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log": "e248ed438474a04473684e813f42e00814cbd19cc74957dd689df0580c0dbc27"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "probe-gate",
    "attempt": 8,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The API, provider process probe, mock-agent, and workflow-contract regressions passed; Windows and macOS provider probe workflow contracts remain covered.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/01-api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/05-process-probe.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/06-mock-agent.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/18-workflow-contract.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/01-api.log": "5ffbf1f18ac8f4350f148ae63badab13799dadcfa774c9efc2cd700f9657c973",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/05-process-probe.log": "08789684858deff25dc8659df34ceb718b9bb6d26b894cbc43afa80994913cec",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/06-mock-agent.log": "595b430be6199f32d564e17fc841f435cf71ede79d72256b1b40ad5f0fa0a01d",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/18-workflow-contract.log": "be87256d9268ac759f0a5c6d3395f5a7a7d8dfc2f8d4423632e6a1e809b4d309"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "handshake",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "MCP invocation and lifecycle handshake regressions passed, covering late connection and endpoint ownership on the current candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/03-mcp-server.log": "33117ced90f420e141c616574646112628e5bca4562e432c9a9fc00ce6231a8c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log": "e248ed438474a04473684e813f42e00814cbd19cc74957dd689df0580c0dbc27"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "failed-restore",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "Lifecycle and ACP regressions passed for failed native restore, preserving the existing recovery path without creating a replacement conversation.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/02-acp.log": "1f5d8ec0575327234556818bc4074f464e4b7b34333da4842509fdd3e66c93ac",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log": "e248ed438474a04473684e813f42e00814cbd19cc74957dd689df0580c0dbc27"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "task-moves",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The managed Chromium build and workflow journey passed: Plan, Implement, and Review moved from their owned reused conversations exactly once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log": "b7319a2c204e4f5a5ec913aa38b71c3a194b9150ba6a125d996a536a5b681b5e"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "work-survives",
    "attempt": 6,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "85a3e6393c604a442895aa763980bf4f5e3623162a856d7ee2f41fead738c18d",
    "observed": "The managed Chromium background-work journey passed: earlier work survived prompts B and C, then a later prompt completed the step.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log": "b7319a2c204e4f5a5ec913aa38b71c3a194b9150ba6a125d996a536a5b681b5e"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "earlier-work",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "Fresh replacement-probe and ACP turn-baseline regressions passed on the integrated candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/api.log": "6ea7d0625d8788ac38e8e7f83d41f51d3520f6c1060764a61026be69e2cb9d78",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log": "c8dd21a256f976e27b3358ce5dd518e426173f111ad41cfdc003d911c8030cb0"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "load-only-attach",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "ACP and lifecycle reattachment regressions passed for consecutive session/load turns.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log": "c8dd21a256f976e27b3358ce5dd518e426173f111ad41cfdc003d911c8030cb0",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log": "564ab7e3a29e5717a910f888528102c94b6d42fbd24ec69a82c04c7a1f4dcd8a"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "probe-gate",
    "attempt": 9,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "API, process-probe, mock-agent, exact workflow-pin, and backend workflow-contract checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/api.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/process-delivery.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/process-delivery-clean.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mock-agent.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/19-full-ci-gate.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/20-backend-workflow-contract.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/api.log": "6ea7d0625d8788ac38e8e7f83d41f51d3520f6c1060764a61026be69e2cb9d78",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/process-delivery.log": "04008be59b15112d77adf62a468c64ef9d3675e85b5836c1480c15987c3dbe0a",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/process-delivery-clean.log": "987a28cfd1341778cea73b2871297e0f2be7156f1b93fe455ada9ceebda39eed",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mock-agent.log": "e8b6e9e831967f4893ca4ee24d1dad6aca645d9518e619ef4ac940d291234011",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/19-full-ci-gate.log": "3d3fdd5a39607a5f12e557700cef6e350555d1f74b42905b2d8fc3e60efcfcd1",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/20-backend-workflow-contract.log": "e5f76118a768ae36db666ffbed343dff38ced27a5dad4225ff0e1f693192129f"
    },
    "verdict": "pass",
    "resolution": "The first process package run inherited KANDEV_PROVIDER_WORKLOAD_ID and failed its workspace-process assertion. Re-running the same selectors with that variable unset passed; the initial failure and clean-environment pass are both retained."
  },
  {
    "id": "handshake",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "MCP invocation and lifecycle handshake regressions passed on the integrated candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-server.log": "73e342b06f9884cd7280f4fdf0924e9db4cd0cd1aa929856c06c6d3832fb6e4c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log": "564ab7e3a29e5717a910f888528102c94b6d42fbd24ec69a82c04c7a1f4dcd8a"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "failed-restore",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "ACP and lifecycle restore-failure regressions passed without recording an attachment.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/acp.log": "c8dd21a256f976e27b3358ce5dd518e426173f111ad41cfdc003d911c8030cb0",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/lifecycle.log": "564ab7e3a29e5717a910f888528102c94b6d42fbd24ec69a82c04c7a1f4dcd8a"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "task-moves",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "The fresh managed Chromium build passed the load-only Plan, Implement, and Review journey.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log": "1a497b57607e0e4aaf92aef277c672b51dc5f5ecf8936973ba5a89c7ec0e592c"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "work-survives",
    "attempt": 7,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "b9e5ea833f43f516fc1791ce69ace35cd5614d9578bc87c8242e43e356a3add4",
    "observed": "The fresh managed Chromium build passed the background-work journey and held-prompt recovery case.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log": "1a497b57607e0e4aaf92aef277c672b51dc5f5ecf8936973ba5a89c7ec0e592c"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  }
]
```
