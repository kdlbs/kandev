---
id: "01-read-capabilities"
specification_version: 1
title: "Read capabilities from the surviving agent"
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
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
---

# Task 01: Read capabilities from the surviving agent

## Summary

Before choosing a reattachment path, read the negotiated session capabilities from agentctl if this client does not know them. A step prompt after a backend restart then uses the same path as before the restart.

## In scope

- The association fields, the known-capability state and the read in `rebindWorkflowInvocation`.
- The regressions in Scenarios.

## Out of scope

- MCP selection changes, existing holds, hold policy and UI.

## Acceptance

- A re-adopted session whose agent supports a reattachment path attaches the turn and keeps its native conversation, without `agent.initialize` on the running process.
- Unknown, incomplete, mixed or wrong-owner evidence gives `unverified`, stops nothing and is read again on the next attempt. `unsupported` means that the known capabilities and the agent's runtime policy allow no path.
- A client that sent `initialize` makes no extra request.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/api/agent_session.go",
    "apps/backend/internal/agentctl/server/api/agent_session_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_session.go",
    "apps/backend/internal/agent/runtime/lifecycle/live_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workflow_invocation_readoption_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/testing_helpers.go",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-readopted-completion.spec.ts"
  ],
  "scenarios": [
    {
      "id": "readopted-attach",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "For each case, create a ready execution with a native conversation, and a new client that never sent initialize. Case 1 is auggie (NativeSessionResume only), with resume false and load true. Case 2 is auggie with resume true and load false.",
      "action": "Bind a turn using each client. Bind a second turn with the in-place resume client.",
      "expected": "Each turn attaches to the original native conversation. Case 1 uses probe, stop, start and session/load. Case 2 sends session/resume in place with no stop. agent.initialize is never sent before a stop.",
      "check": "TestSetWorkflowInvocationIDAfterReadoptionLoadOnly and TestSetWorkflowInvocationIDAfterReadoptionResume",
      "surfaces": []
    },
    {
      "id": "unknown-capabilities",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "Use a new client and execution for each case, with auggie and an otherwise valid load-only association. The cases are a failed read, a timeout, both values missing, another native conversation, another instance, another Kandev session with the same native ID, another recorded harness generation, and a stopped agent. The successful cases also cover legacy owner identities without a recorded generation.",
      "action": "Bind one turn in each case. Repeat each failed lookup with a valid association that advertises resume.",
      "expected": "Each invalid response returns unverified and sends no stop. With verified capabilities the retry attaches in place.",
      "check": "TestSetWorkflowInvocationIDUnknownCapabilities",
      "surfaces": []
    },
    {
      "id": "no-path",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "Use a new client and execution for each case, with a valid association. The cases are auggie (NativeSessionResume only) with false for both, codex-acp (FreshTransportResume and NativeSessionResume) with load only, and droid-acp (no NativeSessionResume or LiveSessionLoad) with load only.",
      "action": "Bind one turn in each case.",
      "expected": "Each case returns unsupported and sends no stop.",
      "check": "TestSetWorkflowInvocationIDUnknownCapabilities",
      "surfaces": []
    },
    {
      "id": "read-count",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "Count association reads. Use a new client for each case: initialized with load true; initialized with false for both; re-adopted with false for both; re-adopted with only the resume value missing; re-adopted with only the load value missing.",
      "action": "Bind once with each initialized client. Bind twice with the re-adopted client that has false for both. For each missing value, bind, return a complete association advertising resume, then bind again with the same client.",
      "expected": "Initialized clients make zero reads. False for both makes one read across two binds and returns unsupported each time. Each missing value returns unverified with no stop, then attaches on the second bind, with two reads in total.",
      "check": "TestSetWorkflowInvocationIDUnknownCapabilities and TestSetWorkflowInvocationIDRestoresLoadOnlyAgent",
      "surfaces": []
    },
    {
      "id": "agentctl-report",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "Serve the association from the real router with an adapter that reports capabilities, one that does not implement them, one with no native session, and an adapter replaced during collection. For the swap, use an adapter whose capability method replaces it in the manager with an adapter that has another native ID and opposite capabilities.",
      "action": "Read it through the authenticated client.",
      "expected": "The first returns its negotiated values, the second returns false for both, and the last two omit them. The swap omits both capabilities, so no response pairs one adapter's native ID with the other's capabilities. No adapter is initialized.",
      "check": "TestAgentSessionAssociationRoundTripsThroughAuthenticatedClient",
      "surfaces": []
    },
    {
      "id": "restart-journey",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-read-capabilities",
      "setup": "Enable agent survival. Create Backlog, Working and Done steps. Working targets the initial session and requires the completion signal to move to Done. Finish a prompt in Backlog, then record the native conversation ID and the agent's process ID from the mock ACP trace.",
      "action": "Restart the backend. Wait until the session is ready. Verify the execution ID against the API and check that the original process is alive. Reload the browser after restart and use its workflow control to move the task from Backlog to Working.",
      "expected": "The Working prompt is dispatched with no hold notice. It reports a new process ID, and the session keeps the recorded native conversation ID. The agent's signal causes exactly one automatic transition, from Working to Done. The browser shows Done before and after reload.",
      "check": "workflow-readopted-completion.spec.ts in the chromium project",
      "surfaces": []
    }
  ]
}
```

## Verification

Write `readopted-attach` first and confirm that it fails with `unsupported`. The most likely false pass is a test client that has already sent `initialize`, so assert that it has not. `restart-journey` proves the real recovery path. Check the original process directly after the restart and before the move. A process ID in the persisted transcript does not prove that the process survived. If the process is gone, the agent was relaunched and the run is invalid.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'AgentSessionAssociation' ./internal/agentctl/server/api)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'WorkflowInvocation|SessionMCP|ReuseExisting' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/agentctl)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-readopted-completion.spec.ts)
git diff --check
```

