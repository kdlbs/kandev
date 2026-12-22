---
created: 2026-12-22
status: implemented
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
legacy_specs: []
---

# A4 · Evaluate affected frontend unit tests

## Overview

Measure how well Vitest identifies affected tests before considering any
coverage change. One independent order combines native discovery, comparison
and cost reporting because the same project identities drive all three.

## Scope

### In scope

Extend the [Platform requirement](../../specs/platform/requirements/ci-performance.md)
and [change-aware design](../../specs/platform/system-design/change-aware-ci.md).
Replay existing frontend evidence for the [parent initiative](../change-aware-ci/plan.md).
Preserve draft and ready parity and every required check.

### Out of scope

No live workflow edits, exclusion policy, integration changes, runner changes,
new capacity, Nx, Go, Playwright, profiling, build benchmarks or UI.
Publication is deferred to the assigned PR step. Target one PR without merge.

## Technical approach

Use a local Node entry point in .github/scripts/affected-vitest.mjs with
Vitest loaded from apps/web. Keep the existing timing validator and storage
policy untouched. Use the same candidate checks as ci-impact.py before its
storage filter. Supply the two shard artifact directories, snapshot JSON,
event and job metadata independently of the tested code. Save structured
evidence privately and a sanitized findings summary here. A replay can read
failed attempts without changing the success-only frontend gate.

Set `config.related` from absolute changed source paths and call
`getRelevantTestSpecifications()` without arguments on the full web
catalog. Require independent positive and negative controls. Measure
fallback frequency across the fixed controls and separately across real
PRs. Retain the unchanged plugin importer as a possible source of full
fallback unless both trees establish a safe boundary.

## Tests

All methods below live in `.github/scripts/affected-vitest.test.mjs`.

| Acceptance criterion | Method | Evidence |
| --- | --- | --- |
| AC-PLATFORM-CI-PERFORMANCE-013.1, AC-PLATFORM-CI-PERFORMANCE-013.7 | isolated-source | Unfiltered direct and transitive matches and unrelated exclusion |
| AC-PLATFORM-CI-PERFORMANCE-013.1 | native-candidate | Native project IDs, cumulative edits and old consumers |
| AC-PLATFORM-CI-PERFORMANCE-013.1, AC-PLATFORM-CI-PERFORMANCE-013.7 | broad-fallback | Unchanged host importer, proof boundaries and full reasons |
| AC-PLATFORM-CI-PERFORMANCE-013.2, AC-PLATFORM-CI-PERFORMANCE-013.7 | seeded-misses | Omitted failure, recovery and invalid evidence |
| AC-PLATFORM-CI-PERFORMANCE-013.2, AC-PLATFORM-CI-PERFORMANCE-013.7 | replay-cost | Real artifact join, fallback rates and net projections |

## Work orders

- [x] [Task 01 · Replay frontend unit evidence](task-01-replay.md)

## Verification results

Implementation at `1ee69808a0` with installed Vitest 4.1.11 discovered
465 node, 2,275 browser and 1,122 browser-locales modules with unfiltered
`globTestSpecifications()` (3,862 total). The replay command was run with
private structured evidence under `A4_INPUT`:

```bash
node .github/scripts/affected-vitest.mjs --input "$A4_INPUT" --controls --output "$A4_INPUT/comparison.json"
```

