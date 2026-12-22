---
id: "02-index"
specification_version: 1
title: "Publish and measure the observational index"
status: done
wave: 2
depends_on: ["01-collect"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001
acceptance_criteria:
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.3
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.5
system_design:
  - ../../specs/platform/system-design/playwright-source-coverage.md
---

# Publish and measure the observational index

## Summary

Merge existing normal and container shard evidence in the report job. Document local reproduction and index interpretation.

## In scope

Transport v1 records, verify eligibility, bound optional work and publish an attempt-specific candidate. Add local diagnostic readback that never grants trust. Document in VERIFICATION.md and the E2E README.

## Out of scope

No selection, promotion, new jobs, altered matrices or backend coverage. No product UI or viewport changes.

## Acceptance

- Reconcile native and shard identities before emitting deterministic postings.
- Reject invalid lineage and preserve every mandatory outcome even on observation failure.
- Measure the paired journeys and explain gaps and hosted unknowns.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/download-e2e-blobs.py",
    ".github/scripts/download-e2e-blobs_test.py",
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    ".github/workflows/e2e-tests.yml",
    ".gitignore",
    "VERIFICATION.md",
    "apps/pnpm-lock.yaml",
    "apps/web/e2e/README.md",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/fixtures/kubernetes-test-base.ts",
    "apps/web/e2e/fixtures/remote-docker-test-base.ts",
    "apps/web/e2e/fixtures/source-coverage.ts",
    "apps/web/e2e/fixtures/ssh-test-base.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/storage-maintenance.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/scripts/e2e-timings.ts",
    "apps/web/e2e/scripts/host-build.py",
    "apps/web/e2e/scripts/native-catalog-reporter.ts",
    "apps/web/e2e/scripts/native-catalog.test.ts",
    "apps/web/e2e/scripts/native-catalog.ts",
    "apps/web/e2e/scripts/plan-shards.test.ts",
    "apps/web/e2e/scripts/plan-shards.ts",
    "apps/web/e2e/scripts/planned-processes.test.ts",
    "apps/web/e2e/scripts/planned-processes.ts",
    "apps/web/e2e/scripts/planned-subshards.ts",
    "apps/web/e2e/scripts/retry-summary.test.ts",
    "apps/web/e2e/scripts/retry-summary.ts",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/scripts/run-planned-shard.ts",
    "apps/web/e2e/scripts/source-coverage-format.ts",
    "apps/web/e2e/scripts/source-coverage.test.ts",
    "apps/web/e2e/scripts/source-index.test.ts",
    "apps/web/e2e/scripts/source-index.ts",
    "apps/web/e2e/scripts/source-map.test.ts",
    "apps/web/e2e/scripts/source-map.ts",
    "apps/web/e2e/tests/plugins/sidebar-plugin-write-ordering.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/system/storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/task/task-create-workflow-step-previews.spec.ts",
    "apps/web/e2e/tests/task/workflow-step-previews-helpers.ts",
    "apps/web/package.json",
    "apps/web/scripts/build-e2e.mjs",
    "apps/web/vite.config.ts"
  ],
  "scenarios": [
    {
      "id": "lineage",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.3",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4"
      ],
      "owner": "02-index",
      "setup": "Two cohorts, repeated titles across projects, failed retry then pass, skip and first-pass control",
      "action": "Replay shuffled ZIPs and sidecars, then duplicate a retry, drop a partition, swap producer, build or source and inject oversized data",
      "expected": "Stable exact postings only for eligible controls. Missing attempts are unknown. Invalid provenance cannot publish",
      "check": "source-index.test.ts lineage, compare canonical JSON, unknown reasons and byte limits",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "gates",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.3",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4"
      ],
      "owner": "02-index",
      "setup": "Full main, draft, ready, merge group, dispatch and selected workflow fixtures",
      "action": "Exercise eligibility with successful jobs, failed mandatory evidence, failed collection and cancellation",
      "expected": "Only trusted full success can publish a candidate. Required failures persist and observer faults do not change gate results",
      "check": "test_coverage_gates and existing workflow, downloader and CI gate contracts",
      "surfaces": []
    },
    {
      "id": "paired",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.5"
      ],
      "owner": "02-index",
      "setup": "One mapped host build and empty private output per invocation",
      "action": "Run storage, two-tab sidebar reloads and workflow previews off and on, then mobile storage. Read back attempt data and compare feature sets",
      "expected": "Original cases pass unchanged. Distinct projects, positive mapped hits, startup, shared overlap, unknowns, time and bytes are reported",
      "check": "Managed command block below and local source-index readback, compare counts against runner summary",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

