---
id: 01-align-summary-fixtures
specification_version: 1
title: Align summary test fixtures with required scenarios
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLATFORM-UPGRADE-REGRESSION-001
  - REQ-PLATFORM-UPGRADE-REGRESSION-003
acceptance_criteria:
  - AC-PLATFORM-UPGRADE-REGRESSION-001.4
  - AC-PLATFORM-UPGRADE-REGRESSION-003.5
system_design:
  - ../../specs/platform/system-design/release-upgrade-regression.md
---

# Task 01 — Align summary test fixtures with required scenarios

## Scope

Keep the summary test's independent scenario titles in catalog order. Use named inputs where needed to prevent missing results from shifting statuses onto the wrong title.

1. `baseline seed provenance`
2. `preserves release data and replays startup`
3. `keeps personal tokens usable across a binary rollback`
4. `executes old and new task lifecycles after upgrade`

Keep the SQLite mobile title `phone preserves release history and sends a follow-up after upgrade` and its single-scenario coverage. Preserve the existing identity, duration, evidence and unsafe-text assertions.

The only implementation file is `scripts/upgrade/summary.test.mjs`. Runner acceptance, Markdown rendering, workflow configuration, the live desktop PAT rehearsal and mobile Playwright coverage stay under their existing contracts.

## Acceptance

