---
id: "02-plugin-reconnect"
specification_version: 1
title: "Release and reconnect the plugin"
status: done
wave: 2
depends_on: ["01-replace-instance"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-007
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-007.1
  - AC-AGENTS-OPENCODE-PLUGIN-007.2
  - AC-AGENTS-OPENCODE-PLUGIN-007.3
system_design:
  - ../../specs/agents/system-design/opencode-plugin-reload.md
---

# Task 02: Release and reconnect the plugin

## Summary

The plugin stops after one rejected `hello` and never tells the host that it was unloaded. Add release and a bounded background retry, then prove a reload with the packaged OpenCode runtime.

## In scope

- Send instance identity and continue the host sequence.
- Send release from cleanup and retry `already_active`.
- Reconnect once after `instance_superseded`.
- Make control acknowledgement IDs unique to an instance.
- Rebuild the embedded artifact.
- Add a packaged reload test for the minimum and default OpenCode versions.

## Out of scope

- Recovery of shells that started before the reload, and OpenCode changes.

## Acceptance

- A job started after a real plugin reload shows as running and then settles.
- Plugin setup returns while a retry is pending.
- Cleanup stops the retry and sends release only from an active instance.
- A Stop after a reload is acknowledged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/core/client.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/test/automatic-control.test.mjs",
    "apps/packages/opencode-plugin/test/core.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/bridge.mjs",
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_reload_test.go",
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
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_host_recovery_test.go",
    "apps/packages/opencode-plugin/src/core/outbox.ts"
  ],
  "scenarios": [
    {
      "id": "plugin-retries",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.3"
      ],
      "setup": "Use a fake bridge that returns already_active, then accepts.",
      "action": "Run setup, create and end a claimed shell during the retry, and run cleanup in other cases before and after activation.",
      "expected": "Setup returns before the retry ends, the shell outcome is delivered once, retries stop after 60 seconds or cleanup, and only an active instance sends release.",
      "check": "core.test.mjs reload cases fail before the change because one hello is sent.",
      "owner": "02-plugin-reconnect",
      "surfaces": []
    },
    {
      "id": "superseded-stops",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.2"
      ],
      "setup": "Activate against the fake bridge.",
      "action": "Return instance_superseded from config. Accept the next hello in one case and reject it in another. Also reject a first hello with other codes.",
      "expected": "The accepted instance activates and polls from revision zero without restarting behaviors. A rejected one stops without retry or later events.",
      "check": "core.test.mjs superseded case.",
      "owner": "02-plugin-reconnect",
      "surfaces": []
    },
    {
      "id": "control-after-reload",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.3"
      ],
      "setup": "Create two control behavior instances for the same session and generation.",
      "action": "Acknowledge one request from each.",
      "expected": "The observation keys differ between instances and stay the same when one observation is sent again.",
      "check": "automatic-control.test.mjs instance identity case fails before the change with equal keys.",
      "owner": "02-plugin-reconnect",
      "surfaces": []
    },
    {
      "id": "packaged-reload",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-007.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Start the packaged runtime with a private copy of the artifact and finish one prompt.",
      "action": "Update the modification time of the plugin file to reload it, wait for the second activation, then start a background shell that ends with exit code 3.",
      "expected": "The server process ID is unchanged, and the journal has one failed outcome with exit code 3.",
      "check": "TestOpenCodePluginPackagedReload fails before the change because no outcome arrives.",
      "owner": "02-plugin-reconnect",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/opencode-plugin run typecheck)
(cd apps && pnpm --filter @kandev/opencode-plugin test)
(cd apps && pnpm --filter @kandev/opencode-plugin run build)
(cd apps && pnpm --filter @kandev/opencode-plugin run check:artifact)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/opencodeplugin -count=1)
(cd apps/backend && KANDEV_OPENCODE_REAL_E2E=1 go test -trimpath -tags=e2e ./internal/agentctl/server/adapter/e2e -run '^TestOpenCodePluginPackaged(ShellOutcome|Reload)$' -count=1 -v)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

01-replace-instance

## Risks

- The packaged test uses a file change to force a reload, because OpenCode unloads an idle workspace only after about an hour. If a file change does not reload the plugin, find another supported trigger before continuing.
- Packaged OpenCode tests can hang on this host when inotify limits are reached. Stop orphan processes that the test started.

## Parallelism

`sequential`

## Inputs

