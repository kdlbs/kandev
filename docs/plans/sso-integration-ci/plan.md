---
created: 2026-12-26
status: draft
requirements:
  - REQ-CI-SSO-001
  - REQ-CI-SSO-002
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
legacy_specs: []
---

# Team SSO CI optimization implementation plan

## Overview

The package profiles the admitted workload, removes compile and database throttles, removes repeated coverage only where inputs are equivalent, and compares the resulting suite against an equivalent post-#6270 baseline. CI owns the contract described in the [requirements](../../specs/ci/requirements/sso-integration-verification.md) and [design](../../specs/ci/system-design/sso-integration-verification.md). This package has no rendered UI changes. The existing browser test stays in scope as evidence.

## Scope

- Orders 01–05, prerequisite selectors, SSO browser journeys, SSO job verdict aggregation, and affected rollback and admission verification.
- Local baseline and compilation measurement. Hosted trials, publication, merge, release and activation need later authorization. Release-upgrade summary tests, repository settings, Order 06 integration and global quick-job or trusted publisher changes are outside this package.
- Order 03 removes the order 02 and 03 historical upgrade matrices from CI, per the [coverage comparison](upgrade-coverage-comparison.md). The maintainer accepted this coverage reduction on 2026-12-26. Every job that runs an upgrade matrix keeps all ten cells.
- No cell-count or shard migration is approved in this package. Order 05 records a future gated proposal; no aggregate target of 45 or 75 cells is selected until the consumer contract, historical evidence, strict full/shard validation and Order 06 fingerprints are reconciled.

## Observed baseline

The diagnostic evidence was collected at `7ca90f46b3a770c22ad6133067f065fd4689276b` and `ce3a7f5f2fd7dbc2a26c72fcfa3563b5bfdc0007`; both include #6270 squash `19ee3d1c976d008c27d1db2e814110bc1f0b73d1`. The post-#6270 prerequisite adds PostgreSQL 16 and exact nested SQLite/PG startup fence assertions. The earlier failed selectors reported unexpected PostgreSQL test names. Do not copy their checker expectation as the new baseline. The registered checkout has since advanced to `8b8ef74eb83f44de6dd0d5d00854cf40b9e81629` (#6283) and has a dirty workflow/checker diff plus an untracked helper test. Those inputs are not interchangeable with the diagnostic records; fresh local evidence must identify the exact tested tree and dirty-input digest. [#6270](https://github.com/kdlbs/kandev/pull/6270) · [Earlier failed focused job](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160758028265)

