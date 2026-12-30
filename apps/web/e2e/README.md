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

## Topic guides

Read only the guide that matches the task.

- [Waiting](docs/waiting.md): read before adding or changing any wait, `dwell`
  or `injectLatency` call.
- [Containers and Kubernetes](docs/containers.md): the Docker-backed projects and
  remote executor fixtures.
- [CI](docs/ci.md): sharding, flake rate, CI jobs and release upgrade rehearsal.
- [Source coverage](docs/coverage.md): coverage observations.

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

## Adding a new spec

1. Pick a directory under `tests/` (or create one for a new feature).
2. Decide which project it belongs to. Anything that needs Docker → `tests/docker/`, `tests/ssh/`, or `tests/kubernetes/` (lands in `containers`). Auth-isolated specs belong in `tests/auth/` and need `--project=auth`; provider-mutating Office routing specs use `routing`. Anything mobile-specific → name it `mobile-*.spec.ts`. Otherwise it joins `chromium` automatically.
3. Import the right test base:
   - `import { test, expect } from "../../fixtures/test-base";` for normal tests.
   - `import { test, expect } from "../../fixtures/docker-test-base";` for Docker executor tests.
   - `import { test, expect } from "../../fixtures/ssh-test-base";` for SSH executor tests.
   - `import { test, expect } from "../../fixtures/kubernetes-test-base";` for Kind-backed Kubernetes executor tests.
4. Use `getByTestId` for selectors. If the surface you're testing lacks stable testids, add them — drift-prone CSS / text selectors are not worth the maintenance cost.
5. Wait on causal signals, not timeout budgets — see [Waiting](docs/waiting.md). Reach for `{ timeout: N }` only when you can say what the number is for.