- [Plugin retry](../../specs/agents/system-design/opencode-plugin-reload.md#plugin-retry)
- `apps/packages/opencode-plugin/src/core/core.ts`: `startCore`.
- `apps/packages/opencode-plugin/src/core/client.ts`: `hello`, `request`; the error code in the response body is discarded.
- `apps/packages/opencode-plugin/src/index.ts`: `setup`.
- `apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go`: `runOpenCodePluginPackagedShellOutcome`.

## Results

```json
[
  {
    "id": "plugin-retries",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "observed": "Before the change the reload tests failed: the first hello returned 409 with code request_rejected, so setup did not retry, sequencing did not start from lastSequence, and cleanup did not send release.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log": "fcd5a4f1c8e421a77856bb0fefc34ad792bf787d6b1e26bf573379d5082d7f52"
    },
    "verdict": "fail"
  },
  {
    "id": "plugin-retries",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "resolution": "The plugin retries only already_active with 250ms exponential backoff capped at 5s and a 60s budget, keeps the event subscription open while pending, returns cleanup immediately, disposes prepared behaviors without release when stopped before activation, sends release only after activation and outbox/config shutdown, starts sequence from lastSequence, and carries instance identity on every request.",
    "observed": "The plugin tests passed: setup returned while retry was pending, shell facts created during the retry were delivered once after activation, the 60-second injected-clock budget stopped retries, cleanup during retry stopped with no release, cleanup after activation sent one release despite an error, and hello/activate/config/events/release carried the instance identity while sequence started at lastSequence+1.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log": "133e7ef42eb6e82c955813ca58b9e43b55236d73bc634a5ffe0ea769fc371405"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-stops",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "observed": "Before the change the superseded-config reconnect tests timed out without a new hello, the rejected reconnect did not stop, and outbox instance_superseded rejections were reported as gaps instead of retried.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log": "fcd5a4f1c8e421a77856bb0fefc34ad792bf787d6b1e26bf573379d5082d7f52"
    },
    "verdict": "fail"
  },
  {
    "id": "superseded-stops",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "resolution": "client.request now preserves the JSON error code, config instance_superseded reconnects once with the same instanceId through hello and activate without calling behavior.start again or losing sequence progress, a rejected reconnect stops without retry or later events, and outbox retries instance_superseded rejections through its existing backoff.",
    "observed": "The plugin tests passed: the config instance_superseded case re-helloed with the same instanceId, activated, polled revision zero again, kept start count at one, and emitted the next sequence from the higher lastSequence; rejected reconnects stopped with the subscription aborted and no release; per-event instance_superseded outbox rejections retried through backoff without a delivery gap.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log": "133e7ef42eb6e82c955813ca58b9e43b55236d73bc634a5ffe0ea769fc371405"
    },
    "verdict": "pass"
  },
  {
    "id": "control-after-reload",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "observed": "Before the change two control behavior instances produced equal observation keys 'root:1:1' for the same session, generation, and ordinal.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-red.log": "fcd5a4f1c8e421a77856bb0fefc34ad792bf787d6b1e26bf573379d5082d7f52"
    },
    "verdict": "fail"
  },
  {
    "id": "control-after-reload",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "resolution": "Each AutomaticControl behavior instance now includes a random per-instance identity in its observation key, so acknowledgements from different instances have distinct event IDs while a repeated observation from the same instance keeps its key.",
    "observed": "The automatic-control test passed: two control behavior instances for the same session and generation produced different observation keys, and repeating the observation key on one instance stayed identical.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit.log": "133e7ef42eb6e82c955813ca58b9e43b55236d73bc634a5ffe0ea769fc371405"
    },
    "verdict": "pass"
  },
  {
    "id": "packaged-reload",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "observed": "Before retry/release handling, TestOpenCodePluginPackagedReload timed out waiting for the second activation: the manager log showed one unchanged OpenCode process (pid 3991826) receiving a second hello after the file mtime change, rejected with already_active, proving the reload trigger but leaving no outcome.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload-red.log": "928c1cbbd1615c24736d6699f91cb0c9c84211bf96c44b0875a44df45b7ab1b2"
    },
    "verdict": "fail"
  },
  {
    "id": "packaged-reload",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fffd6fab0d30ef87b7ebe5dd8a67890610b9a8301437f27f0fe3c047afa136af",
    "resolution": "The plugin now sends release on cleanup, retries already_active in the background while keeping setup non-blocking, and reconnects after instance_superseded; the packaged test passes on both minimum and managed-default OpenCode versions with one server PID before and after reload and one failed workload exit 3 in the journal.",
    "observed": "TestOpenCodePluginPackagedReload passed for OpenCode 2.2.0 (server pid 27528, 2 activations, work sh_2c910101b001HctbVOOnUkO4jF failed exit 3) and 2.6.7 (server pid 31854, 2 activations, work sh_2c9103ecb001UGu57NrnQ405Ms failed exit 3); TestOpenCodePluginPackagedShellOutcome also passed for both versions.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload.log": "5af710699fe3d3f8d81199d3ad3fce09334bb96318c3d6bd7116d3e24b5e9d0e"
    },
    "verdict": "pass"
  },
  {
    "id": "plugin-retries",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "e7623e35ea6a8a81281d7c715d6a9b8272dc5d4e9d87dadfaa3c44de19c90653",
    "resolution": "Re-ran the full plugin suite after the reconnect retry and negotiated-behavior corrections and the artifact rebuild.",
    "observed": "All 107 plugin tests passed, including the earlier reload, release, sequence, identity, outbox and control cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log": "1e8cd48e54307861297e588d4cef574399ac5c8d413e912445ea21e43619e382"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-stops",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "e7623e35ea6a8a81281d7c715d6a9b8272dc5d4e9d87dadfaa3c44de19c90653",
    "resolution": "A reconnect now retries dropped hello and activate requests with the normal 250ms-to-5s backoff and does not poll configuration until activate succeeds, stopping only on host rejection; the config loop and reconnect hello now use only negotiated behaviors.",
    "observed": "The new tests passed: one dropped reconnect hello and one dropped activate each retried after 250ms with no config poll before activation, and a behavior the host did not offer was disposed but never configured or included in the reconnect hello.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log": "1e8cd48e54307861297e588d4cef574399ac5c8d413e912445ea21e43619e382"
    },
    "verdict": "pass"
  },
  {
    "id": "control-after-reload",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "e7623e35ea6a8a81281d7c715d6a9b8272dc5d4e9d87dadfaa3c44de19c90653",
    "resolution": "Re-ran the automatic-control instance identity test after the plugin corrections and artifact rebuild.",
    "observed": "The automatic-control instance identity case passed with distinct keys between instances and stable keys on repeat.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/js-unit-corrected.log": "1e8cd48e54307861297e588d4cef574399ac5c8d413e912445ea21e43619e382"
    },
    "verdict": "pass"
  },
  {
    "id": "packaged-reload",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "e7623e35ea6a8a81281d7c715d6a9b8272dc5d4e9d87dadfaa3c44de19c90653",
    "resolution": "Rebuilt the embedded artifact with the build script after the reconnect/negotiation corrections and reran the packaged reload and shell-outcome tests on both supported versions; the conformance suite also passed all 5 tests.",
    "observed": "TestOpenCodePluginPackagedReload passed for OpenCode 2.2.0 (server pid 187363, 2 activations, work sh_2c916ca54001YAu5Dyw3d16ZxX failed exit 3) and 2.6.7 (server pid 191864, 2 activations, work sh_2c9170471001JU7eIY7FC41S6W failed exit 3); TestOpenCodePluginPackagedShellOutcome also passed for both versions.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload-corrected.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task02/packaged-reload-corrected.log": "50323738b0cf51c9ec5c13ebbcfb10d73ec4cf9007b20ec9a28cf7d1e0a84c5e"
    },
    "verdict": "pass"
  },
  {
    "id": "plugin-retries",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "ac63eed520312170d8a77b705294585c86b12b546a800cd43aab7280e91c7a93",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log": "9e0eeedbd26bda714febd19e91cc8e985be1e53795e05452e40872292b78c554"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-stops",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "ac63eed520312170d8a77b705294585c86b12b546a800cd43aab7280e91c7a93",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log": "9e0eeedbd26bda714febd19e91cc8e985be1e53795e05452e40872292b78c554"
    },
    "verdict": "pass"
  },
  {
    "id": "control-after-reload",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "ac63eed520312170d8a77b705294585c86b12b546a800cd43aab7280e91c7a93",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/js.log": "9e0eeedbd26bda714febd19e91cc8e985be1e53795e05452e40872292b78c554"
    },
    "verdict": "pass"
  },
  {
    "id": "packaged-reload",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "ac63eed520312170d8a77b705294585c86b12b546a800cd43aab7280e91c7a93",
    "resolution": "Repeated on the final inputs after the closing pass declared more contributor files.",
    "observed": "The packaged reload and shell outcome tests passed on OpenCode 2.2.0 and 2.6.7.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/packaged.log": "e9a72c79a794cf0228951df02af5cc8844bb78ec963c718355e1a9168feec282",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/host-race.log": "254b1b1bc7c0c168f42bbfe79497df4c6699402e3fcbd4e544e83f7ed15f11b0"
    },
    "verdict": "pass"
  },
  {
    "id": "plugin-retries",
    "attempt": 5,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "fdefbd614461592528c95c19414e1a4150637871cef6d2a9c96750902302a954",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log": "cb1d88a372b09b68cac5a5faf68570ac041bd00e7a20d80d7f63d36be8332410"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-stops",
    "attempt": 5,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "fdefbd614461592528c95c19414e1a4150637871cef6d2a9c96750902302a954",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log": "cb1d88a372b09b68cac5a5faf68570ac041bd00e7a20d80d7f63d36be8332410"
    },
    "verdict": "pass"
  },
  {
    "id": "control-after-reload",
    "attempt": 5,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "fdefbd614461592528c95c19414e1a4150637871cef6d2a9c96750902302a954",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "All 107 plugin tests, the type check and the embedded artifact check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/js.log": "cb1d88a372b09b68cac5a5faf68570ac041bd00e7a20d80d7f63d36be8332410"
    },
    "verdict": "pass"
  },
  {
    "id": "packaged-reload",
    "attempt": 5,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "fdefbd614461592528c95c19414e1a4150637871cef6d2a9c96750902302a954",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "The packaged reload and shell outcome tests passed on real OpenCode with the rebuilt artifact.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/packaged.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/packaged.log": "d96304923c7ccaf9a8db67afdd03ee4c55e088c357b6a3719468e8b53f3fb745"
    },
    "verdict": "pass"
  },
  {
    "id": "plugin-retries",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "165798249d7f8a595ecb75dfaf65e786cef2cdc73f2c8da1d9393650d8713be8",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "108 plugin tests, type check, artifact check and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded-stops",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "165798249d7f8a595ecb75dfaf65e786cef2cdc73f2c8da1d9393650d8713be8",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "108 plugin tests, type check, artifact check and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600"
    },
    "verdict": "pass"
  },
  {
    "id": "control-after-reload",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "165798249d7f8a595ecb75dfaf65e786cef2cdc73f2c8da1d9393650d8713be8",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "108 plugin tests, type check, artifact check and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600"
    },
    "verdict": "pass"
  },
  {
    "id": "packaged-reload",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "165798249d7f8a595ecb75dfaf65e786cef2cdc73f2c8da1d9393650d8713be8",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "108 plugin tests, type check, artifact check and the packaged reload on real OpenCode passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/js.log": "c2b6d09d1f9ffe34a21fcbdf91f0ceb0ad607e9ca37b73feeb717e09b17960e9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/packaged.log": "0523c902399aa1eb914d98464dd6b063d1da9d7bffde4d333c21e80e5e139463",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/host.log": "bd6a6db41a6253cfcdac6a725fdb49ae763cf43089dbc9ecbca89a27dbe56600"
    },
    "verdict": "pass"
  },
  {
    "id": "plugin-retries",
    "attempt": 7,
    "revision": "36cfc4c765+dirty",
    "digest": "691edc4e5398bdb571e38619483425c5affb07311209e2c50ee010a01627d685",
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
    "id": "superseded-stops",
    "attempt": 7,
    "revision": "36cfc4c765+dirty",
    "digest": "691edc4e5398bdb571e38619483425c5affb07311209e2c50ee010a01627d685",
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
    "id": "control-after-reload",
    "attempt": 7,
    "revision": "36cfc4c765+dirty",
    "digest": "691edc4e5398bdb571e38619483425c5affb07311209e2c50ee010a01627d685",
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
    "id": "packaged-reload",
    "attempt": 7,
    "revision": "36cfc4c765+dirty",
    "digest": "691edc4e5398bdb571e38619483425c5affb07311209e2c50ee010a01627d685",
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