## Files likely touched

- The files listed in the scenario inputs.

## Dependencies

None.

## Risks

- The restart mock exposes a test-specific association route. Count reads separately from other agentctl operations.
- The adapter swap must be deterministic. Trigger it from the test adapter's own methods through `SetAdapterForTest`, not from a concurrent goroutine.

## Parallelism

`sequential`

## Inputs

- "Capabilities after re-adoption" in `workflow-endpoint-reattachment.md`.
- `TestSetWorkflowInvocationIDRestoresLoadOnlyAgent` and `TestReuseExistingAdoptsWithoutInitialize`.
- `apps/web/e2e/tests/session/agent-survival-restart.spec.ts` for a restart that keeps the agent.

## Results

```json
[
  {
    "id": "readopted-attach",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "Load-only rebound on a fresh process after probing. Resume attached two turns in place using one association read.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log": "6009e93eb6de3ccceb9791a37e3a50c1fdddaf464434903575f92cda3dd777b2"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-capabilities",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "Missing, mismatched and unavailable evidence produced unverified. Verified retries attached without restarting.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log": "6009e93eb6de3ccceb9791a37e3a50c1fdddaf464434903575f92cda3dd777b2"
    },
    "verdict": "pass"
  },
  {
    "id": "no-path",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "Known declines and incompatible Codex and Droid runtime policies produced unsupported without a stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log": "6009e93eb6de3ccceb9791a37e3a50c1fdddaf464434903575f92cda3dd777b2"
    },
    "verdict": "pass"
  },
  {
    "id": "read-count",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "Verified flags were cached, incomplete evidence was fetched again, and initialized clients retained their normal path.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle.log": "6009e93eb6de3ccceb9791a37e3a50c1fdddaf464434903575f92cda3dd777b2"
    },
    "verdict": "pass"
  },
  {
    "id": "agentctl-report",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "The authenticated router preserved explicit false, omitted unavailable flags and rejected a mixed adapter snapshot.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/api.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/api.log": "a208b4d855c6a67e0ec7d476543e343c0d4f9b7b2f8bc8cafa9303e87bdb5606"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-journey",
    "attempt": 1,
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 with work-order inputs",
    "digest": "26b284acad7bd74d187189f773a664422fd4bfbd4b8f8c9260d4a31049c3b489",
    "observed": "The initial process survived backend restart. The routed prompt loaded the original native session on a replacement process and caused one completion transition.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/chromium.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/chromium.log": "11fe63d495dd881c8932f702dc6f0b685de02207de96726c802b49a89b1cd87b"
    },
    "verdict": "pass"
  },
  {
    "id": "readopted-attach",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "Load-only rebound on a fresh process after probing. Resume attached two turns in place using one association read.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log": "57aced8a37017279ecb98361a31c565f7300ac791162a34937225ab6f30fe292"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  },
  {
    "id": "unknown-capabilities",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "Missing, mismatched and unavailable evidence produced unverified. Verified retries attached without restarting.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log": "57aced8a37017279ecb98361a31c565f7300ac791162a34937225ab6f30fe292"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  },
  {
    "id": "no-path",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "Known declines and incompatible Codex and Droid runtime policies produced unsupported without a stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log": "57aced8a37017279ecb98361a31c565f7300ac791162a34937225ab6f30fe292"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  },
  {
    "id": "read-count",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "Verified flags were cached, incomplete evidence was fetched again, and initialized clients retained their normal path.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/lifecycle-fixup.log": "57aced8a37017279ecb98361a31c565f7300ac791162a34937225ab6f30fe292"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  },
  {
    "id": "agentctl-report",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "The authenticated router preserved explicit false, omitted unavailable flags and rejected a mixed adapter snapshot. Also verified explicit provider false/false and negotiated load.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/api-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/api-fixup.log": "944e3f1cfb210e2234ed5ce4e32b0b840986a4a529237a19454d9263d39177d3"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  },
  {
    "id": "restart-journey",
    "attempt": 2,
    "revision": "e9f295c311e7b2e807a6376d99517c24583e7870 with review corrections",
    "digest": "dc3651b2850dd22bea3d7f94094adf49d1d31b63be9387f6dd0fb34f0a9ebcd2",
    "observed": "The initial process survived backend restart. The routed prompt loaded the original native session on a replacement process and caused one completion transition. The browser showed Done before and after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/readopted-session-capabilities/chromium-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/readopted-session-capabilities/chromium-fixup.log": "ab8422759d3a7cec2692e6057034593abb1ff0d97f098b56bedd78f7963a9acd"
    },
    "verdict": "pass",
    "resolution": "Repeated the affected checks after the review corrections."
  }
]
```
