---
id: "01-keep-model"
specification_version: 1
title: "Keep the model during reattachment"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
system_design:
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
---

# Task 01: Keep the model during reattachment

## Summary

Capture the session's model from the newest state that agentctl reported, and restore it with the catalog from the reattachment reply. A reattached session then keeps its model and shows no false warning.

## In scope

- The changes in the plan's [technical approach](plan.md#technical-approach).
- The regressions in Scenarios.

## Out of scope

- Repair of saved wrong models, model policy, warning text and UI.

## Acceptance

- A model confirmed just before reattachment is the model applied after it, even if its event is still queued.
- A re-adopted session applies its model from the reply's catalog and publishes no model selection warning.
- No capture acquires the client lease while its caller holds it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_model_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_reset_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_catalog_reset_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workflow_invocation_model_test.go",
    "apps/web/e2e/helpers/remote-acp-v2.ts",
    "apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-readopted-completion.spec.ts",
    ".changelog/pr-6553.json"
  ],
  "scenarios": [
    {
      "id": "queued-model-event",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-keep-model",
      "setup": "Cache a state with model default at generation 1. Apply the profile model opus through the start-model policy. Its reply is confirmed with opus at generation 2, and no event is delivered.",
      "action": "Bind a turn. The resume reply reports generation 3.",
      "expected": "The agent receives opus twice and never receives default.",
      "check": "TestSetWorkflowInvocationIDKeepsModelSelectedBeforeItsEvent and TestSetModelWithResultRemembersConfirmedState",
      "surfaces": []
    },
    {
      "id": "readopted-catalog",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-keep-model",
      "setup": "Create a re-adopted execution without a model state. The reply advertises default and opus, with default current. Use session/resume in place, session/load on a fresh process, and an MCP update of an idle session.",
      "action": "Bind a turn in the first two cases. Apply the pending MCP selection in the third.",
      "expected": "Each case sets opus and publishes no model selection warning.",
      "check": "TestSetWorkflowInvocationIDAfterReadoptionUsesReattachedModelCatalog, TestApplyPendingSessionMCPUsesReattachedModelCatalog and TestRetryCursorMCPConnectionLoadsSameACPSessionWithoutPromptReplay",
      "surfaces": []
    },
    {
      "id": "state-selection",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-keep-model",
      "setup": "Use these client states: none, another native conversation, a lower generation, an equal generation, no generation, and a higher generation.",
      "action": "Select the state for the capture.",
      "expected": "Only the higher generation of the same conversation replaces the cached state.",
      "check": "TestNewestSessionModelState",
      "surfaces": []
    },
    {
      "id": "waiting-replacement",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-keep-model",
      "setup": "Hold the bind after it has leased the client. Start a writer for agentctlLifecycleMu and wait until TryRLock fails.",
      "action": "Let the bind continue.",
      "expected": "The bind finishes with the model applied, and then the writer gets the lock.",
      "check": "TestSetWorkflowInvocationIDWithWaitingClientReplacement",
      "surfaces": []
    },
    {
      "id": "restart-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-keep-model",
      "setup": "Use the existing restart journey with agent survival enabled.",
      "action": "Restart the backend and move the task to the step that prompts the surviving conversation. Read the session messages after the turn completes.",
      "expected": "The step completes as before, and no message has the kind model_selection_warning.",
      "check": "workflow-readopted-completion.spec.ts in the chromium project",
      "surfaces": []
    }
  ]
}
```

## Verification

Write `queued-model-event` and `readopted-catalog` first and confirm that they fail. The most likely false pass in `queued-model-event` is a delivered event, so assert that the cache still names `default` before the bind. For `waiting-replacement`, confirm that the test fails if the capture acquires its own lease.

The assertion in `remote-acp-v2.ts` runs in the `containers` CI job, or locally with Docker. Report it as unproven until one of them has passed.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/agentctl)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'WorkflowInvocation|SessionMCP|NewestSessionModelState|RuntimeConfig|ResetAgentContext|CursorMCP' ./internal/agent/runtime/lifecycle)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-readopted-completion.spec.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-session-shutdown.spec.ts -- --workers=1 --retries=0 --grep 'reconciles a lost mobile delete reply once and selects the survivor'
git diff --check
```

## Files likely touched

- The files listed in the scenario inputs, except `client.go`.

## Dependencies

None.

## Risks

- The mock agentctl server does not return a model state for `session/resume`. Add an optional field for it.
- `captureSessionRuntimeConfigForReset` has direct test callers that need the new argument.

## Parallelism

`sequential`

## Inputs

