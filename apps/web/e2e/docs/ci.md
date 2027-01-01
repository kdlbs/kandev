# E2E in CI

### Duration-aware CI sharding

CI creates an ephemeral manifest for each cohort from the current test catalog.
The normal cohort has 28 shards and runs desktop, phone, and isolated
first-profile projects. The container cohort has 6 shards and runs
`containers`. The independent
`kubernetes-compat` matrix is deliberately excluded from both catalogs. The manifest assigns
project/file units with a deterministic longest-processing-time planner. Matrix
jobs pass the assigned files to `run-planned-shard.sh`; they do not use ordinal
Playwright `--shard` selection.

Successful `main` runs publish `e2e-timing-profile`, which stores bounded
first-attempt passing samples keyed by project, file, and full test title. The
next planning job downloads that artifact when available. New files use the
count fallback, and changed files are marked warm and receive the conservative
multiplier. If the artifact is missing, the planner records
`profile.mode=count-fallback` and still validates complete catalog coverage.

The runner validates the manifest against the checkout before launching
Playwright. A missing, stale, overlapping, or incomplete manifest is a hard
failure; it cannot silently fall back to ordinal sharding.

Concurrent processes within a planned shard receive separate, invocation-owned
Playwright transform caches. The supervisor removes only those caches after all
children close, including failed children; an inherited `PWTEST_CACHE_DIR` and
other runner invocations remain untouched.

Build collects the native inventory once and includes `native-catalog.json`
in the manifest artifact. CI parents verify its checkout, run and successful
Build attempt, then validate their complete manifest without importing every
spec again. Rerunning a consumer retains the original successful producer
attempt. Local runs still collect the current working tree natively.
The required report compares every actual project, owning spec and native test
ID with that catalog, retaining skips and retries while rejecting missing,
extra or duplicated attempts. A missing or stale CI catalog fails the run.

To dry-run the planner locally:

```bash
cd apps
pnpm exec tsx web/e2e/scripts/plan-shards.ts \
  --web-root "$PWD/web" \
  --output-dir "$PWD/web/e2e/manifests"
```

To execute one generated shard locally, set `E2E_SHARD` and pass its manifest:

```bash
cd apps/web
E2E_SHARD=1 bash e2e/scripts/run-planned-shard.sh e2e/manifests/normal/1.json
```

The report job publishes `e2e-retry-summary` and `e2e-timing-diagnostics`.
The summary includes first-attempt passes, passed-after-retry tests, final
failures, timeouts, skipped tests, predicted/actual shard duration deltas, and
unknown/warm/stale/fallback planning counters. The profile candidate is uploaded on
every report, but only a successful `main` workflow run is eligible to seed a
future plan. Manifests are retained for 3 days; timing profiles for 30 days;
retry diagnostics for 14 days.

The standard, container-backed, and Kubernetes compatibility CI runs accept
passes after a retry. The shared CI default allows three retries after the initial
attempt (four attempts total); tests that exhaust their retries still fail the run.
Set `E2E_FAIL_ON_FLAKY=1` to opt into failing on retry passes for diagnostics.
Local Playwright runs keep zero retries and fail on retry passes by default.

Container-backed CI jobs also cache the browser directory used by the host
runner. The workflow resolves the `runtime-latest` convenience tag once to a
sha256 image digest and shares that immutable reference with every container
shard. The cache key includes the runner OS, the Playwright
`v1.61.1-noble` browser source, that digest, and a run-specific primary-key
suffix. Its stable restore prefix selects the newest compatible entry without
making a rejected cache entry win forever. A verified exact or prefix match
sets `PLAYWRIGHT_BROWSERS_PATH=/tmp/ms-playwright` and skips the GHCR pull and
browser copy. A miss, stale entry, unavailable cache, or failed Chromium
verification uses the digest-pinned runtime-image extraction path. A fallback
save uses the current run's primary key, so a repaired entry becomes the next
candidate. Cache operations are best-effort and cannot change the manifest or
block a healthy fallback. The container job summary reports the image digest,
cache state, verification, extraction, save status, and total setup time so
cache transfer cost can be compared with the 54-second browser provisioning
baseline.

### Flake rate and trend

CI allows three retries and accepts tests that pass after a retry. Set
`E2E_FAIL_ON_FLAKY=1` for a diagnostic run that fails on retry passes. The
**E2E flake rate** section of the `e2e-report` job summary reports these results
without requiring a download:

- the flake count, the number of executed tests, and the rate per 1000;
- the baseline (median of the last 10 recorded runs) and the change against it;
- every flaky test by name, with its attempt statuses and how many of the last
  10 recorded runs it flaked in;
- the trend table and the repeat offenders across that window.

