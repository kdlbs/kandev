---
id: "06-remote-output-delivery"
title: "Deliver output bursts without disconnects"
status: done
specification_version: 1
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-OUTPUT-001
acceptance_criteria:
  - AC-TASKS-TERMINAL-OUTPUT-001.1
  - AC-TASKS-TERMINAL-OUTPUT-001.2
  - AC-TASKS-TERMINAL-OUTPUT-001.3
  - AC-TASKS-TERMINAL-OUTPUT-001.4
  - AC-TASKS-TERMINAL-OUTPUT-001.5
  - AC-TASKS-TERMINAL-OUTPUT-001.6
  - AC-TASKS-TERMINAL-OUTPUT-001.7
system_design:
  - ../../specs/tasks/system-design/terminal-output-delivery.md
---

# Task 06: Deliver output bursts without disconnects

## Summary

Each viewer gets a byte-bounded queue. Remote agent terminals stay connected, and remote shells, Quick Terminals, and login terminals stop losing bytes unnoticed.

## In scope

- `ptyoutput.Queue` and its use in the three producers and their streams.
- Atomic replay and subscription for shell and login sessions.
- A relay without a second buffer, and a separate notice channel.

## Out of scope

- Local task terminals.
- Retention sizes.
- Repainting after dropped output.

## Acceptance

