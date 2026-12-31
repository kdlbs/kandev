---
id: "02-setting-and-wiring"
specification_version: 1
title: "Add the setting and apply it"
status: done
wave: 2
depends_on:
  - 01-pool-and-join
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-MEMORY-001
  - REQ-EXECUTORS-TASK-MEMORY-002
  - REQ-EXECUTORS-TASK-MEMORY-003
  - REQ-EXECUTORS-TASK-MEMORY-004
  - REQ-EXECUTORS-TASK-MEMORY-005
acceptance_criteria:
  - AC-EXECUTORS-TASK-MEMORY-001.1
  - AC-EXECUTORS-TASK-MEMORY-001.3
  - AC-EXECUTORS-TASK-MEMORY-001.6
  - AC-EXECUTORS-TASK-MEMORY-002.3
  - AC-EXECUTORS-TASK-MEMORY-003.1
  - AC-EXECUTORS-TASK-MEMORY-003.3
  - AC-EXECUTORS-TASK-MEMORY-003.4
  - AC-EXECUTORS-TASK-MEMORY-003.6
  - AC-EXECUTORS-TASK-MEMORY-004.1
  - AC-EXECUTORS-TASK-MEMORY-004.2
  - AC-EXECUTORS-TASK-MEMORY-004.3
  - AC-EXECUTORS-TASK-MEMORY-004.4
  - AC-EXECUTORS-TASK-MEMORY-004.5
  - AC-EXECUTORS-TASK-MEMORY-005.1
  - AC-EXECUTORS-TASK-MEMORY-005.2
system_design:
  - ../../specs/executors/system-design/task-memory-pool.md
---

# Task 02: Add the setting and apply it

## Summary

Save the setting, expose it to administrators and apply changes to the running
pool. Pass the right mode to each executor and place local CLI-mode agents in
the same pool.

## In scope

- The settings store, service, routes, state calculation and pause.
- Resolving the setting before agentctl is launched or adopted.
- Independent local and remote values per executor, and the start hook on the backend's `InteractiveRunner`.
- The unavailable implementation in the browser-test profile.

## Out of scope

- The interface, locales and public documentation (Task 03).

## Acceptance

- A saved size changes the active limit without a restart, and a failed systemd
  call never reports `active`.
- Pause leaves the saved row unchanged and ends when the backend restarts.
- A failed CLI-mode attachment leaves that agent running and logs the reason.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/system/taskmemory/types.go",
  "apps/backend/internal/system/taskmemory/store.go",
  "apps/backend/internal/system/taskmemory/service.go",
  "apps/backend/internal/system/taskmemory/service_test.go",
  "apps/backend/internal/system/taskmemory/handler.go",
  "apps/backend/internal/system/taskmemory/handler_test.go",
  "apps/backend/internal/system/system.go",
  "apps/backend/internal/system/system_authz_test.go",
  "apps/backend/internal/backendapp/main.go",
  "apps/backend/internal/backendapp/agentctl.go",
  "apps/backend/internal/backendapp/agents.go",
  "apps/backend/internal/agent/runtime/lifecycle/agentctl_startup.go",
  "apps/backend/internal/agent/runtime/lifecycle/agentctl_startup_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
  "apps/backend/internal/agentctl/server/process/interactive_runner.go",
  "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
  "apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go",
  "apps/backend/internal/common/taskmemory/pool_linux.go",
  "apps/backend/internal/common/taskmemory/join.go",
  "apps/backend/internal/common/config/agentctl.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
  "apps/backend/internal/backendapp/types.go",
  "apps/backend/internal/backendapp/task_memory_startup_test.go"
 ],
 "scenarios": [
  {
   "id": "settings-api",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.1",
    "AC-EXECUTORS-TASK-MEMORY-001.3",
    "AC-EXECUTORS-TASK-MEMORY-002.3",
    "AC-EXECUTORS-TASK-MEMORY-005.1",
    "AC-EXECUTORS-TASK-MEMORY-005.2",
    "AC-EXECUTORS-TASK-MEMORY-003.6"
   ],
   "owner": "02-setting-and-wiring",
   "setup": "Empty store, administrator and member; also an unsupported platform",
   "action": "Read, save valid and invalid values, read again",
   "expected": "Both settings off by default and saved independently; valid values persist; invalid values change nothing; member write is denied; Automatic size and kill count are returned; on the unsupported platform a local mode is rejected and remote is saved",
   "check": "Go service and handler tests",
   "surfaces": []
  },
  {
   "id": "live-changes",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-003.1",
    "AC-EXECUTORS-TASK-MEMORY-004.1",
    "AC-EXECUTORS-TASK-MEMORY-004.2",
    "AC-EXECUTORS-TASK-MEMORY-004.3",
    "AC-EXECUTORS-TASK-MEMORY-004.4"
   ],
   "owner": "02-setting-and-wiring",
   "setup": "Fake pool with the helper inside, outside, adopted and failing",
   "action": "Resize, turn off, pause, resume, restart the service",
   "expected": "Limits follow each action; helper outside gives restart_required; an adopted helper regains its limit; failure gives unavailable",
   "check": "Go service test",
   "surfaces": []
  },
  {
   "id": "executor-modes",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-003.3",
    "AC-EXECUTORS-TASK-MEMORY-003.4",
    "AC-EXECUTORS-TASK-MEMORY-004.5"
   ],
   "owner": "02-setting-and-wiring",
   "setup": "Every combination of local off, automatic, custom and remote on, off; one running SSH session",
   "action": "Build startup configuration for every executor; change the remote setting",
   "expected": "Local receives only the local mode; other executors receive Automatic only when remote is on; the running session is not contacted",
   "check": "Go lifecycle test",
   "surfaces": []
  },
  {
   "id": "cli-mode-attached",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.6"
   ],
   "owner": "02-setting-and-wiring",
   "setup": "InteractiveRunner with a recording start hook, then a failing hook",
   "action": "Start a PTY process",
   "expected": "Hook receives the PID after start; failure leaves the process running",
   "check": "Go unit test",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/system/taskmemory/ ./internal/system/ -count=1)
