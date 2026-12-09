---
title: "CLI"
description: "Install, start, and operate Kandev from the command line."
---

# Kandev CLI

The packaged `kandev` executable is a single native Go binary with the compiled web frontend embedded. It starts the backend and serves the web UI, HTTP API, WebSocket API, and MCP endpoint from one listener. Use it for a browser-based installation or a headless/service process. For a packaged system WebView and desktop updates, use the [desktop app](desktop-app.md) instead.

## Quick path

1. Install with Homebrew or npm.
2. Run `kandev` and open the printed URL.
3. Use `--headless` for a server or SSH session.
4. Keep the backend on loopback unless a trusted proxy and authentication protect it.

## Supported release targets

| OS      | Architectures                          | Install channels  |
| ------- | -------------------------------------- | ----------------- |
| macOS   | Apple silicon (`arm64`), Intel (`x64`) | Homebrew, npm/npx |
| Linux   | `arm64`, `x64`                         | Homebrew, npm/npx |
| Windows | `x64`                                  | Scoop, npm/npx    |

The `kandev` binary contains the backend and compiled web application. A
Stable standard runtime contains the host `agentctl` and a manifest for Linux
and macOS remote helpers. Kandev downloads a selected helper when a remote
executor needs it and no verified copy is cached. Full Stable archives and npm
Nightlies contain all remote helpers. These helpers do not serve the web app.

The npm package is a small Node.js shim. It selects an exact, same-version
native runtime package for `process.platform` and `process.arch`, then starts
its `kandev` binary. npm 7 or later is required because the native packages are
platform-specific optional dependencies. Node.js is not needed to serve the
Kandev web application. There is no native Windows ARM64 npm package. Running
the x64 package under Windows emulation is OS-dependent and is not a tested
release target.

## Install

### Homebrew

Homebrew is available on macOS and Linux:

```bash
brew install kdlbs/kandev/kandev
kandev --version
```

### Scoop

Scoop is available on Windows:

```bash
scoop bucket add kandev https://github.com/kdlbs/scoop-kandev
scoop install kandev
kandev --version
```

The bucket installs the native runtime bundle, so Node.js is not required to
install or start Kandev. Node.js is still needed for the agent CLIs Kandev
installs through its own interface.

### npm or npx

Use a global install for a persistent command:

```bash
npm install -g kandev@latest
kandev --version
```

Or run the release selected by npm's `latest` tag without a global install:

```bash
npx -y kandev@latest
```

If an npm policy such as `--omit=optional` prevents optional dependencies from being installed, Kandev cannot find its native runtime.

### Release archive

Every release publishes a runtime archive per platform, named `kandev-<platform>.tar.gz`, where
`<platform>` is one of `linux-x64`, `linux-arm64`, `macos-x64`, `macos-arm64`, or `windows-x64`.
Pick the archive matching the machine, verify it against the `.sha256` published beside it, extract
it, and run the launcher from the extracted tree:

```bash
curl -fsSLO https://github.com/kdlbs/kandev/releases/latest/download/kandev-linux-x64.tar.gz
curl -fsSLO https://github.com/kdlbs/kandev/releases/latest/download/kandev-linux-x64.tar.gz.sha256
shasum -a 256 -c kandev-linux-x64.tar.gz.sha256
tar -xzf kandev-linux-x64.tar.gz
./kandev/bin/kandev --version
```

Verifying the checksum matters more here than with the package managers, which do that themselves.

The default Stable archive is the standard runtime. It contains `kandev`, the host `agentctl`, and
`remote-helpers.json`. A remote task can need an HTTPS download the first time it selects a platform.
The download comes from that Stable release and Kandev checks its SHA-256 digest before use. Allow
outbound HTTPS to `github.com` and `release-assets.githubusercontent.com`; GitHub redirects release
asset downloads to the second host.

