---
id: "01-plan-gates-and-diagnostics"
specification_version: 1
title: "Implement phased plan gates, diagnostics and split identity"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-013
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-014
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-013.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-014.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-014.3
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.3
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Implement phased plan gates, diagnostics and split identity

## Summary

Extend `scripts/plan.py` with optional phased scenario metadata (`phase`, `prerequisites`, `blocking_gate`, `verification_kind`, mandatory `approval` for deferrals), phase-specific `depends_on` / `finishes_after` evaluation without carried-obligation deadlocks, read-only graph diagnostics, separate implementation/review/delivery readiness, split `reviewed_identity` / `delivery_identity`, and `--phase delivery` enforcement. Preserve strict defaults for existing version 1 and legacy plans.

## In scope

- Validate optional phased scenario fields and `proof_kind` in `scripts/plan.py`, rejecting silent waivers, invalid gates, missing external prerequisites and simulated proof claiming to pass hosted/staging/device checks.
- Compute phase-specific satisfaction (`implement`, `review`, `delivery`) so `finishes_after` never deadlocks on approved carried obligations while still blocking unapproved/implement-gated prerequisites.
- Emit read-only `diagnostics` (`unnecessary_start_dependency`, `external_verification_bottleneck`) and separate `readiness` projections in `validate`, `next --json` and `handoff --phase plan --json`.
- Implement split `reviewed_identity` (with locked `reviewed_attempt_counts`) and `delivery_identity`, plus `handoff --phase delivery --base <ref> --report <review.json>`.
- Extend `scripts/handoff_fixture.py` and `scripts/plan.test.py` with deterministic regression suites covering both synthetic pilots, negative tampering, legacy and resumed cases.

## Out of scope

- Modifying `scripts/review-handoff.py` report schema validation (owned by `02-review-carryover-and-delivery`).
- Editing skill Markdown files or `scripts/kdev-control.mjs`.
- Product code, workflow engine or live provider calls.

## Acceptance

