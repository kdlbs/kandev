---
id: "01-replace-instance"
specification_version: 1
title: "Let the host replace a plugin instance"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-007
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-007.1
  - AC-AGENTS-OPENCODE-PLUGIN-007.2
  - AC-AGENTS-OPENCODE-PLUGIN-007.3
  - AC-AGENTS-OPENCODE-PLUGIN-007.4
system_design:
  - ../../specs/agents/system-design/opencode-plugin-reload.md
---

# Task 01: Let the host replace a plugin instance

## Summary

The host rejects every `hello` after the first activation. Add instance identity, release and stale detection, so that a reloaded plugin in the same process and workspace can continue.

## In scope

- Add the `hello` fields, `lastSequence` and `/v1/release`.
- Add the state table and the actions on leaving the active state.
- Add the loss, release and replacement log entries.

## Out of scope

- Plugin code, and process restart inside one launch.

## Acceptance

- A matching instance is accepted after release, or 10 seconds after the last poll.
- Another process or workspace is always rejected.
- Claims and receipts survive, and scheduled observations continue in sequence.
- A handshake that never activates does not block a later matching instance.
- A replacement never receives an interrupt or inspect request from before it connected.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_instance.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_instance_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_control_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_context_binding_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_host_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "reload-accepted",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Activate an instance, set a shell claim, then release it. Repeat without release and with a fake clock.",
      "action": "Send hello and activate from a new instance with the same process and directory, poll from revision zero and report the shell outcome.",
      "expected": "The instance becomes active, receives the claim and its outcome is committed once.",
      "check": "TestHostAcceptsReloadedInstance fails before the change with already_active.",
      "owner": "01-replace-instance",
      "surfaces": []
    },
    {
      "id": "foreign-instance-rejected",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.2"
      ],
      "setup": "Use active, released and stale hosts.",
      "action": "Send hello from another process ID and from another directory, and send events from a replaced instance.",
      "expected": "All are rejected and the active instance keeps working.",
      "check": "TestHostRejectsForeignInstance.",
      "owner": "01-replace-instance",
      "surfaces": []
    },
    {
      "id": "release-keeps-session-usable",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.3"
      ],
      "setup": "Activate an instance with a live command wait and an accepted scheduled sequence, then release it.",
      "action": "Send Stop and a prompt during the gap, then activate a replacement and send a scheduled observation.",
      "expected": "Stop uses ordinary cancel, the prompt does not wait, the live wait is lost once, and the observation is accepted.",
      "check": "TestHostReleaseKeepsSessionUsable and TestAutomaticControlDuringPluginReload.",
      "owner": "01-replace-instance",
      "surfaces": []
    },
    {
      "id": "abandoned-handshake",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.1",
        "AC-AGENTS-OPENCODE-PLUGIN-007.2"
      ],
      "setup": "Send hello without activate, on a new host and on a released host.",
      "action": "Send hello from a second matching instance, and on the released host also from another process.",
      "expected": "The matching instance activates, the first one is superseded, and the other process gets instance_mismatch.",
      "check": "TestHostReplacesAbandonedHandshake fails before the change with already_active.",
      "owner": "01-replace-instance",
      "surfaces": []
    },
    {
      "id": "old-control-not-replayed",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.3"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Send an interrupt control request to an active instance, leave it unanswered, then release the instance.",
      "action": "Connect a replacement and read its first configuration. Repeat with a completed interrupt, an inspect request and a wakeup pause.",
      "expected": "The pending request fails without its six-second timeout. The replacement receives no interrupt or inspect request, and still receives the pause.",
      "check": "TestHostDoesNotReplayControlRequest.",
      "owner": "01-replace-instance",
      "surfaces": []
    },
    {
      "id": "loss-logged-once",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.4"
      ],
      "setup": "Activate an instance and stop its polls with a fake clock.",
      "action": "Advance past the stale limit twice, then reconnect.",
      "expected": "One warning and one recovery entry exist, without private values.",
      "check": "TestHostLogsInstanceLossOnce.",
      "owner": "01-replace-instance",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/opencodeplugin -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'OpenCodePlugin|AutomaticControl' -count=1)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

None.

## Risks

- The active state must not change during a commit. Use the admission fence.
- `readyCh` closes only once. Startup readiness must still mean the first activation.

## Parallelism

`sequential`

## Inputs

