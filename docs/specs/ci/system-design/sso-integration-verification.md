---
status: current
system: ci
requirements:
  - REQ-CI-SSO-001
  - REQ-CI-SSO-002
---

# Team SSO integration verification system design

## Purpose and boundaries

Optimize the admitted workload inside `sso-account-lifecycle-validation.yml`. `full-ci-admission.cjs` selects this reusable workflow for applicable or unknown SSO impact. `full-ci.yml` consumes `verdict` in `Run Backend Tests`. The trusted status publisher reads GitHub metadata and keeps its existing head and merge-revision checks. Direct PR routing and label admission stay with the [label-only CI design](label-only-pr-ci.md), the [shared verification contract](review-first-verification.md), and its [admission ADR](../../../decisions/2026-12-23-review-first-ci.md). Auth, release, and [Order 06](../../../plans/team-sso/task-06-official-oidc.md) own their domain evidence.

| Requirement | Design |
| --- | --- |
| `REQ-CI-SSO-001` | [Admission and queue](#admission-and-queue), [Scheduling and comparison](#scheduling-and-comparison) |
| `REQ-CI-SSO-002` | [Coverage and aggregation](#coverage-and-aggregation), [Build provenance and recovery](#build-provenance-and-recovery) |

## Admission and queue

Use the existing full-selection condition for every SSO test job. Keep all direct PR full jobs skipped, independent of `KANDEV_REVIEW_FIRST_CI`; when all three direct SSO jobs skip, skip `sso-gate` itself without allocating a verdict runner. Preserve non-PR and manual jobs and `workflow_call` verdict semantics. SSO applies only when a change touches login, permission or account recovery code, the SSO tests, or the SSO workflow and its checkers. Shared code such as general backend startup, persistence, tasks, the rest of the web app, lockfiles and build files does not select it; the general backend, browser and release upgrade checks cover those. The workflow filter, Full CI admission and Full CI Gate keep one identical path list under their parity tests. Extend it when SSO code moves to a new path. Preserve unknown-impact admission, fresh label and tested-merge identity, forks and holds, and top-level backend verdict checks. The SSO direct workflow is admitted on `pull_request` or `workflow_dispatch`, with Full CI invoking the reusable path. Existing merge-group enforcement stays in its current workflows. Do not invent a separate SSO merge-group job in this package.

The SSO concurrency group retains active runs. Direct PR runs key on the PR number and head SHA, so only runs for the same head queue behind each other. Reusable Full CI calls add the run ID under a separate prefix, and manual dispatches key on the run ID. #6269 owns verdict-only allocation, cancellation and direct grouping policy. Rebase against its actual approved outcome before touching shared YAML. Keep the trusted publisher and its serialized writes outside this optimization. [GitHub workflow syntax and concurrency](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax)

## Coverage and aggregation

`TestSSOUpgradeCompatibility` runs ten cells in every order/major job. Each of five modes runs on SQLite and PostgreSQL. The `ssoUpgradeCells` harness seeds each cell, restores isolated targets for its matched prior/control/candidate starts, and records the existing comparator and rollback checkpoints. Test output and JSON comparison evidence are both required. Every job that runs the upgrade test keeps this contract.

### Upgrade baselines

Orders 01, 04 and 05 run the upgrade matrix in every full result. Orders 02 and 03 keep their matrix entries for their recovery and grant tests and run no upgrade matrix. CI has no switch to turn those matrices on. Order 02 recovery still needs its pinned prior helper, so that job builds only the helper. The order 04 persistence guards (`sqlguard` and store conformance) run in the prerequisite job to shorten a long matrix job without adding a runner. Order 05 keeps its own guards.

Every SSO job uses PostgreSQL 19, the latest stable major. SSO preparation and offline recovery do not restrict the server major. The maintainer accepted that an untested major, older or newer, is no longer refused before these commands run. Other majors get no SSO-specific CI coverage; the general backend tests still run 16 and 18. The [coverage comparison](../../../plans/sso-integration-ci/upgrade-coverage-comparison.md) records what each baseline adds and what leaves automatic runs.

### Cell ownership migration

No cell-count or shard migration is part of the current implementation. Keep the current ten-cell contract for every job that runs the upgrade test. The previous 45-cell proposal is withdrawn, and this package does not select a 45-cell or 75-cell target. A future migration first requires the consumer inventory in the [cell contract inventory](../../../plans/sso-integration-ci/cell-contract-inventory.md), including historical receipts, exact full and shard validation, and the Order 06 prerequisite fingerprints. It requires all of:

1. Acceptance by the Team SSO orders 01–05, binary rollback and core Order 06 owners on one exact revised contract.
2. Proof that no SQLite cell depends on a PostgreSQL service, environment setting or major-specific path. The harness currently skips the whole test without a PostgreSQL DSN.
3. An unsharded invocation that stays strict at ten cells, and a versioned shard input whose fixed expected set comes from the orchestration contract, never from reported successes.
4. Cross-job reconciliation in the full verdict. The current verdict reads job results only.
5. Historical ten-cell evidence kept unchanged, with affected receipts refreshed by new attempts and equivalent new proof.

Reconcile the exact owner-approved order/engine/major/shard identities before the full verdict, with one admissible receipt per producer role and required shard. Verify workflow/run/attempt, tested revision, role, file digests, and exact counts. A successful job or aggregate count alone cannot replace the expected per-cell receipts. Reuse an existing always-on full verdict aggregator if feasible. Use attempt-qualified evidence names and deterministic mapping of retry jobs. Keep the prior JSONL and report evidence readable and retain failed attempts. When old general evidence includes binaries, preserve the existing diagnostic and consuming paths until their consumers are inventoried. Replace redundant evidence archives with references only after proving retained downloads cover the same bytes and recovery path.

| Owned evidence | Required placement or equivalence |
| --- | --- |
| 01 auth lifecycle and host integration | SQLite once and PG19 auth lifecycle; host wiring and disabled startup controls once at the existing scope |
| 02 offline recovery | DSN-only expected refusal and opt-in positive recovery/reopen on PG19. Use exact order-02 prior helper and its source directory |
| 03 grants and 04 refresh | Keep the exact checker profiles. Move engine-independent controls only with test-by-test evidence. The 04 persistence guards remain required |
| 05 access UI, negative and persistence | Keep each existing database-backed scope and the explicit empty-selection rejection. Keep desktop and phone browser evidence and captures |
| Focused prerequisite and checkers | Run one authoritative checker/overlay self-test invocation and the exact focused selectors, including post-#6270 SQLite and PostgreSQL auth-v1/v2/v3 startup fences. Keep checkers on every required report |
| Rollback | Preserve unprepared ordinary startup, explicit prepare fences, matched restore/retry, schema/row and legacy login/identity/session/PAT probes wherever required. Preserve the separate `TestSSOBinaryRollback` distribution round trip from the Auth plan when shared inputs change. Historical `.test` helpers may not replace a stamped release distribution |

The repeated Python checker and editor-overlay self-tests are cheap and engine-independent. Move them to the mandatory prerequisite job and retain the verbose negative log once. Keep comparator rejections that exercise distinct fixtures and named profiles. Consolidate repeated docs lint and `sqlguard` only when inputs, arguments, and observable result are identical. Keep store conformance in each existing required suite. If the order 04 and 05 guards run truly identical conformance coverage, a shared result can satisfy both only after the environment comparison and both consumer mappings are reviewed.

## Build provenance and recovery

Every job builds its own candidate, prior and control executables from the pinned revisions and overlays. Executable reuse between jobs or runs is not built: a [local measurement](../../../plans/sso-integration-ci/local-measurements.md) showed no time gain within a job. A later proposal to share executables needs exact producer, input and digest proof under `AC-CI-SSO-002.2` before any consumer runs them.

CI jobs compile and test with the whole runner. A command that runs several packages against the shared PostgreSQL service keeps `-p=1`, and runtime test parallelism stays at 1 because cells set process environment. The harness compiles its prior and control helpers with a fixed `-p=1`.

The PostgreSQL services are disposable, so the jobs turn off `fsync`, `synchronous_commit` and `full_page_writes` before any test. Interruption scenarios roll back transactions and do not depend on server crash durability. Race and non-race, fts5 and non-fts5, browser builds and release distributions remain distinct variants. Go caches are performance hints and never evidence.

## Scheduling and comparison

Profile candidate compile/link, prior/control compile, per-engine cells, DB provisioning, checker work and upload before splitting. Order 04 PG16 persistence and refresh, Order 05 access-UI and persistence, and Order 01 host integration are serial tails. Try moving the independent, measured critical tail to the existing focused slot if identities and resources permit. Split a standalone auxiliary slot only if it reduces the dependency path after adding setup, transfer and queue time. Keep Order 02 recovery paired with its validated prior helper, and never distribute one cell's sequential boot/restore phases across runners. Use measured waves and total runner minutes to control fan-out. A faster chain obtained by allocating more peak runners and moving delay to other CI is a tradeoff to disclose.

Compute SSO elapsed after eligibility through successful SSO verdict. Record parent Full CI elapsed independently. Track per-job ready-to-start and start-to-finish, workflow event-to-first-job-creation, time between dependencies and the next job's creation, and runner activity on overlapping workflows. Infer possible lock waits from overlapping group members and run records, and retain an unclassified bucket when the API cannot attribute time. Track peak simultaneous SSO jobs and queue distributions for SSO and contemporaneous representative quick jobs. See the [clock and comparison procedure](../../../plans/sso-integration-ci/plan.md#reproducible-comparison).
