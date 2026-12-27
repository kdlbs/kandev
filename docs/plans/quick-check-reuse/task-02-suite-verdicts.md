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
    "observed": "The gate and suite tests passed (141 and 23 tests); backend and frontend workflow contracts passed (35 and 17); frontend-timings passed 9; workflow checks accepted all four workflows. Fixtures prove both-leaf reuse, one fresh and one reused leaf, retained frontend shard/report reconciliation, and required SSO verdicts. zizmor 1.25.2 found 12 findings in both current and main; the identifier/path sets match with no added pairs. actionlint was unavailable, so scripts/check-workflows.py checked YAML and supported embedded scripts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-main.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log": "3819e44ad08ea3bf70534a5090c0921c5e53a95e18edb1d766548cc696361a54",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/ci-gates.log": "753f240ba9e31f66d2a2063344dc7a9bcb515ca65aa7142862503a50ace0a911",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log": "316d5f891df9b8287c1b8d84c448866fdee972205a619aa8e02affaf2ceb8ac9",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log": "707d17a2ecf45983575cc9d2d20fe00349a2d6d7cf4702da14f6835a9115eaa6",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-timings.log": "0c80ed85679075300238c2f43ba8224082d56068c6012ed2c2feb5bf80af370d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/action-pinning.log": "402aba73ebd71a477a8460cdc17415ae1e22646027c6f7faf84edc46a4c19306",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-comparison.log": "adbf3561ba93699c73c7c44f227f7339a4cf190b130f790dbcb62f9679312e3f",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-current.json": "ddded9e7821be20e3d94236fdecf78aa839fad31a66e988d9a960a3118fe0dd2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/zizmor-main.json": "e9dcfa75efa361c9225b504ea720ce2d5caa229890c571f6f2a992bfbad09060",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/diff-check.log": "909edd6e679b316fa72f0c611b47e743b08e1200172d7705cef3a6126497b6b1"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "703c84049552b0f43267f0959c28d9f9d4bef63b37fb9ddeeecbfc07c2ad94ff",
    "observed": "python3 .github/scripts/full-ci-gate_test.py passed 141 tests. Reconciliation publishes both reused leaves on current proof, holds when the producer is invalidated, preserves mixed fresh/reused coverage and SSO, rejects failed or skipped leaf claims, and keeps the actual successful attempt across partial retry.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log": "3819e44ad08ea3bf70534a5090c0921c5e53a95e18edb1d766548cc696361a54"
    },
    "verdict": "pass"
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
    "observed": "python3 scripts/ci_evidence_test.py passed 30 tests; node --test .github/scripts/full-ci-admission.test.cjs scripts/backend-lint-workflow.test.mjs passed 46. Exact backend lint and frontend build receipts resolve to the original direct producer run/job/attempt after validated reuse; failed child readback remains blocked, and fresh Go evidence stays with the full producer.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/admission-backend-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/ci-evidence.log": "a301dc5f9f1d027727c5c14bdcf65bd94c5eab530fc3ab266394a94c8314578e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/admission-backend-lint.log": "7f3d1553738350f9d5a0626faf977d54652f27e1220110146fb74571868e751a"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Attempt 1 is retained but stale after the parent changed compatibility coverage to current main routing. Re-ran the report, suite and security checks against the revised candidate.",
    "observed": "The gate/suite tests passed (145/24); backend/frontend workflow contracts passed (35/17); frontend-timings passed 9 and action pinning passed 11. Workflow checks accepted all four files; actionlint was unavailable. The current workflow security audit and main each contain 12 findings with matching identifier/path sets and no additions. Full and mixed fresh/reused verdicts, frontend shard reconciliation and required SSO remain covered. Future changed-routing/cleanup combined tests are not claimed here.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-main.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-gates.log": "61ffcdf4e254f5836ceb9303ea24fd545125ee2fa11ab54f318c1999fdf7201e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log": "3fd6a998d449e7e927fde22cd72d90fdfbbf3ed48c76bbebba302f398a3f6ddb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log": "938170522077765b26f6292b200d0dbc0f8d4d0557fa800d07bbf54446c026ff",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-timings.log": "dce8965690b6a8148151d2b68338990f7c7849fc08addfef8323672547794fbb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/action-pinning.log": "8f7ea56af8af0a7045eccab06dd5bbff4d47427794a5200891c4faf0142f2dc0",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-comparison.log": "adbf3561ba93699c73c7c44f227f7339a4cf190b130f790dbcb62f9679312e3f",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-current.json": "ddded9e7821be20e3d94236fdecf78aa839fad31a66e988d9a960a3118fe0dd2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-main.json": "e9dcfa75efa361c9225b504ea720ce2d5caa229890c571f6f2a992bfbad09060",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/diff-check.log": "78ea4dc689493226e745f2f65cddde85a6572245de5d2770a068be24c6bcdb62"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Attempt 1 is retained but stale after the parent changed compatibility coverage. Re-ran publisher and exact-readback evidence against the current-policy candidate.",
    "observed": "The Full CI gate suite passed 145 tests, ci_evidence passed 30 and Node admission/backend lint passed 46. Publisher fixtures credit current proof, reject stale or failed proof, preserve fresh/reused siblings and required SSO, and retain the actual successful producer attempt on partial retry. The call-path review found no runtime dependency on unpublished routing or cleanup code.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/call-path-review.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-evidence.log": "b35bf6c8497a196d60f93f0d8950b9c0d6f3bbeb32a5df11e7f55d188dcd5e29",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log": "e198f0e736ca3cbd4458f59a7c62ff3494fa7f72b49f5ac30e9ab0c92f11f1fc",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/call-path-review.log": "bc41ddf255961727f311c2e82114c8c32366d1e25a8a8de41298e4e74a4163c7"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Attempt 1 remains blocked as history under the parent's earlier sequencing preference. The parent then authorized the current-main scope because no runtime dependency exists. Replaced that scenario with current-policy checks and retained the future combined routing/cleanup obligation as a separate publication requirement for whichever package lands second.",
    "observed": "The cross-repository #6245-shaped fork fixture covers the run-full-ci label event, no-label control, absent/false mode and retained label after push. Held fork quick evidence emits no admission or locator; cancelled, held, stale and newer-failed producers cannot supply reuse; partial retry keeps the original successful attempt; removing the parent locator returns fresh execution. Existing cases retain main, merge-group and manual behavior. The call-path review confirms no runtime dependency on unpublished routing or cleanup code. Future combined changed-package tests remain unrun and are not claimed as passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/call-path-review.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-gates.log": "61ffcdf4e254f5836ceb9303ea24fd545125ee2fa11ab54f318c1999fdf7201e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/call-path-review.log": "bc41ddf255961727f311c2e82114c8c32366d1e25a8a8de41298e4e74a4163c7"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "5f1aaf218bd3d2ce770acb2541cd258dac6f01cddb48b9d103fabd0c12692208",
    "resolution": "Attempt 1 is retained but stale after the parent revised the compatibility scenario and its input set. Re-ran the exact-step collector and related gate checks.",
    "observed": "python3 scripts/ci_evidence_test.py passed 30 tests; Node admission/backend lint passed 46; the Full CI gate suite passed 145. Reused backend lint/frontend build obligations resolve to the original producing run/job/attempt after independent readback, failed child verdicts remain blocked, and fresh Go evidence stays with the full producer.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/ci-evidence.log": "b35bf6c8497a196d60f93f0d8950b9c0d6f3bbeb32a5df11e7f55d188dcd5e29",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log": "e198f0e736ca3cbd4458f59a7c62ff3494fa7f72b49f5ac30e9ab0c92f11f1fc",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Earlier results are retained as history; review fixes changed the suite design digest. The fresh run covers the resolved #6310 cleanup integration and current main routing. No unpublished label-only routing transition is claimed.",
    "observed": "The Full CI gate and suite tests passed 167 and 24; backend/frontend contracts passed 35/17; frontend timings passed 9; action pinning passed 11. Workflow checks accepted the five target workflows (actionlint unavailable). The current and main zizmor snapshots remain equal by finding identifier/path; the audit reports findings and is recorded as baseline-equal, not clean. Mixed fresh/reused verdicts, shard evidence, SSO and exact producer readback remain covered.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/diff-check.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-main.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-gates.log": "f14ee7b32fd8655dce31f58afb8ff010e527c55efdbd072339bb1380b4cfec3a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log": "f265895914fa49e9517003af3071c248ec9b35fd66163565a34c91234ed00ecb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log": "fe719bc3c301bde2c27be375427b4c489c882545b59da59d20d0c4a5ef9d9bf2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-timings.log": "37e8d59cc44dd31bdf516235a19229a4b42267f609ddc4eda1cc6c9a7dc0db0e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log": "216eb3bb2dc681f146547679d1b686dc4f7b9ae5d80fc4389dd76f8be1417c82",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log": "bf1210e38aa36648ece6252b4d4504f268eb909a53867f53d0fee33db27bc106",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/diff-check.log": "3c696c094e2a1323fa00cf0974a861af0cd6824b1672248c1d12791a70a61e4e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-comparison.log": "adbf3561ba93699c73c7c44f227f7339a4cf190b130f790dbcb62f9679312e3f",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-current.json": "ddded9e7821be20e3d94236fdecf78aa839fad31a66e988d9a960a3118fe0dd2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/zizmor-main.json": "e9dcfa75efa361c9225b504ea720ce2d5caa229890c571f6f2a992bfbad09060"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Earlier results are retained as history; review fixes changed the suite design digest. The fresh run covers the resolved #6310 cleanup integration and current main routing. No unpublished label-only routing transition is claimed.",
    "observed": "The Full CI gate suite passed 167 tests, ci_evidence passed 31 and Node admission/backend lint passed 46. Regression coverage exercises producer changes before child scheduling, mandatory request checks after optional-query exhaustion, fresh/path-exempt rollback readback and strict reused-marker rejection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-evidence.log": "63dfdc9a5676c097c82ec432be0a8664924386745b2d54b799b0c61bafbace57",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log": "ce0e886ed21551e0287c70004769e9997064b6c5d65a6533b15006e3cb56ca22"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Earlier results are retained as history; review fixes changed the suite design digest. The fresh run covers the resolved #6310 cleanup integration and current main routing. No unpublished label-only routing transition is claimed.",
    "observed": "The current-policy #6245-shaped fork controls, request-label/no-label/retained-label behavior, absent mode, main/merge-group/manual paths, failed/cancelled/stale/retried evidence and fresh rollback passed. The cleanup definition test confirms #6310 pins match exact current workflow blobs. Fresh and path-exempt readback survives removing the parent locator; reused evidence still requires the handoff. No combined unpublished routing or future cancellation package checks are claimed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-gates.log": "f14ee7b32fd8655dce31f58afb8ff010e527c55efdbd072339bb1380b4cfec3a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log": "f265895914fa49e9517003af3071c248ec9b35fd66163565a34c91234ed00ecb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log": "fe719bc3c301bde2c27be375427b4c489c882545b59da59d20d0c4a5ef9d9bf2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log": "bf1210e38aa36648ece6252b4d4504f268eb909a53867f53d0fee33db27bc106",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log": "216eb3bb2dc681f146547679d1b686dc4f7b9ae5d80fc4389dd76f8be1417c82"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 3,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "c78f925b06f18522b139b93865e4275ae302d57e0821ff0ea9729fe33f4985c3",
    "resolution": "Earlier results are retained as history; review fixes changed the suite design digest. The fresh run covers the resolved #6310 cleanup integration and current main routing. No unpublished label-only routing transition is claimed.",
    "observed": "scripts/ci_evidence_test.py passed 31 tests, Node admission/backend lint passed 46, and the Full CI gate suite passed 167. The collector regression reads line-wrapped Contents API Base64 through the shared workflow reader while retaining size/blob identity validation; exact-step receipts still bind to the original producer job and attempt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/ci-evidence.log": "63dfdc9a5676c097c82ec432be0a8664924386745b2d54b799b0c61bafbace57",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log": "ce0e886ed21551e0287c70004769e9997064b6c5d65a6533b15006e3cb56ca22",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence and consumer/publisher regressions for a newer failed run and a failed retry during readback.",
    "observed": "The Full CI gate and suite tests passed 171 and 24; backend/frontend workflow contracts passed 35 and 17; frontend timings passed 9. Current and main workflow audits each found 12 findings with identical identifier/path sets and no new pairs; the new gate fence does not alter workflow definitions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-main.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-gates.log": "d499980c1079228ecf121114a800d09a836db2f71c84ce7f03b7db3974a1a4bd",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log": "42b7a4d26433cd0467aa94489c3aa5e3e6ef313806eb64211b8c6226c8c52785",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log": "9eb929715e09dab33093165c3270151a1a39b215b1f2fde18923d4ace385fd8d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-timings.log": "10ab075b767e4e8422b24869b3802554236493cb3a78d56eaf1a85dad00ebd34",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-comparison.log": "1682bfc62dedc0f722ba7da08cb2b4b2f1756f995d53ddaf585a75adf918b72f",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-current.json": "082c84c62a8c52629cd283408557b2f8ee71ebdaea607461967add30c151a60a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-main.json": "e9dcfa75efa361c9225b504ea720ce2d5caa229890c571f6f2a992bfbad09060"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence and consumer/publisher regressions for a newer failed run and a failed retry during readback.",
    "observed": "The Full CI gate suite passed 171 tests, including the four focused regressions. The reviewer fixture publishes pending, selects fresh execution, and sees the newer failure on the next evaluation. ci_evidence passed 31 and Node admission/backend lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/reviewer-fixture.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log": "68f8c2ede9fdbe406dfb5257862f9c0f0e2c1bf507b9da8233a54b85244601e6",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/reviewer-fixture.log": "65ded736e6b7d97e7f0ae78bd9014e5bee09c53e47fa5399842032bd1dd1a129",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-evidence.log": "139664512bc3aafdcef2085550e09b420d1988238950299cb0ba9bf3767f071a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log": "82241c8d5fbcfa0811cb1c0aa0e76b94201eae5821f261ea1be995b0cceed7f4"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence and consumer/publisher regressions for a newer failed run and a failed retry during readback.",
    "observed": "Current-policy fork, main, merge-group, manual, failed/cancelled/stale/retried evidence, rollback, cleanup-pin and supersession controls passed in the Full CI gate suite. ci-gates passed 24, backend/frontend contracts 35/17, action pinning 11, and the workflow checker accepted the selected workflows. Current/live-base merge checks were conflict-free with disjoint changed paths.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/base-compatibility.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-comparison.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-current.json",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-main.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-gates.log": "d499980c1079228ecf121114a800d09a836db2f71c84ce7f03b7db3974a1a4bd",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log": "42b7a4d26433cd0467aa94489c3aa5e3e6ef313806eb64211b8c6226c8c52785",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log": "9eb929715e09dab33093165c3270151a1a39b215b1f2fde18923d4ace385fd8d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/action-pinning.log": "47db5a0f384f3e768466fb1ade63157d70557c303461bb9b7b23ffd03eb089fb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/base-compatibility.log": "e069504855f9330c62b87fa9ede72ad5156ff83f9e2378bfca63c089b2415862",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-comparison.log": "1682bfc62dedc0f722ba7da08cb2b4b2f1756f995d53ddaf585a75adf918b72f",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-current.json": "082c84c62a8c52629cd283408557b2f8ee71ebdaea607461967add30c151a60a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/zizmor-main.json": "e9dcfa75efa361c9225b504ea720ce2d5caa229890c571f6f2a992bfbad09060"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 4,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "b49d8a5728517d88b283b67b27730e455d4a396787e99b3ed474d329d5a1a7ed",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence and consumer/publisher regressions for a newer failed run and a failed retry during readback.",
    "observed": "scripts/ci_evidence_test.py passed 31 tests, Node admission/backend lint passed, and the Full CI gate suite passed 171. Exact-step receipts and blob/size checks remain covered; the new freshness fence invalidates both consumer and publisher reuse evidence when a producer run changes during its job-history read.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/ci-evidence.log": "139664512bc3aafdcef2085550e09b420d1988238950299cb0ba9bf3767f071a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log": "82241c8d5fbcfa0811cb1c0aa0e76b94201eae5821f261ea1be995b0cceed7f4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log": "68f8c2ede9fdbe406dfb5257862f9c0f0e2c1bf507b9da8233a54b85244601e6"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "Fresh and reused verdicts, missing shard reports, timing evidence and artifact checks passed. The previous workflow security comparison still applies because both workflow trees are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gates.log": "0ab80819d9b4775d0676ea371de8a688d3b509bef8fde5f2110cda484735d9c0",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "Publisher denied superseded proof and passed fresh and legitimate reused evidence controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/evidence.log": "1975c5faefec677e65832dd21fa554c77114bc5ee36f36812c80da50f093a749"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "Current routing, fork, cleanup #6245, retry, cancellation, rollback, main, group and manual controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/pin.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gates.log": "0ab80819d9b4775d0676ea371de8a688d3b509bef8fde5f2110cda484735d9c0",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/pin.log": "102db07897b2e12b1e5a2f429e6dcdaaad4507cf5f3ce5f9cd46620b8930022a"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 5,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "948daee122ecf8b6ea7f5a26249b96987cbe5dca991fbffa292a270d948433c4",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "The collector checked executing steps and attempts, rejected missing or stale proof and verified wrapped workflow content.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/evidence.log": "1975c5faefec677e65832dd21fa554c77114bc5ee36f36812c80da50f093a749",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "Fresh and reused verdicts, missing shard reports, timing evidence and artifact checks passed. The previous workflow security comparison still applies because both workflow trees are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gates.log": "acb528e85b5707b1ef0da3cacaee3be3be47da4a306df370e9b62307f277b7b1",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "Publisher denied superseded proof and passed fresh and legitimate reused evidence controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/evidence.log": "fa52fbc9442bc17b7826ac5ac13c97367ac28899b8de206c67a04fe11efe0158"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "Current routing, fork, cleanup #6245, retry, cancellation, rollback, main, group and manual controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gates.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/pin.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gates.log": "acb528e85b5707b1ef0da3cacaee3be3be47da4a306df370e9b62307f277b7b1",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/pin.log": "102db07897b2e12b1e5a2f429e6dcdaaad4507cf5f3ce5f9cd46620b8930022a"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 6,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "6ec2e69c36fcf55cb03b482b60f12df89285dea2015ecc2a8fb6b7861e131236",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "The collector checked executing steps and attempts, rejected missing or stale proof and verified wrapped workflow content.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/evidence.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/evidence.log": "fa52fbc9442bc17b7826ac5ac13c97367ac28899b8de206c67a04fe11efe0158",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281"
    },
    "verdict": "pass"
  },
  {
    "id": "full-reuse-keeps-reports",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Mixed fresh and reused verdicts, report preservation, publisher evidence, action pinning, workflow validation, and baseline security comparison passed. zizmor reported the same 12 finding and path pairs on candidate and origin/main. actionlint is unavailable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/zizmor-comparison.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-gates.log": "a3b43da3794b50f464dd000b55a6d8690af156904ddb0314c636f32c9611ed86",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log": "c7dc8cfa0c24a5eee45c073861229df582c912f8252a01470fa5a3bbaace4c5e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log": "837075977bcb1b6c115c621296c75d898d5a9d4c21f4316b80fa8af2bbe05dae",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-timings.log": "a22e9299ce6afe1ba39bd311a34a885fab1df372bbe9a1ec97a49ed0759424fe",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/action-pinning.log": "b655f948c2d378651232529339a83eb188cdc0ae26baf6ea75745ee59ea3cacd",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/zizmor-comparison.log": "7499d050403634608ac1d980abe3775f8da6a9d356ec2cae1ba643b1b75ebe56"
    },
    "verdict": "pass"
  },
  {
    "id": "publisher-recheck-reuse",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Publisher readback passed for fresh and reused evidence and denied superseded proof. Exact evidence collection tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-evidence.log": "0af54aa7d684182e83e8f5c2a0f045aa16e2b49dae089b6def8b7fa51a11e8ff"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-compatibility-and-rollback",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Fork, retry, cancellation, rollback, main, merge-group, manual, and cleanup fallback controls passed with the merged cleanup workflow pin. No new zizmor findings were reported.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-gates.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/zizmor-comparison.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-gates.log": "a3b43da3794b50f464dd000b55a6d8690af156904ddb0314c636f32c9611ed86",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log": "c7dc8cfa0c24a5eee45c073861229df582c912f8252a01470fa5a3bbaace4c5e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log": "837075977bcb1b6c115c621296c75d898d5a9d4c21f4316b80fa8af2bbe05dae",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/action-pinning.log": "b655f948c2d378651232529339a83eb188cdc0ae26baf6ea75745ee59ea3cacd",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/zizmor-comparison.log": "7499d050403634608ac1d980abe3775f8da6a9d356ec2cae1ba643b1b75ebe56"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-exact-step-collector",
    "attempt": 7,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "07a1d2559602adbd3e197914ddab652a4acb2fdb2898613b5fa94b0eb76a8da3",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Exact executed step and attempt collection passed, including missing and stale evidence rejection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/admission-backend-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/ci-evidence.log": "0af54aa7d684182e83e8f5c2a0f045aa16e2b49dae089b6def8b7fa51a11e8ff",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/admission-backend-lint.log": "a27553beda4f089ee6f3ac67cf1aa879e9e34ab6bdf9dc5a92f5f3cbf65196b4"
    },
    "verdict": "pass"
  }
]
```