- [Instance identity](../../specs/agents/system-design/opencode-plugin-reload.md#instance-identity) and [Replacement](../../specs/agents/system-design/opencode-plugin-reload.md#replacement)
- `apps/backend/internal/agentctl/server/opencodeplugin/host.go`: `handleHello`, `handleActivate`, `handleConfig`, `WaitConfigApplied`.
- `apps/backend/internal/agentctl/server/opencodeplugin/command_wait.go`: `expireCommandLease`.
- `apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns.go`: `validateObservationEnvelope`.
- `apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go`: `sendAutomaticControl`.

## Results

```json
[
  {
    "id": "reload-accepted",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostAcceptsReloadedInstance passed for both release and stale-timeout reloads: the matching replacement activated, received the surviving shell claim from a revision-zero poll, and committed its shell outcome once.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/reload-accepted.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/reload-accepted.log": "72b69e4da7750ffdc2411b5571dc38a6e96a17e269444371a589586466580071"
    },
    "verdict": "pass"
  },
  {
    "id": "foreign-instance-rejected",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostRejectsForeignInstance passed for active, released, and stale hosts: another process or directory was rejected, replaced-instance activate/config/events were rejected with instance_superseded, and the current instance kept working.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/foreign-instance-rejected.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/foreign-instance-rejected.log": "12528a07bbce5e494d31bd47f710502ff4852ae0d6397333e07a91bb4c1f241a"
    },
    "verdict": "pass"
  },
  {
    "id": "release-keeps-session-usable",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostReleaseKeepsSessionUsable and TestAutomaticControlDuringPluginReload passed: release failed the configuration waiter promptly, lost the live command wait once, kept claims/scheduled state/a wakeup pause for the replacement, accepted its scheduled observation, and Stop used ordinary cancel during the gap.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/release-keeps-session-usable.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/release-keeps-session-usable.log": "df94cebf1ba62c159eb89fe172efd862af8e2d103b1171d52411ca82215a2637"
    },
    "verdict": "pass"
  },
  {
    "id": "abandoned-handshake",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostReplacesAbandonedHandshake failed before the fix: on a new host the second hello returned 409 already_active, and after release a foreign hello returned already_active instead of instance_mismatch.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/abandoned-handshake-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/abandoned-handshake-red.log": "699cbef3601090600ab3b9474572285425f60e51834c78d553e08bde5d2b6815"
    },
    "verdict": "fail"
  },
  {
    "id": "abandoned-handshake",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "resolution": "Pending handshakes remain replaceable until activation, bound process/directory matching applies to pending replacements, superseded instances are rejected, and the replacement log is written once when the replacement activates.",
    "observed": "TestHostReplacesAbandonedHandshake passed: a matching second hello replaced the unfinished handshake, the first instance was superseded, foreign process/directory hellos got instance_mismatch, and one replacement entry appeared only at activation.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/abandoned-handshake.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/abandoned-handshake.log": "8651ac064b24f9a60f367491b3a29aec774232e957a56a3f19881f17d9385e76"
    },
    "verdict": "pass"
  },
  {
    "id": "old-control-not-replayed",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostDoesNotReplayControlRequest failed before the fix: the pending interrupt waited for its own timeout, and replacements received stale interrupt and inspect bindings in their first configuration.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/old-control-not-replayed-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/old-control-not-replayed-red.log": "b246144f83e27d1e7bd9c50c302dafe783e743ede95e7a86358c95634fd6e52c"
    },
    "verdict": "fail"
  },
  {
    "id": "old-control-not-replayed",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "resolution": "Leaving the active state fails a pending control waiter immediately and drops stored interrupt/inspect bindings, replacement handshakes drop late stored requests, and paused wakeups are preserved.",
    "observed": "TestHostDoesNotReplayControlRequest passed: the pending interrupt failed promptly, replacement configurations omitted interrupt and inspect requests, and the wakeup pause remained available.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/old-control-not-replayed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/old-control-not-replayed.log": "89e176b9ab78c6ce156e8f4ed036f56252ab721ee5361aecac795d1a7a12bab1"
    },
    "verdict": "pass"
  },
  {
    "id": "loss-logged-once",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "39b0bb59770642777511f0958a55e013fd4b6372c9c983a8570b26f46bc466f9",
    "observed": "TestHostLogsInstanceLossOnce passed: advancing past the stale limit twice then reconnecting produced one stale warning and one replacement entry at activation, each with lease id, reason, and time without contact, and no directory, credential, or command.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/loss-logged-once.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task01/loss-logged-once.log": "679db130036ac8e27d934fd6d4e79000f2a2bc89e28f0e9cd79c150b19f18b90"
    },
    "verdict": "pass"
  },
  {
    "id": "reload-accepted",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "foreign-instance-rejected",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "release-keeps-session-usable",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "abandoned-handshake",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "old-control-not-replayed",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "loss-logged-once",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "498c065f2d7dcea0a2421b71654b62efce2c5c31849c8851dedfbdd753872183",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 62 host tests passed with the race detector, and 29 process tests passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/process.log": "05b672a7fdd55166f8743d6cc92f7fbec32b9bda157f8343fb5264c33b095182"
    },
    "verdict": "pass"
  },
  {
    "id": "reload-accepted",
    "attempt": 3,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "foreign-instance-rejected",
    "attempt": 3,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "release-keeps-session-usable",
    "attempt": 3,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "abandoned-handshake",
    "attempt": 4,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "old-control-not-replayed",
    "attempt": 4,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "loss-logged-once",
    "attempt": 3,
    "revision": "b4cc3b5946+dirty",
    "digest": "fa2af4522ca3737d1f62bfb88420af7a8bf67f677adf8d8ad57cda6221d60128",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Plugin host tests passed after the review fixes. Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "reload-accepted",
    "attempt": 4,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  },
  {
    "id": "foreign-instance-rejected",
    "attempt": 4,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  },
  {
    "id": "release-keeps-session-usable",
    "attempt": 4,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  },
  {
    "id": "abandoned-handshake",
    "attempt": 5,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  },
  {
    "id": "old-control-not-replayed",
    "attempt": 5,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  },
  {
    "id": "loss-logged-once",
    "attempt": 4,
    "revision": "36cfc4c765+dirty",
    "digest": "8725999f9a64062a419a999ca19586f4dd5eb4f3c9c1f1050db2a495681044c6",
    "resolution": "Repeated after startup gained lost activation reply recovery.",
    "observed": "110 plugin tests, type check, artifact check, plugin host tests and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "87988c97c7f453f9ec96a8e339328b9a97d214f518a7ac715eb4ad74db00d6c2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "b435d54a0434f3a186f57c523717b7687828cf1187f4110302f11711b525e495",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "ead433db648a6a2c72bd34479259277b0e26d7f72cf3f2f575e6e538e2e8094f"
    },
    "verdict": "pass"
  }
]
```
