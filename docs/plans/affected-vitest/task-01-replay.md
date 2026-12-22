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
  timeout, missing discovery, mutable and unbounded dynamic targets, and
  bounded/unbounded target fixtures all retained full coverage with explicit
  reasons and preserved raw matches. Unverifiable or dirty checkouts are
  rejected, worker environments are allowlisted and credential-free, and
  inherited Git overrides are cleared.
- Seeded-miss fixtures covered repeated names, skipped/todo cases, a terminal
  failure, a collection failure, hook-only module failures outside selection
  and a recovered retry. Exact missed identities stayed distinct from
  recoveries; excluded recoveries block promotion on either proposal;
  inconsistent retry/flaky diagnostics remain unknown; removed, duplicate,
  cancelled, stale, unhandled-error and mismatched shard inputs stay
  inconclusive until the complete pair is restored.
- Real artifact join verified both original shard report counts, module
  identities, hashes and job conclusions for three complete PR replays and
  the reference push. Invalid job evidence suppresses modeled jobs and
  runner savings. Full fallback rates, blocked/unassessed counts and
  host-importer counts are reported separately for the five synthetic
  controls and three PR samples. Every sample found no meaningful reduction
  after analysis cost; projections retained two jobs with negative net
  runner time. No live jobs were saved.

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

Second review blockers were reproduced and fixed: destructured parameter
shadowing, local functions named like path helpers and leading-slash
Vite root-relative targets are rejected conservatively unless proven bounded,
while the bounded literal control remains proven disjoint; missing workflow or
shard-job provenance and non-success conclusions suppress modeled jobs and
runner savings; Git helpers clear every inherited `GIT_*` override and isolate
global/system Git configuration. Evidence files 07 and 08 preserve the second
red/green regression run, and 09 records the refreshed replay.

Third review correction: promotion eligibility requires a verified, nonempty
strict subset of the full discovery catalog for the conservative selection.
Full fallback with zero excluded cases, empty selections and selections with
identities outside discovery return `promotionEligible=false`; a narrower
native result with full conservative selection is negative, while a
legitimate narrow strict subset remains positive. Evidence files 10 and 11
preserve the third red/green regression run, and 12 records the refreshed
offline replay with all three PR samples at `promotionEligible=false`.

### Hashed receipts

Preserved first failures and TDD red/green evidence are under
`docs/plans/affected-vitest/evidence/`. The current receipt digest is
`dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085` and covers all five scenarios with final verdict `pass`.

