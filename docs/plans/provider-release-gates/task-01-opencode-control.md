---
id: "01-opencode-control"
specification_version: 1
title: "Negotiate OpenCode wakeup control from capabilities"
status: done
wave: 1
depends_on:
  - ../managed-runtime-pin-qualification/task-01-codex-evidence-gate.md
  - ../managed-runtime-pin-qualification/task-02-claude-pin-tests.md
  - ../managed-runtime-pin-qualification/task-03-windows-tests.md
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-008
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-008.6
  - AC-AGENTS-BACKGROUND-WORK-008.7
  - AC-AGENTS-BACKGROUND-WORK-008.8
system_design:
  - ../../specs/agents/system-design/background-work-opencode.md
---

# Task 01: Negotiate OpenCode wakeup control from capabilities

## Summary

The plugin and agentctl both list 2.4.2, 2.5.1 and 2.6.3, so pinned 2.6.7 has no pause or confirmed interruption. The plugin also offers control before it registers its hooks and hides a failed registration.

## In scope

- Plugin: register the three hooks and check storage and interrupt before the handshake. Offer control only if all succeed. After a partial failure, dispose of registered hooks and omit control.
- Remove the release list from `registry.ts` and from `expectsAutomaticControl`.
- agentctl: follow the handshake table in the system design. A completed handshake without control uses ordinary cancel. A missing or incomplete handshake on an eligible runtime reports an unconfirmed interruption.
- Conformance: read the managed version from the pin catalogue and name that case `packaged managed OpenCode`. Replace the 2.4.2 and 2.6.3 cases with it and keep the 2.5.1 incident case.
- Rebuild the embedded plugin asset.

## Out of scope

- The 2.2.0 and 2.5.1 minimum versions for event types.

## Acceptance

- An unlisted release gets control only after every hook is registered.
- A partial or failed registration is never offered as control.
- The packaged managed case passes and is not skipped.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
  "apps/packages/opencode-plugin/src/behaviors/registry.ts",
  "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
  "apps/packages/opencode-plugin/src/core/core.ts",
  "apps/packages/opencode-plugin/test/registry.test.mjs",
  "apps/packages/opencode-plugin/test/automatic-control.test.mjs",
  "apps/packages/opencode-plugin/test/core.test.mjs",
  "apps/packages/opencode-plugin/test/conformance.test.mjs",
  "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
  "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
  "apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go",
  "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
  "apps/backend/internal/agentctl/server/process/opencode_plugin_launch_test.go",
  "apps/packages/opencode-plugin/src/behaviors/types.ts",
  "apps/backend/internal/agentctl/server/process/opencode_plugin_control_test.go"
 ],
 "scenarios": [
  {
   "id": "opencode-control-negotiation",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-008.6",
    "AC-AGENTS-BACKGROUND-WORK-008.7",
    "AC-AGENTS-BACKGROUND-WORK-008.8"
   ],
   "setup": "Runtimes with all, some, failing and no primitives",
   "action": "Start the plugin and complete the handshake",
   "expected": "Control is offered only after full registration, and no hook remains after a failure",
   "check": "Plugin unit tests",
   "owner": "01-opencode-control",
   "surfaces": []
  },
  {
   "id": "opencode-handshake-outcomes",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-008.6",
    "AC-AGENTS-BACKGROUND-WORK-008.7",
    "AC-AGENTS-BACKGROUND-WORK-008.8"
   ],
   "setup": "Host with control, without control and with no handshake",
   "action": "Interrupt an automatic response",
   "expected": "Native result, ordinary cancel, and unconfirmed error respectively",
   "check": "Go tests in server/process",
   "owner": "01-opencode-control",
   "surfaces": []
  },
  {
   "id": "opencode-managed-conformance",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-008.6",
    "AC-AGENTS-BACKGROUND-WORK-008.7",
    "AC-AGENTS-BACKGROUND-WORK-008.8"
   ],
   "setup": "Packaged CLI at the managed pin, isolated home and local model stub",
   "action": "Interrupt, pause, block wakes, restart and resume",
   "expected": "Every boundary holds on the managed version",
   "check": "Named conformance case passes and is not skipped",
   "risk": "high",
   "cadence": "early",
   "owner": "01-opencode-control",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
