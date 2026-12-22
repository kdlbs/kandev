---
created: 2026-12-21
status: implemented
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
legacy_specs: []
---

# Change-aware CI implementation plan

## Overview

Keep verification on every draft and ready PR while avoiding unrelated work.
Build the impact decision first. Resolve dependencies, size shards and validate
reuse against that decision. Compare with full results before applying any rule.

## Scope

### In scope

[Requirement 013](../../specs/platform/requirements/ci-performance.md) and its
[design](../../specs/platform/system-design/change-aware-ci.md) cover cumulative PR selection, cache compatibility,
shadow reports, conditional matrices and mandatory evidence.

### Out of scope

No changes to the hosted limit, automatic bursts, branch protection, review
permissions, retry counts or local verification burden. No rendered product UI.
Publication is deferred to the assigned PR step.

## Technical approach

Extend existing change jobs and the native catalog. Share a small decision
format across jobs without introducing a scheduling service. Keep the existing
ci-test-only-changes.py exemption separate. Apply runner-plan.py after sizing.
Exercise the production selection path using fixtures with a promoted rule.
Live rules start in shadow. Before enabling one through a reviewed base change,
compare full and proposed inventories across representative hosted PRs,
including a changed dependency and a known failing case. Require no unexplained
omissions, missed failures or missing results, and lower predicted occupancy.
Record source, runner labels, timings, cache costs and failed attempts.
Confirm savings with comparable full and focused samples after rollout.
A miss or regression restores full mode. No projected saving counts as measured.

## Tests

Run `(cd apps && pnpm install --frozen-lockfile)` once before package commands
in a fresh checkout. Use Python 3 with PyYAML, repository Node and Go toolchains.
Each order lists its exact root-relative checks and evidence. The final replay
uses local fixtures, without claiming hosted execution. Existing Backend Tests,
Frontend Tests and E2E Tests workflows retain broad validation during shadow.
Hosted capacity, fork holds and cache transfer times require operator observation
before activation. No hosted performance threshold is asserted by local checks.

| Criteria | Scenario | Test and method |
| --- | --- | --- |
| AC-PLATFORM-CI-PERFORMANCE-013.1 | candidate | `.github/scripts/ci-impact_test.py` · `test_candidate_union` |
| AC-PLATFORM-CI-PERFORMANCE-013.1, AC-PLATFORM-CI-PERFORMANCE-013.5 | unsafe-input | `.github/scripts/ci-impact_test.py` · `test_full_fallback` |
| AC-PLATFORM-CI-PERFORMANCE-013.1 | reverse-imports | `.github/scripts/ci-dependencies_test.py` · `test_reverse_closure` |
| AC-PLATFORM-CI-PERFORMANCE-013.1 | web-impact | `.github/scripts/ci-web-dependencies.test.mjs` · `test_web_closure` |
| AC-PLATFORM-CI-PERFORMANCE-013.3 | partition | `apps/web/e2e/scripts/plan-shards.test.ts` · `selected shard counts` |
| AC-PLATFORM-CI-PERFORMANCE-013.3, AC-PLATFORM-CI-PERFORMANCE-013.5 | inventory | `apps/web/e2e/scripts/retry-summary.test.ts` · `selected inventory` |
| AC-PLATFORM-CI-PERFORMANCE-013.4 | reuse | `.github/scripts/ci-reuse_test.py` · `test_compatible_reuse` |
| AC-PLATFORM-CI-PERFORMANCE-013.4, AC-PLATFORM-CI-PERFORMANCE-013.5 | reject-proof | `.github/scripts/ci-reuse_test.py` · `test_invalid_producer` |
| AC-PLATFORM-CI-PERFORMANCE-013.2 | compare | `.github/scripts/ci-shadow_test.py` · `test_shadow_miss` |
| AC-PLATFORM-CI-PERFORMANCE-013.2, AC-PLATFORM-CI-PERFORMANCE-013.5 | shadow | `.github/scripts/ci-shadow_test.py` · `test_shadow_workflow` |
| AC-PLATFORM-CI-PERFORMANCE-013.1, AC-PLATFORM-CI-PERFORMANCE-013.2, AC-PLATFORM-CI-PERFORMANCE-013.3, AC-PLATFORM-CI-PERFORMANCE-013.4, AC-PLATFORM-CI-PERFORMANCE-013.5 | integrated | `.github/scripts/ci-gates_test.py` · `test_selected_workflows` |
| AC-PLATFORM-CI-PERFORMANCE-013.5 | missing | `.github/scripts/ci-gates_test.py` · `test_required_evidence` |

## Work orders

- [x] [Task 01 · Classify the full PR candidate](task-01-impact.md)
- [x] [Task 02 · Resolve affected suites and runtime consumers](task-02-dependencies.md)
- [x] [Task 03 · Size and verify selected E2E manifests](task-03-shards.md)
- [x] [Task 04 · Validate incremental compilation and unit evidence](task-04-reuse.md)
- [x] [Task 05 · Compare proposed coverage with full outcomes](task-05-shadow.md)
- [x] [Task 06 · Apply verified selection and reconcile required gates](task-06-gates.md)
- [x] [Task 07 · Isolate E2E pnpm installation](task-07-isolate-e2e-pnpm.md)

## Verification results

Focused checks are recorded in evidence/01.txt through evidence/06.txt.
Local Playwright discovery projected 19 browser shards and one container
shard with count fallback. Hosted timings and comparison data remain pending.
The storage policy stays in shadow mode. The first backend test shard records
Go impact for eligible changes without reducing coverage. Node compilation
can reuse cached work. SHA-stamped binaries and required tests still run fresh.

## Risks

Missing dependency edges are the main risk. Prefer broad runs when coverage
is uncertain. Preserve previous producer identities on partial reruns and reject
unrelated artifacts. Shadow reports have an initial cost and provide no instant
queue relief. No product viewport or screenshot review applies.

## Decisions

The user retained draft verification and the 60-job capacity with operator-only
bursts. The [selection decision](../../decisions/2026-12-21-change-aware-ci.md)
preserves full integration runs and keeps activation independent of deployment.
