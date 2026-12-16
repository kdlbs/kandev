---
id: "01-runner-recovery"
specification_version: 1
title: "Recover interrupted generation once"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-WALKTHROUGH-RECOVERY-001
acceptance_criteria:
  - AC-CI-WALKTHROUGH-RECOVERY-001.1
  - AC-CI-WALKTHROUGH-RECOVERY-001.2
system_design:
  - ../../specs/ci/system-design/walkthrough-recovery.md
---

# Task 01: Recover interrupted generation once

## Summary

Recover the observed failure through a trusted completion workflow. Prove authorization and retry bounds with a fake GitHub API.

## In scope

Implement the dispatch helper, workflow permissions, live retry guards and contract tests. Register new checks with CI.

## Out of scope

Model selection and changes to artifact publication.

## Acceptance

- Exactly one generation job POST and verified output enables dependent publish and link.
- Zero dispatch for denied events and zero context submission after revocation.
- No second POST or incomplete publication and diagnostic reason visible.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/pr-walkthrough-recovery.yml",
    ".github/workflows/pr-walkthrough.yml",
    ".github/scripts/pr-walkthrough-recovery.py",
    ".github/scripts/pr-walkthrough-recovery_test.py",
    ".github/workflows/lint-action-pinning.yml",
    ".github/scripts/pr-walkthrough-workflow-contract_test.py",
    "docs/specs/ci/system-design/unified-contributor-pr-automation.md"
  ],
  "scenarios": [
    {
      "id": "recover",
      "ac": [
        "AC-CI-WALKTHROUGH-RECOVERY-001.1"
      ],
      "owner": "01-runner-recovery",
      "setup": "Incident job metadata with eligible PR and mocked GitHub responses",
      "action": "Deliver completion then simulate successful rerun",
      "expected": "Exactly one generation job POST and verified output enables dependent publish and link",
      "check": "python3 .github/scripts/pr-walkthrough-recovery_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    },
    {
      "id": "deny",
      "ac": [
        "AC-CI-WALKTHROUGH-RECOVERY-001.2"
      ],
      "owner": "01-runner-recovery",
      "setup": "Cancelled run, handled error, failed install or publication, ambiguous PR, stale head, disabled flag, draft, closed PR or revoked fork approval",
      "action": "Replay each event and change authorization again while queued",
      "expected": "Zero dispatch for denied events and zero context submission after revocation",
      "check": "python3 .github/scripts/pr-walkthrough-recovery_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    },
    {
      "id": "bounded",
      "ac": [
        "AC-CI-WALKTHROUGH-RECOVERY-001.2"
      ],
      "owner": "01-runner-recovery",
      "setup": "Duplicate delivery, manual rerun, failed second attempt and lost API response",
      "action": "Replay against updated run state and simulate transport failure",
      "expected": "No second POST or incomplete publication and diagnostic reason visible",
      "check": "python3 .github/scripts/pr-walkthrough-recovery_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    }
  ]
}
```

## Verification

Record passing cases and sanitized API request counts, target IDs and skip reasons for every scenario.

```bash
python3 .github/scripts/pr-walkthrough-recovery_test.py
python3 .github/scripts/pr-walkthrough-workflow-contract_test.py
git diff --check
```

## Files likely touched

- `.github/workflows/pr-walkthrough-recovery.yml`
- `.github/workflows/pr-walkthrough.yml`
- `.github/scripts/pr-walkthrough-recovery.py`
- `.github/scripts/pr-walkthrough-recovery_test.py`
- `.github/workflows/lint-action-pinning.yml`
- `.github/scripts/pr-walkthrough-workflow-contract_test.py`

## Dependencies

None.

## Risks

Replaying stale authorization could submit private context. Test revocation after dispatch.

## Parallelism

Sequential delivery avoids overlapping workflow contract test edits.

## Inputs

[Requirements](../../specs/ci/requirements/walkthrough-recovery.md) and
[design](../../specs/ci/system-design/walkthrough-recovery.md) for REQ-CI-WALKTHROUGH-RECOVERY-001. Reuse the walkthrough workflow contract fixtures.

## Results

```json
[
  {
    "id": "recover",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "a4ad443137d07bedb1bb0ecb4d2b72c90246bda7726039c82345f5bb50f9fe04",
    "observed": "15 recovery tests and 35 workflow contract tests passed. The incident metadata dispatched exactly one POST to /repos/kdlbs/kandev/actions/jobs/152951595587/rerun for source run 49658838758 attempt 1 after live refresh. The summary reported the target job and no token. Generation verification, publication generated gate, and link URL/head gates remain intact.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt": "c37ce99f55bbfa99d42128895918faf5a5c573b00e1c29eb97ac8395d570d026",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace.json": "b72e81a1468198391e8cbf29512b694b678a82bc2f47d69113927d77141ad6a1",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35"
    },
    "verdict": "pass"
  },
  {
    "id": "deny",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "a4ad443137d07bedb1bb0ecb4d2b72c90246bda7726039c82345f5bb50f9fe04",
    "observed": "15 recovery tests and 35 workflow contract tests passed. Disabled automation made zero API requests. Cancelled runs, handled model errors, failed install or publication, ambiguous or missing PR associations, stale/closed/draft heads, malformed data, unauthorized forks, and newer eligible runs produced zero POST requests with visible skip reasons. Revocation between initial read and refreshed read produced zero POST requests; the verify-live helper denied revoked forks and stale/draft/closed heads before context preparation.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt": "c37ce99f55bbfa99d42128895918faf5a5c573b00e1c29eb97ac8395d570d026",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace.json": "157a89844037ec51478a2771d6e2f1ac32071caccf99abb96e4ffb9f417952f1",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35"
    },
    "verdict": "pass"
  },
  {
    "id": "bounded",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "a4ad443137d07bedb1bb0ecb4d2b72c90246bda7726039c82345f5bb50f9fe04",
    "observed": "15 recovery tests and 35 workflow contract tests passed. Duplicate delivery after a successful rerun saw attempt 2 and skipped with zero additional POST requests. Manual attempt 2 skipped without dispatch. A lost rerun response retained exactly one POST and reported a sanitized API failure without secret or payload. Recovery concurrency serializes by source run ID without cancelling active work; only the trusted recovery job has actions write.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test.txt": "c37ce99f55bbfa99d42128895918faf5a5c573b00e1c29eb97ac8395d570d026",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace.json": "0bf1d0515a0073c0b653ea0ad13e14d158d8d847ef3d605d41793f9ac43a02be",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35"
    },
    "verdict": "pass"
  },
  {
    "id": "recover",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "0a09a0d3c763ae40c2c31de4fd07c1b86cc5f01aa7ea9399414d1c0f0bc2776f",
    "resolution": "Bounded the superseded-run query with created>= source created_at and stopped pagination once the source run or an older run ID is reached.",
    "observed": "18 recovery tests and 35 workflow contract tests passed. The bounded run-history query dispatched exactly one POST to /repos/kdlbs/kandev/actions/jobs/152951595587/rerun for source run 49658838758 attempt 1 after live refresh. The probe's 2500-run history with the source followed by older IDs dispatched once instead of skipping with 'workflow runs response too large'. Publication and live-head link gates remain intact.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt": "917d37519895ee8679b89c9ebfed3407049e917192063ce55ead30b386955d6a",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt2.json": "c10b12b3d0c67e82fe4623e253ab17489b8d00617b93246b91f65bd61f575662",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt": "1c74698f869e22dd23783bc887cd3e6cf44bcee353cd2a5effb6fa83b79707a2"
    },
    "verdict": "pass"
  },
  {
    "id": "deny",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "0a09a0d3c763ae40c2c31de4fd07c1b86cc5f01aa7ea9399414d1c0f0bc2776f",
    "resolution": "Refreshed all deny and live-eligibility traces after the bounded-history change; no dispatch behavior regressed.",
    "observed": "18 recovery tests and 35 workflow contract tests passed. Disabled automation made zero API requests. Cancelled runs, handled model errors, failed install or publication, ambiguous or missing PR associations, stale/closed/draft heads, malformed data, unauthorized forks, and newer eligible runs produced zero POST requests with visible skip reasons. Revocation between initial and refreshed reads produced zero POST requests; verify-live denied stale/draft/closed heads and revoked forks before context preparation.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt": "917d37519895ee8679b89c9ebfed3407049e917192063ce55ead30b386955d6a",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt2.json": "8222e53106783d8872b9413d5db871f93ba065baf9715b735331a96dcca93ff1",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt": "1c74698f869e22dd23783bc887cd3e6cf44bcee353cd2a5effb6fa83b79707a2"
    },
    "verdict": "pass"
  },
  {
    "id": "bounded",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "0a09a0d3c763ae40c2c31de4fd07c1b86cc5f01aa7ea9399414d1c0f0bc2776f",
    "resolution": "Added large-history regressions for source-first, newer-eligible, and later-page source cases, and stopped pagination after the source boundary.",
    "observed": "18 recovery tests and 35 workflow contract tests passed. Large-history regressions covered source followed by older IDs (one page, one POST), newer eligible run before source (one page, zero POST, superseded reason), and source reached on page 2 (two pages, one POST). Duplicate delivery after rerun skipped at attempt 2 with one total POST; manual attempt 2 skipped; a lost POST response reported a sanitized failure with exactly one POST. Recovery concurrency remains serialized by source run ID with actions write only on the trusted recovery job.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt2.txt": "917d37519895ee8679b89c9ebfed3407049e917192063ce55ead30b386955d6a",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt2.json": "b2f4af7174019dc878bfc77d2d515877a45ecf256529a3274a3b25d62d61743e",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt2.txt": "1c74698f869e22dd23783bc887cd3e6cf44bcee353cd2a5effb6fa83b79707a2"
    },
    "verdict": "pass"
  },
  {
    "id": "recover",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "5369b352a6c4670ba7bbeaf85ced820428677a54000bb97719ac4235f82d0233",
    "resolution": "Resolved omitted run PR associations from the exact head commit's unique pull-request association while preserving original-head and live eligibility checks.",
    "observed": "22 recovery tests and 35 workflow contract tests passed. A source run with pull_requests=[] resolved one linked PR through GET /repos/kdlbs/kandev/commits/{head_sha}/pulls before the live pull request read, then dispatched exactly one POST to /repos/kdlbs/kandev/actions/jobs/152951595587/rerun. Existing run-association dispatch and publication/link gates remain intact.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt": "53a152e3536c56dbfc0b8601449c1992095c7f967382a522feafd148a522b585",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt3.json": "ccb58fcb11c8dd5f96a728ba2d436f8bb8f3b5b6761e2cf1346869c72b8f7cc3",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe.txt": "46996d98c73c19e3ccd0e18a865d2fbe47de0c4d64306fc2f620d95a299b70af"
    },
    "verdict": "pass"
  },
  {
    "id": "deny",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "5369b352a6c4670ba7bbeaf85ced820428677a54000bb97719ac4235f82d0233",
    "resolution": "Rejected uncertain commit associations, ignored unrelated newer runs with skipped generation jobs, and matched label/allowlist approval case-insensitively.",
    "observed": "22 recovery tests and 35 workflow contract tests passed. Missing, ambiguous, malformed, mismatched-head, mismatched-head-repository, and mismatched-base-repository commit associations produced zero POST requests with visible skip reasons. A newer in-progress run whose generation job was skipped was ignored and the source dispatched one POST; a newer in-progress run with an eligible generation job still suppressed recovery. Fork labels and allowlist logins matched case-insensitively for recovery and verify-live. All prior denied states and revocation checks remained skipped with zero POST requests.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt": "53a152e3536c56dbfc0b8601449c1992095c7f967382a522feafd148a522b585",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt3.json": "7a012e53066f88261cf60f160a63f83e1fca8943299fbada5d865a8cd60f0a5a",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe.txt": "46996d98c73c19e3ccd0e18a865d2fbe47de0c4d64306fc2f620d95a299b70af"
    },
    "verdict": "pass"
  },
  {
    "id": "bounded",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "5369b352a6c4670ba7bbeaf85ced820428677a54000bb97719ac4235f82d0233",
    "resolution": "Reran bounded-history and retry-bound regressions after review fixes.",
    "observed": "22 recovery tests and 35 workflow contract tests passed. Large-history pagination bounds, newer-eligible suppression, duplicate delivery, manual attempt bounds, lost response, and API failure cases remained green with the expected request counts and sanitized reasons.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt3.txt": "53a152e3536c56dbfc0b8601449c1992095c7f967382a522feafd148a522b585",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt3.json": "a694e30f5e488e88ae9d2de496413d86c0a37b9fa2f58fa97dd04c83647827be",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "recover",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cde61dfcf85aa32db813d44281620b6a8a7f6b56fc747602515767f5d94b6191",
    "resolution": "Resolved omitted newer-run associations consistently before job checks and re-resolved refreshed source identity before dispatch.",
    "observed": "27 recovery tests and 35 workflow contract tests passed. Renewed reviewer cross-check: eligible run exited 0 with one POST; closed PR skipped with zero POST; linked newer run skipped with zero POST; empty-association newer active run resolved through commit lookup, checked newer jobs, and skipped with zero POST; empty-association newer skipped-job run checked jobs and dispatched one POST; refreshed ambiguous source association skipped with zero POST. Source refresh re-resolves identity and requires the same unique PR, head, and head repository before dispatch.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/review-renew-cross-attempt4.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt": "00660e811a9d8fc07447567e0a2f02ceb0411e165063d21f09f783a20162712c",
      "docs/plans/walkthrough-recovery/evidence/task-01-recover-trace-attempt4.json": "5822e84dafd70e516a60c04b6ecbeb9da03a4bebf80bd3fc48bd1e23f751e320",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt": "1236e6d45ee3e3b884b028c75898eac86f5f17b9af55757f9e802b5cdb5e63ac",
      "docs/plans/walkthrough-recovery/evidence/review-renew-cross-attempt4.txt": "7f6e185a43efe81622e2385d82f48f1a02ce00e781f43a78b58f8d5730ab0789"
    },
    "verdict": "pass"
  },
  {
    "id": "deny",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cde61dfcf85aa32db813d44281620b6a8a7f6b56fc747602515767f5d94b6191",
    "resolution": "Added regressions for empty newer associations, refreshed ambiguous/changed source identity, and refreshed head checks.",
    "observed": "27 recovery tests and 35 workflow contract tests passed. New empty-association newer runs are resolved via exact-head commit lookup before job eligibility; active generation suppresses recovery with zero POSTs and skipped jobs still allow dispatch with one POST. Refreshed ambiguous or changed source association and changed source head produce zero POSTs with visible reasons. All prior denied states, commit-association skips, and case-insensitive approval cases remain green.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/review-renew-cross-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe-attempt4.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt": "00660e811a9d8fc07447567e0a2f02ceb0411e165063d21f09f783a20162712c",
      "docs/plans/walkthrough-recovery/evidence/task-01-deny-trace-attempt4.json": "c0c31dc53c1c627b9392b9ff121bbb8f5b237a3a7371ebb284f78c679c2131f7",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt": "1236e6d45ee3e3b884b028c75898eac86f5f17b9af55757f9e802b5cdb5e63ac",
      "docs/plans/walkthrough-recovery/evidence/review-renew-cross-attempt4.txt": "7f6e185a43efe81622e2385d82f48f1a02ce00e781f43a78b58f8d5730ab0789",
      "docs/plans/walkthrough-recovery/evidence/review-fix3-probe-attempt4.txt": "46996d98c73c19e3ccd0e18a865d2fbe47de0c4d64306fc2f620d95a299b70af"
    },
    "verdict": "pass"
  },
  {
    "id": "bounded",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cde61dfcf85aa32db813d44281620b6a8a7f6b56fc747602515767f5d94b6191",
    "resolution": "Reran bounded and retry-bound regressions after renewed review fixes.",
    "observed": "27 recovery tests and 35 workflow contract tests passed. Large-history bounds, attempt limits, duplicate delivery, lost response, and API failure regressions remain green with sanitized diagnostics.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-01-recovery-test-attempt4.txt": "00660e811a9d8fc07447567e0a2f02ceb0411e165063d21f09f783a20162712c",
      "docs/plans/walkthrough-recovery/evidence/task-01-bounded-trace-attempt4.json": "be1c256fd8247651a0ff2dc2bcb19478fde379e126b22813dad2be816fa0ae52",
      "docs/plans/walkthrough-recovery/evidence/task-01-workflow-contract-test-attempt4.txt": "1236e6d45ee3e3b884b028c75898eac86f5f17b9af55757f9e802b5cdb5e63ac"
    },
    "verdict": "pass"
  }
]
```