1. All four nested desktop results appear on distinct passed rows. The complete count line is `4 passed`. The acquisition summary lists four planned desktop rows per engine and one SQLite mobile row.
2. Exercise a mixed report with one pass, one failure, one skip and one unrun scenario. Exercise a retry of rollback with exactly one retried and three passed, and a missing report with exactly four unrun rows. Omit the rollback spec entirely while the other three pass and require exactly three passed and one not run, with the missing status attached to the rollback title. Verify the existing runner's rejection of the omitted rollback through `run.test.mjs`.
3. Exercise the Actions append path with one pass, one failure, one skip and one unrun desktop scenario, preserving prior summary text and the stated job result. Exercise the SQLite mobile no-report case with exactly one not run and keep the lone mobile title and result explicit.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/upgrade-regression.yml",
    "apps/pnpm-lock.yaml",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/tests/upgrade/mobile-release-upgrade.spec.ts",
    "apps/web/e2e/tests/upgrade/release-upgrade.spec.ts",
    "apps/web/package.json",
    "scripts/upgrade/ci-only.mjs",
    "scripts/upgrade/ci-only.test.mjs",
    "scripts/upgrade/prepare-release.mjs",
    "scripts/upgrade/prepare-release.test.mjs",
    "scripts/upgrade/run.mjs",
    "scripts/upgrade/run.test.mjs",
    "scripts/upgrade/summary.mjs",
    "scripts/upgrade/summary.test.mjs",
    "scripts/upgrade/workflow-contract.test.mjs"
  ],
  "scenarios": [
    {
      "id": "complete-summary",
      "ac": ["AC-PLATFORM-UPGRADE-REGRESSION-003.5"],
      "owner": "01-align-summary-fixtures",
      "setup": "Nested synthetic report with one pass for each required desktop title and a separate single-title SQLite mobile fixture.",
      "action": "Render the preparation and project summaries and append Actions output to an existing file.",
      "expected": "Four named desktop passes, the four/four/one preparation matrix, and one mobile result with one unrun row when its report is absent.",
      "check": "Run the exact Node harness command below and check exact result rows and complete counts in summary.test.mjs.",
      "surfaces": []
    },
    {
      "id": "incomplete-summary",
      "ac": ["AC-PLATFORM-UPGRADE-REGRESSION-001.4", "AC-PLATFORM-UPGRADE-REGRESSION-003.5"],
      "owner": "01-align-summary-fixtures",
      "setup": "Desktop reports with failed, skipped and missing results, a failed-then-passed rollback retry, an absent report, and three passes with the rollback spec omitted.",
      "action": "Render synthetic reports and run the existing runner-completeness tests.",
      "expected": "Every incomplete report has exact totals and the relevant row status. The three-pass rollback omission is visible and the existing runner rejects it.",
      "check": "Run the exact Node harness command below. Match the entire count line and rollback row so a partial three-pass match cannot hide missing coverage.",
      "surfaces": []
    }
  ]
}
```

## Verification

From the repository root with Node 24, install the pinned dependencies if the checkout is fresh and run the workflow's exact Node command.

```bash
(cd apps && pnpm install --frozen-lockfile)
node --test scripts/upgrade/ci-only.test.mjs scripts/upgrade/prepare-release.test.mjs scripts/upgrade/run.test.mjs scripts/upgrade/workflow-contract.test.mjs scripts/upgrade/summary.test.mjs
git diff --check
```

Record a passing result and its exact counts in Implement. The highest-risk case is a report whose three original scenarios all pass but whose rollback scenario never ran. Preserve distinct evidence for the summary's omitted row and the runner's failure.

After an authorized later merge, read the automatic main run for the fixed SHA. Verify four exactly-once passes on SQLite desktop and PostgreSQL desktop and one on SQLite mobile. Check the named rollback result on both desktop engines and each job's `Rehearse upgrade` step, baseline, candidate and attempt. The hosted check is operational follow-through for [AC-PLATFORM-UPGRADE-REGRESSION-002.3](../../specs/platform/requirements/release-upgrade-regression.md#requirements) and [AC-AUTH-ROLLBACK-001.3](../../specs/auth/requirements/sso-binary-rollback.md#requirements). Local harness tests exercise synthetic reports only.

## Dependencies

No predecessor. The hosted rehearsal requires the fixed revision on main.

## Results

The verification command above exited 1 before the edit with 13 passes and 2 failures. After the fixture and assertion changes it exited 0 with 17 passes and no failures or skips on Node 24.19.0. In temporary copies, removing rollback from the passing fixture failed the four-pass check, and hiding rollback from the summary catalog failed the explicit omission check.

```json
[
  {
    "id": "complete-summary",
    "attempt": 1,
    "revision": "7ca90f46b3a770c22ad6133067f065fd4689276b before test changes",
    "digest": "d882e24560ea232e054ec4d58013d69d259cc8ee78488877db9f3218baa414e3",
    "observed": "The original positive fixture accepted three passes with rollback unrun. The Actions append assertion failed on the omitted rollback result.",
    "evidence": ["~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/baseline.tap"],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/baseline.tap": "116336cb05ec6664fd511760ebc209321d5f8f4da52c122688407ddc46a9adbe"
    },
    "verdict": "fail"
  },
  {
    "id": "incomplete-summary",
    "attempt": 1,
    "revision": "7ca90f46b3a770c22ad6133067f065fd4689276b before test changes",
    "digest": "d882e24560ea232e054ec4d58013d69d259cc8ee78488877db9f3218baa414e3",
    "observed": "The existing mixed-status test expected one unrun scenario. The renderer reported two because the fixture also omitted rollback.",
    "evidence": ["~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/baseline.tap"],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/baseline.tap": "116336cb05ec6664fd511760ebc209321d5f8f4da52c122688407ddc46a9adbe"
    },
    "verdict": "fail"
  },
  {
    "id": "complete-summary",
    "attempt": 2,
    "revision": "7ca90f46b3a770c22ad6133067f065fd4689276b with the unstaged summary test change",
    "digest": "e8600b248f9810745875a8b55aa05d3c35b392ebb64eac6c6c7e7c81ad47b20b",
    "resolution": "Use named fixtures for all required scenarios and match the complete count lines.",
    "observed": "The full harness passed 17 tests. Four individual desktop pass rows, the four/four/one matrix, the single SQLite mobile row and Actions append all passed. A temporary three-title fixture failed the four-pass assertion.",
    "evidence": [
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/harness.tap",
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/success-mutation.tap"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/harness.tap": "4df335d98d7d168cbfcaff87c9e6652f2b52e2e5e4a2585390ffd009ad4e07bc",
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/success-mutation.tap": "325a450010eefd4be541329846f3c5f7309942b87a85783dfc31818be2702ceb"
    },
    "verdict": "pass"
  },
  {
    "id": "incomplete-summary",
    "attempt": 2,
    "revision": "7ca90f46b3a770c22ad6133067f065fd4689276b with the unstaged summary test change",
    "digest": "e8600b248f9810745875a8b55aa05d3c35b392ebb64eac6c6c7e7c81ad47b20b",
    "resolution": "Assert exact totals and require the missing status on the named rollback row.",
    "observed": "Mixed, retried and missing summaries passed. Removing rollback from the report yielded three passes and one unrun row, and the runner contract rejected the omission. A temporary renderer that hid the omitted row failed the new omission test.",
    "evidence": [
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/harness.tap",
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/omission-mutation.tap"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/harness.tap": "4df335d98d7d168cbfcaff87c9e6652f2b52e2e5e4a2585390ffd009ad4e07bc",
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/omission-mutation.tap": "4d862f69dc8cf5f59daf7e1923ff0d73e59ece6e796d847eb1089018d4df0891"
    },
    "verdict": "pass"
  },
  {
    "id": "complete-summary",
    "attempt": 3,
    "revision": "f183c552525db36007521505a83ba4938379b6b9",
    "digest": "a2ce79054a60281dbaf9edf0bbb3360571c91a47c9bca098c4db7473c31e3ad7",
    "resolution": "Reran the exact harness after rebasing the PR branch onto current main.",
    "observed": "All 17 harness tests passed, including the complete four desktop rows, four/four/one planned matrix and one SQLite mobile scenario.",
    "evidence": ["~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/rebased-harness.tap"],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/rebased-harness.tap": "72369e69d9bca4a4dcba89adb2511b3ba0620d0531956681d2866c46d54c240c"
    },
    "verdict": "pass"
  },
  {
    "id": "incomplete-summary",
    "attempt": 3,
    "revision": "f183c552525db36007521505a83ba4938379b6b9",
    "digest": "a2ce79054a60281dbaf9edf0bbb3360571c91a47c9bca098c4db7473c31e3ad7",
    "resolution": "Reran the exact harness after rebasing the PR branch onto current main.",
    "observed": "The missing rollback row remains explicit at three passed and one not run. Mixed failure, skip and missing statuses, retry accounting and the existing runner rejection all passed.",
    "evidence": ["~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/rebased-harness.tap"],
    "sha256": {
      "~/.cache/kdev-control/runs/release-upgrade-summary-implement.YmaIf5/rebased-harness.tap": "72369e69d9bca4a4dcba89adb2511b3ba0620d0531956681d2866c46d54c240c"
    },
    "verdict": "pass"
  }
]
```
