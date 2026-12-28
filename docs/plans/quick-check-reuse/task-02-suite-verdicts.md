---
id: "02-suite-verdicts"
specification_version: 1
title: Apply reuse to the full suite verdicts
status: done
wave: 2
depends_on: ["01-producer-evidence"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-QUICK-REUSE-001
  - REQ-CI-QUICK-REUSE-002
acceptance_criteria:
  - AC-CI-QUICK-REUSE-001.1
  - AC-CI-QUICK-REUSE-001.2
  - AC-CI-QUICK-REUSE-001.3
  - AC-CI-QUICK-REUSE-002.1
  - AC-CI-QUICK-REUSE-002.2
system_design:
  - ../../specs/ci/system-design/quick-check-reuse.md
---

# Task 02. Apply reuse to the full suite verdicts

## Summary

Connect optional proof per leaf to the existing full calls and verify the
recorded execution or reuse at every required verdict boundary. Preserve
full-run frontend shard evidence and exact delivery obligations.

## In scope

- Parent inputs, the two full leaf job conditions, both child verdicts,
  frontend shard report guards and trusted publisher readback.
- The two named leaf cases in the supplementary exact-step collector and
  compatibility with original fresh evidence.
- Rollback by removing the caller proof handoff for future runs.

## Out of scope

Live CI changes under Analysis, permissions or rule edits, extra workflows,
cancellation, scheduling hooks and tests outside the suite contracts.

## Acceptance

- An admitted eligible call omits only each verified repeat and can
  publish the original named verdicts with complete applicable full
  coverage and reports. All other applicable leaf paths execute normally.
- Trusted readback and exact obligation checks reject invalidated proof.
  Existing required gate and approval conditions remain effective.
- Eliminating the handoff restores both fresh leaves without adding
  runners or weakening the verification of in-flight evidence.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/full-ci.yml",
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/ci-base-image.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/scripts/external-runner-workflow-contract_test.py",
    ".github/scripts/runner-plan.py",
    ".github/scripts/frontend-timings.mjs",
    ".github/scripts/frontend-timings.test.mjs",
    ".github/scripts/lint-action-pinning_test.py",
    "apps/web/scripts/lib/git-base.mjs",
    "apps/web/scripts/lib/e2e-sleep-wiring.test.ts",
    "apps/backend/internal/orchestrator/silent_cancellation_settlement_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_shell_snapshot_test.go",
    "scripts/backend-lint-workflow.test.mjs",
    "scripts/ci_evidence.py",
    "scripts/ci_evidence_test.py",
    "scripts/check-workflows.py"
  ],
  "scenarios": [
    {
      "id": "full-reuse-keeps-reports",
      "ac": ["AC-CI-QUICK-REUSE-001.1", "AC-CI-QUICK-REUSE-002.1", "AC-CI-QUICK-REUSE-002.2"],
      "owner": "02-suite-verdicts",
      "cadence": "integrated",
      "verification_kind": "simulated",
      "setup": "Pass admission with both leaves relevant and exact successful quick proof. Use full-run frontend shard outputs and the full-run frozen timing input.",
      "action": "Run the reuse and verdict paths with positive proof, with one leaf unavailable, and with a missing, stale or failed frontend shard report. Compare the effective job graph and preserve an SSO-required and SSO-exempt control.",
      "expected": "Only qualifying leaves avoid allocation. Applicable matrices and reconciliation still run. The same wrapper names succeed only with complete evidence. No new job is registered.",
      "check": "ci-gates_test.py and the focused backend/frontend workflow contract tests against actual conditions, plus frontend-timings.test.mjs with a valid input and missing/stale report controls. Record job counts, selected modes and report outcomes.",
      "surfaces": []
    },
    {
      "id": "publisher-recheck-reuse",
      "ac": ["AC-CI-QUICK-REUSE-001.2", "AC-CI-QUICK-REUSE-001.3", "AC-CI-QUICK-REUSE-002.1"],
      "owner": "02-suite-verdicts",
      "risk": "high",
      "cadence": "early",
      "verification_kind": "simulated",
      "setup": "Construct a trusted completed full run with explicit reuse, host-level workflow references, successful child and wrapper verdicts and passing current direct quick evidence.",
      "action": "Publish against a valid snapshot, then repeat with stale/malformed or absent reuse evidence, newer quick failure or hold, candidate/attempt change during readback, duplicate proof, and a skipped leaf with no justified mode. Check complete and partial retry with unchanged siblings, and fork and review holds.",
      "expected": "The trusted gate credits only current exact proof. Changed/held/unproven evidence blocks green even if child jobs report success. Partial retry uses the actual intact producing attempt and rerun admission uses a fresh snapshot.",
      "check": "full-ci-gate_test.py through evaluate_pull and reconcile_pull with realistic attempt history and captured app status write. Include negative controls for ignored SSO requirements and contradictory leaf failure.",
      "surfaces": []
    },
    {
      "id": "reuse-compatibility-and-rollback",
      "ac": ["AC-CI-QUICK-REUSE-001.2", "AC-CI-QUICK-REUSE-002.1", "AC-CI-QUICK-REUSE-002.2"],
      "owner": "02-suite-verdicts",
      "verification_kind": "simulated",
      "setup": "Use current main routing and a cross-repository PR shaped like #6245: external source repository, open main PR, exact source head and two-parent test merge. Include a request label and no-label control, an empty mode variable, held quick evidence, failed/cancelled/retried producers, and a fresh-execution rollback control.",
      "action": "Evaluate the current full-ci event expression for the fork on the request-label event, with no request label, and after a push retaining the label. Check the absent-mode behavior, held fork admission, stale and cancelled producer evidence, partial retry, main push, merge-group and manual gate controls. Remove the caller locator and verify the full leaf runs fresh. Keep future combined checks for any later routing or cancellation change separate.",
      "expected": "Current main policy remains authoritative: the review-first caller starts only on its current mode and label conditions, and missing mode or label does not create reuse authority. Held, failed, cancelled, stale or superseded evidence cannot skip a leaf. A missing caller locator restores fresh execution; path exemptions remain distinct. Main, merge-group and manual controls retain their existing gate behavior. No future combined routing/cancellation checks are claimed by this candidate.",
      "check": "Run ci-gates_test.py and full-ci-gate_test.py. The added fixtures cover a #6245-shaped fork with and without the label, absent mode, a held fork, cancelled producer evidence and fresh rollback; existing cases cover retained-label push, current main/merge-group/manual routing, stale evidence, failed admission and partial retry. Record the current event decisions and leaf modes.",
      "surfaces": []
    },
    {
      "id": "reuse-exact-step-collector",
      "ac": ["AC-CI-QUICK-REUSE-001.3", "AC-CI-QUICK-REUSE-002.1"],
      "owner": "02-suite-verdicts",
      "verification_kind": "simulated",
      "setup": "Declare exact backend lint and frontend build step obligations and an unaffected full Go artifact obligation.",
      "action": "Read the collector receipts for reused and fresh leaves. Try a successful aggregate paired with a missing or skipped exact step, a mismatched producer attempt, a stale full-run report and the original workflow definition.",
      "expected": "The collector reports the executing run/job/attempt and actual successful step. Unsupported reports or stale evidence remain blocked. Fresh Go reports resolve from the original full-suite producer.",
      "check": "Extend scripts/ci_evidence_test.py using the collector's existing read-only API fixture.",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the forged or obsolete reuse fixture, then batch the workflow,
report and exact-step tests on the settled inputs. Compare security audit
findings against main, including when zizmor reports known findings. Require
no new findings in the affected workflows. Record exact outputs in Results.

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/frontend-tests-workflow-contract_test.py
node --test .github/scripts/frontend-timings.test.mjs
python3 scripts/ci_evidence_test.py
python3 .github/scripts/lint-action-pinning_test.py
python3 scripts/check-workflows.py .github/workflows/{backend-tests,frontend-tests,full-ci,full-ci-gate}.yml
zizmor --offline .github/workflows
git diff --check
```

After separately authorized deployment, compare ordinary eligible and
fallback runs using the read-only reproduction in the plan. Track wall
time and occupancies by job, running pool and attempt. Absence of hosted
observations leaves runtime savings unmeasured.

## Files likely touched

- `.github/workflows/full-ci.yml`, `.github/workflows/backend-tests.yml`,
  `.github/workflows/frontend-tests.yml`.
- `.github/scripts/full-ci-gate.py`, its test, `.github/scripts/ci-gates_test.py`
  and the two suite contract tests.
- `scripts/ci_evidence.py` and its test for the exact leaf step boundary.

## Dependencies

Order 01. Deploy the strict reader alongside the caller, with reader
support present on the trusted publisher before a candidate can skip a leaf.

## Risks

A broad skip allowance could greenlight missing work. The frontend verdict
could also pass without ever reconciling fresh shard reports. Test both
with otherwise complete success cases to make the failures observable.

## Parallelism

`sequential`

## Inputs

Quick check reuse design, Order 01 evidence, parent/suite gate contracts
and exact hosted step receipt rules.

## Results

```json
[
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "703c84049552b0f43267f0959c28d9f9d4bef63b37fb9ddeeecbfc07c2ad94ff",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0)."
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "703c84049552b0f43267f0959c28d9f9d4bef63b37fb9ddeeecbfc07c2ad94ff",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0)."
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "703c84049552b0f43267f0959c28d9f9d4bef63b37fb9ddeeecbfc07c2ad94ff",
    "observed": "Blocked before the combined transition fixture. origin/main is 86ce6fefd4e676662ab45f46fb5ba54d8c415885; no open PR matching the label-only routing package is listed, while cancellation PR #6310 remains open. The parent sequencing requires the combined fork label transition, missing mode variable, retained label after push, retries and cancellation races after those shared changes are integrated. These cases were not run against the absent combined candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/remote-main.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/routing-pr-query.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/cancellation-pr-6310.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/remote-main.log": "a7731689076fb2ec489f1cb4c8ca131297b6aaf8ac73aa6318b2fef9cf9a384c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/routing-pr-query.json": "37517e5f3dc66819f61f5a7bb8ace1921282415f10551d2defa5c3eb0985b570",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/cancellation-pr-6310.json": "9db12d5598681d1141f21f01abbc4c13a5e7f4d9e2f457e36dbace8506ba4f4f"
    },
    "verdict": "blocked"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "703c84049552b0f43267f0959c28d9f9d4bef63b37fb9ddeeecbfc07c2ad94ff",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0)."
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Historical attempt superseded; complete original receipt remains in the private archive (sha256 023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0).",
    "observed": "Historical result preserved in the private archive; later attempts cover the current contract.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json": "023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 8,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "c700239d74d0a090ebbd7d2e0ce7b1a273ee485fabfa1951a7bacf5ab166a7d9",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "Full reuse, mixed fresh/reused verdicts, report preservation, timing evidence and required verdict controls passed. Gate and suite tests passed 172/24; workflow contracts passed 35/17; timing passed 9; action pinning passed 11. Zizmor reported the same 12 identifier/path pairs on candidate and origin/main, with no additions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-current.stderr",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-status.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-gates.log": "b02e33b156b079be340bc8a27fe5dcc8ab4647e519f9480b9d3340e60208c1f1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log": "4bf2c408cb299f4f7e609307c841e3584cef40e6f1e2ea9685dfde61e2baa1f9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-current.json": "082c84c62a8c52629cd283408557b2f8ee71ebdaea607461967add30c151a60a",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-current.stderr": "216c8ee12efc09469453894a73f507d2ef9ca001dd2e9ad521ba7500a44cb2cd",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-comparison.log": "a3c4468aecd5cf941ca0761ec6cb0668a9ed9ee4f62e3c6bca7d946a8b06f363",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-status.log": "dddec7c368ec60b4c2e1b458868e8d644f3761d9194e4b4b3639dcd033f6c23e"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 8,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "c700239d74d0a090ebbd7d2e0ce7b1a273ee485fabfa1951a7bacf5ab166a7d9",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "The full gate passed 172 tests, including mid-read supersession/retry publisher controls. Exact evidence collection passed 30 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-evidence.log": "cb278696e2b8272b32d8e2ebea96ae21cabee393a59f8bf4ed99ab1c37321df3"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 8,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "c700239d74d0a090ebbd7d2e0ce7b1a273ee485fabfa1951a7bacf5ab166a7d9",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "Fork, retained-label push, absent-mode, retry, cancellation, rollback, main, merge-group and manual controls passed in gate/suite tests (172/24). The cleanup backend blob pin matches the restored workflow. Zizmor has no new identifier/path pairs versus origin/main.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-status.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-gates.log": "b02e33b156b079be340bc8a27fe5dcc8ab4647e519f9480b9d3340e60208c1f1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-comparison.log": "a3c4468aecd5cf941ca0761ec6cb0668a9ed9ee4f62e3c6bca7d946a8b06f363",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/zizmor-status.log": "dddec7c368ec60b4c2e1b458868e8d644f3761d9194e4b4b3639dcd033f6c23e"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 8,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "c700239d74d0a090ebbd7d2e0ce7b1a273ee485fabfa1951a7bacf5ab166a7d9",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "Exact-step and attempt collector tests passed 30; the full gate passed 172 and the admission backend lint workflow test passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/admission-backend-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/ci-evidence.log": "cb278696e2b8272b32d8e2ebea96ae21cabee393a59f8bf4ed99ab1c37321df3",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/admission-backend-lint.log": "336abc6f16851263670ed678b9a2aab5c714b33a154a17f3dae7ebfd6b61966f"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 9,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "4eb9758a2485f753f1cfb4adb19887e1d7e528946b4414a392842072e991ee3f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The full gate and suite gate passed 172 and 24 tests; the exact-step collector passed 31. Existing workflow contracts, timing, pinning and workflow validation remain valid for unchanged files. Restored design text preserves report, revalidation, budget and fresh-fallback requirements.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log": "511e0639d40d543b46b38f5a3f9e452de67d27f74a164dc3ada30320ebd61933",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log": "85a840b6447c539822ff5b202b84e27b74af5d439bb5b03ff9f59723b6076854",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log": "9c6fac0eeb84b78e9e5d5ffbfa38384158dd95cb4efda05be238771243073e46",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log": "4bf2c408cb299f4f7e609307c841e3584cef40e6f1e2ea9685dfde61e2baa1f9",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log": "68a2ce484bcb09ac01871a91b64aed498fe73c745e5dadfe963e540272934f59",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 9,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "4eb9758a2485f753f1cfb4adb19887e1d7e528946b4414a392842072e991ee3f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The full gate and suite gate passed 172 and 24 tests. Collector readback passed 31 tests, including wrapped Contents API content decoding and producer lookup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log": "511e0639d40d543b46b38f5a3f9e452de67d27f74a164dc3ada30320ebd61933",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log": "85a840b6447c539822ff5b202b84e27b74af5d439bb5b03ff9f59723b6076854"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 9,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "4eb9758a2485f753f1cfb4adb19887e1d7e528946b4414a392842072e991ee3f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "Fresh/legacy fallback and rollback gate fixtures passed in the 172-test suite; child revalidation and bounded query-budget requirements are restored in the design. Docs validation and full specification lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-gates.log": "511e0639d40d543b46b38f5a3f9e452de67d27f74a164dc3ada30320ebd61933",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log": "68a2ce484bcb09ac01871a91b64aed498fe73c745e5dadfe963e540272934f59",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 9,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "4eb9758a2485f753f1cfb4adb19887e1d7e528946b4414a392842072e991ee3f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The exact-step collector passed 31 tests, including wrapped Contents API readback for the reused backend producer; the gate suite passed 172 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log": "85a840b6447c539822ff5b202b84e27b74af5d439bb5b03ff9f59723b6076854",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 10,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "03d4624050e2df2af68148337aa10e20d93e50827040c3c005f05144e8422d83",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "Suite gate passed 24 tests; backend/frontend workflow contracts passed 35/17; frontend timing passed 9. Existing report guards and suite verdict paths remain green.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log": "bab4dba6f90be425c19c5cd7143ead66d8c0771d2807464f44aa8d3363ccef33",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log": "eb44b27b9bec1f714dc36cc19b332676c0ae25f49ccaac05779557743d717503",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log": "166f7694d618f5e9a0c932b96472c2ea1e435786e179ddfb9b9c577c9b045f44",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log": "0b24f7bf5a358ff058576785c327ea8884ec1a7418183fc2f79a06df8dfb84ba"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 10,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "03d4624050e2df2af68148337aa10e20d93e50827040c3c005f05144e8422d83",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "The full CI gate passed 172 tests, including mid-read supersession and retry freshness controls; the trusted publisher does not accept evidence invalidated during inspection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 10,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "03d4624050e2df2af68148337aa10e20d93e50827040c3c005f05144e8422d83",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "The full gate and suite gate passed 172/24 tests, covering stale/failed/retried evidence and fresh rollback controls. Documentation and full specification validation passed; later routing/cancellation integration remains a separate check.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/docs-validate-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/spec-lint-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log": "bab4dba6f90be425c19c5cd7143ead66d8c0771d2807464f44aa8d3363ccef33",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/docs-validate-current.log": "520772dd7b4b82799744e76974f1023a0a3ec840d1412c01fe9d35c9bb79d7bd",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/spec-lint-current.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 10,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "03d4624050e2df2af68148337aa10e20d93e50827040c3c005f05144e8422d83",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "The exact-step collector passed 31 tests, including wrapped Contents API Base64 readback; the full gate passed 172 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-evidence-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-evidence-current.log": "713ba396ed2d730098bc9cdb4dbe3e4fead72138b9f644abc8e759725a362b66",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 11,
    "revision": "d19fa3292c0338b32583ee77240938b28377bb87+dirty",
    "digest": "e80e4dbf1f74b3dea55b965cc9d6803989c51c72c734b4414af3ce357481ffd6",
    "resolution": "Added the required acceptance-criterion coverage annotation to the restored collector test. Only that test comment changed after attempt 10; the focused collector test passed again on the current PR head.",
    "observed": "Suite gate passed 24 tests; backend/frontend workflow contracts passed 35/17; frontend timing passed 9. The collector test annotation changes no runtime or workflow behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log": "bab4dba6f90be425c19c5cd7143ead66d8c0771d2807464f44aa8d3363ccef33",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log": "eb44b27b9bec1f714dc36cc19b332676c0ae25f49ccaac05779557743d717503",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log": "166f7694d618f5e9a0c932b96472c2ea1e435786e179ddfb9b9c577c9b045f44",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log": "0b24f7bf5a358ff058576785c327ea8884ec1a7418183fc2f79a06df8dfb84ba"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 11,
    "revision": "d19fa3292c0338b32583ee77240938b28377bb87+dirty",
    "digest": "e80e4dbf1f74b3dea55b965cc9d6803989c51c72c734b4414af3ce357481ffd6",
    "resolution": "Added the required acceptance-criterion coverage annotation to the restored collector test. Only that test comment changed after attempt 10; the focused collector test passed again on the current PR head.",
    "observed": "The full CI gate passed 172 tests, including mid-read supersession and retry freshness controls. The criterion annotation changes no publisher input or behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 11,
    "revision": "d19fa3292c0338b32583ee77240938b28377bb87+dirty",
    "digest": "e80e4dbf1f74b3dea55b965cc9d6803989c51c72c734b4414af3ce357481ffd6",
    "resolution": "Added the required acceptance-criterion coverage annotation to the restored collector test. Only that test comment changed after attempt 10; the focused collector test passed again on the current PR head.",
    "observed": "The full gate and suite gate passed 172/24 tests, covering stale/failed/retried evidence and fresh rollback controls. Documentation and full specification validation passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/docs-validate-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/spec-lint-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-gates-current.log": "bab4dba6f90be425c19c5cd7143ead66d8c0771d2807464f44aa8d3363ccef33",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/docs-validate-current.log": "520772dd7b4b82799744e76974f1023a0a3ec840d1412c01fe9d35c9bb79d7bd",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/spec-lint-current.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 11,
    "revision": "d19fa3292c0338b32583ee77240938b28377bb87+dirty",
    "digest": "e80e4dbf1f74b3dea55b965cc9d6803989c51c72c734b4414af3ce357481ffd6",
    "resolution": "Added the required acceptance-criterion coverage annotation to the restored collector test. Only that test comment changed after attempt 10; the focused collector test passed again on the current PR head.",
    "observed": "The exact-step collector passed 31 tests after adding the criterion annotation, including wrapped Contents API Base64 readback; the full gate passed 172 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-evidence-review-fix.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/ci-evidence-review-fix.log": "f7f91ef7590eca781d993d10f5aadc8b27b9f847ad7c049c4731935d68ee500a",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652"
    },
    "verdict": "pass"
  }
]
```
