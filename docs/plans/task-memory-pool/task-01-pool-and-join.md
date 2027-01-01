---
id: "01-pool-and-join"
specification_version: 1
title: "Join a shared memory pool"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-MEMORY-001
  - REQ-EXECUTORS-TASK-MEMORY-002
  - REQ-EXECUTORS-TASK-MEMORY-003
acceptance_criteria:
  - AC-EXECUTORS-TASK-MEMORY-001.2
  - AC-EXECUTORS-TASK-MEMORY-001.4
  - AC-EXECUTORS-TASK-MEMORY-001.5
  - AC-EXECUTORS-TASK-MEMORY-002.1
  - AC-EXECUTORS-TASK-MEMORY-002.2
  - AC-EXECUTORS-TASK-MEMORY-003.1
  - AC-EXECUTORS-TASK-MEMORY-003.2
  - AC-EXECUTORS-TASK-MEMORY-003.4
  - AC-EXECUTORS-TASK-MEMORY-003.5
system_design:
  - ../../specs/executors/system-design/task-memory-pool.md
---

# Task 01: Join a shared memory pool

## Summary

Add the pool package and let agentctl join it at startup when its startup
configuration asks for it. Mark task processes as the preferred kill targets and
report an agent that the system stopped for memory.

## In scope

- Usable memory, the Automatic formula, availability and reason codes.
- Slice properties, the scope join, membership check and kill count.
- The optional startup field, with old and absent values meaning off.
- `oom_score_adj` at each agentctl child start and the out-of-memory exit error.

## Out of scope

- Saving the setting, choosing a mode per executor and attaching CLI-mode agents
  (Task 02).
- Any interface (Task 03).

## Acceptance