A "flaky" test is Playwright's own verdict, not "passed after a retry":
`computeOutcome` in `e2e/scripts/retry-summary.ts` mirrors Playwright's
`computeTestCaseOutcome`, so an interrupted-then-passed test and a `test.fail()`
test are classified the way Playwright classifies them. The report cross-checks
its count against `stats.flaky` in the merged Playwright JSON report for the
same run and prints **MISMATCH** plus a workflow warning if the two disagree.

The cross-check reports its verdict in the workflow log on every run, not only
on a mismatch, and annotates a skipped check as a warning. If only a mismatch
spoke, a cross-check that had silently stopped running would be indistinguishable
in the log from one that passed, which is the same shape of bug as a flake that
never fails the build.

The trend is carried between runs as the `e2e-flake-history` artifact (90 days,
capped at 50 entries, newest first). `e2e-report` looks for the newest completed
`main` run that published one, uses it as the baseline, appends this run's entry,
and re-uploads it. There is no external service; a missing or unreadable baseline
just makes the run seed a fresh trend.

To render the report locally against a blob report directory:

```bash
cd apps/web
pnpm exec tsx e2e/scripts/retry-summary.ts --input <blob-dir> --output /tmp/retry-summary.json
pnpm exec tsx e2e/scripts/flake-report.ts --summary /tmp/retry-summary.json
```

## CI

`.github/workflows/e2e-tests.yml` builds the test runtime, runs the test cohorts,
and joins their required results:

- `build` — builds the Linux browser prerequisites and generates manifests.
- `helper_compile` — compiles the remaining helper platforms and diagnostic
  commands in parallel, and remains required by the report gate.
- `e2e` — a 28-entry matrix executing the generated normal manifests.
- `e2e-containers` — a 6-entry matrix executing the generated container
  manifests and requiring Docker. A shard assigned `tests/kubernetes/**`
  installs checksum-pinned Kind/kubectl, then performs exact-name teardown.
  Shared Kubernetes control-plane files are scheduled together to reuse their
  worker-scoped Kind cluster. The worker-image lifecycle file owns one existing
  container job; per-test cleanup and optional scenario gates remain.
- `e2e-kubernetes-compatibility` — a two-version matrix running the single
  API-only compatibility smoke on Kubernetes `v1.34.8` and `v1.36.1`.
- `e2e-report` — merges blob reports, publishes timing/retry artifacts, and
  writes the flake rate and its trend to the job summary.

The build job uploads `e2e-shard-manifests` for the current run. Both cohorts
upload blob reports that `e2e-report` merges into a single HTML artifact.
Container global setup prepares one canonical helper manifest for the invocation;
each worker still validates its identity and digest and owns a private bundle
and helper cache. Global teardown removes the shared temporary manifest.

Normal CI jobs request up to four independent Playwright processes through
`E2E_RUNNER_PROCESSES`. Each keeps one worker and a disjoint set of whole files.
Planned execution reserves two GiB, then budgets two GiB per process from the
lower of host available memory and the current cgroup's remaining memory.
Four processes require at least ten GiB available and four CPUs. Smaller CPU
hosts retain one spare core; unknown resources select one process. Container
jobs always use one. The managed local runner retains its separate maximum of
three shards and its existing six/twelve-GiB thresholds. Set
`E2E_RUNNER_PROCESSES=1` to compare or restore serial planned execution without
changing the manifest or test selection.
Separate port slots, result directories and blob files preserve isolation
across project changes and retries. All children finish before the parent
writes its single metadata record; a child failure or missing CI report fails
the job.

Normal CI jobs retain optional `e2e-resources-<shard>` snapshots and print
`e2e_resources` shell timing in the test-step log. Raw cgroup counters are the
CPU-use authority because shell timing can miss orphaned descendants. Memory
peak includes container setup; missing counters remain unknown. Resource
artifacts never replace native blob reports or their missing-report checks.
The four-process request is a measured rollout, not evidence by itself that
full CI meets its elapsed-time target.

Keep the default at `workers: 1` until the controlled worker-concurrency
experiment shows a repeatable wall-time improvement without retries. Record
worker count, shard wall time, CPU/memory pressure, setup time, and retry count
for comparisons. Measure package install, runtime image startup, and browser
extraction separately from test-work balance before changing the CI matrix.

For a local worker experiment, run the same selected heavy files twice and
save the command output. The second command is diagnostic only; it does not
change the checked-in default:

```bash
cd apps/web
KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM=1 E2E_SHARD=2 /usr/bin/time -v bash e2e/scripts/run-planned-shard.sh \
  e2e/manifests/normal/2.json -- --workers=1
KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM=1 E2E_SHARD=2 /usr/bin/time -v bash e2e/scripts/run-planned-shard.sh \
  e2e/manifests/normal/2.json -- --workers=2
```

