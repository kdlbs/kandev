---
id: "04-variants"
specification_version: 1
title: "Measure large package variants"
status: done
wave: 2
depends_on: ["01-flags"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-GO-RETENTION-002.2
system_design:
  - ../../specs/system-page/system-design/go-cache-retention.md
---

# Measure large package variants

## Summary

Provide an opt-in comparison command and document a bounded sampling procedure for orchestrator, agent/runtime/lifecycle and task/service. Record before and after results or unexplained differences and a recommendation for each. Limit the experiment to two existing authorized worktrees, one package at a time.

## In scope

Deliver the scenarios below using disposable fixtures and the listed integration points.

## Out of scope

Live maintenance, shared cache deletion during verification, platform-wide flags and rendered UI.

## Acceptance

- Each export counts once, causes stay distinct or unknown, and output omits private paths and flags.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "TOOLING-GUIDANCE.md",
    "scripts/go-cache-reuse.test.sh",
    "scripts/go-cache-variants.py",
    "scripts/go-cache-variants.test.py"
  ],
  "scenarios": [
    {
      "id": "variants",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-002.2"
      ],
      "owner": "04-variants",
      "setup": "Use two temporary fixture trees with known duplicate exports, a changed source, different tags and missing metadata",
      "action": "Run VariantTest.test_compare and compare results with file sizes and build IDs",
      "expected": "Each export counts once, causes stay distinct or unknown, and output omits private paths and flags",
      "check": "python3 scripts/go-cache-variants.test.py\npython3 scripts/go-cache-variants.py --help",
      "surfaces": []
    },
    {
      "id": "sample",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-002.2"
      ],
      "owner": "04-variants",
      "setup": "Select a second authorized checkout, set SECOND_WORKTREE to its absolute root and verify 20 GiB of free space",
      "action": "Sample each package serially, record the revision and compare like variants",
      "expected": "A size breakdown and a supported explanation or explicit unknown for each package, without absolute paths",
      "check": "python3 scripts/go-cache-variants.py --left \"$PWD/apps/backend\" --right \"${SECOND_WORKTREE:?Set an existing authorized checkout}/apps/backend\" --tags fts5 --serial ./internal/orchestrator ./internal/agent/runtime/lifecycle ./internal/task/service",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Retain the command output and independent
observations for each scenario. Cover the failure described under Risks.
These are nonvisual checks. Set SECOND_WORKTREE to an existing authorized checkout before sampling. Record the free space before and after each package. Leave the sample pending if no second checkout is available.

```bash
python3 scripts/go-cache-variants.test.py
python3 scripts/go-cache-variants.py --help
python3 scripts/go-cache-variants.py --left "$PWD/apps/backend" --right "${SECOND_WORKTREE:?Set an existing authorized checkout}/apps/backend" --tags fts5 --serial ./internal/orchestrator ./internal/agent/runtime/lifecycle ./internal/task/service
```

## Files likely touched

- `scripts/go-cache-variants.py`
- `scripts/go-cache-variants.test.py`
- `TOOLING-GUIDANCE.md`
- `scripts/go-cache-reuse.test.sh`

## Dependencies

01-flags

## Risks

Export may trigger an expensive build. First test fixtures with a 1 GiB private budget. For real samples use the existing shared cache, stop below 20 GiB free and never delete its contents.

## Parallelism

sequential

## Inputs

Use the linked design and the scenario fixtures above. Preserve existing
safety and cancellation tests alongside new coverage.

## Results

```json
[
  {
    "id": "variants",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "71a68a17fc9eeaf499c34c3be72c242f805662efdec7daa94682aa2146415e8b",
    "observed": "VariantTest.test_compare passes: duplicate exports count once, changed sources/tags/missing metadata remain distinct or unknown, inaccessible paths fail closed, and output contains import names, counts, sizes and hashed build IDs without private paths or flags.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/04-variants.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/04-variants.txt": "33d7f11638abdee3207ed36003ffe8a27eae653dda1fc7a3d3afa3a4d79fb307"
    },
    "verdict": "pass"
  },
  {
    "id": "sample",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "71a68a17fc9eeaf499c34c3be72c242f805662efdec7daa94682aa2146415e8b",
    "observed": "Sampled current backend against an authorized disposable copy at revision 5222000876 with matched metadata; orchestrator (991 graph variants, 2558835498 bytes), lifecycle (985, 1477161118 bytes) and task service (928, 1618516528 bytes) all report identical causes with hashed build IDs only. Free space stayed above 20 GiB (47665274880 to 45510168576 bytes).",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/04-sample.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/04-sample.txt": "9c49f91f38dd3c3283d47a84f2c986f0db4a49b643bf9edd001fb8dd36d3774c"
    },
    "verdict": "pass"
  },
  {
    "id": "variants",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "5b0c57b149f8456015fd8e86d7cd0c7e46634615b7dcf9153bf642563daabd27",
    "resolution": "Review corrections verified: dependency-aware path_difference classification and sanitized failure output.",
    "observed": "VariantTest.test_compare passes all 3 tests: dependency input digests are checked before reporting path_difference, unavailable or differing dependency inputs report unknown, generic allowlisted failures avoid leaking paths or environment values, duplicate exports count once, and output contains import names, counts, sizes and hashed build IDs only.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/04-variants.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/04-variants.txt": "517163d3ab0bafc312d7e2ecd928fa0b785d71a759344dbb02cdc9e4a6a67c4e"
    },
    "verdict": "pass"
  },
  {
    "id": "sample",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "5b0c57b149f8456015fd8e86d7cd0c7e46634615b7dcf9153bf642563daabd27",
    "resolution": "Fresh sample after review corrections; no private paths or flags emitted.",
    "observed": "Re-sampled current backend against an authorized disposable copy with matched metadata: orchestrator (991 graph variants, 2558885780 bytes), lifecycle (985, 1477235482 bytes) and task service (928, 1618566810 bytes) all report identical causes with hashed build IDs only. Free space stayed above 20 GiB (62539571200 bytes before; 61884456960 bytes after).",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/04-sample.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/04-sample.txt": "0afe7d9776612bc26ebc1ae61c48cc021416b6b620f505efb87815a6cf29b9ea"
    },
    "verdict": "pass"
  },
  {
    "id": "variants",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "504346695d0ad4c88c56bd9ef9ad666f1901b7af918728106ba78fd7987ea8c7",
    "resolution": "Specification clarification recheck; variant comparison behavior unchanged.",
    "observed": "VariantTest.test_compare passes all 3 tests on the final inputs: dependency-aware path_difference classification, allowlisted failure output, deduplicated exports and hashed build IDs without leaked paths or flags.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/04-variants.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/04-variants.txt": "7cada4dda3f5503c5488d3cbed2d49328de5ddbcb12d726a19624c20a92979c3"
    },
    "verdict": "pass"
  },
  {
    "id": "sample",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "504346695d0ad4c88c56bd9ef9ad666f1901b7af918728106ba78fd7987ea8c7",
    "resolution": "Fresh sample after retained directory validation correction; no private paths or flags emitted.",
    "observed": "Fresh serial sample against the updated authorized disposable copy: metadata matched; orchestrator (991 graph variants, 2558885780 bytes), lifecycle (985, 1477256350 bytes) and task service (928, 1618566810 bytes) all report identical causes with hashed build IDs only. Free space stayed above 20 GiB (57822011392 bytes before; 57469648896 bytes after).",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/04-sample.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/04-sample.txt": "e1fcd0154439dc8ddcfb6034f5e9305f1ca3f5c59e59c28df70a2fdf1256ed3f"
    },
    "verdict": "pass"
  }
]
```
