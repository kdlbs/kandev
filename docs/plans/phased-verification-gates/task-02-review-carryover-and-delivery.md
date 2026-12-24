---
id: "02-review-carryover-and-delivery"
specification_version: 1
title: "Enforce review carryover and delivery proof checks"
status: done
wave: 2
depends_on:
  - "01-plan-gates-and-diagnostics"
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-014
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-014.3
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Enforce review carryover and delivery proof checks

## Summary

Update `scripts/review-handoff.py` to consume `scripts/plan.py`'s phased implementation handoff, validate all `implement` and `review`-gated scenarios against `reviewed_identity`, carry explicitly approved `delivery` obligations without silently dropping them, reject simulated proof claimed for hosted or device scenarios, and emit `outstanding_delivery_obligations` and `reviewed_attempt_counts` for the delivery gate.

## In scope

- Extend `scripts/review-handoff.py` to require independent reviewer verification for every scenario with `blocking_gate in ("implement", "review")` while requiring explicit `deferred_obligations` matching `implementation["carried_obligations"]` for `delivery`-gated scenarios.
- Reject review reports that omit a carried delivery obligation, alter its approval metadata, claim simulated/local proof satisfies a `hosted`/`staging`/`device` check, or approve when any `implement`/`review` scenario or finding is unresolved.
- Emit `outstanding_delivery_obligations` and `reviewed_attempt_counts` in approved output and wire `scripts/plan.py handoff --phase delivery --report <review.json>` end-to-end validation.
- Add deterministic regression tests in `scripts/review-handoff.test.py` covering positive carryover, dropped obligation, simulated-for-hosted rejection, post-review code edit invalidation, append-only delivery proof success, and reviewer-only correction loop.

## Out of scope

- Changing `scripts/kdev-control.mjs` or skill prose outside review-report verification.
- Executing external hosted checks or creating PRs.

## Acceptance

- Review approval succeeds with carried `delivery` obligations only when all `implement`+`review` scenarios, judgments, probe and explicit `deferred_obligations` pass, and emits `outstanding_delivery_obligations` and `reviewed_attempt_counts`.
- Delivery handoff passes after appending valid non-simulated delivery proof on unchanged code, and fails if any delivery obligation is missing, simulated, stale, or if any reviewed input changed after review.
- Failed implementation gates and unresolved reviewer findings always block approval and completion.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/review-handoff.py",
    "scripts/review-handoff.test.py",
    "scripts/plan.py",
    "scripts/handoff_fixture.py"
  ],
  "scenarios": [
    {
      "id": "review-carryover-and-delivery-gate",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.3"
      ],
      "owner": "02-review-carryover-and-delivery",
      "setup": "Create temporary Git fixtures with passing local preview checks for two filesystem models, an approved delivery-gated hosted preview check, and cross-package parents with open delivery or Review obligations. Give a Review-gated parent and child matching order and scenario IDs.",
      "action": "Validate reports containing same-package Review proof; check that an unresolved cross-package Review prerequisite blocks approval for both depends_on and finishes_after, despite matching IDs, then add hosted parent proof and confirm recovery. Confirm delivery-only prerequisites still allow Review while child delivery waits. Also test missing deferred_obligations, simulated hosted proof, stale Verification and Decisions rejection, empty-deferral round-trip, delivery before and after hosted proof, and stale source or pre-review attempt rejection.",
      "expected": "Review rejects missing obligations, simulated hosted proof and unresolved cross-package Review prerequisites. A child report never satisfies a dependency package's Review gate, even with matching IDs. After the parent's hosted Review proof passes, child Review can recover. Same-package Review-only proof is satisfied by the validated report, and a delivery-only prerequisite does not block Review. A versioned child remains delivery-blocked by a parent with an open delivery obligation. Changes to reviewed commands or Decisions invalidate approval; authorized status/proof updates preserve it. Empty deferred_obligations round-trips through delivery. Delivery blocks before matching hosted proof, passes after append-only proof, and blocks after source or pre-review attempt changes. Reject altered counts, malformed reports and missing review-only proof.",
      "check": "python3 scripts/review-handoff.test.py -k test_review_carryover_and_delivery_gate -k test_depends_on_parent_delivery_gate_blocks_child_closure -k test_depends_on_parent_review_gate_blocks_review_approval -k test_finishes_after_parent_review_gate_blocks_review_approval -k test_delivery_rejects_work_order_text_changed_after_review -k test_delivery_rejects_manifest_decision_changed_after_review -k test_empty_deferred_obligations_round_trip_through_delivery",
      "surfaces": []
    },
    {
      "id": "reviewer-correction-and-failed-gate",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2"
      ],
      "owner": "02-review-carryover-and-delivery",
      "setup": "Create a fixture where a scenario fails implementation or receives a blocking reviewer finding.",
      "action": "Attempt implement handoff on a failed scenario, then attempt review approval with an unresolved finding, then fix and record an independent reviewer recheck.",
      "expected": "Failed implementation blocks handoff. Unresolved findings block review approval. Only a fresh independent reviewer recheck on the corrected identity passes review.",
      "check": "python3 scripts/review-handoff.test.py -k test_reviewer_correction_loop_and_failed_gate",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk failure: a review report silently drops an approved `delivery` obligation or a delivery gate fails to re-verify `reviewed_identity` after an edit. Exercise both negative cases before confirming passes.

