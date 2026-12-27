---
id: "02-measure"
specification_version: 1
title: "Measure the decision"
status: done
wave: 2
depends_on: [01-compare]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VITEST-SELECTION-002
acceptance_criteria:
  - AC-PLATFORM-VITEST-SELECTION-002.1
  - AC-PLATFORM-VITEST-SELECTION-002.2
system_design:
  - ../../specs/platform/system-design/vitest-selection.md
---

# Task 02 · Measure the decision

## Summary

Use the comparison to decide whether any net benefit survives. Produce a bounded report even when the answer is no.

## In scope

Extend extractJobEvidence and projectCosts reporting. Use the paired measurement protocol in the design, preserving original A4 controls and grouping.

## Out of scope

Live workflows, rollout, product code, toolchain changes and UI.

## Acceptance

- Queue stays separate, fallback debits selection, partial inputs yield unknown and full, no controls pooled into real savings.
- Equivalent reports and coverage or reject. Reject cost shifting, order dependence and leaks.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/affected-vitest/evidence/12-review3-replay-summary.txt",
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
    "apps/web/vitest.monaco-editor.ts"
  ],
  "scenarios": [
    {
      "id": "cost",
      "owner": "02-measure",
      "ac": [
        "AC-PLATFORM-VITEST-SELECTION-002.1"
      ],
      "setup": "Order 01 verdict, A4 summaries and cost fixtures. Require attributable shard pairs and policy for a go",
      "action": "Inspect three PRs and five controls. Time only qualifying real subsets. Inject missing eligibility, failed retry, stale report and two fixed setup intervals",
      "expected": "Queue stays separate, fallback debits selection, partial inputs yield unknown and full, no controls pooled into real savings",
      "check": "replay-cost checks arithmetic. Verify zero paired selection launches on no-go or reconcile timed manifests with both original shard pairs on go",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "profile",
      "owner": "02-measure",
      "ac": [
        "AC-PLATFORM-VITEST-SELECTION-002.2"
      ],
      "setup": "Reserved host, matched frozen checkouts, fixed snapshot and worker cap",
      "action": "Alternate normal full pairs, collect separate phase and import profiles, compare one isolated scratch change and run leakage controls before worker trials",
      "expected": "Equivalent reports and coverage or reject. Reject cost shifting, order dependence and leaks",
      "check": "Compare full case multisets, coverage, wall medians and phase deltas with Self and Total logs and sentinel results",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

### Offline cost check for either decision

Read the order 01 verdict first. On no-go, record reasons, missing proof
and unknown measured savings. Use existing summaries and synthetic cost
checks only for selection. Reserve a sequential window with the parent
before any heavy work, including independent profiling.
First validate the arithmetic including a full fallback with negative net.
At the historical reference, 1,701 occupied seconds less 1,545 test-step
seconds leaves 156 fixed seconds across two jobs. A full fallback with 10
extra selector seconds must model 1,711 seconds and negative 10/60 net
minutes. Keep observed occupancy and synthetic overhead separate.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
node --test .github/scripts/affected-vitest.test.mjs .github/scripts/frontend-timings.test.mjs
python3 .github/scripts/frontend-tests-workflow-contract_test.py
git diff --check
```

### Selection benchmark only after a go

Require private A4_INPUT with verified checkouts, trusted policy and
attributable shard pairs, plus a private RUN directory. The CLI invocation
below produces diagnostics and retains full coverage. A future go decision
requires a trusted caller with independently verified inputs and an exact
manifest. Review-first full CI remains diagnostic in this replay because
its labeled admission and reusable producer are unverified.

```bash
node .github/scripts/affected-vitest.mjs --input "${A4_INPUT:?}" --controls --output "${RUN:?}/comparison.json"
```

Alternate full and exact post-policy manifests for each qualifying PR
under the design's paired protocol. Block timing if the harness cannot
execute exact project/path assignments or if the union expands to full.
Raw changed and related commands remain order 01 diagnostics. Record
wall time, RSS, setup and selection costs for each attempt separately.

### Independent full-suite profiling on either verdict

Use a frozen disposable checkout. Run the first command for ordinary
timings and the second separately for import diagnostics. This track
requires neither a selection go nor private PR artifacts.

```bash
set -e
(cd apps/web && pnpm exec vitest run)
(cd apps/web && pnpm exec vitest run --reporter=default --experimental.importDurations.print)
```

Preserve the
workflow's default, JSON and custom reporter pairs and two timing assignments
for shard reconciliation. The local unsharded runs cannot certify hosted
queue or shard savings. Preserve existing coverage jobs and record unavailable
coverage explicitly. Do not equate selected coverage with full coverage.

Run three or more alternating pairs per cache state. Keep every failure
and retry. Compare one profile-led scratch edit with baseline, restoring
scratch inputs after the trial. For any proposed worker trial
first run sentinel files in opposing orders in one worker and repeat with
`--maxWorkers=1 --sequence.shuffle.files --sequence.seed=17` and seed 83.
Require an intentionally leaking positive control to trip detection.
Keep isolation unchanged outside disposable stateless probes. Reject a
candidate whose faster imports merely shift work into setup. Retain private
attempt logs, identities, phase table, coverage comparison and cost ledger.
Report measured, projected and unknown values separately.

## Files likely touched

.github/scripts/affected-vitest.mjs, .github/scripts/affected-vitest.test.mjs
and a sanitized findings section in plan.md.

## Dependencies

01-compare supplies the feasibility decision. A no-go closes the selection
question for these inputs. The profile still needs a coordinated window.

## Risks

Parallel phase totals can overstate savings. Use wall time and occupied
job intervals for the decision.

## Parallelism

sequential

## Inputs

Cost boundary in the linked design and the original A4 report pairs.

## Results

```json
[
  {
    "id": "cost",
    "attempt": 1,
    "revision": "661c9e0d3f + local comparison v2, tests and design package",
    "digest": "0ded8c16706e815cf2e7f506a24c6736c1e4c070609352715ef0045ca3703a47",
    "observed": "Cost and promotion checks plus nine timing checks passed. Both full jobs retain 156 fixed seconds. No selection pairs launched. Measured savings unknown.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/cost",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/timings",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/contract",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/phases.json",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/cost": "3bc2f418cba94fbf7dc968b88648696c3949757b563c6674345417076a92443f",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/timings": "3a24b55278e24514ae880190a41793d143b47c1d8ef1ed9579e0d30e9867be0f",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/contract": "bd9e2461e37898cf4f481acaaf410ff65a0bf36c5b89e6612c3005aa92aa351b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/phases.json": "cb9757b7935122475c09673d36d851f2a734082838e66a13776021bcd96a9a19",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/h3": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass"
  },
  {
    "id": "profile",
    "attempt": 1,
    "revision": "661c9e0d3f + local comparison v2, tests and design package",
    "digest": "0ded8c16706e815cf2e7f506a24c6736c1e4c070609352715ef0045ca3703a47",
    "observed": "Recovered phases for eight existing full jobs. Load 18.81 on 12 CPUs with peer browser activity, active Go build and waiters. No local full launch.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/capacity",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/phases.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/capacity": "8c7c5bd87ae563d590b5bd9b8f375d9f43119e7950eaa18326056a512c262297",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/phases.json": "cb9757b7935122475c09673d36d851f2a734082838e66a13776021bcd96a9a19"
    },
    "verdict": "blocked"
  },
  {
    "id": "cost",
    "attempt": 2,
    "revision": "661c9e0d3f + Debian worker scripts patch 30433b6d6e12",
    "digest": "94eaf816081db27759e891e05f6de03549a0fea8676e4da83b033c9bd79d4b89",
    "observed": "All 22 combined tests and 16 workflow checks passed on Debian. Negative fallback and missing timing cases passed. Real selection savings remain unknown.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.time"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.log": "40253173fb665828b4b85619d3d4ba39e1697bd6f2a5107786efda16ecd9584b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker-history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/worker.patch": "30433b6d6e126b42c5f0259078cbcc8fefc2aaf808bd24169f134f24f43e2be0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/combined.time": "6d2dcf09c98166d66d210cab8d44f551dd0083b8044784ca15fab8ddc45286e7"
    },
    "verdict": "pass",
    "resolution": "Reran the combined suite on the dedicated worker with pinned dependencies."
  },
  {
    "id": "profile",
    "attempt": 2,
    "revision": "661c9e0d3f + Debian worker scripts patch 30433b6d6e12",
    "digest": "94eaf816081db27759e891e05f6de03549a0fea8676e4da83b033c9bd79d4b89",
    "observed": "An ordinary full run failed three HTTP Git fixture cases because Docker was missing. With Docker available, the ordinary and import runs and the approved eight-worker experiment passed 3903 files. Project, path and per-file test counts matched. Full case names, coverage and paired runtime results remain unverified.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/summary",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/first/ordinary.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/profile/ordinary.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/profile/imports.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/eightFull.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/probes.sh",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/forward.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/reverse.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/seed17.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/seed83.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/positive.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/eight.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/compare.py"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/summary": "7b1165b1b5bfddc90b5ffaf111e8144c81d62c27365507458027cb7cf434e58d",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/first/ordinary.log": "17d42da74060e4cbcb1d1e0e8be6e5d8749edfdf490782e8fa8766f7257955b8",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/profile/ordinary.log": "596124c18e57e29ba4779faa73021b5b6c7b2431732da2d148d12384d5b6a818",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/profile/imports.log": "cbdc27d7b1e61d2e93d28564dc5111cbd48ff0bd9c265235eb508708e5e70803",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/eightFull.log": "2ccf2609b8987fc03aac3bc3d877fc05e4147a0ff9d4a9d106d93724be6ee77d",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/probes.sh": "ad77ead9f49d602585e4462559e423f73f4cf95f4911ba8fcb0784b94d407824",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/forward.log": "615d3a4831afa8aab3c3618a5a802e931301d6e78f5081220a1bbdda3cc4fe1c",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/reverse.log": "3f12f8125fa58069cc200456aca0ae118521c7183f380031a26de651d6bbcedf",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/seed17.log": "4687647bb358430337f5a0c977cb6d68368367d02df74c05e7e9e06cf5089b5c",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/seed83.log": "cf92da7e2dd220fe67bbbbb97797684d5dad4079791589813b974267a09e5cfc",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/positive.log": "8e5eefad352beda3b1b905c3a01b1deeada0fa67ffbee69bd98dce17c5b6fb04",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/pressure/eight.log": "258aadbd9d5bbdaf8dcece8f5af2b8ee73364267b03f53cd6a19681528a9fee0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/debian/compare.py": "03115954370865edf472ad0b49f66e175a25efe6818ddd5ea316aa9e6797a21e"
    },
    "verdict": "blocked",
    "resolution": "Reserved a dedicated Debian VM. Restored the frozen lock after cache preparation, installed missing dependencies and verified Docker access for the worker process. Preserved isolation except in the disposable positive control."
  },
  {
    "id": "profile",
    "attempt": 3,
    "revision": "e26a97c8b1 plus scripts patch 30433b6d6e12 on Debian. Current frontend inputs match 16fee8a347.",
    "digest": "94eaf816081db27759e891e05f6de03549a0fea8676e4da83b033c9bd79d4b89",
    "observed": "Both full profiles matched all 36,508 case identities, outcomes and retries. All six uninstrumented full runs passed. Median paired wall saving was 0.06 s, with deltas of 0.64, -0.06 and -0.19 s. The routing test collected 0.70 s faster in the profile. Full-suite improvement was within observed run variation. Rejected the scratch change. Code coverage parity remains unverified for the rejected trial.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/findings.md",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/trial.patch",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/candidate.patch",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/inputs.sha256",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/exits",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/capacity.jsonl",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/series.sh",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/receipt.mjs",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/Aprofile.json",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/Bprofile.json",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.report",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.report",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/compare.py",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/new-main-paths",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.sha",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.time",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.sha"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary": "593b180bcd65e07238f542a5a470d0ed169fe7cf5496ccf2c22e3aa4ff1d7c71",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/findings.md": "ba020d9fdbbdeb89de172c6954d57c6983c87f3e096e63ef546cdd4e0dd13475",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/trial.patch": "04b3bccef0a2ad2e6ad185870f1cb540971b5003d36ca14692d68b29cd225ea2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/candidate.patch": "30433b6d6e126b42c5f0259078cbcc8fefc2aaf808bd24169f134f24f43e2be0",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/inputs.sha256": "c1683761a3e7f1a01bbfc302dffb61dc22cef3c242a4aa668a22e0b3158eae72",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/exits": "4af35899e13b53852ac1b2666e9d0f3b83a4b418b875ca0d7a5a21c1eca38ee7",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/capacity.jsonl": "7f9ea2dc0b6ba4e76379eb0b834bbccb400279cf277a220eadac65e64a55ce0a",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration": "628e1ad151078d4ab8abb4ef48fca6a54ef68a5e8c4db395e26aed16b4ad7e65",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/series.sh": "a038c6290f4dbc97756802edf165bef0ddd9bea8c2af36279409f8bc4aeb7e54",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/receipt.mjs": "3dd8d734573e3a07359086a82bf7fc40eb6fcdd1d3dc277e29be37a2c9761d07",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/combined.log": "2433806eb45f1efb4aeef7c16e3800f3a6ae356d5ad617e48b91bb41c99c49f4",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/contract.log": "f05c9dcb3ef455e95549d9840c0a8e99739ca260b9eed5a9c5a02556aeaec053",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/Aprofile.json": "35b7b872e83260c0f71366547f58e0dd6eab21e2fb7b5bab6a410336bc682d3f",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/verification/Bprofile.json": "aaad2d1d973fb855a0b71d9237df26d9c6c437e6c0e968306a10b6cf6396174c",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.report": "9eef5c0634a2ca087a14dd413ecc8a322a172f242cfedcf48053175b093aa898",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.report": "ddbf6cf70426c5a64ec501ccbe9d7a316cbb4f9a12a952ab4cfcce01addb5a21",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/compare.py": "f91c3f9790b4cd46936aab0363341f03709ee9c01068bd3f68f030c950d1c833",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/new-main-paths": "3f231f17632d5d021fca7eaf6fa6b8fd730a074f94aaacb6b4247dd9664f84a1",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.time": "1b9bcf9d49f3e003555eb4d2b19d4550fc212dcfbca5dc4d58a283b46a7632cd",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.log": "98f4b6d510967c81deeacc2976563e76e8f6bd23c1fe6cde82293f560108dd28",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A1.sha": "85a692016613a90fdce3ec0f50fd7af5f4c3459d5a5c60ebba54693b4c4f896b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.time": "1caa03a65ebfc52b47e03d22e12069fbd1ba2a7f61fc63a125f008c07a04bce2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.log": "7ee43113aaad763f7023c51dfcb0630c54b61ed1b404862ed846599bba1a0b8c",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B1.sha": "ed396854683a466fea886d7b0f5c777d380b93490fa1c890eca732135ce3a8d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.time": "4ba68fbaebab6cc87b457d83ca68c36f43a28c66c07e4a3d297aa5a607c80e26",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.log": "40b9e15cb4a3e9d7332ed98399479ec843a350a6f7bf153bbeccf67508ccb9ee",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B2.sha": "ed396854683a466fea886d7b0f5c777d380b93490fa1c890eca732135ce3a8d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.time": "5d99997c8c9fc9c96313baa2af928b9b6445d02cc0ca57244ef7e1fcc4457de6",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.log": "ce365b47840e750784b2bc7d12ec96186592b09fa1a45386d06dbb16ca0fc676",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A2.sha": "85a692016613a90fdce3ec0f50fd7af5f4c3459d5a5c60ebba54693b4c4f896b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.time": "0831ca18d50b1d96f3add0c717dfead8fd61657fbc185a7a78d6097492ef3925",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.log": "099d3058331c635ce6a86ddd7cd3d7e1b7aca0576c76edb6f4d411efa49c33af",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/A3.sha": "85a692016613a90fdce3ec0f50fd7af5f4c3459d5a5c60ebba54693b4c4f896b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.time": "b8c428bf16d2ee8db0637dc188ed1e46745e2100b4d901ed192cd9ad13234810",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.log": "02f4cd15efba80ebb54758b81b0fc664db251f0026d08aa599c2aeb4523d77bc",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/B3.sha": "ed396854683a466fea886d7b0f5c777d380b93490fa1c890eca732135ce3a8d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.time": "ba92cb93950d39f83842ccaeeee3e766ead080654152b7bb48d2b5c5ed264cb2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.log": "21d3249209b8188c66e1d06a24bc825814a7e5fbdcd5deeddcb1dfdaa0b76462",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Aprofile.sha": "85a692016613a90fdce3ec0f50fd7af5f4c3459d5a5c60ebba54693b4c4f896b",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.time": "136128a2b0a6ee906dfc33afe354b2194849c1c307d2af90fbc08483f438db7a",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.log": "c3cdff1b7ac98265eefc5f80037c4bd3861100d8dd634a96a4a606962cfd73b3",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/Bprofile.sha": "ed396854683a466fea886d7b0f5c777d380b93490fa1c890eca732135ce3a8d5"
    },
    "verdict": "pass",
    "resolution": "Ran baseline and trial profiles separately from three alternating full timing pairs in a reserved Debian worker. Verified matching caches, source and generated input hashes and restored the scratch tree. The rejection satisfies the performance decision."
  },
  {
    "id": "cost",
    "attempt": 3,
    "revision": "4469be3fcb with the shard receipt-binding correction",
    "digest": "d030fed82b3451e4a4a3358253655905dbaa4b21563c37c0a7af2c13811e8c16",
    "observed": "Combined replay cost and workflow contract checks passed. The archive replay remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/combined.log": "301131edfe565cb3f93dbe2aaaeffc06f5cca5b8e7d872d810c42bec98b4b3d5",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass",
    "resolution": "Bind each shard receipt to both consumed report files. Verified the affected scripts and reused the unchanged runtime evidence."
  },
  {
    "id": "profile",
    "attempt": 4,
    "revision": "4469be3fcb with the shard receipt-binding correction",
    "digest": "d030fed82b3451e4a4a3358253655905dbaa4b21563c37c0a7af2c13811e8c16",
    "observed": "The change only affects the offline receipt join. Frontend and worker inputs stayed unchanged. Retained the prior six timing runs and matching profile outcomes. The rejected import trial stays out of the candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/scripts.sha256",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/runtime-inputs"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary": "593b180bcd65e07238f542a5a470d0ed169fe7cf5496ccf2c22e3aa4ff1d7c71",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration": "628e1ad151078d4ab8abb4ef48fca6a54ef68a5e8c4db395e26aed16b4ad7e65",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/scripts.sha256": "b86c102ab524a700865c60bf9bde109f8de1c58c8e7f51792d72f76ef2b27a5a",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/fix/runtime-inputs": "9549496a4750f7aa0523e49713108f8179cc54ecda96089d24550ba300af32c6"
    },
    "verdict": "pass",
    "resolution": "Bind each shard receipt to both consumed report files. Verified the affected scripts and reused the unchanged runtime evidence."
  },
  {
    "id": "cost",
    "attempt": 4,
    "revision": "4469be3fcb with receipt and replay review corrections",
    "digest": "c7cd1f001b8649b501c3d7fa7feab60083648f805870880c74474b068fbca000",
    "observed": "The standalone replay cost and workflow contract checks passed. The exact reusable frontend job names are visible without modeling savings for unverified admissions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/contract.log",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/combined.log": "b309c32ac317aa23bf13d1c9146aceef5431f342f3f7a6bdf730867d72c19cc2",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/contract.log": "f70474bb9d3d4b78369d133e47904bb1ef43bd0a69dec6649003a49c7b092484",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/history": "da05e79bff9481db522d97741eacab6cf2695abc0efcba849c5c64d29dbad59b"
    },
    "verdict": "pass",
    "resolution": "Verified report receipts, tree identity, workflow provenance and fallback attribution. Reused the unchanged runtime evidence."
  },
  {
    "id": "profile",
    "attempt": 5,
    "revision": "4469be3fcb with receipt and replay review corrections",
    "digest": "c7cd1f001b8649b501c3d7fa7feab60083648f805870880c74474b068fbca000",
    "observed": "The change only affects the offline evaluator and its proof. Frontend and worker inputs stayed unchanged. Retained the prior six timing runs and matching profile outcomes. The rejected import trial stays out of the candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/scripts.sha256",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/runtime-inputs"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/summary": "593b180bcd65e07238f542a5a470d0ed169fe7cf5496ccf2c22e3aa4ff1d7c71",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/pairs/restoration": "628e1ad151078d4ab8abb4ef48fca6a54ef68a5e8c4db395e26aed16b4ad7e65",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/scripts.sha256": "85ab61c90995658ddd212f34d7d2f65b29a4d289838855973aa688af0011d790",
      "/root/.cache/kdev-control/runs/vs.LV8EQX/batch/runtime-inputs": "9549496a4750f7aa0523e49713108f8179cc54ecda96089d24550ba300af32c6"
    },
    "verdict": "pass",
    "resolution": "Verified report receipts, tree identity, workflow provenance and fallback attribution. Reused the unchanged runtime evidence."
  }
]
```