A stale shard can look complete after retry grouping. Substitute a prior attempt with matching test counts and require rejection before publication. Retain exact expected versus actual postings and negative verdicts. Include
a case with repeated JSONL beside the ZIP. Inspect workflow conditions and
unchanged job names, deadlines, permissions, workers and retries.

```bash
set -e
python3 -c 'import yaml; yaml.safe_load(open(".github/workflows/e2e-tests.yml"))'
python3 .github/scripts/e2e-tests-workflow-contract_test.py
python3 .github/scripts/download-e2e-blobs_test.py
python3 .github/scripts/ci-gates_test.py
(cd apps/web && pnpm exec vitest run e2e/scripts/{source-index,planned-processes,native-catalog,plan-shards,retry-summary}.test.ts)
export KANDEV_E2E_SOURCE_MAPS=1
sample=$(mktemp -d)
for mode in 0 1; do
  time E2E_SOURCE_COVERAGE=$mode E2E_SOURCE_OUTPUT="$sample/$mode" scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/system/storage-analysis-bars.spec.ts tests/task/task-create-workflow-step-previews.spec.ts tests/plugins/sidebar-plugin-write-ordering.spec.ts -- --grep "Storage analysis bars|loads every workflow preview|concurrent overwrite transfers"
done
E2E_SOURCE_COVERAGE=1 E2E_SOURCE_OUTPUT="$sample/mobile" scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/system/mobile-storage-analysis-bars.spec.ts
(cd apps/web && pnpm exec tsx e2e/scripts/source-index.ts --local "$sample")
git diff --check
```

For concurrent overwrite, instrument the second page before goto and flush before close.
Check two page identities, both reloads and pre-reload hits in private diagnostics.
Do not change any original assertion. Confirm the three intended desktop flows
actually ran in both samples. Separate build and setup from test duration. Record matching build hashes,
case IDs, attempt statuses, wall and profiler milliseconds, absolute and
relative paired test-time delta, output bytes per stage, mapped fraction
and overlap per design. Report sample size and order effects. Do not compare
cold build time with warm reuse. Inspect at least one original feature path
per desktop flow and quantify common versus distinct hits even if separation
is poor. Run local readback through the same compactor as CI. Verify disabled
output is absent. Preserve sanitized reports and label missing hosted values.

## Files likely touched

- `.github/workflows/e2e-tests.yml`
- `.github/scripts/e2e-tests-workflow-contract_test.py`
- `.github/scripts/download-e2e-blobs.py`
- `.github/scripts/download-e2e-blobs_test.py`
- `.github/scripts/ci-gates_test.py`
- `VERIFICATION.md`
- `apps/web/e2e/README.md`
- `apps/web/e2e/scripts/source-index.ts`
- `apps/web/e2e/scripts/source-index.test.ts`
- `apps/web/e2e/scripts/planned-processes.ts`
- `apps/web/e2e/scripts/planned-processes.test.ts`
- `apps/web/e2e/scripts/planned-subshards.ts`
- `apps/web/e2e/scripts/run-planned-shard.ts`
- `apps/web/e2e/scripts/native-catalog.ts`
- `apps/web/e2e/scripts/native-catalog.test.ts`
- `apps/web/e2e/scripts/native-catalog-reporter.ts`
- `apps/web/e2e/scripts/e2e-timings.ts`
- `apps/web/e2e/scripts/retry-summary.ts`
- `apps/web/e2e/scripts/retry-summary.test.ts`
- `apps/web/e2e/scripts/plan-shards.ts`
- `apps/web/e2e/scripts/plan-shards.test.ts`
- `apps/web/e2e/scripts/run-e2e.sh`
- `apps/web/e2e/scripts/host-build.py`
- `apps/web/e2e/tests/system/storage-analysis-bars.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-analysis-bars.spec.ts`
- `apps/web/e2e/tests/task/task-create-workflow-step-previews.spec.ts`
- `apps/web/e2e/tests/task/workflow-step-previews-helpers.ts`
- `apps/web/e2e/helpers/storage-maintenance.ts`