(cd apps/backend && go test ./internal/agent/runtime/lifecycle/ -run 'AgentctlStartup' -count=1)
(cd apps/backend && go test ./internal/agentctl/server/process/ -run 'Interactive' -count=1)
(cd apps/backend && go build ./...)
```

Required CI covers the full Go suite and lint.

## Files likely touched

- `apps/backend/internal/system/taskmemory/types.go`
- `apps/backend/internal/system/taskmemory/store.go`
- `apps/backend/internal/system/taskmemory/service.go`
- `apps/backend/internal/system/taskmemory/service_test.go`
- `apps/backend/internal/system/taskmemory/handler.go`
- `apps/backend/internal/system/taskmemory/handler_test.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/system_authz_test.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/agentctl.go`
- `apps/backend/internal/backendapp/agents.go`
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_startup.go`
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_startup_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agentctl/server/process/interactive_runner.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go`
- `apps/backend/internal/common/taskmemory/pool_linux.go`
- `apps/backend/internal/common/taskmemory/join.go`
- `apps/backend/internal/common/config/agentctl.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`
- `apps/backend/internal/backendapp/types.go`
- `apps/backend/internal/backendapp/task_memory_startup_test.go`

## Dependencies

- 01-pool-and-join

## Risks

- A PTY child that forks before attachment can stay outside. Move the existing
  descendants with the root process.
- The setting must be readable before `provideAgentctlLauncher` runs.

## Parallelism

`sequential`

## Inputs

- [Settings service](../../specs/executors/system-design/task-memory-pool.md#settings-service)
  and [Executor behavior](../../specs/executors/system-design/task-memory-pool.md#executor-behavior).
- `apps/backend/internal/system/sessioncapacity/`: the package to follow.
- `apps/backend/internal/backendapp/agentctl.go`: `provideAgentctlLauncher`,
  `spawnFreshAgentctl`; `agents.go`: the `NewInteractiveRunner` call.
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_startup.go`:
  `agentctlStartupConfigForExecutor`; extend
  `TestAgentctlStartupContractReachesContainerSpriteAndSSHEnvironments`.

## Results

