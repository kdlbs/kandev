---
id: "01-contribution-fetch-failures"
specification_version: 1
title: "Report contribution source fetch failures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13
system_design:
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
---

# Task 01 · Report contribution source fetch failures

## Summary

Report why the exact contribution fetch failed, with a neutral fallback.
Keep the required checkout blocked and retain the existing recovery path.

## In scope

- In `scriptengine.RemoteContributionSetupScript`, classify the failing
  fetch privately and emit one fixed diagnostic. Disable shell tracing before
  capturing or inspecting Git output. Preserve quoting, source identity, and
  pinned-head verification.
- In agentctl, route the fresh and reuse fetch through one contribution-specific
  method using the current Git process admission and execution budget. Keep
  the generic Git runner's contract for its other callers. Expose a recognized
  failure through the existing 422 error response with an optional
  `contribution_fetch_reason` discriminator and a fixed `error` message.
  Keep caller cancel/deadline handling and destination cleanup intact.
- In Kubernetes, read the managed reason from a complete stderr line when a
  request with a contribution binding reports a nonzero prepare exit. Retain
  the allowlisted value separately from the existing bounded general output so
  capture overflow can drop arbitrary text while keeping the managed reason.
  Hand the fixed detail to launch error handling. Keep existing agent and
  provider recovery gates. Agentctl clients accept only the defined reason
  values and continue to support old responses with no discriminator.

## Out of scope

Connection retries, login prompts, SSH-specific object-format diagnostics,
workspace branch selection, post-start push preflight, and interface layout.

## Acceptance

- The source fetch emits a bounded operation-specific failure for HTTP 504,
  authentication, access denial, confirmed missing ref, or recognized transport
  failure. Unknown, contradictory, partial, and oversized diagnostics use
  the neutral fetch message. No location, ref name, or arbitrary Git text is
  interpolated into the public detail.
- Kubernetes carries the safe detail into launch recovery without starting
  the agent. Fresh and retained agentctl requests return equivalent safe
  reasons. An old helper's generic response is still readable.
- A failed fetch leaves no new destination or checked-out fallback. A retained
  workspace keeps HEAD and its changes. Recovery retains Retry and does not
  invoke agent authentication for a Git credential failure.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/common/gitfetchdiag/diagnostic.go",
    "apps/backend/internal/common/gitfetchdiag/diagnostic_test.go",
    "apps/backend/internal/scriptengine/providers.go",
    "apps/backend/internal/scriptengine/contribution_fetch_test.go",
    "apps/backend/internal/agentctl/server/api/workspace_materialize.go",
    "apps/backend/internal/agentctl/server/api/workspace_materialize_contribution_failure_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_workspace_sources.go",
    "apps/backend/internal/agent/runtime/agentctl/client_workspace_sources_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go",
    "apps/web/e2e/helpers/remote-failure-fixture.ts",
    "apps/web/e2e/tests/task/launch-failure-recovery.spec.ts",
    "apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "safe-contribution-fetch-reason",
      "ac": ["AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13"],
      "owner": "01-contribution-fetch-failures",
      "setup": "Clone a valid base, then make the exact source fetch return HTTP 504, a credential challenge, a confirmed missing ref, or ambiguous diagnostics with secret sentinels. Include an absent ref lookalike from remote output.",
      "action": "Run the rendered managed prepare with tracing enabled and exercise fresh and retained materialization through the HTTP handler.",
      "expected": "Known causes remain distinct, ambiguity stays neutral, caller cancellation stays separate, and no secret sentinel or fallback checkout crosses the prepare or HTTP boundary.",
      "check": "Real Git loopback and local-ref fixtures with Go shell and handler tests. Inspect both command streams, response and checkout state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "contribution-fetch-launch-recovery",
      "ac": ["AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13"],
      "owner": "01-contribution-fetch-failures",
      "setup": "Record a simulated failed Kubernetes prepare with a managed HTTP 504 diagnostic and unrelated output. Seed the projected launch failure for the browser checks.",
      "action": "Check bootstrap and launch failure projection, then open the existing recovery details and reload on desktop and phone.",
      "expected": "Preparation never signals agent startup. The bounded HTTP 504 reason remains visible after reload and the existing Retry action is available.",
      "check": "Go bootstrap and launch projection tests plus the targeted managed Playwright recovery scenarios.",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

Start with `TestRemoteContributionSetupScriptReportsFetchFailure`. Reuse a
local Git remote for the missing ref and a loopback HTTPS/HTTP fixture for
transport or authentication. Use controlled synthetic text for mixed, unknown,
or oversized evidence. Fail the current code on the missing safe 504 reason.
Verify that denial or transport errors do not get mislabeled when a previous
tracking ref exists. Reuse existing materialization fixtures to verify two
atomicity cases and the client fallback. Split the Kubernetes marker across
writes and keep the raw output in the private stream. Check one current launch
projection and verify that a Git authentication failure does not offer a
provider login action.

