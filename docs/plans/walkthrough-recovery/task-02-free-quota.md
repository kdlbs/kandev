---
id: "02-free-quota"
specification_version: 1
title: "Skip exhausted free models"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-PR-WALKTHROUGH-001
acceptance_criteria:
  - AC-UI-PR-WALKTHROUGH-001.16
  - AC-UI-PR-WALKTHROUGH-001.17
system_design:
  - ../../specs/ui/system-design/pr-walkthrough.md
---

# Task 02: Skip exhausted free models

## Summary

Preserve quota scope through the supervisor. Prove the shortcut with attributable provider errors and negative controls.

## In scope

Extend structured error parsing and candidate selection. Update existing rotation tests and clarify free eligibility in the walkthrough contract.

## Out of scope

Retry dispatch, new models and pricing changes.

## Acceptance

- Reap it and invoke only Go next with clean state and sanitized skip reason.
- Rotate on recognized local failures and ignore unrelated text without paid escalation.
- No paid invocation or unverified publication.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/pr-walkthrough-runner.py",
    ".github/scripts/pr-walkthrough-runner_test.py",
    ".github/scripts/pr-walkthrough-workflow-contract_test.py",
    "docs/specs/ui/requirements/pr-walkthrough.md",
    "docs/specs/ui/system-design/pr-walkthrough.md"
  ],
  "scenarios": [
    {
      "id": "shared",
      "ac": [
        "AC-UI-PR-WALKTHROUGH-001.16",
        "AC-UI-PR-WALKTHROUGH-001.17"
      ],
      "owner": "02-free-quota",
      "setup": "Three free candidates and Go with a verified tier-wide error on the first",
      "action": "Run the supervisor with a hanging first process",
      "expected": "Reap it and invoke only Go next with clean state and sanitized skip reason",
      "check": "python3 .github/scripts/pr-walkthrough-runner_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    },
    {
      "id": "local",
      "ac": [
        "AC-UI-PR-WALKTHROUGH-001.16"
      ],
      "owner": "02-free-quota",
      "setup": "Model quota, generic quota, rate limit, unavailable and unrelated error fixtures",
      "action": "Replay each through the supervisor",
      "expected": "Rotate on recognized local failures and ignore unrelated text without paid escalation",
      "check": "python3 .github/scripts/pr-walkthrough-runner_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    },
    {
      "id": "guards",
      "ac": [
        "AC-UI-PR-WALKTHROUGH-001.17"
      ],
      "owner": "02-free-quota",
      "setup": "Tier exhaustion with each stop condition",
      "action": "Cancel, expire budget, remove key or fail cleanup before fallback",
      "expected": "No paid invocation or unverified publication",
      "check": "python3 .github/scripts/pr-walkthrough-runner_test.py && python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
      "surfaces": []
    }
  ]
}
```

## Verification

Record passing cases and sanitized model order, stop reasons and cleanup evidence for every scenario.

Focused methods: `test_sanitized_free_tier_fixture_skips_remaining_free_models_and_uses_go`
(shared, AC-UI-PR-WALKTHROUGH-001.16/.17); `test_provider_error_classification_matches_cli_signatures`,
`test_free_tier_scope_requires_explicit_matching_provider_and_model`,
`test_contradictory_provider_free_tier_signal_does_not_rotate_or_escalate`,
`test_generic_quota_keeps_free_rotation_even_with_go_available`,
`test_injected_free_tier_text_does_not_authorize_paid_fallback` (local, .16);
`test_free_tier_exhaustion_without_credentials_skips_paid_fallback`,
`test_free_tier_exhaustion_cleanup_failure_prevents_paid_fallback`,
`test_free_tier_exhaustion_after_deadline_prevents_paid_fallback`,
`test_free_tier_exhaustion_cancellation_prevents_paid_fallback` (guards, .17).

```bash
python3 .github/scripts/pr-walkthrough-runner_test.py
python3 .github/scripts/pr-walkthrough-workflow-contract_test.py
git diff --check
```

## Files likely touched

- `.github/scripts/pr-walkthrough-runner.py`
- `.github/scripts/pr-walkthrough-runner_test.py`
- `.github/scripts/pr-walkthrough-workflow-contract_test.py`
- `docs/specs/ui/requirements/pr-walkthrough.md`
- `docs/specs/ui/system-design/pr-walkthrough.md`

## Dependencies

None.

## Risks

A broad match could spend paid quota on an unrelated message. Include injected patch text in negative controls.

## Parallelism

Sequential delivery avoids overlapping workflow contract test edits.

## Inputs

[Requirements](../../specs/ui/requirements/pr-walkthrough.md) and
[design](../../specs/ui/system-design/pr-walkthrough.md) for AC-UI-PR-WALKTHROUGH-001.16
and .17. Reuse the walkthrough workflow contract fixtures.

## Results

```json
[
  {
    "id": "shared",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "28cd8f53bbfe1719076ff9230bf727cc0cab7c0f3ada00cfc024e1d901fa096d",
    "observed": "59 runner tests and 35 workflow contract tests passed. With three free candidates and Go, the sanitized fixture AI_APICallError: FreeUsageLimitError stopped the hanging first process and its descendant, skipped the two remaining free models, and invoked only Go next. Attempt 2 verified completed output with clean state. Outcome recorded provider_error_scope=free_tier and skipped_free_models=2; stderr and summary recorded the skip without the credential. 15 recovery and 59 runner tests passed on the final rerun.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt": "4a14217e855d39caa45f12fdb9d318f7df8977ec5857c5835d57cf5de72bfb7c",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace.json": "7f0c451bf810885693b48426712d136b1a50d4869f015ef12bccd292ac66986b",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt": "b2909611aaa1d70e91039b6888b995e39247d2c6a8b1526dd75cec83075e2143"
    },
    "verdict": "pass"
  },
  {
    "id": "local",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "28cd8f53bbfe1719076ff9230bf727cc0cab7c0f3ada00cfc024e1d901fa096d",
    "observed": "59 runner tests and 35 workflow contract tests passed. Explicit FreeUsageLimitError on a selected free model classified as free_tier_exhausted; the same signal on Go classified as model_quota. Generic quota, Free usage limit reached, insufficient_quota, GoUsageLimitError, AI_RetryError repeated failures, rate limits, and unavailable models kept distinct rotation outcomes. Injected patch, title, tool-error, and unattributed text did not trigger rotation or paid use; generic quota with Go available rotated to the next free model without invoking Go.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt": "4a14217e855d39caa45f12fdb9d318f7df8977ec5857c5835d57cf5de72bfb7c",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace.json": "1f077c6158255d5260109884f1150b6b2df9cccbaa6d26450b6cfb43b222cf01",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt": "b2909611aaa1d70e91039b6888b995e39247d2c6a8b1526dd75cec83075e2143"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 1,
    "revision": "ae3dde58af96+working-tree",
    "digest": "28cd8f53bbfe1719076ff9230bf727cc0cab7c0f3ada00cfc024e1d901fa096d",
    "observed": "59 runner tests and 35 workflow contract tests passed. After tier exhaustion, cancellation before fallback, failed cleanup, missing credentials, and expired shared deadline each prevented a new paid attempt. Cancellation, cleanup failure, and deadline cases invoked only the first free model; missing credentials skipped both remaining free models with no Go candidate. Go output remains subject to the existing receipt and verifier path.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test.txt": "4a14217e855d39caa45f12fdb9d318f7df8977ec5857c5835d57cf5de72bfb7c",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace.json": "6212d0955df7fbf251b548e36099bec36963f74133ed42f6e739e129b848109e",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test.txt": "b2909611aaa1d70e91039b6888b995e39247d2c6a8b1526dd75cec83075e2143"
    },
    "verdict": "pass"
  },
  {
    "id": "shared",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "2b1ba67d183786239423fef4962b613fe17b89215668cdde0077624b2017432c",
    "resolution": "Reran the shared fallback regression after tightening provider/model attribution for the tier shortcut.",
    "observed": "61 runner tests and 35 workflow contract tests passed. With three free candidates and Go, the sanitized fixture with explicit providerID=opencode and modelID=deepseek-v4.1-flash-free stopped the hanging first process and its descendant, skipped two remaining free models, and invoked only Go next. Go completed verified output with clean attempt state. Outcome recorded provider_error_scope=free_tier and skipped_free_models=2; diagnostics contained the skip reason without credentials.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt": "99f04a7afa2ba6073d974b9eb5ee5e6ccf4ebff227250689f99590366008cf0b",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt2.json": "e301f715249bb05169ddff3dbcdbf468a49f98d0ecc9cbbbcb8c6b3e848b7dc3",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "local",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "2b1ba67d183786239423fef4962b613fe17b89215668cdde0077624b2017432c",
    "resolution": "Required explicit matching provider and model for free_tier_exhausted, rejected mismatched provider before model fallback, and added absent-identity and contradictory-provider regressions.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Explicit matching providerID=opencode and modelID=demo yielded free_tier_exhausted; contradictory providerID=other with or without modelID returned None; absent provider with matching modelID kept model_quota rotation instead of the tier shortcut; absent model with no candidate identity returned None. A supervisor process logging contradictory providerID=other context=opencode/deepseek-v4.1-flash-free error FreeUsageLimitError still rendered and verified on the selected free model without rotating to Go. Probe output confirmed [opencode/demo free_tier_exhausted, providerID=other modelID=demo None, providerID=other context=opencode/demo None, modelID=demo model_quota]. Generic quota, rate-limit, unavailable, repeated-failure, and injected patch-text cases retained their prior distinct outcomes.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt": "99f04a7afa2ba6073d974b9eb5ee5e6ccf4ebff227250689f99590366008cf0b",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt2.json": "a9a2ad7851f2e5c8b372cde332e53facae7385cddcda28b10432d5db4c1e22b6",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt": "048414502572d2a3420667d63157b882b4bace74b799670a928eb35c968fc90c"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 2,
    "revision": "ae3dde58af96+working-tree-review2",
    "digest": "2b1ba67d183786239423fef4962b613fe17b89215668cdde0077624b2017432c",
    "resolution": "Reran stop-condition guards after the attribution fix.",
    "observed": "61 runner tests and 35 workflow contract tests passed. After tier exhaustion, cancellation before fallback, failed cleanup, missing credentials, and expired shared deadline each prevented a new paid attempt. Cancellation, cleanup failure, and deadline cases invoked only the first free model; missing credentials skipped both remaining free models with no Go candidate. Go output remains subject to the existing receipt and verifier path.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt2.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt2.txt": "99f04a7afa2ba6073d974b9eb5ee5e6ccf4ebff227250689f99590366008cf0b",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt2.json": "32b4c081e3f51a41795b7c647957f2e06bf5e9364e26693d5fd8e04463033a65",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt2.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "shared",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "a9ead369e1f8c2747ba97074ca66fb9d2f1d68ed26ecfa3b385b2c08e48e3f28",
    "resolution": "Refreshed results after recovery-workflow review fixes; supervisor behavior unchanged.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Shared free-tier exhaustion still reaps the hanging first process, skips remaining free models, invokes only Go next, records scope/skipped count, and verifies Go output without credentials in diagnostics.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt": "084f8977583363ba2ee4e93839b7c790715f445efd67a478e69d562701ac738e",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt3.json": "48fbdd613330a6526e190540dec6b555243b21b54b0eefc73192f6335ec5ec7c",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "local",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "a9ead369e1f8c2747ba97074ca66fb9d2f1d68ed26ecfa3b385b2c08e48e3f28",
    "resolution": "Refreshed local classification and rotation evidence after recovery-workflow review fixes.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Explicit matching free provider/model tier signal, contradictory and absent identity cases, injected text controls, generic rotation, rate limits, and unavailable handling remained green.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt": "084f8977583363ba2ee4e93839b7c790715f445efd67a478e69d562701ac738e",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt3.json": "1bb5ab341464037cd45b8965861b34a6a7ad8713aee2763a8052f1d79d9f0bcc",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt": "048414502572d2a3420667d63157b882b4bace74b799670a928eb35c968fc90c"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 3,
    "revision": "559249fec07f+working-tree-review3",
    "digest": "a9ead369e1f8c2747ba97074ca66fb9d2f1d68ed26ecfa3b385b2c08e48e3f28",
    "resolution": "Refreshed guard evidence after recovery-workflow review fixes.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Cancellation, cleanup failure, missing credentials, and expired deadline continued to prevent a new paid attempt after tier exhaustion.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt3.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt3.txt": "084f8977583363ba2ee4e93839b7c790715f445efd67a478e69d562701ac738e",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt3.json": "bfee2ed52cf61fb1e5225393c699712e7e2f0087bc2dd65ae8767b7303a80d24",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt3.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "shared",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cee16fd9ad4c1129dbe8ce0957c1e63c4e3890bfbdd470a822dca521a48ab9d0",
    "resolution": "Refreshed results after renewed review fixes; supervisor behavior unchanged.",
    "observed": "61 runner tests and 35 workflow contract tests passed after renewed recovery-workflow review fixes; shared free-tier exhaustion and Go fallback diagnostics remained green.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt": "f4df57af3e9a3a879fd92eb4a3788b1a5ceb8772529f30080d9cdd1a86efd373",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt4.json": "0efb7484b4f80da1631eff677a35a8af72a750a6588bddafda43431a47df05e1",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35"
    },
    "verdict": "pass"
  },
  {
    "id": "local",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cee16fd9ad4c1129dbe8ce0957c1e63c4e3890bfbdd470a822dca521a48ab9d0",
    "resolution": "Refreshed local classification evidence after renewed review fixes.",
    "observed": "61 runner tests and 35 workflow contract tests passed; classification, rotation, and injected-text controls remained green.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt": "f4df57af3e9a3a879fd92eb4a3788b1a5ceb8772529f30080d9cdd1a86efd373",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt4.json": "11b145b01543a41a8d793eea9f0f4276bb68cb1f8a82fc0e188724d52107cdfa",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt": "048414502572d2a3420667d63157b882b4bace74b799670a928eb35c968fc90c"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 4,
    "revision": "559249fec07f+working-tree-renew4",
    "digest": "cee16fd9ad4c1129dbe8ce0957c1e63c4e3890bfbdd470a822dca521a48ab9d0",
    "resolution": "Refreshed guard evidence after renewed review fixes.",
    "observed": "61 runner tests and 35 workflow contract tests passed; cancellation, cleanup failure, missing credentials, and expired deadline guards remained green.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt4.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt4.txt": "f4df57af3e9a3a879fd92eb4a3788b1a5ceb8772529f30080d9cdd1a86efd373",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt4.json": "bf84c21be84e3667eed5bafe22100006094b6b82113f471bb09b226b51f8f566",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt4.txt": "1ec46e57d8e38bd3b1de157e6f718787d4a302f06f6267d8d29f390e39e16a35"
    },
    "verdict": "pass"
  },
  {
    "id": "shared",
    "attempt": 5,
    "revision": "e836c44c0b42+working-tree-attempt5",
    "digest": "e958a3254985d8af47887d00977ed9a261afde900416d3f663b30b6c7b6490d7",
    "resolution": "Refreshed evidence after moving free-model eligibility ownership to the canonical walkthrough requirement and documenting provider compatibility.",
    "observed": "61 runner tests and 35 workflow contract tests passed. With canonical AC-UI-PR-WALKTHROUGH-001.16/.17 ownership, shared free-tier exhaustion still reaps the hanging first process, skips remaining free models, invokes only Go next, records scope/skipped count, and verifies Go output without credentials in diagnostics.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt5.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt": "ccd46e9c48a5d4b1f6b958f5049b693302c522d40d495e924ba499b99a78e7d1",
      "docs/plans/walkthrough-recovery/evidence/task-02-shared-trace-attempt5.json": "6ee87d81c4c80c75bcc1aaee226168d00d7987f0c89f5224ad143f259253a07d",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  },
  {
    "id": "local",
    "attempt": 5,
    "revision": "e836c44c0b42+working-tree-attempt5",
    "digest": "e958a3254985d8af47887d00977ed9a261afde900416d3f663b30b6c7b6490d7",
    "resolution": "Refreshed classification evidence and mapped annotations to the canonical UI requirement.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Provider/model identity matching, contradictory and absent identity cases, injected text controls, generic rotation, rate limits, and unavailable handling remained green with test annotations mapped to AC-UI-PR-WALKTHROUGH-001.16.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt5.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt": "ccd46e9c48a5d4b1f6b958f5049b693302c522d40d495e924ba499b99a78e7d1",
      "docs/plans/walkthrough-recovery/evidence/task-02-local-trace-attempt5.json": "a5182fa9d9f61df7bd5db7b324011d1b6e1a0a5eda8e605bf1c94e9f960d4dfd",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523",
      "docs/plans/walkthrough-recovery/evidence/review-probe-attempt2.txt": "048414502572d2a3420667d63157b882b4bace74b799670a928eb35c968fc90c"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 5,
    "revision": "e836c44c0b42+working-tree-attempt5",
    "digest": "e958a3254985d8af47887d00977ed9a261afde900416d3f663b30b6c7b6490d7",
    "resolution": "Refreshed guard evidence and mapped annotations to the canonical UI requirement.",
    "observed": "61 runner tests and 35 workflow contract tests passed. Cancellation, cleanup failure, missing credentials, and expired deadline continued to prevent a new paid attempt after tier exhaustion with test annotations mapped to AC-UI-PR-WALKTHROUGH-001.17.",
    "evidence": [
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt5.json",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt"
    ],
    "sha256": {
      "docs/plans/walkthrough-recovery/evidence/task-02-runner-test-attempt5.txt": "ccd46e9c48a5d4b1f6b958f5049b693302c522d40d495e924ba499b99a78e7d1",
      "docs/plans/walkthrough-recovery/evidence/task-02-guards-trace-attempt5.json": "9149bd634bf0a16ac53c175820b33bfa8a5cf5ff4906699f37a767e40ea17e2a",
      "docs/plans/walkthrough-recovery/evidence/task-02-workflow-contract-test-attempt5.txt": "1bc1044f710d70ce2d0add4b9ec791d34ac776f1781e4b35e692d8f5e9439523"
    },
    "verdict": "pass"
  }
]
```
