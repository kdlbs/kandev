---
id: "01-native-control"
specification_version: 1
title: "Prove native control"
status: done
wave: 1
depends_on: []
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

# Prove native control

## Summary

Establish what the packaged provider can enforce before enabling any behavior.
Keep the existing 2.2.0 case and add an isolated 2.5.1 case with a local model
stub, temporary database and tool counters. Check the managed version too
if different. Never attach to the affected session.

## In scope

Extend the conformance harness with a native automatic stop case. Inspect
supported ACP and plugin APIs. Exercise a regular shell wake without automation
attribution and a separate scheduled wake. Prefer proven native ACP. Otherwise
add only a typed, disabled-by-default plugin behavior and host validation under
the current lease. Regenerate embedded assets via the existing build. Reconcile
the declared inputs with the proven path before recording evidence.

For the revised contract, move guard logic from the test helper to the
shipped behavior. Drive it through real host configuration. Preserve the
unguarded baseline. Test refusal before network and tool effects, including
a tool returned by an already outstanding model call. Confirm only positively
attributed rejections are filtered. Inspect subsequent model input for
failed-turn leakage, verify no automatic retries and isolate a sibling.
Exercise the host decoder and lease revision with TestAutomaticControl in
automatic_control_test.go. Add the behavior test to the package test script.

## Out of scope

No production activation, general RPC, database control, process killing or
unverified fallback. If required primitives are absent, record version and
missing behavior and leave this order blocked.

## Acceptance

1. Capture the uninterrupted baseline and prove interruption against the same native owner.
2. Prove opt-in suppression before model transport and tool effects, including recovery and continuation.
3. Reject stale bindings and preserve existing shell and scheduled observation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/automatic-control.mjs",
    "apps/packages/opencode-plugin/README.md",
    "apps/packages/opencode-plugin/scripts/build.mjs",
    "apps/packages/opencode-plugin/package.json",
    "apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts",
    "apps/packages/opencode-plugin/test/scheduled-turns.test.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/test/automatic-control.test.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control_test.go"
  ],
  "scenarios": [
    {
      "id": "provider-stop",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.6"
      ],
      "owner": "01-native-control",
      "setup": "Detached shell returns after prompt ends on 2.5.1",
      "action": "Stop during the next controlled tool loop and repeat",
      "expected": "One matching native interruption, no later tool starts, sibling continues",
      "check": "(cd apps && KANDEV_OPENCODE_CONFORMANCE=1 pnpm --filter @kandev/opencode-plugin test:conformance)",
      "surfaces": []
    },
    {
      "id": "provider-pause",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.7",
        "AC-AGENTS-BACKGROUND-WORK-008.8"
      ],
      "owner": "01-native-control",
      "setup": "Manually stopped root, live shell and a pending schedule. First leave enabled, then opt into the packaged guard.",
      "action": "Prove normal wake, pause, complete shell and fire schedule, race a tool, reconnect and restart, reject stale lease, explicitly resume.",
      "expected": "No guarded model or tool calls, results retained. Only marked native rejections are suppressed. No retry or context pollution. New input works once.",
      "check": "(cd apps && KANDEV_OPENCODE_CONFORMANCE=1 pnpm --filter @kandev/opencode-plugin test:conformance) and (cd apps/backend && go test -trimpath ./internal/agentctl/server/opencodeplugin -run TestAutomaticControl -count=1 -v)",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root after frozen workspace installation in apps. Record selected
cases, initial failure, final results and sanitized evidence per scenario.
A skipped provider check supplies no evidence.

```bash
(cd apps && KANDEV_OPENCODE_CONFORMANCE=1 pnpm --filter @kandev/opencode-plugin test:conformance)
(cd apps && pnpm --filter @kandev/opencode-plugin test && pnpm --filter @kandev/opencode-plugin check:artifact)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/opencodeplugin -run TestAutomaticControl -count=1 -v)
git diff --check
```

