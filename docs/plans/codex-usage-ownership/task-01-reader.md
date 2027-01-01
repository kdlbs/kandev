---
id: 01-reader
specification_version: 1
title: Preserve replay identities before aggregation
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
acceptance_criteria:
  - AC-COSTS-USAGE-HISTORY-004.7
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
---

# Task 01. Preserve replay identities before aggregation

## Summary

Expose a bounded versioned claim stream from the pinned reader. Keep the existing reporting entry point until the new consumer is switched on.

## In scope

Session Cost reader-rs/src/main.rs, reader-rs/Cargo.toml, server/source_reader.go and server/source_reader_test.go. Add a scoped manifest ordering step and stream keyed candidates with numeric contributions. Keep stable distinct handling of keyless events. Bound memory by record and chunk, and preserve existing validation and cancellation.

## Out of scope

Release publication, changed attribution policy, layout changes and live database edits.

## Acceptance

- Each upstream key retains its first occurrence and exact contribution. Equal independent and keyless usage survives. The two-file replay contributes 1,201 input tokens and the independent control contributes 2,402.
- Inspect typed stream claims, rank ordering, bounded reads, and per-session, model, date and price parity before rounding. Count parent file opens.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/decisions/2026-12-16-codex-usage-ownership.md",
    "docs/specs/costs/system-design/usage-history.md"
  ],
  "scenarios": [
    {
      "id": "reader",
      "owner": "01-reader",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.7"
      ],
      "setup": "Two siblings replay a parent outside the authorized sources, one sibling has additional usage, two independent sessions share equal amounts, and a keyless pair occurs.",
      "action": "First reproduce the two-file failure with TestCodexReplayOwnership. Partition the same inputs into 1, 8 and 128 targets, permute requests and compare the ordered union with the scoped offline CLI.",
      "expected": "Each upstream key retains its first occurrence and exact contribution. Equal independent and keyless usage survives. The two-file replay contributes 1,201 input tokens and the independent control contributes 2,402.",
      "check": "Inspect typed stream claims, rank ordering, bounded reads, and per-session, model, date and price parity before rounding. Count parent file opens.",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow [setup and evidence](plan.md#verification). Exercise every action above. Capture the first failing assertion and the corrected result independently of any aggregate success status.

```bash
(cd "$PLUGIN_ROOT" && cargo test --locked --manifest-path reader-rs/Cargo.toml && go test -count=1 ./server/... -run TestCodexReplayOwnership)
```

## Files likely touched

- `docs/decisions/2026-12-16-codex-usage-ownership.md`

The scope above lists the separate plugin paths where applicable. Include new test files and generated contracts in the evidence inputs before finishing.

## Dependencies

None

## Risks

Scope ordering must remain deterministic across OS path separators. Never transmit path or parent identifiers.

## Parallelism

sequential

## Inputs

Use the [ownership design](../../specs/costs/system-design/codex-usage-ownership.md), the [scale failure](../usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) and the scenario inputs.

## Results

```json
[
  {
    "id": "reader",
    "attempt": 1,
    "revision": "4bf08d03a51747f8eb71138a65a249f24d8dc110-dirty",
    "digest": "782e8602bb44fce4209168ea90ac50a734fd26b53daabd0228b8e70df6166fe0",
    "observed": "Initial red: the shared 1,201-token event was credited to both siblings; the independent 2,402-token control remained correct.",
    "evidence": ["~/.cache/kdev-control/runs/ownership-3ff2/reader-results.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/reader-results.txt": "80d17b6a9f1f9a5f2a060320125ad81f97acb8df789faff7889c7b82e2b6211c"
    },
    "verdict": "fail"
  },
  {
    "id": "reader",
    "attempt": 2,
    "revision": "4bf08d03a51747f8eb71138a65a249f24d8dc110-dirty",
    "digest": "782e8602bb44fce4209168ea90ac50a734fd26b53daabd0228b8e70df6166fe0",
    "observed": "The ordered claim stream keeps the first shared-key contribution at 1,201 tokens, retains 75 additional sibling tokens, preserves equal independent and keyless usage, and verifies exact source metadata and costs. Synthetic append, redacted-source preserve, bounded chunking, cancellation, and hidden-rank deferral checks pass.",
    "evidence": ["~/.cache/kdev-control/runs/ownership-3ff2/reader-results.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/reader-results.txt": "80d17b6a9f1f9a5f2a060320125ad81f97acb8df789faff7889c7b82e2b6211c"
    },
    "verdict": "pass",
    "resolution": "Preserved keyed identities and exact claim values, added bounded chunk streaming and source manifests, and tested safe preservation of prior rows when source identity is redacted or ordering cannot be proved."
  }
]
```