- Unapproved deferrals, missing external prerequisites, simulated-for-hosted/device proof, failed/stale attempts and post-review tampering all block their exact gates without mutating files.
- Both synthetic pilots (credential-blocked transport with independent local orders; preview deployment with two filesystem models and approved hosted delivery check) behave deterministically across `validate`, `next` and `handoff`.
- Legacy and unmodified `specification_version: 1` plans retain identical strict behavior.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/plan.py",
    "scripts/plan.test.py",
    "scripts/handoff_fixture.py"
  ],
  "scenarios": [
    {
      "id": "package-verification",
      "ac": ["AC-PLATFORM-VERIFICATION-WORKFLOWS-015.3"],
      "owner": "01-plan-gates-and-diagnostics",
      "setup": "Use isolated temporary API, UI and unrelated orders plus a shared journey.",
      "action": "Run the plan tests for context, scheduling and changed inputs.",
      "expected": "Only the integrated order remains eligible after contributor checks. Changed inputs invalidate only dependent proofs. Missing inputs and late risk checks fail.",
      "check": "python3 scripts/plan.test.py -v",
      "surfaces": []
    },
    {
      "id": "pilot-credential-blocked-transport",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.1",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1"
      ],
      "owner": "01-plan-gates-and-diagnostics",
      "setup": "Create a temporary package with order 01-transport paused on live-provider-credentials and independent orders 02-fixtures, 03-pressure, 04-controller-build-reconcile and 05-ui initially wired with depends_on: [01-transport].",
      "action": "Run next --json before and after planner rewires 02..05 to finishes_after: [01-transport], complete local evidence for 02..05, and check handoff --phase implement.",
      "expected": "Initial depends_on emits read-only unnecessary_start_dependency and external_verification_bottleneck diagnostics without changing files. After rewiring to finishes_after, all 4 local orders are eligible without re-selecting paused 01-transport, complete locally while preserving finish_blockers, and handoff --phase implement remains blocked on 01-transport.",
      "check": "python3 scripts/plan.test.py -k test_pilot_credential_blocked_transport",
      "surfaces": []
    },
    {
      "id": "pilot-preview-deployment-gates",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-013.2",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2"
      ],
      "owner": "01-plan-gates-and-diagnostics",
      "setup": "Create a temporary package with local startup, UID, permissions and readiness checks for two filesystem models plus a hosted preview check assigned to delivery, and a downstream order using finishes_after.",
      "action": "Test missing approval, missing/stale local filesystem proof, simulated proof for the hosted check, then approved hosted deferral with passing local proofs for both models and downstream finishes_after. Give the downstream order only local checks and a Resume checkpoint. Verify phase-specific finish blockers, that next does not keep selecting either locally finished order, and that changing inputs reopens verification.",
      "expected": "Unapproved deferral, missing/stale local proof and simulated hosted proof each block. With explicit approval and both local filesystem proofs passing, handoff --phase implement passes without deadlocking the downstream finishes_after order, preserves the delivery dependency blocker, and carries the hosted obligation into identity while delivery readiness remains blocked.",
      "check": "python3 scripts/plan.test.py -k test_pilot_preview_deployment_gates -k test_phase_specific_finishes_after_no_deadlock",
      "surfaces": []
    },
    {
      "id": "split-identity-and-legacy-resumed",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-014.3"
      ],
      "owner": "01-plan-gates-and-diagnostics",
      "setup": "Use an approved reviewed implementation with a carried delivery-gated obligation, plus legacy-only, versioned-consumer-of-legacy, default v1 and resumed multi-order fixtures.",
      "action": "Append fresh non-simulated delivery proof and promote status to done; separately mutate source code, spec text, approval metadata or a pre-review attempt; query a versioned child of a checked legacy parent over both depends_on and finishes_after and preserve legacy-only behavior.",
      "expected": "Appending valid delivery proof preserves reviewed_identity and passes --phase delivery. Any code, spec, scenario, approval or pre-review attempt change alters reviewed_identity and blocks delivery. Legacy-only graphs preserve status/checklist behavior. Versioned consumers require evidence through both edge kinds: depends_on blocks start, while finishes_after preserves start eligibility but blocks completion. Default v1 plans preserve strict behavior and resumed plans skip completed work.",
      "check": "python3 scripts/plan.test.py -k test_split_identity_delivery_proof_and_tampering -k test_phased_gates_negative_legacy_and_resumed -k test_legacy_dependencies_keep_status_checklist_behavior -k test_versioned_consumer_requires_evidence_from_legacy_dependency",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk failure: allowing post-review delivery proof edits to silently bypass review when a source file or pre-review attempt was also modified, or deadlocking a downstream `finishes_after` order on an approved carried `delivery` obligation. Verify both failure modes fail before the fix and pass after.

```bash
set -e
python3 scripts/plan.test.py -v
git diff --check
```

## Files likely touched

- `scripts/plan.py`
- `scripts/plan.test.py`
- `scripts/handoff_fixture.py`

## Dependencies

None.

## Risks

Splitting `reviewed_identity` from `delivery_identity` must not weaken `check_changes` or allow unreferenced files in `evidence/`. Keep legacy read-only inspection untouched.

## Parallelism

`parallel-safe` (disjoint from `03-control-capabilities-and-contention`).

## Inputs