```json
[
 {
  "id": "settings-api",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a9f68b07b178f13f11179ec94a361bc1c488662b6baf22580aee87c43c231e3b",
  "command": "go test ./internal/system/taskmemory/ ./internal/system/ -v",
  "observed": "Defaults were off, local and remote saved independently, invalid values changed nothing and member writes were denied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/api.log": "17b3126e8045bbe92e2cce079e2654cf582438270c17ff79847fd7327e5dd5a3"
  },
  "verdict": "pass"
 },
 {
  "id": "live-changes",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a9f68b07b178f13f11179ec94a361bc1c488662b6baf22580aee87c43c231e3b",
  "command": "go test ./internal/system/taskmemory/ -v",
  "observed": "With a fake pool, resize, off, pause, resume and adoption applied the right limits, and failures never reported active.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/api.log": "17b3126e8045bbe92e2cce079e2654cf582438270c17ff79847fd7327e5dd5a3"
  },
  "verdict": "pass"
 },
 {
  "id": "executor-modes",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a9f68b07b178f13f11179ec94a361bc1c488662b6baf22580aee87c43c231e3b",
  "command": "go test ./internal/agent/runtime/lifecycle -run AgentctlStartup -v",
  "observed": "Local executors received only the local mode; others received Automatic only with remote on.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/process.log": "41135308458d5991c0388a874728b2f54f28190ea49defe59836db7d4e2a466d"
  },
  "verdict": "pass"
 },
 {
  "id": "cli-mode-attached",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a9f68b07b178f13f11179ec94a361bc1c488662b6baf22580aee87c43c231e3b",
  "command": "go test ./internal/agentctl/server/process -run Interactive -v",
  "observed": "The start hook received the PID, and a failing hook left the process running.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/process.log": "41135308458d5991c0388a874728b2f54f28190ea49defe59836db7d4e2a466d"
  },
  "verdict": "pass"
 },
 {
  "id": "settings-api",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "3982c18c7450e06ba88d1ce72b94afe4a92c6733d36c901a858ceedc88080764",
  "command": "go test ./internal/system/taskmemory/ ./internal/system/ -v",
  "observed": "Defaults were off, local and remote saved independently, invalid values changed nothing and member writes were denied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/api.log": "8c78b5858474558651b7f35dd483ca1c5204d6d3e9ff3c8b2d1a2fe19b04c078"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "live-changes",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "3982c18c7450e06ba88d1ce72b94afe4a92c6733d36c901a858ceedc88080764",
  "command": "go test ./internal/system/taskmemory/ -v",
  "observed": "With a fake pool, resize, off, pause, resume and adoption applied the right limits, and failures never reported active.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/api.log": "8c78b5858474558651b7f35dd483ca1c5204d6d3e9ff3c8b2d1a2fe19b04c078"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "executor-modes",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "3982c18c7450e06ba88d1ce72b94afe4a92c6733d36c901a858ceedc88080764",
  "command": "go test ./internal/agent/runtime/lifecycle -run AgentctlStartup -v",
  "observed": "Local executors received only the local mode; others received Automatic only with remote on.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/process.log": "ccfc04e69477dffc599c7a597b3a3ea21be3e81da80e80ebd766d58baa4f96af"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "cli-mode-attached",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "3982c18c7450e06ba88d1ce72b94afe4a92c6733d36c901a858ceedc88080764",
  "command": "go test ./internal/agentctl/server/process -run Interactive -v",
  "observed": "The start hook received the PID, and a failing hook left the process running.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/process.log": "ccfc04e69477dffc599c7a597b3a3ea21be3e81da80e80ebd766d58baa4f96af"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "settings-api",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "32e476ffb3f8345d07d7f0ab6d765e6f8bf59f898be642a24c20edb4c32279ee",
  "command": "go test ./internal/system/taskmemory/ ./internal/system/ -v",
  "observed": "Defaults were off, local and remote saved independently, invalid values changed nothing and member writes were denied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/api.log": "b2bd9d8859f9540492fefe101a7da6c374b2efa837239fa439ff7f5c4b60f530"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "live-changes",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "32e476ffb3f8345d07d7f0ab6d765e6f8bf59f898be642a24c20edb4c32279ee",
  "command": "go test ./internal/system/taskmemory/ -v",
  "observed": "With a fake pool, resize, off, pause, resume and adoption applied the right limits, and failures never reported active.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/api.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/api.log": "b2bd9d8859f9540492fefe101a7da6c374b2efa837239fa439ff7f5c4b60f530"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "executor-modes",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "32e476ffb3f8345d07d7f0ab6d765e6f8bf59f898be642a24c20edb4c32279ee",
  "command": "go test ./internal/agent/runtime/lifecycle -run AgentctlStartup -v",
  "observed": "Local executors received only the local mode; others received Automatic only with remote on.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/process.log": "bbfb45bb43740b2ec2ecbcb1fc017cadf2de07ea113504b248cb077979a9a5c7"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "cli-mode-attached",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "32e476ffb3f8345d07d7f0ab6d765e6f8bf59f898be642a24c20edb4c32279ee",
  "command": "go test ./internal/agentctl/server/process -run Interactive -v",
  "observed": "The start hook received the PID, and a failing hook left the process running.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/process.log": "bbfb45bb43740b2ec2ecbcb1fc017cadf2de07ea113504b248cb077979a9a5c7"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 }
]
```
