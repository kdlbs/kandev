---
created: 2026-12-17
status: complete
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-013
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-014
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-016
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
legacy_specs: []
---

# Phased verification gates and independent progress

## Overview

Enable agents to exhaust all safe independent implementation and local verification work before pausing on external blockers, advance to independent review only when every Implement-gated obligation passes, and enforce carried-forward delivery obligations without losing proof or invalidating independent review.

Extend [verification workflows requirements](../../specs/platform/requirements/verification-workflows.md) and [verification workflows system design](../../specs/platform/system-design/verification-workflows.md) in the `platform` system because it owns shared plan validators, review handoffs, disposable verification controls and harness instructions.

## Scope

### In scope

- Optional phased scenario metadata (`phase`, `prerequisites`, `blocking_gate`, `verification_kind`, explicit `approval`) and strict defaults in `scripts/plan.py`.
- Phase-aware `depends_on` vs `finishes_after` evaluation without deadlocking on carried obligations, read-only dependency/bottleneck diagnostics, separate implementation/review/delivery readiness, split `reviewed_identity` / `delivery_identity`, and `--phase delivery` handoff enforcement.
- Independent review carryover and delivery-gate verification in `scripts/review-handoff.py`.
- Safe capability discovery, bounded transient build/runner contention recovery, and simulated-vs-hosted/device proof provenance in `scripts/kdev-control.mjs`, `scripts/kdev-verification.mjs`, `/qa`, `ui-review.md`, and `/control-kandev`.
- Authoring and workflow alignment across `/spec`, `/plan`, `/feature-workflow` (and references), `/planner-orchestration`, `/spec-driven-development`, `docs/specs/guide/`, and `docs/specs/templates/`.
- Deterministic regression tests modeling both synthetic pilot cases plus positive, negative, legacy and resumed cases with no real provider calls.

### Out of scope

- Product UI, backend engine, workflow configuration or provider behavior changes.
- Silent dependency-graph rewriting, silent waivers, credential creation or automatic external publication.
- Blanket migration of historical plans.

## Technical approach

1. **Plan gates, diagnostics and split identity (`01-plan-gates-and-diagnostics`):** Extend `scripts/plan.py` first so scenario schema, phase-specific `finishes_after` evaluation, read-only diagnostics (`unnecessary_start_dependency`, `external_verification_bottleneck`), separate readiness projections, split `reviewed_identity` / `delivery_identity`, and `--phase delivery` are established and tested before downstream consumers bind to them.
2. **Independent review carryover and delivery enforcement (`02-review-carryover-and-delivery`):** Update `scripts/review-handoff.py` to consume `reviewed_identity`, verify all `implement`+`review` scenarios, require explicit `deferred_obligations` matching `carried_obligations`, reject simulated proof claimed for hosted/device scenarios, and emit `outstanding_delivery_obligations` and `reviewed_attempt_counts` for the delivery gate.
3. **Capability discovery and contention recovery (`03-control-capabilities-and-contention`):** Independently extend `scripts/kdev-control.mjs` and `scripts/kdev-verification.mjs` with read-only capability checks, bounded transient contention retries preserving first failure, and explicit `local_simulated` provenance, plus `/qa`, `ui-review.md`, and `/control-kandev`.
4. **Skills, guides and templates (`04-skills-guides-and-templates`):** Align `/spec`, `/plan`, `/feature-workflow`, `/planner-orchestration`, `/spec-driven-development`, spec guides and templates; gate completion via `finishes_after` on orders `01`–`03` so authored guidance matches final CLI contracts and passes all harness and specification linters.

This keeps all validation logic in existing zero-dependency Python/Node scripts and keeps all edits strictly backward-compatible with `specification_version: 1` and legacy plans.

## Tests

- `AC-PLATFORM-VERIFICATION-WORKFLOWS-013.1`, `013.2` → `scripts/plan.test.py` (`test_phased_scenario_schema_and_approval`) and `.github/scripts/lint-harness-files.py --all` / `scripts/lint-spec-files.py --all`.
- `AC-PLATFORM-VERIFICATION-WORKFLOWS-014.1` → `scripts/plan.test.py` (`test_pilot_credential_blocked_transport`, `test_dependency_diagnostics_read_only`).
- `AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2`, `014.3` → `scripts/plan.test.py` (`test_pilot_preview_deployment_gates`, `test_phase_specific_finishes_after_no_deadlock`, `test_split_identity_delivery_proof_and_tampering`, `test_phased_gates_negative_legacy_and_resumed`) and `scripts/review-handoff.test.py` (`test_review_carryover_and_delivery_gate`).
- `AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1`, `015.2` → `scripts/plan.test.py` (`test_blocker_exhausts_independent_work_without_reselect`), `scripts/review-handoff.test.py` (`test_reviewer_correction_loop_and_failed_gate`), and `scripts/lint-harness-files.test.py`.
- `AC-PLATFORM-VERIFICATION-WORKFLOWS-016.1`, `016.2` → `scripts/kdev-control.test.mjs` (`doctor --capabilities` safe probes, bounded transient contention recovery preserving first failure, and `local_simulated` provenance).