- [Verification workflows system design](../../specs/platform/system-design/verification-workflows.md#phase-aware-dependencies-diagnostics-and-split-identity)
- `scripts/plan.py`, `scripts/plan.test.py`, `scripts/handoff_fixture.py`

## Results

Final review-correction recheck: After the path-safety guard was restored, the complete plan suite and all named scenarios passed. Normalized manifest/work-order identity rejects authored changes while authorized status and verification-result updates remain valid.

Review-correction revalidation: Refreshed after normalized manifest/work-order content became part of the order digest independently of declared inputs. Repeated the synthetic pilots and split-identity tampering cases; append-only status and proof updates still preserve the reviewed identity.

TDD record: the first plan suite failed before implementation because phased scenario validation, diagnostics, readiness projections, and `--phase delivery` were absent. Baseline runs of both synthetic pilots and the append-only delivery proof test also failed against the base `plan.py`. The first failures are preserved in `/root/.cache/kdev-control/runs/phased-verification-gates/plan-red-01.txt` through `plan-red-04.txt`. The same pilot and delivery cases now pass on the current dirty working tree; no provider calls were made.

Round-5 review correction: refreshed all scenario proof after the linked system-design clarification. Review readiness is recomputed from validated package-scoped evidence; matching cross-package IDs do not satisfy an external Review prerequisite. Both dependency types block and recover after hosted proof; same-package Review-only evidence and delivery-only Review readiness remain valid. The TDD red cases, passing regressions and full order checks are preserved under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/.

Round-7 privacy correction: removed reviewer session identifiers from identity-bound Decisions while preserving the review role, dates, criteria and recorded expectations. Refreshed this order against the sanitized manifest; candidate privacy scan and current verification evidence are under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/.

```json
[
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "d468633ddd321b2e8519946bf35e526f1fec1107a1daf57cd9f9ac2470c0eab5",
    "observed": "The blocked transport remains paused; after its four downstream orders switch to finishes_after, they are eligible for local work, leave the ready queue after local proof, retain the transport finish blockers, and keep implementation handoff blocked.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-credential.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-credential.txt": "aebf815dfb9075169ae4878150fbaa5b880993c2943ec712fcc168fbe108b755"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "d468633ddd321b2e8519946bf35e526f1fec1107a1daf57cd9f9ac2470c0eab5",
    "observed": "Unapproved hosted deferral, missing or stale local filesystem proof, and simulated hosted proof block. With approval and both local filesystem proofs, implementation and review readiness pass while delivery remains open; downstream finishes_after does not deadlock.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-preview.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-preview.txt": "b54cadf6873e9d2b34a2b75d700bb993cf9f9cd999027c5929247e222c8bf673"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "d468633ddd321b2e8519946bf35e526f1fec1107a1daf57cd9f9ac2470c0eab5",
    "observed": "Reviewed identity binds the reviewed attempt prefix and approved delivery obligation. Delivery proof can be appended without changing reviewed_identity; code, approval and earlier attempt changes invalidate or block the gate. Default v1, legacy and resumed behavior remain covered.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/split-identity.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/negative-legacy-resumed.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/split-identity.txt": "2a6d9dff912e18bf4b1e2cd8683021699267844a563542a37f59be279f407bf8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/negative-legacy-resumed.txt": "c6ac5603958d31aff65087fd725e21003dcf2deb1c76c55498b182356bb096eb",
      "/root/.cache/kdev-control/runs/phased-verification-gates/plan-suite.txt": "a8d6484ae137cb229c2c88e7540f90b4e2ae13f0299eb6af8b4494a8188c9863"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "3e9e72f2ec1759534cb0f6ad89cda05d3fa0b3f21a132d2295cc045d616eaa91",
    "observed": "The blocked transport remains paused; after its four downstream orders switch to finishes_after, they are eligible for local work, leave the ready queue after local proof, retain the transport finish blockers, and keep implementation handoff blocked.",
    "resolution": "Rechecked against the shared plan harness after Order 02 changed plan.py and plan.test.py.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-credential-current.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-credential-current.txt": "e4bd07770a04d7fbd8554d2aa815b25dbd4b2213e7f11db183ccc35c54e29100"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "3e9e72f2ec1759534cb0f6ad89cda05d3fa0b3f21a132d2295cc045d616eaa91",
    "observed": "Unapproved hosted deferral, missing or stale local filesystem proof, and simulated hosted proof block. With approval and both local filesystem proofs, implementation and review readiness pass while delivery remains open; downstream finishes_after does not deadlock.",
    "resolution": "Rechecked against the shared plan harness after Order 02 changed plan.py and plan.test.py.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-preview-current.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/pilot-preview-current.txt": "c21816338263a84c311e4211588243d041652728a7405428974645fa1fa16a88"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "3e9e72f2ec1759534cb0f6ad89cda05d3fa0b3f21a132d2295cc045d616eaa91",
    "observed": "Append-only delivery proof preserves reviewed_identity on unchanged inputs. Changes to source, approval or prior reviewed attempts block delivery. Legacy and resumed plans keep strict behavior. These scenarios were rerun after the review carryover order changed the shared plan harness.",
    "resolution": "Rechecked against the shared plan harness after Order 02 changed plan.py and plan.test.py.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/split-identity-current.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/split-identity-current.txt": "f30f50d1df88cea7d1cbce25202acaf486da32301bb0215a13ae96a8712dc840"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "939b6727d2d6d7d7547cd3e5807c13e03c4f5d37bb6135983e7a5c51d04eb82e",
    "observed": "The paused transport and all four independent local orders behave as before; finishes_after preserves local eligibility while implementation handoff remains blocked on the transport.",
    "resolution": "Refreshed after normalized manifest/work-order content became part of the order digest independently of declared inputs. Repeated the synthetic pilots and split-identity tampering cases; append-only status and proof updates still preserve the reviewed identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-credential.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-credential.txt": "dbb7b5e454402d5db3f32ac187814b09e17632f4bc0ba08b393c619f6218d1f3"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "939b6727d2d6d7d7547cd3e5807c13e03c4f5d37bb6135983e7a5c51d04eb82e",
    "observed": "Unapproved or stale local proof blocks; approved local proofs allow implementation without a downstream finish deadlock, while hosted delivery remains outstanding.",
    "resolution": "Refreshed after normalized manifest/work-order content became part of the order digest independently of declared inputs. Repeated the synthetic pilots and split-identity tampering cases; append-only status and proof updates still preserve the reviewed identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-preview.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-preview.txt": "8bc0527a49a0f585bacd92799cffd9899ae99254d87d7cb6c0eb37a74a73d8d9"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "939b6727d2d6d7d7547cd3e5807c13e03c4f5d37bb6135983e7a5c51d04eb82e",
    "observed": "Code, authored work-order text and manifest Decisions now invalidate the reviewed input set; delivery append-only proof, status, checklist and verification-result updates remain valid.",
    "resolution": "Refreshed after normalized manifest/work-order content became part of the order digest independently of declared inputs. Repeated the synthetic pilots and split-identity tampering cases; append-only status and proof updates still preserve the reviewed identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/split-identity.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/append-only.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/split-identity.txt": "07b0ecec4aedb734452671ecde7b87e43981962c0226ac084f0a60ea2708d273",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/append-only.txt": "a437a7a68002206d0d4507abce2e79ff41f789bb1518836fda3944daaf8ff39f"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d3161b72bad032151a28f015b3fd8145483b01886badb0558d0a88a9b811a4b1",
    "observed": "The paused transport remains blocked; four independent orders complete local checks and preserve finishes_after blockers.",
    "resolution": "Reran after the normalized-document digest and declared-input path-safety guard changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-credential-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-credential-final.txt": "6649cfa4b68e3ee1a3c77798c473d91cf1cf28c961fb11d0796676d253a0b52d"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d3161b72bad032151a28f015b3fd8145483b01886badb0558d0a88a9b811a4b1",
    "observed": "Approved local filesystem proof passes implementation while hosted delivery remains outstanding; invalid and stale evidence still blocks.",
    "resolution": "Reran after the normalized-document digest and declared-input path-safety guard changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-preview-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/pilot-preview-final.txt": "4d3e8aec095da140d0339c067685a859e06a23db6ffc2edc19d1a788b7aa7aa1"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d3161b72bad032151a28f015b3fd8145483b01886badb0558d0a88a9b811a4b1",
    "observed": "Authored work-order and manifest changes invalidate old proof; append-only proof, status, checklist and verification-result changes preserve reviewed identity. Absolute declared document paths remain rejected.",
    "resolution": "Reran split-identity, legacy/resumed, append-only normalization and the absolute-path guard regression. RED evidence for the guard is document-input-red.txt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/split-identity-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/append-only-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/document-input-green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/split-identity-final.txt": "690112a761db3fae094795341718f0b22930410d9a6afb0f47ac40ab7d99933d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/append-only-final.txt": "80243ce5ddb4f833608d1b36a94eabb4383f27c721974670798fe9502643b386",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/document-input-green.txt": "462f29b16c2ca3fb7b9d2ee7d7a0030f969db52cc2542b7b44e6dab444f76f85"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "3d98a63af22c5d49e295e0c4fe0d4d737adffd1718397d56c588a910b85e1922",
    "observed": "The paused transport remains blocked; four independent orders remain locally eligible after rewiring and preserve their finishes_after blockers.",
    "resolution": "Reran the exact pilot check after the current-gate dependency correction; it passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-pilot-credential-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-pilot-credential-final-3.txt": "88011c0252d965d274ddb72aa36b7aaa17bb9fc7087217666017a396ac1ae8a5"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "3d98a63af22c5d49e295e0c4fe0d4d737adffd1718397d56c588a910b85e1922",
    "observed": "Approved local checks pass Implement and Review without deadlock; current-gate readiness preserves the downstream finish dependency and keeps Delivery blocked.",
    "resolution": "Reran the preview and finishes_after regressions against the corrected dependency evaluation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-pilot-preview-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-pilot-preview-final-3.txt": "b0a55aef07d614cfe178ecffe0f2361746c07459d6214b2100e43d449c13ff68"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "3d98a63af22c5d49e295e0c4fe0d4d737adffd1718397d56c588a910b85e1922",
    "observed": "Reviewed authored input changes invalidate old identity; authorized proof/status updates preserve identity. Legacy-only completion remains compatible, while a versioned consumer blocks on a checked legacy predecessor with unknown evidence.",
    "resolution": "Reran split identity, resumed/default behavior and both legacy dependency cases; the legacy evidence bypass failed before the fix and now blocks at start.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-legacy-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/legacy-dependency-red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/plan-legacy-final-3.txt": "f7f0abbc1ca3eea86ea714e94b70ac5c831535947b463ab5ec38a68d9cf6f25b",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/legacy-dependency-red.txt": "0e4957ad42e26684c688e6c80172ab35759b2dfaa37ff6bbc04c898b1c38c15d"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "5c6ea6393df7e5cee73b2a7010d3c368f5e37cc398750f0befdce7aadc4ea7d1",
    "observed": "The paused transport remains blocked; four independent orders remain locally eligible after rewiring and preserve their finishes_after blockers.",
    "resolution": "Reran the exact pilot check after extending legacy dependency coverage to both edge kinds; it passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-pilot-credential.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-pilot-credential.txt": "ba194eff7682490436aced1eaba83aac2ce83d1fa642fe6c0ccf4b9550066b29"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "5c6ea6393df7e5cee73b2a7010d3c368f5e37cc398750f0befdce7aadc4ea7d1",
    "observed": "Approved local checks pass Implement and Review without deadlock; current-gate readiness preserves the downstream finish dependency and keeps Delivery blocked.",
    "resolution": "Reran the preview and finishes_after regressions alongside both legacy dependency edge cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-pilot-preview.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-pilot-preview.txt": "3b080d106b6dd46d602d8f9701cb64d43f85b2b6a1bd24b0d54ceb8b50a5b709"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "5c6ea6393df7e5cee73b2a7010d3c368f5e37cc398750f0befdce7aadc4ea7d1",
    "observed": "Reviewed authored input changes invalidate old identity; authorized proof/status updates preserve identity. Legacy-only completion remains compatible, while both dependency edge kinds require evidence from legacy parents. finishes_after keeps start eligibility but blocks completion.",
    "resolution": "Added direct coverage for checked legacy parents through depends_on and finishes_after. Both block completion; only depends_on blocks start. The current cross-package dependency and finish rechecks also show the expected Delivery block.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-identity-legacy.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/legacy-edges.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/dependency-current.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/finish-current.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/plan-identity-legacy.txt": "7d0da12a39455688ad70d958b56fc808aa15a6116a5359b0f3513d9a30cc9aa9",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/legacy-edges.txt": "63c5aeb964d869372278eeabcd42d11da3763006a0794bf3dee0373a332f1bfe",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/dependency-current.txt": "c324801044192ba600fa93564e86ad22479f1c1d4aee016550222d3299c8fc69",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/finish-current.txt": "c324801044192ba600fa93564e86ad22479f1c1d4aee016550222d3299c8fc69"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d7a637085ad75a618883524dc723dbdb2d8c7be251f43c54c9a581a228818e22",
    "observed": "The credential-blocked transport remains paused; all four independent local orders can proceed through finishes_after, retain finish blockers after local proof, and keep Implement handoff blocked.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/pilot-credential.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/pilot-credential.txt": "fcd08576c765e884f3be98e575e79449d3f93835f6f1af8e92e68ed75d0448b2",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt": "45f9cb52adfea72521c7d921d88df89215be0af2e6f1d76d470e412b571cd19e"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d7a637085ad75a618883524dc723dbdb2d8c7be251f43c54c9a581a228818e22",
    "observed": "Unapproved or simulated hosted deferrals and missing or stale local proofs block. Approved hosted deferral with both filesystem proofs permits Implement while Delivery remains blocked without deadlocking downstream finishes_after work.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/pilot-preview.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/pilot-preview.txt": "acb7b4ff67ee4b82e46530ab577193f1ed4d817f691e2b592902716ecafdc7c4",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt": "45f9cb52adfea72521c7d921d88df89215be0af2e6f1d76d470e412b571cd19e"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "d7a637085ad75a618883524dc723dbdb2d8c7be251f43c54c9a581a228818e22",
    "observed": "Append-only hosted proof preserves reviewed_identity; changed code, approvals or prior proof block. Legacy-only status behavior, versioned dependency evidence on both edge types, default v1 strictness and resumed order selection pass.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-split-identity.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-split-identity.txt": "9d0b5e2a9c43ebc98e0b7b83ff05ed3e0390bfb66b5c04383b07e926146380ef",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-suite.txt": "45f9cb52adfea72521c7d921d88df89215be0af2e6f1d76d470e412b571cd19e"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9c2c74cb397aec713a0f6d6e1fde4d52d260ff843c234edd915e140323132061",
    "observed": "Credential-blocked transport and independent local orders preserve start/completion semantics; the synthetic pilot and full plan suite pass.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt": "ef0b4404a5642a31011dc101e867f17c2a7ba34369349c74079268d4c41170c3"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9c2c74cb397aec713a0f6d6e1fde4d52d260ff843c234edd915e140323132061",
    "observed": "Unapproved or simulated external deferrals and missing/stale local proofs block, while approved local proof permits Implement and retains Delivery obligations without downstream deadlock.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt": "ef0b4404a5642a31011dc101e867f17c2a7ba34369349c74079268d4c41170c3"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "9c2c74cb397aec713a0f6d6e1fde4d52d260ff843c234edd915e140323132061",
    "observed": "Append-only proof preserves reviewed identity; tampering, versioned-to-legacy evidence, default v1 and resumed-order cases pass.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-suite.txt": "ef0b4404a5642a31011dc101e867f17c2a7ba34369349c74079268d4c41170c3"
    },
    "verdict": "pass"
  },
  {
    "id": "package-verification",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "51f6be06bfc9ba08fdc1ccfcd22f84d3f49b635436ca2fccbbd6019320ab5f61",
    "observed": "Shared flow eligible once after focused proofs. Unrelated changes preserved it. Shared changes invalidated it. Duplicate IDs, omitted inputs and late checkpoints rejected.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "51f6be06bfc9ba08fdc1ccfcd22f84d3f49b635436ca2fccbbd6019320ab5f61",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "51f6be06bfc9ba08fdc1ccfcd22f84d3f49b635436ca2fccbbd6019320ab5f61",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "51f6be06bfc9ba08fdc1ccfcd22f84d3f49b635436ca2fccbbd6019320ab5f61",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/plan.txt": "7d2c47373809b63eac00baf079e0823e2431a1de39bb14e7a5c76bbeb8bd7a52"
    },
    "verdict": "pass"
  },
  {
    "id": "package-verification",
    "attempt": 2,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e699e9b8f8ba349f3563d7599c91d065778985d63fc1c7a414ebaae5347a6912",
    "observed": "Shared flow eligible once after focused proofs. Unrelated changes preserved it. Shared changes invalidated it. Duplicate IDs, omitted inputs and late checkpoints rejected.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 10,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e699e9b8f8ba349f3563d7599c91d065778985d63fc1c7a414ebaae5347a6912",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 10,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e699e9b8f8ba349f3563d7599c91d065778985d63fc1c7a414ebaae5347a6912",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 10,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "e699e9b8f8ba349f3563d7599c91d065778985d63fc1c7a414ebaae5347a6912",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/plan.txt": "9d15ec243df0e5091c7f143539fbb85404db7002515cd62aab6403a065a022d5"
    },
    "verdict": "pass"
  },
  {
    "id": "package-verification",
    "attempt": 3,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc290e4442598a7999f548b21b7b9a7f304a0ce4324b799199e4986a96f9edf3",
    "observed": "Shared flow eligible once after focused proofs. Unrelated changes preserved it. Shared changes invalidated it. Duplicate IDs, omitted inputs and late checkpoints rejected.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 11,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc290e4442598a7999f548b21b7b9a7f304a0ce4324b799199e4986a96f9edf3",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 11,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc290e4442598a7999f548b21b7b9a7f304a0ce4324b799199e4986a96f9edf3",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 11,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc290e4442598a7999f548b21b7b9a7f304a0ce4324b799199e4986a96f9edf3",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/plan.txt": "2a726f0c63e91e4e42d61bd8cfd4c42b1fcfbe1ba38a3eb08c5b82827c817394"
    },
    "verdict": "pass"
  },
  {
    "id": "package-verification",
    "attempt": 4,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b60b738394003ef5a4f7dc6948b6a45b344db6a2f0343b702b831cc9ff56c905",
    "observed": "Shared flow eligible once after focused proofs. Unrelated changes preserved it. Shared changes invalidated it. Duplicate IDs, omitted inputs and late checkpoints rejected.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-credential-blocked-transport",
    "attempt": 12,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b60b738394003ef5a4f7dc6948b6a45b344db6a2f0343b702b831cc9ff56c905",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  },
  {
    "id": "pilot-preview-deployment-gates",
    "attempt": 12,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b60b738394003ef5a4f7dc6948b6a45b344db6a2f0343b702b831cc9ff56c905",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  },
  {
    "id": "split-identity-and-legacy-resumed",
    "attempt": 12,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b60b738394003ef5a4f7dc6948b6a45b344db6a2f0343b702b831cc9ff56c905",
    "observed": "Transport, preview, approval, identity and legacy regression cases passed in temporary repositories.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/plan.txt": "678ab3ff24634fd7e7c1dd1797104a80239c4db05fa2ebf2005fcb082baf4eec"
    },
    "verdict": "pass"
  }
]
```