## Dependencies

01-collect supplies the mapped attempt format and local controls.

## Risks

A stale shard can look complete after retry grouping. Substitute a prior attempt with matching test counts and require rejection before publication.

## Parallelism

sequential

## Inputs

Use the linked design and the source and fixture inventory above. Reconcile
actual paths before collecting evidence. Keep private logs outside Git and
record commands, revision, dirty inputs, first failures and sanitized proof.

## Results

Implemented and verified on 2026-12-21.

- `source-index.test.ts` (`lineage`): verified deterministic canonical JSON across shuffled ZIP/sidecar inputs; only complete first-try passes produce primary startup/post-load/loaded postings; failed retry then pass, skip and missing records stay identifiable unknowns; missing records produce partial state; duplicate retries, dropped partitions, swapped producer/build/revision/source, oversized metadata and ineligible events/gates reject publication; attempt overflow becomes a bounded unknown record without truncating valid data.
- `planned-processes.test.ts`: verified child cohort/shard/partition/attempt propagation into private scratch, atomic compaction into one optional `coverage-{cohort}-{shard}-metadata.json`, and scratch removal after child exit. `download-e2e-blobs_test.py` preserves coverage sidecars beside ZIPs.
- Workflow contracts (`test_coverage_gates`, `ci-gates_test.py`, `download-e2e-blobs_test.py`, existing workflow contracts): 29 + 7 + 8 tests passed. Opt-in is restricted to full main pushes; build/shard verification disables observation on mismatch without failing tests; the optional report step runs after required evidence/comparison with `continue-on-error`; candidate artifact is attempt-qualified with 7-day retention; failed/cancelled evidence and observer faults do not flip required gates.
- Targeted Vitest batch: 8 files / 82 tests passed (`source-map`, `source-coverage`, `source-index`, `planned-processes`, `native-catalog`, `plan-shards`, `retry-summary`, `e2e-timings`). Typecheck and targeted Oxlint passed.
- Paired local measurement on one mapped build (`KANDEV_E2E_SOURCE_MAPS=1`; lookup 527492 bytes):
  - disabled run: 4 passed in 20.8s test time, output directory absent.
  - enabled desktop: 4 passed in 29.2s (+8.4s, +40.4% for this single sample; disabled ran first); 4/4 complete attempts, 1 page each, 4484 distinct source paths, collected 25644 ms, profiler 9437 ms, attempt bytes 590783, compacted metadata bytes 591158, mapped 12656879 / total 30340775 = 41.72%.
  - enabled mobile: 3 passed in 14.9s; 3/3 complete attempts, 4432 source paths, collected 12384 ms, profiler 4562 ms, attempt bytes 461580, compacted metadata 461954, mapped 8946799 / total 19979622 = 44.78%.
  - original feature paths observed: desktop storage `apps/web/components/settings/system/storage/storage-overview-resources.ts` post-load positive; workflow previews `apps/web/hooks/use-workflow-option-previews.ts` post-load positive; sidebar `apps/web/components/app-sidebar/app-sidebar.tsx` post-load positive.
  - local readback was labeled untrusted; desktop/mobile feature overlap was intersection 4432, difference 52, Jaccard 0.988403 (high overlap, weak separation reported honestly). Sample size is one per mode; order effects exist.
  - hosted wall time, artifact transfer costs and whole-catalog completeness remain unmeasured until a hosted full-main observation. Local sanitized evidence is retained under `/tmp/opencode/source-sample-final` and `/tmp/opencode/local-index-final.json`.
