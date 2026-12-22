---
id: "01-restore-booleans"
specification_version: 1
title: "Restore boolean settings"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
acceptance_criteria:
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.2
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.3
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
---

# Task 01. Restore boolean settings

## Summary

Reproduce the redundant off request in TestInitializeAndPromptWithLayersBooleanReplay.
Normalize verified boolean requests at the shared startup boundary.

## In scope

Use the filtered catalog in both replay loops. Preserve original profile values
as effective canonical settings and track only actual setters for settlement.

## Out of scope

No migration, agent-specific branch, transport change or UI warning filter.

## Acceptance

- Suppress verified boolean matches without a setter or failure.
- Preserve runtime precedence and canonicalize differing or unknown booleans.
- Preserve select values, unsupported option filtering and real failure reports.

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
      "id": "resume-match",
      "owner": "01-restore-booleans",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10"],
      "setup": "Mock boolean fast-mode false and saved off, then true and saved on.",
      "action": "Resume twice with matching values.",
      "expected": "No boolean setter or failure event. Startup settles and prompting continues.",
      "check": "TestInitializeAndPromptWithLayersBooleanReplay captures requests and published events.",
      "surfaces": []
    },
    {
      "id": "override",
      "owner": "01-restore-booleans",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.3","AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10"],
      "setup": "Another boolean ID starts false. Profile requests on and runtime requests off.",
      "action": "Start with both layers and repeat with unknown current value.",
      "expected": "Requests carry true then false. Original profile retains true and mock final state is false.",
      "check": "TestInitializeAndPromptWithLayersBooleanReplay checks ordered requests, profile snapshot and mock readback.",
      "surfaces": []
    },
    {
      "id": "rejection",
      "owner": "01-restore-booleans",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.2","AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10"],
      "setup": "Advertise a select and a mismatched boolean. Omit a stale ID.",
      "action": "Reject the boolean write on resume and accept it on retry.",
      "expected": "Select receives literal off. Only the rejected ID enters the failure event. Retry succeeds without a new warning.",
      "check": "TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions checks requests and TestInitializeAndPromptWithLayersBooleanReplay checks failure publication.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the resume regression before the fix and retain the failing setter trace.
The highest risk is skipping the runtime override using the pre-profile false
value. Verify the final mock state independently of the setter return.
Record verbose output for every scenario after the fix.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestInitializeAndPromptWithLayersBooleanReplay|TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions|TestInitializeAndPromptWithLayersModelScopedReplay)$' ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

Under `apps/backend/internal/agent/runtime/lifecycle/` edit `session.go`,
`session_model_options.go`, `container.go` and the relevant regression tests.

## Dependencies

None.

## Risks

The existing recorder keeps only the last value. Capture ordered calls for
the layered case. Never infer false from an empty current value.

## Parallelism

sequential

## Inputs

Use the linked design's Boolean replay section and the existing model-scoped
replay fixture. Preserve the active model and session evidence checks.

## Results

The focused scenario tests and changed-file lint pass. The first PR CI run
flagged repeated boolean literals; replay now uses the lifecycle package's
shared constants. Resume and stale catalog behavior use the shared startup
path. Storage, work ownership, delivery and concurrency remain unchanged.

