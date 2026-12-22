---
id: "01-compare"
specification_version: 1
title: "Replay backend evidence offline"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GO-IMPACT-001
acceptance_criteria:
  - AC-PLATFORM-GO-IMPACT-001.1
  - AC-PLATFORM-GO-IMPACT-001.2
  - AC-PLATFORM-GO-IMPACT-001.3
  - AC-PLATFORM-GO-IMPACT-001.4
system_design:
  - ../../specs/platform/system-design/go-package-impact.md
---

# Task 01 · Replay backend evidence offline

## Summary

Inventory stored evidence before projecting package impact. Replay verified
runs locally and measure the cost of the analysis.

## In scope

Historical sample verification, paired graphs, event reconciliation and cost reporting.

## Out of scope

Live workflow and producer changes, test selection, scheduling and B1 benchmarks.

## Acceptance

- Establish two verified historical samples and explain isolated, shared and structural projections.
- Account for ordinary packages, SQLite and mandatory jobs, retaining misses and retry history through gaps.
- Measure evaluator cost on both samples without altering live CI.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/go-package-impact.py",
    "scripts/go-package-impact_test.py",
    ".github/scripts/ci-dependencies.py",
    ".github/scripts/ci-dependencies_test.py",
    ".github/scripts/ci-impact.py",
    ".github/scripts/repository-test-shard.py",
    ".github/workflows/backend-tests.yml"
  ],
  "scenarios": [
    {
      "id": "paired-graph",
      "ac": [
        "AC-PLATFORM-GO-IMPACT-001.1"
      ],
      "owner": "01-compare",
      "setup": "Temporary Go module with isolated leaf, shared dependency, removed import, internal and external tests, embedded assets and race, fts5 and Windows files",
      "action": "List paired views and vary the changed source, asset, shared file, rename, delete, addition and missing platform",
      "expected": "Exact isolated closure excludes unrelated package, old and test edges survive, variant owners appear, shared and structural or unknown inputs explain full mode",
      "check": "scripts/go-package-impact_test.py test_paired_graph",
      "surfaces": []
    },
    {
      "id": "seeded-miss",
      "ac": [
        "AC-PLATFORM-GO-IMPACT-001.3"
      ],
      "owner": "01-compare",
      "risk": "high",
      "cadence": "early",
      "setup": "Seed failing test outside proposal on shard four and a retained failure inside it",
      "action": "Replay fail then pass, remove another shard and inject stale or ambiguous retries",
      "expected": "Original outside failure remains a recovered miss, retained failure stays separate, incomplete history blocks comparison and eligibility stays false",
      "check": "scripts/go-package-impact_test.py test_recovered_miss",
      "surfaces": []
    },
    {
      "id": "full-inventory",
      "ac": [
        "AC-PLATFORM-GO-IMPACT-001.2"
      ],
      "owner": "01-compare",
      "setup": "Four ordinary event streams, pinned packages, three SQLite selections and results, recorded platform and specialized job conclusions",
      "action": "Join complete evidence then vary ownership, skip reason, cohort overlap, missing terminal, malformed JSON, cancellation, job failure and revision",
      "expected": "Exact match accounts for each package once and each required cohort separately, justified skips remain labelled, invalid evidence names gaps, fresh complete run restores comparison",
      "check": "scripts/go-package-impact_test.py test_full_inventory",
      "surfaces": []
    },
    {
      "id": "historical-replay",
      "ac": [
        "AC-PLATFORM-GO-IMPACT-001.1",
        "AC-PLATFORM-GO-IMPACT-001.2",
        "AC-PLATFORM-GO-IMPACT-001.3",
        "AC-PLATFORM-GO-IMPACT-001.4"
      ],
      "owner": "01-compare",
      "cadence": "focused",
      "setup": "Two verified historical Go-only application diffs with local trees, artifacts, checkout logs, workflow and attempt metadata",
      "action": "Replay each offline with resource accounting and repeat with a missing archive",
      "expected": "Each intact sample reconciles all four ordinary streams and three SQLite partitions with recorded mandatory jobs and reports misses, projected sets and measured costs. Missing archive yields an explicit incomplete result. No CI changes.",
      "check": "Inspect both replay reports, input manifests, resource logs and negative fixture output against the verification procedure",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the plan's sample inventory. Before relying on either sample, use
read-only GitHub run, attempt, job, log and artifact records. Verify the
ordered parents, checkout SHA, tree, historical workflow and toolchain.
Record hashes and producer association in a private manifest per run. Prepare
both snapshots, dependencies and bounded event inputs under the run directory.
If inputs expire, record the gap and verify replacements before proceeding.
Keep the order open when two complete samples cannot be established.

Run the seeded failure regression first. Last-result replacement could hide
a recovered miss. Preserve the failing and passing events, negative fixture
output and report hashes. Exercise a missing archive in test_full_inventory.
For each historical report inspect every partition, skip reason, miss and
gap against the raw inputs. Record host, cache state, elapsed time by stage,
CPU, peak memory including children, graph calls and bytes read. Separate
download cost from replay cost. Retain the report and resource log privately.

```bash
set -eu
python3 scripts/go-package-impact_test.py -k test_recovered_miss -v
python3 scripts/go-package-impact_test.py -v
python3 .github/scripts/ci-dependencies_test.py -v
: "${A5_INPUTS:?Set to the private directory of verified samples}"
for run in 49837532060 50331437165; do
  dir="$A5_INPUTS/$run"
  /usr/bin/time -v -o "$dir/resources.txt" python3 scripts/go-package-impact.py \
    --manifest "$dir/manifest.json" --output "$dir/report.json"
done
git diff --check
```

Record replacement run IDs in the plan and command if needed. GNU time
provides process accounting. Capture aggregate peak memory separately in
an isolated process group or cgroup when child processes overlap.

## Files likely touched

- scripts/go-package-impact.py
- scripts/go-package-impact_test.py

## Dependencies

None between orders. Require Python, matching Go toolchains, GNU time and
read access to historical evidence for preparation. GNU time was absent
from the analysis workspace.

## Risks

Unverifiable retries and incomplete platform graphs prevent complete evidence.

## Parallelism

sequential

## Inputs

[Graph and join contract](../../specs/platform/system-design/go-package-impact.md)
and [historical samples](plan.md#historical-inputs-checked-on-2026-12-22).
The workflow and existing CI scripts are read-only references.

## Results

All four scenarios passed. Private raw evidence lives under the cache run directory referenced below (reports are large; manifests carry artifact and snapshot digests).

```json
[
  {
    "id": "paired-graph",
    "attempt": 1,
    "revision": "1ee69808a0 + working tree",
    "digest": "8ccf6b7c4e4fbbfdbcd4e28a4761e43f622819a6f37b92b78f996d3c0bd2113a",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test). Paired base/merge discovery covered isolated and indirect consumers, internal/external tests, embeds, build variants, full-mode shared/module/generated/structural/unknown and override cases, embedded-asset allowance, and missing-platform fallback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "7352225ca854f2dc35509d5e8c17675371e52b62615d697a9dbb5dfb8a87a2e4"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 1,
    "revision": "1ee69808a0 + working tree",
    "digest": "8ccf6b7c4e4fbbfdbcd4e28a4761e43f622819a6f37b92b78f996d3c0bd2113a",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test). A failed build/test/package in an outside package stayed a recovered miss, the inside failure stayed a retained failure, ordered build/test/subtest/package failures were preserved, and missing-shard, stale-attempt and duplicate-artifact histories became incomplete and ineligible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "8e9391847eb71f936b115e075addc8e159d902393d9e995b7778e2eb88288a44"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 1,
    "revision": "1ee69808a0 + working tree",
    "digest": "8ccf6b7c4e4fbbfdbcd4e28a4761e43f622819a6f37b92b78f996d3c0bd2113a",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests). Complete evidence accounted for every ordinary package and both three-cohort SQLite modes plus 27 job outcomes; wrong shard, unexpected package, unexplained skip, selection overlap, missing repository test completion/unselected test, missing terminal, malformed JSON, corrupt archive, missing archive, cancellation, failure and revision mismatch were rejected; a fresh complete run restored eligibility and draft/ready PRs shared the same projection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "a25c120d2c2100cf335f0685acd440fe02314d23c3573d1495f3a42fcd459eee",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "0c1cd31da6494f8423d646f251078f8e8b17757afc1cc58d8fb54a70e6ccba00",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "01914f537d20a5c74c80ddde6a2f9b8b020634b53924e30c2177cec1b166f0b4"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 1,
    "revision": "1ee69808a0 + working tree",
    "digest": "8ccf6b7c4e4fbbfdbcd4e28a4761e43f622819a6f37b92b78f996d3c0bd2113a",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 (PR 5959, tested merge 98e7048cda) and run 50331437165 (PR 5996, attempt 2, tested merge 230569026b) were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 12 shared graph calls, measured about 30.6/31.7 s wall, 34.8/36.0 s total CPU, 180/178 MB peak RSS and 425/433 MB input bytes. Missing-archive negative fixture for 49837532060 returned complete=false, eligible=false with one missing-archive gap and one unavailable input. GNU /usr/bin/time was absent, so the evaluator self-reported resources into resources.txt; raw reports and manifests remained private.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "da462ee77d5516c6c99e259a078ce460b1e0842e842a58691dce4df712e7a798",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "3743fb54b69c7624a39ee0116ccc5ca20e0dd057bf577372e4ac8b7b71605589",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "de350d62cab53a55f9662ac48eeafe726317f7dc982194249ebf06db90eae84e",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "c96551b93a787a245e4cc8b8f1bab10d49f1087fce7942fe81fc9d427106c150",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "631605e4cb43e9bf958f1cb666b8698cfb8c84124129e38fdca9cbea6c4679d7",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "35f15aa6482095a7acc6b8c38d7117872feb9221f650ae6811f329ef7708e0c8",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "ab43499bd9af73ea2bbfc407ee4dae5e0d0603f67e3290a883e593d9d253145a"
    },
    "verdict": "pass"
  }
]
```
