---
id: "04-verdicts"
specification_version: 1
title: "Isolate SSO and stop cancelled verdict jobs"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-006]
acceptance_criteria: [AC-CI-VERIFY-006.1]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Task 04: Isolate SSO and stop cancelled verdict jobs

## Summary

Separate SSO concurrency keys first. Then change only verdict job conditions in the four suites and three admitted wrappers.

## In scope

Check job predicates separately from always-run diagnostic steps. Compare the status contexts, outputs and selected SSO inventory with the original contracts.
Verify the package split preserves the pending policy orders and the
proposed clearance decision. Validate the
deferred package separately in the combined workspace.

## Out of scope

Leave test selection, suite placement, retry caps and resource teardown intact. No live cancellation, dispatch or settings changes.

## Acceptance

- All three routes have distinct keys and full work survives quick replacement.
- Only active direct review-first SSO with three explicit skips newly omits its verdict. Unexpected active results fail, denied wrappers stay idle, cleanup survives and only complete current success earns credit.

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
    ".github/scripts/full-ci-admission.test.cjs"
  ],
  "scenarios": [
    {
      "id": "sso-lanes",
      "ac": [
        "AC-CI-VERIFY-006.1"
      ],
      "owner": "04-verdicts",
      "setup": "Same PR and SHA across routes, then A/B/C and delayed A/C/B with A active in both modes",
      "action": "Evaluate group expressions under inherited pull_request context and replace pending quick work",
      "expected": "All three routes have distinct keys and full work survives quick replacement",
      "check": "ci-gates_test.py test_sso_concurrency_routes checks raw expressions and key table",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cancel-verdict",
      "ac": [
        "AC-CI-VERIFY-006.1"
      ],
      "owner": "04-verdicts",
      "setup": "All seven verdict jobs plus direct, reusable and manual SSO with review-first enabled, disabled and unset",
      "action": "Replay all 125 dependency triples including empty results, active and cancelled, plus wrapper failure, exclusion and missing output",
      "expected": "Only active direct review-first SSO with three explicit skips newly omits its verdict. Unexpected active results fail, denied wrappers stay idle, cleanup survives and only complete current success earns credit",
      "check": "ci-gates_test.py test_sso_verdict_allocation and test_cancelled_verdict_matrix run extracted checks and full-ci-gate_test.py test_cancelled_required_workflow_replaces_green_status verifies publication",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

An omitted admission predicate can wake an unrelated wrapper. Replay the denied label path with successful child placeholders. Run the named cases using local fixtures. Save the first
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

## Dependencies

None.

## Rollout

Keep the key change separately reviewable. With A active and B then C
pending, the PR-plus-head key permits 39 eligible legacy jobs versus 26
with pending replacement. Delayed B can displace C under PR-only keys.
These are upper bounds for the example. Confirm actual starts before
rollout. The parent reported seven required contexts excluding direct SSO
at 15:55 UTC. Recheck rules and external consumers. No in-tree success
consumer was found. Keep the existing behavior if direct evidence is needed.

## Risks

An omitted admission predicate can wake an unrelated wrapper. Replay the denied label path with successful child placeholders.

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
    "id": "sso-lanes",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "a76ad4a43e1ae35a40925ab17cc21e0b43ef0201b4785ff1150735f5bb10f1f1",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log": "deaec29a6f86148c84a3122911e36e759b50315062cf26445b1aee58cf1ea9f6"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 1,
    "revision": "661c9e0d3f + local changes",
    "digest": "a76ad4a43e1ae35a40925ab17cc21e0b43ef0201b4785ff1150735f5bb10f1f1",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Seven job predicates suppressed cancelled work and retained failure reporting. Denied wrappers stayed idle. Cancelled run evidence failed publication.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-gate.log": "2edc64d23db7d3061ed01408ca121133bb5e282dd2c8ae11757e3eeede564875",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/04-ci.log": "deaec29a6f86148c84a3122911e36e759b50315062cf26445b1aee58cf1ea9f6"
    },
    "verdict": "pass"
  },
  {
    "id": "sso-lanes",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "5ebba8ea51597414768d390bf020ebe10fa7ed85812528a077cbfdfffebef38f",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/05-ci.log": "5e5a0f8a215488a0dbef569e4016a663630082cb41e0631a99f1aeca371a5be1"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 2,
    "revision": "661c9e0d3f + local changes",
    "digest": "5ebba8ea51597414768d390bf020ebe10fa7ed85812528a077cbfdfffebef38f",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Seven job predicates suppressed cancelled work and retained failure reporting. Denied wrappers stayed idle. Cancelled run evidence failed publication.",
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
    "id": "sso-lanes",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "85570178613ddd3560775bb0e84ff8a336251af2cf1887ae19cc17032cbd1352",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/final-ci.log": "7302176e6182a60f5c58ef5e879b0d54fa0479b4e4131cca964ca93445399c47"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 3,
    "revision": "661c9e0d3f + local changes",
    "digest": "85570178613ddd3560775bb0e84ff8a336251af2cf1887ae19cc17032cbd1352",
    "resolution": "Rechecked the shared gate and workflow inputs after integration.",
    "observed": "Seven job predicates suppressed cancelled work and retained failure reporting. Denied wrappers stayed idle. Cancelled run evidence failed publication.",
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
    "id": "sso-lanes",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "de053c47bafce2bed602b40edb7db19324a5eb654c80479124d99dcbd36ab171",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/6259-ci-gates.log": "0633c414f9669c4534d5f5842c95e793705e9d5f302206ad7adc2da3dd358a74"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 4,
    "revision": "661c9e0d3f + local changes",
    "digest": "de053c47bafce2bed602b40edb7db19324a5eb654c80479124d99dcbd36ab171",
    "resolution": "Reran after adding same-repository supersession coverage.",
    "observed": "Seven job predicates suppressed cancelled work and retained failure reporting. Denied wrappers stayed idle. Cancelled run evidence failed publication.",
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
    "id": "sso-lanes",
    "attempt": 5,
    "revision": "661c9e0d3f + local changes",
    "digest": "d1cc5b463be30033492a30275061c0c4a8eb26bfd0e99ab3ffc419d06b0391c7",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched. A/B/C and A/C/B retain all three distinct heads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log": "5f2b5ec7720d22a26cc2ee78a8fab4e02d82475e0afffd7fc3da480db53e5048"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 5,
    "revision": "661c9e0d3f + local changes",
    "digest": "d1cc5b463be30033492a30275061c0c4a8eb26bfd0e99ab3ffc419d06b0391c7",
    "resolution": "Rechecked the amended direct SSO condition and split package on the integrated queue candidate.",
    "observed": "Seven job predicates suppressed cancelled work and retained failure reporting. Denied wrappers stayed idle. Cancelled run evidence failed publication. Only the expected active direct skip avoided allocation. All 124 unexpected triples failed the shell. Manual, full and legacy retain verdicts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/skip-red.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-node.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-gate.log": "d9bbf1be5023a6abe5bde82efa79411cf5d1857c74666ba8b58d28e25c858788",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-ci.log": "5f2b5ec7720d22a26cc2ee78a8fab4e02d82475e0afffd7fc3da480db53e5048",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/skip-red.log": "a8654b11898cd04d6bdc008de9ef7ea7ed6cde8426dabecc0d6f493384e34ad7",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/queue-node.log": "6f64de222c2f77297fa6e210b85eb5ced71aea56f3b829985e054c0a99a7eecf"
    },
    "verdict": "pass"
  },
  {
    "id": "sso-lanes",
    "attempt": 6,
    "revision": "PR #6269 review fixes",
    "digest": "0ff92e4ac2e9ce69f4b5b11780391aa49252b6aa08881eac00d1589d8e718452",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched. A/B/C and A/C/B retain all three distinct heads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/admission.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/admission.log": "0a37c11dcc59ba93ba5bea4faeb98e8c3377b50b0ebdcbf83e237a6bc5b7e6ce"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 6,
    "revision": "PR #6269 review fixes",
    "digest": "0ff92e4ac2e9ce69f4b5b11780391aa49252b6aa08881eac00d1589d8e718452",
    "resolution": "Reran focused gate and workflow contract tests for the corrected shared inputs.",
    "observed": "Distinct collected cancellation tests verified rejection of cancelled evidence and replacement of a previously green status. Workflow contract and admission tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/admission.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/gate.log": "51391ba421f9030eac85695ab9125ffe3ed97977c43675ce0e169222e6a02a1e",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/ci-gates.log": "79a3715b255dc97dd5378e239a3ff037d1e96f46d5076dd05cbdf47453ba91a6",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-fixup/admission.log": "0a37c11dcc59ba93ba5bea4faeb98e8c3377b50b0ebdcbf83e237a6bc5b7e6ce"
    },
    "verdict": "pass"
  },
  {
    "id": "sso-lanes",
    "attempt": 7,
    "revision": "PR #6269 independent review fixes",
    "digest": "4616b1e46fbd66aea70856b1851c9f73cdc16ee9029f69669c66e24b62f308eb",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched. A/B/C and A/C/B retain all three distinct heads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/admission.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/admission.log": "4a8f16a78dd68ebb3ba9d75e42dc8eaa1e009ffd4919ab298d22950137cd1b2d"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 7,
    "revision": "PR #6269 independent review fixes",
    "digest": "4616b1e46fbd66aea70856b1851c9f73cdc16ee9029f69669c66e24b62f308eb",
    "resolution": "Reran focused suites on the refreshed association correction.",
    "observed": "Distinct collected cancellation tests verified rejection of cancelled evidence and replacement of a previously green status. Workflow contract and admission tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/admission.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/gate.log": "c8e8785c2c89a00441f1b2dbe6dd564a510d4ecea521da9739fa653b59690fdc",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/ci-gates.log": "17d9e9a13b385e467b6ca4ffca69e70d2a4e5bafd7fba5bd10473bcf84f7fc9d",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-refresh/admission.log": "4a8f16a78dd68ebb3ba9d75e42dc8eaa1e009ffd4919ab298d22950137cd1b2d"
    },
    "verdict": "pass"
  },
  {
    "id": "sso-lanes",
    "attempt": 8,
    "revision": "PR #6269 main refresh",
    "digest": "274566e324bc165f8cf2b409b56f661fb295c14590db60340a13bb514d3cac32",
    "resolution": "Reran focused suites after merging main updates to the SSO workflow (#6270).",
    "observed": "Full, manual and direct PR keys differed. Only the repeated quick key matched. A/B/C and A/C/B retain all three distinct heads. All 15 ci-gates and 41 SSO result tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/sso.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log": "4ea54dde0e7521b586a2c021ecfe0b440e2264a39691a86a74cc1000137bf8ac",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/sso.log": "7725ac5e0a8e16f1d5918c0c564f404cad7f1ba1efd6abde0263ec89fcb1f477"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel-verdict",
    "attempt": 8,
    "revision": "PR #6269 main refresh",
    "digest": "274566e324bc165f8cf2b409b56f661fb295c14590db60340a13bb514d3cac32",
    "resolution": "Reran focused suites after merging main updates to the SSO workflow (#6270).",
    "observed": "Distinct collected cancellation tests verified rejection of cancelled evidence and replacement of a previously green status. Gate (100/100), workflow contract (15/15), admission (40/40) and pinning (11/11) tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/admission.log",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/pinning.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/gate.log": "bf4c7ec990371c9c6ff2d48af26709c1b07f1b4cfaabe5a63e74a3fa31c850a9",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/ci-gates.log": "4ea54dde0e7521b586a2c021ecfe0b440e2264a39691a86a74cc1000137bf8ac",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/admission.log": "a756ea5aff8f6418bf7d2048750ebf731a89efd2d153ce21dc062c5c20ed111f",
      "/root/.cache/kdev-control/runs/reviewed-ci-admission/pr-6269-main-ebed523ac4/pinning.log": "9ea8ad879c3216fc9214e99b89f14fafaae24b7b44c5eb8249af74ba1a5ad7b2"
    },
    "verdict": "pass"
  }
]
```
