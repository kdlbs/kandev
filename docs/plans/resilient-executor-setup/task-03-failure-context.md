---
id: "03-failure-context"
specification_version: 1
title: "Record the failure and tell the agent"
status: in_progress
wave: 3
depends_on:
  - "02-docker-and-setup-stage"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.1
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
---

# Task 03: Record the failure and tell the agent

## Summary

Preparation steps carry the script identity, exit status and sanitized output. The first prompt after a failed script names the failures.

## In scope

- Step fields in events, session metadata and launch errors.
- Bounded system block in the first prompt.

## Out of scope

- Web presentation (Task 06).

## Acceptance

- One sanitized result reaches events, reload and the stopped-launch error.
- Only the session whose launch created the environment receives the block.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agent/runtime/lifecycle/env_preparer.go",
  "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_startup.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_startup_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go",
  "apps/backend/internal/sysprompt/sysprompt.go",
  "apps/backend/internal/sysprompt/environment_failure_test.go"
 ],
 "scenarios": [
  {
   "id": "redaction",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4"
   ],
   "owner": "03-failure-context",
   "setup": "script prints a profile secret, a token in a URL and a closing system tag",
   "action": "fail the launch step",
   "expected": "no value or tag appears in events, metadata, errors or prompt",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "overflow",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.1"
   ],
   "owner": "03-failure-context",
   "setup": "seven failed repository scripts, then 51 with long names",
   "action": "build the first prompt, with and without the setup capability",
   "expected": "total is stated, seven names and five outputs appear; the second case names 50 and states one omitted; the tools are named only with the capability",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "identity",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4"
   ],
   "owner": "03-failure-context",
   "setup": "one prepare, one shared and two repository failures",
   "action": "reload the session",
   "expected": "each step keeps its kind and repository ID",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "first-prompt",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.1"
   ],
   "owner": "03-failure-context",
   "setup": "launch with a failed prepare script, then resume",
   "action": "send the first prompts",
   "expected": "first prompt lists the step and the approval rule; the resumed session has no block",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  }
 ]
}
```

## Verification

Run the block from the repository root.

```bash
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'Prepare|InitialPrompt|Startup')
(cd apps/backend && go test ./internal/sysprompt)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/env_preparer.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_startup.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_startup_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/sysprompt/environment_failure_test.go`

## Dependencies

Task 02.

## Risks

- Command output is untrusted and can try to instruct the agent.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "redaction",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "da76f87db3261e4907c3d1e56aa6aa676a3c491f6aec54722f0f237a49258dba",
    "observed": "Secret values and system tags are removed from stored/displayed failure context; required-step errors expose status rather than raw output.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log": "c9b5ee8a801e3e2fd944d921ddf0ab525677305eecae4f7da54f88408df7402a",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-6.log": "85b4a5b4c9bc0f5f40293502d03e411189bb9034e2bce7eba6866b2d4f492207",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-sysprompt.log": "bb77db845b7e26074cbbd2844ee6f9069cd8380dbde33c4dc6e3512a589772aa",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt"
  },
  {
    "id": "overflow",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "da76f87db3261e4907c3d1e56aa6aa676a3c491f6aec54722f0f237a49258dba",
    "observed": "The prompt states the total, bounds names and output, and keeps omitted-count information.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-sysprompt.log": "bb77db845b7e26074cbbd2844ee6f9069cd8380dbde33c4dc6e3512a589772aa",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt"
  },
  {
    "id": "identity",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "da76f87db3261e4907c3d1e56aa6aa676a3c491f6aec54722f0f237a49258dba",
    "observed": "Step kind, repository identity and exit status survive reload.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log": "c9b5ee8a801e3e2fd944d921ddf0ab525677305eecae4f7da54f88408df7402a",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "first-prompt",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "da76f87db3261e4907c3d1e56aa6aa676a3c491f6aec54722f0f237a49258dba",
    "observed": "The fresh capable session receives environment failure context in its first prompt; resumed or incapable sessions do not.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-5.log": "c9b5ee8a801e3e2fd944d921ddf0ab525677305eecae4f7da54f88408df7402a",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "redaction",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1c445240de41d9115bd64f240d4e00afa200d115cfc3a4dd86c2ce28159cfb51",
    "observed": "Prepare and required-step output redaction, system-tag removal, and secret-safe error tests passed.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt",
    "resolution": "Refreshed after the shared design update; current redaction, output bounds, identity, and prompt tests were rerun."
  },
  {
    "id": "overflow",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1c445240de41d9115bd64f240d4e00afa200d115cfc3a4dd86c2ce28159cfb51",
    "observed": "Failure-context tests passed for total count, name cap, and first-five bounded output behavior.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt",
    "resolution": "Refreshed after the shared design update; current redaction, output bounds, identity, and prompt tests were rerun."
  },
  {
    "id": "identity",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1c445240de41d9115bd64f240d4e00afa200d115cfc3a4dd86c2ce28159cfb51",
    "observed": "Prepare-step identity and exit code remained available after reload.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after the shared design update; current redaction, output bounds, identity, and prompt tests were rerun."
  },
  {
    "id": "first-prompt",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1c445240de41d9115bd64f240d4e00afa200d115cfc3a4dd86c2ce28159cfb51",
    "observed": "Fresh capable session first-prompt test passed; the initial prompt includes the scoped failure context and proposal rules.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-first-prompt-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-first-prompt-selection.log": "a5622e301b8e8c6298f5859ec9b1648637aaae6a4717e4b568f74ce5301ea723",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/agent/runtime/lifecycle -run TestInitialPromptEnvironmentFailureContextIsScopedToFreshCapableSession",
    "resolution": "Refreshed after the shared design update; current redaction, output bounds, identity, and prompt tests were rerun."
  },
  {
    "id": "first-prompt",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "629cc87ddd6098078238e8fd9d73d7eb93cd360bb325b4b1c14b0035d9955216",
    "observed": "Fresh capable session first-prompt test passed; the initial prompt includes the scoped failure context and proposal rules.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-first-prompt-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-first-prompt-selection.log": "a5622e301b8e8c6298f5859ec9b1648637aaae6a4717e4b568f74ce5301ea723",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/agent/runtime/lifecycle -run TestInitialPromptEnvironmentFailureContextIsScopedToFreshCapableSession",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "identity",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "629cc87ddd6098078238e8fd9d73d7eb93cd360bb325b4b1c14b0035d9955216",
    "observed": "Prepare-step identity and exit code remained available after reload.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "overflow",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "629cc87ddd6098078238e8fd9d73d7eb93cd360bb325b4b1c14b0035d9955216",
    "observed": "Failure-context tests passed for total count, name cap, and first-five bounded output behavior.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "redaction",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "629cc87ddd6098078238e8fd9d73d7eb93cd360bb325b4b1c14b0035d9955216",
    "observed": "Prepare and required-step output redaction, system-tag removal, and secret-safe error tests passed.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-sysprompt.log": "8df66c562ec418ebcd6e943ae897db05bc2c85d0b0ae795c7a64e457162ff2ac",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "see batch-T-command-manifest.txt, Exact focused lifecycle command; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/sysprompt",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  }
]
```
