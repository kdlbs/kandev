---
id: "02-protocol-and-option-replay"
specification_version: 1
title: Offer v2 on prepared workspaces and replay on/off selects
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ACP-V2-001
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
acceptance_criteria:
  - AC-AGENTS-ACP-V2-001.2
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
---

# Offer v2 on prepared workspaces and replay on/off selects

## Summary

An agent started on a workspace that was prepared first always uses ACP v1,
because preparation stores a negative preference. The v1 session then advertises
`on`/`off` selects and rejects inherited `true`/`false`, which fails a reset.

## In scope

Remove the `StartAgent` condition from `canLaunchACPV2`. Keep every other check.

In `session_model_options.go`, add one helper that maps `true` to `on` and `false`
to `off` for a unique select whose choices are exactly `on` and `off`. Use it in
`startupOptionValue`, after the Codex speed rule, and in
`restoreRuntimeConfigOptionValue`.

## Out of scope

Continuing a reset past a rejected option, rewriting stored values, versioned
launch settings (#6180), the ACP validator, and repair of failed sessions.

## Acceptance

1. A prepared local execution that starts its agent later sends the v2 preference. The v1 fallback is unchanged.
2. Startup, resume, reset and restart request `on` or `off` for a saved boolean on an exact on/off select.
3. A startup match against verified state sends no write; reset always writes.
4. Codex speed, other selects, duplicates and missing evidence keep their values. A real rejection still fails the reset.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview.go",
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_reset_test.go",
    "apps/web/e2e/tests/session/managed-runtime-git-restart-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "prepared-workspace-protocol",
      "ac": [
        "AC-AGENTS-ACP-V2-001.2"
      ],
      "owner": "02-protocol-and-option-replay",
      "setup": "Create a local ACP execution without starting its agent, including the agent command.",
      "action": "Start the agent on that execution.",
      "expected": "The agent configuration sent to agentctl carries the v2 preference. SSH, Docker, passthrough, gateway, auth-policy and non-task MCP cases still do not.",
      "check": "The corrected StartAgent=false assertion in TestLocalACPSelection and a new start-on-prepared-execution test in acp_preview_test.go that inspects the configuration request",
      "surfaces": []
    },
    {
      "id": "startup-select-replay",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13"
      ],
      "owner": "02-protocol-and-option-replay",
      "setup": "Advertise a select with on and off, and saved true or false in the profile and runtime layers.",
      "action": "Start and resume the session.",
      "expected": "Writes contain on or off only when the value differs or is unknown. Runtime overrides win, and a rejection still warns.",
      "check": "New rows in TestInitializeAndPromptWithLayersBooleanReplay and TestOnOffSelectReplay in session_model_options_test.go",
      "surfaces": []
    },
    {
      "id": "reset-select-replay",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13"
      ],
      "owner": "02-protocol-and-option-replay",
      "setup": "Capture a saved boolean and advertise the on/off select in the replacement session. Add controls with a third choice, a literal true choice, a duplicate ID and missing evidence.",
      "action": "Reset the context, then use the restart fallback.",
      "expected": "The replacement receives on or off. Controls receive the captured value. A rejected write fails before readiness and prompting.",
      "check": "TestOnOffSelectReplay covers both conversions, and the existing reset, fallback and FailsClosed tests assert exact requests",
      "surfaces": []
    }
  ]
}
```

## Verification

Observe each regression fail first. The highest risk is changing a valid literal
choice, so assert exact outgoing values.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -run '^(TestLocalACP|TestRetainedACPAdmission|TestStartupOptionValue|TestRestoreRuntimeConfigOptionValue|TestPreparedWorkspace|TestOnOffSelectReplay|TestInitializeAndPromptWithLayersBooleanReplay)')
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/runtime/lifecycle -count=1 -run 'ACPV2|LocalACP|Promot|RuntimeConfig|StartupOption|Boolean|ResetAgentContext|RestartAgentProcess')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/session/managed-runtime-git-restart.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-managed-runtime-git-restart.spec.ts)
gofmt -l apps/backend/internal/agent/runtime/lifecycle
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/acp_preview.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/session_model_options.go`
- `apps/backend/internal/agent/runtime/lifecycle/session_model_options_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_reset_test.go`
- `apps/web/e2e/tests/session/managed-runtime-git-restart-helpers.ts`

