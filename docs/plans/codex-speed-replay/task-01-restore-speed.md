---
id: "01-restore-speed"
specification_version: 1
title: "Restore Codex speed"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
acceptance_criteria:
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.3
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
---

# Task 01. Restore Codex speed

## Summary

Preserve speed when the provider changes its option type during startup or resume.

## In scope

Use the execution agent identity and current model catalog in both replay layers.

## Out of scope

No migration, live edits, adapter changes or warning suppression in the client.

## Acceptance

- Avoid redundant writes for verified matches across both formats.
- Apply canonical overrides in order and expose genuine runtime failures.
- Preserve other providers, unknown tokens and ambiguous catalogs.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go"
  ],
  "scenarios": [
    {
      "id": "matched",
      "owner": "01-restore-speed",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10",
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11"
      ],
      "setup": "Codex advertises off or fast in a speed select. Save false or true respectively. Also restore saved on with each choice active. Also pair boolean false with off and true with fast.",
      "action": "Resume each session and issue a prompt.",
      "expected": "Matching values send no speed setter. Saved on with Standard active sends fast. No startup failure occurs, the profile baseline uses the advertised value, and prompting succeeds.",
      "check": "TestInitializeAndPromptWithLayersBooleanReplay records WebSocket requests, baseline and failure events.",
      "surfaces": []
    },
    {
      "id": "override",
      "owner": "01-restore-speed",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.3",
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11"
      ],
      "setup": "Start at off with profile true and runtime false. Repeat with unknown current speed and test the reverse boolean format.",
      "action": "Start with both layers and inspect final speed.",
      "expected": "Ordered writes fast then off or true then false. Final speed is Standard.",
      "check": "TestInitializeAndPromptWithLayersBooleanReplay checks ordered calls and mock readback.",
      "surfaces": []
    },
    {
      "id": "reject",
      "owner": "01-restore-speed",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11"
      ],
      "setup": "Saved true with Standard active. Reject fast once.",
      "action": "Resume and retry with acceptance enabled.",
      "expected": "Only fast-mode fails on the first attempt. Retry applies fast with no warning.",
      "check": "TestInitializeAndPromptWithLayersBooleanReplay checks the failure list and retry state.",
      "surfaces": []
    },
    {
      "id": "isolation",
      "owner": "01-restore-speed",
      "ac": [
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10",
        "AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11"
      ],
      "setup": "Use a different agent, unrelated ID, duplicate ID, missing or extra choice, wrong category and unknown token.",
      "action": "Replay the saved values against each catalog.",
      "expected": "No Codex alias conversion or match suppression. Ordinary boolean aliases and literal select validation remain intact.",
      "check": "TestStartupOptionValueCodexSpeed checks returned tokens and match flags. Existing filter test checks literal writes.",
      "surfaces": []
    }
  ]
}
```

## Verification

First capture the failing false write against the Standard choice. Then retain
verbose passing test output for each scenario. The highest risk is leaving
Fast enabled after a profile change. Assert final mock speed independently of
the setter acknowledgement.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestStartupOptionValueCodexSpeed|TestInitializeAndPromptWithLayersBooleanReplay|TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions|TestInitializeAndPromptWithLayersModelScopedReplay)$' ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

In `apps/backend/internal/agent/runtime/lifecycle/`, update `session.go`,
`session_model_options.go`, `session_model_options_test.go` and
`session_runtime_layers_test.go`.

## Dependencies

None.

## Risks

Use exact choice values independent of display names and ordering.

## Parallelism

Sequential.

## Inputs

Use the linked design's Codex speed replay section and the existing mock server.

## Results

The focused Go command in Verification reproduced the incompatible writes
and passed after the change. The first compile used the wrong compatibility
package, corrected before the regression run. Formatting and diff checks passed.
The rejected and accepted cases use separate mock sessions with the same initial speed.
No live session was modified.

PR #6087 review found that a saved legacy `on` token still reached the Speed
selector unchanged. Both regression cases reproduced the literal write before
the fix. The focused command above passed after mapping `on` to `fast`.

```json
[
  {
    "id": "matched",
    "attempt": 1,
    "revision": "9cc105459b + resume regression tests",
    "digest": "7b9d110a9e5bcd5eb8b346b207dc7fcc067d4d915ac40de56142ef515c8a0a7e",
    "observed": "Standard received false twice and Fast received true.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt": "7725f08a322464415c707c0f25d785b6a38a2c75ba3ca18669eafba39933c5b7"
    },
    "verdict": "fail"
  },
  {
    "id": "matched",
    "attempt": 2,
    "revision": "9cc105459b + local lifecycle fix and tests",
    "digest": "09a1078fa98bcad35c7d080a05a9d2f86ea522acaf8353f7dae46e6c3e670d4f",
    "observed": "Equivalent speed values produced no setter or failure. Resume preserved the profile baseline and accepted a prompt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt": "f537cf09d13aa1493a47773dce9d36ed639aee4b3bb18ce7dc56db842dc8cedc"
    },
    "verdict": "pass",
    "resolution": "Translate Codex speed against the verified option before comparing or writing."
  },
  {
    "id": "override",
    "attempt": 1,
    "revision": "9cc105459b + resume regression tests",
    "digest": "7b9d110a9e5bcd5eb8b346b207dc7fcc067d4d915ac40de56142ef515c8a0a7e",
    "observed": "Profile and runtime wrote true and false to the selector.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt": "7725f08a322464415c707c0f25d785b6a38a2c75ba3ca18669eafba39933c5b7"
    },
    "verdict": "fail"
  },
  {
    "id": "override",
    "attempt": 2,
    "revision": "9cc105459b + local lifecycle fix and tests",
    "digest": "09a1078fa98bcad35c7d080a05a9d2f86ea522acaf8353f7dae46e6c3e670d4f",
    "observed": "Ordered writes were fast then off and true then false on boolean. Final speed was Standard even from an unknown value.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt": "f537cf09d13aa1493a47773dce9d36ed639aee4b3bb18ce7dc56db842dc8cedc"
    },
    "verdict": "pass",
    "resolution": "Translate Codex speed against the verified option before comparing or writing."
  },
  {
    "id": "reject",
    "attempt": 1,
    "revision": "9cc105459b + resume regression tests",
    "digest": "7b9d110a9e5bcd5eb8b346b207dc7fcc067d4d915ac40de56142ef515c8a0a7e",
    "observed": "The rejected request sent true instead of fast.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/red.txt": "7725f08a322464415c707c0f25d785b6a38a2c75ba3ca18669eafba39933c5b7"
    },
    "verdict": "fail"
  },
  {
    "id": "reject",
    "attempt": 2,
    "revision": "9cc105459b + local lifecycle fix and tests",
    "digest": "09a1078fa98bcad35c7d080a05a9d2f86ea522acaf8353f7dae46e6c3e670d4f",
    "observed": "The rejected fast write reported only fast-mode. The accepting retry case finished at fast without a failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt": "f537cf09d13aa1493a47773dce9d36ed639aee4b3bb18ce7dc56db842dc8cedc"
    },
    "verdict": "pass",
    "resolution": "Translate Codex speed against the verified option before comparing or writing."
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "9cc105459b + local lifecycle fix and tests",
    "digest": "09a1078fa98bcad35c7d080a05a9d2f86ea522acaf8353f7dae46e6c3e670d4f",
    "observed": "Other agents, IDs, categories, ambiguous choices and unknown tokens retained their literal inputs and validation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-X5hNlV/green.txt": "f537cf09d13aa1493a47773dce9d36ed639aee4b3bb18ce7dc56db842dc8cedc"
    },
    "verdict": "pass"
  },
  {
    "id": "matched",
    "attempt": 3,
    "revision": "46d0f1da41 + legacy on fixup and regression tests",
    "digest": "59fe0263f635382e3240bb8b964cc722519aeda19388cb959be4f00e5525ddbb",
    "observed": "Saved on made no write with Fast active and wrote fast with Standard active. Existing matches also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt": "5ab509dc972276680259843ab4918ecf108c3efadcd434302851ee0919e3651b"
    },
    "verdict": "pass",
    "resolution": "Add the legacy on alias to the verified Codex speed selector and rerun neighboring resume cases."
  },
  {
    "id": "override",
    "attempt": 3,
    "revision": "46d0f1da41 + legacy on fixup and regression tests",
    "digest": "59fe0263f635382e3240bb8b964cc722519aeda19388cb959be4f00e5525ddbb",
    "observed": "Ordered writes were fast then off and true then false on boolean. Final speed was Standard even from an unknown value.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt": "5ab509dc972276680259843ab4918ecf108c3efadcd434302851ee0919e3651b"
    },
    "verdict": "pass",
    "resolution": "Add the legacy on alias to the verified Codex speed selector and rerun neighboring resume cases."
  },
  {
    "id": "reject",
    "attempt": 3,
    "revision": "46d0f1da41 + legacy on fixup and regression tests",
    "digest": "59fe0263f635382e3240bb8b964cc722519aeda19388cb959be4f00e5525ddbb",
    "observed": "The rejected fast write reported only fast-mode. The accepting retry case finished at fast without a failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt": "5ab509dc972276680259843ab4918ecf108c3efadcd434302851ee0919e3651b"
    },
    "verdict": "pass",
    "resolution": "Add the legacy on alias to the verified Codex speed selector and rerun neighboring resume cases."
  },
  {
    "id": "isolation",
    "attempt": 2,
    "revision": "46d0f1da41 + legacy on fixup and regression tests",
    "digest": "59fe0263f635382e3240bb8b964cc722519aeda19388cb959be4f00e5525ddbb",
    "observed": "Other agents, IDs, categories, ambiguous choices and unknown tokens retained their literal inputs and validation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-speed-pr6087/green.txt": "5ab509dc972276680259843ab4918ecf108c3efadcd434302851ee0919e3651b"
    },
    "verdict": "pass",
    "resolution": "Add the legacy on alias to the verified Codex speed selector and rerun neighboring resume cases."
  }
]
```
