---
id: "02-shallow-history-warning"
specification_version: 1
title: "Show incomplete history warnings"
status: done
wave: 2
depends_on: []
finishes_after:
  - "01-contribution-fetch-failures"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-002
acceptance_criteria:
  - AC-EXECUTORS-REPOSITORY-BRANCH-002.9
system_design:
  - ../../specs/executors/system-design/repository-branch-resolution.md
---

# Task 02 · Show incomplete history warnings

## Summary

Surface history expansion failure while continuing the generated task-branch
checkout. Carry the warning through Kubernetes's existing preparation step
progress.

## In scope

- In `branchCheckoutPostludeTemplate`, handle failure of the best-effort
  unshallow command explicitly. Emit one fixed incomplete-history warning on
  stderr, suppress the underlying Git streams, and continue the existing
  local-branch, tracking-branch, or new-branch selection.
- Have `bootstrapPod` report the recognized managed warning through
  `ExecutorCreateRequest.OnProgress` on successful preparation. Use the existing
  `PrepareStep.Warning` field and the managed stderr handling from Task 01.
- Update the relevant troubleshooting entries in `docs/public/executors.md`
  after verifying both work orders.

## Out of scope

Retrying or deepening history automatically, strict explicit checkout behavior,
native Windows scripts, new UI, and configuration changes.

## Acceptance

- A failed history expansion emits one credential-free warning. The existing
  task branch is reached, the clone remains shallow, and preparation succeeds.
- Kubernetes reports a completed warning step and signals startup as usual.
  Successful history expansion and a repository that is already complete
  produce no warning.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/default_scripts.go",
    "apps/backend/internal/agent/runtime/lifecycle/default_scripts_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go",
    "apps/backend/internal/agent/runtime/lifecycle/kubernetes_prepare_warning_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/web/components/session/prepare-progress.test.tsx",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "generated-branch-unshallow-warning",
      "ac": ["AC-EXECUTORS-REPOSITORY-BRANCH-002.9"],
      "owner": "02-shallow-history-warning",
      "setup": "Use a real depth-one clone with an existing task branch. Return HTTP 504 from its origin. Also prepare successful shallow and already complete controls.",
      "action": "Run the managed POSIX postlude under the default shell semantics.",
      "expected": "The failing fetch prints one fixed warning, leaves shallow history and completes checkout. Successful controls produce no warning.",
      "check": "Go shell integration test with real Git and isolated repositories.",
      "surfaces": []
    },
    {
      "id": "kubernetes-shallow-history-progress",
      "ac": ["AC-EXECUTORS-REPOSITORY-BRANCH-002.9"],
      "owner": "02-shallow-history-warning",
      "setup": "Provide the managed warning and unrelated prepare output through a fake Kubernetes exec stream that succeeds.",
      "action": "Bootstrap a generated-branch workspace and record preparation progress and the workload start signal.",
      "expected": "A completed step carries the fixed warning and Kubernetes signals startup. The existing prepare panel renders warnings in completed steps.",
      "check": "Go bootstrap and existing prepare-progress component tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

Use the real-Git test pattern in
`TestKandevBranchCheckoutPostlude_UnshallowsSingleBranchClone`. Make the source
unreachable only after cloning and keep an existing local task branch so the
test isolates the history-expansion operation. Include a secret sentinel in
failed transport output and prove that the rendered postlude emits only the
fixed warning. Ensure that the ordinary generated SSH branch creation marker
and selected checkout behavior still follow their existing rules.

Run from the repository root. Rerun Task 01's Kubernetes failure check because
both orders touch the same output capture. Reuse its passing browser checks
when their inputs remain stable.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^(TestKandevBranchCheckoutPostlude(_HasInvariantSteps|_LandsOnFeatureBranch|_PreservesHistoryForRemoteBranch|_UnshallowsSingleBranchClone|WarnsWhenUnshallowFails)|TestKubernetesBootstrap(ReportsShallowHistoryWarning|ReportsContributionFetchFailure|RunsPrepareBeforeSignallingEntrypoint))$' ./internal/agent/runtime/lifecycle)
(cd apps && pnpm --filter @kandev/web exec vitest run components/session/prepare-progress.test.tsx)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go` and
  `default_scripts_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
  and `kubernetes_prepare_warning_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `docs/public/executors.md`

## Dependencies

[Task 01](task-01-contribution-fetch-failures.md) supplies the managed stderr
reader. Once that reader is in place, the warning can be coded before the
shared Kubernetes verification. Close Task 01 first.

## Risks

Printing only to stderr leaves successful Kubernetes launches silent. Assert
the delivered progress step as well as the shell output. The warning step's
index must preserve prior preparation steps in the recorder.

## Parallelism

`sequential`

## Inputs

- [Generated branch criterion](../../specs/executors/requirements/repository-branch-resolution.md#req-executors-repository-branch-002-selected-remote-checkout)
  and [history expansion design](../../specs/executors/system-design/repository-branch-resolution.md#best-effort-history-expansion)
- `KandevBranchCheckoutPostlude` and `generatedSSHBranchCheckoutPostlude` share
  one template. `withBranchCheckout` chooses the strict explicit or
  contribution path separately.
- `bootstrapPod` and `reportPortableConfigWarnings` show the bootstrap and
  existing completed-warning callback patterns.
- `apps/web/components/session/prepare-progress.test.tsx` covers the generic
  warning in the existing panel.

## Results

The red postlude test continued checkout without emitting a warning. The red bootstrap test reported no progress warning. The integrated regressions and adjacent success controls passed after the fix.

```json
[
  {
    "id": "generated-branch-unshallow-warning",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with the implementation diff",
    "digest": "beeb93e5cc930f8ff348b9709d25deae34f572c43211506826a3ddc22a12677b",
    "observed": "Real Git checkout retained the existing task branch and incomplete history after HTTP 504, emitted the fixed warning once, and suppressed raw transport diagnostics. The full and successfully expanded clone controls passed.",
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
    "id": "kubernetes-shallow-history-progress",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with the implementation diff",
    "digest": "beeb93e5cc930f8ff348b9709d25deae34f572c43211506826a3ddc22a12677b",
    "observed": "Simulated Kubernetes exec surfaced the completed warning, preserved existing prepare steps, and signaled agent startup. The existing preparation panel suite passed its warning rendering checks.",
    "evidence": [
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/prepare-progress-summary.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend.log": "0878d04d27d09737f07669299554c8430e00debe4f37c46a1bc8977f9d5e912e",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/backend-final.log": "5f6a6352cc2fc8ababb3a3ba2095360b545dd084937e2e3c0bcadc5bbab7e424",
      "/root/.kandev/tasks/https-github-com-kdl_ot46ad4t/.kandev-artifacts/runs/issue-6531-implementation.jFfIYL/prepare-progress-summary.txt": "a50a72b3e11cccb7533397bd5a8b8df3988685cf845bad410bb0dde071290ff0"
    }
  }
]
```
