---
id: "01-replay"
specification_version: 1
title: "Replay frontend unit evidence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.1
  - AC-PLATFORM-CI-PERFORMANCE-013.2
  - AC-PLATFORM-CI-PERFORMANCE-013.7
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Task 01 · Replay frontend unit evidence

## Summary

Produce a repeatable comparison using installed Vitest and existing two-shard
evidence. Record where native matching loses coverage and what a safe proposal
would cost.

## In scope

- Implement and document a bounded offline replay and local fixtures.
- Capture measured discovery, native and conservative proposals, actual case
  outcomes, unknowns, analysis costs and conditional projections.

## Out of scope

No production test selection, workflow changes, builds, other suites or UI.

## Acceptance

1. Unfiltered native selection finds direct and transitive consumers of a real isolated edit and excludes unrelated controls before broadening.
2. Actual results expose both classes of missed failure and incomplete joins.
3. Findings separate real, seeded and projected data, quantify full fallback by cause and report whether meaningful savings remain.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/affected-vitest.mjs", ".github/scripts/affected-vitest.test.mjs",
    ".github/scripts/ci-impact.py", ".github/scripts/ci-web-dependencies.mjs",
    ".github/scripts/frontend-timings.mjs", ".github/scripts/frontend-timings.test.mjs",
    ".github/scripts/frontend-tests-workflow-contract_test.py", ".github/workflows/frontend-tests.yml",
    "apps/pnpm-lock.yaml", "apps/web/package.json", "apps/web/tsconfig.json",
    "apps/web/vite.config.ts", "apps/web/vitest.config.ts", "apps/web/vitest.setup.ts",
    "apps/web/vitest.setup.node.ts", "apps/web/vitest.setup.locales.ts",
    "apps/web/scripts/vitest-project-selection.ts", "apps/web/scripts/vitest-ci-reporter.ts",
    "apps/web/scripts/vitest-ci-sequencer.ts", "apps/web/lib/utils/branch-filter.ts",
    "apps/web/lib/utils/branch-filter.test.ts", "apps/web/lib/utils/repo-filter.ts",
    "apps/web/lib/utils/repo-filter.test.ts", "apps/web/lib/utils/ansi.ts",
    "apps/web/lib/utils/ansi.test.ts", "apps/web/lib/plugins/host.ts"
  ],
  "scenarios": [
    {"id":"isolated-source","owner":"01-replay","ac":["AC-PLATFORM-CI-PERFORMANCE-013.1","AC-PLATFORM-CI-PERFORMANCE-013.7"],"setup":"Change only the branch scorer in a disposable copy of the real web tree","action":"Set config.related from the absolute changed source and call getRelevantTestSpecifications() without arguments against full discovery","expected":"Raw matches include branch-filter and transitive repo-filter tests and exclude the discovered ansi test before policy broadening","check":"isolated-source asserts exact query inputs, independent control membership and strict subset of full discovery","surfaces":[]},
    {"id":"native-candidate","owner":"01-replay","ac":["AC-PLATFORM-CI-PERFORMANCE-013.1"],"setup":"Two commits change a leaf then add and edit tests in a multi-project fixture","action":"Replay base to verified merge for draft and ready events with a removed edge, alias and literal lazy import","expected":"Both updates include the earlier transitive consumers and all current changed test instances against full discovery","check":"native-candidate compares exact project/path sets and hashes","surfaces":[]},
    {"id":"broad-fallback","owner":"01-replay","ac":["AC-PLATFORM-CI-PERFORMANCE-013.1","AC-PLATFORM-CI-PERFORMANCE-013.7"],"setup":"Vary shared setup, config, lockfile, generated input/output, moves, deletion, unresolved alias and the unchanged computed importer in apps/web/lib/plugins/host.ts","action":"Audit both trees, compare provably bounded and unresolved import targets, then inject wrong parents, force-full, timeout and missing discovery","expected":"Unbounded host URL forces full even for unrelated edits, proven disjoint targets clear only their own reason, missing discovery yields unknown catalog, retaining both move paths and raw matches when available","check":"broad-fallback compares reasons and inventory with unfiltered discovery","surfaces":[]},
    {"id":"seeded-misses","owner":"01-replay","risk":"high","cadence":"early","ac":["AC-PLATFORM-CI-PERFORMANCE-013.2","AC-PLATFORM-CI-PERFORMANCE-013.7"],"setup":"Two shard pairs with repeated names, skipped cases and an excluded indirect consumer","action":"Seed a terminal failure, collection failure and recovered retry outside the proposal, then corrupt, duplicate, cancel or remove a shard and restore it","expected":"Exact missed identities survive failed runs, recovery stays distinct, partial and stale results remain unknown until restored","check":"seeded-misses asserts multiset differences and incomplete verdicts","surfaces":[]},
    {"id":"replay-cost","owner":"01-replay","ac":["AC-PLATFORM-CI-PERFORMANCE-013.2","AC-PLATFORM-CI-PERFORMANCE-013.7"],"setup":"Existing matching full frontend artifacts and current installed project discovery","action":"Replay each real candidate and the fixed control matrix separately, tally all fallback causes including host-only and overlapping causes","expected":"Report discrepancies, fallback frequencies, measured costs and net projections separately, explicitly identifying no meaningful reduction or insufficient proof","check":"replay-cost validates arithmetic and inspect real JSON against both original shard reports","surfaces":[]}
  ]
}
```

## Verification

Start with seeded-misses. The highest risk is a green final status masking
a missed first failure. Keep the original and modified reports separate and
show the excluded recovered identity even when both native totals agree.

For isolated-source, change only `SCORE_LEAF_EXACT` in the real
`lib/utils/branch-filter.ts` in a disposable checkout. Save the diff and
validate the only related path is that absolute source. Assert no filters
on either Vitest call. Verify all three control files are present in
discovery. Inspect the direct import and the chain through `repo-filter.ts`
independently. Use expected names only in assertions after the query.
A timeout, missing control or full native match cannot pass this check.
Keep a later conservative full fallback visible even on native success.

For broad-fallback and replay-cost use five separate single-file edits
to the branch scorer, ANSI utility, branch-filter test, shared
`vitest.setup.ts` and `vitest.config.ts`. Hold `lib/plugins/host.ts`
unchanged and verify its hash in both trees for each edit. Inspect the
default importer and URL resolution even for already broad cases. Include
a separate fixture with a constrained literal target set and another
allowing a local target. Assert only the proven boundary clears its reason.
Record all reasons, sole and overlapping host counts, full, narrower and
unknown counts out of five, then repeat the accounting separately per
real PR sample. Keep missing assessments explicit. Inspect projections
after analysis cost and state when there is no meaningful reduction.
Do not infer a production rate from seeded edits.

Use an existing completed frontend PR run with both reports, timing snapshot,
job metadata and verifiable merge parents. Obtain only JSON in a private
directory identified by A4_INPUT. Record run URL, attempt, artifact IDs,
digests, source and command. Match checkout and dependencies to the producer.
If the merge tree is unavailable, use another verified run. A push can serve
as a full reference for labeled synthetic controls only. Never claim a PR
comparison from unmatched inputs. Record missing evidence as blocked.
Use a fresh disposable checkout without credentials for candidate code.

```bash
(cd apps && pnpm install --frozen-lockfile)
node --test --test-name-pattern=seeded-misses .github/scripts/affected-vitest.test.mjs
node --test .github/scripts/affected-vitest.test.mjs .github/scripts/frontend-timings.test.mjs
python3 .github/scripts/frontend-tests-workflow-contract_test.py
node .github/scripts/affected-vitest.mjs --input "${A4_INPUT:?}" --controls --output "$A4_INPUT/comparison.json"
git diff --check
```

Inspect the JSON against original case counts and identities for each shard.
Retain timing and memory for the unfiltered related query including failed
attempts. Verify one- and two-job models, negative net savings and unavailable
timing using deterministic fixtures. Record no live jobs saved. Keep existing
CI responsible for full execution. No rendered surfaces apply.

## Files likely touched

- `.github/scripts/affected-vitest.mjs`
- `.github/scripts/affected-vitest.test.mjs`
- `docs/plans/affected-vitest/plan.md` and this order for findings and proof.

## Dependencies

None. Use local read-only copies of existing CI evidence.

## Risks

An unrestricted native query can be costly. Bound it before the integrated
replay and report limits and failures. Artifact retention limits reproducibility.

## Parallelism

sequential

## Inputs

Platform change-aware CI, frontend unit evaluation and parent decision.
Use the timing reporter and sequencer as the current evidence contract.

## Results

Implemented and verified against the acceptance criteria:

- Unfiltered discovery and native selection were exercised on a disposable
  copy of the real web tree with one isolated branch-scorer edit. Direct
  `branch-filter.test.ts` and transitive `repo-filter.test.ts` matched while
  `ansi.test.ts` did not; controls were present before matching, the raw
  result was a strict subset of the 3,862 discovered modules, and the
  conservative proposal still retained full coverage solely from the
  unchanged `lib/plugins/host.ts` computed importer.
- The multi-project fixture verified exact project/path sets and hashes for
  draft and ready merges. Both updates retained earlier consumers, base-tree
  edges removed by a later change, alias re-exports and literal lazy imports;
  added and edited test instances matched current discovery.
- Broad-fallback verified the five single-file edits with the real host hash
  unchanged in both trees. The host importer was the sole cause for branch
  scorer, ANSI utility and branch-filter test edits, and concurrent with
  setup/config for those two. Wrong parents, force-full, moves, deletions,
  timeout, missing discovery and bounded/unbounded dynamic-target fixtures
  all retained full coverage with explicit reasons and preserved raw matches.
- Seeded-miss fixtures covered repeated names, skipped/todo cases, a terminal
  failure, a collection failure outside selection and a recovered retry.
  Exact missed identities stayed distinct from recoveries; removed, duplicate,
  cancelled, stale, unhandled-error and mismatched shard inputs remained
  inconclusive until the complete pair was restored.
- Real artifact join verified both original shard report counts, module
  identities and hashes for three complete PR replays and the reference push.
  Full fallback rates and host-importer counts are reported separately for
  the five synthetic controls and three PR samples. Every sample found no
  meaningful reduction after analysis cost; projections retained two jobs
  with negative net runner time. No live jobs were saved.

Structured evidence is retained privately under `A4_INPUT/comparison.json`.
Sanitized findings and run/artifact identities are recorded in
[plan.md](plan.md#verification-results). The required checks run:

```bash
(cd apps && pnpm install --frozen-lockfile)
node --test --test-name-pattern=seeded-misses .github/scripts/affected-vitest.test.mjs
node --test .github/scripts/affected-vitest.test.mjs .github/scripts/frontend-timings.test.mjs
python3 .github/scripts/frontend-tests-workflow-contract_test.py
node .github/scripts/affected-vitest.mjs --input "${A4_INPUT:?}" --controls --output "$A4_INPUT/comparison.json"
git diff --check
```