## E2E tests

Nonvisual harness and CLI changes. Exercise real temporary Git repositories, synthetic pilot plan packages, private review JSON records and mock contention runners through `scripts/plan.test.py`, `scripts/review-handoff.test.py` and `scripts/kdev-control.test.mjs` with zero real provider or network calls.

## Work orders

- [x] [Implement phased plan gates, diagnostics and split identity](task-01-plan-gates-and-diagnostics.md)
- [x] [Enforce review carryover and delivery proof checks](task-02-review-carryover-and-delivery.md)
- [x] [Add safe capability discovery, contention recovery and proof provenance](task-03-control-capabilities-and-contention.md)
- [x] [Align spec, plan and workflow skills, guides and templates](task-04-skills-guides-and-templates.md)

## Decisions

The requested efficiency follow-up uses focused checks per contributor,
early risk checkpoints and integrated journey orders. Order 01 covers compact
navigation and scheduling. Orders 03 and 04 cover QA and workflow guidance.
Revalidate the revised candidate independently before delivery.

### 2026-12-17 — Correct phased dependency and review identity gates

- **Source and authority:** Independent reviewer findings returned through the Kandev correction handoff, within the approved implementation scope for this package.
- **Criteria:** No acceptance criterion is replaced. This clarifies `AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2` and reinforces `014.3` under the existing requirements and system design.
- **Previous expectation:** `depends_on` was recursively checked only at Implement; a checked legacy predecessor could satisfy a versioned consumer without evidence; authored work-order commands and manifest Decisions could evade the reviewed identity; an explicit empty `deferred_obligations` list could be approved but rejected at delivery.
- **Current expectation:** `depends_on` still gates start at Implement and both dependency kinds gate completion at the current phase. Versioned consumers require structured predecessor evidence while legacy-only graphs keep status/checklist behavior. Normalized authored work-order and manifest content remains bound to reviewed identity while authorized status, checklist and result-proof updates remain permitted. An unchanged approved report with `deferred_obligations: []` is valid.
- **Checks to repeat:** Both complete Python harness suites; cross-package dependency, legacy compatibility, stale work-order/manifest approval and empty-deferral regressions; both synthetic pilots and `finishes_after` readiness; all four work-order checks; documentation/spec/harness validation; and the full Implement handoff.

### 2026-12-17 — Enforce package-scoped Review dependency readiness

- **Source and authority:** Additional independent Review correction returned by the independent reviewer through the Kandev correction handoff for `branch-cgm`, within this package's approved correction loop.
- **Criteria:** No acceptance criterion is replaced. This clarifies `AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2` and `014.3` and the phase-specific dependency rule in the system design.
- **Previous expectation:** `review-handoff.py` validated the child's report but did not require the selected package's Review readiness. The plan inspector could also apply reviewed order/scenario IDs to a dependency package with matching IDs.
- **Current expectation:** After validation, Review approval requires recomputed readiness with the report applied only to the selected package. Unresolved cross-package Review prerequisites block approval for either dependency type, even when IDs collide. Same-package Review-only proof remains sufficient, and delivery-only deferrals remain Review-ready.
- **Checks to repeat:** Both dependency-edge review blockers and recovery, matching IDs across packages, same-package Review-only proof, delivery-only Review readiness, both synthetic pilots, all four work-order checks, documentation/spec/harness validation, and the full Implement handoff.

## Verification results

Historical receipt compatibility and report-aware verification supersede the prior review candidate. All checks
below passed locally on synthetic inputs. Full logs are retained privately
under the compatibility run directory. Independent Review must use the new identity.

Report-aware closure, scoped predecessor validation and isolated smoke retries supersede prior receipts. All checks
below passed locally on synthetic inputs. Full logs are retained privately
under the fixup run directory. Independent Review must use the new identity.

PR feedback supersedes the earlier package candidate. All checks
below passed locally on synthetic inputs. Full logs are retained privately
under the feedback run directory. Independent Review must use the new identity.

Package verification follow-up supersedes the earlier candidate. All checks
below passed locally on synthetic inputs. Full logs are retained privately
under the package run directory. Independent Review must use the new identity.

