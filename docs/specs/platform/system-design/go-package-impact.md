---
status: current
system: platform
requirements:
  - REQ-PLATFORM-GO-IMPACT-001
---

# Offline Go package impact evidence

For REQ-PLATFORM-GO-IMPACT-001, Platform evaluates the [change-aware CI](change-aware-ci.md)
projection under the [selection decision](../../../decisions/2026-12-21-change-aware-ci.md).
Only ordinary Linux packages are candidates. Leave the live pilot, jobs and gates unchanged.

## Establish the sample (criteria 1 and 2)

Inventory existing backend-tests.yml PR runs before analysis. Keep a private
manifest of repository, PR, workflow revision, run, attempts, job IDs and
conclusions, artifact IDs, digests and availability. Match the checkout log
to the tested merge, verify its ordered base and PR head parents and tree,
and check SQLite source against that merge. Never substitute a squash commit,
current PR base or run head for the tested checkout. Require verified local
trees and historical workflow rules. Flag expired, truncated, ambiguous or
unavailable inputs explicitly. Keep incomplete samples separate.

## Paired discovery (criterion 1)

Use the verified base-to-merge raw NUL-delimited diff without rename detection.
Apply ci-impact.py bounds and documentation exemptions equally across PR states.
Allow proven embedded assets in offline fixtures. Preserve full overrides.
Structural, shared, generated, module, unknown runtime or unowned changes
project full with reasons. Keep diagnostic closure separate from that decision.

Run module-local go list -mod=readonly -json once per tree and distinct
configuration in isolated snapshots with network disabled and prepared dependencies.
Match historical toolchain, GOOS, GOARCH, cgo, default Linux discovery, race
and applicable Windows and SQLite tag combinations including fts5 and sqlite_fts5.
Record unavailable variants as incomplete. Reuse ci-dependencies.py affected
with normalized module-relative directories. Union production, cgo, internal
and external test files and their embed sets. Follow Imports, TestImports and
XTestImports in reverse across both trees to a fixed point. Preserve old and
platform-only consumers separately from executable Linux ImportPath identities.
Require valid, complete inventories and ownership across revisions or fall back to full.

## Reconcile recorded execution (criteria 2 and 3)

- Derive expected ordinary owners from merge discovery and the tested workflow's
  newline-inclusive cksum partition and pinned exceptions. Reconcile all four
  test-results-N.json streams by exact import path and shard. Exclude only the
  dedicated task repository SQLite package. Flag unexpected, missing, duplicate
  or wrong-shard terminals. Distinguish corroborated no-test packages from
  unexplained skips. Neither counts as a test pass.
- Require three normal backend-repository-N archives. Validate selection.json
  identity, mode, completeness and exact disjoint coverage of the same inventory
  using the historical repository-test-shard.py rules. Check results.jsonl
  against selected top-level tests. Keep PostgreSQL cohorts separate.
- Keep Windows, ambient, PostgreSQL, sidebar, SDK and static checks mandatory
  where applicable. Read existing attempt-level job outcomes by matrix member
  and verify conditional skips against historical predicates. Report job-level
  coverage only. Missing members, cancellations or unclear skips leave gaps.
- Preserve ordered build, package, test and subtest failures before reducing
  results. Join retries by verified producer, attempt and original identity.
  Keep recovered misses outside the projection and retained failures distinct.
  Never infer attempt provenance from artifact names. Ambiguous history or
  malformed evidence leaves the comparison incomplete while retaining known misses.

## Cost and output (criterion 4)

Read bounded local data without executing archived scripts. Keep raw records
private. Report proposed and actual sets, misses, gaps and reasons per run.
Record input bytes, graph call count, elapsed time by stage, total CPU and
peak memory for the evaluator including children, with host and cache context.
Separate retrieval from analysis. No measured savings follow from package counts.
Incomplete comparisons and misses block narrowing. Any live proposal requires
separate review after cost and coverage evidence exists.
