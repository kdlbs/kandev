# Kandev Web — E2E Test Suite

Playwright-based end-to-end tests. Each Playwright worker spawns its own real Go backend (no mocks of internal services) on isolated ports; that backend serves the Vite SPA assets and boot data while Playwright drives a real Chromium against it.

Managed capture runs start with a fresh `.pr-assets` directory and move the
prior set to `.pr-assets-history/run.*/assets` under `apps/web`. Verify inputs
before reuse. Concurrent managed captures or explicit cleanup in the same
checkout fail fast while a writer holds the lock. Wait for the active run
before retrying. After preserving required proof, `pnpm e2e:clean` removes both.

## Project layout

| Folder                 | What's in it                                                                                                                                 |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `tests/`               | Spec files, grouped by feature (`chat/`, `docker/`, `git/`, `integrations/`, `kanban/`, `pr/`, `search/`, `session/`, `ssh/`, `layout/`, …). |
| `fixtures/`            | Worker-scoped fixtures that own the backend lifecycle (`backend.ts`, `docker-test-base.ts`, `ssh-test-base.ts`, `test-base.ts`).             |
| `helpers/`             | Reusable building blocks for specs (`api-client.ts`, `docker.ts`, `ssh.ts`, `git-helper.ts`, `ws-capture.ts`, …).                            |
| `pages/`               | Page Objects (one class per top-level UI surface — `SessionPage`, `KanbanPage`, `JiraSettingsPage`, `SSHSettingsPage`, …).                   |
| `playwright.config.ts` | Project definitions, timeouts, sharding config.                                                                                              |
| `global-setup.ts`      | Pre-flight checks for required backend artifacts, the Vite web build, and backend artifact freshness.                                        |

## Quick start for a fresh checkout