- [Model settings during reattachment](../../specs/tasks/system-design/workflow-endpoint-reattachment.md#model-settings-during-reattachment).
- The patch and tests in [issue 6544](https://github.com/kdlbs/kandev/issues/6544). Do not copy its `AcquireAgentCtlClient` call inside the capture.
- `lifecycle/manager_interaction.go`: `captureSessionRuntimeConfigForReset`, `cacheSessionModelStateFromClient`, `restoreSessionRuntimeConfigWithClient` and `prepareAgentRestart`.
- `lifecycle/manager_mcp_reconfiguration.go`: `adoptReplacementConversation`, which already caches the reply without a second lease.
- `lifecycle/workflow_invocation_readoption_test.go`: `readyReadoptedExecution`, and `newRestartMockAgentctlServer` in `manager_interaction_test.go`.

## Results

```json
[
  {
    "id": "queued-model-event",
    "attempt": 1,
    "revision": "48b732e7b2bbf0f4e4c9ba5c765c61c55d56f821",
    "digest": "a834426e837df1ec12571690de209eaf7d0c8f953c690632661c55ce73955680",
    "observed": "The expected-red regression failed before the fix: after selecting opus the bind applied default. The lifecycle regression and confirmed-reply memory regression passed after the fix; agentctl package and lifecycle race checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md": "7a5b83cf0b7daf2e721f80e2e289c427045e456922255529d252a8dc8379e339"
    },
    "verdict": "pass"
  },
  {
    "id": "readopted-catalog",
    "attempt": 1,
    "revision": "48b732e7b2bbf0f4e4c9ba5c765c61c55d56f821",
    "digest": "a834426e837df1ec12571690de209eaf7d0c8f953c690632661c55ce73955680",
    "observed": "Expected-red resume and fresh-load regressions failed before the fix because opus was not restored. In-place resume, fresh-process load and idle MCP update regressions passed after the fix. Chromium restart/readoption E2E passed with no model_selection_warning.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md",
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/web-e2e-and-quality.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md": "7a5b83cf0b7daf2e721f80e2e289c427045e456922255529d252a8dc8379e339",
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/web-e2e-and-quality.md": "770c64636f4c9dc4be02077db63c8bdd674ef51c04095b2e51f6fd193946d0ff"
    },
    "verdict": "pass"
  },
  {
    "id": "state-selection",
    "attempt": 1,
    "revision": "48b732e7b2bbf0f4e4c9ba5c765c61c55d56f821",
    "digest": "a834426e837df1ec12571690de209eaf7d0c8f953c690632661c55ce73955680",
    "observed": "The pre-fix state-selection regression failed because a higher-generation client state did not replace cached default. The full state-selection matrix passed after the fix: only a higher generation for the same native conversation wins.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md": "7a5b83cf0b7daf2e721f80e2e289c427045e456922255529d252a8dc8379e339"
    },
    "verdict": "pass"
  },
  {
    "id": "waiting-replacement",
    "attempt": 1,
    "revision": "48b732e7b2bbf0f4e4c9ba5c765c61c55d56f821",
    "digest": "a834426e837df1ec12571690de209eaf7d0c8f953c690632661c55ce73955680",
    "observed": "The lifecycle race check passed with a waiting client replacement. The bind completed while holding its existing client lease, then the waiting writer acquired the lock; no nested read lease blocked it.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/backend-focused.md": "7a5b83cf0b7daf2e721f80e2e289c427045e456922255529d252a8dc8379e339"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-journey",
    "attempt": 1,
    "revision": "48b732e7b2bbf0f4e4c9ba5c765c61c55d56f821",
    "digest": "a834426e837df1ec12571690de209eaf7d0c8f953c690632661c55ce73955680",
    "observed": "Chromium restart/readoption E2E passed (1 test). The routed step completed and no model_selection_warning was present. The containers Remote ACP v2 assertion was not run locally because Docker is unavailable and remains pending CI.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/web-e2e-and-quality.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/reattachment-model-preservation-6d66eff6/web-e2e-and-quality.md": "770c64636f4c9dc4be02077db63c8bdd674ef51c04095b2e51f6fd193946d0ff"
    },
    "verdict": "pass"
  },
  {
    "id": "queued-model-event",
    "attempt": 2,
    "revision": "ee7d072cc7c60f0519d686904c5ef071218e3a4d",
    "digest": "5b9466f898a4ff87fafd667d17f4fc7263d10de097d60f69c41746f2eafdb7d3",
    "observed": "The model selected before its event survived the bind. It also survived a second bind after the old event replaced the newer cached state. The test failed when the set_model reply was not remembered.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log",
      "/home/worker/.cache/kdev-control/runs/review-6553/agentctl.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log": "18cbb0990b94d9f095b48698716bca9833c4bbcf94976f44deec0a8bd83e05e2",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log": "0a8cc0335b8d88d4195c198cf76be8c126da000a1c05e52c4f5ac0c90bddbced",
      "/home/worker/.cache/kdev-control/runs/review-6553/agentctl.log": "ee29726afbcae824b75c498e2f928664b5c9ec4337b1f3a37d25955df44f61ff"
    },
    "verdict": "pass",
    "resolution": "Repeated after the review corrections to the tests."
  },
  {
    "id": "readopted-catalog",
    "attempt": 2,
    "revision": "ee7d072cc7c60f0519d686904c5ef071218e3a4d",
    "digest": "5b9466f898a4ff87fafd667d17f4fc7263d10de097d60f69c41746f2eafdb7d3",
    "observed": "Resume, fresh load, MCP update and Cursor recovery set opus and published no model selection warning. All failed without the reply caching.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log": "18cbb0990b94d9f095b48698716bca9833c4bbcf94976f44deec0a8bd83e05e2",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log": "0a8cc0335b8d88d4195c198cf76be8c126da000a1c05e52c4f5ac0c90bddbced"
    },
    "verdict": "pass",
    "resolution": "Repeated after the review corrections to the tests."
  },
  {
    "id": "state-selection",
    "attempt": 2,
    "revision": "ee7d072cc7c60f0519d686904c5ef071218e3a4d",
    "digest": "5b9466f898a4ff87fafd667d17f4fc7263d10de097d60f69c41746f2eafdb7d3",
    "observed": "Only a higher generation of the same conversation replaced the cached state.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log": "18cbb0990b94d9f095b48698716bca9833c4bbcf94976f44deec0a8bd83e05e2"
    },
    "verdict": "pass",
    "resolution": "Repeated after the review corrections to the tests."
  },
  {
    "id": "waiting-replacement",
    "attempt": 2,
    "revision": "ee7d072cc7c60f0519d686904c5ef071218e3a4d",
    "digest": "5b9466f898a4ff87fafd667d17f4fc7263d10de097d60f69c41746f2eafdb7d3",
    "observed": "The bind finished while a client replacement waited. It blocked when the capture took its own lease.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/review-6553/head.log": "18cbb0990b94d9f095b48698716bca9833c4bbcf94976f44deec0a8bd83e05e2",
      "/home/worker/.cache/kdev-control/runs/review-6553/mutations.log": "0a8cc0335b8d88d4195c198cf76be8c126da000a1c05e52c4f5ac0c90bddbced"
    },
    "verdict": "pass",
    "resolution": "Repeated after the review corrections to the tests."
  },
  {
    "id": "restart-journey",
    "attempt": 2,
    "revision": "ee7d072cc7c60f0519d686904c5ef071218e3a4d",
    "digest": "5b9466f898a4ff87fafd667d17f4fc7263d10de097d60f69c41746f2eafdb7d3",
    "observed": "The restart journey passed with no warning. Without the reply caching it failed with catalog_empty.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/review-6553/e2e-head.log",
      "/home/worker/.cache/kdev-control/runs/review-6553/e2e-mutated.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/review-6553/e2e-head.log": "1705a39edfed8bf784265b5284d68f5f0bf28a7a6757aa7a609a2795944b1e07",
      "/home/worker/.cache/kdev-control/runs/review-6553/e2e-mutated.log": "d68f8a2035120282ae3f615e6901ec1abe23a7e3feac1ae7cdf082616028b6a9"
    },
    "verdict": "pass",
    "resolution": "Repeated after the review corrections to the tests."
  },
  {
    "id": "queued-model-event",
    "attempt": 3,
    "revision": "9f781d0d9d3bd59974dfc852e11b5e364b209bb7",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The agentctl package and selected lifecycle race tests passed on the updated base.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/agentctl-main-merged.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/agentctl-main-merged.log": "1126f3890d55f80d1d9e610a108b294c2dddf30dfd53142ad2648f993010dda1",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log": "d895b3072b5550a802127821dea7404f18cce770847e5dda73809ebcc30056b6"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at f957a859 and applying the approved test-only mobile fallback correction."
  },
  {
    "id": "readopted-catalog",
    "attempt": 3,
    "revision": "9f781d0d9d3bd59974dfc852e11b5e364b209bb7",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests and Chromium restart/readoption E2E passed on the updated base.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-main-merged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log": "d895b3072b5550a802127821dea7404f18cce770847e5dda73809ebcc30056b6",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-main-merged.log": "6a10c45535d669f48c2007923fe4a5823c2ba0df7023acafb2b3c4714f893126"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at f957a859 and applying the approved test-only mobile fallback correction."
  },
  {
    "id": "state-selection",
    "attempt": 3,
    "revision": "9f781d0d9d3bd59974dfc852e11b5e364b209bb7",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests passed; the higher-generation same-conversation selection matrix remains green.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log": "d895b3072b5550a802127821dea7404f18cce770847e5dda73809ebcc30056b6"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at f957a859 and applying the approved test-only mobile fallback correction."
  },
  {
    "id": "waiting-replacement",
    "attempt": 3,
    "revision": "9f781d0d9d3bd59974dfc852e11b5e364b209bb7",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests passed, including the waiting client-replacement case.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-main-merged.log": "d895b3072b5550a802127821dea7404f18cce770847e5dda73809ebcc30056b6"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at f957a859 and applying the approved test-only mobile fallback correction."
  },
  {
    "id": "restart-journey",
    "attempt": 3,
    "revision": "9f781d0d9d3bd59974dfc852e11b5e364b209bb7",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The Chromium restart/readoption E2E and approved mobile latest-activity fallback E2E each passed (one test, retries disabled). Remote Docker and SSH ACP v2 remain pending hosted CI.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-main-merged.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/mobile-session-e2e-main-merged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-main-merged.log": "6a10c45535d669f48c2007923fe4a5823c2ba0df7023acafb2b3c4714f893126",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/mobile-session-e2e-main-merged.log": "9efdce91d76461ddcf604603515aa7e09815359f61b83a763819f4a0c52e14ea"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at f957a859 and applying the approved test-only mobile fallback correction."
  },
  {
    "id": "queued-model-event",
    "attempt": 4,
    "revision": "af490027d108a93a66ac59be4caee9f2f6bd4e98",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The agentctl package and selected lifecycle race tests passed on the final local head.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/agentctl-final-head.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/agentctl-final-head.log": "b7065bd8c1784cdb11a21fefdd4007d679751e57750b8ade792d7dc6a8ebab1e",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log": "123fd8b3fc94069f82f60a3b6179cac4e4c999b75424d0bf4063dd66f199273b"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at dd4d6cef and verified on the final local head."
  },
  {
    "id": "readopted-catalog",
    "attempt": 4,
    "revision": "af490027d108a93a66ac59be4caee9f2f6bd4e98",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests and Chromium restart/readoption E2E passed on the final local head.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-final-head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log": "123fd8b3fc94069f82f60a3b6179cac4e4c999b75424d0bf4063dd66f199273b",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-final-head.log": "75fc47684c517217ed9e8eed22e429e2d49c404fa36d5a0c357f81d866ae243f"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at dd4d6cef and verified on the final local head."
  },
  {
    "id": "state-selection",
    "attempt": 4,
    "revision": "af490027d108a93a66ac59be4caee9f2f6bd4e98",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests passed; the higher-generation same-conversation selection matrix remains green.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log": "123fd8b3fc94069f82f60a3b6179cac4e4c999b75424d0bf4063dd66f199273b"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at dd4d6cef and verified on the final local head."
  },
  {
    "id": "waiting-replacement",
    "attempt": 4,
    "revision": "af490027d108a93a66ac59be4caee9f2f6bd4e98",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The selected lifecycle race tests passed, including the waiting client-replacement case.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/lifecycle-race-final-head.log": "123fd8b3fc94069f82f60a3b6179cac4e4c999b75424d0bf4063dd66f199273b"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at dd4d6cef and verified on the final local head."
  },
  {
    "id": "restart-journey",
    "attempt": 4,
    "revision": "af490027d108a93a66ac59be4caee9f2f6bd4e98",
    "digest": "78d842817aeb86a80a5385bd6621c42d8053a9e310b2c11fbf946bc6eb7d76fe",
    "observed": "The Chromium restart/readoption E2E and approved mobile latest-activity fallback E2E each passed (one test, retries disabled). Remote Docker and SSH ACP v2 remain pending hosted CI.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-final-head.log",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/mobile-session-e2e-final-head.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/restart-readoption-e2e-final-head.log": "75fc47684c517217ed9e8eed22e429e2d49c404fa36d5a0c357f81d866ae243f",
      "/home/worker/.cache/kdev-control/runs/pr-6553-scope-revert/mobile-session-e2e-final-head.log": "9b80e4b722ed73df35c8155944175383c991e72dcaf7b88fa3f3ba0f7bcf1018"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging origin/main at dd4d6cef and verified on the final local head."
  }
]
```
