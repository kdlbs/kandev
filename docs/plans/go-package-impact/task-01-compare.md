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

All four scenarios passed on attempt 6 after the streaming generated-preamble correction. Private raw evidence lives under the cache run directory referenced below (reports are large; manifests carry artifact and snapshot digests).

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
  },
  {
    "id": "paired-graph",
    "attempt": 2,
    "revision": "7928c892f6 + working tree",
    "digest": "e87c795ea5547a30a80205d03059dd6cf066850db0135d439404b0dd06d8e2da",
    "resolution": "Addressed review finding 3 and AC1 variant coverage: added windows-race without fts5, restricted ordinary projections to default Linux merge owners while keeping variant diagnostics, projected D+A/rename/delete/add structural changes full while preserving diagnostic closure, and kept incomplete graphs incomplete.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test). Verified windows && race && !fts5 importer ownership, race/tag-only variant classes excluded from ordinary proposals, full-mode structural rename/delete/add with diagnostic closure, default-merge-owner restriction, shared/module/generated/unknown/override fallbacks, embedded assets, test imports, and missing-platform incomplete discovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "8f6a0d65c4190dfde914fd1d508fd1b391baf52978036ea5f055664c927bd4e3"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 2,
    "revision": "7928c892f6 + working tree",
    "digest": "e87c795ea5547a30a80205d03059dd6cf066850db0135d439404b0dd06d8e2da",
    "resolution": "Addressed review finding 1 prior-attempt accounting and AC2/3 failure handling while preserving recovered misses and retained failures; updated fixtures so gate conclusions match job failures.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test). Recovered outside build/test/package failures remain misses, inside failures remain retained and distinct, ordered failures persist, and incomplete/stale/ambiguous histories block narrowing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "f146b9631c423f89ef4f6f17c8a4eaffcb6cbc7e2e06903d79fe9b4f18c45060"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 2,
    "revision": "7928c892f6 + working tree",
    "digest": "e87c795ea5547a30a80205d03059dd6cf066850db0135d439404b0dd06d8e2da",
    "resolution": "Addressed review findings 1, 2, 4 and 5: rejected unsubstantiated derived job/gate/run failures and unaccounted attempts, verified no-job action_required holds, validated stream lifecycle and malformed UTF-8/JSON/test fields while preserving attributable failures, made missing manifest fields conservative, ignored manifest go paths and disabled Git lazy fetch, accepted verified sidebar member jobs and uploads while rejecting unrelated artifacts, and added separate process-group memory sampling.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests). Covered derived job and run failure evidence rejection, prior failure vs verified no-job action_required attempts, terminal-only/malformed streams preserving misses, malformed UTF-8/JSON, conservative missing manifest fields, manifest toolchain path rejection, four successful sidebar members with sidebar-resource evidence and unrelated-artifact rejection, process-group memory fields/method, and restored complete evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "1b9c9370da1fdca3a7b2565cabea699be3501fcaf197f53618859c8ea051c919",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "cca54b167ea273e67588668863b9d6bc4296839a897f7f4b254f149158c3a7d8",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "dab1d1e06d9a7268301c76f9f23d4cd7444012231566638c2136943f00ee0dbe"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 2,
    "revision": "7928c892f6 + working tree",
    "digest": "e87c795ea5547a30a80205d03059dd6cf066850db0135d439404b0dd06d8e2da",
    "resolution": "Addressed review finding 5 and refreshed private evidence after corrections: re-ran both verified historical samples and the negative missing-archive fixture with 14 shared graph calls, combined process-group RSS sampling, verified no-job prior action_required attempt, and refreshed manifests/resources/reports and evidence hashes.",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 (PR 5959) and 50331437165 (PR 5996 attempt 2 with verified no-job action_required attempt 1) were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 14 graph calls and measured about 48.1/45.6 s wall, 47.4/46.2 s total CPU, 191/210 MB combined process-group peak RSS (4561/4346 samples), 427/435 MB input bytes. Missing-archive negative fixture returned complete=false, eligible=false with one missing-archive gap and one unavailable input. GNU /usr/bin/time was absent; evaluator-reported resources and reproducible toolchain selection (Go 1.26.0 on PATH; GOTOOLCHAIN=local, GOPROXY=off) are recorded in resources.txt and plan Risks/Verification results.",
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
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "61906b0c3e23ae4eaec89db3e16436459c550b13e8f33a0d02b26c703b761382",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "a169db7b7f1ddd368a260ebfdae8d951b1cfcf2b1fb089546257b4909a5ee4ed",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "c83df40b3c9a31c7f6b3045111388a8589fc87d918d6057f5b93d5380614d7ff",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "d5db888885924847be21f861ddabc09985d8291147328749a67f285e19ecaf36",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "19d58dc5d4144c7f708464633c750ef2b091437c702af15db901f8c3fd338d8c",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "4f267c86b7eadfd9a098551be5467c7a2eb6bae6df2980a78a4c326f7956b7f5",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "ce3b35343a6d804fe7ec54ee5ae191b1e1caacf1e43b7fc0cf69da5b3c015488"
    },
    "verdict": "pass"
  },
  {
    "id": "paired-graph",
    "attempt": 3,
    "revision": "1e524a3bd5e + working tree",
    "digest": "9f646972ed77dd04e094fb133f877dbf3e9a434eeae37f1d857519447265c482",
    "resolution": "Re-verified paired projection and variant behavior after the adjacent AC2/3 stream and metadata corrections; no projection regression.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test) after the adjacent corrections, covering default-owner restriction, windows-race variant ownership, structural A/D full projection with diagnostic closure, and incomplete fallback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "41ae9be260dccd4a040d8669d2d046d50ff33bcd5349cd1901e1dcb1874d3390"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 3,
    "revision": "1e524a3bd5e + working tree",
    "digest": "9f646972ed77dd04e094fb133f877dbf3e9a434eeae37f1d857519447265c482",
    "resolution": "Re-verified recovered misses, retained failures and incomplete/stale/ambiguous histories after the adjacent metadata and stream corrections.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test) after the adjacent corrections; recovered misses and retained failures remain distinct and incomplete histories stay ineligible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "302549dd7eb50515675675c47c5827d4e603fcedbd17758b4881a24ca941cf96"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 3,
    "revision": "1e524a3bd5e + working tree",
    "digest": "9f646972ed77dd04e094fb133f877dbf3e9a434eeae37f1d857519447265c482",
    "resolution": "Addressed adjacent AC2/3 review failures: reject unfinished ordinary/subtest/repository test runs; validate attempt conclusion/status/job-count/job-id metadata consistency, absent prior evidence, unsupported cancellations and verified no-job holds; validate SQLite selection inventory/selected element types before hashing/sorting and return explicit gaps for nested lists or non-strings.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests). Added regressions for unfinished tests/subtests/repository runs, missing conclusions, empty/cancelled/contradictory prior metadata, empty prior history, malformed SQLite inventory and selected element types, plus all prior evidence checks; independent adjacent reproducer passed all seven cases with the expected errors/gaps.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "859ccaf284fdafe028787040940cd696c9a830f94fcc6365b59b21930076a8e2",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "3504a3e740fcac05e41e18dda19e30aae4bcf87f57012fd3bf12071424a3e79c",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "5f63e737b7d6c7bec8630f369546ab483cf1bf9a508d8c5f81a7751f0ab4125e"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 3,
    "revision": "1e524a3bd5e + working tree",
    "digest": "9f646972ed77dd04e094fb133f877dbf3e9a434eeae37f1d857519447265c482",
    "resolution": "Refreshed both verified historical replays and the missing-archive negative fixture after the adjacent stream/metadata/selection validation changes; independent reproducer and historical reports remain complete where expected.",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 (PR 5959) and 50331437165 (PR 5996 attempt 2 with verified no-job action_required attempt 1) were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 14 graph calls and measured about 44.7/58.9 s wall, 45.9/47.2 s total CPU, 197/198 MB combined process-group peak RSS (4256/5556 samples), 427/435 MB input bytes. Missing-archive negative fixture returned complete=false, eligible=false with one missing-archive gap and one unavailable input; independent adjacent reproducer against isolated scripts passed windows, unfinished, missing-conclusion, empty-history, contradiction, failed-shard and sqlite cases.",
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
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "f11c7834ee68abf244eac8f8b368da24575140869091398508af4dd112bf357b",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "9b104319b8057f23c05a6994ea2d3a4cda730d350f1c8006cb7a40893381ab81",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "f9d7d99a0297a8c9e85aa2ef3e11d0b4a118e0629481ca7b16a792c8e3c7aefd",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "d5db888885924847be21f861ddabc09985d8291147328749a67f285e19ecaf36",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "ed0926359ea6f02abc53053f07d043a905e87dac0571b1b2d9bb832c785982f4",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "765b35015133dc7d977e539a649bac6613eb01c16e733d6aa2681931ca5dbc91",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "beec9ec8c274ca0a2b7dfe887d4ff26ce55dde852aca5ce72ea0dd00553499c7"
    },
    "verdict": "pass"
  },
  {
    "id": "paired-graph",
    "attempt": 4,
    "revision": "aaa454db50f + working tree",
    "digest": "7d05c1a4ab97b2f96b9493bc19d499214ccd01e1bdd4b004f594d19129cb5e18",
    "resolution": "Re-verified paired projection and variant behavior after reconciling prior-attempt required evidence; no projection regression.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test) after the prior-attempt reconciliation correction, preserving default-owner restriction, windows-race coverage, structural full projection with diagnostic closure, and incomplete fallback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "57561cdadeecb8f24d787b957bb689eae4fb780373278462e51c17f0392594a8"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 4,
    "revision": "aaa454db50f + working tree",
    "digest": "7d05c1a4ab97b2f96b9493bc19d499214ccd01e1bdd4b004f594d19129cb5e18",
    "resolution": "Re-verified recovered misses, retained failures and incomplete history after requiring full prior-attempt evidence; trustworthy misses remain distinct.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test) after the prior-attempt reconciliation correction; recovered misses remain exposed and retained failures stay separate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "47cf7bdb5436dcbdbac384cdfd7cecd6dd7bc0f13ac926fc18ce94c134d184c3"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 4,
    "revision": "aaa454db50f + working tree",
    "digest": "7d05c1a4ab97b2f96b9493bc19d499214ccd01e1bdd4b004f594d19129cb5e18",
    "resolution": "Addressed remaining AC2/3 review blocker: all executed prior attempts now require complete jobs, required artifacts, gate/run conclusions and failure evidence; partial/contradictory attempts are rejected, abnormal jobs no longer excuse failed gates, trustworthy failures remain, and verified zero-job action_required holds remain accepted.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests). Added focused regressions for clean full prior history control, prior gate failure without underlying failures, prior missing shard archive, prior gate failure with cancelled shard job, partial one-shard prior attempt, explicit empty verified no-job hold, plus all earlier stream/metadata/selection cases. Independent history reproducer passed with full control True and gate_failure/missing_prior_shard/cancelled_shard/unrelated rejected with gaps; adjacent reproducer also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "6f558b014943edd0908447bb22c65955a60e8e506f71f798d50b4d050054dd03",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "0df0ea217c7c336fa2fc714ac5c0bda459f9549d9e65a8e7d178ce43797f4896",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "10f60051941b4058acb2c8ffaa4addc840178e631964016b97e16342eb3cb66b"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 4,
    "revision": "aaa454db50f + working tree",
    "digest": "7d05c1a4ab97b2f96b9493bc19d499214ccd01e1bdd4b004f594d19129cb5e18",
    "resolution": "Refreshed both verified historical replays and the missing-archive negative fixture after prior-attempt reconciliation; verified no-job attempt 1 of run 50331437165 remains accepted and historical reports remain complete where expected.",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 (PR 5959) and 50331437165 (PR 5996 attempt 2 with verified no-job action_required attempt 1) were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 14 graph calls and measured about 60.6/51.2 s wall, 50.2/46.0 s total CPU, 202/210 MB combined process-group peak RSS (5723/4870 samples), 427/435 MB input bytes. Missing-archive negative fixture returned complete=false, eligible=false with one missing-archive gap and one unavailable input; independent history_check reproducer passed in isolated scripts with Go 1.26.0.",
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
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "2e3dc9c86d53a0e63e90e6375e6ecbb2d5e9f78b7c1b7526285b9247da1b3696",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "62f1dd1a0a3d47b80fe6054eaaa5d06c8e4227a649ccb521db2f8283cebd1c31",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "fccdd81d01b112925f1ab1ff90508eee492e28ec8d13702a26097be1d563f29e",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "d5db888885924847be21f861ddabc09985d8291147328749a67f285e19ecaf36",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "b35a48e62b5a86c31c12268388a733af9a136cf8f2c3b5fa7b6f754adf67202c",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "5e0245885b966771aedeca6c7263d333b63087d7ed1a7e81de89ce3401edd214",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "7ca9d017eabdceb2a16923c8a744fcc425d0020b78a3c0c417d62b8ad49dc829"
    },
    "verdict": "pass"
  },
  {
    "id": "paired-graph",
    "attempt": 5,
    "revision": "c052b78a537 + working tree",
    "digest": "8002799943567d6ea40ccc985d5dfe90271bdc259ae67f9e1067e8334c289ebe",
    "resolution": "Addressed parent review findings: require changed-file ownership independently in both base and merge revisions across applicable variants, check generated status on both sides, and preserve legitimate platform-only/variant-only cases.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test). Added both-direction regressions for darwin-only base/merge ownership and generated base/merge status; both now retain full coverage with unowned-input or generated-change reasons, while windows-only and race-only legitimate variants still project selected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "d068fc4986a56bc6b5f2efbe7b36efeae675c5a4017e6993a16feffe43d31422"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 5,
    "revision": "c052b78a537 + working tree",
    "digest": "8002799943567d6ea40ccc985d5dfe90271bdc259ae67f9e1067e8334c289ebe",
    "resolution": "Re-verified recovered misses, retained failures and incomplete/stale/ambiguous histories after the ownership/generated correction.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test); recovered misses and retained failures remain distinct and incomplete histories stay ineligible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "8224afd6c05ff7d8e59bb52c15bde7de5f395cfde0a7961428adcb2addfc8ee8"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 5,
    "revision": "c052b78a537 + working tree",
    "digest": "8002799943567d6ea40ccc985d5dfe90271bdc259ae67f9e1067e8334c289ebe",
    "resolution": "Re-verified full inventory, prior-attempt evidence, sidebar and malformed-selection regressions after the ownership/generated correction.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests).",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "dc1a74f96345d84b8f4c7263a31214732f03d156e45642de143fc59cd1412605",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "59b24597e178dd56e5ac41baaf27d0ea36201430e66e6b4aea915a01715e55f8",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "38c98d4c7c3f9312b0df5aca77bec3af884fb6214e289883ecead0f23bfb4aea"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 5,
    "revision": "c052b78a537 + working tree",
    "digest": "8002799943567d6ea40ccc985d5dfe90271bdc259ae67f9e1067e8334c289ebe",
    "resolution": "Rechecked both verified historical replays and the missing-archive negative fixture after the ownership/generated correction; affected replay evidence remains complete where expected.",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 and 50331437165 were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 14 graph calls and measured about 44.0/42.9 s wall, 43.8/43.6 s total CPU, 201/202 MB combined process-group peak RSS (4169/4094 samples), 427/435 MB input bytes. Missing-archive negative fixture returned complete=false, eligible=false with one missing-archive gap and one unavailable input.",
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
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "3b0def161987ddbc57ab4fccab509c3eb4f5d529cd2c4b4dcf6ea15ecae14d54",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "cb47644568c5fcf62bf7abcc6dbdc48f4cbb7c4687bc75667bdcfd1b04d38df5",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "b7eba323d1b75c565f7f949573dfa66338e008a4e4a097e2f04768105597c2c3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "d5db888885924847be21f861ddabc09985d8291147328749a67f285e19ecaf36",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "6810485429413442c6bd60827d89ac7b0d93fbd08333b1902673f2619406ab21",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "6b2d0048809bd8ecffaea8514293338d2d1499a1a4736fe50fd6a9577ab9745c",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "14e9169ff9088178d7624b64cbf674472202d31994292c3da0edd80665a0ab29"
    },
    "verdict": "pass"
  },
  {
    "id": "paired-graph",
    "attempt": 6,
    "revision": "49804bb5de2 + working tree",
    "digest": "faad50f337055350f0e4716c8b935cf79fdd14a49ac987c2e12827708d87148a",
    "resolution": "Addressed renewed review finding: stream the complete Go preamble before the package clause for generated detection, retain full coverage on indeterminate or truncated reads, and cover long-preamble generated transitions in both directions.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_paired_graph -v passed (1 test). Added base-generated and merge-generated regressions with a 9000-byte license preamble before the marker (past the old 8192-byte cap); both retain full coverage with generated-change and revisions base/merge, while legitimate windows-only and race-only variants still project selected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-paired-graph.txt": "d30445c64e7466021ea97fc34e4df0e2e0401426676bd05afbd47705d445c8e7"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-miss",
    "attempt": 6,
    "revision": "49804bb5de2 + working tree",
    "digest": "faad50f337055350f0e4716c8b935cf79fdd14a49ac987c2e12827708d87148a",
    "resolution": "Re-verified recovered misses, retained failures and incomplete/stale/ambiguous histories after the streaming generated-status correction.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_recovered_miss -v passed (1 test); recovered misses and retained failures remain distinct and incomplete histories stay ineligible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-recovered-miss.txt": "0f6ae80d1a385b34b3b420f12d8a50a02c9a48c61f9411ca2caa28edcbb925dc"
    },
    "verdict": "pass"
  },
  {
    "id": "full-inventory",
    "attempt": 6,
    "revision": "49804bb5de2 + working tree",
    "digest": "faad50f337055350f0e4716c8b935cf79fdd14a49ac987c2e12827708d87148a",
    "resolution": "Re-verified full inventory, prior-attempt evidence, sidebar and malformed-selection regressions after the streaming generated-status correction.",
    "observed": "python3 scripts/go-package-impact_test.py -k test_full_inventory -v passed (1 test) and python3 .github/scripts/ci-dependencies_test.py -v passed (2 tests); full suite passed (3 tests).",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-full-inventory.txt": "499f35b8febf5d81ee042eb4dc1024842c17c4b390107bc0180092afdca24c4a",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/ci-dependencies.txt": "da55aca1d4ddc040fd06645ef5517334851601fcb161ecf71e926a4128cc53fd",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/evidence/test-all.txt": "908ae7fc4ecd38f5ce7e983a6b3058a13c9262c7ca88936464bcec646d7adf96"
    },
    "verdict": "pass"
  },
  {
    "id": "historical-replay",
    "attempt": 6,
    "revision": "49804bb5de2 + working tree",
    "digest": "faad50f337055350f0e4716c8b935cf79fdd14a49ac987c2e12827708d87148a",
    "resolution": "Refreshed both verified historical replays and the missing-archive negative fixture after the streaming generated-status correction; affected evidence remains complete where expected.",
    "observed": "Replayed both verified private samples offline with python3 scripts/go-package-impact.py. Run 49837532060 and 50331437165 were complete and eligible with zero gaps, misses or retained failures; proposed 230/470 and 166/471 ordinary packages, reconciled all 4 ordinary streams, 3 normal and 3 PostgreSQL SQLite cohorts, and 27 workflow job expectations including the justified sidebar skip. Each used 14 graph calls and measured about 139.2/38.0 s wall time, 53.5/40.3 s total CPU, 169/209 MB combined process-group peak RSS (12791/3623 samples), 427/435 MB input bytes. Missing-archive negative fixture returned complete=false, eligible=false with one missing-archive gap and one unavailable input.",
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
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/report.json": "d6c9f058110511606da1ea4a1c9679c548894a1066e4e7a6fda0bf7e4a6957ee",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/manifest.json": "214885cacce7902aab05ff83e19ed48741be83dc5fd391b532d54ef19c80deea",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/49837532060/resources.txt": "6f828cbbcf7e49c41643ab1de49660bb77b39827d7ebc80e44fd4d6f8815efc7",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/report.json": "b1d938150228002b8a574e7c603582955cc029b783b2922cf3141f85f35e296e",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/manifest.json": "d5db888885924847be21f861ddabc09985d8291147328749a67f285e19ecaf36",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/50331437165/resources.txt": "471d63a4cc9ee67bc70acc4d868c4fd1625c036f8a49b33c38cb1050f8834468",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/report.json": "303c429601f7be97c4e816e1fc3dfa4b77bf94edd29eb342cffc018b4664fc6e",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/manifest.json": "226ce81a335097cf1029a0918f5067366ba4bdc3248c4049b04248d2ef297be3",
      "/root/.cache/kdev-control/runs/go-package-impact-a5/inputs/negative-49837532060/resources.txt": "dda9fe8b9d2aa02295c35f18552dfb7d5589bf200038e0c99bac9df03eb18c75"
    },
    "verdict": "pass"
  }
]
```