## Files likely touched

- `apps/packages/opencode-plugin/test/conformance.test.mjs`
- `apps/packages/opencode-plugin/test/helpers/automatic-control.mjs`
- `apps/packages/opencode-plugin/src/behaviors/registry.ts`
- `apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts`
- `apps/packages/opencode-plugin/src/behaviors/automatic-control.ts`
- `apps/packages/opencode-plugin/src/protocol.ts`
- `apps/backend/internal/agentctl/server/opencodeplugin/protocol.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/registry.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json`

## Dependencies

None. Use an isolated CLI and deterministic model fixture.

## Risks

Post-start notification may follow a tool effect. Assert provider-side counts
and ownership, including a sibling session as a positive control.

## Parallelism

sequential

## Inputs

[Plan and evidence](plan.md), linked requirement 008 and the design section
on user stop during automatic execution.

## Results

The packaged guard passed the 2.4.2, 2.5.1 and 2.6.3 probes, including final wake exhaustion. Native blocked executions can still record internal failures. The plugin filters the tagged failures and preserves tool result pairing.

```json
[
  {
    "id": "provider-stop",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "21f53d104781d7fbac5f8eb3a0fbc20ecd6a53e635ada732fbae7536c1921af8",
    "observed": "Both pinned probes aborted the held request once. Repeat found idle. Sibling and explicit continuation succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-stop-3907ce20af/conformance.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-stop-3907ce20af/conformance.log": "083e69f571b9d6c3e0141627b301b260d9960234c0c4f7852c398beae9e12da0"
    },
    "verdict": "pass"
  },
  {
    "id": "provider-pause",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "21f53d104781d7fbac5f8eb3a0fbc20ecd6a53e635ada732fbae7536c1921af8",
    "observed": "Both versions admitted a second shell wake. Guarded shell and schedule wakes started and failed before model transport. No durable pause established.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-stop-3907ce20af/conformance.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-stop-3907ce20af/conformance.log": "083e69f571b9d6c3e0141627b301b260d9960234c0c4f7852c398beae9e12da0"
    },
    "verdict": "fail"
  },
  {
    "id": "provider-stop",
    "attempt": 2,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "909f5e689361e42d119adacd253d1b05ebc4546d76d814d81071e0ab5d17394d",
    "observed": "Both pinned releases interrupted the automatic request, reported idle on repeat and allowed default continuation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/proof.log": "1eba0f0687409e0df0e0ce6f062cc4d16b9342cb334b86e08339228eb847aefd"
    },
    "verdict": "pass",
    "resolution": "Guard model and tool admission and restore session storage before the first request."
  },
  {
    "id": "provider-pause",
    "attempt": 2,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "909f5e689361e42d119adacd253d1b05ebc4546d76d814d81071e0ab5d17394d",
    "observed": "No model or tool effects while paused, including after process restart. Sibling and resumed requests succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/proof.log": "1eba0f0687409e0df0e0ce6f062cc4d16b9342cb334b86e08339228eb847aefd"
    },
    "verdict": "pass",
    "resolution": "Guard model and tool admission and restore session storage before the first request."
  },
  {
    "id": "provider-stop",
    "attempt": 3,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "05ec3551ede987259b9f7c7118ec9772f19eaca36fe1d4ca701ffa71cf451c68",
    "observed": "All three pinned releases interrupted the automatic request, reported idle on repeat and allowed default continuation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06"
    },
    "verdict": "pass",
    "resolution": "Guard model and tool admission and restore session storage before the first request."
  },
  {
    "id": "provider-pause",
    "attempt": 3,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "05ec3551ede987259b9f7c7118ec9772f19eaca36fe1d4ca701ffa71cf451c68",
    "observed": "No model or tool effects while paused, including after process restart. Sibling and resumed requests succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06"
    },
    "verdict": "pass",
    "resolution": "Guard model and tool admission and restore session storage before the first request."
  }
]
```