Install the toolchain described in the [contributor setup guide](../../../docs/public/contributing.md#set-up-the-repository).
Run these commands from the repository root:

```sh
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec playwright install --with-deps chromium
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/task-create-workflow-step-previews.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-create-workflow-step-previews.spec.ts
```

On Linux, `--with-deps` also installs Chromium's required system libraries and
may request administrator privileges.

For ordinary host projects, the managed runner uses the backend's `build-e2e-dev`
target, retaining the native binaries and development Linux helper without
building every remote platform. Container projects and Docker runner mode retain
the complete backend build. Delivery, send-now, and plugin fixtures still build.
The dedicated `kandev-e2e` binary includes the UI-only test policy, which is
active only in the mock runtime. The UI-only upgrade journey repacks the standard managed fixture
with two manifest versions in its disposable output directory.

Run the two test commands sequentially. The managed runner builds the backend,
Vite assets, and fixture plugin, then starts and cleans up isolated test instances.
`--host` uses the local toolchain; these two projects do not need Docker or
provider API keys. The mobile project uses Chromium with Pixel-5 emulation,
so the same browser installation serves both commands.

Select the project before the spec path. The default `chromium` project excludes
mobile specs, auth and routing suites, container tests, and the isolated
first-profile tests. If a file reports
`No tests found`, check its owning project before changing the file or filters.
Pass runner options such as `--project` before any `--` separator; options after
the separator are forwarded to Playwright and do not select the managed runner's
project. See [Playwright projects](#playwright-projects) for the other suites.

## Prerequisites for raw runs

E2E runs the **prebuilt** backend, not a live rebuild — `fixtures/backend.ts` spawns
`apps/backend/bin/kandev-e2e`, and `pnpm run build:e2e` only rebuilds the Vite bundle.
Before running specs (or after touching either fixture source or backend code),
build in this order:

```sh
make -C apps/backend build-e2e-dev
pnpm --dir apps/web run build:e2e
make -C apps/backend e2e-plugin-ui
make -C apps/backend e2e-plugin-package
```

For container projects, use `build-e2e-container` to include remote helpers.

The E2E web build sets `KANDEV_VERSION=e2e` so release-note generation falls back
to the latest entry in `CHANGELOG.md` even in a checkout without Git tags. This
keeps release-note browser scenarios independent of the runner's tag cache.
Production builds retain normal version resolution.

`e2e-plugin-ui` deletes generated UI and rebuilds it from
`apps/web/e2e/fixtures/plugins/prompt-history-plugin/`. Packaging depends on
that phony target, then writes the archive and
`apps/backend/.build/e2e-plugin-identity.json`. The schema-version-2 identity
binds the source, generated output, manifest, archive digest, capability,
minimum Kandev version, and panel key. Global setup verifies every field and
digest before any spec installs the package, so direct package use cannot hide
missing or stale generated UI.

"Any file", not just `*.go`: the binary `//go:embed`s a large asset surface, so
editing `internal/profiles/profiles.yaml` (runtime feature-flag defaults), a
`config/workflows/*.yml`, a `config/prompts/*.md`, or an `internal/i18n/locales/*.json`
changes backend behaviour without touching a single `.go` file. Excluded are `bin/`,
`.build/`, `testdata/`, the synced web bundle at `internal/webapp/embedded/generated/`,
and the gitignored Go outputs that land in the source tree (`coverage.out`, `*.test`,
`coverage.html`) so that `make -C apps/backend test-coverage` does not ask for a rebuild.

Skip all freshness checks locally with `KANDEV_E2E_SKIP_FRESHNESS=1` only when
you deliberately accept stale artifacts. CI does not use that bypass: the build
job records its checkout revision and SHA-256 for every required backend/helper
artifact, and each shard validates that immutable identity after download.
`KANDEV_E2E_BIN` selects a custom backend binary. The setup still checks the
local mock agent and other required artifacts.

Recovery tests require `bin/e2e-delivery-fixture`, and Send Now claim-loss tests
require `bin/e2e-send-now-fixture`. The managed runner resolves exact audited
spec paths before building and uses the same fixture selection in host builds,
Docker builds, and global setup. Task creation composition needs neither
specialized fixture. Unknown paths, globs, and full suites default to both;
global setup still checks every selected artifact for presence and freshness.
Direct Playwright runs use the same path audit, while raw runs without an exact
audited selection keep the full fixture set. Test execution uses the compiled
fixture and does not require Go. The delivery fixture's test-only source has its
own freshness check. It fills an isolated, stopped session's retained journal
to the shipped 256 MiB limit and checks pruning after Retry.

## Playwright projects

The suite uses separate projects for browser targets and tests that need an
isolated backend worker. Pick one with `--project=<name>`.

### `routing`

Runs `office-routing-*.spec.ts` in an isolated desktop worker. Those specs restart
their backend with provider overrides that apply only to the restart/spec that
supplies them; the next restart rebuilds the environment from its clean baseline.
Keeping these specs separate also keeps their routing-specific provider and agent
fixtures away from tests that count agents or assert the active-agent label. Run
it directly with:

```sh
pnpm e2e:raw --project=routing
```

### `auth`

Runs `tests/auth/**` in an isolated desktop worker. These specs restart their
backend with authentication enabled, so `chromium` intentionally excludes them.
Select the project explicitly; otherwise Playwright reports `No tests found`:

```sh
pnpm e2e:raw --project=auth tests/auth/auth-lifecycle.spec.ts
```

### `chromium` (default)

The everyday surface — runs in every CI shard. Excludes the heavyweight `containers` specs and the mobile specs.

```sh
pnpm e2e:raw
```

### `mobile-chrome`

Same as `chromium` but on Playwright's Pixel-5 viewport, gated on `tests/**/mobile-*.spec.ts`. Runs in the same CI shard matrix as `chromium`.

### `first-profile-capability` and `mobile-first-profile-capability`

Run the desktop and phone first-profile capability tests in dedicated backend
workers. These tests require a clean agent registry and database before they
create the first saved profile. The projects run in the normal CI shard matrix.

### `containers` — **Docker required**

**This is the "real-infra heavyweight" project.** Despite the name, it covers **more than just the Docker executor** — it's where any test that needs Docker on the host as a runtime lives:

- **Docker executor tests** (`tests/docker/*.spec.ts`) — verify kandev launches real `kandev-agent:e2e` containers, recovers them across backend restarts, cleans them up on archive/delete, etc.
- **SSH executor tests** (`tests/ssh/*.spec.ts`) — verify kandev SSHes into a real `kandev-sshd:e2e` container, uploads agentctl, runs an agent end-to-end, recovers across backend restarts, etc. The SSH executor's _remote target_ is a Docker container in tests, even though the SSH connection itself is a real SSH connection.
- **Kubernetes executor tests** (`tests/kubernetes/*.spec.ts`) — create a disposable Kind cluster, launch real agent Pods through kubeconfig and in-cluster authentication, and exercise reconnect, restart, storage, ownership, and causal failure behavior.

This project:

- **Skips entirely** when no Docker daemon is reachable. Contributors without Docker can still run `chromium` + `mobile-chrome`.
- **Builds container images on demand.** First run builds `kandev-agent:e2e` (slim Node base + git), `kandev-sshd:e2e` (Alpine + openssh-server + git + pre-baked mock-agent), and a Kubernetes runtime/backend image derived from its pinned CI runtime base. Subsequent runs hit Docker's layer cache.
- **Has a longer per-test timeout** (180s vs 60s) because container starts + agent setup are slow.

How to run it locally (requires Docker running):

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers
```

Or a single spec:

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/ssh/launch-task.spec.ts
```

Run the Kind coverage through the managed runner so backend/web artifacts and
Linux helpers are built before the cluster starts:

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --project containers tests/kubernetes
```

Host mode is required because Kind creates sibling Docker containers through
the host daemon; the E2E runner's own Docker mode does not expose that daemon.

The full lifecycle fixture pins Kind `v0.32.0`, kubectl/Kubernetes `v1.36.1`, and
`kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5`.
On Linux x64 it downloads Kind and kubectl into the worker's disposable
temporary directory and verifies their SHA-256 checksums. To use already
verified binaries, set `KANDEV_E2E_KIND_BIN` and `KANDEV_E2E_KUBECTL_BIN` to
absolute paths. `KANDEV_E2E_KIND_CLUSTER_NAME` may set an exact cluster name;
otherwise every worker generates a unique one.

Cleanup is deliberately narrow: each worker deletes only its named Kind
cluster, and per-test cleanup operates only inside that cluster's dedicated
`kandev-e2e-workloads` namespace. The fixture performs cleanup on success,
failure, and setup errors; CI repeats the exact-name `kind delete cluster` in
an `always()` step. It never sweeps unrelated host clusters or namespaces.

Until timing history exists for a new Kubernetes test, the duration-aware
shard planner budgets 180 seconds per test (instead of the generic 20-second
container fallback) so the Kind file lands on an appropriately sized shard.

### `kubernetes-compat` — **Docker required, API-only**

This separate project runs one small real-cluster smoke rather than duplicating
the 12-case browser lifecycle suite. It proves Kubernetes discovery, Pod-template
admission, exec and port-forward transport, a real task launch, and an agentctl
message round-trip. It does not request Playwright's Page or browser fixtures.

CI runs it against the supported boundary matrix with Kind `v0.32.0`:

- Kubernetes/kubectl `v1.34.8`, node
  `kindest/node:v1.34.8@sha256:02722c2dedddcfc00febf5d27fbeb9b7b2c14294c82109ff4a85d89ac9ba3256`,
  kubectl amd64 SHA-256
  `f6249132865c13abe3c9dd5038f5da65849cb86eee1608c001831504e481aa8c`.
- Kubernetes/kubectl `v1.36.1`, node
  `kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5`,
  kubectl amd64 SHA-256
  `629d3f410e09bf49b64ae7079f7f0bda1191efed311f7d37fdbab0ad5b0ec2b7`.

Select the server pin with `KANDEV_E2E_KUBERNETES_VERSION` and pass the matching
verified kubectl binary. For example:

```sh
KANDEV_E2E_KUBERNETES_VERSION=v1.34.8 \
KANDEV_E2E_KUBECTL_BIN=/path/to/kubectl-v1.34.8 \
KANDEV_E2E_CONTAINERS=1 \
pnpm e2e:run --host --project kubernetes-compat tests/kubernetes-compat
```

The fixture application image uses the immutable `KUBERNETES_E2E_BASE_IMAGE`
pin from `kubernetes-pins.ts`. CI pre-pulls this prebuilt GHCR runtime image
with bounded retries. The per-run image build only copies the current backend
and web artifacts, so it does not contact an Ubuntu package mirror.

The compatibility fixture uses the same exact-name ownership marker, narrow
teardown, foreign-image refusal, and credential-redacted diagnostics as the full
suite. Unsupported version selectors fail before provisioning.

The compatibility runtime image is the immutable `kandev-ci:runtime-latest`
image used by CI. It includes the lifecycle tools required by the backend, so
the fixture does not resolve Ubuntu packages during every matrix job.

### Remote-executor fixture contracts

Host-only `file://` fixtures are not reachable from an SSH or Docker target. Use a disposable provider-shaped HTTP Git fixture with a target-side URL rewrite; if the spec also uses host-local `GitHelper` or LSP paths, materialize a local clone at the expected temporary path. Verify both the remote checkout and every host-local fixture consumer.

### Why "containers" instead of "docker"?

This project used to be named `docker`. It was renamed to `containers` once SSH e2e tests joined it — calling it `docker` was misleading because SSH tests have nothing to do with the Docker _executor_; they just happen to use Docker as the runtime that hosts the sshd target.

`KANDEV_E2E_DOCKER=1` is still honored as a deprecated alias for `KANDEV_E2E_CONTAINERS=1` for one release. Local scripts and stale CI configs won't break, but new code should use the new name.

## Commands

`e2e:raw`, `e2e:run`, and `e2e:ui` are defined only in `apps/web/package.json`. Run them from `apps/web` (or `pnpm --filter @kandev/web e2e:run` from elsewhere). From the repo root you get `ERR_PNPM_NO_IMPORTER_MANIFEST_FOUND`.

| Command                                    | What it does                                     |
| ------------------------------------------ | ------------------------------------------------ |
| `pnpm e2e:raw`                             | Run the default (chromium) project headless.     |
| `pnpm e2e:ui`                              | Open Playwright's UI mode for interactive runs.  |
| `pnpm e2e:headed`                          | Run headless project but with a visible browser. |
| `pnpm e2e:raw --project=containers`        | Run container-backed tests (needs Docker).       |
| `pnpm e2e:raw --project=kubernetes-compat` | Run the API-only Kubernetes compatibility smoke. |
| `pnpm e2e:raw --project=mobile-chrome`     | Run mobile responsive tests.                     |
| `pnpm e2e:raw --project=routing`           | Run provider-mutating Office routing tests.      |
| `pnpm e2e:raw --project=auth`              | Run auth-isolated tests.                         |
| `E2E_DEBUG=1 pnpm e2e:raw`                 | Surface Docker build output + extra logging.     |

Common flags: `--shard=1/4`, `-g "fragment of test name"`, `--repeat-each=3` (flake hunting).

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

### Playwright source coverage observations

Source coverage is an observational extension of the E2E harness. It is
disabled by default, never changes test assertions, shard plans, retries,
worker limits or required gates, and is not read by timing, retry or selection
tools. Full `main` pushes still generate and verify the private lookup.
CI sets `E2E_SOURCE_COVERAGE=0` for both normal and container shards, so it
skips profiling, coverage compaction, index generation and index upload.
Ordinary and release builds are unchanged.

For a local comparison, request hidden source maps with source content
excluded and build the pseudo-locale E2E bundle:

```bash
export KANDEV_E2E_SOURCE_MAPS=1
make build-web-e2e
test -z "$(find apps/web/dist -name '*.map' -print -quit)"
```

The build consumes the maps before writing `dist`, writes a private
`apps/web/source-map-lookup.json` keyed by generated asset path and SHA-256 of
the final JS bytes, removes map assets and `sourceMappingURL` comments, and
verifies the result against the final bytes. Only proven empty facade or
virtual chunks may omit maps; an application chunk without a map fails
instrumentation. On instrumentation failure it discards incomplete output and
reruns the ordinary build with observation disabled; ordinary build failures
remain fatal, and an ordinary rebuild removes any stale lookup before building.
The lookup is bounded to 64 MiB and contains only generated UTF-16 offsets,
source IDs, the normalized tracked TS/TSX path dictionary, byte lengths and
build identity. Untrusted paths, symlinks, traversal, protocols and ambiguous
encodings are rejected or classified as vendor, virtual, generated or excluded.
The standalone build verifies the lookup. The managed runner checks separate
build receipts and may rebuild the bundle on its first invocation. Prime the
receipt with an untimed `--list` invocation, then verify both samples reuse the
web build and its lookup digest. Only `E2E_SOURCE_COVERAGE=1` enables profiling.

```bash
sample=$(mktemp -d)
E2E_SOURCE_COVERAGE=0 pnpm --dir apps/web e2e:run --host --reuse-build \
  --project chromium tests/system/storage-analysis-bars.spec.ts -- --list
for mode in 0 1; do
  time E2E_SOURCE_COVERAGE=$mode E2E_SOURCE_OUTPUT="$sample/$mode" \
    scripts/run-quiet e2e --summary -- \
    pnpm --dir apps/web e2e:run --host --reuse-build --project chromium \
    tests/system/storage-analysis-bars.spec.ts \
    tests/task/task-create-workflow-step-previews.spec.ts \
    tests/plugins/sidebar-plugin-write-ordering.spec.ts \
    -- --grep "Storage analysis bars|loads every workflow preview|concurrent overwrite transfers"
done
E2E_SOURCE_COVERAGE=1 E2E_SOURCE_OUTPUT="$sample/mobile" \
  scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome \
  tests/system/mobile-storage-analysis-bars.spec.ts
(cd apps/web && pnpm exec tsx e2e/scripts/source-index.ts --local "$sample")
```

Collection is test-scoped and shared through `backendFixture` with
independent 20-second fixture slots for arming, flushing, finalization and
each owned page fixture; disabled collection keeps the ordinary test budget.
Each owned blank page is armed before setup or navigation (Chromium CDP
precise block coverage), flushed before close, and finalized once per attempt.
Context tracking installs the `newPage`, `close` and page-listener hooks before
any page is armed; `sourceCoverage.newPage(context)` awaits arming and
`flushContext(context)` flushes every page before context close. The browser
fixture hook tracks built-in Playwright `context`/`page` fixtures and
test-created `browser.newContext()` contexts before their first page loads,
flushes closed contexts before close, and leaves API-only tests browser-free
while keeping their zero-page, zero-execution records valid. Internal raw
fixtures bypass auto-arming so their work stays in independent observation
slots. Direct browser launches that cannot be observed are conservatively
marked unknown, while each `Debugger.scriptParsed` event revalidates script
bytes by script ID so reloads cannot reuse stale path data. Late pages,
crashes, unclosed boundaries, unsupported browsers, missing or mismatched
lookups, unknown scripts and invalid offsets produce fixed reason codes and an
unknown attempt; CDP session detach is bounded by the recorder deadline.
Nested zero counts exclude uncalled code inside positive parents; script
evaluation is tracked separately from positive function/block activity;
loaded-only code contributes only to loaded counts. Raw URLs, source text,
range payloads and error messages are discarded immediately.

With profiling enabled, planned shards pass cohort, shard, partition and
attempt to children and write
atomic attempt records into a private per-invocation scratch outside report
and test output directories. Scratch allocation, partition directory and
cleanup failures disable or skip only coverage and never alter test launch or
the shard exit code. After child exit the supervisor compacts them into one
optional `coverage-{cohort}-{shard}-metadata.json` beside shard metadata and
removes the scratch. Metadata stores a sorted path dictionary plus compacted
postings instead of raw envelopes and binds each partition to the SHA-256 of
its ZIP report; the report job matches that digest to the downloaded ZIP.
Records are bounded: attempt 256 KiB, shard 8 MiB, lookup 64 MiB and final index
16 MiB uncompressed. Malformed or overflowing input becomes unknown with a
preserved diagnostic rather than truncated valid data; impossible
`counts.pages = 0` records with executed units, loaded sources or postings are
rejected instead of becoming eligible. The report job validates
the native catalog snapshot and ungrouped ZIP observations before
retry-summary deduplication, reading only original ZIPs (JSONL copies from
`merge-reports` are ignored), and requires matching manifests, shard counts,
exit status, partition ZIP digests, producer/catalog/build/run attempts,
project/file/native test IDs, contiguous retries, attempt statuses, tracked
source paths, consistent counts/postings, build digest and revision. Explicit
expected skips without a coverage envelope remain complete, non-primary
unknowns; missing passing evidence keeps the index partial.

If automatic profiling resumes, only a trusted, successful full `main` push
with collection enabled can write an attempt-qualified
`e2e-source-coverage-index-{run_id}-{attempt}` artifact (7-day retention).
Draft, ready, merge-group, dispatch and selected runs cannot publish, and
partial reruns retain identities for diagnostics only. The publish step runs
after mandatory gates with a 2-minute step timeout and an internal deadline
derived from the workflow's seconds-form report start; it removes any stale
candidate before running. Upload requires successful publish output and a
fresh index file, and is itself `continue-on-error`. Build and shard lookup
verification share one tested script that checks producer identity, revision,
digest, asset bytes and absence of raw maps. Failed mandatory evidence,
cancelled jobs and collection faults leave the required gate and test outputs
unchanged. Consumers must independently confirm the run is a successfully
completed `E2E Tests` workflow on `refs/heads/main`, with exact run ID, attempt,
revision and build digest, and reject expired, unavailable, partial, mismatched
or unknown index versions as unknown. The index never carries older edges
forward or feeds planner inputs.

Index v1 records state (`complete` or `partial`), source lineage, sorted
producers, cases, sources and metrics. Cases are sorted by project, owning
file and native test ID and list their producer, ordered attempts with retry,
status, completeness, fixed reasons and counts. Only complete first-try passes
contribute primary startup, post-load and loaded postings; skips, failures,
recovered retries and incomplete observations remain identifiable unknowns
with separate reason counts, and never union failed attempts into a passing
retry. Sources are sorted repository paths with sorted unique zero-based case
indexes for startup and post-load plus a loaded count; each case index set is
encoded as the shorter of a compact run list or bitset in base64 so the full
catalog stays bounded. Metrics report eligible versus expected cases,
mapped/unmapped/excluded/total executed UTF-16 units, mapped fraction
(unknown when the denominator is zero), lookup/shard/index bytes, collection
and merge time, per-project shared frequency (ubiquitous paths are listed
separately at >= 80% of eligible cases), and loaded/post-load intersections,
differences and Jaccard overlap across distinct journeys after removing common
startup; an empty union is `null`, disjoint non-empty sets are `0`, at most 24
journeys (276 pairs) per project are compared deterministically, and sampling
is reported honestly. Local readback is always labeled untrusted and never
grants release trust; it reports project overlap, per-journey set sizes and
pairwise loaded/post-load metrics after removing common startup instead of
unioned sample-wide sets. Hosted wall time, artifact transfer cost and
whole-catalog completeness are unmeasured until observed in a hosted run.

### `pnpm e2e:run` — the managed runner (build + run + teardown)

`e2e/scripts/run-e2e.sh` (aliased as `pnpm e2e:run`) handles the build, the run, and cleanup so you don't have to assemble the steps by hand. It **auto-selects docker vs host**, runs a resource-bounded number of shards concurrently, enforces one Playwright worker per shard, strict WS accounting by default (`KANDEV_E2E_WS_ASSERT=1`, matching CI), and never leaves root-owned artifacts behind.

```bash
pnpm e2e:run                                  # auto: docker if the daemon + CI image are available, else host
pnpm e2e:run --shards 3                        # up to 3 local shards (isolated containers, or host procs with distinct ports)
pnpm e2e:run tests/chat/foo.spec.ts            # extra args pass straight through to Playwright
pnpm e2e:run --project auth tests/auth/auth-lifecycle.spec.ts
pnpm e2e:run --host --no-build -- --grep "x"   # force host, skip rebuild, forward flags after --
pnpm e2e:run --host --reuse-build tests/a.spec.ts tests/b.spec.ts  # group compatible specs
pnpm e2e:docker                                # force the docker CI image (full isolation from a host dev instance)
pnpm e2e:clean                                 # remove build/test artifacts, incl. root-owned ones from prior docker runs
```

For repeated runs in a trusted, single-writer local checkout, start with
`--host --reuse-build` and keep that flag on subsequent runs. This requires
Python 3.9+ and Git. The first run builds missing groups. Later runs compare
source and artifact hashes for the backend, web bundle and plugin package
using local receipts under `apps/backend/.build`. Tests always run. Editing
Playwright specs alone normally reuses builds, though changing the Git revision
or dirty marker changes the version embedded in the backend. Run without the
flag after external toolchain, dependency installation or environment changes
that the checkout cannot capture. CI and container profiles require fresh
builds. Do not combine checked reuse with `--no-build`.

The managed runner checks the checkout and temporary filesystems before
building. `KANDEV_E2E_MIN_FREE_MIB` sets the positive free-space floor
(default 4096 MiB). This is a point-in-time check. It cannot reserve space
against concurrent tasks. No automatic cleanup runs on low space.

Why a script instead of raw `docker run`: in docker mode it builds the CGO/`fts5` backend on the **host** and runs it in the runtime image — a host glibc that's the same or older than the image's (the usual case; the image tracks recent Ubuntu) is forward-compatible, so no build image is needed. The runner smoke-tests the binary in the image first and only falls back to the build image (`KANDEV_CI_BUILD_IMAGE`, default `…/kandev-ci:build-latest`) if your host glibc is _newer_. It also builds the Vite web assets on the host, points Playwright output at a container-local dir, and cleans up. Run `clean` if a previous bare `docker run` left root-owned files you can't delete.

> **Apple Silicon:** the docker path runs the amd64 CI image. Under Docker Desktop's default QEMU emulation the amd64 Go toolchain segfaults (`SIGSEGV` in `modindex.dirHash`) during backend build. Use Colima with Rosetta instead: `colima start --vm-type=vz --vz-rosetta`. QEMU is not viable for the Go build; Rosetta is required for local amd64 E2E repro on arm64.

> **Office is always enabled in e2e (and dev); only prod gates it off.** `profiles.yaml` sets `KANDEV_FEATURES_OFFICE` to `"true"` in the `e2e` and `dev` profiles and `"false"` in `prod`, and the fixture selects the e2e profile via `KANDEV_E2E_MOCK=true`. So `tests/office/*` always have office routes registered — no manual env setup.
>
> This used to break when e2e was launched from a shell that had inherited `KANDEV_FEATURES_OFFICE=false` (e.g. from a host kandev backend running the prod profile): `profiles.ApplyProfile` only sets vars that are **unset** (so launchers/shells win — see `docs/decisions/0007-runtime-feature-flags.md`), and the fixture spreads `process.env` into the spawned backend, so the stale prod value won and 404'd every office spec. Fixed at the source: `sanitizeInheritedEnv` in `e2e/fixtures/backend.ts` strips all inherited `KANDEV_FEATURES_*` before spawn, so the e2e profile — not whatever the host exported — decides feature flags. No `unset` needed.

> **Profile-managed environment variables:** when adding an environment variable with an `e2e:` or `dev:` profile default, add it to `sanitizeInheritedEnv` in `e2e/fixtures/backend.ts` so inherited shell/task values cannot override the selected profile. Keep explicit `backend.restart({ ... })` overrides applied after baseline sanitization, so a spec can still opt into a deliberate per-test value.

> **Service install identity:** the fixture strips `KANDEV_RUNNING_AS_SERVICE`, `KANDEV_SERVICE_MODE`, `KANDEV_SERVICE_MANAGER`, `KANDEV_INSTALL_KIND`, and `KANDEV_SERVICE_METADATA` from the host environment. Inheriting a managed-service identity makes the source-built E2E backend appear eligible for Nightly updates. A spec that exercises a managed service can set these values through `backend.restart({ ... })`.

> **Host oversubscription:** running >=5 heavy shards concurrently on one machine (each = Go backend + Vite-served SPA assets + Chromium + mock agent) starves CPU/IO and induces timing flakes that CI's isolated runners never see. The managed runner allows at most three local shards and one Playwright worker per shard, with a lower shard limit on hosts with less available memory. Use the default single shard or two to three concurrent shards locally for a clean signal. A deliberate pressure experiment must set `KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM=1`.

> **Worker flag aliases:** the local guard rejects every Playwright worker override above one, including `--workers`, `--workers=N`, `-j N`, `-j=N`, and compact `-jN`. Shard limits use the lower of host `MemAvailable` and remaining cgroup v1/v2 memory when E2E runs in a memory-limited container.

> **Frontend unit-test workers:** do not run a local full Vitest suite with `VITEST_MAX_WORKERS=100%` or another all-worker override. The local Vitest config clamps unsafe values to its 20-percent budget. Set `KANDEV_ALLOW_UNSAFE_TEST_PARALLELISM=1` only for a deliberate, resource-monitored experiment.

## Backend isolation per worker

Every Playwright worker gets:

- A backend port owned by the shard offset and stable `parallelIndex` slot
  (default `18080+`). Replacement workers reuse that slot after teardown;
  increasing `workerIndex` values never move into a sibling shard's ports.
- A unique frontend port in `FRONTEND_BASE_PORT + workerIndex` (default `13000+`).
- A fresh tmpdir (`HOME`, `KANDEV_HOME_DIR`, worktree base, repo clone base — all under that tmpdir).
- A unique agentctl instance port range (`30001 + E2E_PORT_OFFSET * 1000 + workerIndex * 200`).
- Its own SQLite DB.
- A process-scoped Docker ownership label for backend-created E2E containers
  and test-created SSH/storage fixtures. Cleanup and storage reporting filter
  by that label and never sweep another shard's `kandev.managed=true`
  containers.

Workers run in parallel across CI manifest shards; within a worker, tests run
serially because the `testPage` fixture calls `e2eReset` on the shared backend
before each test.

Docker image usage remains daemon-wide because images and their layers are
shared across shards; only container records, cleanup, and container-based
storage reporting are filtered by the process-scoped ownership label.

## Mocked vs real

- **Mocked**: Jira (`KANDEV_MOCK_JIRA=true`), Linear (`KANDEV_MOCK_LINEAR=true`), GitHub (`KANDEV_MOCK_GITHUB=true`), and the agent process itself (`KANDEV_MOCK_AGENT=only`). These are third-party services or external processes we don't want CI to depend on.
- **Real**: Everything inside the kandev backend — orchestrator, lifecycle manager, agentctl, SSH/SFTP, Docker SDK, Kubernetes API/exec/port-forward, git, and worktree manager. The point of e2e is to exercise the real code paths.

The SSH and Kubernetes executors have no mock controller. SSH tests use a real Docker-hosted sshd target. Kubernetes tests use a real Kind API server, node, scheduler, storage provisioner, Pod exec, and port-forward; fault injection operates on those resources directly.

## Waiting: name the cause, don't budget for the effect

The suite's dominant flake shape is an assertion on a rendered consequence with
a hand-picked budget:

```ts
await expect(button).toBeEnabled({ timeout: 30_000 }); // why 30s? nobody knows
```

The element renders fine. It never leaves its pending state inside the budget
because the backend round trip that would flip it was late. Raising the number
buys time, it does not remove the race, and when it does fail it tells you
nothing about what was missing. Three of the four flakes measured in one recent
green CI run were exactly this, with budgets of 5s, 10s and 30s.

A mock turn that must remain active across a restart can use
`e2e:await_file("/absolute/release-marker")` between its started and completed
messages. Put the unique marker under the worker's `backend.tmpDir`, write it
only after the in-flight assertions, and also release it in `finally`. The
wait honors prompt cancellation; the worker's temp-directory cleanup owns the
marker. The survival restart specs demonstrate this controlled completion.

`helpers/causal-waits.ts` has one primitive per transport the app actually uses.
Arm the wait **before** the action, await it after, then assert the UI with its
default timeout:

```ts
import { waitForHttp, watchWs } from "../../helpers/causal-waits";

// HTTP: the branch chip cannot enable until this read returns.
const branchesLoaded = waitForHttp(page, "GET", /^\/api\/v1\/workspaces\/[^/]+\/branches$/);
await createRepositoryButton.click();
await branchesLoaded;
await expect(branchSelector).toBeEnabled(); // no budget: only a render is left

// WS notification (server push).
const ws = watchWs(page); // MUST be called before page.goto()
const processed = ws.waitForEvent("office.run.processed", {
  where: (payload) => payload.task_id === task.id,
});
await apiClient.updateRunStatus(runId, { status: "cancelled" });
await processed;

// WS request/response round trip, correlated by frame id.
const stamped = ws.waitForResponse("task.plan.implementation_started");
await implementButton.tap();
expect((await stamped).payload.implementation_started_session_id).toBe(sessionId);
```

A fourth case, "the backend has reached state X", needs no primitive:
`expect.poll(() => apiClient.getX(id))` already reads the backend directly
instead of through the DOM.

Four things that are easy to get wrong:

- **`watchWs(page)` must be called before the first `page.goto()`.** Playwright
  only reports sockets opened after the listener is attached, so a watcher
  created once the app is running observes nothing and every wait times out.
  It survives `page.reload()`.
- **Arming early is necessary but not sufficient: the page's socket has to be
  subscribed before the frame is published.** The gateway broadcaster
  (`internal/gateway/websocket/task_notifications.go`) is a live fan-out of the
  event bus with **no replay on subscribe**, so a notification published while
  the page is still booting is not delivered late, it is gone. The symptom is a
  correctly-armed wait that never resolves, and it bites whenever the trigger
  precedes the navigation, most often a task seeded with `createTaskWithAgent`
  (the turn starts server-side at creation) whose early-turn frames land before
  the page subscribes. Under load the arm can pass, which makes it a flake
  rather than an honest failure. When the cause fires before the page exists,
  wait on the resulting **state** instead of the frame: `expect.poll` against
  `helpers/api-client.ts`, or a store helper such as
  `waitForActiveSessionForegroundActivity`. This is the one-transport version of
  the bullet below: there, two transports mean no single frame is authoritative;
  here there is only one and you still cannot observe it.
- **Confirm the causal chain, don't infer it from the code.** Attach a throwaway
  `page.on("response")` / `page.on("websocket")` logger and run the spec once.
  Two of the three chains behind this section's example specs were not what a
  careful reading of the components predicted: the branch list comes from the
  _workspace_-scoped route, not the repository-scoped one, and a plan panel that
  already received `task.plan.created` over WS never fetches on mount at all.
- **When two transports can deliver the same fact, there is no single frame to
  wait for.** Wait on the _data_ precondition instead (assert the plan content
  is rendered before asserting the button that depends on it) rather than
  picking one transport and hoping it wins the race.

Use `predicate` when several requests share a route and you need the one
carrying a specific payload. That is strictly better than route matching,
because an unrelated refetch landing first cannot satisfy it:

```ts
const cancelledDelivered = waitForHttp(page, "GET", COMMENTS_PATH, {
  predicate: async (response) =>
    ((await response.json()) as CommentsBody).comments.some((c) => c.runStatus === "cancelled"),
});
```

Converted examples to copy from: `tests/task/create-task-new-local-repository.spec.ts`
(HTTP), `tests/task/mobile-plan-toolbar-implement.spec.ts` (both WS waits), and
`tests/office/comment-run-status.spec.ts` (HTTP with a body predicate).

### `dwell` — the only sanctioned wall-clock wait

Some delays genuinely cannot be replaced by an event. For those, and **only**
for those, use `dwell(page, ms, category, reason)`:

```ts
await dwell(page, 300, "negative-assertion", "asserting the tooltip never opens");
await dwell(page, 300, "library-timer", "Radix open delay publishes no event");
```

Backend fixtures, the API client's retry loops, docker probing and the office
routing helpers have no `Page` in scope at all. They use the **page-less form**,
same name, one greppable token either way:

```ts
await dwell(500, "poll-interval", "backend health poll; no page exists yet");
```

The two forms are told apart by the type of the first argument, since a `Page`
is never a number. **Pass the page whenever one is in scope** — the wait then
delegates to `page.waitForTimeout` and dies with the page instead of hanging
past it. The page-less form is a plain timer with nothing to cancel it.

Raw `page.waitForTimeout()` and hand-rolled promise sleeps are not sanctioned.
They are indistinguishable, at a glance and to a grep, from someone who could
not find the right event and reached for a number instead. `dwell` is greppable
by name, its category is a closed `DwellCategory` union, its reason is mandatory
rather than optional, and the whole population is countable.

> **The category is validated at runtime, not only by the type.**
> `apps/web/tsconfig.json` excludes `e2e`, and Playwright and vitest both strip
> types without checking them, so **nothing in CI typechecks a spec file**. The
> union gives you editor-time safety and self-documentation; the runtime check
> is what actually stops a typo'd category from silently escaping the closed
> set. Keep that in mind more broadly: a type error in `e2e/**` will not fail
> any gate, so lean on tests for anything load-bearing here.

| Category             | What it means                                                                                                                                                                                               |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `negative-assertion` | The assertion is that something **never** happens. There is no event for a non-event, so the only way to give the regression room to occur is to outlast the window in which it would. Permanent, not debt. |
| `product-timer`      | A `setTimeout` or debounce in our own code that publishes nothing observable. Fixable in principle: make it publish.                                                                                        |
| `library-timer`      | A third-party timer we do not control — a Radix open delay, dnd-kit sensor arming that needs React to commit a pointerdown first.                                                                           |
| `clock-separation`   | Forcing two writes apart so their timestamps or ordering stay distinguishable. Not waiting for a timer at all.                                                                                              |
| `poll-interval`      | Waiting out a polling loop. Usually the best candidate for conversion to `waitForHttp` on the request the poll makes.                                                                                       |
| `browser-chrome`     | Browser-level chrome the page cannot observe: native dialogs, focus transitions, print.                                                                                                                     |
| `unverified`         | Pre-existing spacing that could not be tied to any timer. Debt, flagged honestly rather than dressed up as intent.                                                                                          |

**Choosing between them.** Several can look applicable at once, so categorize by
_what makes the delay unavoidable_, first match wins:

1. Is the assertion that something **never** happens? → `negative-assertion`.
   You always know this from the test itself, and it outranks whatever timer
   happens to sit nearby.
2. Otherwise you are waiting out a timer. Can you **name** it? → the matching
   one of `product-timer`, `library-timer`, `clock-separation`, `poll-interval`,
   `browser-chrome`.
3. Cannot name it? → `unverified`. Do not guess a plausible-looking timer; an
   honest debt marker is worth more than a confident wrong label.

`unverified` is a **debt marker to be driven down, not a resting place** — it is
the one category that should trend toward zero. `negative-assertion` is the
opposite: it is permanent and legitimate, and a PR that "fixes" one by deleting
the wait has removed the regression's room to happen.

The `reason` must say **why no event exists**, not what the code is doing.
"Radix opens after 300ms and publishes nothing" is a reason; "wait for the
tooltip" is not — that is a `waitForHttp` or `watchWs` wait you have not found
yet. Reaching for `dwell` to avoid looking is the misuse this helper exists to
make visible, and an empty reason throws rather than passing silently.

`dwell` takes no options and has no defaults, on purpose. All of its value is in
the name, the closed category set, and the required reason; keep it that way.

### `injectLatency` — slowing a mocked response on purpose

A sleep inside a `page.route()` handler is not a wait. It slows the _system
under test_ so a pending or loading state becomes observable, and shortening or
removing it destroys the scenario:

```ts
await page.route("**/runs?*", async (route) => {
  await injectLatency(800, "make the in-flight spinner observable");
  await route.continue();
});
```

**This is a sibling of `dwell`, not a `dwell` category**, for two reasons:

- `dwell`'s `reason` is contractually an answer to "why can I not wait for an
  event here?". A latency-injection site has no such answer, so folding it in
  would mean weakening that contract for all seven categories to accommodate the
  one case that does not fit.
- Every `dwell` category is a compromise, from "permanent" to "fixable in
  principle". This one is correct by construction and must **never** be
  converted to an event wait.

Keeping them apart also keeps the numbers honest: counting fixture configuration
as sleep debt would inflate the population a ratchet is trying to drive down.

A ratchet banning raw sleeps needs to allow **both** tokens, `dwell(` and
`injectLatency(`. Do not try to exempt route handlers by scope detection
instead — a proximity heuristic misfires, and a wrong exemption silently
unguards real sleeps.

### How this is enforced

**The sanctioned forms are only sanctioned when they are actually imported.**
`dwell` and `injectLatency` must resolve to a binding from
`e2e/helpers/causal-waits`; a call to an unimported (or differently imported)
identifier of that name is reported like a raw sleep. It is not pedantry: the
repo turns `no-undef` off, nothing typechecks `e2e/`, and an import that
silently fails to apply leaves a call site that lints clean and throws
`dwell is not defined` at runtime, inside whichever retry path only executes on
a loaded shard. That has already happened once.

Two checks, scoped differently. They were scoped differently out of necessity —
~153 raw sleeps predated them, and `pnpm lint` is `eslint --max-warnings 0`, so a
repo-wide rule at _any_ severity would have broken every unrelated PR until the
conversion finished. The conversion has finished, so both now cover the tree.

**1. The eslint rule** (`eslint-rules/no-unsanctioned-sleep.mjs`) is an **error**
across all of `e2e/` via `e2eSleepGuardFiles`, so `pnpm lint` fails on a new
sleep. It began as an allowlist of seven directories measured at zero and
**graduated** once `pnpm run lint:e2e-sleeps e2e` reported zero across the tree.

The guard **only ever widens**. **Never narrow it to make a build pass**: a
narrowing means a sleep was added and the guard deleted instead of the sleep.
`scripts/lib/e2e-sleep-wiring.test.ts` asserts coverage through ESLint's own
config resolution rather than by grepping the config text, so it fails on a
narrowing however the globs are rewritten — and it fails if the CI step or the
pre-commit hook disappears, because a gate nobody calls reports a clean tree
forever.

**2. The new-code ratchet** (`scripts/check-new-e2e-sleeps.mjs`) runs in CI and
pre-commit and judges the **change**, not the file:

- a file the change **added** must be clean outright;
- a file the change **modified** is judged only on the lines it touched.

So editing a line next to somebody else's `waitForTimeout` never becomes your
problem, and there is no migration treadmill. Same model as
`golangci-lint --new-from-rev` and the i18n ratchet. Now that the rule covers the
tree this is the second line of defence rather than the only one, and it is still
worth keeping: it catches a sleep added under any path a future `ignores` entry
carves out, and it attributes a finding to the line the change added rather than
to the file it happens to live in.

Two commands:

```bash
pnpm run e2e:waits              # debt report: raw sleeps, dwell by category
pnpm run lint:e2e-sleeps <path> # preview the rule on a path not yet guarded
```

`e2e:waits` reports three numbers that must not be added together. Raw sleeps are
what the conversion drives to zero. **Dwell debt excludes `negative-assertion`,
which is permanent** — a test asserting something never happens has no event to
wait for, and deleting its wait removes the window the regression needs in order
to appear. `injectLatency` is counted apart from both, so deliberate fixture
configuration cannot inflate a number that is supposed to be shrinking. Inside
the debt, `unverified` is the sub-total to attack first.

**What the rule does not flag, and why.** It is an AST rule rather than a grep
because `e2e/` holds ~700 `test.setTimeout(60_000)` calls — Playwright's per-test
timeout setter, unrelated to sleeping. It also leaves alone two shapes that look
almost identical to a sleep:

- a **race guard**, where the timer is one of several resolution paths
  (`socket.onopen = …; setTimeout(() => resolve(false), 3000)`);
- a **cancellable timer**, where the handle is kept for a later `clearTimeout`.
  A sleep never keeps the handle.

The same reasoning leaves `requestAnimationFrame(() => setTimeout(resolve, 0))`
alone: that promise resolves on the **frame**, and the `setTimeout(…, 0)` only
hops out of the rAF callback so a measurement reflects painted geometry. It is
not a duration wait. This falls out of the rule's shape rather than from a
carve-out — a blanket "any `setTimeout(…, 0)` is fine" exemption would have been
a loophole.

## Verifying a converted wait

Replacing a sleep with a causal wait is easy to do wrongly in a way that still
passes. These four checks are ordered by how often they actually catch
something.

### 1. Verify against observed traffic, never a name that looks right

Reading the components and picking the action that sounds correct is the single
most common way a conversion goes wrong. Attach a throwaway logger, run the spec
once, and read what actually arrived:

```ts
page.on("response", (r) => console.log(r.request().method(), new URL(r.url()).pathname));
page.on("websocket", (ws) =>
  ws.on("framereceived", (f) => console.log(String(f.payload).slice(0, 200))),
);
```

Three conversions in this suite were wrong despite careful code-reading: a spec
named after `kanban.update` whose path only ever delivers `task.updated`; a
branch list fetched on the workspace-scoped route rather than the
repository-scoped one the client's shape implies; and a `task.plan.get` that
never fires on first panel open at all. Each looked right in the source.

### 2. Rule out the silent burn

A wait that resolves on timeout instead of throwing converts a hard failure into
a slow pass — the test still goes green, having asserted nothing about timing.
Every armed wait must be awaited, and must reject rather than resolve when it
expires (the primitives in `helpers/causal-waits.ts` do).

Then compare **runtime against the budget**. A spec carrying two 15s waits that
finishes in 6.3s cannot be burning either of them; one that finishes in 30.1s is
burning both. One fixed conversion here went from a 15s burn to 6.8s, and that
delta is what exposed it — not any assertion.

### 3. Run it enough times to mean something

```sh
pnpm run build:e2e                       # specs run against the prebuilt dist
pnpm e2e:raw tests/<area>/<spec>.spec.ts --repeat-each=10
```

Read the **spread**, not the pass count. `1.4s-11.4s` across ten runs with zero
failures is evidence the wait absorbs load; a single green 1.4s run is evidence
of nothing. A component edit is invisible until `build:e2e` re-runs, so a spec
that "passes after the fix" without a rebuild has told you nothing.

### 4. Mutate what you rely on

Break the thing the test depends on, confirm the intended test fails, restore,
confirm the tree is byte-identical. Assert the expected number of tests was
**collected and executed** — a mutant that fails to compile makes the runner
report zero collected, which at a glance is indistinguishable from a clean run.

### Two traps

**Wrong Playwright project.** `mobile-*.spec.ts` exists only under
`mobile-chrome`, `tests/auth/**` under `auth`, `office-routing-*` under
`routing`, and `tests/{docker,ssh,kubernetes}/**` under `containers`. Selecting one under
`chromium` matches nothing, prints `No tests found`, and **exits non-zero** — so
the failure is real. What hides it is the idiom: `playwright test … | tail`
reports `tail`'s exit status, not Playwright's. **Never pipe a gate.** Derive the
expected test count before the run and compare it to Playwright's first line;
checking afterwards is a habit, deriving first is a check.

**Nothing typechecks `e2e/**`.** `apps/web/tsconfig.json`excludes it, there is
no`e2e/tsconfig.json`, and eslint runs no type-aware rules here — a file
containing `const x: number = "string"`passes both`pnpm run typecheck`and`pnpm lint`. Anything load-bearing needs a runtime check or a test. `dwell`
validates its category at runtime for exactly this reason.

### Why this matters

**A sleep is where a test goes to stop asserting.** Converting them has already
found two specs that had quietly stopped testing anything. The clearest was a
test pressing a keybinding that is `UNBOUND_SHORTCUT` by default: the keypress
was a no-op, and the 250ms sleep after it made the test look like it was waiting
for a result it could never receive.

## Adding a new spec

1. Pick a directory under `tests/` (or create one for a new feature).
2. Decide which project it belongs to. Anything that needs Docker → `tests/docker/`, `tests/ssh/`, or `tests/kubernetes/` (lands in `containers`). Auth-isolated specs belong in `tests/auth/` and need `--project=auth`; provider-mutating Office routing specs use `routing`. Anything mobile-specific → name it `mobile-*.spec.ts`. Otherwise it joins `chromium` automatically.
3. Import the right test base:
   - `import { test, expect } from "../../fixtures/test-base";` for normal tests.
   - `import { test, expect } from "../../fixtures/docker-test-base";` for Docker executor tests.
   - `import { test, expect } from "../../fixtures/ssh-test-base";` for SSH executor tests.
   - `import { test, expect } from "../../fixtures/kubernetes-test-base";` for Kind-backed Kubernetes executor tests.
4. Use `getByTestId` for selectors. If the surface you're testing lacks stable testids, add them — drift-prone CSS / text selectors are not worth the maintenance cost.
5. Wait on causal signals, not timeout budgets — see [Waiting](#waiting-name-the-cause-dont-budget-for-the-effect). Reach for `{ timeout: N }` only when you can say what the number is for.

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
`containers` suite. First build and verify the [full worker recipe](../../../k8s/worker-images/full/README.md)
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