Reference push [run 51066229181](https://github.com/kdlbs/kandev/actions/runs/51066229181)
at `1ee69808a0`, attempt 1, artifacts 17551790522, 17551324913 and
17550826391, contained both complete shards: 3,862 modules, 36,042 cases,
4 skipped, 0 failed and 0 retries. Job execution was 1,701 seconds, test
steps 1,545 seconds and mean fixed setup 78 seconds. It served only as the
full reference for labeled synthetic controls, not as a PR comparison.

Three complete matching PR replays were verified against their original
shard counts, identities and hashes, with no missed failures or recovery
exclusions:

- PR #6079, [run 51045927085](https://github.com/kdlbs/kandev/actions/runs/51045927085),
  source `a75af3afc2a2ae31f25f2bcb08e106c67dce21bf` with merge parents
  `ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a` and
  `7737ff1e6d7b62c3831d212193bc71e3db3ef951`, artifacts 17543535931,
  17541404301 and 17541836975, had 36,042 cases (shards 1,930/18,244
  and 1,932/17,798). It fell back to full because of the host importer
  (concurrent), an unsupported E2E helper and E2E files outside unit
  discovery. Native and independent matches agreed at 125/3,862. The
  unfiltered query and comparison took 150.4 seconds with a 9.11 GB
  peak; the projection retained two jobs and netted -150.4 seconds.
- PR #6063, [run 51007929180](https://github.com/kdlbs/kandev/actions/runs/51007929180),
  source `ce158d849d56d99408a1a81f24cd3676b0f06bce` with parents
  `9cc105459b63c0ecf3288429de47ed8bd81bd8fc` and
  `bc7b940cad3823a9945c2a72fca5c3e5c33b9911`, artifacts 17525598107,
  17526508544 and 17525092628 (fallback timing snapshot), had 36,041
  cases (1,931/17,447 and 1,931/18,594). It fell back to full for the
  host importer (concurrent), unsupported, generated and E2E paths, and a
  widely shared closure of 2,460/3,862 tests. Native omitted four
  independent matches (2,456 vs 2,460). Analysis took 103.4 seconds with
  a 9.78 GB peak; the projection retained two jobs and netted -103.4
  seconds.
- PR #6085, [run 51069845267](https://github.com/kdlbs/kandev/actions/runs/51069845267),
  source `3dd0ec70372b3581556d24d483e0622cf9768553` with parents
  `1ee69808a05c3072e8647aee4b598b28f2c19d71` and
  `18e6e17f6c5247fbf72f0f5cad4e7c855616968a`, artifacts 17554686905,
  17553664032 and 17553286619, had 36,046 cases (1,931/18,399 and
  1,931/17,647). It fell back to full for the host importer (concurrent),
  unsupported and generated/E2E paths, and a widely shared closure of
  2,460/3,862 tests. Native omitted the same four independent matches.
  Analysis took 118.9 seconds with a 10.63 GB peak; the projection
  retained two jobs and netted -118.9 seconds.

The five synthetic controls on the verified reference checkout all
retained full coverage (full 5/5, narrower 0/5, unknown 0/5): branch
scorer (267 matches), ANSI utility (101), branch-filter test (1), shared
setup (0) and config (0). The unchanged `apps/web/lib/plugins/host.ts`
hash matched in both trees for every edit. Its computed default import
was the sole fallback cause for the first three controls (3/5) and
concurrent for setup and config (2/5). `resolvePluginUrl` can return the
caller string unchanged, so no bounded target set exists. All controls
projected two jobs and negative net runner time after analysis (-106.2 to
-125.4 seconds), so no meaningful reduction was found. Proof-boundary
fixtures cleared the ambiguity reason only for a bounded literal target
set disjoint from the edit; overlapping or unbounded targets retained
full coverage. Seeded-miss tests kept terminal and collection failures
visible, separated retry recoveries, and marked corrupted, duplicated,
cancelled, stale or missing shards inconclusive instead of reporting zero
misses. One- and two-job projections, unavailable timing and negative net
savings passed deterministic checks. Full execution remains unchanged and
no live jobs were saved.

Review correction: mutable dynamic-import initializers remain unbounded;
module-level hook or collection failures without failed assertions are
attributed once; excluded recoveries and inconsistent retry/flaky
diagnostics remain visible and block promotion; invalid job provenance or
conclusions suppress modeled jobs and runner savings; checkouts require a
verified Git producer tree with clean relevant files and installed Vitest;
the native worker receives only allowlisted tool environment variables with
private HOME, TMPDIR and XDG directories and no credentials; inherited Git
overrides are cleared. Regression fixtures reproduced each first failure
before fixes and pass afterward; evidence is recorded under
`docs/plans/affected-vitest/evidence/`.

Second review correction: dynamic-import proofs reject destructured or
shadowed bindings, local functions named like path helpers, and ambiguous
leading-slash targets instead of assuming a bounded constant; bounded literal
controls remain proven-disjoint. Job projections require positive workflow
and shard-job provenance (run id, attempt, head SHA) plus successful workflow,
job and test-step conclusions; missing or mismatched provenance suppresses
modeled jobs and savings. Git helpers clear every inherited `GIT_*` override
and isolate global/system Git configuration. Evidence files 07 and 08 preserve
the second red/green regression run, and the replay summary is refreshed after
the fixes.

Third review correction: promotion eligibility now requires the conservative
selection to be a verified, nonempty strict subset of the current discovery
catalog; full fallback (all discovered modules selected, zero excluded cases),
empty selections and selections containing identities outside discovery are
ineligible, while the legitimate narrow strict subset remains eligible.
Evidence files 10 and 11 preserve the third red/green regression run, and 12
records the refreshed offline replay showing all three full-fallback PR
samples at `promotionEligible=false` with no missed failures and no meaningful
reduction.

## Risks

Native traversal may exhaust memory or omit runtime imports. Distinguish an
unusable selector from an unavailable artifact. Retain the full baseline in
either case. Artifact expiry requires another existing run with matching
source. A passing sample cannot prove independence.

## Decisions

The A4 assignment requires full live execution. Offline replay keeps analysis
off the critical path and makes negative controls repeatable. No activation
decision is in scope.

On 2026-12-22 the parent design review identified a filename filter and
an unchanged computed import. For criterion 013.7, replace the filtered
probe with isolated-source and extend broad-fallback and replay-cost to
measure how often uncertainty defeats narrowing. Repeat all three checks
before drawing conclusions. Full execution and offline scope remain fixed.
