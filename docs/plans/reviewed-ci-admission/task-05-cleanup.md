---
id: "05-cleanup"
specification_version: 1
title: "Observe attributable obsolete PR runs"
status: done
wave: 2
depends_on: ["04-verdicts"]
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-006]
acceptance_criteria: [AC-CI-VERIFY-006.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Task 05: Observe attributable obsolete PR runs

## Summary

Observe closed, merged and superseded PR runs in a read-only job. Keep expanded cancellation disabled.

## In scope

Use --observe-obsolete for closed and synchronize eligibility. Restrict actions:write to the existing synchronize job and document operator readback, rollback and recovery. Verify checkout SHA and no artifact execution.

## Out of scope

Exclude historical sweeps and all workflow_run gate runs, privileged teardown, main and groups. No live cancellation, dispatch or settings changes.

## Acceptance

- Only uniquely proven obsolete native PR runs within the enabled scope are selected, observation adds no writes and incomplete evidence causes no mutation.
- Changed snapshots suppress proposals. No new writes are possible.
- Closed final and older heads qualify, open current head and unrelated runs survive, no false green or duplicate cancellation of a terminal run.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/ci-gates_test.py",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/workflows/full-ci.yml",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    "GITHUB-OPERATIONS.md"
  ],
  "scenarios": [
    {
      "id": "cleanup-proof",
      "ac": [
        "AC-CI-VERIFY-006.2"
      ],
      "owner": "05-cleanup",
      "setup": "Same branch in two forks, old and current heads, missing or conflicting associations, shared commits, duplicate IDs and truncated pages",
      "action": "Enumerate each allowlisted workflow across pages with denied and unrelated controls in unset, invalid, observe, closed-full, closed-all and closed-and-superseded modes",
      "expected": "Only uniquely proven obsolete native PR runs within the enabled scope are selected, observation adds no writes and incomplete evidence causes no mutation",
      "check": "full-ci-gate_test.py test_cleanup_inventory, test_closed_unmerged_cleanup_requires_explicit_run_association and test_refreshed_cleanup_association_requires_unique_commit_owner verify run attribution and GET-only access",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cleanup-race",
      "ac": [
        "AC-CI-VERIFY-006.2"
      ],
      "owner": "05-cleanup",
      "setup": "Closed, merged, reopened and synchronized snapshots with queued and running attempts",
      "action": "Move head back, reopen, finish, rerun or change ownership between list and final GET, then check the observer makes only GET requests",
      "expected": "Changed snapshots suppress proposals and the observer makes no writes",
      "check": "full-ci-gate_test.py test_cleanup_races asserts ordered GET trace including attempt drift and rejects every POST",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "cleanup-burst",
      "ac": [
        "AC-CI-VERIFY-006.2"
      ],
      "owner": "05-cleanup",
      "setup": "Repeated close and synchronize events, new same-PR full work, active group, release, preview teardown and held review signal",
      "action": "Replay burst through cleanup, suite cancellation, completion and trusted publication",
      "expected": "Closed final and older heads qualify, open current head and unrelated runs survive, no false green or duplicate cancellation of a terminal run",
      "check": "ci-gates_test.py test_cleanup_permissions and full-ci-gate_test.py test_cleanup_burst inspect workflow permissions and status history",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated"
    }
  ]
}
```

## Verification

A rerun or reopen after the final GET can invalidate a proposal. Keep mutation, conflict readback and post-write recovery deferred to a separate authorization. Run the named cases using local fixtures. Save the first
failure and passing transcript with the observed calls, job eligibility
and status sequence. Compare against the expected outcomes above.

```bash
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/full-ci-gate_test.py
node --test .github/scripts/full-ci-admission.test.cjs
actionlint .github/workflows/full-ci-gate.yml .github/workflows/full-ci-review-signal.yml .github/workflows/backend-tests.yml .github/workflows/frontend-tests.yml .github/workflows/e2e-tests.yml .github/workflows/sso-account-lifecycle-validation.yml .github/workflows/full-ci.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/workflows/full-ci-gate.yml`
- `.github/workflows/full-ci-review-signal.yml`
- `.github/scripts/full-ci-gate.py`
- `.github/scripts/full-ci-gate_test.py`
- `.github/scripts/ci-gates_test.py`
- `.github/workflows/backend-tests.yml`
- `.github/workflows/frontend-tests.yml`
- `.github/workflows/e2e-tests.yml`
- `.github/workflows/sso-account-lifecycle-validation.yml`
- `.github/workflows/full-ci.yml`
- `.github/scripts/full-ci-admission.cjs`
- `.github/scripts/full-ci-admission.test.cjs`
- `GITHUB-OPERATIONS.md`

## Dependencies

04-verdicts.

## Risks

A rerun or reopen after the final GET can invalidate a proposal. Keep mutation, conflict readback and post-write recovery deferred to a separate authorization.

## Parallelism

sequential

## Inputs

[Queue relief and cancellation safety](../../specs/ci/system-design/review-first-verification.md)
and [queue requirements](../../specs/ci/requirements/review-first-verification.md).
Use existing workflow contract and fake API fixtures.

## Results

```json
[
  {
    "id": "cleanup-proof",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "3819cc97aacc359eab18912f75807a54e48ab558b5b041bf59fc6877aa9c05ca",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Read-only inventory selected uniquely attributable active attempts and refused malformed, shared or incomplete evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log": "5f391d8bab6779907474d117661f71e494eca4810d8f645e62b587ad707ea1f4"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "3819cc97aacc359eab18912f75807a54e48ab558b5b041bf59fc6877aa9c05ca",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Snapshot drift removed proposed targets. No new cancellation endpoint was invoked. Post-write checks remain deferred.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log": "5f391d8bab6779907474d117661f71e494eca4810d8f645e62b587ad707ea1f4"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "3819cc97aacc359eab18912f75807a54e48ab558b5b041bf59fc6877aa9c05ca",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-gate.log": "5f391d8bab6779907474d117661f71e494eca4810d8f645e62b587ad707ea1f4",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log": "5e5a0f8a215488a0dbef569e4016a663630082cb41e0631a99f1aeca371a5be1"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "d710afdc4ad3de0771356bc4ca558ccaeee8c52bd7d8416db302f51f7f44fe1c",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Read-only inventory selected uniquely attributable active attempts and refused malformed, shared or incomplete evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log": "c3eea2c2e973245146005d7c5cd37a5e1bd616ea64562ecfea27aee05185090c"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "d710afdc4ad3de0771356bc4ca558ccaeee8c52bd7d8416db302f51f7f44fe1c",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Snapshot drift removed proposed targets. No new cancellation endpoint was invoked. Post-write checks remain deferred.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log": "c3eea2c2e973245146005d7c5cd37a5e1bd616ea64562ecfea27aee05185090c"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "d710afdc4ad3de0771356bc4ca558ccaeee8c52bd7d8416db302f51f7f44fe1c",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-gate.log": "c3eea2c2e973245146005d7c5cd37a5e1bd616ea64562ecfea27aee05185090c",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log": "7302176e6182a60f5c58ef5e879b0d54fa0479b4e4131cca964ca93445399c47"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "35901c79af1d5a21baeecb2c0ac9db4a3f4546039cf892bacf403d5e1b30ebb5",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Read-only inventory selected uniquely attributable active attempts and refused malformed, shared or incomplete evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log": "25bf6794ea9271b1f2c113a47fbc800f36dc41cecbc2372fcd7192056a429810"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "35901c79af1d5a21baeecb2c0ac9db4a3f4546039cf892bacf403d5e1b30ebb5",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Snapshot drift removed proposed targets. No new cancellation endpoint was invoked. Post-write checks remain deferred.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log": "25bf6794ea9271b1f2c113a47fbc800f36dc41cecbc2372fcd7192056a429810"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "35901c79af1d5a21baeecb2c0ac9db4a3f4546039cf892bacf403d5e1b30ebb5",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-full-ci-gate.log": "25bf6794ea9271b1f2c113a47fbc800f36dc41cecbc2372fcd7192056a429810",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log": "0633c414f9669c4534d5f5842c95e793705e9d5f302206ad7adc2da3dd358a74"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "bc248f5b92f726877ccbc9666183f5c13922bde32c5edb9a2f8b475e42017ed8",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Read-only inventory selected uniquely attributable active attempts and refused malformed, shared or incomplete evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "bc248f5b92f726877ccbc9666183f5c13922bde32c5edb9a2f8b475e42017ed8",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Snapshot drift removed proposed targets. No new cancellation endpoint was invoked. Post-write checks remain deferred.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "bc248f5b92f726877ccbc9666183f5c13922bde32c5edb9a2f8b475e42017ed8",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log": "5f2b5ec7720d22a26cc2ee78a8fab4e02d82475e0afffd7fc3da480db53e5048"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 5,
    "revision": "PR #6269 review fixes",
    "digest": "6c134547c83d2874256db93b8402a82bd96d55d2867406917b91032f28fda06b",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "A verified active run was observed on a closed, unmerged PR with an empty commit lookup. Missing associations and conflicting owners excluded runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 5,
    "revision": "PR #6269 review fixes",
    "digest": "6c134547c83d2874256db93b8402a82bd96d55d2867406917b91032f28fda06b",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Snapshot drift removed proposed targets. No new cancellation endpoint was invoked. Post-write checks remain deferred.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 5,
    "revision": "PR #6269 review fixes",
    "digest": "6c134547c83d2874256db93b8402a82bd96d55d2867406917b91032f28fda06b",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 6,
    "revision": "PR #6269 independent review fixes",
    "digest": "20f824a44aa0f095268e59d9217e11f3a6e71f585a672a585e90d7112548abb0",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Refreshed associations accepted only with unique ownership of the immutable run SHA. Unrelated heads, shared owners and missing evidence excluded runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/red.log": "83219f576e1c0adb4791ce1ef17489865c204eb60a7bb4ae2986bebe317ea5fc"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 6,
    "revision": "PR #6269 independent review fixes",
    "digest": "20f824a44aa0f095268e59d9217e11f3a6e71f585a672a585e90d7112548abb0",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Changed attempt, association or PR identity removed the proposed target before reporting. All calls were GET.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 6,
    "revision": "PR #6269 independent review fixes",
    "digest": "20f824a44aa0f095268e59d9217e11f3a6e71f585a672a585e90d7112548abb0",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-proof",
    "attempt": 7,
    "revision": "PR #6269 main refresh",
    "digest": "c8c2b181b8fd81a7b19b17a12ca7b86de60b21354ec326e2869b6ce588d5eb30",
    "resolution": "Reran focused suites after merging main updates to the SSO workflow (#6270).",
    "observed": "Refreshed associations accepted only with unique ownership of the immutable run SHA. Unrelated heads, shared owners and missing evidence excluded runs. Gate (100/100), workflow contract (15/15) and SSO result (41/41) tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/sso.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log": "bf4c7ec990371c9c6ff2d48af26709c1b07f1b4cfaabe5a63e74a3fa31c850a9",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log": "4ea54dde0e7521b586a2c021ecfe0b440e2264a39691a86a74cc1000137bf8ac",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/sso.log": "7725ac5e0a8e16f1d5918c0c564f404cad7f1ba1efd6abde0263ec89fcb1f477"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-race",
    "attempt": 7,
    "revision": "PR #6269 main refresh",
    "digest": "c8c2b181b8fd81a7b19b17a12ca7b86de60b21354ec326e2869b6ce588d5eb30",
    "resolution": "Reran focused suites after merging main updates to the SSO workflow (#6270).",
    "observed": "Changed attempt, association or PR identity removed the proposed target before reporting. All calls were GET.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log": "bf4c7ec990371c9c6ff2d48af26709c1b07f1b4cfaabe5a63e74a3fa31c850a9",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log": "4ea54dde0e7521b586a2c021ecfe0b440e2264a39691a86a74cc1000137bf8ac"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-burst",
    "attempt": 7,
    "revision": "PR #6269 main refresh",
    "digest": "c8c2b181b8fd81a7b19b17a12ca7b86de60b21354ec326e2869b6ce588d5eb30",
    "resolution": "Reran focused suites after merging main updates to the SSO workflow (#6270).",
    "observed": "Repeated observations protected current and unrelated work. Existing holds survived.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log": "bf4c7ec990371c9c6ff2d48af26709c1b07f1b4cfaabe5a63e74a3fa31c850a9",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log": "4ea54dde0e7521b586a2c021ecfe0b440e2264a39691a86a74cc1000137bf8ac"
    },
    "verdict": "pass"
  }
]
```