Record results as `{ "workers": 2, "wall_seconds": 0, "max_rss_kb": 0,
"retries": 0, "backend_errors": 0 }`. Compare at least three repetitions
with the same build, duration-aware manifest, and profile before considering a
default change.

### Full worker Docker lifecycle acceptance

`tests/kubernetes/kubernetes-docker-workloads.spec.ts` is an explicit opt-in
`containers` suite. First build and verify the [full worker recipe](../../../../k8s/worker-images/full/README.md)
on an isolated host with adequate disk/I/O capacity, then pass the exact printed
local `IMAGE_ID` as `KANDEV_E2E_FULL_WORKER_IMAGE`:

```bash
KANDEV_E2E_FULL_WORKER_IMAGE=sha256:<verified-local-image-id> \
KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/kubernetes/kubernetes-docker-workloads.spec.ts
```

The fixture creates a never-started container to add the mock transport, loads
that exact derived image into its disposable Kind cluster, and caps the test
node at two CPUs/eight GiB before starting Docker workloads. Existing Kind
provisioning still requires an isolated bounded test host. No credentials are
needed. The tests cover real source/browser/Compose results through the terminal,
finite preparation failure, retained/replaced workspaces, independent daemons,
Pod cgroup ancestry and exact cleanup including an untouched existing claim.
The cgroup case fails if nested work escapes the Pod budget. Missing image input
skips the suite; skips and test discovery do not count as execution acceptance.

### Original-artifact retention rollback evidence

The frozen format-1 rollback case in `tests/session/delivery-retention.spec.ts` is optional for the current retention issue fix. It reports a skip when `KANDEV_RETENTION_COMPAT_BINARY` is absent; the required suite still exercises current delivery cleanup, saved-history recovery and provider continuation on desktop and mobile. When the original binary is supplied, the test verifies its fixed hash and retains all rollback/new-write/deletion/forward-upgrade assertions. A skip is not original rollback acceptance. The 2026-10-11 user-directed scope change is recorded in `docs/plans/backend-agent-delivery-retention/task-08-integration-and-storage.md`; historical benchmark failures remain labelled there.

## Release upgrade rehearsal

Run this suite only through the **Release upgrade regression** GitHub Actions
workflow on main. It runs after main pushes, nightly, or through **Run workflow**
with main selected. The optional `baseline` input accepts `latest` (default) or
an exact published Stable tag such as `v0.97.0`. It does not run for pull requests.

After the workflow has landed on main, it can also be dispatched with:

```bash
gh workflow run upgrade-regression.yml --ref main -f baseline=latest
```

Do not run the upgrade runner, release preparation, or upgrade Playwright
projects on a local machine. They compile multiple runtimes and start a full
application/database/browser installation. Entry points require GitHub Actions
metadata for main and refuse local execution. The ordinary E2E projects exclude
these scenarios, and the managed runner rejects a local upgrade project before
building artifacts or probing Docker. There is no local override flag.

CI resolves the latest published Stable once and shares its verified archive
and exact candidate commit across SQLite desktop, PostgreSQL 16 lifecycle, and
SQLite phone jobs. Each job has its own hosted runner, disposable data and one
Playwright worker. The released backend and matching agentctl create the seed
before the candidate opens the database. Its deterministic mock provider is
built from the release's source commit. No `_test` routes or direct database
writes seed tasks. Production profile defaults remain selected, with explicit
mock/process/permission overrides recorded in the manifest.

The suite checks preservation, SQLite backup and integrity, PostgreSQL
relationships/constraints, replay, pending start, old-conversation recovery,
follow-up, new task execution, stop/resume, workflow profile switching,
completion, archive and unarchive. Archive cleanup must finish before unarchive;
this does not test immediate unarchive racing a running cleanup job. Desktop
and phone checks also render preserved history and the plan and send a follow-up
through the existing UI. Real providers and remote executors are outside this
suite's compatibility claim.

Every required scenario must run exactly once and pass. Skips, absent scenarios,
worker errors and failed attempts fail the job. No retries are configured.
Failure uploads retain the manifest, semantic snapshots, process/runtime logs,
JUnit/JSON reports and Playwright traces for 14 days. Owned runtime processes,
fixture storage and PostgreSQL services are cleaned up on failure too.

The frozen SQL fixtures under backend store conformance remain independent
historical migration gates. They do not substitute for this live rehearsal.

The upgrade workflow's **Summary** tab shows the Stable release and source commit,
verified archive digest, candidate commit, and planned matrix. Each database/browser
job adds its actual test list, statuses, durations, and artifact name, including
failure and missing-report cases. These summaries are published even when an
acquisition, setup, or test step fails. The job's result remains the acceptance gate.
