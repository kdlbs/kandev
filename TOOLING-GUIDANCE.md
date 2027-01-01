## Tooling

- Run pnpm from `apps/`. Run web-only scripts from `apps/web/`, or use `pnpm --filter @kandev/web`.
- Backend: `make -C apps/backend test` or `build`. For local Go lint, run `bash scripts/lint-go-changed <changed-go-files>` from the repo root. Full lint is `make -C apps/backend lint`.
- Launcher: `dev`, `start`, `run`, and `service` use the Go binary `apps/backend/bin/kandev`. `make dev` runs `bin/kandev-launcher`.
- CLI: `apps/cli` contains the npm shim. Run its tests with `node --test`.
- Web: use `pnpm --filter @kandev/web dev`, `build:vite`, or `lint`. Run `pnpm run typecheck` from `apps/web`.
- Desktop: use `pnpm --filter @kandev/desktop build` or `e2e` from `apps/`. Run Rust tests from `apps/desktop/src-tauri`.
- E2E: run `pnpm e2e:run` or guarded `pnpm e2e:raw` from `apps/web`. Do not override worker limits or overlap full suites. The `containers` project requires `KANDEV_E2E_CONTAINERS=1` and a Docker daemon. See `apps/web/e2e/README.md`.
- Repository: `https://github.com/kdlbs/kandev`. Container image: `ghcr.io/kdlbs/kandev`.

### Temporary files

Put test runs, logs, screenshots, build copies and experiments in
`$KANDEV_TASK_ARTIFACTS_DIR/runs/` when it is set, otherwise in
`~/.cache/kdev-control/runs/`. Kandev removes the task folder on archive and
delete, so put anything worth keeping in the pull request or repository. Use
one folder per run. When the run ends, pass or fail, delete its builds, working
copies and test instances, and keep logs and screenshots.

### Worktrees

A fresh worktree does not share `apps/node_modules/`. Run `pnpm install --frozen-lockfile` from `apps/` before pnpm commands or commits. Missing dependencies also break the commit hook.

### Isolating Git checks

Run candidate merge checks from a real checkout. In Kandev, create any linked
worktree inside the task workspace and register it with the task. If that is
unavailable, use a disposable repository with its own Git metadata or stop.
Never pass a live `GIT_DIR` with a temporary `GIT_WORK_TREE` to tests. Even
`git init` in another directory can rewrite the shared `core.worktree`.

Clear inherited repository overrides in the child running the checks. For
Python test repositories use `git_fixture_env()` from `scripts/git_fixture.py`
for both Git commands and the tools they launch. Keep real hook inputs intact.
Before setup and after cleanup, compare `git rev-parse --show-toplevel`,
`git config --local --get core.worktree` (usually unset) and `git status --short`
in the original checkout without temporary overrides. Stop and report unexpected
changes before attempting repairs.

### Go build caches

Build/test targets use `-trimpath` so identical packages can reuse cached artifacts across worktrees. Local selected-package lint runs `bash scripts/lint-go-changed <changed-go-files>`.

`scripts/lint-go-changed` resolves the effective `GOFLAGS` inside `apps/backend`. When the process environment defines `GOFLAGS`, including an empty value, those flags win; otherwise it reads `go env GOFLAGS`. It preserves quoted tokens using Go's quoted-split rules, appends `-trimpath` only when no trimpath token is present (including explicit `-trimpath=false`), and appends `-p=$GOMAXPROCS` only when no package-limit token is present. It fails visibly when `go env` cannot be read. `GOMEMLIMIT` defaults to `3GiB` and `GOMAXPROCS` defaults to the online CPU count, up to `8`.

For diagnostics that need to compare export variants, use the opt-in `python3 scripts/go-cache-variants.py` helper. It warns that `go list -export` can compile, compares two authorized worktrees with matched toolchain, tags, architecture, race mode, source digests and flags, deduplicates export files by identity, and reports package import names, variant counts, artifact bytes and hashed build IDs without paths, flags or environment values. Pass one package at a time or use `--serial` to bound export work. The helper reads the shared Go build cache and never clears it.

On Linux with a user systemd manager and unified cgroups, run a repository Go command with an opt-in private `GOTMPDIR` via `python3 scripts/go-scratch.py -- <command>`. The helper creates an owner-only scratch root under a transient user scope, preserves `GOCACHE`, stdin, output and child exit status, and releases completed scratch once its scope terminates. On later managed invocations it checks up to 100 earlier owned records oldest first and reclaims records at least 24 hours old only after proven scope termination or a different boot on the same host. An existing `GOTMPDIR` is passed through without management and skips that recovery check. Unregistered directories, shared temporary roots, active scopes and ambiguous records are never removed.

When an experiment replaces `HOME`, set `GOCACHE` explicitly to a shared build cache unless cache isolation is part of the experiment. Resolve the shared path with `go env GOCACHE` before replacing `HOME`; changing `HOME` also changes Go's default cache location. Reuse the path instead of copying the cache into each experiment.

If an experiment needs a private cache, give it an owner and a disk budget. Record `du -sh` usage after major build/test stages and stop further builds when the budget is exceeded. Preserve results separately, then remove only the experiment-owned cache after all its Go processes exit. Go's age-based trimming runs through Go commands and does not provide a byte limit or background cleanup for abandoned caches.

For the opt-in Go build diagnostics baseline, run `python3 scripts/go-build-diagnostics.py --revision HEAD --samples 1 --disk-budget-gib 12` from the repository root. The driver checks `scripts/verify.py go_locks`, load, peer build activity and free-space headroom before admission and again at safe boundaries before expensive launches; it stops on contention or failed commands instead of continuing. It snapshots the named revision into owner-only scratch, uses explicit private `GOCACHE`, `GOTMPDIR`, output and observer directories, disables network fetches, and enforces both the private scratch budget and free-space headroom during subprocesses and between stages, comparing the remaining budget against the actual scratch filesystem without double-counting consumed scratch while keeping the reserve and load/lock gates. It confirms owned process-group exit, stops residual owned children, retains uncertain scratch and partial observations outside scratch, and removes only verified owned scratch. Raw traces, logs, relative patches and partial evidence stay in the private run directory under `${XDG_CACHE_HOME:-~/.cache}/kandev/go-build-diagnostics`. By default the sanitized report is written to an owned file inside that private run; pass `--output PATH` for an explicit publication, and `--overwrite-output` only when intentionally replacing an existing regular file that remains unchanged during the run. Pass `--sentinel PATH` to assert a shared cache file remains unchanged; an absent sentinel is reported as unknown rather than proven. The tool is on demand only and does not optimize builds, edit workflows or create CI jobs.

On macOS, Make test targets use `scripts/test-go-darwin.sh` to provide an
owner-only physical temporary directory under `/private/tmp` and remove
inherited `KANDEV_*` and `npm_config_*` settings. Test opt-ins such as
`KANDEV_TEST_*`, `KANDEV_E2E_*`, `KANDEV_DEBUG_AGENT_MESSAGES` and
`KANDEV_DEBUG_LOG_DIR` are kept; the script lists them all. Add new opt-in
names there. Direct Go test commands need the same setup; from `apps/backend`, run:

```bash
bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=2m ./internal/agent/hostutility -run '^TestManagedRuntimeProbeRecoveryPreservesSharedTree$'
```