```bash
set -e
python3 scripts/plan.test.py -v
python3 scripts/review-handoff.test.py -v
git diff --check
```

## Files likely touched

- `scripts/review-handoff.py`
- `scripts/review-handoff.test.py`
- `scripts/plan.py`
- `scripts/handoff_fixture.py`

## Dependencies

- `01-plan-gates-and-diagnostics` supplies the phased scenario schema, split identity and `--phase delivery` plumbing.

## Risks

Existing `review-handoff.py` callers expect exact top-level fields on default `implement`-only plans; keep `deferred_obligations` optional when `carried_obligations` is empty so existing review reports stay valid.

## Parallelism

`sequential` (depends on `01-plan-gates-and-diagnostics`).

## Inputs

- [Verification workflows system design](../../specs/platform/system-design/verification-workflows.md#split-identity-for-review-safe-delivery-proof-addition)
- `scripts/review-handoff.py`, `scripts/review-handoff.test.py`

## Results

Final review-correction recheck: Reran carryover, correction, P1 tampering and P2 empty-deferral cases after the plan digest and path-validation changes. Empty deferred_obligations round-trips through delivery; authored order/manifest edits are rejected.

Review-correction revalidation: Added regressions for post-review work-order and manifest edits and for an explicit empty deferred_obligations list. The original RED logs are preserved under review-corrections/; all corrections now pass.

TDD record: the first carryover test failed because the review validator required the old exact report shape and rejected the explicit deferred-obligation record. That failure is preserved in `/root/.cache/kdev-control/runs/phased-verification-gates/review-red-01.txt`. Two later assertion runs (`review-red-02.txt` and `review-red-03.txt`) exposed differences between expected and actual fail-closed diagnostics; the final tests assert the observable stale-input and reviewed-identity rejection paths. Order 01's shared plan harness changes were revalidated before this order was marked done.

No provider calls were made. The approved report retains the delivery obligation and locked attempt count. Final delivery checks reject missing review-only proof, simulated hosted delivery proof, altered counts and changed source inputs. Failed implementation and unresolved review findings continue to block approval.

Round-6 reviewer probe: Ran the supplied strict-review.py from the adopted repository with its scripts on PYTHONPATH. For both dependency types, child Implement readiness is true and Review readiness is false; review-handoff exits 1 with action=blocked and the external predecessor in the blocker. Output: /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-6/strict-review-current.txt.

Round-5 review correction: refreshed all scenario proof after the linked system-design clarification. Review readiness is recomputed from validated package-scoped evidence; matching cross-package IDs do not satisfy an external Review prerequisite. Both dependency types block and recover after hosted proof; same-package Review-only evidence and delivery-only Review readiness remain valid. The TDD red cases, passing regressions and full order checks are preserved under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/.

Round-7 privacy correction: removed reviewer session identifiers from identity-bound Decisions while preserving the review role, dates, criteria and recorded expectations. Refreshed this order against the sanitized manifest; candidate privacy scan and current verification evidence are under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/.

Round-7 final privacy scan: scanned added tracked lines and untracked candidate files for UUID-shaped identifiers; no matches were found. Evidence: /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/privacy-scan-final.txt.

```json
[
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "81650ac681e37344be917d108d718b775733ebb8f9876d37948ce102ef6225f5",
    "observed": "Review rejects missing or altered deferred obligations and simulated hosted proof. Approved output carries exact obligations, reviewed attempt counts and review-only proof. Delivery rejects missing or simulated hosted proof, missing review-only proof, altered counts and stale source inputs; append-only hosted proof passes with reviewed_identity preserved.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-suite-order02.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite-order02.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-suite-order02.txt": "eb6965c2cd9f16f9557601056cf33ee41658b2a1a3ed0444af546d2a8b6efb0a",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite-order02.txt": "3ccb93f225c4d06b62bcced98ac8f23a8faa2774bd3d7aaf499ada70e21757ed"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "81650ac681e37344be917d108d718b775733ebb8f9876d37948ce102ef6225f5",
    "observed": "A failed implementation gate and unresolved reviewer finding both block. A corrected identity passes only after a reviewer recheck with distinct proof.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-suite-order02.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite-order02.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-suite-order02.txt": "eb6965c2cd9f16f9557601056cf33ee41658b2a1a3ed0444af546d2a8b6efb0a",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite-order02.txt": "3ccb93f225c4d06b62bcced98ac8f23a8faa2774bd3d7aaf499ada70e21757ed"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "3e91a3d534a90df447672159b01cbf535fcd277cd8d507d53e90785d4ec544fc",
    "observed": "Carryover, post-review tampering, explicit empty deferrals, and append-only delivery proof all pass; an unchanged approved report with deferred_obligations=[] completes delivery.",
    "resolution": "Added regressions for post-review work-order and manifest edits and for an explicit empty deferred_obligations list. The original RED logs are preserved under review-corrections/; all corrections now pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-carryover.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-tampering.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/empty-deferral.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-carryover.txt": "e0ad627c5515d33369b69eb373f157ac23f6dba22e7abffbdd56a5ea9b83f164",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-tampering.txt": "c5e88e9ec8aee53ccc401687d0f491c8d170aa373d205c2d074553b58d0c2e85",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/empty-deferral.txt": "8868b7c79030c56bdca490bea4de931af53f6fd1cfb3b9008c4e6b1e2a4281ca"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "3e91a3d534a90df447672159b01cbf535fcd277cd8d507d53e90785d4ec544fc",
    "observed": "Failed implementation and unresolved review findings continue to block; corrected candidates require fresh reviewer evidence.",
    "resolution": "Added regressions for post-review work-order and manifest edits and for an explicit empty deferred_obligations list. The original RED logs are preserved under review-corrections/; all corrections now pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-correction.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-correction.txt": "3915e2b97e3d321e780a680372cbd722b10c675861d1c842dfc354d0059a6214"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "8f8874c184e2010f099a324ec568e389ecdae9e10573ef84f3a50533d46c6092",
    "observed": "Explicit carryover and review-only proof remain required; order/manifest tampering and malformed proof are rejected; an approved empty deferral list completes delivery unchanged.",
    "resolution": "Reran the exact carryover scenario plus tampering and empty-deferral regressions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-carryover-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-tampering-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/empty-deferral-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-carryover-final.txt": "3dc5a4879510b8d2b36df41bb06a377ae5f392bced6cbab38b19cbf513fcd913",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-tampering-final.txt": "c6151df25310f1c27d97b4aceb8a68e35e3053aac02be6823e64a11a2608208f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/empty-deferral-final.txt": "d46fc340038d5be1184eb60a25446dd61220dcc11a959e30b27ccad56e2ead2d"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "8f8874c184e2010f099a324ec568e389ecdae9e10573ef84f3a50533d46c6092",
    "observed": "Failed implementation and unresolved review findings continue to block; reviewer-only recheck remains necessary for corrected candidates.",
    "resolution": "Reran the correction-loop scenario after the plan digest and input path validation changes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-correction-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/review-correction-final.txt": "656d36682824ed057406ac1f5a16cae7351b612dbec594c56f4639d082a7ce34"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9da969fe75c900cb44a45fdcf6c301e2972647309ee87a6505da110e8ddbbf4d",
    "observed": "Cross-package dependent work can start and pass Implement/Review while the parent delivery obligation is open; child Delivery blocks until the parent gate passes. Reviewed work-order commands and manifest Decisions change the identity, and an unchanged report with deferred_obligations=[] completes delivery.",
    "resolution": "The supplied independent probe and focused RED test reproduced the delivery bypass. Added current-phase dependency recursion, normalized input identity assertions and an empty-deferral round trip; all carryover, stale-approval and dependency tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/probe.txt",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/dependency-red-round2.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/depends-on-delivery-red-target.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-carryover-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-suite-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/probe.txt": "d270a7d593e45ec57d6d9f32931b7aae71e0d96132b77ca1c13692b400464265",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/dependency-red-round2.txt": "9104ff72b41350a600a0b58a6741a5f14d6cbb9e44cbe477904098ae53e0db49",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/depends-on-delivery-red-target.txt": "6a9478c54b8e8b1f87f2230accf67f215526aa64a89ec4e410e7cf7df276d581",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-carryover-final-3.txt": "c60c398351d0c8bbfae048da32598943bbce8e0bb569527ef88cce006347a111",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-suite-final-3.txt": "e350361618392ca19ff9d9e7c6681b72c56126c5a52e5940ce0b6bbd6ead85ae"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9da969fe75c900cb44a45fdcf6c301e2972647309ee87a6505da110e8ddbbf4d",
    "observed": "Failed Implement and unresolved Review findings continue to block; only a fresh reviewer recheck approves the corrected identity.",
    "resolution": "Reran the reviewer-correction and failed-gate scenario after refreshing review identity checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-correction-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-suite-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-correction-final-3.txt": "cacefe6d1328f36247105cf3e375ae996577515f8305b2a6bbfa5b7e7d218e3a",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/review-suite-final-3.txt": "e350361618392ca19ff9d9e7c6681b72c56126c5a52e5940ce0b6bbd6ead85ae"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9da969fe75c900cb44a45fdcf6c301e2972647309ee87a6505da110e8ddbbf4d",
    "observed": "The updated cross-package dependency reproduction on the current branch reports parent Delivery unready, child Delivery unready with the dependency blocker, and a blocked delivery handoff. The analogous finishes_after fixture also blocks closure. The focused integration regression passes.",
    "resolution": "Re-ran the reviewer-supplied dependency.py and finish.py against current branch-cgm and checked them against the passing child Delivery regression. Their old expected-complete output only remains in the retained snapshot logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/dependency-current.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/finish-current.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/review-delivery-gate.txt",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/recheck/dependency.txt",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/recheck/finish.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/dependency-current.txt": "c324801044192ba600fa93564e86ad22479f1c1d4aee016550222d3299c8fc69",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/finish-current.txt": "c324801044192ba600fa93564e86ad22479f1c1d4aee016550222d3299c8fc69",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/review-delivery-gate.txt": "69c769b2fca809856341c45c65cdf35a03ce8218ce61c133eb64c4d0e13b31db",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/recheck/dependency.txt": "992603177a68b7c54518e698e48e08e6565767353471c26632d69f88c82d5d16",
      "/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/recheck/finish.txt": "b507265d10050740391b233778bb1811bbd1592034026d9934b3376dfb6a9bc3"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "10ead1f13b45f3891614cf4cac04c1793618e633508ed238f134b38dbb3e77dd",
    "observed": "A validated child report cannot satisfy an unresolved cross-package Review prerequisite for either depends_on or finishes_after, even when order and scenario IDs collide. Review blocks while the parent lacks hosted proof and recovers after proof is recorded. Same-package Review-only proof passes; delivery-only obligations remain Review-ready and Delivery stays gated. Carryover, tampering and empty-deferral checks pass.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/parent-review-red.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/finish-review-red.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-dependency-red.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-dependency-green-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-carryover-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-suite.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/parent-review-green.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/finish-review-green.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-6/strict-review-current.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/parent-review-red.txt": "bb6e0f98c2818bea30fe62a0e40d96689371b973b46b8979f53dd631954ad566",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/finish-review-red.txt": "bb6e0f98c2818bea30fe62a0e40d96689371b973b46b8979f53dd631954ad566",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-dependency-red.txt": "40dec3e137bf9e5d11efbefe1bdeb9dbcf541b7553a440e05f1f38c2cbdc836d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-dependency-green-final.txt": "6285ba6369924f8ea5f46d4bc1f64603fc24d2d8a39a906da2c226542162edfd",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-carryover-final.txt": "0d1b7763fd0a189bb088ec79776f2f1c041279960cab5177aed76a9c98eb443d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-suite.txt": "6c46a9547a27389b2ab66e5a45252099856e3f5d120950a197c345b07e32b262",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/parent-review-green.txt": "c452d08fad6e723fedfaf320de61ca70677d8d415f832a1241e5599ef9db932f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/finish-review-green.txt": "c452d08fad6e723fedfaf320de61ca70677d8d415f832a1241e5599ef9db932f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-6/strict-review-current.txt": "7031bd4a94424bf2444511b941b2401a6f6a16db12a3782b6ba252f0d03bbf75"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "10ead1f13b45f3891614cf4cac04c1793618e633508ed238f134b38dbb3e77dd",
    "observed": "Failed Implement and unresolved Review findings continue to block; corrected candidates require fresh reviewer proof. The full Review suite passes with the new Review dependency readiness checks.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-correction-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-correction-final.txt": "49d65689240167775b8eef1a4e02da62471cd2eb98f405535125c54c1658a0a5",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-suite.txt": "6c46a9547a27389b2ab66e5a45252099856e3f5d120950a197c345b07e32b262"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "e295921f6c140010b8059d240f742d6b03c91e972dcdff2fac82d2cfdc654ae2",
    "observed": "Both dependency kinds keep unresolved external Review prerequisites blocked, including strict-review.py with Implement ready and Review unready; same-package Review proof, delivery-only readiness, recovery, carryover and empty deferrals pass. Candidate additions contain no UUID-shaped private identifiers.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-suite.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/strict-review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/privacy-scan.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/privacy-scan-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-suite.txt": "4acbc97c94f36ca7cc946ec1813104b6ed56989ee38a89f9fb9b6d2504487990",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/strict-review.txt": "7031bd4a94424bf2444511b941b2401a6f6a16db12a3782b6ba252f0d03bbf75",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/privacy-scan.txt": "ddc3efc464afb5db5da766d4d95bc033f3b4a92656c39c94aa0c30766fccf465",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/privacy-scan-final.txt": "ddc3efc464afb5db5da766d4d95bc033f3b4a92656c39c94aa0c30766fccf465"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "e295921f6c140010b8059d240f742d6b03c91e972dcdff2fac82d2cfdc654ae2",
    "observed": "Failed Implement and unresolved Review findings block, while corrected candidates require fresh reviewer proof.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-suite.txt": "4acbc97c94f36ca7cc946ec1813104b6ed56989ee38a89f9fb9b6d2504487990"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4625a2e50ce78feea18c4e1bfa4bed6f7c9f27f190dc333f6a488e79eb8ce905",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/review.txt": "293f96fcdd49b0dbc835e09dedc584e4c5b4d04ca5ba666af667864d226f5de5",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4625a2e50ce78feea18c4e1bfa4bed6f7c9f27f190dc333f6a488e79eb8ce905",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/review.txt": "293f96fcdd49b0dbc835e09dedc584e4c5b4d04ca5ba666af667864d226f5de5",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 9,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e7efbbacb7e72f8eb5b9ff308a8734c5ba8a4a55ec016d9d6d5a9cb8434434b7",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/review.txt": "963df8d9acc8dc4b5e56e87532ae2af8b9f0726056a6471c92b01a27e46fb2d1",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 8,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e7efbbacb7e72f8eb5b9ff308a8734c5ba8a4a55ec016d9d6d5a9cb8434434b7",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/review.txt": "963df8d9acc8dc4b5e56e87532ae2af8b9f0726056a6471c92b01a27e46fb2d1",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 10,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "f892d910d0e9fe9414d32cf378a433c52d249aa755327d8761b2da3f33dc2d0e",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/review.txt": "029dcfbaf290291369084479a64d78cac158fc354f346b81771d0e2d61105283",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 9,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "f892d910d0e9fe9414d32cf378a433c52d249aa755327d8761b2da3f33dc2d0e",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/review.txt": "029dcfbaf290291369084479a64d78cac158fc354f346b81771d0e2d61105283",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "review-carryover-and-delivery-gate",
    "attempt": 11,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "1142ec9d22a7cb0fd64c55d135f3357d73d122589ef558ce61c50a240263a116",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/review.txt": "5cb4fbc16dcb3a6913626089b2884b856cf683d7f538b1b333f45a1876eb4fe0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  },
  {
    "id": "reviewer-correction-and-failed-gate",
    "attempt": 10,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "1142ec9d22a7cb0fd64c55d135f3357d73d122589ef558ce61c50a240263a116",
    "observed": "Review and delivery regression checks passed including rejection of stale proof and blocked dependencies.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/review.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/review.txt": "5cb4fbc16dcb3a6913626089b2884b856cf683d7f538b1b333f45a1876eb4fe0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  }
]
```