Historical verification result, superseded by the Round-5 and later review corrections: A prior candidate was tested on `branch-cgm` against base `7e9761fcedf91cc8d2e5dfa4e009829efc49150f` with working-tree changes present. Its Implement handoff returned `action=complete`, identity `ec81ca7162dd75ca703b804b603d4bd6ed7ede6f7bffde0162864705a7d5f43a`, no diagnostics and all three readiness gates true. The full Plan suite passed 30 tests, Review passed 9 tests, control passed 17 tests, documentation and spec suites passed, and harness lint passed all 221 files. Both synthetic pilots passed. Later independent Review probes found additional blockers and superseded this candidate evidence.

Evidence for that earlier handoff is under `/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-4/`; earlier review-correction evidence remains under `round-2/`, and supplied pre-fix probes are under `/root/.cache/kdev-control/runs/independent-gates.r06MaGrR/`.

Round-5 Review correction: On base `7e9761fcedf91cc8d2e5dfa4e009829efc49150f` with working-tree changes on `branch-cgm`, the reviewer repros showed `review.ready=false` while `review-handoff.py` approved. New tests prove both `depends_on` and `finishes_after` remain blocked when a hosted Review prerequisite is open, including matching order/scenario IDs across packages; appending passing hosted Review proof restores approval. Same-package Review-only proof and delivery-only Review readiness still pass. The implementation now validates the report, scopes its Review proof to the selected package, recomputes Review readiness, and approves only when that gate is ready. The red reproductions and tests are preserved in round-5.

Historical Round-5/6 verification before privacy sanitation (superseded by Round 7): Plan 30 tests; Review 11 tests; control 17 tests; harness lint tests 24 tests; docs tests 9 tests; spec lint tests 36 tests; both synthetic pilots; all four work-order checks; docs/spec validation; and `git diff --check` passed. The initial focused pilot invocation selected a test method without its unittest class and failed collection; the corrected `-k` run passed. The first package `next` after the design clarification reported all linked scenario digests stale; fresh attempts then matched the inputs. A final shell wrapper hit a quoting error while displaying the handoff JSON; direct JSON parsing confirmed the saved result. The Round-6 Implement handoff returned `action=complete`, identity `4262445c8b8cdd7ae76b37417f6e16d99481027e8266b314206b7b29ee6d63fd`, against the stated base. Logs, the handoff JSON, failed attempts and TDD red/green evidence are under `/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/` and `round-6/`. No provider calls or product changes were made.

Historical Round-6 strict recheck before privacy sanitation (superseded by Round 7): Executed the reviewer-supplied `strict-review.py` from the adopted repository with candidate scripts on `PYTHONPATH`. For both dependency kinds, the child reports Implement ready and Review unready; `review-handoff.py` exits 1 with `action=blocked` and the external predecessor named. The output is preserved at `/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-6/strict-review-current.txt`; its evidence was included in task-02 Results.

Round-7 privacy correction: Replaced both reviewer session UUID references in Decisions with role-based attribution, preserving the dates, criteria, source and recorded expectations. A scan of added tracked lines and untracked candidate files found no UUID-shaped private identifiers. After the identity-bound manifest change, reran the Plan (30), Review (11), control (17), harness-lint (24), docs (9) and spec-lint (36) test suites, both synthetic pilots, the strict two-edge Review probe, repository lints and documentation/spec validation. All 127 tests and checks pass. Refreshed all four work orders against the sanitized manifest. The final Implement handoff returned `action=complete` for base `7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, identity `7a869db0cf6be71a86ddefd175a3035becae9028b050e0046afa2a31402eea32`, with no diagnostics. Current evidence and the expected stale-digest attempt are under `/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/`. Review remains open; no approval or publication was recorded.

```bash
python3 scripts/plan.test.py -v
python3 scripts/review-handoff.test.py -v
python3 scripts/lint-harness-files.test.py -v
python3 scripts/lint-spec-files.test.py -v
python3 scripts/list-docs.test.py -v
node --test scripts/kdev-control.test.mjs
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/phased-verification-gates
python3 scripts/plan.py next docs/plans/phased-verification-gates --json
python3 scripts/plan.py handoff docs/plans/phased-verification-gates --phase implement --base 7e9761fcedf91cc8d2e5dfa4e009829efc49150f --json
git diff --check
git status --short --untracked-files=all
```

## Risks

- Splitting `reviewed_identity` from `delivery_identity` could weaken review integrity if pre-review attempt counts or scenario inputs are not bound tightly; mitigate with negative tampering tests covering code, spec, scenario, approval and prior-attempt edits after review.
- Overly eager diagnostics could produce noisy false positives on legitimate `depends_on` edges; keep diagnostics strictly advisory and scoped to blocked external prerequisites or disjoint code inputs.
- Harness file edits must stay under `.github/scripts/lint-harness-files.py` line limits and `docs/specs/spec-lint.json` byte limits.