| Attempt 1 | Observed outcome | Elapsed and runner cost |
| --- | --- | --- |
| [51993604553](https://github.com/kdlbs/kandev/actions/runs/51993604553) | Earlier #6270 source `169a200fdb941e28c63cf714dbd69629ba4acc44`, tested merge `ac303c3ca7ffbf15f058f1192e9d6c7ec3c58d50`. Ten upgrade jobs and browser passed, focused selectors failed, SSO verdict failed, and parent cancelled. | Parent 63:27 event to terminal. SSO 58:29 from admission completion to failed verdict. 13 SSO jobs used 356.77 runner-minutes, including 212.47 in upgrade steps. The other parent jobs used 840.43 runner-minutes of the 1,197.20 observed total. |
| [51997462078](https://github.com/kdlbs/kandev/actions/runs/51997462078) | Later #6270 source `d36353a3f533ca9733ff4f6ced0f4192f5defaf5`, tested merge `722288a7d82a35abcc2fb2c37195a308db19735c`. Direct review-first SSO, all heavy jobs skipped. | 29:36 event to terminal. 28:32 to verdict job creation, 1:01 creation to start, 0:02 running. The preceding #6270 Full CI's SSO verdict ended one second before this job was created. Overlap and the shared group support a concurrency-wait hypothesis. The API does not prove a precise lock hold duration. |
| [51938328756](https://github.com/kdlbs/kandev/actions/runs/51938328756) | Historical Order 06 prerequisite dispatch `ffda7b4ce9560cd2ba6ed469c4c0901f5f33d432`. Fourteen successful jobs comprised ten order matrices, focused, browser, and two managed-slot PostgreSQL jobs. | 55:53 event to terminal, 360.47 runner-minutes including 18.05 for managed slots. Order 04 PG16 ran 51:47, with a 30:27 historical upgrade, 11:01 refresh/negative, and 8:37 persistence. Different workflow and revision, with no SSO verdict job in this run. |

Earlier Full CI admission took 1:24 before the runner and 0:25 on the runner. Its SSO heavy-job creation-to-start range was 0:34–6:10. The SSO verdict was created when the last matrix job completed, waited 9:59, and ran 0:03. E2E also waited 13:43 from verdict job creation to start. A quick SSO verdict on the earlier head ([51990275066](https://github.com/kdlbs/kandev/actions/runs/51990275066)) instead finished in 1:24, of which 0:04 was runner execution. These are queue observations on shared infrastructure. Workflow admission, dependency scheduling and runner allocation are distinct clocks. Cancellation cause is unverified. [Admission](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160757307473) · [SSO verdict](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160776606018) · [E2E verdict](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160775152212)

The same later PR's backend and frontend quick workflows ended in 35:45 and 28:06, and E2E quick in 2:14. Backend Static Checks ran 16:02, while the actual `Backend quick checks` result waited 13:32 and ran for 3s. The frontend quick verdict waited 15:06 and also ran for 3s. The routine under-10-minute goal spans the repository's six quick checks and may involve owners outside SSO. [Backend quick run](https://github.com/kdlbs/kandev/actions/runs/51997462128) · [Frontend quick run](https://github.com/kdlbs/kandev/actions/runs/51997462107) · [E2E quick run](https://github.com/kdlbs/kandev/actions/runs/51997462056)

The 47:36 Order 04 PG16 job had 26:20 upgrade, 10:50 refresh/negative and 8:53 persistence. Its exact upgrade JSONL totals 1:31 SQLite, 7:03 PostgreSQL, 8:25 inside the root outside cell tests, and 9:21 between the step total and root time. These last two are build/preparation candidates for measurement. The raw step includes Go wrapper work and checking. Its Go setup restored a cache in the Ubuntu 26.04, Go 1.26.0 environment. Order 05 PG18 ran 41:31 (20:46 upgrade, 19:07 access/negative/persistence), Order 01 PG16 ran 35:00 (23:36 upgrade, 10:03 follow-on coverage), browser ran 14:08, and the focused job ran 10:37. The ten matrix evidence archives totaled about 2.2 GB compressed (218–227 MB each). The inspected Order 04 archive contained about 523 MB of prior/control helper bytes before compression. [Order 04 job and retained artifact](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160758028434) · [Order 05 PG18](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160758028436) · [Order 01 PG16](https://github.com/kdlbs/kandev/actions/runs/51993604553/job/160758028421)

## Technical approach and tradeoffs

| Option | Potential gain and cost | Decision |
| --- | --- | --- |
| Use the whole runner for compile and test | About five minutes per upgrade job in the [local measurement](local-measurements.md) | Accepted and implemented. Runtime test parallelism stays 1 |
| Turn off durability on the disposable PostgreSQL | Cells 11:16 to 4:29 locally. Hosted gain unmeasured | Accepted and implemented |
| Same-run candidate/prior/control reuse | No time gain within a job when measured. Saves only duplicate builds across jobs, and needs receipts, transfer and provenance checks | Not built |
| Remove duplicate SQLite and checker work | With three automatic baselines, 15 repeated SQLite executions could be removed from 60, leaving 45 distinct matrix cells. Observed 04 SQLite is 1:31 per copy. At that rate five duplicates are about 7:35 runner time, an extrapolation. Most repeated Python self-checks clock at 0–1s | Deduplicate checker self-tests in Task 03. Defer the SQLite switch to Task 05 and its [consumer inventory](cell-contract-inventory.md) |
| Run SSO CI only for SSO code | 9 of the last 100 `main` commits match, against 76 before | Accepted by the maintainer on 2026-12-27. A change outside the list can break an SSO upgrade unnoticed |
| Run PostgreSQL 19 only | Halves the matrix from ten jobs to five | Accepted by the maintainer on 2026-12-27. SSO recovery no longer restricts the server major. Other majors lose SSO-specific coverage |
| Retire order 02 and 03 automatic upgrade matrices | About 23% of SSO runner-minutes in the diagnostic run. No elapsed-time gain, since order 04 PG16 stays the longest job | Accepted by the maintainer; implemented in Task 03. See the [comparison](upgrade-coverage-comparison.md) |
| Move independent critical tails | The earlier 04 two tails sum to 19:43. Splitting only persistence, assuming instant scheduling and free setup, leaves a 38:43 job. Splitting both tails leaves approximately 27:53 in the matrix job at old upgrade speed. Five seconds saved in a checker cannot remove this floor | Separate independently runnable work only once. Prefer reusing an existing runner slot when compatible; otherwise check added jobs and queue pressure before retaining the split |
| Cross-run reuse and broader fan-out | Cross-run might avoid all historical recompilation on a future revision, but candidate overlays and toolchain must match. Additional slots can crowd other workflows | Defer shared executable caches, baseline-only artifact reuse across runs, higher-cost runners, and broad fan-out |

The elapsed and runner-minute targets stay goals. The next evidence is one hosted full run of the candidate, compared with run 51993604553. It needs separate authorization. Report it as a single unmatched sample. A proposed planning target is at least 20% lower SSO runner-minutes than that run's 356.77.

## Coordination and decisions

- [#6269](https://github.com/kdlbs/kandev/pull/6269) merged as `8439cce20e74` and owns verdict-only allocation and SSO concurrency. It does not change which upgrade matrices run; that change is this package's own. This package builds on it. Keep the merged #6279 offline Vitest verification independent. [#6279](https://github.com/kdlbs/kandev/pull/6279)
- [#6157](https://github.com/kdlbs/kandev/pull/6157) touches the checker and several order harness files. [#6188](https://github.com/kdlbs/kandev/pull/6188) touches candidate schema and a historical upgrade manifest. Recheck their exact diffs and base before freezing fixtures and proof; regenerate input digests if either lands. Neither PR is used as coverage evidence here.
- Order 06 owns its managed slot, archive-backed profile, exact adapter provenance, install proof and its own frozen prerequisite manifest. The core 06 owner reports that the inputs are not frozen or published and is working in a separate worktree based on `ebed523a`. Do not add or merge shared executable changes until the owner compares the exact patch and hashes against the revised 06 profile. Reconcile all 01–05 ten-cell consumers, historical ten-cell evidence, strict per-shard and full-verdict validation, and Order 06 prerequisite fingerprints before proposing any cell-count switch. The historical 14-job pass remains diagnostic for that workload. [Order 06 handoff contract](../team-sso/plan.md#archive-backed-core-integration-in-order-06)
- The comparison uses a fixed post-#6270 full control and exact optimized candidate. Parent should settle which authorized events/refs and runner budget may supply the three matched pairs, and whether to defer hosted proof to a later gate under the plan rules. Hosted proof remains assigned at Implement pending a later authorization or approved gate change. Availability of a suitable exact distribution pair is a prerequisite when rollback inputs change. Separate release-upgrade summary tests belong to their sibling task.

## Reproducible comparison

Use `kdlbs/kandev`, exact workflow refs and SHAs, merge SHA and source head/base, run ID and attempt. Compare controls and candidates with equivalent post-#6270 behavior, fixtures, ten PostgreSQL jobs' scopes, SQLite modes, focused controls, and runner class. Use an admitted reusable Full CI pair for release-quality timing on contended infrastructure, plus an explicitly authorized standalone pair only if useful to isolate the SSO DAG. Keep Order 06 profile presence equal. Sample three interleaved pairs when authorized, record cold and warm cache state, package/checker digests, service image versions and runner labels, and include concurrent active runs. Use a comparable recent sample for routine review-first PRs on each side and include same-PR pushes during admitted Full CI when observed. A missing or mismatched comparison blocks the speed claim. A cancellation or failure contributes resource waste, with no substitution into the successful latency median. If replays run on workflow-only branches, record the equal source inputs with distinct workflow/checkout SHA and prove a real applicable Full CI invocation separately.

Collect read-only JSON from the repository root. Set `SSO_RUNS` to whitespace-delimited numeric run IDs and `SSO_EVIDENCE` to an existing private directory. Keep raw logs and artifacts private. Set `SSO_ATTEMPT=1` for the diagnostic examples. Reruns require new attempt records.

```bash
set -euo pipefail
: "${SSO_RUNS:?run IDs required}" "${SSO_EVIDENCE:?private evidence directory required}" "${SSO_ATTEMPT:?attempt required}"
for id in $SSO_RUNS; do
  [[ "$id" =~ ^[0-9]+$ ]]
  gh api "repos/kdlbs/kandev/actions/runs/$id/attempts/$SSO_ATTEMPT" > "$SSO_EVIDENCE/$id.run.json"
  gh api --paginate "repos/kdlbs/kandev/actions/runs/$id/attempts/$SSO_ATTEMPT/jobs?per_page=100" > "$SSO_EVIDENCE/$id.jobs.pages.json"
  jq -se --argjson attempt "$SSO_ATTEMPT" 'map(.jobs) | add | select(length > 0) | select(all(.[]; .run_attempt == $attempt))' \
    "$SSO_EVIDENCE/$id.jobs.pages.json" > "$SSO_EVIDENCE/$id.jobs.json"
  gh api --paginate "repos/kdlbs/kandev/actions/runs/$id/artifacts?per_page=100" > "$SSO_EVIDENCE/$id.artifacts.pages.json"
  jq -r 'def sec($a;$b): (($b|fromdateiso8601)-($a|fromdateiso8601));
    .[] | select(.conclusion != "skipped" and .started_at and .completed_at and .runner_id and .runner_id != 0) | . as $job |
    [$job.id,$job.name,$job.conclusion,sec($job.created_at;$job.started_at),sec($job.started_at;$job.completed_at),
      ([$job.steps[] | select(.conclusion != "skipped" and .started_at and .completed_at) |
        "\(.name)=\(sec(.started_at;.completed_at))"] | join(";"))] | @tsv' \
    "$SSO_EVIDENCE/$id.jobs.json" > "$SSO_EVIDENCE/$id.timing.tsv"
done
```

Retain raw run creation, start and terminal timestamps. Report successful SSO elapsed from workflow creation (standalone) or admission completion (reusable) through the successful verdict. Add parent wall time, six quick check elapsed, and per-job allocation lag (`started_at - created_at`), execution and step durations. The SSO runner-minute estimate sums positive execution intervals of allocated SSO jobs including producer, auxiliary and verdict jobs. Track peak overlap by sorting start/end events with ends first on ties. For verdict and other dependencies also compute last required completion to job creation. Compare median and range for paired wall and runner minutes, plus p50/p90 allocation lag and peak concurrent jobs for the SSO set and representative adjacent quick jobs; publish sample size and raw durations. Label run creation to job creation as pre-job delay until same-group overlap or other evidence supports specific allocation. Record cancellations/holds separately. Do not interpret these estimates as billing or all repository queue activity. [Jobs API](https://docs.github.com/en/rest/actions/workflow-jobs)

## Work orders

- [ ] [Task 01 – Freeze the comparable measurement and coverage baseline](task-01-baseline.md)
- [ ] [Task 02 – Give SSO jobs the whole runner and a faster disposable database](task-02-build-reuse.md)
- [ ] [Task 03 – Retire intermediate upgrade matrices and rebalance the suite](task-03-suite-layout.md)
- [ ] [Task 04 – Compare matched runs and verify the integrated verdict](task-04-comparison.md)
- [ ] [Task 05 – Migrate duplicate SQLite cells to one owner per order](task-05-cell-ownership.md)

## Decisions

- **2026-12-26 — Cell-count migration deferred by the user.** Affected criterion: `AC-CI-SSO-002.1`; affected scenarios: `strict-results-on-the-planned-matrix` and `cell-ownership-migration`. Previous expectation: Task 05 could propose a 45-cell target after consumer acceptance. Current expectation: preserve the existing ten-cell shape for every current upgrade job; neither a 45-cell nor 75-cell aggregate target is selected. Reason: Team SSO orders 01–05 and the core Order 06 prerequisite still consume the ten-cell contract, and the Order 06 fingerprint freeze is not complete. Before any switch, reconcile every consumer, preserve historical reports, prove strict unsharded and fixed-shard/full-verdict behavior, compare Order 06 fingerprints, and obtain owner acceptance plus equivalence evidence. Repeat the inventory and strict checker validation on the exact approved candidate.

## Verification results

Analysis replayed the read-only capture for all three attempt-1 runs. The catalog validated 527 decisions and 2,473 specifications. Spec lint passed and the Analysis plan handoff returned `action=ready` for all four work orders. The existing SSO checker (41), editor overlay (3), CI gate contract (9), Full CI admission (40), trusted Full CI gate (91), and action pinning (11) tests passed. The repository workflow checker passed its YAML and embedded-script checks. Standalone `actionlint` was unavailable. Implementation and matched hosted comparison results are pending. The 2026-12-26 decision above invalidates evidence bound to the prior cell-count expectation.