set -euo pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/packages/opencode-plugin && pnpm typecheck && pnpm test && pnpm build && pnpm check:artifact)
log=$(mktemp)
(cd apps/packages/opencode-plugin && KANDEV_OPENCODE_CONFORMANCE=1 node --test --test-force-exit --test-reporter=tap test/conformance.test.mjs) | tee "$log"
grep -E '^ok [0-9]+ - packaged managed OpenCode' "$log" | grep -vq '# SKIP'
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/process ./internal/agentctl/server/opencodeplugin)
```

## Files likely touched

- `apps/backend/internal/agent/agents/managed_npm_runtime_versions.json`
- `apps/packages/opencode-plugin/src/behaviors/registry.ts`
- `apps/packages/opencode-plugin/src/behaviors/automatic-control.ts`
- `apps/packages/opencode-plugin/src/core/core.ts`
- `apps/packages/opencode-plugin/test/registry.test.mjs`
- `apps/packages/opencode-plugin/test/automatic-control.test.mjs`
- `apps/packages/opencode-plugin/test/core.test.mjs`
- `apps/packages/opencode-plugin/test/conformance.test.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch_test.go`

## Dependencies

All work orders in the [first package](../managed-runtime-pin-qualification/plan.md), so this work starts from a repaired main.

## Risks

- Hooks can register but behave differently in a new release. If the managed conformance case fails, stop and report.
- Conformance installs the CLI from npm, so it needs network access.

## Parallelism

`sequential`

## Results

```json
[
 {
  "id": "opencode-control-negotiation",
  "attempt": 1,
  "revision": "a0c6f95d78",
  "digest": "8944f200f7f4e25ed27b88d4089620f929cd6f691b263b2deb669782c6dd16b8",
  "observed": "Plugin typecheck, unit tests and artifact check pass; partial or missing primitives leave no hook and offer no control",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/plugin.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/plugin.log": "2d3342c89f67c34cbc153fa7066c0e3325e363fbd6ceab9fc4a0eac83929f40e"
  },
  "verdict": "pass"
 },
 {
  "id": "opencode-handshake-outcomes",
  "attempt": 1,
  "revision": "a0c6f95d78",
  "digest": "8944f200f7f4e25ed27b88d4089620f929cd6f691b263b2deb669782c6dd16b8",
  "observed": "OpenCode tests in server/process and server/opencodeplugin pass; an unlisted release is unconfirmed until activation and uses ordinary cancel without control",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/handshake.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/handshake.log": "b918b2a0c4e779bcb373e9d4cbc5061a334ab8fa888b5fd4d40c688c13119ff8"
  },
  "verdict": "pass"
 },
 {
  "id": "opencode-managed-conformance",
  "attempt": 1,
  "revision": "a0c6f95d78",
  "digest": "8944f200f7f4e25ed27b88d4089620f929cd6f691b263b2deb669782c6dd16b8",
  "observed": "All three packaged cases passed, including managed OpenCode 2.6.7, none skipped",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/conformance.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/conformance.log": "4bf62aff9bf0e47f4d78d77ac2fff4dbf488c7bc530b206abb1980ed449a2670"
  },
  "verdict": "pass"
 }
]
```

This host limits inotify instances, so the packaged CLI hung on its file watcher, also on a clean main checkout. The conformance run set `OPENCODE_DISABLE_FILEWATCHER=1` and `OPENCODE_DISABLE_MODELS_FETCH=1` in the harness; that edit was not kept.

The full `server/process` package has a failure that reproduces on main (`TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses`) and one load-dependent failure that passed 20 of 20 runs alone (`TestProcessRunnerFastExitKeepsOutputWithTerminalStatus`).
