---
id: "01-replace-unprompted"
specification_version: 1
title: "Replace an unprompted conversation during the bind"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002
  - REQ-TASKS-STEP-AUTHORITY-001
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3
  - AC-TASKS-STEP-AUTHORITY-001.2
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3
system_design:
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
  - ../../specs/agents/system-design/harness-session-continuity.md
---

# Task 01: Replace an unprompted conversation during the bind

## Summary

When the endpoint bind must restart the agent process and the native conversation never received a prompt, create a new conversation on the new process instead of loading the old one. Commit the new identity before the step prompt is sent.

## In scope

- The unprompted record, the permission, the replacement and the identity commit described in the plan.
- The regressions in Scenarios, including the mock agent option.

## Out of scope

- Durable tracking across backend restarts, load error classification, in-place reattachment, hold policy and UI.

## Acceptance

- After a context reset, the step prompt reaches a new conversation with its completion endpoint attached, and the process is restarted at most once.
- A conversation that was prompted, loaded or re-adopted is still loaded by its original ID. A failed load never creates a replacement.
- The resume token, generation and live ID agree before the prompt is sent. If they cannot be committed, no prompt is sent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workflow_invocation_unprompted_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_reset_rebind.go",
    "apps/backend/internal/orchestrator/workflow_bind_identity.go",
    "apps/backend/internal/orchestrator/workflow_bind_identity_test.go",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/backend/cmd/mock-agent/SCENARIOS.md",
    "apps/backend/cmd/mock-agent/prompted_load.go",
    "apps/backend/cmd/mock-agent/prompted_load_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/unprompted_conversation.go",
    "apps/backend/internal/orchestrator/workflow_endpoint_hold_test.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_new_session_endpoint_test.go",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-reset-reused-review.spec.ts"
  ],
  "scenarios": [
    {
      "id": "replace-unprompted",
      "ac": ["AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3", "AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-replace-unprompted",
      "setup": "Use ready codex-acp and auggie (load-only) executions with a mock agentctl that fails every session/load. Reset the context through the manager.",
      "action": "Bind a turn with the permission. Repeat with a new execution and no permission.",
      "expected": "With the permission: one stop and start, then session/new carrying the turn ID, no session/load, the captured model, mode and options restored, the turn attached and the execution ready with the new ID. Without it: an error, no stop and an unchanged ID. A load-only replacement is attached only if its endpoint connects; otherwise the bind reports it unverified, with the new ID and configuration kept.",
      "check": "TestSetWorkflowInvocationIDReplacesUnpromptedConversation",
      "surfaces": []
    },
    {
      "id": "keep-prompted",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-replace-unprompted",
      "setup": "Use codex-acp executions with the permission granted. The cases are: prompted after a reset; a prompt request with an unknown outcome after a reset; loaded at startup; re-adopted with no record.",
      "action": "Bind a turn in each case, once with a successful load and once with a failing load.",
      "expected": "Each case sends session/load with the original ID and never session/new. A failing load returns the existing restore error and keeps the ID.",
      "check": "TestSetWorkflowInvocationIDKeepsPromptedConversation",
      "surfaces": []
    },
    {
      "id": "commit-identity",
      "ac": ["AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3"],
      "owner": "01-replace-unprompted",
      "setup": "Use the SQLite reset fixture with a committed generation, a resume token and a manager double that changes the live ID during the bind. Add cases for a session without a generation, a token that matches neither identity, and a commit that fails once.",
      "action": "Dispatch a routed step prompt in each case. After the failed commit, run an explicit reset.",
      "expected": "On success the token and generation hold the new ID before the double receives the prompt. An unverified token gives the double no permission. A failed commit sends no prompt and blocks admission until the explicit reset reconciles it. An unverified endpoint commits the new ID, holds the automatic prompt and leaves no open turn.",
      "check": "TestWorkflowBindCommitsReplacedConversation",
      "surfaces": []
    },
    {
      "id": "review-again",
      "ac": ["AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3", "AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-replace-unprompted",
      "setup": "Create Work and Review steps with different profiles. Review reuses its session, parks it on exit, resets the context, starts automatically and needs the completion signal. The mock agent is load-only and refuses to load a conversation without a saved prompt. Record its ACP trace.",
      "action": "Complete Review once, return the task to Work, then let Work signal completion. Reload the task page after the second Review.",
      "expected": "The same Review session shows the second review output once and its completion signal moves the task to Done, before and after reload. The trace shows the second review prompt on a conversation that the replacement process created.",
      "check": "managed Playwright, workflow-reset-reused-review.spec.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest-risk journey is the second Review. The likely failure is a visible step prompt with no agent output. Run the lifecycle regression first and confirm that it fails with `session restore blocked: unknown_failure` before the correction.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'WorkflowInvocation|ResetAgentContext|SessionMCP' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'WorkflowBind|WorkflowContextReset|UnattachedEndpoint|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/mock-agent)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-reset-reused-review.spec.ts)
git diff --check
```

## Files likely touched

- The files listed in the scenario inputs.

## Dependencies

None.

## Risks

- Prompt dispatch can hold the session cancellation guard during the bind. Do not take that guard or publish a synchronous session event from the bind.
- `initializeAndPromptWithLayers` also handles loaded sessions. Mark only sessions that `createNewSession` returned.

## Parallelism

`sequential`

## Inputs

- [Conversations that never received a prompt](../../specs/tasks/system-design/workflow-endpoint-reattachment.md#conversations-that-never-received-a-prompt) and [In-place context reset](../../specs/agents/system-design/harness-session-continuity.md#in-place-context-reset).
- `lifecycle/manager_mcp_reconfiguration.go`: `rebindWorkflowInvocation`, `workflowInvocationBindingMode` and `rebindWorkflowInvocationOnFreshTransport`.
- `lifecycle/manager_interaction.go`: `ResetAgentContext`, `restartAgentProcess` and `initializeACPSessionForRestart`, for the order of model state, ID and configuration.
- `lifecycle/session.go`: `createOrLoadSession`, `createNewSession` and `callAgentctlPrompt`.
- `orchestrator/task_operations.go`: `bindPromptTurnID`, called by `preparePromptDispatchCallback`.
- `orchestrator/event_handlers_workflow_reset_rebind.go`: `captureResetNativeIdentity`, `replaceResetResumeToken` and `reconcilePendingResetReconciliation`.
- `lifecycle/manager_mcp_reconfiguration_test.go`: `TestSetWorkflowInvocationIDResumesCodexOnFreshTransport` and `newLoadOnlyWorkflowBindingFixture`, the patterns to follow. The mock in `manager_interaction_test.go` must also record the `session/new` turn ID.
- `orchestrator/event_handlers_workflow_reset_rebind_test.go`: `newNativeRebindResetService` and `failOnceRebindRepository`.
- `apps/web/e2e/tests/workflow/workflow-readopted-completion.spec.ts`: the ACP trace pattern.

## Results

```json
[
  {
    "id": "replace-unprompted",
    "attempt": 1,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "d42788c7fee475daf14f25561e64926eae15b3b6108631f219e52eca158594ae",
    "observed": "Failed before the change. After it, codex-acp and load-only executions sent session/new with the turn ID, loaded nothing, restored the model and attached the turn. Without permission the process was not stopped.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v1.log",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v1.log": "0b041ba9db7c74003c66eee57a5202180bfb310a2cdc0a02bd8a7bfe5bb90d2e",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log": "4e7cd2a8d8daedadcac6f052486d8f18fb9d5e7acb6a15ee21aed71e7ec2ff95"
    },
    "verdict": "pass"
  },
  {
    "id": "keep-prompted",
    "attempt": 1,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "d42788c7fee475daf14f25561e64926eae15b3b6108631f219e52eca158594ae",
    "observed": "Prompted, unknown-outcome and loaded conversations sent session/load with the original ID, and a failing load kept that ID.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v1.log",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v1.log": "0b041ba9db7c74003c66eee57a5202180bfb310a2cdc0a02bd8a7bfe5bb90d2e",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log": "4e7cd2a8d8daedadcac6f052486d8f18fb9d5e7acb6a15ee21aed71e7ec2ff95"
    },
    "verdict": "pass"
  },
  {
    "id": "commit-identity",
    "attempt": 1,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "d42788c7fee475daf14f25561e64926eae15b3b6108631f219e52eca158594ae",
    "observed": "Failed before the change. After it, generation and token held the new ID when the prompt reached the agent. A failed commit sent no prompt and an explicit reset reconciled it.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v2.log",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/v2.log": "44d0cf367ead8a32da95113306ec626d411ee6df1e278a965114f878d414e669",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/full.log": "4e7cd2a8d8daedadcac6f052486d8f18fb9d5e7acb6a15ee21aed71e7ec2ff95"
    },
    "verdict": "pass"
  },
  {
    "id": "review-again",
    "attempt": 1,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "d42788c7fee475daf14f25561e64926eae15b3b6108631f219e52eca158594ae",
    "observed": "With the replacement disabled the second Review stalled with 'session restore blocked: unknown_failure'. With it, the same Review session replied once on a conversation created by the replacement process, and Done showed before and after reload. The load-only and re-adoption specs also passed.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-all.log",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-red.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-all.log": "4accba1f7b1aeb8a59b4de3101a0d8ee44ee0cc6e11ccf32d86b869b1ed6231b",
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-red.log": "096dfc3a7f57d06f24d65054bdd7d63b67bd977b4553c73a87ef62ceff66f091"
    },
    "verdict": "pass"
  },
  {
    "id": "replace-unprompted",
    "attempt": 2,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "6e2487dfca61dca65af0d181280975814af2783335551cea0fdd1fcef6860319",
    "observed": "codex-acp and load-only executions replaced the conversation and restored the model. A load-only replacement attached only after a connection; without one the bind reported unverified and kept the new ID. A startup-created conversation was replaced.",
    "resolution": "Code review found that a load-only replacement was attached without connection proof, that startup loads were not covered and that the mock test did not isolate its marker on Windows. All three were corrected and the scenario rerun.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log": "fabd46bb9883a4fbeb2f27320218ce159f348010e03819a675843314905d59a7"
    },
    "verdict": "pass"
  },
  {
    "id": "keep-prompted",
    "attempt": 2,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "6e2487dfca61dca65af0d181280975814af2783335551cea0fdd1fcef6860319",
    "observed": "Prompted, unknown-outcome, re-adopted and startup-loaded conversations sent session/load with the original ID, and a failing load kept it. The startup-load cases failed when loaded sessions were marked replaceable.",
    "resolution": "Code review found that a load-only replacement was attached without connection proof, that startup loads were not covered and that the mock test did not isolate its marker on Windows. All three were corrected and the scenario rerun.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log": "fabd46bb9883a4fbeb2f27320218ce159f348010e03819a675843314905d59a7"
    },
    "verdict": "pass"
  },
  {
    "id": "commit-identity",
    "attempt": 2,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "6e2487dfca61dca65af0d181280975814af2783335551cea0fdd1fcef6860319",
    "observed": "The new ID was committed before the prompt. An unverified endpoint committed it, held the automatic prompt and left no open turn. A failed commit sent no prompt.",
    "resolution": "Code review found that a load-only replacement was attached without connection proof, that startup loads were not covered and that the mock test did not isolate its marker on Windows. All three were corrected and the scenario rerun.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/focused-review-fix.log": "fabd46bb9883a4fbeb2f27320218ce159f348010e03819a675843314905d59a7"
    },
    "verdict": "pass"
  },
  {
    "id": "review-again",
    "attempt": 2,
    "revision": "4c2295370ce2 with uncommitted changes",
    "digest": "6e2487dfca61dca65af0d181280975814af2783335551cea0fdd1fcef6860319",
    "observed": "The reused Review session completed on the replacement conversation, with the connection proof required. The load-only and re-adoption specs also passed.",
    "resolution": "Code review found that a load-only replacement was attached without connection proof, that startup loads were not covered and that the mock test did not isolate its marker on Windows. All three were corrected and the scenario rerun.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-review-fix.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_pn6pm965/.kandev-artifacts/runs/issue-6499/e2e-review-fix.log": "2a74aa33cfb884b4cbae6180be151c6c4e6a845e768d12b767ea127114321843"
    },
    "verdict": "pass"
  }
]
```

`surfaces` is empty because no rendered layout changes. `RestartAgentProcess` leaves the
execution uninitialized, so the bind is skipped after it and no test covers that creation site.
A conversation that a continuation requires unchanged is never replaced.