For an offline CLI install, add `-full` before the archive extension, as in
`kandev-linux-x64-full.tar.gz`. This archive also contains all four remote helpers. Windows users
can use `kandev-windows-x64-full.zip`. Stable Desktop has no full offline installer or updater.
Containers and npm Nightlies retain all helpers. See the [release size report](https://github.com/kdlbs/kandev/releases/latest/download/runtime-size-report.md)
for the current archive and helper sizes.

The archive extracts to a `kandev/` directory containing `bin/`, and the launcher finds the rest of
the bundle relative to itself. The extracted directory can be moved anywhere; add `kandev/bin` to
`PATH` for a persistent command. Set `KANDEV_BUNDLE_DIR` only to point the launcher at a bundle it
is not part of.

### npm nightly

Stable remains npm's default `latest` tag. To opt into the current prerelease from `main`, install
or run the `nightly` tag explicitly:

```bash
npm install -g kandev@nightly
kandev --version

# One-off launch
npx -y kandev@nightly
```

A nightly version has the form `X.Y.(Z+1)-nightly.sha<12-hex-character SHA prefix>`, based on the latest
stable `X.Y.Z`. The launcher and all five platform runtime packages use that same immutable
version. Nightlies are best-effort daily snapshots. A new one appears only when `main` has changed
since the latest Stable release, so some days may have no new Nightly.

Nightly does not move `latest` and does not publish a Homebrew formula, Desktop updater feed,
container tag, Git tag, or GitHub Release. Use it for prerelease testing, not unattended production
rollout.

## Start and stop

`run` is the default command. These are equivalent:

```bash
kandev
kandev run
```

On a normal start, the launcher:

1. validates the installed runtime bundle;
2. creates the Kandev data directory with owner-only permissions where the platform supports Unix modes;
3. selects backend and `agentctl` ports;
4. starts and supervises the backend;
5. derives one or more `/health` targets from the effective server binds;
6. waits up to 45 seconds for any target to return the launcher's health token (the backend is alive and its socket is bound);
7. waits for `/ready` (the backend has finished startup recovery and can serve real requests); this wait is unbounded by design, since recovery can legitimately take much longer than 45 seconds; and
8. opens the reachable access URL in the default browser.

While `/ready` returns 503, it reports the current startup phase and elapsed
time. The launcher prints phase changes and periodic status, so a long backup,
migration, or recovery can be distinguished from an unreachable backend. These
values describe elapsed work and do not estimate completion.

A measured step also reports its own count. Byte counts use readable units with
factors of 1024, and byte rates add a scaled unit and `/s`, for example
`Database backup: 14.3 GB (1.0 MB/s)`. The startup page in the browser and the
Kandev restart dialog show the same sizes. Values below 1 KB stay whole bytes,
values from 1 KB upward keep one decimal digit, and the scale stops at TB.

The launcher remains in the foreground. Press `Ctrl+C` or terminate it to stop the backend and its managed children cleanly. A force-kill can leave worktree processes or containers running; inspect them before deleting data.

On macOS and Linux, Kandev includes the runtime user's `~/.local/bin` in its
backend and local agent process PATH when that home resolves to a usable absolute
path. Otherwise, the inherited PATH remains unchanged. System services use the
effective service account's home, even if inherited HOME names another user. This applies to regular launches and OS
services, including agent CLIs installed after Kandev starts. Existing PATH
entries take precedence. After installing an agent such as Cursor, its
post-install refresh or a manual rescan can discover it without restarting to
reload shell configuration. The runtime user's home is separate from Kandev's
configured data directory.

Use headless mode for SSH sessions, containers, or an external reverse proxy:

```bash
kandev --headless
# Alias:
kandev --no-browser
```

The URL is still printed. `KANDEV_NO_BROWSER=1` also suppresses browser launch.

## Commands and options

```text
kandev [run] [options]
kandev start [options]
kandev service <action> [service options]
kandev remote <command> [options]
```

| Option                       | Meaning                                                                                                                                             |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <1-65535>`           | Request an exact backend port. `--backend-port` is an alias; `--port=<port>` forms also work.                                                       |
| `--headless`, `--no-browser` | Do not open a browser.                                                                                                                              |
| `--verbose`, `-v`            | Show backend info output.                                                                                                                           |
| `--debug`                    | Record debug output in the backend file and enable diagnostic endpoints and ACP frame logs; stdout remains concise. See the security warning below. |
| `--version`, `-V`            | Print the native runtime version.                                                                                                                   |
| `--json`                     | With `--version` or `-V`, print build identity as JSON.                                                                                            |
| `--help`, `-h`, `help`       | Print help.                                                                                                                                         |

Use `kandev --version --json` to print one JSON object: `version` matches plain
`--version`, `commit` identifies the source revision, and `build_time` is the
build timestamp. An unstamped build uses `dev` for an empty version and
`unknown` for missing commit or build time stamps. This command does not start
Kandev.

These commands and options describe the installed native launcher. Unknown arguments fail with exit status 2. In particular, the npm and Homebrew release entrypoints currently invoke that native launcher, which does **not** support `dev`, `--dev`, `--runtime-version`, `--web-internal-port`, or the removed `--web-port` spelling. The source-checkout development launcher has a separate contract described below.

### Remote commands

`kandev remote` talks to another running Kandev instance through its external
agent API. Remote commands run independently of the local backend and Kandev
home.

```bash
export KANDEV_REMOTE_URL="https://kandev.example.com"
export KANDEV_AGENT_TOKEN="kandev_agent_..."

kandev remote capabilities
kandev remote workspaces list
kandev remote agents list
kandev remote agents list --workspace "$WORKSPACE_ID"
kandev remote task-options --workspace "$WORKSPACE_ID"
kandev remote workflows list --workspace "$WORKSPACE_ID"
kandev remote profiles office list --workspace "$WORKSPACE_ID"
kandev remote tasks list --workspace "$WORKSPACE_ID" --page 1 --page-size 50
kandev remote tasks get --workspace "$WORKSPACE_ID" --id "$TASK_ID"
kandev remote tasks create --workspace "$WORKSPACE_ID" \
  --title "Fix the login redirect" --external-id issue-123 \
  --workflow "$WORKFLOW_ID" --repository "$REPOSITORY_ID" \
  --description-file ./prompt.md
kandev remote sessions list --workspace "$WORKSPACE_ID" --task "$TASK_ID"
kandev remote questions list --workspace "$WORKSPACE_ID"
kandev remote openapi
```

`tasks create` uses `--workflow` for Kanban or `--project` for Office. Use
`--description` or `--description-file` for the body. An explicit Kanban launch
adds `--start-agent --agent-profile ID` and requires the create-and-start token
access level. Manage Kandev tokens use `tasks` for task submission and
mutations, `sessions` for session and question operations, `workspaces` for
workspace and workflow configuration, and `agent_profiles` for global or
Office profiles.
The `configure_execution` and `delete` grants are separate opt-ins.

Workspace and workflow commands support create, read, update, and delete.
Workflow steps support list, create, read, update, delete, and reorder. Task
commands include update, move, transfer, archive, restore, delete preflight,
and delete. Session commands include start, resume, message, receipt, and stop.
Questions support list and respond. Run `kandev remote agents list` to discover
global agents with the `agent_profiles` grant and organization configuration
permission. Add `--workspace ID` to see the agents available for task launch
in that workspace. Global profile commands use
`kandev remote profiles list|create|update|delete --agent ID`. Office profiles
use `kandev remote profiles office list|create|update|delete`. Item updates
and deletion also take `--agent ID --id PROFILE_ID`.

Structured edits and responses use `--body-file PATH` with JSON that matches
the external OpenAPI schema. Explicit `null` values clear nullable fields where
the operation supports clearing them. For task deletion, obtain a current
preview and pass its confirmation ID to `tasks delete`. Use the same transfer
`idempotency_key` to recover an uncertain committed receipt. After a deliberate
native rejection, correct the request and use a fresh key. For session
messages, read the receipt with the same `client_message_id` and session
incarnation after a timeout. `sessions stop` sends `session_incarnation_id` and
`expected_turn_id` to target the active turn the caller observed.

Successful HTTP commands print one JSON result. Failures print a bounded,
credential-free diagnostic to stderr and exit 1. Usage errors exit 2.
`kandev remote openapi` prints the release's OpenAPI YAML offline and needs no
credentials. HTTPS is required except for a numeric loopback HTTP origin.
The CLI never starts a local runtime for a remote command.

Set `CF_ACCESS_CLIENT_ID` and `CF_ACCESS_CLIENT_SECRET` together when the
hostname uses Cloudflare Access service auth. They are sent as
`CF-Access-Client-Id` and `CF-Access-Client-Secret`; `Authorization` remains the
Kandev bearer token. See [External agent access](external-agent-access.md).

<details>
<summary>Source checkout and service commands</summary>

### `dev` and the internal web port are source-checkout options

The native launcher supports hot-reload development with this CLI syntax:

```text
kandev dev [--port <backend-port>] [--web-internal-port <web-port>]
kandev --dev [--port <backend-port>] [--web-internal-port <web-port>]
```

Run its normal setup path from the repository root with `make dev`. To pass the internal-port override directly, invoke the launcher binary:

```bash
make dev WEB_PORT=37430
# or, after `make -C apps/backend build`:
apps/backend/bin/kandev dev --web-internal-port 37430
```

`--web-internal-port` accepts an integer from `1` through `65535`, including the `--web-internal-port=<port>` form. It controls the Vite development server that the Go backend reverse-proxies to; `--port` continues to control the backend URL. The flag is valid only with `dev` or `--dev`. `KANDEV_WEB_PORT` is its environment equivalent in dev mode and is ignored by `run` and `start`. Without either override, the launcher prefers web port `37429` and selects a fallback if that port is unavailable.

The old `--web-port` spelling has been removed, not retained as an alias. The launcher rejects both `--web-port <port>` and `--web-port=<port>` and directs callers to `--web-internal-port`; outside dev mode the release launcher rejects both web-port spellings because it serves embedded web assets and has no separate web process.

### `start` is for a source build

`kandev start` uses the embedded web assets and backend in the executable. It is
a contributor/local-production-build path, not a second installation channel.
From a checkout, run the Make targets to build the correct binary and embedded
web assets:

```bash
make build
make start
```

Development hot reload is also checkout-only:

```bash
make dev
```

`make dev` builds the launcher plus the host `agentctl` and, on hosts other than Linux/amd64, one Linux/amd64 helper. It then invokes the repository's native Go launcher. The `kandev dev` syntax above belongs to that source launcher; installing the npm or Homebrew release does not install it as a second runtime mode.

Source builds compile the frontend with `NODE_ENV=production`, even when the
invoking shell sets `NODE_ENV=development`. This serves production React, which
omits React development warnings and default performance-track
instrumentation. Kandev runtime diagnostics are independent of that choice:
`make start-debug` still enables backend debug file logging, pprof, and ACP
frame logging. Use `make dev` with `NODE_ENV` unset or set to `development` when
you need development React and hot reload.

### OS service commands

The native CLI can install and manage a systemd user/system unit on Linux or a launchd agent/daemon on macOS:

```bash
kandev service install
kandev service status
kandev service logs --follow
kandev service logs --lines 1000
kandev service logs -n 0 --follow
```

Supported actions are `install`, `uninstall`, `start`, `stop`, `restart`, `status`, `logs`, and `config`. Installation accepts `--system`, `--run-as <user>` (only with `--system`), `--port`, `--home-dir`, and `--no-boot-start`. Reinstalling an existing Kandev-managed system service preserves its account unless `--run-as` is supplied explicitly. A first system install from a root login requires `--run-as`, including `--run-as root` when root is intentional. In the current native installer, `--port` is written as `KANDEV_SERVER_PORT`, but the supervising launcher overwrites that value with its own automatic port selection; the option therefore does not reliably pin a service listener today. The service normally prefers `38429` and falls back when it is busy. Windows service installation is not implemented. Managed user services write owner-only install metadata so **Settings > System > Updates** can offer the guarded Apply action; system services and failed guarded updates use the package manager followed by `kandev service install` and `kandev service restart`.

For `service logs`, use `--lines N`, `--lines=N`, or `-n N` to select a decimal count from 0 to 1000000. The default is 200; `-n 0 --follow` follows new output without history. On macOS, the count applies separately to the output and error log files.

On macOS, a user service can opt into non-interactive Bash or Zsh login initialization with `--shell bash`, `--shell zsh`, or an absolute shell path. New installs keep direct startup by default. An existing selection survives reinstall without the flag and supported Apply updates; pass `--shell=none` to reset it. This option is not available for system services. See [Run as a service](run-as-a-service.md#optional-macos-login-initialization) for startup-file behavior and recovery.

</details>

## Database maintenance

`kandev maintenance database` is an offline SQLite retention and compaction
command for the same file the backend uses (`--home-dir`, `database.path`,
`KANDEV_HOME_DIR`, and `KANDEV_DATABASE_PATH` resolve identically to the
normal launcher):

```text
kandev maintenance database [--execute] [--compact] [--json]
    [--keep-plan-revisions <n>] [--candidate-limit <n>] [--home-dir <path>]
```

| Option                      | Meaning                                                                                                                                                    |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--json`                    | Print one machine-readable JSON outcome to stdout. The default remains a read-only dry run.                                                           |
| `--execute`                 | Perform retention deletes. Without it, the command is a read-only dry run (the default).                                                                   |
| `--compact`                 | After retention deletes commit, additionally stage a compacted copy and atomically replace the live database. Only takes effect together with `--execute`. |
| `--keep-plan-revisions <n>` | Additionally protect the `n` most recent non-HEAD plan revisions per task (default `0`).                                                                   |
| `--candidate-limit <n>`     | Cap legacy categories and bounded delivery samples. Delivery defaults to at most 200 candidates per batch.                                                                        |
| `--home-dir <path>`         | Kandev home directory override (default: `$KANDEV_HOME_DIR` or `~/.kandev`).                                                                               |
| `--help`, `-h`              | Print command help.                                                                                                                                        |

**Dry run (default).** Without `--execute`, the command never acquires a
lock, takes a backup, or changes anything; it is always safe to run
alongside a live `kandev` process. It reports a row count and estimated
byte size for each retention category: duplicate git snapshots (content-
identical repository-state polls for the same session), obsolete plan
revisions (superseded, non-HEAD plan history beyond `--keep-plan-revisions`),
and orphaned message payloads (externalized tool output no message still
references). Normal conversation rows, the current plan HEAD, revert
ancestry, and any protected snapshot are never candidates.

Delivery categories include eligible projected payloads, fully settled prompts,
expired event receipts, retired-session evidence, and attributable orphan identities.
Their samples use the same safety predicates as automatic cleanup.
The report marks sample limits and unavailable retention schemas.
A legacy-schema dry run does not migrate the database.
Delivery samples default to at most 200 candidates, even without `--candidate-limit`.
They are not exact database-wide totals.
Retired-session evidence shares the candidate row budget across its sampled tables.

**JSON output.** Use `--json` to read the same bounded report in a script:

```bash
set -o pipefail
kandev maintenance database --json | jq '.report.total_candidate_rows'
```

The output is one JSON object followed by a newline. `mode` is `dry_run` or
`execute`. `report` contains `generated_at` (UTC RFC3339),
`database_size_bytes`, `candidates`, `delivery_retention`,
`total_candidate_rows`, and `total_estimated_bytes`. The three `candidates`
keys are `duplicate_git_snapshots`, `obsolete_plan_revisions`, and
`orphaned_message_payloads`. Each group has integer `rows` and
`estimated_bytes` and boolean `sample_limit_reached`.

`delivery_retention` has boolean `available` and string `unavailable_reason`
(empty when available; otherwise `schema_unavailable` or `format_unsupported`).
When available, its `candidates` contains groups
`projected_delivery_payloads`, `settled_delivery_prompts`,
`retired_delivery_event_receipts`, `retired_delivery_session_evidence`, and
`orphaned_delivery_identities` with the same fields; otherwise `candidates` is
omitted. Totals sum the reported groups, including bounded samples, and are not
necessarily database-wide counts. Estimated bytes are row-content estimates,
not promised disk savings.

An executed outcome adds `execution` with `backup_path`, `partial`, and the
counts `deleted_git_snapshots`, `deleted_plan_revisions`,
`deleted_message_payloads`, `deleted_delivery_event_payloads`,
`deleted_settled_delivery_prompts`, `retired_delivery_event_receipts`,
`purged_retired_delivery_rows`, `delivery_orphan_jobs_scheduled`, and
`delivery_retirement_jobs_completed`. A successful compaction adds
`compaction` with `size_before_bytes`, `size_after_bytes`, and
`rollback_path`; otherwise that section is omitted. All byte sizes are bytes,
counts are integers, and omitted sections are not null. Future fields may be
added; scripts should ignore unknown fields.

`partial` indicates that bounded maintenance work may remain: any candidate
sample limit, pending delivery work, or a delivery execution error can set it.
It is not a general success indicator. Check the exit status: if an error
occurs after work commits, stdout still reports the committed outcome, stderr
reports the failure, and the exit status is 1. A failure before an outcome may leave stdout empty. A failed stdout
write can leave incomplete JSON and also produces a nonzero exit.

**Execute.** `--execute` requires exclusive access to the database: it takes
the same ownership lock a live backend takes at boot, so it refuses to run
while `kandev` is already running against the same home/database. It always
takes and verifies a fresh backup before deleting anything, written to
`<database-dir>/backups/kandev-pre-maintenance-<timestamp>.db`; a failed or
unverified backup aborts before any delete. The three legacy categories use one transaction.
Delivery cleanup uses separate bounded transactions with fresh eligibility checks.
A run can finish partially and reports committed counts plus the backup path.
Pending deletion jobs also produce the partial-progress notice, even when the current job removed few rows.
Repeat the command to continue delivery cleanup.
The configured delivery policy applies to both analysis and execution.
This command remains SQLite-only. PostgreSQL uses automatic cleanup and operator database tools.

**Compaction and rollback.** `--compact` (with `--execute`) stages a
`VACUUM INTO` compacted copy after retention deletes commit, verifies it
with an integrity check, requires enough free disk for the staged copy, and
atomically replaces the live database file. The pre-compaction file is kept
alongside the live database as
`<database-path>.pre-compact-<timestamp>.bak` for manual rollback: stop
`kandev` if it is running, then move that file back over the live database
path. If compaction fails after retention deletes already committed, the
command still reports the completed backup path and deleted-row counts; only
the optional compaction step is aborted.

See [delivery retention operations](operations.md#backend-delivery-retention) for the supported rollback boundary and backup requirements.

### PR-watch and bounded-storage diagnostics

Kandev publishes aggregate operational counters through Go's `/debug/vars`
endpoint when diagnostics are enabled with `--debug`,
`KANDEV_DEBUG_DEV_MODE=true`, or `KANDEV_DEBUG_PPROF_ENABLED=true`. Bind the
backend to loopback while diagnostics are enabled and treat the complete
response as sensitive process data. The counters below never use task,
workspace, repository, branch, session, or execution identifiers as labels.

| Metric                                              | Meaning                                                                                                                   |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `github_pr_watch_active`                            | Canonical watches eligible for polling in the latest poll census.                                                         |
| `github_pr_watch_searching`                          | Eligible watches still searching by branch.                                                                               |
| `github_pr_watch_duplicates`                         | Rows that violate the canonical searching or discovered identity in the latest census. Expected value: `0`.               |
| `github_pr_watch_orphans`                            | Watches whose task or task/repository relationship is missing. Expected value: `0`.                                       |
| `github_pr_watch_canonical_poll_requests_total`      | Canonical watch targets submitted to GitHub polling, including targets combined into one batch request.                   |
| `task_status_summary_cas_retries_total`              | Projection compare-and-swap losses retried after reloading authoritative state.                                           |
| `task_status_summary_cas_exhaustions_total`          | Projection updates that exhausted the bounded retry policy. Expected steady-state value: no increase.                     |
| `task_status_summary_event_handler_failures_total`   | Status-summary events that returned a handler error.                                                                      |
| `task_message_payload_hydrations_total`              | Explicit payload hydration outcomes, labelled only by `outcome=success` or `outcome=error`.                               |
| `task_message_payload_hydration_latency_ms`          | Cumulative hydration counts in the bounded `10`, `50`, `250`, `1000`, and `+Inf` millisecond buckets, labelled by outcome. |
| `task_message_content_bytes`                          | Logical bytes in message content from the latest complete database-stat scan.                                             |
| `task_message_metadata_bytes`                         | Logical bytes in inline message metadata from the latest complete database-stat scan.                                     |
| `task_message_payload_compressed_bytes`               | Compressed external payload bytes from the latest complete database-stat scan.                                            |
| `task_git_snapshot_bytes`                             | Logical Git snapshot file and metadata bytes from the latest complete database-stat scan.                                  |
| `database_logical_stats_measured_at_unix`              | Unix timestamp of the latest complete logical database-stat scan. Zero means no scan has completed.                       |
| `database_logical_stats_scan_total`                    | Background logical scan outcomes, keyed only by the fixed result category.                                                |
| `database_size_bytes` / `database_wal_size_bytes`     | Database and SQLite WAL bytes from the latest database-stat read. PostgreSQL reports `0` for the SQLite-only WAL gauge.    |
| `message_queue_depth`                                 | Current unreserved prompt queue depth. `-1` means the queue is unavailable or the bounded read failed.                    |
| `agent_active_runtimes`                               | Agent executions currently owned by the lifecycle runtime.                                                                |

`GET /api/v1/system/database` returns live database metadata and the latest
complete logical storage snapshot. Metadata fields include `size_bytes`,
`wal_size_bytes`, `backup_directory`, `schema_version`, and `last_backup_at`.
`message_content_bytes`,
`message_metadata_bytes`, `message_payload_bytes`, and `git_snapshot_bytes` are
null until the first scan completes. `logical_stats_state` reports `pending`,
`ready`, `refreshing`, `stale`, or `unavailable`, and
`logical_stats_measured_at` identifies the snapshot time. A request does not
wait for a logical scan. The backend builds snapshots in bounded batches and
keeps one process-local result for 15 minutes. If a refresh fails, the endpoint
keeps the previous values and their timestamp; a backend restart starts a new
cold scan. `metadata_stale` and `metadata_measured_at` describe freshness of
the live metadata separately. `logical_stats_error` contains a stable error
code when a scan fails. Storage categories use portable logical byte
aggregates, so they remain available when SQLite `dbstat` or PostgreSQL
relation-size facilities are unavailable. Use them for trends and retention
decisions; use filesystem or database-provider metrics for physical quota and
capacity alerts.

`POST /api/v1/system/database/refresh` requests an immediate background retry
and bypasses any remaining automatic retry backoff. It returns `204` without
waiting for the scan, or `503` while persistence is known to be unavailable.

## Ports and network exposure

| Process                            | Preferred port | Automatic behavior                                                                                            |
| ---------------------------------- | -------------: | ------------------------------------------------------------------------------------------------------------- |
| Backend (UI, HTTP, WebSocket, MCP) |        `38429` | If no port was requested and this port cannot bind on loopback, try up to 10 random ports in `10000`-`60000`. |
| Core `agentctl`                    |        `39429` | Uses the same automatic fallback strategy and never shares the backend port.                                  |

There is no separate web-server port in an installed release: the backend serves embedded assets. For the `run`, `start`, and development launcher flows, if `--port`, `KANDEV_BACKEND_PORT`, or `KANDEV_PORT` specifies a port, the launcher checks it before declaring the backend ready, does not substitute another one, and fails startup if the configured listen address cannot bind it. `kandev service install --port` remains the separate installer behavior described above.

The launcher derives readiness targets and the access URL from the effective `server.host` or `server.hosts` values. A specific IP or hostname is probed directly. The standalone default and the IPv4 wildcard both use `127.0.0.1` for the probe. Both keep `http://localhost:<port>` as the access URL to preserve the browser origin. An IPv6 wildcard is probed and accessed through `[::1]`. With multiple binds, the launcher probes all targets concurrently but preserves target priority: a lower-priority success is selected only after higher-priority targets complete without the launcher's health token. It prefers a loopback target for the printed or opened access URL.

When it can enumerate non-loopback interfaces, the launcher also prints `network:` URLs for each unique non-loopback, non-link-local address on the same port, including local-network and Tailscale addresses. IPv6 addresses are shown in brackets. If the effective bind restricts the listener, the launcher only prints matching addresses. These lines are informational and are omitted if interface discovery is unavailable.

The `dev`, `start`, and `run` startup banners also print a `version:` line. Its value matches `kandev --version`; an unstamped local build reports `dev`.

Without an explicit bind, standalone launches accept connections only on
`127.0.0.1`. This also applies to `--headless` and `KANDEV_NO_BROWSER=1`.
Kandev-managed services and the official container still default to `0.0.0.0`.

If your standalone deployment relied on a wildcard bind, set `server.host`,
`server.hosts`, or `KANDEV_SERVER_HOST` before upgrading. Choose an address
reachable by the clients that need access. See [Security and trust](security.md)
before exposing the port or putting Kandev behind a proxy.

## Launcher environment

Flags take precedence over the equivalent port variables. `KANDEV_BACKEND_PORT` takes precedence over `KANDEV_PORT`.

Every CLI launch automatically uses the startup configuration discovery in
[Configuration](configuration.md): `config.yaml` in the working directory,
then `<KANDEV_HOME_DIR>/config.yaml` (or `~/.kandev/config.yaml`), then
`/etc/kandev/config.yaml`. The first existing file is authoritative; Kandev
does not merge candidates, and an unreadable or invalid first file stops the
launch. There is no public `--config` flag. Service launches use the same
discovery and carry the selected file into the managed backend process.

| Variable                   | Default                  | Behavior                                                                                                                                                   |
| -------------------------- | ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KANDEV_BACKEND_PORT`      | unset                    | Backend port when `--port` is absent.                                                                                                                      |
| `KANDEV_PORT`              | unset                    | Compatibility backend-port alias.                                                                                                                          |
| `KANDEV_HOME_DIR`          | `~/.kandev`              | Root for application data, tasks, repositories, logs, and launcher state.                                                                                  |
| `KANDEV_DATABASE_PATH`     | `<home>/data/kandev.db`  | Advanced SQLite path override. System backups use the sibling `backups/` directory. See [Configuration](configuration.md).                                 |
| `KANDEV_LOG_LEVEL`         | `warn` from the launcher | Explicit backend log level; overrides `--verbose` and `--debug` log-level selection.                                                                       |
| `KANDEV_HEALTH_TIMEOUT_MS` | `45000`                  | Positive integer startup-health timeout. Invalid or non-positive values fall back to 45 seconds.                                                           |
| `KANDEV_NO_BROWSER`        | unset                    | The exact value `1` suppresses browser opening.                                                                                                            |
| `KANDEV_BUNDLE_DIR`        | selected by installer    | Advanced packaging override. The npm shim and Homebrew wrapper set this; a bad path is a fatal runtime validation error.                                   |
| `KANDEV_VERSION`           | unset                    | Optional installer-supplied display metadata (the Homebrew wrapper sets it).                                                                               |
| `KANDEV_SHUTDOWN_DEBUG`    | unset                    | The exact value `1` prints launcher process IDs, commands, paths, signals, and graceful/forced shutdown decisions. Use temporarily for shutdown diagnosis. |

The launcher also sets the selected server and `agentctl` ports for the backend. Treat its supervisor socket and manifest under `<home>/supervisor/` as private implementation state, not a control API.

`--debug` sets `KANDEV_DEBUG_AGENT_MESSAGES=true` and
`KANDEV_DEBUG_PPROF_ENABLED=true` without selecting the `dev` profile. The
`make start-debug` launcher also defaults the browser title to `Debug Kandev`;
`make dev` selects the development profile and uses `Dev Kandev`. Debug events
go to `<home>/logs/backend-logs.log`; warn and above still appear on stdout.
ACP logs can contain full prompts, file content, and tool calls, while
diagnostic endpoints expose process details. Use debug mode only on a trusted
machine and remove retained debug logs afterward. [Configuration](configuration.md)
lists locations and retention.

## Data and cleanup

The default persistent root is `~/.kandev` (on Windows, `.kandev` below the user's profile directory). The SQLite database normally resides at `<home>/data/kandev.db`; its snapshots reside at `<home>/data/backups/`. With `KANDEV_DATABASE_PATH`, Kandev uses `backups/` beside the configured database file. Repositories, task worktrees, logs, and encrypted settings also live below the home root.

Runtime program files live in the Homebrew Cellar, the global npm dependency tree, or npm's `_npx` cache. They are not application data. `npm config get cache` and `npm root -g` show the latter two roots.

Uninstalling the package does not remove `<home>`. Before removing that directory, stop Kandev and any service, confirm no task or executor is running, and take a backup. See [Operations](operations.md) for safe database backup and restore procedures.

## Update

The installer owns CLI updates. Update persistent Stable installs with:

```bash
brew upgrade kandev
scoop update kandev
npm install -g kandev@latest
```

Use `npm install -g kandev@nightly` for a persistent npm Nightly install. `npx -y kandev@latest`
and `npx -y kandev@nightly` launch one-off copies from the requested channel; they do not update a
global package. A verified managed npm/npx user service can also select **Nightly** under
**Settings > System > Updates**. Stable is selected by default; Desktop, Homebrew, system-service,
unmanaged, local-checkout, and unknown installs cannot change this setting.

Release packages pin the shim and native runtime packages to the same SemVer. Do not copy only one binary from a different release into a bundle. A service unit contains installation-specific executable and bundle paths; after the package upgrade, reinstall it with the same service flags and restart it as described above.

## Troubleshooting

### No runtime package found

Confirm npm 7 or later, an exact supported OS/architecture pair, and optional-dependency installation:

```bash
npm --version
npm install -g kandev@latest
kandev --version
```

Remove `--omit=optional` from npm configuration for this install. On unsupported targets, use a supported machine or remote environment; do not point `KANDEV_BUNDLE_DIR` at a bundle from another platform.

### A required binary or remote helper is missing

If `kandev` or the host `agentctl` is missing, reinstall the whole package. A Stable standard runtime
does not contain remote helpers. If a remote task cannot get its selected helper, allow outbound
HTTPS to `github.com` and `release-assets.githubusercontent.com`, then retry. For an offline CLI
install, use a `-full` archive or an existing helper-path override. See [Executors](executors.md#stable-remote-helpers).

### The requested port is already in use

Omit the explicit port to allow fallback, or choose a verified free port:

```bash
kandev --port 18080
```

If the failure remains, check both the configured `KANDEV_SERVER_HOST` and local listeners. The launcher's loopback preflight cannot guarantee that a later `0.0.0.0` bind will succeed.

### Startup health check times out

First run with visible logs, then increase the timeout only if startup is genuinely slow:

```bash
kandev --verbose
KANDEV_HEALTH_TIMEOUT_MS=90000 kandev --verbose
```

The launcher prints buffered backend output once when startup fails, followed by a bounded summary. The summary includes the effective bind addresses, every attempted health target and its last safe outcome, the selected configuration file, the effective `server.host` source, the backend log path, one next step, and a link to this troubleshooting guide. It never prints the launcher's health token or sensitive configuration values.

Use the failure class to choose the next action:

| Failure class           | Meaning and recovery                                                                                   |
| ----------------------- | ------------------------------------------------------------------------------------------------------ |
| Early backend exit      | The child stopped before readiness. Read the named backend log for the startup error.                  |
| Unreachable backend     | No target accepted a connection. Check the effective binds, firewall rules, and environment overrides. |
| Unhealthy HTTP response | A target answered with a non-success status. Inspect that status and the backend log.                  |
| Different process       | A selected port answered without the launcher's token. Free the port or choose another backend port.   |

If the backend is still running when readiness expires, the summary says that the launcher stopped it after readiness failed. It does not describe that case as a backend crash. Common underlying causes include an invalid `config.yaml`, a database migration or permission error, an occupied explicit port, or a damaged runtime bundle.

ACP probe closure messages occur after an agent protocol probe and do not cause a launcher `/health` timeout. Likewise, an `X-Forwarded-Host` warning means that a reverse proxy reached a running backend without trusted-proxy configuration; it is not a launcher readiness failure. Configure the immediate proxy peer under `server.trustedProxies` as described in [Configuration](./configuration.md).

### Browser does not open

Open the printed URL manually. Linux requires a working `xdg-open`; WSL often needs manual browser launch. `--headless` and `KANDEV_NO_BROWSER=1` intentionally skip the opener.

### Configuration appears ignored

The public CLI has no `--config` option. Confirm the first existing candidate
in the working-directory, home, and `/etc/kandev/` order, and remember that
environment values override YAML. For predictable installed/service
deployments, verify the active home and database paths printed at startup.
See [Configuration](configuration.md).
