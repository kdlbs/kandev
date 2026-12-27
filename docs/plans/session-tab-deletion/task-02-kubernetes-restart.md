---
id: "02-kubernetes-restart"
specification_version: 1
title: "Settle stopped Kubernetes agents after restart"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.2
system_design:
  - ../../specs/executors/system-design/kubernetes-failure-recovery.md
---

# Settle stopped Kubernetes agents after restart

## Summary

Restore the existing restart contract after recoverable teardown. Preserve the workspace and prevent ambiguous evidence from releasing the guard.

## In scope

Controller lookup and startup recovery for waiting Kubernetes sessions.

## Out of scope

UI changes, changing timeouts, recreating Pods or replaying active work.

## Acceptance

AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.2 The original session can resume using its retained workspace after backend restart.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/org_secret_kubernetes_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_profile_recovery_review_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_profile_slots_test.go",
    "apps/web/e2e/tests/kubernetes/kubernetes-failure-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "retained-workspace",
      "owner": "02-kubernetes-restart",
      "ac": [
        "AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.2"
      ],
      "setup": "A failed Kubernetes agent left its workspace intact",
      "action": "Restart the backend and resume the waiting session",
      "expected": "The session settles as stopped, Resume preserves the sentinel and the recovered agent answers",
      "check": "Go lifecycle tests and managed Kubernetes restart test",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused lifecycle tests for explicit absence, generic no-match, ownership and delivery guards. The existing container journey checks the stopped state before opening the task and verifies workspace identity and the next reply after Resume.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run "Test(KubernetesStoppedInstance|KubernetesRecovery|RemoteRecoveryAgentStopped|RemoteRecoveryConfirmedAbsenceSettlesGuard|RemoteRecoveryAbsence|DeferredRemoteRecovery)" -count=1)
(cd apps/web && VERSION=v0.0.0-e2e pnpm e2e:run --host --shards 1 --project containers tests/kubernetes/kubernetes-failure-recovery.spec.ts --grep 'backend restart')
```

## Files likely touched

The lifecycle files listed in Scenarios and the linked system design.

## Dependencies

None

## Risks

A generic 404 can indicate an unsupported control route. Only the exact authenticated response proves absence.

## Parallelism

sequential

## Inputs

[Retained failure recovery](../../specs/executors/system-design/kubernetes-failure-recovery.md)

## Results

CI timed out with the session reconnecting. The focused tests reproduced the retained guard before the change. The cluster reproduced the stuck guard with a settled delivery record, so the regression test covers that phase as well. The lifecycle regression tests, changed Go lint and the original Kubernetes restart journey passed after the repair. The full backend suite then exposed stale outcome assertions in the organization secret and workspace profile fixtures. They now expect a stopped agent after exact control-instance absence. The expanded race-enabled verification passed with the following command.

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run "Test(OrgSecretKubernetesRecovery|WorkspaceSlot|WorkspaceProfileSlotKubernetesRecovery|KubernetesStoppedInstance|KubernetesRecovery|RemoteRecoveryAgentStopped|RemoteRecoveryConfirmedAbsenceSettlesGuard|RemoteRecoveryAbsence|DeferredRemoteRecovery)" -count=1)
```

```json
[
  {
    "id": "retained-workspace",
    "attempt": 1,
    "revision": "36ea6e3f76 + working tree",
    "digest": "aca37a97244a3d6beb4c7ea2c5869771de81c381cfe1c85eaca5fd8a2af55c44",
    "observed": "After backend restart, the waiting session settled as stopped. Resume reused the Pod and preserved the sentinel. Active and ambiguous recovery cases stayed guarded.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tabgogreen3",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tabgolint2",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/kubernetes.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tabgogreen3": "5a7e8ec58959ab57d5f98a21fc44f01326fd0d4b10aab5c35facaeef4cabdb64",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tabgolint2": "3570f914d44194d3e6b5714b752d01771a3b37d81923307d6661dbce21f097f5",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/kubernetes.log": "f204490c322834e94b5ce0143860825e69f296deda08b031a2c24c07caef6c61"
    },
    "verdict": "pass"
  },
  {
    "id": "retained-workspace",
    "attempt": 2,
    "resolution": "Updated stale exact-absence expectations and reran the affected tests.",
    "revision": "0168aafd50 + working tree",
    "digest": "10ee1c75ab549b5c9375daf1762e430d00325099cc52e5cbed5b7353859e62a7",
    "observed": "The credential and workspace recovery fixtures pass with the stopped outcome after an exact absence response. The Kubernetes restart journey again settled the session as stopped, resumed in the same workspace and received a reply.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-red",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-green",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-lint",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/kubernetes.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-red": "a079b4e4e833050ef15493258dd05a1f2cac8818ebae423644e4382f457d2dae",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-green": "ef79cf99210442e886b7f8a65fa84f76094eaf90e8c4147bf57e1d45ba701083",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/fu-lint": "3570f914d44194d3e6b5714b752d01771a3b37d81923307d6661dbce21f097f5",
      "~/.cache/kdev-control/runs/tab-spinner-fixup-149ad017/kubernetes.log": "f3d77870d2f8f45bf57d23e1722f243c846cd356ec38dddddc0ccff333e173d9"
    },
    "verdict": "pass"
  }
]
```
