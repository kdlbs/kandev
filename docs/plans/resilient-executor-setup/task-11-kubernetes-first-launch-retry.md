---
id: "11-kubernetes-first-launch-retry"
specification_version: 1
title: "Recover a failed first Kubernetes launch"
status: in_progress
wave: 8
depends_on: []
finishes_after:
  - "01-required-steps"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.9
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.8
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
---

# Task 11: Recover a failed first Kubernetes launch

## Summary

A confirmed rollback of a newly created Kubernetes workload clears only its
provisional task-environment inventory, so the next launch can provision a
fresh environment. Failed retained Kubernetes environments offer the existing
safe Reset Environment path on desktop and phone.

## In scope

- Provisional Kubernetes inventory release after confirmed rollback.
- Preservation of inventory on rollback errors or retained resources.
- Reset Environment visibility for failed Kubernetes task environments.
- Tests for first-launch retry, rollback uncertainty and reset safety.

## Out of scope

- Relaxing task-directory or Kubernetes resource ownership checks.
- Automatic cleanup of retained workloads whose rollback was not confirmed.

## Acceptance

- A first failed Pod launch can retry after its created resources are confirmed gone.
- Retained or uncertain Kubernetes resources keep their record until safe reset.
- A failed Kubernetes task environment offers Reset Environment; cleanup failures retain its record.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_environment.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_task_pod_retry_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_kubernetes_environment_cleanup.go",
    "apps/web/components/task/executor-environment-disclosure.tsx",
    "apps/web/lib/task/executor-environment-reset.ts",
    "apps/web/lib/task/executor-environment-reset.test.ts"
  ],
  "scenarios": [
    {
      "id": "confirmed-first-launch-rollback",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.9"
      ],
      "owner": "11-kubernetes-first-launch-retry",
      "setup": "create a fresh Kubernetes task environment, fail after Pod and managed PVC creation, and confirm their rollback",
      "action": "retry the same launch; separately make Pod rollback fail and exercise a retained record",
      "expected": "confirmed rollback clears only provisional metadata and retry provisions a new workload; uncertain rollback preserves inventory and blocks unsafe reuse",
      "check": "TestKubernetesTaskPodRetryAfterConfirmedFirstLaunchRollback, TestKubernetesTaskPodFailedRollbackKeepsProvisionalInventory, and TestKubernetesTaskPodInventoryReleaseSkipsRetainedWorkspace in the lifecycle package",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "failed-kubernetes-environment-reset",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.8"
      ],
      "owner": "11-kubernetes-first-launch-retry",
      "setup": "use a failed Kubernetes task environment with recorded workload metadata and no retained control-secret IDs",
      "action": "inspect reset visibility and invoke the existing reset path",
      "expected": "Reset Environment is available for failed Kubernetes environments on desktop and phone; exact recorded workload resources are removed, and a refused or failed cleanup keeps the record",
      "check": "TestKubernetesTaskPodResetDeletesRecordedResourcesWithoutControlSecrets and shouldShowResetEnvironmentAction unit tests",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestKubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)$' -count=1 -timeout=90s
pnpm exec vitest run lib/task/executor-environment-reset.test.ts
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_environment.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_task_pod_retry_test.go`
- `apps/web/components/task/executor-environment-disclosure.tsx`
- `apps/web/lib/task/executor-environment-reset.ts`
- `apps/web/lib/task/executor-environment-reset.test.ts`

## Dependencies

Task 01.

## Risks

Kubernetes deletion must remain identity-checked. A failed reset must never
clear workload metadata.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "confirmed-first-launch-rollback",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "26f5ac048e2b2932681435697719abd86a1abef81eb4645e56041d19fe905af3",
    "observed": "The first failed Pod launch rolled back its Pod and managed PVC and cleared provisional metadata; the retry provisioned a new workload. Failed Pod cleanup kept metadata, an existing claim and retained metadata skipped release, and reset removed the exact recorded Pod and PVC despite missing control-secret IDs.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b"
    },
    "verdict": "pass",
    "command": "set -o pipefail; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(KubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)|DockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|DockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|SSHRequiredWindowsPrepareUsesPowerShellTemplate|ScriptRunnerPreservesShellErrexitForPrepareScripts|EnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget|HTTPGetDefaultScriptReturnsPowerShellForWindowsSSH)$' -count=1 -timeout=90s -v 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
  },
  {
    "id": "failed-kubernetes-environment-reset",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "26f5ac048e2b2932681435697719abd86a1abef81eb4645e56041d19fe905af3",
    "observed": "The reset predicate now exposes the existing reset action for a failed Kubernetes environment and keeps it hidden for a nonfailed Kubernetes environment. The direct lifecycle reset test removed the recorded Pod and PVC without control-secret IDs. Desktop and phone E2E viewports were not run under the local test constraint.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log": "2f240a7c2c44f6a5b96f220cf38cb1a21f2fe3111d35dc6c31ea700ee47a8462"
    },
    "verdict": "blocked",
    "command": "pnpm exec vitest run --reporter=verbose components/settings/profile-edit/profile-edit-form-helpers.test.ts components/settings/profile-edit/profile-scripts-group.test.tsx components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx components/task/chat/prepare-failure-notice.test.tsx lib/task/executor-environment-reset.test.ts"
  }
]
```
