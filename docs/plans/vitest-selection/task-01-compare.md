---
id: "01-compare"
specification_version: 1
title: "Compare native selection safely"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VITEST-SELECTION-001
acceptance_criteria:
  - AC-PLATFORM-VITEST-SELECTION-001.1
  - AC-PLATFORM-VITEST-SELECTION-001.2
  - AC-PLATFORM-VITEST-SELECTION-001.3
system_design:
  - ../../specs/platform/system-design/vitest-selection.md
---

# Task 01 · Compare native selection safely

## Summary

Add an offline changed arm to A4. Prove the runtime failure first with a tiny real Git fixture.

## In scope

Extend collectNativeQueries through a separate fresh context, analyzeCandidate reason attribution and analyzeShardReports comparisons. Keep changed, related, conservative and actual identities separate.

## Out of scope

Live workflows, rollout, product code, toolchain changes and UI.

## Acceptance

- Exact raw identities and mandatory union. Distinct reasons, both move paths and full on uncertainty including unchanged host.
- Raw omissions stay visible, trigger restores full failure, collection and recovery preserved. Partial proof blocks recommendation.
- Record feasibility with the smallest missing proof before allocating selection benchmark time.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/affected-vitest.mjs",
    ".github/scripts/affected-vitest.test.mjs",
    ".github/scripts/ci-impact.py",
    ".github/scripts/ci-web-dependencies.mjs",
    ".github/scripts/frontend-timings.mjs",
    ".github/scripts/frontend-timings.test.mjs",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/workflows/frontend-tests.yml",
    "apps/pnpm-lock.yaml",
    "apps/web/package.json",
    "apps/web/tsconfig.json",
    "apps/web/vite.config.ts",
    "apps/web/vitest.config.ts",
    "apps/web/vitest.setup.ts",
    "apps/web/vitest.setup.node.ts",
    "apps/web/vitest.setup.locales.ts",
    "apps/web/scripts/vitest-project-selection.ts",
    "apps/web/scripts/vitest-ci-reporter.ts",
    "apps/web/scripts/vitest-ci-sequencer.ts",
    "apps/web/lib/utils/branch-filter.ts",
    "apps/web/lib/utils/branch-filter.test.ts",
    "apps/web/lib/utils/repo-filter.ts",
    "apps/web/lib/utils/repo-filter.test.ts",
    "apps/web/lib/utils/ansi.ts",
    "apps/web/lib/utils/ansi.test.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/boot.ts",
    "apps/web/src/boot-payload.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.ts",
    "apps/web/lib/plugins/active-plugin.ts",
    "apps/web/scripts/vitest-reviewed-projects.json",
    "apps/web/scripts/vitest-worker-budget.ts",
    "apps/web/lib/settings-discovery/catalog.test.ts",
    "apps/web/src/settings-routes.tsx",
    "apps/web/vitest.monaco-editor.ts",
    "docs/plans/affected-vitest/evidence/12-review3-replay-summary.txt"
  ],
  "scenarios": [
    {
      "id": "candidate",
      "owner": "01-compare",
      "ac": [
        "AC-PLATFORM-VITEST-SELECTION-001.1"
      ],
      "setup": "Clean two-commit PR merge, draft and ready, three projects and mandatory unrelated test",
      "action": "Compare fresh changed and related queries to full before union. Vary project drift, excluded E2E spec, missing unit, removed edge, move, deletion, stale base, unknown policy, wrong event or workflow and local plugin URL sentinel",
      "expected": "Exact raw identities and mandatory union. Distinct reasons, both move paths and full on uncertainty including unchanged host",
      "check": "native-candidate and broad-fallback assert project/path sets and all reasons including host-only and overlapping causes",
      "surfaces": []
    },
    {
      "id": "runtime",
      "owner": "01-compare",
      "ac": [
        "AC-PLATFORM-VITEST-SELECTION-001.2"
      ],
      "setup": "Disposable Git fixture with explicit passWithNoTests false and one retry",
      "action": "Seed runtime-only, transitive, collection and fail-then-pass cases separately. Compare default and extended triggers against full",
      "expected": "Raw omissions stay visible, trigger restores full failure, collection and recovery preserved. Partial proof blocks recommendation",
      "check": "seeded-misses checks module, case and retry counts and exits before and after fallback",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "feasibility",
      "owner": "01-compare",
      "ac": [
        "AC-PLATFORM-VITEST-SELECTION-001.3"
      ],
      "setup": "A4 real replay summaries and controls, plus fixtures with equal counts but different paths and a mandatory union covering the catalog",
      "action": "Apply the feasibility criteria to each candidate and mutate provenance, dynamic bounds and policy independently",
      "expected": "Current evidence yields no-go and zero selection benchmark launches. Only a fully attributed real strict subset may qualify",
      "check": "feasibility asserts each rejection and the subset predicate on fixtures. Inspect the real decision record separately against both shard reports or document unavailable evidence",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk is a successful empty run or unrelated green subset. Add an
unrelated changed test alongside the broken fixture to exercise nonempty
omission. Keep passWithNoTests fixed. Run each mutation against a clean
baseline and record exact identities and exit status, including package,
setup and config defaults, generated and locale inputs, unknown dynamic
targets and a proven disjoint control. Verify both shards with duplicated
names, missing timing, cancellation and recovered retry. Model a partial rerun of shard 2.
Verify producer attempts 1 and 2 stay distinct, the earlier failed shard 2
remains in history and mixed proof blocks narrowing. Reject a substituted
artifact from another workflow. Repeat with a coherent full pair and check
case identity including duplicate names. Run the plan’s plugin URL proof.
Use isolated Git
metadata and no inherited overrides. Keep raw logs private. No full web run.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
node --test --test-name-pattern='seeded-misses|native-candidate|broad-fallback|feasibility' .github/scripts/affected-vitest.test.mjs
python3 .github/scripts/frontend-tests-workflow-contract_test.py
git diff --check
```

## Files likely touched

.github/scripts/affected-vitest.mjs and .github/scripts/affected-vitest.test.mjs

## Dependencies

None.

## Risks

Shared Vitest config can silently reuse the first query. Reverse arm order.

## Parallelism

sequential

## Inputs

Candidate boundary in the linked design and the A4 fixtures.

## Results

```json
[
  {
    "id": "candidate",
    "attempt": 1,
    "revision": "661c9e0d3f + local comparison v2, tests and design package",
    "digest": "c00c08235ec9fff466351ce3ded881d3198bb4ca05fa6abd03d6520a12da70c5",
    "observed": "The order 01 Node group and workflow contract passed. Fresh queries agreed on the leaf across projects. Both revision inventories matched all historical shard assignments. The real boot importer executed all six local sentinels. Missing units and excluded specs retain separate full reasons.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/contract",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/mandatory-red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/paths-red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/history.mjs",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01": "d7383a932dd4424b3cca3ca279d0a30fcee6ad53048a7fdd8d7302ce5ddfbc6f",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/contract": "bd9e2461e37898cf4f481acaaf410ff65a0bf36c5b89e6612c3005aa92aa351b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/mandatory-red": "0718f1070806788059a274f8fc6faa9a09268a3ad86ad4ec5ab7ee7d7d8d12e9",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/paths-red": "d09085cdc3909965bfca67964bc33acc7da26b3e590d07db4386c267e9e56f29",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/history.mjs": "5a95409465365e7d35950ed334c82e2bbbf5432f3cf85496f37b85eadc1fcff4",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h2": "3f01d78054bdf9669e879d01d3d72877b4ba98c302acb266baec45ff1fb4e3e9"
    },
    "verdict": "pass"
  },
  {
    "id": "runtime",
    "attempt": 1,
    "revision": "661c9e0d3f + local comparison v2, tests and design package",
    "digest": "c00c08235ec9fff466351ce3ded881d3198bb4ca05fa6abd03d6520a12da70c5",
    "observed": "The first run lacked a changed proposal. With explicit passWithNoTests false, empty changed exited 1 and related 0. Both missed the filesystem failure beside a passing changed test. An absolute trigger restored all files and failure. Transitive, collection and retry counts matched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/runtime",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/runtime2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/red": "9675007efe38756b6e6b210b2496e96c90d3ebf9e2fc1792ad5d86a362b4a4fc",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/runtime": "9b3f27a65c748dffe45885355b62c36f84534ebdf9b212a6ad4feb779315e55c",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/runtime2": "88bbc27bd9f23b530bde46cacaeafa0aa74cdfec6a1f1ed787df3d82f23d32ac",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01": "d7383a932dd4424b3cca3ca279d0a30fcee6ad53048a7fdd8d7302ce5ddfbc6f"
    },
    "verdict": "pass"
  },
  {
    "id": "feasibility",
    "attempt": 1,
    "revision": "661c9e0d3f + local comparison v2, tests and design package",
    "digest": "c00c08235ec9fff466351ce3ded881d3198bb4ca05fa6abd03d6520a12da70c5",
    "observed": "The initial predicate was absent. Only the complete synthetic PR-shaped proof qualified in the regression. All three archived real candidates require both shards. Policy and exact manifest missing. No paired selection runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/gate-red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/provenance-red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/gate-red": "5d9704316d77a3c55878c060b52e290fd3d7a2c5f02b4f11203606e15a76900b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/provenance-red": "14a75a5309fe519eb5d4ffa2fd5b7d90975f4c32f942db8020a520d9ee1dbb81",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/order01": "d7383a932dd4424b3cca3ca279d0a30fcee6ad53048a7fdd8d7302ce5ddfbc6f",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass"
  },
  {
    "id": "candidate",
    "attempt": 2,
    "revision": "661c9e0d3f + Debian worker scripts patch 30433b6d6e12",
    "digest": "f9deb0569af1c2e6cee2d3f5f665450398d824129bfd5c8bb6ef5a261225b856",
    "observed": "The isolated source integration found 268 independent matches against a historical assertion of 267. The repaired test compares every independent project/path identity with the discovered graph closure. The direct, transitive, unrelated, two-tree and real boot controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/red"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log": "40253173fb665828b4b85619d3d4ba39e1697bd6f2a5107786efda16ecd9584b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch": "30433b6d6e126b42c5f0259078cbcc8fefc2aaf808bd24169f134f24f43e2be0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/red": "8afe4075c128c26e78159f1dfde43a22c4a6cec6cabfc5860367b10651932ddb"
    },
    "verdict": "pass",
    "resolution": "Replaced the historical count with exact membership and reran the combined suite and archive replay."
  },
  {
    "id": "runtime",
    "attempt": 2,
    "revision": "661c9e0d3f + Debian worker scripts patch 30433b6d6e12",
    "digest": "f9deb0569af1c2e6cee2d3f5f665450398d824129bfd5c8bb6ef5a261225b856",
    "observed": "The combined suite passed both seeded omission regressions and the workflow contract passed all 16 checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log": "40253173fb665828b4b85619d3d4ba39e1697bd6f2a5107786efda16ecd9584b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch": "30433b6d6e126b42c5f0259078cbcc8fefc2aaf808bd24169f134f24f43e2be0"
    },
    "verdict": "pass",
    "resolution": "Reran changed and related CLI mutations after repairing the isolated source assertion."
  },
  {
    "id": "feasibility",
    "attempt": 2,
    "revision": "661c9e0d3f + Debian worker scripts patch 30433b6d6e12",
    "digest": "f9deb0569af1c2e6cee2d3f5f665450398d824129bfd5c8bb6ef5a261225b856",
    "observed": "The strict subset checks passed. The replay matched the prior evidence byte for byte. All real candidates still need both shards.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log": "40253173fb665828b4b85619d3d4ba39e1697bd6f2a5107786efda16ecd9584b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch": "30433b6d6e126b42c5f0259078cbcc8fefc2aaf808bd24169f134f24f43e2be0"
    },
    "verdict": "pass",
    "resolution": "Refreshed eligibility and both revision inventories after the test repair."
  },
  {
    "id": "candidate",
    "attempt": 3,
    "revision": "4469be3fcb with the shard receipt-binding correction",
    "digest": "20631f5a03f02bf03d45fd8423ea53b9335148af84f85316049c6dd118a7c23d",
    "observed": "Combined suite and both-tree inventory replay passed after binding shard receipt digests to the actual report pairs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/scripts.sha256",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log": "301131edfe565cb3f93dbe2aaaeffc06f5cca5b8e7d872d810c42bec98b4b3d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/scripts.sha256": "b86c102ab524a700865c60bf9bde109f8de1c58c8e7f51792d72f76ef2b27a5a",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass",
    "resolution": "Bind each shard receipt to both consumed report files. Verified the affected scripts and reused the unchanged runtime evidence."
  },
  {
    "id": "runtime",
    "attempt": 3,
    "revision": "4469be3fcb with the shard receipt-binding correction",
    "digest": "20631f5a03f02bf03d45fd8423ea53b9335148af84f85316049c6dd118a7c23d",
    "observed": "Seeded omission, collection, transitive failure and retry regressions passed in the full combined suite.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log": "301131edfe565cb3f93dbe2aaaeffc06f5cca5b8e7d872d810c42bec98b4b3d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484"
    },
    "verdict": "pass",
    "resolution": "Bind each shard receipt to both consumed report files. Verified the affected scripts and reused the unchanged runtime evidence."
  },
  {
    "id": "feasibility",
    "attempt": 3,
    "revision": "4469be3fcb with the shard receipt-binding correction",
    "digest": "20631f5a03f02bf03d45fd8423ea53b9335148af84f85316049c6dd118a7c23d",
    "observed": "The positive control qualifies only with both complete receipts. Substituting either report or removing a shard digest blocks narrowing. The archive replay matched previous results byte for byte.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/green",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/red": "15f5f8ce08ef38eea7813249ad4ad57bc266d5aa146f7053c1beb94ab39dbab0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/green": "e4acef3e74865be4ba5b8be2836b9e4b46ad1e4a93d78910912444fdd658943e",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log": "301131edfe565cb3f93dbe2aaaeffc06f5cca5b8e7d872d810c42bec98b4b3d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass",
    "resolution": "Bind each shard receipt to both consumed report files. Verified the affected scripts and reused the unchanged runtime evidence."
  },
  {
    "id": "candidate",
    "attempt": 4,
    "revision": "4469be3fcb with receipt and replay review corrections",
    "digest": "1e98a9e9e406df3fd75f154aab8812cebdd3a823a36ace4be1c76909d05f5c0a",
    "observed": "Combined suite and archive replay passed. Git fixtures exercised shallow history, unsafe bytes, changed project rules, exact project and path membership, and verified E2E exclusions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/scripts.sha256",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log": "b309c32ac317aa23bf13d1c9146aceef5431f342f3f7a6bdf730867d72c19cc2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/scripts.sha256": "85ab61c90995658ddd212f34d7d2f65b29a4d289838855973aa688af0011d790",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass",
    "resolution": "Verified report receipts, tree identity, workflow provenance and fallback attribution. Reused the unchanged runtime evidence."
  },
  {
    "id": "runtime",
    "attempt": 4,
    "revision": "4469be3fcb with receipt and replay review corrections",
    "digest": "1e98a9e9e406df3fd75f154aab8812cebdd3a823a36ace4be1c76909d05f5c0a",
    "observed": "Seeded omission, collection, transitive failure and retry regressions passed in the full combined suite.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log": "b309c32ac317aa23bf13d1c9146aceef5431f342f3f7a6bdf730867d72c19cc2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484"
    },
    "verdict": "pass",
    "resolution": "Verified report receipts, tree identity, workflow provenance and fallback attribution. Reused the unchanged runtime evidence."
  },
  {
    "id": "feasibility",
    "attempt": 4,
    "revision": "4469be3fcb with receipt and replay review corrections",
    "digest": "1e98a9e9e406df3fd75f154aab8812cebdd3a823a36ace4be1c76909d05f5c0a",
    "observed": "Both report digests must match trusted receipts. Foreign replay metadata and foreign jobs or attempts block proof. Qualified reusable child jobs remain diagnostic with incomplete admission and producer proof. The CLI continues to retain full coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/host-red",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/green",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/cli",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/red"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/red": "149391311b0d96f08f2a9781c4518a6688f4af7ed0fd3c2915c911f1c07d5ee0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/host-red": "3ee259c7c422a8bcbb462dfadc73daac146fddd3d4fc973b9d553e7cf5af1954",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/green": "48fde2777a76c231d4294a10c1edd08b73e8d1265a1a65af17d5d196e1f43ce4",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log": "b309c32ac317aa23bf13d1c9146aceef5431f342f3f7a6bdf730867d72c19cc2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/cli": "3a3d86b2ff4652ac1217fad1b2341db349f6a88b41ed8a4a14e822c46254de20",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/red": "15f5f8ce08ef38eea7813249ad4ad57bc266d5aa146f7053c1beb94ab39dbab0"
    },
    "verdict": "pass",
    "resolution": "Verified report receipts, tree identity, workflow provenance and fallback attribution. Reused the unchanged runtime evidence."
  }
]
```
