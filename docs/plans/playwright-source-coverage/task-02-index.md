---
id: "02-index"
specification_version: 1
title: "Pause automatic profiling and index publication"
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
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.6
system_design:
  - ../../specs/platform/system-design/playwright-source-coverage.md
---

# Pause automatic profiling and index publication

## Summary

Pause automatic runtime profiling and source-index work on every CI event. Keep local profiling available.

## In scope

Update test_coverage_gates first and confirm failure against the current workflow. Apply the shared off value and guard both optional steps as designed. Retain trust checks and existing lookup handling. Document the pause and local opt-in in VERIFICATION.md and the E2E README.

## Out of scope

No selection, promotion, new jobs, altered matrices or backend coverage. No product UI or viewport changes.

## Acceptance

- Neither cohort profiles or compacts coverage. Even successful full main skips index processing and upload.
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
    ".github/scripts/verify-source-map-lookup.mjs",
    ".github/scripts/verify-source-map-lookup.test.mjs",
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
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.6"
      ],
      "owner": "02-index",
      "setup": "Full main, draft, ready, merge group, dispatch and selected workflow fixtures",
      "action": "Check effective workflow, job and step values for both cohorts. Exercise successful main with a valid lookup and stale candidate, failed mandatory evidence and cancellation",
      "expected": "Maps remain main-only. No profiler, scratch, coverage sidecar, index command or upload. Required outcomes, including failures, are unchanged",
      "check": "test_coverage_gates and existing workflow, downloader and CI gate contracts",
      "surfaces": []
    },
    {
      "id": "paired",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.5",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.6"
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

A valid lookup can be mistaken for runtime opt-in. Assert both report guards independently, including with stale output. Substitute a prior attempt with matching test counts and require rejection before publication. Retain exact expected versus actual postings and negative verdicts. Include
a case with repeated JSONL beside the ZIP. Inspect workflow conditions and
unchanged job names, deadlines, permissions, workers and retries.

```bash
set -e
python3 -c 'import yaml; yaml.safe_load(open(".github/workflows/e2e-tests.yml"))'
python3 .github/scripts/e2e-tests-workflow-contract_test.py
node --test .github/scripts/verify-source-map-lookup.test.mjs
python3 .github/scripts/download-e2e-blobs_test.py
python3 .github/scripts/ci-gates_test.py
(cd apps/web && pnpm exec vitest run e2e/scripts/{source-index,planned-processes,native-catalog,plan-shards,retry-summary}.test.ts)
export KANDEV_E2E_SOURCE_MAPS=1
sample=$(mktemp -d)
E2E_SOURCE_COVERAGE=0 pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/system/storage-analysis-bars.spec.ts -- --list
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
and overlap per design. Report sample size and order effects. Prime the managed receipt before timing and confirm all compared samples reuse the same artifact. Inspect at least one original feature path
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

A valid lookup can be mistaken for runtime opt-in. Assert both report guards independently, including with stale output. Substitute a prior attempt with matching test counts and require rejection before publication.

## Parallelism

sequential

## Inputs

Use the linked design and the source and fixture inventory above. Reconcile
actual paths before collecting evidence. Keep private logs outside Git and
record commands, revision, dirty inputs, first failures and sanitized proof.

## Results

Correction verified locally on 2026-12-22. The original delivery evidence below is historical.

Implemented and verified on 2026-12-21; review correction pass verified on 2026-12-22.

- Follow-up lifecycle pass closed the two missed-lifecycle P1 cases and impossible zero-page records: built-in Playwright page and cross-context `browser.newContext` lifecycles are armed before navigation and flushed before close, API-only tests create no browser and remain zero-page zero-execution valid, and `counts.pages=0` with positive counts, sources or postings is rejected in both attempt and compact shard schemas. Real Chromium rechecks: cross-step built-in page complete pages=1 total=5,431,194 mapped=1,738,489 sources=3,518; plugin cross-context complete pages=2 total=11,368,006 mapped=4,784,430 sources=4,484; API-only complete pages=0 total=0 sources=0; original sidebar two-page and desktop/mobile flows complete.
- Review correction pass closed all six blockers: report budget uses workflow seconds with a 2-minute step timeout and internal deadline, removes stale output and gates a non-fatal upload on fresh successful output; shard metadata uses a path dictionary plus adaptive compressed postings (base64 bitset/run encoding), binds each partition to its ZIP SHA-256 and caps overlap comparisons at 24 journeys (276 pairs) per project; the collector registers contexts before arming, awaits explicit new pages, flushes every page, revalidates script IDs on reload and bounds detach; missing maps are only exempt for proven empty facade or virtual chunks; traversal/attempt/count/lineage/ZIP-digest validation and explicit expected skips are enforced; scratch failures disable only coverage, fixture work has independent timeouts and ordinary builds remove stale lookups; local readback reports per-project and per-journey loaded/post-load overlap after removing common startup with null zero-denominator results.
- Full-catalog replay probe (`5832` synthetic catalog cases: `28` normal shards x `202` plus `176` containers cases, `4484` tracked source paths): every shard compacted under the `8 MiB` bound (max raw attempts `29,838,095` bytes, max compacted metadata `5,885,663` bytes), total metadata `169,958,374` bytes, compactor elapsed `~43.8s`; final index `7,922,865` bytes under the `16 MiB` bound with state `complete`, `5832/5832` eligible, build elapsed `~22.5s`, overlap sampled `24/5656` chromium and `24/176` containers journeys (`276` pairs each).
- `source-index.test.ts` (`lineage`): verified deterministic canonical JSON across shuffled ZIP/sidecar inputs; only complete first-try passes produce primary startup/post-load postings; failed retry then pass, explicit expected skips without envelopes and missing records stay identifiable unknowns; missing passing records produce partial state while expected skips keep complete; duplicate retries, dropped partitions, swapped producer/attempt/build/revision/source, ZIP digest swaps, invented tracked paths, inconsistent counts/postings, oversized metadata and ineligible events/gates reject publication; the test fixture writes a self-contained stored ZIP without depending on the container's external `zip` utility; CLI publication consumes workflow seconds-form start time, removes stale output and rejects PR or low-budget runs; attempt overflow becomes a bounded unknown record without truncating valid data; 202 large attempts compact under the shard bound; local readback reports per-journey overlap and unknown empty unions.
- `planned-processes.test.ts`: verified child cohort/shard/partition/attempt propagation into private scratch, ZIP SHA-256 stored in partition metadata, atomic compaction into one optional `coverage-{cohort}-{shard}-metadata.json`, scratch removal after child exit, and injected scratch allocation, partition directory and cleanup failures leaving test launch and shard exits unchanged. `download-e2e-blobs_test.py` preserves coverage sidecars beside ZIPs.
- Workflow contracts (`test_coverage_gates`, `ci-gates_test.py`, `download-e2e-blobs_test.py`, existing workflow contracts): 29 + 7 + 8 tests passed; shared lookup verifier: 5 Node tests passed. Opt-in is restricted to full main pushes; one tested verifier checks build/shard producer identity, revision, digest, bytes and raw-map absence and disables observation on mismatch without failing tests; the optional report step runs after required evidence/comparison with a 2-minute timeout and `continue-on-error`, removes stale output and gates upload on success and a fresh file; upload is `continue-on-error`; candidate artifact is attempt-qualified with 7-day retention; failed/cancelled evidence and observer faults do not flip required gates.
- Targeted Vitest batch: 8 files / 97 tests passed (`source-map`, `source-coverage`, `source-index`, `planned-processes`, `native-catalog`, `plan-shards`, `retry-summary`, `e2e-timings`). Typecheck and targeted Oxlint passed. Mapped build: 620 assets, 4917 paths, 527492-byte lookup, 0 raw maps; ordinary rebuild removed stale lookup and `host-build.py` receipt verified.
- Paired local measurement on one mapped build (`KANDEV_E2E_SOURCE_MAPS=1`; lookup 527492 bytes):
  - disabled run: 4 passed in 16.9s test time, output directory absent.
  - enabled desktop: 4 passed in 34.0s (+17.1s, +101.2% for this single sample; disabled ran first); 4/4 complete attempts, pages per attempt 1/1/2/1 (5 total; sidebar second tab), 4484 distinct source paths, collected 30521 ms, profiler 12970 ms, attempt bytes 590796, compacted metadata 361115 bytes (path dictionary plus postings), mapped 12695630 / total 30379342 = 41.79%.
  - enabled mobile: 3 passed in 13.8s; 3/3 complete attempts, pages 3, 4432 source paths, collected 11369 ms, profiler 3826 ms, attempt bytes 461579, compacted metadata 326496 bytes, mapped 8946799 / total 19979657 = 44.78%.
  - original feature paths observed: desktop storage `apps/web/components/settings/system/storage/storage-overview-resources.ts` post-load positive; workflow previews `apps/web/hooks/use-workflow-option-previews.ts` post-load positive; sidebar `apps/web/components/app-sidebar/app-sidebar.tsx` post-load positive; mobile storage post-load positive.
  - real Chromium reload probe: a temporary spec opened the workflow preview before navigating away and reloading; its complete attempt recorded `apps/web/hooks/use-workflow-option-previews.ts` as startup 0, post-load 1909, loaded 2210, proving pre-reload/post-navigation hits survive document destruction.
  - local readback remained untrusted and now reports per-project/per-journey sets after removing common startup: desktop chromium 4 journeys / 6 pairs, common startup 1865, loaded Jaccard 0.815769, post-load Jaccard 0.411911; mobile-chrome 3 journeys / 3 pairs, common startup 1875, loaded Jaccard 1.0, post-load Jaccard 0.996516; desktop storage-vs-workflow pair post-load Jaccard 0.013382 (loaded 0.631539). Sample size is one per mode; order effects exist.
  - hosted wall time, artifact transfer costs and whole-catalog completeness remain unmeasured until a hosted full-main observation. Local sanitized evidence is retained under `/tmp/opencode/source-sample-fix3`, `/tmp/opencode/local-readback-final3.json`, `/tmp/opencode/extra-fix` and `/root/.cache/kdev-control/runs/playwright-source-coverage/followup-*`.
- Documentation updated in `VERIFICATION.md` and `apps/web/e2e/README.md`. Publication remains deferred to the assigned PR phase.


```json
[
  {
    "id": "lineage",
    "attempt": 1,
    "observed": "source-index.test.ts lineage passed; deterministic canonical JSON, lineage/count/source/ZIP-digest validation, expected skips, seconds budget, zero-page positive-execution rejection, self-contained ZIP fixture and bounded compaction verified; 5832-case replay index 7922865 bytes and max shard 5885663 bytes",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "9af23498fc5ac586a570975449afd0bc99e53fc26373b1cc371d4a28cb6a34d6",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-index.test.ts",
      "apps/web/e2e/scripts/source-index.ts",
      "apps/web/e2e/scripts/source-coverage-format.ts",
      "apps/web/e2e/scripts/planned-processes.ts",
      "apps/web/e2e/scripts/planned-processes.test.ts",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-full-catalog.log"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-index.test.ts": "05dd643949aeddf4d85e9642ef9acf154e65d74851f0b7350ee74bea904bd267",
      "apps/web/e2e/scripts/source-index.ts": "d0f995e14474563db5216c4d078a4de2a750997ae4e191542977e256753c155c",
      "apps/web/e2e/scripts/source-coverage-format.ts": "018b43bc21515737990c166c954b5146794fbc26baa445035bed29adbf9984d9",
      "apps/web/e2e/scripts/planned-processes.ts": "a66510a123a6b0d463e0806da60cffea8bdc4a054cf1e93553e2f8d6678533f0",
      "apps/web/e2e/scripts/planned-processes.test.ts": "6dd0b24b89eb296f6d53f670f7e7e8617d9643c679e8c16ddef665585949b467",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-full-catalog.log": "6a3203741545e7696eb4df5b98447c64dafa21b61e8467b73e2c6fd6d9fe0c8e"
    }
  },
  {
    "id": "gates",
    "attempt": 1,
    "observed": "test_coverage_gates, shared lookup verifier, ci-gates_test.py and download-e2e-blobs_test.py passed; full-main opt-in, stale-output removal, success-gated nonfatal upload and timeout/deadline preserved",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "9af23498fc5ac586a570975449afd0bc99e53fc26373b1cc371d4a28cb6a34d6",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      ".github/scripts/e2e-tests-workflow-contract_test.py",
      ".github/scripts/verify-source-map-lookup.mjs",
      ".github/scripts/verify-source-map-lookup.test.mjs",
      ".github/workflows/e2e-tests.yml",
      ".github/scripts/ci-gates_test.py",
      ".github/scripts/download-e2e-blobs_test.py"
    ],
    "sha256": {
      ".github/scripts/e2e-tests-workflow-contract_test.py": "bb048515547f33a825bcfcce9f75b6e18ef9c2ac3047458b43d07c8a9f796171",
      ".github/scripts/verify-source-map-lookup.mjs": "4ea7e79048d0ebea6ecbe9e6fbb1a3b4843ca3090fc690a1b82190828ca7bc8f",
      ".github/scripts/verify-source-map-lookup.test.mjs": "36f7c6f352979b8e82358f90363380b56cf87cd2b7f56f4512b641310737485c",
      ".github/workflows/e2e-tests.yml": "a4aecd673b1c96f1111a9ea6ae61f7599842960aec8adcf81139dad150daad20",
      ".github/scripts/ci-gates_test.py": "d784ea49888fb9b4f058355c6a7539178a1fe72b0f1a881887c201181ebaf820",
      ".github/scripts/download-e2e-blobs_test.py": "11434279365990bda61b4c07fc88ee54288bf5f3b40cc9405157b73d4ce63e7a"
    }
  },
  {
    "id": "paired",
    "attempt": 1,
    "observed": "paired local runs passed disabled 4 (16.9s), desktop 4 (34.0s, 4/4 complete, pages 1/1/2/1) and mobile 3 (13.8s, 3/3 complete); built-in page/cross-context/API-only/reload probes verified; untrusted readback reports per-journey overlap after common-startup removal",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "9af23498fc5ac586a570975449afd0bc99e53fc26373b1cc371d4a28cb6a34d6",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-evidence-summary.md",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-local-readback.json",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-extra-attempts.json",
      "apps/web/e2e/README.md",
      "VERIFICATION.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-evidence-summary.md": "b5df98721bd654309e0aba95e744e58c9015a5b195554b050cc8fa2805b53823",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-local-readback.json": "6f9527f9a5e5952d7d70ed7f410b6beb393a333c981bab66cf6e5a82943f5bd3",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-extra-attempts.json": "1449375f37daef44fefa2e1fb42cc46d32a1f6dca6aceaa1f4d1fba563919420",
      "apps/web/e2e/README.md": "9e83251bbd0841598e77e0eda55d925f2ea5293250eca6326f133856e71be2e6",
      "VERIFICATION.md": "83de2a4224e52fe3345b840505bba8ff0934ae314ffa23124c0d4a4dfb3d3a8c"
    }
  },
  {
    "id": "lineage",
    "attempt": 2,
    "observed": "Source index and catalog validation passed alongside shard planning and retry checks. The untrusted local sample remained outside the publication path.",
    "revision": "ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a + working tree",
    "digest": "3625535d6212cacd390439910734502068323f2b0750b77b2337ca500b76e08b",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/ci-pause.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/ci-pause.txt": "5881c4c8624129cf7749dec28909682d71214a2517705ee941476d16ba64666e"
    }
  },
  {
    "id": "gates",
    "attempt": 2,
    "observed": "Five red workflow assertions turned green. Both cohorts inherit zero. Both candidate steps require explicit enablement and failed shards retain their original exit code and reports.",
    "revision": "ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a + working tree",
    "digest": "3625535d6212cacd390439910734502068323f2b0750b77b2337ca500b76e08b",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/ci-pause.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/ci-pause.txt": "5881c4c8624129cf7749dec28909682d71214a2517705ee941476d16ba64666e"
    }
  },
  {
    "id": "paired",
    "attempt": 2,
    "observed": "Identical lookup across desktop off/on and mobile on. Disabled output absent, seven complete enabled records, positive mapped hits and weak mobile discrimination.",
    "revision": "ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a + working tree",
    "digest": "3625535d6212cacd390439910734502068323f2b0750b77b2337ca500b76e08b",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/paired-refresh.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/paired-refresh.txt": "7d886a05e1b98f411e0c9cc7d40594d827d2bed78f67ac05a99b24fbc42ff963"
    }
  },
  {
    "id": "lineage",
    "attempt": 3,
    "observed": "Source index and catalog tests passed after the docs correction, with untrusted local readback.",
    "revision": "29b9a06794a0bfd3fa245e5cf8da0dce715f715c + working tree",
    "digest": "b3a6e303f63b7c4c2c83559dcd456090794d1bd09abceffe8068cbc710395def",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt": "dd4f2462ebe611688ee7bbeda4797a57ec97776864d45452babfb9da1d3bb3b7"
    }
  },
  {
    "id": "gates",
    "attempt": 3,
    "observed": "Actionlint and all 30 workflow contract checks passed again. Workflow YAML is identical to the initial PR head.",
    "revision": "29b9a06794a0bfd3fa245e5cf8da0dce715f715c + working tree",
    "digest": "b3a6e303f63b7c4c2c83559dcd456090794d1bd09abceffe8068cbc710395def",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt": "dd4f2462ebe611688ee7bbeda4797a57ec97776864d45452babfb9da1d3bb3b7"
    }
  },
  {
    "id": "paired",
    "attempt": 3,
    "observed": "An untimed listing primed the receipt. Every timed run reused the verified lookup. All 11 executions passed, seven complete enabled records compacted, and disabled output was absent.",
    "revision": "29b9a06794a0bfd3fa245e5cf8da0dce715f715c + working tree",
    "digest": "b3a6e303f63b7c4c2c83559dcd456090794d1bd09abceffe8068cbc710395def",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt": "dd4f2462ebe611688ee7bbeda4797a57ec97776864d45452babfb9da1d3bb3b7"
    }
  }
]
```