```json
[
  {
    "id": "resume-match",
    "attempt": 1,
    "revision": "3907ce20af09 + regression tests",
    "digest": "8d2911da5bb6091cbe3c35854fcfebe3fda0792fac62b46973195d3e4aa91e03",
    "observed": "Sent off twice and on once despite matching current values.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt": "8cf7d294afe8e574967f366bcaecbc3239a3f1df9a421b12b572975d8e1adccb"
    },
    "verdict": "fail"
  },
  {
    "id": "resume-match",
    "attempt": 2,
    "revision": "3907ce20af09 + working tree fix and tests",
    "digest": "f6929375445d0333724ffd1511ee4e45ad3d92352be728d098638639bd01e17f",
    "observed": "No writes or failures for matching booleans. Native resume reached ready.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt": "c28ea040382159911749618e7338be590bd4497b2a978bf4b19dfd8e3a86ef89"
    },
    "verdict": "pass",
    "resolution": "Normalize boolean tokens and skip only verified matches after accounting for profile writes."
  },
  {
    "id": "override",
    "attempt": 1,
    "revision": "3907ce20af09 + regression tests",
    "digest": "8d2911da5bb6091cbe3c35854fcfebe3fda0792fac62b46973195d3e4aa91e03",
    "observed": "Profile and runtime wrote on then off.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt": "8cf7d294afe8e574967f366bcaecbc3239a3f1df9a421b12b572975d8e1adccb"
    },
    "verdict": "fail"
  },
  {
    "id": "override",
    "attempt": 2,
    "revision": "3907ce20af09 + working tree fix and tests",
    "digest": "f6929375445d0333724ffd1511ee4e45ad3d92352be728d098638639bd01e17f",
    "observed": "Both initial states produced true then false. Original profile stayed true and the mock ended false.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt": "c28ea040382159911749618e7338be590bd4497b2a978bf4b19dfd8e3a86ef89"
    },
    "verdict": "pass",
    "resolution": "Normalize boolean tokens and skip only verified matches after accounting for profile writes."
  },
  {
    "id": "rejection",
    "attempt": 1,
    "revision": "3907ce20af09 + regression tests",
    "digest": "8d2911da5bb6091cbe3c35854fcfebe3fda0792fac62b46973195d3e4aa91e03",
    "observed": "The rejected request and the successful replay both used off.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/red.txt": "8cf7d294afe8e574967f366bcaecbc3239a3f1df9a421b12b572975d8e1adccb"
    },
    "verdict": "fail"
  },
  {
    "id": "rejection",
    "attempt": 2,
    "revision": "3907ce20af09 + working tree fix and tests",
    "digest": "f6929375445d0333724ffd1511ee4e45ad3d92352be728d098638639bd01e17f",
    "observed": "Only the rejected boolean failed. A fresh resume with acceptance restored false without failures. Select off stayed literal and stale IDs were omitted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/boolean-replay-d5c314/green.txt": "c28ea040382159911749618e7338be590bd4497b2a978bf4b19dfd8e3a86ef89"
    },
    "verdict": "pass",
    "resolution": "Normalize boolean tokens and skip only verified matches after accounting for profile writes."
  },
  {
    "id": "resume-match",
    "attempt": 3,
    "revision": "PR fixup working tree: shared boolean constants",
    "digest": "eff2692e2fd86ca2a4f1d1c1cfd18db1bb1084a2871ec0e02618de4072362844",
    "observed": "The focused resume replay tests and changed-file lint passed after replacing repeated boolean literals with shared constants.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log": "320c87f8c6953c48a8c3c83758a9a45ddd40bf1a5c1d1d7bee13ff289b37486f",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reuse shared boolean constants and confirm the startup replay behavior still passes focused tests and lint."
  },
  {
    "id": "override",
    "attempt": 3,
    "revision": "PR fixup working tree: shared boolean constants",
    "digest": "eff2692e2fd86ca2a4f1d1c1cfd18db1bb1084a2871ec0e02618de4072362844",
    "observed": "Profile true and runtime false remain ordered; the focused layered replay test passed after the lint fix.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log": "320c87f8c6953c48a8c3c83758a9a45ddd40bf1a5c1d1d7bee13ff289b37486f",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reuse shared boolean constants and confirm the startup replay behavior still passes focused tests and lint."
  },
  {
    "id": "rejection",
    "attempt": 3,
    "revision": "PR fixup working tree: shared boolean constants",
    "digest": "eff2692e2fd86ca2a4f1d1c1cfd18db1bb1084a2871ec0e02618de4072362844",
    "observed": "Literal select values remain unchanged, and the focused unadvertised-option/rejection replay tests and changed-file lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-6071/fixup-tests.log": "320c87f8c6953c48a8c3c83758a9a45ddd40bf1a5c1d1d7bee13ff289b37486f",
      "/root/.cache/kdev-control/runs/pr-6071/fixup-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reuse shared boolean constants and confirm the startup replay behavior still passes focused tests and lint."
  }
]
```