- A viewer inside the limit receives identical bytes.
- Beyond the limit it stays connected and receives the end of the output.
- A stalled viewer does not delay the process or a second viewer.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/common/ptyoutput/queue.go",
    "apps/backend/internal/common/ptyoutput/queue_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_subscriptions.go",
    "apps/backend/internal/agentctl/server/process/interactive_subscriptions_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
    "apps/backend/internal/agentctl/server/process/interactive_runner.go",
    "apps/backend/internal/agentctl/server/process/passthrough.go",
    "apps/backend/internal/agentctl/server/process/passthrough_control.go",
    "apps/backend/internal/agentctl/server/process/passthrough_terminal.go",
    "apps/backend/internal/agentctl/server/process/passthrough_retention_test.go",
    "apps/backend/internal/agentctl/server/process/provider_replacement_test.go",
    "apps/backend/internal/agentctl/server/shell/session.go",
    "apps/backend/internal/agentctl/server/shell/session_test.go",
    "apps/backend/internal/agentctl/server/api/shell_terminal.go",
    "apps/backend/internal/agentctl/server/api/shell_terminal_test.go",
    "apps/backend/internal/agentctl/server/api/passthrough_stream.go",
    "apps/backend/internal/agentctl/server/api/passthrough_test.go",
    "apps/backend/internal/agentctl/server/api/provider_conformance_test.go",
    "apps/backend/internal/agentctl/server/api/workspace.go",
    "apps/backend/internal/agent/loginpty/manager.go",
    "apps/backend/internal/agent/loginpty/manager_test.go",
    "apps/backend/internal/agent/loginpty/stream_keepalive_test.go",
    "apps/backend/internal/agent/loginpty/handlers.go",
    "apps/backend/internal/agent/loginpty/handlers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ssh_passthrough_test.go"
  ],
  "scenarios": [
    {
      "id": "queue-contract",
      "ac": [
        "AC-TASKS-TERMINAL-OUTPUT-001.1",
        "AC-TASKS-TERMINAL-OUTPUT-001.2",
        "AC-TASKS-TERMINAL-OUTPUT-001.3",
        "AC-TASKS-TERMINAL-OUTPUT-001.5"
      ],
      "setup": "A queue below, at, and above 4 MiB, with split UTF-8 and control sequences.",
      "action": "Push, read, overflow, and close with the race detector on.",
      "expected": "Bytes are identical below the limit. Above it the newest 2 MiB or less starts at a safe boundary. Remaining data arrives before the end.",
      "check": "Run the ptyoutput tests with -race.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "06-remote-output-delivery"
    },
    {
      "id": "slow-viewers",
      "ac": [
        "AC-TASKS-TERMINAL-OUTPUT-001.1",
        "AC-TASKS-TERMINAL-OUTPUT-001.2",
        "AC-TASKS-TERMINAL-OUTPUT-001.4",
        "AC-TASKS-TERMINAL-OUTPUT-001.6",
        "AC-TASKS-TERMINAL-OUTPUT-001.7"
      ],
      "setup": "A PTY that prints 30 MB, with one reading and one stalled viewer, for agent, shell, and login sessions.",
      "action": "Let it finish, then resume the stalled viewer. Connect another viewer during output. Replace the agent PTY.",
      "expected": "Both viewers stay connected and see the last line. The reading viewer has every byte. Replay and live output meet without a gap or repeat.",
      "check": "Run the process, shell, api, and loginpty tests with -race.",
      "surfaces": [],
      "owner": "06-remote-output-delivery"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 -race ./internal/common/ptyoutput/...)
(cd apps/backend && go test -tags fts5 -race ./internal/agentctl/server/process ./internal/agentctl/server/shell ./internal/agentctl/server/api ./internal/agent/loginpty)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

None.

## Risks

- The relay must not wait while it holds the owner lock, and cancelling it must end the wait. An old agentctl on a retained runtime keeps the old behavior.

## Parallelism

`sequential`

## Inputs

- [Terminal output delivery requirements](../../specs/tasks/requirements/terminal-output-delivery.md) and [design](../../specs/tasks/system-design/terminal-output-delivery.md).
- `interactive_subscriptions.go`: `SubscribeOutput`, `bufferAndPublishOutput`.
- `passthrough_terminal.go`: `followTerminal`, `publishTerminal`, `TerminalNotice`.
- `shell/session.go` and `loginpty/manager.go`: `broadcast`, `Subscribe`.

## Results

```json
[
  {
    "id": "queue-contract",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "dc53136fb0f27834b83b050abbc8924674994997e80340953af93ac232d8ebd5",
    "observed": "Race-enabled queue checks passed for byte preservation, overflow, safe trimming, and close behavior.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "95ab7e7c35f27b55b53c1902ba44dfdb46ae016e81efcae5f23f175893b16140"
    },
    "verdict": "pass"
  },
  {
    "id": "slow-viewers",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "dc53136fb0f27834b83b050abbc8924674994997e80340953af93ac232d8ebd5",
    "observed": "Race-enabled producer checks passed for remote agent, shell, and login PTYs, including slow viewers and replay/live registration. The local task-terminal direct-output handoff race remains existing behavior outside this order scope.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "95ab7e7c35f27b55b53c1902ba44dfdb46ae016e81efcae5f23f175893b16140"
    },
    "verdict": "pass"
  },
  {
    "id": "queue-contract",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "dc53136fb0f27834b83b050abbc8924674994997e80340953af93ac232d8ebd5",
    "observed": "Race-enabled queue checks pass for byte preservation, overflow, safe trimming and close behavior.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "f4f513907e188a335a51c2423decd7e5c39bd150c3210c4799c22dd3a4ac3eee"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current origin/main and reran the applicable focused tests and browser or Go checks."
  },
  {
    "id": "slow-viewers",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "dc53136fb0f27834b83b050abbc8924674994997e80340953af93ac232d8ebd5",
    "observed": "Race-enabled producer checks pass for remote agent, shell and login PTYs, including slow viewers and replay/live registration. The local task-terminal direct-output handoff race remains existing behavior outside this order scope.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "f4f513907e188a335a51c2423decd7e5c39bd150c3210c4799c22dd3a4ac3eee"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current origin/main and reran the applicable focused tests and browser or Go checks."
  },
  {
    "id": "queue-contract",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "fa0a8bd32c5f2e78d4b4dc46b7eca53f84b0710733d1395b24e87ea0f5b4b9d8",
    "observed": "Race-enabled queue checks pass, including a late first line break and the dropped-byte report.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-packages.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-packages.log": "3aef99a481c5718c8f0c9ad9e401449dde8442ec440497840ba06429991f3d2e"
    },
    "verdict": "pass",
    "resolution": "Quality review fixed the faults it found and repeated the affected checks."
  },
  {
    "id": "slow-viewers",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "fa0a8bd32c5f2e78d4b4dc46b7eca53f84b0710733d1395b24e87ea0f5b4b9d8",
    "observed": "Race-enabled producer checks pass, including a replacement process that registers late. The local task-terminal handoff race remains outside this order.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-packages.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-0.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-1.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-2.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-3.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-packages.log": "3aef99a481c5718c8f0c9ad9e401449dde8442ec440497840ba06429991f3d2e",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-0.log": "8007c704ef4df10513f5845b4bee99ce702166927bfe5dc5434cc73188e3adcd",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-1.log": "b03fe5e499de4e9981e5c249373b2790d4fe0cff388000f0dea5d50b8b3276e2",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-2.log": "8685047c92573b4b8d27b6de03d6068524dc4124c59d6877b84efd8a93ab08ea",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-3.log": "5981d8e74f606579511758ccaf105141234971d38607a46b6de1ada4b95496cc"
    },
    "verdict": "pass",
    "resolution": "Quality review fixed the faults it found and repeated the affected checks."
  },
  {
    "id": "queue-contract",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "cf591eca1f12a042bbab134b446cf39858e907ee9038dfc09f954be8e9648beb",
    "observed": "Race-enabled ptyoutput, process, shell, API, and loginpty packages passed, and changed-file Go lint reported zero issues. The broader lifecycle package timed out; its relevant capture-time test passed separately.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-focused-race.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-changed-lint.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/lifecycle-capture-time.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-focused-race.log": "abe23fd57bbdf51ddf86ef08f7e9d9f975831cf3b1517eab2c2084ef406ef75b",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/lifecycle-capture-time.log": "a14adde6d1018549a1024086514cda48f1af98f77c4b62e40b2e7bcefd2e6096",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  },
  {
    "id": "slow-viewers",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "cf591eca1f12a042bbab134b446cf39858e907ee9038dfc09f954be8e9648beb",
    "observed": "Race-enabled queue and stream producer packages passed the bounded slow-viewer checks; changed-file Go lint reported zero issues. The broader lifecycle package timed out, with the relevant capture-time test passing separately.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-focused-race.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-changed-lint.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/lifecycle-capture-time.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-focused-race.log": "abe23fd57bbdf51ddf86ef08f7e9d9f975831cf3b1517eab2c2084ef406ef75b",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/lifecycle-capture-time.log": "a14adde6d1018549a1024086514cda48f1af98f77c4b62e40b2e7bcefd2e6096",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  }
]
```