The browser checks reuse existing recovery fixtures and layouts. Seed the
bounded detail in both projects and assert visibility after reload and the
existing Retry affordance. This covers rendering, while the Go tests cover
the Git and launch lifecycle. Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^(TestContributionFetchDiagnosticParity|TestRemoteContributionSetupScript(RejectsInvalidBinding|ReportsFetchFailure|ChecksOutPinnedHead)|TestWorkspaceMaterializeRepository_ReportsContributionFetchFailure|TestMaterializeRepository_(RemoteContributionReusePreservesLocalCommit|CancelledCloneLeavesNoDestination|ReturnsTypedRemoteError|PreservesContributionFetchReason))$' ./internal/common/gitfetchdiag ./internal/scriptengine ./internal/agentctl/server/api ./internal/agent/runtime/agentctl)
(cd apps/backend && go test -trimpath -count=1 -run '^(TestKubernetesBootstrap(ReturnsSanitizedPrepareFailure|ReportsContributionFetchFailure)|TestSSHRemoteContributionObjectFormat|TestContributionFetchLaunchFailureProjection)$' ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor)
pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium tests/task/launch-failure-recovery.spec.ts --grep 'shows a safe contribution fetch failure after reload'
pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-launch-failure-recovery.spec.ts --grep 'shows a safe contribution fetch failure after reload'
```

## Files likely touched

- `apps/backend/internal/common/gitfetchdiag/diagnostic.go` and `diagnostic_test.go`
- `apps/backend/internal/scriptengine/providers.go` and `contribution_fetch_test.go`
- `apps/backend/internal/agentctl/server/api/workspace_materialize.go` and
  `workspace_materialize_contribution_failure_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_workspace_sources.go`
  and `client_workspace_sources_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
  and `executor_kubernetes_bootstrap_test.go`
- `apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go`
- `apps/web/e2e/helpers/remote-failure-fixture.ts`
- `apps/web/e2e/tests/task/launch-failure-recovery.spec.ts` and
  `mobile-launch-failure-recovery.spec.ts`

## Dependencies

None.

## Risks

Both POSIX clone preparation and agentctl must apply equivalent precedence.
Recognize the canonical C-locale missing-ref line only when it matches the
exact source ref and there is no conflicting failure evidence. Restrict HTTP
classification to Git's recognized numeric status forms, so 404 or digits
embedded in arbitrary remote prose cannot become a branch-missing reason.
Test that shell tracing, chat history and structured error responses contain
only the fixed diagnostic. Continue to verify failures on the local Git
version and the simulated Kubernetes stream.

## Parallelism

`sequential`

## Inputs

- [Contribution fetch criterion](../../specs/tasks/requirements/task-launch-failure-recovery.md#contribution-source-fetch)
  and [launch error design](../../specs/tasks/system-design/task-launch-failure-recovery.md#contribution-source-fetch)
- `materializeRemoteContribution` and `materializeRemoteContributionRef`
  for the two fetches. `materializeGitOutput` currently strips failed output.
- `runKubernetesPrepareScript`, `kubernetesPrepareOutput`, and
  `bootstrapFailureFor` for the stream and existing projection.
- `TestKubernetesBootstrapReturnsSanitizedPrepareFailure` and
  `TestMaterializeRepository_RemoteContributionReusePreservesLocalCommit`
  for executor and destination fixtures.

## Results

The red shell and HTTP tests reproduced the generic diagnostics. The red Kubernetes test lost the managed reason when its general capture was too large. The first browser build aborted before Playwright when a source edit invalidated the plugin build key. Both managed browser projects passed after the checkout stabilized. The Git server was local and the Kubernetes stream was simulated.

```json
[
  {
    "id": "safe-contribution-fetch-reason",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with the implementation diff",
    "digest": "fd739270a80af7eea2389ab9a3d43d5566d274c202ac328104a8cb37c49b1907",
    "observed": "Shell, real Git, agentctl HTTP, and client checks verified HTTP 504, authentication, missing refs, ambiguous and oversized input, credential containment, fresh cleanup, retained HEAD, and successful pinned-head checkout.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log": "0878d04d27d09737f07669299554c8430e00debe4f37c46a1bc8977f9d5e912e",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log": "5f6a6352cc2fc8ababb3a3ba2095360b545dd084937e2e3c0bcadc5bbab7e424"
    }
  },
  {
    "id": "contribution-fetch-launch-recovery",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with the implementation diff",
    "digest": "fd739270a80af7eea2389ab9a3d43d5566d274c202ac328104a8cb37c49b1907",
    "observed": "Simulated Kubernetes exec retained the reason across split writes and a capture overflow without signaling startup. The executor projected a safe detail and retry. Managed Chromium and mobile Chrome each passed one reload scenario with the seeded failure record.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/kandev-run.e2e.7mXjJEU2.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/kandev-run.e2e.EpH5tCmz.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log": "0878d04d27d09737f07669299554c8430e00debe4f37c46a1bc8977f9d5e912e",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log": "5f6a6352cc2fc8ababb3a3ba2095360b545dd084937e2e3c0bcadc5bbab7e424",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/kandev-run.e2e.7mXjJEU2.log": "6897f3cfd3b9f76fdedfae10d47ae5b92f2f036f27e88a88234a00df88cf99a9",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/kandev-run.e2e.EpH5tCmz.log": "cd15264ed631d7962968c67dd02665dc4bab4116bee80e0ae05ae3ad9511595f",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/desktop/task-launch-failure-recove-3bbda--fetch-failure-after-reload-chromium/contribution-fetch-desktop.png": "0f1cd3fcecd7011841af3fead9db9b930b9cc5917c8632d033c7190ea040cb01",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/phone/task-mobile-launch-failure-99bde--fetch-failure-after-reload-mobile-chrome/contribution-fetch-phone.png": "fe03ef596b67b9a307b59b960d590773bb0d1800a53282e4a0f66f113fbc1cfb"
    },
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/desktop/task-launch-failure-recove-3bbda--fetch-failure-after-reload-chromium/contribution-fetch-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single disclosure shows the preparation cause, with Retry setup in the same view.",
        "visual": "The complete diagnostic fits on one line and the recovery action is visible."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/phone/task-mobile-launch-failure-99bde--fetch-failure-after-reload-mobile-chrome/contribution-fetch-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The details disclosure responds to touch and Retry setup stays in the recovery card.",
        "visual": "The diagnostic wraps within the preparation panel and the visible Retry setup control remains unobstructed."
      }
    }
  }
]
```