- Documentation updated in `VERIFICATION.md` and `apps/web/e2e/README.md`. Publication remains deferred to the assigned PR phase.


```json
[
  {
    "id": "lineage",
    "attempt": 1,
    "observed": "source-index.test.ts lineage passed; canonical JSON stable across shuffled inputs and invalid lineage rejected",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "2238a3f07e9020ce10f5baeef7cc7658c4c22d1a39724f6f029aaf007cd99979",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-index.test.ts",
      "apps/web/e2e/scripts/source-index.ts",
      "apps/web/e2e/scripts/planned-processes.test.ts"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-index.test.ts": "9132b19b7c600f7d6c02fa82265fc6e40fe4bc2354a3988692b6a1db98fc7342",
      "apps/web/e2e/scripts/source-index.ts": "e92c5ff723f99bc4c628e9321634f8a6b3c457ec946c01faf324fb7f503471e2",
      "apps/web/e2e/scripts/planned-processes.test.ts": "bd8ec2ec23d46578d0664f626a12e34e9eddffd5fcd0ba8441acb514d294634b"
    }
  },
  {
    "id": "gates",
    "attempt": 1,
    "observed": "test_coverage_gates, ci-gates_test.py and download-e2e-blobs_test.py passed; only full main opt-in and observer faults preserve gates",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "2238a3f07e9020ce10f5baeef7cc7658c4c22d1a39724f6f029aaf007cd99979",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      ".github/scripts/e2e-tests-workflow-contract_test.py",
      ".github/workflows/e2e-tests.yml",
      ".github/scripts/ci-gates_test.py",
      ".github/scripts/download-e2e-blobs_test.py"
    ],
    "sha256": {
      ".github/scripts/e2e-tests-workflow-contract_test.py": "c53a646763b9dcc445131392f174ddcb5f4f900695b9fe0c3cc33fe5963b3eb5",
      ".github/workflows/e2e-tests.yml": "56bec52f5ccd6647ab9dce9c76df5964e8936ac54a9342a78440752c200473fc",
      ".github/scripts/ci-gates_test.py": "d784ea49888fb9b4f058355c6a7539178a1fe72b0f1a881887c201181ebaf820",
      ".github/scripts/download-e2e-blobs_test.py": "11434279365990bda61b4c07fc88ee54288bf5f3b40cc9405157b73d4ce63e7a"
    }
  },
  {
    "id": "paired",
    "attempt": 1,
    "observed": "paired local runs passed disabled 4 (20.8s), enabled desktop 4 (29.2s, 4/4 complete) and mobile 3 (14.9s, 3/3 complete); local readback untrusted with overlap 0.988403",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "2238a3f07e9020ce10f5baeef7cc7658c4c22d1a39724f6f029aaf007cd99979",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "/root/.cache/kdev-control/runs/playwright-source-coverage/evidence-summary.md",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/local-index-final.json",
      "apps/web/e2e/README.md",
      "VERIFICATION.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/playwright-source-coverage/evidence-summary.md": "2b8b013033fb8891e165c41d69dcf43d0116764ed90aec762a6ec6ca1d75c61c",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/local-index-final.json": "7242475b06ca546816714ba0d7677b3764db3e0fcbad24ed2a40bdf00e5b3011",
      "apps/web/e2e/README.md": "ab95481592eae5cfa21152e0b0059e9f9c9164a337daad850c31204e905f9cab",
      "VERIFICATION.md": "5d90486ff4037be94c5e4f3a3766e5830fc261aaac81da1ffdb7d3a72ddbb4b8"
    }
  }
]
```