- agentctl keeps its PID and serves normally whether the join succeeds or fails.
- A child over the limit is killed while agentctl and a sibling child survive.
- With the mode off or absent, agentctl makes no systemd or `oom_score_adj` call.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/common/taskmemory/limit.go",
  "apps/backend/internal/common/taskmemory/limit_test.go",
  "apps/backend/internal/common/taskmemory/join.go",
  "apps/backend/internal/common/taskmemory/join_test.go",
  "apps/backend/internal/common/taskmemory/pool_linux.go",
  "apps/backend/internal/common/taskmemory/pool_other.go",
  "apps/backend/internal/common/taskmemory/pool_linux_integration_test.go",
  "apps/backend/internal/common/config/agentctl.go",
  "apps/backend/internal/common/config/catalog_test.go",
  "apps/backend/cmd/agentctl/main.go",
  "apps/backend/internal/agentctl/server/process/provider_start.go",
  "apps/backend/internal/agentctl/server/process/runner.go",
  "apps/backend/internal/agentctl/server/process/vscode.go",
  "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
  "apps/backend/internal/agentctl/server/process/manager.go",
  "apps/backend/internal/agentctl/server/process/manager_stderr_exit_test.go",
  "apps/backend/internal/agentctl/server/acp/terminal.go",
  "apps/backend/internal/agentctl/server/process/process_signal_unix.go",
  "apps/backend/internal/agentctl/server/process/process_signal_windows.go",
  "apps/backend/internal/agentctl/server/shell/session.go",
  "apps/backend/internal/agentctl/server/utility/acp_command.go",
  "apps/backend/internal/agentctl/server/utility/acp_executor.go",
  "apps/backend/internal/agentctl/server/utility/codex_app_server.go",
  "apps/backend/internal/agentctl/server/utility/managed_runtime_preparation.go",
  "apps/backend/internal/agentctl/server/utility/runtime_observation.go"
 ],
 "scenarios": [
  {
   "id": "pool-kills-child-only",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.4",
    "AC-EXECUTORS-TASK-MEMORY-001.5",
    "AC-EXECUTORS-TASK-MEMORY-002.1"
   ],
   "owner": "01-pool-and-join",
   "setup": "Linux host with a user manager; unique temporary slice limited to 512 MiB; test helper process joined",
   "action": "Start one small child and one child that allocates 2 GiB",
   "expected": "Only the large child is killed; helper and small child stay alive; kill count increases; slice is removed",
   "check": "Opt-in Go integration test",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "automatic-limit",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.2",
    "AC-EXECUTORS-TASK-MEMORY-001.5"
   ],
   "owner": "01-pool-and-join",
   "setup": "Usable memory of 4, 16, 22, 32 and 64 GiB, and a smaller parent cgroup limit",
   "action": "Compute the limit",
   "expected": "2, 12, 16.5, 24 and 56 GiB, swap half of each; the smaller parent limit wins",
   "check": "Go table test",
   "surfaces": []
  },
  {
   "id": "join-outcomes",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-003.1",
    "AC-EXECUTORS-TASK-MEMORY-003.2",
    "AC-EXECUTORS-TASK-MEMORY-003.4",
    "AC-EXECUTORS-TASK-MEMORY-003.5"
   ],
   "owner": "01-pool-and-join",
   "setup": "Fake systemd with success, missing manager, lingering off, refused call, and an existing pool cgroup",
   "action": "Join",
   "expected": "Success is confirmed by cgroup; each failure returns its reason and startup continues; an existing pool is not changed",
   "check": "Go table test",
   "surfaces": []
  },
  {
   "id": "out-of-memory-exit",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-002.2"
   ],
   "owner": "01-pool-and-join",
   "setup": "Agent process with a fake kill counter",
   "action": "Exit by SIGKILL with and without a counter increase, and by a requested stop",
   "expected": "Only the unrequested exit with an increase reports out_of_memory",
   "check": "Go unit test",
   "surfaces": []
  }
 ]
}
```

## Verification

Highest risk: a kill stops agentctl and with it every local session. Run
`pool-kills-child-only` before the remaining work and expect the helper to
survive. It needs no lingering because it calls the pool layer directly.

```bash
(cd apps/backend && KANDEV_TASKMEMORY_INTEGRATION=1 go test ./internal/common/taskmemory/ -count=1 -v)
(cd apps/backend && go test ./internal/common/config/ ./cmd/agentctl/ -count=1)
(cd apps/backend && go test ./internal/agentctl/server/process/ ./internal/agentctl/server/acp/ -run 'WaitForExit|OutOfMemory|Terminal|Interactive' -count=1)
(cd apps/backend && GOOS=darwin go build ./cmd/agentctl && GOOS=windows go build -o /dev/null ./cmd/agentctl)
```

## Files likely touched

- `apps/backend/internal/common/taskmemory/limit.go`
- `apps/backend/internal/common/taskmemory/limit_test.go`
- `apps/backend/internal/common/taskmemory/join.go`
- `apps/backend/internal/common/taskmemory/join_test.go`
- `apps/backend/internal/common/taskmemory/pool_linux.go`
- `apps/backend/internal/common/taskmemory/pool_other.go`
- `apps/backend/internal/common/taskmemory/pool_linux_integration_test.go`
- `apps/backend/internal/common/config/agentctl.go`
- `apps/backend/internal/common/config/catalog_test.go`
- `apps/backend/cmd/agentctl/main.go`
- `apps/backend/internal/agentctl/server/process/provider_start.go`
- `apps/backend/internal/agentctl/server/process/runner.go`
- `apps/backend/internal/agentctl/server/process/vscode.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/manager_stderr_exit_test.go`
- `apps/backend/internal/agentctl/server/acp/terminal.go`
- `apps/backend/internal/agentctl/server/process/process_signal_unix.go`
- `apps/backend/internal/agentctl/server/process/process_signal_windows.go`
- `apps/backend/internal/agentctl/server/shell/session.go`
- `apps/backend/internal/agentctl/server/utility/acp_command.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`
- `apps/backend/internal/agentctl/server/utility/codex_app_server.go`
- `apps/backend/internal/agentctl/server/utility/managed_runtime_preparation.go`
- `apps/backend/internal/agentctl/server/utility/runtime_observation.go`

## Dependencies

None.

## Risks

- The join must finish before the first child starts, or that child stays outside.
- The integration test must refuse to use the production slice name.

## Parallelism

`sequential`

## Inputs

- [Joining the pool](../../specs/executors/system-design/task-memory-pool.md#joining-the-pool)
  and [Kill preference and reporting](../../specs/executors/system-design/task-memory-pool.md#kill-preference-and-reporting).
- `apps/backend/cmd/agentctl/main.go`: `runMain`, join after
  `config.StartupConfigFromEnv` and before `run`.
- `apps/backend/internal/common/config/agentctl.go`: `AgentctlStartupConfig`;
  extend `TestAgentctlStartupConfigRoundTripsAndRejectsInvalidValues`.
- `apps/backend/internal/system/sleepinhibition/inhibitor_linux.go`: godbus use.
- `apps/backend/internal/agentctl/server/process/manager_stderr_exit_test.go`:
  `TestWaitForExitPreservesStderrAfterProcessExit`, the exit pattern.

## Results

```json
[
 {
  "id": "pool-kills-child-only",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "98612f5b7300a1d1db8f04ba49158c50f63e6e2f1cd7093ca4f7475bf6196618",
  "command": "KANDEV_TASKMEMORY_INTEGRATION=1 go test ./internal/common/taskmemory/ -v",
  "observed": "On real systemd only the oversized child was killed; helper and sibling survived, the kill count rose, live resize applied and no unit remained. Repeated attach and close did not crash the process.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log": "fa6bc8c8de6723d338d228e1524c409bc97de06e767e00505969a274c0b6cbde"
  },
  "verdict": "pass"
 },
 {
  "id": "automatic-limit",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "98612f5b7300a1d1db8f04ba49158c50f63e6e2f1cd7093ca4f7475bf6196618",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Every table size matched, swap was half and the smaller parent limit won.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log": "fa6bc8c8de6723d338d228e1524c409bc97de06e767e00505969a274c0b6cbde"
  },
  "verdict": "pass"
 },
 {
  "id": "join-outcomes",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "98612f5b7300a1d1db8f04ba49158c50f63e6e2f1cd7093ca4f7475bf6196618",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Success was confirmed by cgroup, each failure returned its reason and an existing pool was unchanged.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/pool.log": "fa6bc8c8de6723d338d228e1524c409bc97de06e767e00505969a274c0b6cbde"
  },
  "verdict": "pass"
 },
 {
  "id": "out-of-memory-exit",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "98612f5b7300a1d1db8f04ba49158c50f63e6e2f1cd7093ca4f7475bf6196618",
  "command": "go test ./internal/agentctl/server/process ./internal/agentctl/server/acp -run 'WaitForExit|OutOfMemory|Terminal|Interactive'",
  "observed": "Only the unrequested kill with a counter increase reported out_of_memory.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/process.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/process.log": "41135308458d5991c0388a874728b2f54f28190ea49defe59836db7d4e2a466d"
  },
  "verdict": "pass"
 },
 {
  "id": "pool-kills-child-only",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a95f451c1283eadc7807da1f54cd15e99074a9e83abd0079de9c392481661774",
  "command": "KANDEV_TASKMEMORY_INTEGRATION=1 go test ./internal/common/taskmemory/ -v",
  "observed": "On real systemd only the oversized child was killed; helper and sibling survived, the kill count rose, live resize applied and no unit remained. Repeated attach and close did not crash the process.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log": "0266739cfc80e86b28a2181cfe88315581377f60c6c48d620a95919e301bd497"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "automatic-limit",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a95f451c1283eadc7807da1f54cd15e99074a9e83abd0079de9c392481661774",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Every table size matched, swap was half and the smaller parent limit won.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log": "0266739cfc80e86b28a2181cfe88315581377f60c6c48d620a95919e301bd497"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "join-outcomes",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a95f451c1283eadc7807da1f54cd15e99074a9e83abd0079de9c392481661774",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Success was confirmed by cgroup, each failure returned its reason and an existing pool was unchanged.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/pool.log": "0266739cfc80e86b28a2181cfe88315581377f60c6c48d620a95919e301bd497"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged."
 },
 {
  "id": "out-of-memory-exit",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "a95f451c1283eadc7807da1f54cd15e99074a9e83abd0079de9c392481661774",
  "command": "go test ./internal/agentctl/server/process ./internal/agentctl/server/acp -run 'WaitForExit|OutOfMemory|Terminal|Interactive'",
  "observed": "Only the unrequested kill with a counter increase reported out_of_memory.",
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
  "id": "pool-kills-child-only",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "d9f06c5e6c7f1f295e7925fc89f4c9c4a974e0ed81a4ca2ad5c9c31d82db689d",
  "command": "KANDEV_TASKMEMORY_INTEGRATION=1 go test ./internal/common/taskmemory/ -v",
  "observed": "On real systemd only the oversized child was killed; helper and sibling survived, the kill count rose, live resize applied and no unit remained. Repeated attach and close did not crash the process.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log": "95008668823cb6ed9bb4a35bfb8c0fb319ca511f8b958b6a65629f07f5e83a47"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "automatic-limit",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "d9f06c5e6c7f1f295e7925fc89f4c9c4a974e0ed81a4ca2ad5c9c31d82db689d",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Every table size matched, swap was half and the smaller parent limit won.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log": "95008668823cb6ed9bb4a35bfb8c0fb319ca511f8b958b6a65629f07f5e83a47"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "join-outcomes",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "d9f06c5e6c7f1f295e7925fc89f4c9c4a974e0ed81a4ca2ad5c9c31d82db689d",
  "command": "go test ./internal/common/taskmemory/ -v",
  "observed": "Success was confirmed by cgroup, each failure returned its reason and an existing pool was unchanged.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/pool.log": "95008668823cb6ed9bb4a35bfb8c0fb319ca511f8b958b6a65629f07f5e83a47"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged."
 },
 {
  "id": "out-of-memory-exit",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "d9f06c5e6c7f1f295e7925fc89f4c9c4a974e0ed81a4ca2ad5c9c31d82db689d",
  "command": "go test ./internal/agentctl/server/process ./internal/agentctl/server/acp -run 'WaitForExit|OutOfMemory|Terminal|Interactive'",
  "observed": "Only the unrequested kill with a counter increase reported out_of_memory.",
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