```json
[
  {
    "id": "isolated-source",
    "attempt": 1,
    "revision": "historical first implementation checkpoint",
    "digest": "historical-red-run-before-review-fixes",
    "observed": "Initial disposable-copy query failed with UNRESOLVED_IMPORT for the missing frontend timing helper; preserved in first-failures note.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/01-first-failures.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/01-first-failures.txt": "30228a85a0dfc7e08e8da1258ee454344e85f5cd62c3d910ebf1f46ef99ecb64"
    },
    "verdict": "fail"
  },
  {
    "id": "isolated-source",
    "attempt": 2,
    "revision": "0c6ab1cb5cc + review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Unfiltered real-tree query matched direct branch-filter and transitive repo-filter tests, excluded ansi, stayed a strict subset of 3,862 discovered modules, and the conservative union retained full fallback solely from the unchanged host importer; worker used the isolated allowlisted environment.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt": "249b622b65a855cdbca3119257dcd698a35a1172fbd7be9bb1c624fb805d8eab",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass",
    "resolution": "Copied the timing helper into the fixture and reran the unfiltered query; verified control membership, strict subset and host-importer fallback."
  },
  {
    "id": "native-candidate",
    "attempt": 1,
    "revision": "historical first implementation checkpoint",
    "digest": "historical-red-run-before-review-fixes",
    "observed": "Initial multi-project fixture query omitted the alias browser test because inline projects lacked inherited resolve aliases; preserved in first-failures note.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/01-first-failures.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/01-first-failures.txt": "30228a85a0dfc7e08e8da1258ee454344e85f5cd62c3d910ebf1f46ef99ecb64"
    },
    "verdict": "fail"
  },
  {
    "id": "native-candidate",
    "attempt": 2,
    "revision": "0c6ab1cb5cc + review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Draft and ready merges retained earlier transitive consumers, removed base edges, alias re-exports, literal lazy imports and all current changed test instances with exact project/path sets and hashes.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt": "249b622b65a855cdbca3119257dcd698a35a1172fbd7be9bb1c624fb805d8eab",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass",
    "resolution": "Enabled project alias inheritance and verified exact project/path sets and content hashes across both updates."
  },
  {
    "id": "broad-fallback",
    "attempt": 1,
    "revision": "historical first implementation + pre-fix review working tree",
    "digest": "historical-red-run-before-review-fixes",
    "observed": "Pre-fix tests exposed mutable let initializer accepted as a constant target, missing checkout verification and inherited Git overrides; first failures are preserved.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/01-first-failures.txt",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/01-first-failures.txt": "30228a85a0dfc7e08e8da1258ee454344e85f5cd62c3d910ebf1f46ef99ecb64",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt": "284e41521468aa67dbd6e2eb40dc3fb0e00f21eaa5e1d30aa7d543db74a48402"
    },
    "verdict": "fail"
  },
  {
    "id": "broad-fallback",
    "attempt": 2,
    "revision": "0c6ab1cb5cc + review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Five single-file controls and proof-boundary fixtures passed: host hash unchanged, host sole or concurrent as expected, mutable and unbounded targets fallback full, unverifiable and dirty checkouts blocked, worker environment allowlisted, Git overrides cleared, and raw matches retained through moves/deletions.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt": "249b622b65a855cdbca3119257dcd698a35a1172fbd7be9bb1c624fb805d8eab",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass",
    "resolution": "Required immutable const bindings, verified Git producer checkouts and clean relevant files, added minimal worker environment allowlist, and cleared inherited Git override variables."
  },
  {
    "id": "seeded-misses",
    "attempt": 1,
    "revision": "historical first implementation + pre-fix review working tree",
    "digest": "historical-red-run-before-review-fixes",
    "observed": "Initial fixture expected 2 passed cases but observed 3; review red run also showed afterAll module failure missed, excluded recovery still promotable, and inconsistent retry/flaky diagnostic unflagged.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/01-first-failures.txt",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/01-first-failures.txt": "30228a85a0dfc7e08e8da1258ee454344e85f5cd62c3d910ebf1f46ef99ecb64",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt": "284e41521468aa67dbd6e2eb40dc3fb0e00f21eaa5e1d30aa7d543db74a48402"
    },
    "verdict": "fail"
  },
  {
    "id": "seeded-misses",
    "attempt": 2,
    "revision": "0c6ab1cb5cc + review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Repeated failures, collection failures, hook-only module failures, skipped/todo cases, excluded recoveries and inconsistent diagnostics behave distinctly; excluded recoveries block promotion on either proposal and incomplete or stale evidence remains inconclusive.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt": "249b622b65a855cdbca3119257dcd698a35a1172fbd7be9bb1c624fb805d8eab",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass",
    "resolution": "Corrected multiset expectations, attributed module failures without failed assertions once, treated excluded recoveries as blocking and flagged inconsistent retry/flaky diagnostics."
  },
  {
    "id": "replay-cost",
    "attempt": 1,
    "revision": "historical first implementation + pre-fix review working tree",
    "digest": "historical-red-run-before-review-fixes",
    "observed": "Review red run showed invalid job provenance still projected positive runner savings, job conclusions were unvalidated, and blocked summary samples skipped host/meaningful unknown counts.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/01-first-failures.txt",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/01-first-failures.txt": "30228a85a0dfc7e08e8da1258ee454344e85f5cd62c3d910ebf1f46ef99ecb64",
      "docs/plans/affected-vitest/evidence/02-tdd-red.txt": "284e41521468aa67dbd6e2eb40dc3fb0e00f21eaa5e1d30aa7d543db74a48402"
    },
    "verdict": "fail"
  },
  {
    "id": "replay-cost",
    "attempt": 2,
    "revision": "0c6ab1cb5cc + review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Refreshed three matching PR replays and five synthetic controls all joined complete artifacts with no missed failures; all required full fallback and reported no meaningful reduction. One/two-job models, negative savings, unavailable timing, invalid job evidence, conclusions and blocked summary counts passed checks.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt",
      "docs/plans/affected-vitest/evidence/06-replay-summary.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/03-implementation-green.txt": "249b622b65a855cdbca3119257dcd698a35a1172fbd7be9bb1c624fb805d8eab",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a",
      "docs/plans/affected-vitest/evidence/06-replay-summary.txt": "68e9b53b01558dac52d0f69c5bb91921d16d61fb1377a9db050b00a35683186b"
    },
    "verdict": "pass",
    "resolution": "Validated job conclusions and identities, suppressed projections and savings on invalid timing, and counted blocked samples in host-unassessed and meaningful-unknown totals; refreshed the offline replay and summary."
  },
  {
    "id": "isolated-source",
    "attempt": 3,
    "revision": "2430bd3d8fa + second review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Unfiltered real-tree query still matched direct branch-filter and transitive repo-filter tests, excluded ansi, stayed a strict subset of 3,862 discovered modules, and retained conservative fallback solely from the unchanged host importer; worker isolation and full tests passed.",
    "resolution": "Preserved the bounded literal control and reran the unfiltered isolated-source query under the allowlisted worker environment.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/08-review2-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/08-review2-green.txt": "b13e2bb4e8b12dbc059e93c1e7c4d26f1baeaba2f059203284862f031ba8d1c9",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "native-candidate",
    "attempt": 3,
    "revision": "2430bd3d8fa + second review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Draft and ready multi-project merges retained earlier consumers, removed base edges, aliases, literal lazy imports and changed test instances with exact identities and hashes after conservative ambiguity changes.",
    "resolution": "Reran the multi-project draft/ready replay checks after tightening dynamic-import proof rules.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/08-review2-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/08-review2-green.txt": "b13e2bb4e8b12dbc059e93c1e7c4d26f1baeaba2f059203284862f031ba8d1c9",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "broad-fallback",
    "attempt": 3,
    "revision": "2430bd3d8fa + second review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Broad fallback now rejects mutable, shadowed destructured, local-call and leading-slash unsupported dynamic targets, keeps bounded literal targets proven disjoint, rejects unverifiable/dirty checkouts, isolates worker env, clears all GIT_* overrides and preserves raw matches.",
    "resolution": "Required immutable imported path helpers, rejected destructured/shadowed/local/root-relative unsupported targets conservatively, cleared all GIT_* overrides with isolated Git config, and added red/green regressions.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/07-review2-red.txt",
      "docs/plans/affected-vitest/evidence/08-review2-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/07-review2-red.txt": "ba7b606ea3a44eae7bef63543512ae8d87a252a9ddc4a1befb1edba2ec99da8b",
      "docs/plans/affected-vitest/evidence/08-review2-green.txt": "b13e2bb4e8b12dbc059e93c1e7c4d26f1baeaba2f059203284862f031ba8d1c9",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-misses",
    "attempt": 3,
    "revision": "2430bd3d8fa + second review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Repeated failures, hook-only module failures, excluded recoveries, inconsistent retry/flaky diagnostics and incomplete shard evidence remain distinct; excluded recoveries block promotion and partial evidence remains inconclusive.",
    "resolution": "Reran seeded-miss and recovery regressions with the final proof and evidence rules.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/08-review2-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/08-review2-green.txt": "b13e2bb4e8b12dbc059e93c1e7c4d26f1baeaba2f059203284862f031ba8d1c9",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "replay-cost",
    "attempt": 3,
    "revision": "2430bd3d8fa + second review fixes working tree",
    "digest": "456bf6287a00880e0d80c1e0a8f9368d1c540fea1d774f5d00f11c7a7e1e4410",
    "observed": "Missing or mismatched workflow/shard provenance and non-success conclusions now suppress modeled jobs and runner savings. Refreshed replay: 3 PR samples complete with no missed failures, 5 controls full fallback, host sole 3/concurrent 2, no meaningful reduction.",
    "resolution": "Required positive workflow/job provenance and success conclusions, blocked projections when absent, and refreshed the real replay summary.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/07-review2-red.txt",
      "docs/plans/affected-vitest/evidence/08-review2-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt",
      "docs/plans/affected-vitest/evidence/09-review2-replay-summary.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/07-review2-red.txt": "ba7b606ea3a44eae7bef63543512ae8d87a252a9ddc4a1befb1edba2ec99da8b",
      "docs/plans/affected-vitest/evidence/08-review2-green.txt": "b13e2bb4e8b12dbc059e93c1e7c4d26f1baeaba2f059203284862f031ba8d1c9",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a",
      "docs/plans/affected-vitest/evidence/09-review2-replay-summary.txt": "7d466ce5812666d6f6f7ef040d9c5d46fb6879131b99718d6362ff1373558fd4"
    },
    "verdict": "pass"
  },
  {
    "id": "isolated-source",
    "attempt": 4,
    "revision": "e0c67f9a2ff + third review selection guard working tree",
    "digest": "dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085",
    "observed": "Full affected-vitest and timing suite passed with the strict catalog-subset promotion guard; isolated-source still matched direct and transitive consumers, excluded ANSI, stayed a strict subset of 3,862 modules and retained conservative full fallback.",
    "resolution": "Reran the complete affected-vitest and timing suite and workflow contract after the promotion guard.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/11-review3-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/11-review3-green.txt": "60f2e94857fb9d4e293d04e386a411e0373e745ebc379e646da5c934be3ee79c",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "native-candidate",
    "attempt": 4,
    "revision": "e0c67f9a2ff + third review selection guard working tree",
    "digest": "dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085",
    "observed": "Draft and ready multi-project merges retained earlier consumers, aliases, literal lazy imports and changed test instances; the strict subset guard did not alter discovery selection.",
    "resolution": "Reran the complete affected-vitest and timing suite and workflow contract after the promotion guard.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/11-review3-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/11-review3-green.txt": "60f2e94857fb9d4e293d04e386a411e0373e745ebc379e646da5c934be3ee79c",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "broad-fallback",
    "attempt": 4,
    "revision": "e0c67f9a2ff + third review selection guard working tree",
    "digest": "dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085",
    "observed": "Broad fallback, host-importer counts, proof boundaries, checkout verification, worker isolation and Git override clearing remain unchanged; full tests passed.",
    "resolution": "Reran the complete affected-vitest and timing suite and workflow contract after the promotion guard.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/11-review3-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/11-review3-green.txt": "60f2e94857fb9d4e293d04e386a411e0373e745ebc379e646da5c934be3ee79c",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "seeded-misses",
    "attempt": 4,
    "revision": "e0c67f9a2ff + third review selection guard working tree",
    "digest": "dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085",
    "observed": "Repeated failures, hook-only module failures, excluded recoveries and incomplete shards remain distinct and block promotion; the strict subset guard preserves legitimate narrow selections.",
    "resolution": "Reran the complete affected-vitest and timing suite and workflow contract after the promotion guard.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/11-review3-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/11-review3-green.txt": "60f2e94857fb9d4e293d04e386a411e0373e745ebc379e646da5c934be3ee79c",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a"
    },
    "verdict": "pass"
  },
  {
    "id": "replay-cost",
    "attempt": 4,
    "revision": "e0c67f9a2ff + third review selection guard working tree",
    "digest": "dfcce392251a1b04e27700d4f82d7ac87f2e01865fba356a1ea7f65b5d097085",
    "observed": "Promotion eligibility now rejects full conservative selection with a narrower native result, empty selections and selections outside discovery, while a legitimate narrow strict subset remains eligible. Refreshed offline replay kept 3 PR samples complete with no missed failures and all at promotionEligible=false (selectedModules=3862, excludedCases=0), 5 controls full fallback, host sole 3/concurrent 2, and no meaningful reduction.",
    "resolution": "Required a verified, nonempty strict subset of full discovery for conservative promotion eligibility, explicitly excluded full fallback, added red/green regressions and refreshed the offline replay summary.",
    "evidence": [
      "docs/plans/affected-vitest/evidence/10-review3-red.txt",
      "docs/plans/affected-vitest/evidence/11-review3-green.txt",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt",
      "docs/plans/affected-vitest/evidence/12-review3-replay-summary.txt"
    ],
    "sha256": {
      "docs/plans/affected-vitest/evidence/10-review3-red.txt": "d59af6851070457b827975b57080fbce8dbc164cd21f25ac208f14a208b534e5",
      "docs/plans/affected-vitest/evidence/11-review3-green.txt": "60f2e94857fb9d4e293d04e386a411e0373e745ebc379e646da5c934be3ee79c",
      "docs/plans/affected-vitest/evidence/04-workflow-contract.txt": "d5b7036bbe23fe70d9478fd0fdcfe83ae4a268ef56cfc06a95c1c08d0049033a",
      "docs/plans/affected-vitest/evidence/12-review3-replay-summary.txt": "3c51ac14bf087d310683f4cd4bd5f0c232057495a0df2fc2dc004292827af805"
    },
    "verdict": "pass"
  }
]
```