## Dependencies

None.

## Risks

The stored preference could outlive a scope change. MCP mode changes across tool
surfaces are already refused, and agentctl checks gateway and auth policy again.

## Parallelism

Independent of the other tasks. Run in order in the shared session.

## Inputs

Use the design sections "Launch admission and negotiation", "On/off select
replay" and "Context reset replay", and `reset-boolean-replay` as precedent.

## Results

```json
[
  {
    "id": "prepared-workspace-protocol",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "The configure request had no v2 preference for an agent started on a prepared workspace.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Removed the StartAgent condition from eligibility.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt": "d7f07b67f7adb5a138e3a4f2e1cbe42c3ef6154fcd2f225fab126da105b7e543"
    }
  },
  {
    "id": "prepared-workspace-protocol",
    "attempt": 2,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "f08a5422d016fb0ba519006163e546498e87eaf8d2f963b6b6f6436142933fbd",
    "observed": "The configure request carried prefer_acp_v2. Every excluded scope stayed excluded.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log": "6f9d29377594b1e8d032cd172805f1e69655bed9bd207bca72b71923f2fc0cbd"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  },
  {
    "id": "startup-select-replay",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "Startup wrote true and false to an on/off select.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Map canonical booleans for an exact on/off select.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt": "d7f07b67f7adb5a138e3a4f2e1cbe42c3ef6154fcd2f225fab126da105b7e543"
    }
  },
  {
    "id": "startup-select-replay",
    "attempt": 2,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "f08a5422d016fb0ba519006163e546498e87eaf8d2f963b6b6f6436142933fbd",
    "observed": "Startup wrote on or off only when needed. Overrides won and rejection still warned.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log": "6f9d29377594b1e8d032cd172805f1e69655bed9bd207bca72b71923f2fc0cbd"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  },
  {
    "id": "reset-select-replay",
    "attempt": 1,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "f08a5422d016fb0ba519006163e546498e87eaf8d2f963b6b6f6436142933fbd",
    "observed": "Reset and the restart fallback sent toggle=on for a saved true. Controls kept their values and rejection tests still failed closed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log": "6f9d29377594b1e8d032cd172805f1e69655bed9bd207bca72b71923f2fc0cbd"
    },
    "verdict": "pass"
  },
  {
    "id": "prepared-workspace-protocol",
    "attempt": 3,
    "revision": "aef2dbd4da before the review fix",
    "digest": "Historical failing run before the review fix, input snapshot unavailable",
    "observed": "CI started three processes in the prepared restart scenario because its mock agent spoke only v1 and fell back.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/ci-restart-red.log"
    ],
    "verdict": "fail",
    "resolution": "Gave the prepared fixture the v2 mock that direct-start fixtures already use.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/ci-restart-red.log": "6507e1dab294d877f4890b0cc7c670211919bef3e2ab72d28af71a985cf103cb"
    }
  },
  {
    "id": "prepared-workspace-protocol",
    "attempt": 4,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "f08a5422d016fb0ba519006163e546498e87eaf8d2f963b6b6f6436142933fbd",
    "observed": "The restart scenario kept two launches on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-restart-desktop.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-restart-mobile.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-restart-desktop.log": "ce386e3a05efe19991e96651ab6aaef9d695bdcdec8a78855499366c8415e92d",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-restart-mobile.log": "200280e7a24817083fbfda53452c2aaf4a8e6be017dac2ec8369a57cfcad3222",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/lifecycle-race.log": "6f9d29377594b1e8d032cd172805f1e69655bed9bd207bca72b71923f2fc0cbd"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  }
]
```
