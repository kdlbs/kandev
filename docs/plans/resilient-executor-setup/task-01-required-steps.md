---
id: "01-required-steps"
specification_version: 1
title: "Finish required steps after a prepare script fails"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.2
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.4
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.5
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.7
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
---

# Task 01: Finish required steps after a prepare script fails

## Summary

Sprites, SSH and Kubernetes run the required steps when the prepare script fails, then start the agent. Default scripts install agents outside the repository directory.

## In scope

- Remote script runner with its own process group, time limit and confirmed stop.
- Required-steps script for each executor type.
- Cancellation and transport error handling.
- Agent installation from the home directory and a health check before controller start.

## Out of scope

- Docker and the saved setup stage (Task 02).
- Presentation of the result (Tasks 03 and 06).

## Acceptance

- A failing command of any kind in the prepare script does not stop the launch when required steps pass.
- No process of a failed or timed-out script can change files after the required steps start.
- A failed required step, an unconfirmed stop or a cancelled launch still stops it.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agent/runtime/lifecycle/default_scripts.go",
  "apps/backend/internal/agent/runtime/lifecycle/default_scripts_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go",
  "apps/backend/internal/agent/runtime/lifecycle/prepare_output.go",
  "apps/backend/internal/agent/runtime/lifecycle/required_steps.go",
  "apps/backend/internal/agent/runtime/lifecycle/required_steps_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner.go",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go",
  "apps/backend/internal/scriptengine/providers.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_stream_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_posix_shell_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_taskdir_guard.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_taskdir_marker_remove_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_taskdir_recovery_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner/common.sh",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner/confirm.sh",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner/runner.sh",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner_race_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl.go",
  "apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl_test.go",
  "docs/decisions/2026-12-30-continue-after-environment-script-failure.md"
 ],
 "scenarios": [
  {
   "id": "script-fails",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.4"
   ],
   "owner": "01-required-steps",
   "setup": "run each executor path with scripts that end in exit 1, a missing command, a timeout and a failed npm shim",
   "action": "launch",
   "expected": "required steps run once, branch and local files are kept, agent start is reached",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "late-writer",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3"
   ],
   "owner": "01-required-steps",
   "setup": "run the generated runner with a script whose child ignores termination and writes to the checkout after the limit; repeat with a script that exits 1 and leaves the child",
   "action": "reach a short limit, run the required steps, then wait past the write time",
   "expected": "the child is gone before the first required step and the checkout never changes",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "unconfirmed-stop",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8"
   ],
   "owner": "01-required-steps",
   "setup": "drop the report on each transport; let the second command succeed, then fail, and reuse the recorded process ID",
   "action": "reach the limit",
   "expected": "success continues; failure stops the launch without required steps, SSH keeps its directory, and the unrelated process survives",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "required-fails",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.2"
   ],
   "owner": "01-required-steps",
   "setup": "make the repository unreachable after a script failure",
   "action": "launch",
   "expected": "launch stops with the required step output",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "cancelled",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.7"
   ],
   "owner": "01-required-steps",
   "setup": "cancel during the script and during a transport failure",
   "action": "stop the launch",
   "expected": "script processes are stopped, no required step and no agent start",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "repo-config",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.5"
   ],
   "owner": "01-required-steps",
   "setup": "put a failing tool configuration in a real temporary repository",
   "action": "run the default script with a fake npm that fails in that directory",
   "expected": "agent installation succeeds from home",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  }
 ]
}
```

## Verification

Run the block from the repository root.

```bash
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'Prepare|RequiredSteps|DefaultScript|Sprite|SSH|KubernetesPrepare|ScriptRunner')
(cd apps/backend && go test ./internal/scriptengine)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/default_scripts_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/prepare_output.go`
- `apps/backend/internal/agent/runtime/lifecycle/required_steps.go`
- `apps/backend/internal/agent/runtime/lifecycle/required_steps_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go`
- `apps/backend/internal/scriptengine/providers.go`

## Dependencies

None.

## Risks

- macOS hosts have no setsid and Windows has no process groups. Each needs its own runner test.
- Profiles store old copies of the defaults, so tests must include one stored copy.
- A second controller start must not replace a healthy controller.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "script-fails",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "Runner confirms failed commands before required steps; the Sprites simulation records prepare, confirm and required commands, and the existing SSH checkout is retained.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-scriptengine.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log": "c9b5ee8a801e3e2fd944d921ddf0ab525677305eecae4f7da54f88408df7402a",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log": "82aabb0d5f1a97fd9784ac8dfecc05d9e7164699463e0c0f7ab7e99344c5371b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-scriptengine.log": "3bb795b111bfee05288268bbe17c5da5f8bba7e6f336592c8cd18283d96b05ad",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/scriptengine"
  },
  {
    "id": "late-writer",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "The generated shell stops late-writing children before the next script; runner, setup-stage, Docker and SSH recovery tests all pass.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-1.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-3.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log": "82aabb0d5f1a97fd9784ac8dfecc05d9e7164699463e0c0f7ab7e99344c5371b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-1.log": "f2be7366baf66b2dd5b30a34450d9d9f1a35d78d4f15320810765208dfe52e00",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-3.log": "a2deb573be8e17340da787220cebf86eb22064bc136ce8e76d5b81fd653daf43",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "unconfirmed-stop",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "POSIX and fake-SSH confirmation failures block required-step recovery; TestSSHWindowsScriptRunnerJobObject was skipped because this host is macOS, so the Windows Job Object branch remains unproven. Evidence is intentionally incomplete and remains open.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-3.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-3.log": "a2deb573be8e17340da787220cebf86eb22064bc136ce8e76d5b81fd653daf43",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "blocked",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "required-fails",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "A required-step failure returns only its exit status and blocks agentctl; the Docker entrypoint test verifies no agent start.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-1.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-1.log": "f2be7366baf66b2dd5b30a34450d9d9f1a35d78d4f15320810765208dfe52e00",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "cancelled",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "Cancellation still confirms process stop and returns cancellation without running the required command.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "repo-config",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4d208ea04bccd54f2e07f8583d394d5f9b8ea8605a32c444e81c33e73a92defa",
    "observed": "Agent installation runs outside the repository checkout.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-scriptengine.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-scriptengine.log": "3bb795b111bfee05288268bbe17c5da5f8bba7e6f336592c8cd18283d96b05ad",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/scriptengine"
  },
  {
    "id": "script-fails",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "Exit/nonzero and missing-tool tests ran the required steps; the preserved-checkout test passed. The candidate/current-profile resolver tests pass with A reserved for candidate and B for active, Verify, and agents checks.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-scriptengine.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-scriptengine.log": "c29b88b400c8a906a23baa9095bb0bdcabeb59bbdaf610f1d1aa65817d9d98ba",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/scriptengine",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "late-writer",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "Shell contracts, Docker entrypoint, setup stage, and interrupted SSH late-writer tests all passed; the targeted checks confirm the child is stopped before subsequent steps.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-lifecycle-shards-summary.txt",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-full-package-shard-index.tsv",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-lifecycle-shards-summary.txt": "d8506e5ff901535222fd9a0d121730ffa208ea40e4bc8e79441f1eb45f759832",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-full-package-shard-index.tsv": "ba19940d8a477e7b93000d71b17d8f26fcb097e99c18cea313107f78490312d6",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "unconfirmed-stop",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "POSIX runner and SSH active-root protection tests passed. Windows Job Object stop confirmation could not be run on this macOS host and remains open.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-platform-limitations.txt",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-platform-limitations.txt": "9d0acc0550c15be23d10af62134d05c4bd58facbf0608cebaca9ba824b4c1f68",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "blocked",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command; Windows Job Object test not run on macOS.",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "required-fails",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "Required-step failure tests confirmed raw output is not returned in the Go error and Docker blocks agentctl after required-step failure.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "cancelled",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "Cancellation confirmation tests passed; cancellation does not run required steps or start the agent.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "repo-config",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "a70cee1ccbe6a3ab2b89b99bc52a9b2dc0833010ec43e054fd52807ed6ea89fe",
    "observed": "The default agent install test passed from a temporary repository with configuration affecting the repository shell.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after the runner and active prepare-script semantics were aligned with the current design; scenario tests were rerun on this revision."
  },
  {
    "id": "cancelled",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4cb8739ba92cb466a342c6cac82ba82ad643bc9075c2f3d672a3e5e17526a6ee",
    "observed": "Cancellation confirmation tests passed; cancellation does not run required steps or start the agent.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "late-writer",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4cb8739ba92cb466a342c6cac82ba82ad643bc9075c2f3d672a3e5e17526a6ee",
    "observed": "Shell contracts, Docker entrypoint, setup stage, and interrupted SSH late-writer tests all passed; the targeted checks confirm the child is stopped before subsequent steps.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-lifecycle-shards-summary.txt",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-full-package-shard-index.tsv",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-lifecycle-shards-summary.txt": "d8506e5ff901535222fd9a0d121730ffa208ea40e4bc8e79441f1eb45f759832",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-full-package-shard-index.tsv": "ba19940d8a477e7b93000d71b17d8f26fcb097e99c18cea313107f78490312d6",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "repo-config",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4cb8739ba92cb466a342c6cac82ba82ad643bc9075c2f3d672a3e5e17526a6ee",
    "observed": "The default agent install test passed from a temporary repository with configuration affecting the repository shell.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "required-fails",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4cb8739ba92cb466a342c6cac82ba82ad643bc9075c2f3d672a3e5e17526a6ee",
    "observed": "Required-step failure tests confirmed raw output is not returned in the Go error and Docker blocks agentctl after required-step failure.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "script-fails",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "4cb8739ba92cb466a342c6cac82ba82ad643bc9075c2f3d672a3e5e17526a6ee",
    "observed": "Exit/nonzero and missing-tool tests ran the required steps; the preserved-checkout test passed. The candidate/current-profile resolver tests pass with A reserved for candidate and B for active, Verify, and agents checks.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-scriptengine.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-scriptengine.log": "c29b88b400c8a906a23baa9095bb0bdcabeb59bbdaf610f1d1aa65817d9d98ba",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/scriptengine",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  }
]
```
