---
title: "Configuration"
description: "Configure Kandev workspaces, runtimes, settings, and environment behavior."
---

# Configuration

Kandev has three distinct configuration surfaces:

- backend startup configuration: defaults, `config.yaml`, then environment variables;
- persistent product settings edited in the web UI and stored in the database; and
- executor, agent, repository, and workflow profiles stored through their own Settings pages.

This page is the startup-configuration reference. Executor-specific fields are covered in [Executors](executors.md), and deployment examples are in [Docker](docker.md), [Kubernetes](k8s.md), and [Run as a service](run-as-a-service.md).

## Quick path

1. Use the built-in profile defaults for a first run.
2. Add `config.yaml` only for stable operator-wide settings.
3. Use environment variables for deployment-specific overrides and secrets.
4. Use the web UI for persistent product settings, agents, executors, and workflows.

![Configuration precedence showing embedded defaults, the first existing config.yaml, environment variables, and separate persistent web settings.](../screenshots/configuration.svg)

[Open full-size SVG diagram][configuration-diagram]

[configuration-diagram]: ../../docs/screenshots/configuration.svg

Startup sources are read once and later sources override earlier ones. Web settings are stored separately and do not join the YAML and environment-variable precedence chain.

Persistent web preferences are stored separately from startup configuration. **Settings > Preferences > Task behavior > Conversation > Message time** controls whether transcript timestamps use relative, absolute short, or absolute long labels. The other form remains available on hover or by tapping the timestamp. This is a per-user preference stored in the database, not a `config.yaml` key or environment variable.

## Startup progress and restored conversations

Kandev finishes database initialization and local housekeeping before activating
background schedulers, integrations, and conversation restoration. While startup
is in progress, the browser startup page and restart dialog show the current
operation, its elapsed time, and recent startup timings. Incomplete timing records
are marked explicitly. The total startup time stops at readiness.

Remote executors that cannot be reached remain pending for that session while
Kandev becomes ready. Restoring independent conversations uses up to two slots;
the visible selected conversation gets priority for the next available slot.
Restoration keeps the original conversation and does not send an instruction or
release queued messages. An interrupted instruction can retain an unknown outcome.

The launcher also reports startup progress. `/ready` includes an optional bounded
`startup.completed_steps` history for the current backend process. It contains
step identifiers, labels, elapsed milliseconds, activation sequence numbers, and
completion flags. History resets on the next backend start.

## Load order and lifecycle

At backend startup, later sources override earlier ones:

1. embedded production-profile values and built-in defaults;
2. the first existing `config.yaml`; and
3. environment variables.

The public launcher has no `--config` option. It searches for exactly these
files, in order:

1. `config.yaml` in the process working directory;
2. `<KANDEV_HOME_DIR>/config.yaml`, or `~/.kandev/config.yaml` when
   `KANDEV_HOME_DIR` is unset; and
3. `/etc/kandev/config.yaml`.

Kandev uses only the first existing candidate. It does not merge files. A
missing candidate is skipped, but an unreadable, malformed, or invalid first
candidate stops startup and names that file. A home configuration file cannot
set `homeDir`, because it cannot relocate the directory that selected it.

Configuration is read at process start; there is no file watcher. Restart Kandev after changing YAML or environment variables. The CLI, desktop shell, service manager, Docker, or Kubernetes may set environment variables on the backend, so those values can override a file unexpectedly. Use the process/service/container environment as the final source of truth.

## Environment-variable naming

Viper maps a nested YAML key by replacing `.` with `_`, adding `KANDEV_`, and uppercasing. It does **not** split camelCase words. For example:

```text
database.dbName       -> KANDEV_DATABASE_DBNAME
repoClone.basePath    -> KANDEV_REPOCLONE_BASEPATH
```

Some common camelCase keys have explicit compatibility aliases. Use the documented exact names below; snake_case spellings not listed here are not equivalent.

## Complete backend reference

### Root and server

<details>
<summary>Complete backend startup reference</summary>

| YAML key                | Environment variable                                                | Default     | Current behavior                                                                                                                                                                                                                                                                                                                                                                                   |
| ----------------------- | ------------------------------------------------------------------- | ----------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `homeDir`               | `KANDEV_HOME_DIR`                                                   | `~/.kandev` | Root for data, tasks, worktrees, cloned repositories, sessions, and logs. A leading `~/` expands.                                                                                                                                                                                                                                                                                                  |
| `server.host`           | `KANDEV_SERVER_HOST`                                                | `127.0.0.1` | HTTP listen address. It accepts an address or a comma-separated list. The official container and Kandev-managed services default to `0.0.0.0`.                                                                                                                                                                                                                                                                                  |
| `server.port`           | `KANDEV_SERVER_PORT` (`KANDEV_BACKEND_PORT`, `KANDEV_PORT` aliases) | `38429`     | UI, HTTP API, WebSocket, and MCP port; must be `1`-`65535`. The launcher normally supplies its selected port.                                                                                                                                                                                                                                                                                      |
| `server.readTimeout`    | `KANDEV_SERVER_READTIMEOUT`                                         | `30`        | HTTP read timeout in seconds.                                                                                                                                                                                                                                                                                                                                                                      |
| `server.writeTimeout`   | `KANDEV_SERVER_WRITETIMEOUT`                                        | `30`        | HTTP write timeout in seconds. URL plugin installs get a fresh timeout for the final response after processing; downloads are limited to 60 seconds.                                                                                                                                                                                                                                                                                                                                                                     |
| `server.webInternalUrl` | `KANDEV_WEB_INTERNAL_URL`                                           | empty       | Development reverse-proxy target for a separately running web app. Installed releases normally serve embedded assets.                                                                                                                                                                                                                                                                              |
| `server.webTitlePrefix` | `KANDEV_WEB_TITLE_PREFIX`                                           | empty       | Prefixes the browser tab title as `<prefix> Kandev` (for example `TEST` renders `TEST Kandev`), so several instances stay distinguishable in adjacent tabs. `make dev` defaults to `Dev`; `make start-debug` keeps production defaults, enables diagnostics, and defaults to `Debug`; PR previews use `Preview`. An explicit value overrides these defaults. Empty keeps the plain `Kandev` title. |
| `server.trustedProxies` | `KANDEV_TRUSTED_PROXIES`                                            | empty list  | IP addresses or CIDR ranges for proxies whose forwarded client headers Kandev accepts. See [Trusted proxies](#trusted-proxies-for-x-forwarded-for).                                                                                                                                                                                                                                                |

When `server.host` is unset, `server.hosts` may provide a YAML list of bind
addresses. `KANDEV_SERVER_HOST` overrides both. The launcher uses the resolved
addresses for readiness and for the access URL. The implicit loopback bind
and IPv4 wildcard both keep `http://localhost:<port>` as the access URL. An IPv6
wildcard uses `[::1]` for readiness and access.

For remote access, use a trusted authenticated tunnel or proxy, or isolate
the network at the deployment layer. See [Security and trust](security.md).

### Notifications

| YAML key | Environment variable | Default | Current behavior |
| --- | --- | --- | --- |
| `notifications.webhookAllowPrivateNetworks` | `KANDEV_WEBHOOK_ALLOW_PRIVATE_NETWORKS` | `false` | Allows webhook providers to send to private or local destinations. This setting applies to the backend process. Keep it disabled unless the destination needs it. Restart the backend after a change. |

### Database

| YAML key            | Environment variable       | Default                 | Current behavior                                                          |
| ------------------- | -------------------------- | ----------------------- | ------------------------------------------------------------------------- |
| `database.driver`   | `KANDEV_DATABASE_DRIVER`   | `sqlite`                | `sqlite` or `postgres` (case-normalized).                                 |
| `database.path`     | `KANDEV_DATABASE_PATH`     | `<home>/data/kandev.db` | SQLite database path. Empty resolves to the default.                      |
| `database.host`     | `KANDEV_DATABASE_HOST`     | `localhost`             | PostgreSQL only.                                                          |
| `database.port`     | `KANDEV_DATABASE_PORT`     | `5432`                  | PostgreSQL only; must be `1`-`65535`.                                     |
| `database.user`     | `KANDEV_DATABASE_USER`     | `kandev`                | Required and non-empty for PostgreSQL.                                    |
| `database.password` | `KANDEV_DATABASE_PASSWORD` | empty                   | PostgreSQL password; requirement depends on server authentication policy. |
| `database.dbName`   | `KANDEV_DATABASE_DBNAME`   | `kandev`                | Required and non-empty for PostgreSQL.                                    |
| `database.sslMode`  | `KANDEV_DATABASE_SSLMODE`  | `disable`               | `disable`, `require`, `verify-ca`, or `verify-full`.                      |
| `database.maxConns` | `KANDEV_DATABASE_MAXCONNS` | `25`                    | PostgreSQL maximum pool size.                                             |
| `database.minConns` | `KANDEV_DATABASE_MINCONNS` | `5`                     | PostgreSQL minimum pool size.                                             |
| `database.sqliteReaderConns` | `KANDEV_SQLITE_READER_CONNS` | `8` | SQLite read-only pool size. Startup-only; accepts `1`-`64` and sets both maximum open and idle readers. Invalid values fail startup when SQLite is selected. Ignored for PostgreSQL and does not reject PostgreSQL startup. |

SQLite is the supported default and enables WAL mode. PostgreSQL deployments must provision the database, network policy, TLS trust, backups, and credentials before starting Kandev. Passing the password in an environment variable avoids putting it in YAML but still exposes it to processes/administrators allowed to inspect the environment; use your platform's secret injection controls.

`database.sqliteReaderConns` is a startup override for installations where concurrent interactive reads exhaust the default eight-connection SQLite read pool. It changes only the read-only pool size and requires a restart. It does not change the single-writer connection, database health probing, or PostgreSQL pool sizing. Invalid values reject a SQLite startup; a PostgreSQL selection is not rejected by this SQLite-only setting.

Conversation search uses SQLite FTS5 trigram indexing or PostgreSQL `pg_trgm`.
Kandev attempts to install `pg_trgm` in the `public` schema at startup. If the
application database role cannot install extensions, a database administrator can
run `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;` in the Kandev
database, then restart Kandev. Missing text-index support disables conversation
search while task metadata search remains available. History is indexed after
startup; the index uses additional disk space.

`database.path` is an advanced SQLite file-path override. The **Settings → System → Database** and **Backups** pages use that exact file, its WAL files, and the sibling `backups/` directory. Restore stages `<configured-database-path>.new` and verifies its SQLite integrity. An invalid snapshot fails without replacing current data, interrupting database-backed work, or requiring a restart. After verification succeeds, restore quiesces scheduling and active workers, validates the checkpoint result, closes the SQLite pool, and uses rollback-capable quarantine replacement for the configured file and WAL sidecars. Restart Kandev immediately after a successful restore. When the override is empty, the default path remains `<home>/data/kandev.db` and the backup directory remains `<home>/data/backups/`. Kandev does not move snapshots from another directory automatically. The System restore endpoint is SQLite-only; use PostgreSQL recovery tools for PostgreSQL.

### Default SQLite continuity

When `database.path` is empty, startup checks both `<home>/data/kandev.db` and
the legacy default `<home>/kandev.db` before it opens a writable database. If
only the legacy database exists and is valid, Kandev copies it to the current
default with a validated SQLite snapshot. The legacy database and its `-wal`
and `-shm` files remain available for recovery.

If the current default has no task history but the legacy default has task
history, startup stops and names both paths. Kandev does not modify either
database. Preserve both files, then select the intended database explicitly
with `database.path` or `KANDEV_DATABASE_PATH` before restarting. If both
defaults contain task history, Kandev keeps the current default and does not
merge the databases. An explicit database path bypasses legacy discovery.

One backend owns a Kandev home at a time. When SQLite uses a custom path outside that home, the backend also owns that database path, so separate homes alone do not permit concurrent backends against one SQLite file. Use a separate home and database for an intentional second instance. Ownership is released when the backend exits.

Database-only snapshots also omit `<home>/data/master.key`. This owner-only AES-256 key decrypts stored secrets and signs the default managed Git reissue capabilities through a derived signer. Preserve the matching key with an independently secured home/data backup. If Kandev cannot load a valid 32-byte key at startup, it attempts to generate and save a replacement; the replacement cannot decrypt existing secrets or verify outstanding default capabilities. See [Operations](operations.md).

### Event bus and NATS

| YAML key             | Environment variable        | Default          | Current behavior                                                                           |
| -------------------- | --------------------------- | ---------------- | ------------------------------------------------------------------------------------------ |
| `nats.url`           | `KANDEV_NATS_URL`           | empty            | Empty uses the in-process event bus; otherwise connect to NATS.                            |
| `nats.clusterId`     | `KANDEV_NATS_CLUSTERID`     | `kandev-cluster` | Accepted compatibility field; the current NATS client does not consume it.                 |
| `nats.clientId`      | `KANDEV_NATS_CLIENTID`      | `kandev-client`  | NATS connection name.                                                                      |
| `nats.maxReconnects` | `KANDEV_NATS_MAXRECONNECTS` | `10`             | Reconnect limit; the client uses a two-second reconnect wait and a 5 MiB reconnect buffer. |
| `events.namespace`   | `KANDEV_EVENTS_NAMESPACE`   | derived          | Queue-group namespace. Empty derives a stable, sanitized hash from database identity.      |

An external NATS URL moves event traffic across the configured network and can embed credentials/TLS parameters. Protect it as a secret where applicable, require TLS for untrusted networks, and keep namespaces distinct when deployments share one NATS server. `clusterId` does not provide isolation in the current implementation.

### Docker runtime

Every `docker.*` key configures Kandev **as a Docker client**, driving the daemon it creates task containers on. None of them configures the container Kandev itself runs in. The network a task container is created on is an executor-profile setting, not a global one; see [Executors](executors.md#container-networks). When you run Kandev from the published image, its own network comes from `docker run --network` or your Compose `networks:` block, and the Docker executor is off by default (`KANDEV_DOCKER_ENABLED=false`) until you mount a daemon socket. See [Docker](docker.md).

| YAML key                | Environment variable           | Default                                                                       | Current behavior                                                                                                                       |
| ----------------------- | ------------------------------ | ----------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `docker.enabled`        | `KANDEV_DOCKER_ENABLED`        | `true`                                                                        | Registers the local Docker executor. The client connects lazily, so startup can succeed without a daemon.                              |
| `docker.host`           | `KANDEV_DOCKER_HOST`           | `DOCKER_HOST`, otherwise platform socket                                      | Docker endpoint used by the client. Defaults to `unix:///var/run/docker.sock` on Unix and `npipe:////./pipe/docker_engine` on Windows. |
| `docker.apiVersion`     | `KANDEV_DOCKER_APIVERSION`     | empty                                                                         | Empty uses Docker API negotiation.                                                                                                     |
| `docker.tlsVerify`      | `KANDEV_DOCKER_TLSVERIFY`      | `false`                                                                       | Accepted compatibility field; not wired into the current client.                                                                       |
| `docker.volumeBasePath` | `KANDEV_DOCKER_VOLUMEBASEPATH` | `/var/lib/kandev/volumes` on Unix; `%LOCALAPPDATA%\kandev\volumes` on Windows | Accepted compatibility field; not wired into current executor volume placement.                                                        |

The Docker socket is effectively root-equivalent on many hosts. Do not publish it or assume `docker.tlsVerify` secures a TCP daemon; it currently does not. Configure TLS through a supported Docker endpoint/environment and validate it independently, or keep the daemon local. See [Docker](docker.md) and [Executors](executors.md).

### Core agent service

| YAML key               | Environment variable                              | Default     | Current behavior                                                                                                                                                                                        |
| ---------------------- | ------------------------------------------------- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `agent.standaloneHost` | `KANDEV_AGENT_STANDALONE_HOST`                    | `127.0.0.1` | Host of the core `agentctl` control server. `agentctl` and its per-session servers listen only on this host, so they stay on loopback by default. The literal avoids IPv6 loopback resolution variance. |
| `agent.standalonePort` | `AGENTCTL_PORT` or `KANDEV_AGENT_STANDALONE_PORT` | `39429`     | Preferred control port. The launcher may supply a free fallback.                                                                                                                                        |

The launcher starts `agentctl`, performs a one-time nonce handshake, and supplies the resulting per-launch token internally. Do not persist or proxy its bootstrap/auth state. Agent command, model, environment, permission, and MCP configuration belongs in agent profiles rather than this section.

### Setup and launch timing

| YAML key                        | Environment variable                    | Default | Current behavior                                                                |
| ------------------------------- | --------------------------------------- | ------- | ------------------------------------------------------------------------------- |
| `tasks.preparationTimeout`      | `KANDEV_TASK_PREPARATION_TIMEOUT`       | `10m`   | Positive Go duration for repository setup and executor-profile prepare scripts. |
| `tasks.stallDetectionThreshold` | `KANDEV_TASK_STALL_DETECTION_THRESHOLD` | `2h`    | Positive Go duration for the session reconciliation sweep's stall threshold.    |

`tasks.preparationTimeout` controls how long Kandev allows repository setup and
executor-profile prepare scripts to run. The value uses Go duration syntax,
such as `90s`, `10m`, or `1h`.

Only positive durations are accepted. An unset, invalid, zero, or negative value
uses the `10m` default. Kandev reads this environment variable when the backend
starts, so restart the backend after changing it. The setting applies to Local,
Worktree, Docker, Sprites, and SSH launches.

Runtime launch phases use the configured preparation timeout plus a fixed
five-minute allowance for runtime creation and `agentctl` readiness. With the
default, each launch-phase limit is `15m`. Preparation scripts use a separate
context, so earlier work such as Sprite uploads does not reduce their full
`10m` preparation budget. The environment variable overrides YAML. This is a
startup setting, not a database or Settings value.

`tasks.stallDetectionThreshold` controls the periodic session reconciliation
sweep. When an unarchived task holds an active session with no live execution
behind it and no session events or messages for longer than this threshold,
Kandev emits a `task.stalled` event and logs a warning. After twice the
threshold of silence, the sweep returns each classified interrupted session to
`WAITING_FOR_INPUT` and preserves its conversation for recovery when you open
the task. It abandons only the observed unfinished turn, without reporting a
successful completion or advancing the workflow. Idle waiting sessions are
excluded, and recovery runs only when every active session of the task is
execution-less and past the grace window, so a live execution or idle sibling
blocks recovery for the task rather than being swept along with it.
The value is source-specific: an invalid YAML duration fails configuration
parsing, while a zero or negative YAML duration is rejected at startup with
`tasks.stallDetectionThreshold must be positive`. An invalid or non-positive
environment value falls back to `2h`, and non-positive values from a profile
default are ignored, leaving the `2h` default in effect. The environment
variable overrides YAML, and changes require a backend restart.

### Backend delivery retention

These startup values apply to SQLite and PostgreSQL. Restart the backend after a change.
Invalid durations, zero values, and values outside the ranges stop startup.
Environment values override YAML. These values do not configure the agentctl journal.

| YAML key                               | Environment variable                           | Default   | Range              |
| -------------------------------------- | ---------------------------------------------- | --------- | ------------------ |
| `tasks.deliveryRetention.payloadGrace` | `KANDEV_TASK_DELIVERY_RETENTION_PAYLOAD_GRACE` | `1h`      | `1m` to `720h`     |
| `tasks.deliveryRetention.replayAge`    | `KANDEV_TASK_DELIVERY_RETENTION_REPLAY_AGE`    | `24h`     | `1h` to `720h`     |
| `tasks.deliveryRetention.replayEvents` | `KANDEV_TASK_DELIVERY_RETENTION_REPLAY_EVENTS` | `10000`   | 100 to 100000      |
| `tasks.deliveryRetention.interval`     | `KANDEV_TASK_DELIVERY_RETENTION_INTERVAL`      | `1m`      | `10s` to `1h`      |
| `tasks.deliveryRetention.batchRows`    | `KANDEV_TASK_DELIVERY_RETENTION_BATCH_ROWS`    | `200`     | 1 to 200           |
| `tasks.deliveryRetention.batchBytes`   | `KANDEV_TASK_DELIVERY_RETENTION_BATCH_BYTES`   | `4194304` | 1048576 to 4194304 |

`interval` controls idle rechecks after work is exhausted or maintenance is busy. Productive cleanup continues immediately without inter-batch or inter-pass sleeps.

`batchRows` sets a candidate ceiling. Background event and settled-prompt batches target at most 50 candidates, respecting lower configured ceilings. Other cleanup batches can use the configured ceiling.

If a batch exceeds its SQL deadline, subsequent attempts halve that cleanup phase's candidate ceiling, down to one. Other phases keep their limits. A new worker starts from the configured ceilings. Deadline failures still use retry backoff; this adjustment does not change retention eligibility, byte limits or transaction deadlines.

Automatic cleanup preserves canonical history and unresolved recovery evidence.
Grace controls eligible raw payload removal. Replay age and event count bound recent duplicate receipts.
Safety checks apply at every configured value. Protected data has no forced expiry.
See [delivery retention operations](operations.md#backend-delivery-retention) for backups, rollback, logs, and physical reclamation.

### Capacity and managed-process startup settings

Settings > Task Behavior keeps session capacity disabled by default. Its
automatic-only policy preserves manual-start overrides. Administrators can
explicitly select the all-execution policy and save a total maximum plus
per-grade limits, up to 64 grades; existing admitted work continues while later
launches wait.
A grade maximum of zero pauses new admissions for that grade. Ordinary message
turns use both limits before warm dispatch or a cold resume. Their admitted grade
is retained through the resume.

The same tab can limit the memory that tasks use. See
[Task memory limit](executors.md#task-memory-limit).

Profiles and tasks expose an optional `execution_grade` through their existing
APIs. A nonempty task grade takes precedence over its selected logical profile.
The grade is fixed when the session is admitted. Under all-execution policy,
unconfigured grades and unavailable population information are reported as such
in queue status. The existing `KANDEV_MAX_CONCURRENT_SESSIONS` override retains
automatic-only behavior and locks the Settings editor until removed and restarted.

External automation can add `?observation=true` to
`GET /api/v1/system/session-capacity/settings` to receive a live capacity snapshot.
The response includes the policy, total and grade limits, and observation time.
The `known` field shows whether usage counts are available. When it is `true`,
`in_use` gives the total usage. Under the `all` policy, `grade_in_use` gives usage
by grade when grade data is available. If there are no grade limits, the response
contains `grade_limits: {}`. The observation does not reserve capacity. Without
the query parameter, the settings response stays unchanged.

| YAML key                                   | Environment variable                              | Type and default                  | Current behavior                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| ------------------------------------------ | ------------------------------------------------- | --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `credentials.file`                         | `KANDEV_CREDENTIALS_FILE`                         | path, empty                       | Optional fallback JSON credential file. The file is read lazily and must be restricted to the Kandev service account.                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `limits.ghMaxConcurrent`                   | `KANDEV_GH_MAX_CONCURRENT`                        | positive integer, `8`             | Process-wide `gh` subprocess admission cap.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `limits.gitMaxConcurrent`                  | `KANDEV_GIT_MAX_CONCURRENT`                       | positive integer, `12`            | Process-wide `git` subprocess admission cap.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `limits.lspMaxConnections`                 | `KANDEV_LSP_MAX_CONNECTIONS`                      | positive integer, `8`             | Maximum active and detached task-host language-server leases, which is the shipped default. At capacity, Kandev evicts the least-recently detached lease; if all leases are attached, it rejects the new request.                                                                                                                                                                                                                                                                                              |
| `messageQueue.maxPerSession`               | `KANDEV_QUEUE_MAX_PER_SESSION`                    | integer `>= 0`, `10`              | Per-session pending-message cap. Zero means unlimited. A non-negative YAML or environment value locks capacity in Settings; a negative environment value means unlimited, and invalid environment input falls through to the lower-precedence source.                                                                                                                                                                                                                                                                                      |
| `agentctl.idleTimeout`                     | `KANDEV_ACP_IDLE_TIMEOUT`                         | Go duration, `1h`                 | Idle managed-agent reaping timeout. Zero disables reaping.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `agentctl.idleReaperInterval`              | `KANDEV_ACP_IDLE_REAPER_INTERVAL`                 | Go duration, `1m`                 | Interval between idle-agent scans.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `agentctl.notificationQueueCapacity`       | `KANDEV_ACP_NOTIF_QUEUE`                          | integer `1024`-`131072`, `131072` | ACP inbound notification queue capacity. An out-of-range YAML value fails startup; an invalid or out-of-range environment value uses the built-in default. Independent of this count, encoded notification bytes are bounded to 32 MiB for the SDK receive queue and 32 MiB for the adapter hand-off queue, so one connection can hold about 64 MiB before decoding. At a bound the provider read pauses instead of the heap growing, and one oversized notification is admitted alone.                                                                                                                                                                                                                                                                                                                                                                                 |
| `agentctl.recoveryDeadline`                | `KANDEV_ACP_RECOVERY_DEADLINE`                    | Go duration `1s`-`5m`, `30s`      | Single bound covering one startup's control-server adoption, instance enumeration, and session reconstruction. Unlike the settings above, an invalid or out-of-range environment value **fails startup** rather than falling back to the default.                                                                                                                                                                                                                                                                                          |
| `agentctl.recoveryReadTimeout`             | `KANDEV_ACP_RECOVERY_READ_TIMEOUT`                | Go duration `100ms`-`1h`, `2s`    | Per-attempt timeout for each read of a surviving control server during recovery. An invalid or out-of-range environment value fails startup. The combined budget with `agentctl.recoveryReadRetries` must also fit the lesser of 6s and one fifth of `agentctl.recoveryDeadline`, so values above a few seconds fail startup regardless of the range.                                                                                                                                                                                      |
| `agentctl.recoveryReadRetries`             | `KANDEV_ACP_RECOVERY_READ_RETRIES`                | integer `0`-`10`, `2`             | Retries per recovery read, on top of the first attempt. The resulting budget must not exceed the lesser of 6s and one fifth of `agentctl.recoveryDeadline`, or startup fails. An invalid or out-of-range environment value fails startup.                                                                                                                                                                                                                                                                                                  |
| `agentctl.unownedPeriod`                   | `KANDEV_ACP_UNOWNED_PERIOD`                       | Go duration, `10m`                | How long a standalone control server keeps running with no backend renewing ownership before it shuts itself down. Raised to a one-minute floor, and clamped to half `agentctl.idleTimeout` when that is enabled and shorter; an invalid or negative environment value uses the default.                                                                                                                                                                                                                                                   |
| `agentctl.detachedEventLimit`              | `KANDEV_ACP_DETACHED_EVENT_LIMIT`                 | integer `1`-`10000`, `100`        | Per-instance agent events retained while no backend is attached. An invalid or out-of-range environment value fails startup.                                                                                                                                                                                                                                                                                                                                                                                                               |
| `planning.coalesceWindowMs`                | `KANDEV_PLAN_COALESCE_WINDOW_MS`                  | integer `>= 0`, `300000`          | Same-author plan revision coalescing window in milliseconds.                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `observability.otlpEndpoint`               | `OTEL_EXPORTER_OTLP_ENDPOINT`                     | URL, empty                        | OTLP tracing endpoint. Treat the value and emitted spans as sensitive.                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `executors.sshReachabilityIntervalSeconds` | `KANDEV_EXECUTORS_SSHREACHABILITYINTERVALSECONDS` | integer `>= 0`, `60`              | Interval between background SSH-executor reachability probes, in seconds. `0` disables the poller entirely; a probed executor then keeps its last recorded state rather than going stale. The effective cadence is otherwise clamped to `15`-`3600`: a value from `1` to `14` becomes `15`, and a value above `3600` becomes `3600`, each logged once at startup. Valid environment and YAML values use this clamp. An invalid environment value falls back to `60`; an invalid YAML value fails startup like any other typed catalog key. |
| `office.schedulerTickMs`                   | `KANDEV_OFFICE_SCHEDULER_TICK_MS`                 | positive integer, `5000`          | Office queued/retry run safety-net interval in milliseconds.                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `launcher.webPort`                         | `KANDEV_WEB_PORT`                                 | automatic, `0`                    | Development web-server port. It is used with `dev` and ignored by embedded-asset launches.                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `launcher.healthTimeoutMs`                 | `KANDEV_HEALTH_TIMEOUT_MS`                        | positive integer, `45000`         | Launcher startup-health timeout in milliseconds. Development and E2E profiles use a longer default.                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `launcher.noBrowser`                       | `KANDEV_NO_BROWSER`                               | `false`                           | Suppresses browser opening when true or `1`, depending on launch mode.                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |

These settings are read at startup. Their environment aliases remain
compatible overrides, and a YAML value is not copied into a public process
environment variable. Managed agentctl children receive their resolved subset
through a private process contract.

### Authentication, Office, Plugins, and feature flags

| YAML key                               | Environment variable                              | Default          | Current behavior                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| -------------------------------------- | ------------------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `auth.jwtSecret`                       | `KANDEV_AUTH_JWTSECRET`                           | generated value  | Accepted and validated compatibility configuration; the current main HTTP product path does not use it as an authentication boundary.                                                                                                                                                                                                                                                                                                                                                                  |
| `auth.tokenDuration`                   | `KANDEV_AUTH_TOKENDURATION`                       | `3600`           | Must be positive, but is not consumed by the current main HTTP product path.                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `auth.sessionTTLHours`                 | `KANDEV_AUTH_SESSIONTTLHOURS`                     | `720`            | Compatibility session lifetime setting.                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `auth.cookieName`                      | `KANDEV_AUTH_COOKIE_NAME`                         | empty            | Session cookie base name. Empty (default) means the effective name is derived from the request host: `kandev_session` on a default-port host, `kandev_session_<port>` on a ported host. This isolates multiple instances on one host (see [authentication](authentication.md#multiple-instances-on-one-host)). A non-empty value is used verbatim (never port-suffixed) and disables automatic isolation, so it must be unique per cookie host. Precedence: environment over config file over default. |
| `office.jwtSigningKey`                 | `KANDEV_OFFICE_JWTSIGNINGKEY`                     | random per start | HMAC key for Office agent-runtime JWTs. Set a stable secret when Office tasks must survive restarts.                                                                                                                                                                                                                                                                                                                                                                                                   |
| `githubCredentialBroker.publicBaseUrl` | `KANDEV_GITHUB_CREDENTIAL_BROKER_PUBLIC_BASE_URL` | empty            | Public HTTPS base URL of Kandev, used by remote executors to resolve GitHub credentials and by plugin remote executors to call the Kandev API. Loopback HTTP is allowed for development; plugin remote executors require a non-local HTTPS URL.                                                                                                                                                                                                                                                        |
| `githubCredentialBroker.reissueSigningKey` | `KANDEV_GITHUB_CREDENTIAL_BROKER_REISSUE_SIGNING_KEY` | empty | Sensitive startup-only override for the managed Git reissue signer. By default, Kandev derives the signer from `<home>/data/master.key`. Environment values override YAML. Changing the active signer makes outstanding capabilities unusable; restart the backend after a change. |
| `githubCredentialBroker.disableReissue` | `KANDEV_GITHUB_CREDENTIAL_BROKER_DISABLE_REISSUE` | `false` | Startup-only switch that suspends managed Git capability issuance and exchange. Ordinary lease issuance and resolution continue. Environment values override YAML; restart the backend after a change. |

Runtime feature flags are documented in [Runtime feature toggles](#runtime-feature-toggles); they are profile, environment, and database-backed controls, not canonical YAML settings.

Do not infer security from `auth.jwtSecret`: setting it currently does not turn the local server into an authenticated public service. Office's JWT key has a narrower, active purpose. Store both active secrets and third-party API keys in your deployment secret manager; never commit them in `config.yaml`.

`voice.openAIApiKey` / `KANDEV_VOICE_OPENAI_API_KEY` was removed. Voice Mode is now the
[Voice Mode plugin](https://github.com/kdlbs/kandev-plugin-voice), and its transcription key lives
in that plugin's own settings. Kandev ignores the old key and no longer serves `/api/v1/transcribe`.

### Trusted proxies for X-Forwarded-For

`server.trustedProxies` and its `KANDEV_TRUSTED_PROXIES` override list the
reverse proxies whose forwarded client IP Kandev trusts. YAML uses an array;
the environment form is a comma-separated list of IP addresses or CIDR ranges,
for example `10.0.0.0/8,192.168.0.0/16`. IPv6 addresses and CIDRs are
accepted. When the TCP peer of a request is in the list, the client IP is
read from `X-Forwarded-For` (then `X-Real-IP`); otherwise those headers are
ignored and the TCP peer address is used. The resolved IP feeds the login
session record (Settings > Account > Security) and the login rate-limiter
key.

For one stable reverse proxy, list its immediate TCP peer as an exact IP:

```yaml
server:
  trustedProxies:
    - 10.0.0.5
```

For a controlled proxy network whose address changes, use the narrowest CIDR
that contains the proxy peers:

```yaml
server:
  trustedProxies:
    - 10.0.0.0/28
```

Use the proxy `peer` address named in the warning. Do not list the browser's
client network. A trusted CIDR lets every directly connected host in that
range supply forwarded identity headers, so use an exact IP when the proxy
address is stable and never trust a broad private-network range by default.

Default: unset, meaning no trusted proxies. Forwarded headers are ignored
entirely and the recorded client IP is always the TCP peer. This is the
secure default: gin would otherwise trust every proxy by default, which lets
a directly reachable backend accept a spoofed client IP.

Security implication: only list proxies you control that always overwrite the
forwarded headers. A backend reached directly by a caller whose address
falls inside a listed range can have `X-Forwarded-For` spoofed by that
caller, which also defeats the ClientIP-keyed login rate limiter (login
attempts are limited per IP+email). Callers outside the listed ranges still
fall back to their own peer address.

An entry that is neither a valid IP nor a valid CIDR is rejected at startup
with a warning naming the bad value, and the whole variable is ignored (fail
closed: no partial trust). A trailing or doubled comma is treated the same
way. The backend never crashes on a bad value.

The same list gates `X-Forwarded-Host`, which a proxy sends so the port-scoped
session cookie can be resolved from the browser's original host. A proxy that
sends it while missing from the list logs
`ignoring X-Forwarded-Host from untrusted peer` with the peer address and the
forwarded host. That warning is logged once per distinct peer and host, not per
request, so it names the misconfiguration without flooding the log. Add the
peer it names to `KANDEV_TRUSTED_PROXIES` if it is your reverse proxy.

The value is read once at startup and must reach the backend process. Set the
environment override in the environment of the process that launches kandev,
for example a systemd drop-in for `kandev.service` (`systemctl --user edit
kandev.service`) or the container environment. The supervisor manifest at
`~/.kandev/supervisor/launch.json` is generated by the launcher on every
launch and is not an environment configuration source.

### Web Push

Web Push uses a VAPID contact address and accepts browser push endpoints from
known push services. Use these settings only when you operate the Kandev
backend.

| YAML key | Environment variable | Default | Current behavior |
| --- | --- | --- | --- |
| `notifications.webPushSubject` | `KANDEV_WEBPUSH_SUBJECT` | `mailto:admin@localhost.invalid` | Contact address sent to the push service. Use a `mailto:` or `https:` URL. A plain email address becomes a `mailto:` URL. |
| `notifications.webPushAllowedHosts` | `KANDEV_WEBPUSH_ALLOWED_HOSTS` | empty | Comma-separated DNS suffixes for a self-hosted push service. Kandev also allows the standard Google, Mozilla, Apple, and Windows push hosts. |

Only add a host suffix for a push service that you operate and trust. Users
with accounts can register endpoints under each configured suffix. Do not add
private application hosts or broad domains. This setting controls where the
backend can send push requests.

### Logging

| YAML key         | Environment variable    | Default                                    | Current behavior                                                                                                               |
| ---------------- | ----------------------- | ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------ |
| `logging.level`  | `KANDEV_LOG_LEVEL`      | `info`                                     | File threshold: `debug`, `info`, `warn`, or `error`. `--debug` selects `debug`; normal and `--verbose` launches select `info`. |
| `logging.format` | `KANDEV_LOGGING_FORMAT` | `text`, or `json` in production/Kubernetes | `text` or `json`; `auto` is not accepted.                                                                                      |

Every backend launch writes to `<home>/logs/backend-logs.log` and prints that resolved path at startup. The active file appends across same-day restarts and accepts at most 16 MiB. Before a new entry would exceed that limit, Kandev closes the file as `backend-logs-YYYY-MM-DD-NNNNNN.log` and opens a new active file.

Active and closed backend files use at most 256 MiB in total. Kandev removes the oldest closed segments when needed, so high-volume periods keep the newest evidence instead of stopping file logging. Three UTC days is the maximum file age, not a reserved allocation for each day. The segment size, total budget, and maximum age are fixed and are not configurable. Legacy `backend-logs-YYYY-MM-DD.log` files remain readable during upgrades and count toward the total budget. Files are owner-only (`0600`) on Unix.

Normal launches write info and above to the file and warn and above to stdout. `--debug` writes debug and above to the file while stdout remains warn and above. `--verbose` writes info and above to both. The format default becomes JSON when `KUBERNETES_SERVICE_HOST` is non-empty or `KANDEV_ENV` is exactly `production`/`prod`; otherwise it is text.

Debug output may contain repository paths, subprocess output, prompts, file content, and tool-call data. Treat it as sensitive.

Managed agentctl children use `AGENTCTL_LOG_FORMAT=json` so their stdout
records pass through the backend relay's privacy projection. Approved probe
diagnostics remain in the message; unrelated structured fields are omitted. The
backend overrides an inherited value. `AGENTCTL_LOG_FORMAT` still configures
agentctl processes started independently; it does not change the backend's
`logging.format` setting.

### Repository, worktree, and clone paths

| YAML key                       | Environment variable                  | Default        | Current behavior                                                                                                                                                                                                       |
| ------------------------------ | ------------------------------------- | -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `repositoryDiscovery.roots`    | `KANDEV_REPOSITORYDISCOVERY_ROOTS`    | `[]`           | Roots traversed by automatic repository discovery. Explicitly selected repository paths need not be included. Prefer absolute paths. Array encoding through environment variables is Viper-dependent; YAML is clearer. |
| `repositoryDiscovery.maxDepth` | `KANDEV_REPOSITORYDISCOVERY_MAXDEPTH` | `5`            | Positive directory traversal depth.                                                                                                                                                                                    |
| `worktree.enabled`             | `KANDEV_WORKTREE_ENABLED`             | `true`         | Enables the worktree provider.                                                                                                                                                                                         |
| `worktree.defaultBranch`       | `KANDEV_WORKTREE_DEFAULTBRANCH`       | `main`         | Accepted compatibility field; current task behavior uses each repository's stored/detected default branch instead.                                                                                                     |
| `worktree.cleanupOnRemove`     | `KANDEV_WORKTREE_CLEANUPONREMOVE`     | `true`         | Accepted compatibility field; current lifecycle cleanup is controlled by repository/task operations, not this value.                                                                                                   |
| `worktree.fetchTimeoutSeconds` | `KANDEV_WORKTREE_FETCHTIMEOUTSECONDS` | `60`           | Git fetch timeout during worktree preparation.                                                                                                                                                                         |
| `worktree.pullTimeoutSeconds`  | `KANDEV_WORKTREE_PULLTIMEOUTSECONDS`  | `60`           | Git pull timeout during worktree preparation.                                                                                                                                                                          |
| `repoClone.basePath`           | `KANDEV_REPOCLONE_BASEPATH`           | `<home>/repos` | Base directory for provider-backed clones. A leading `~/` expands.                                                                                                                                                     |

Discovery roots bound automatic filesystem traversal, so scope them narrowly. They do not authorize explicitly selected repository paths: **Add Local Repository** validates and saves the exact accessible Git repository the user chooses without widening automatic scans. Worktrees and clones can contain credentials or generated files ignored by Git; review repository copy-file and setup/cleanup settings before remote execution. See [Git operations](git-operations.md).

The `repositoryDiscovery.roots` setting belongs to the backend process. A
server-launched backend uses these configured roots and, when no configured
root is available, its server user's Home directory. A desktop-launched
backend keeps the configured roots but does not use Home as an implicit
fallback. In Desktop, use **Add Local Repository** to choose one or more
install-wide discovery folders. Those selections are stored in Kandev's
database, not copied into `config.yaml`, and are shared by workspaces in that
desktop installation. See [Desktop app repository discovery](desktop-app.md#repository-discovery-and-macos-access).

The desktop process marker and native picker capability are internal launch
details. A browser can connect to a desktop backend and use the HTTP folder
picker; the browser's picker capability does not change the backend's
discovery policy.

If discovery cannot read a root, repository selectors keep repositories from
successful roots available and retain their normal **Refresh repositories**
action. Failed-root paths stay in structured backend logs and are not shown in
selectors. A denied descendant does not require root reconnection. If a saved
Desktop root itself fails, use **Reconnect** or **Remove**. Kandev does not
create a missing clone directory during recovery.
You can also enter an absolute repository path in **Add Local Repository** and
select **Validate**; this explicit check is independent of discovery roots.

### Debug configuration

| YAML key             | Environment variable         | Default | Current behavior                                                                            |
| -------------------- | ---------------------------- | ------- | ------------------------------------------------------------------------------------------- |
| `debug.devMode`      | `KANDEV_DEBUG_DEV_MODE`      | `false` | Enables diagnostic endpoints and agent-message debug logging.                               |
| `debug.pprofEnabled` | `KANDEV_DEBUG_PPROF_ENABLED` | `false` | Legacy diagnostics switch. It enables pprof behavior but does not select the `dev` profile. |

`KANDEV_DEBUG_DEV_MODE=true` selects the `dev` profile. `make dev` sets that
selector and defaults the browser title to `Dev Kandev`. `make start-debug`
enables pprof and debug logging without selecting the `dev` profile, and
defaults the browser title to `Debug Kandev`. Source startup compiles the
frontend as production React regardless of an inherited `NODE_ENV` value.
Runtime diagnostics do not depend on that build mode, so `make start-debug`
keeps debug logging and pprof while React development warnings and default
performance-track instrumentation stay out of the bundle. Use `make dev` for
development React when `NODE_ENV` is unset or set to `development`. Debug mode
is high risk. It
enables local diagnostic surfaces and implies
`KANDEV_DEBUG_AGENT_MESSAGES=true` and `KANDEV_DEBUG_PPROF_ENABLED=true` when
not explicitly locked by the environment. ACP JSONL frames include complete
prompts, file content, and tool calls. Do not enable it on a shared or
network-exposed backend.

## Minimal examples

For a local-only CLI server with an isolated home:

```bash
KANDEV_SERVER_HOST=127.0.0.1 \
KANDEV_HOME_DIR="$PWD/.kandev-local" \
kandev --headless
```

For a file-based deployment, override only what is needed:

```yaml
homeDir: "/srv/kandev"

server:
  host: "127.0.0.1"
  port: 38429

logging:
  format: "json"

repositoryDiscovery:
  roots:
    - "/srv/repositories"
```

This example changes automatic discovery only. An explicitly selected repository may live outside
`/srv/repositories` if the Kandev process can access and validate it.

A complete shape, including compatibility fields, is:

```yaml
homeDir: ""

server:
  host: "0.0.0.0"
  port: 38429
  readTimeout: 30
  writeTimeout: 30
  trustedProxies: []
  webInternalUrl: ""
  webTitlePrefix: ""

notifications:
  webhookAllowPrivateNetworks: false

database:
  driver: "sqlite"
  path: ""
  host: "localhost"
  port: 5432
  user: "kandev"
  password: ""
  dbName: "kandev"
  sslMode: "disable"
  maxConns: 25
  minConns: 5

nats:
  url: ""
  clusterId: "kandev-cluster" # compatibility-only today
  clientId: "kandev-client"
  maxReconnects: 10

events:
  namespace: ""

docker:
  enabled: true
  host: "unix:///var/run/docker.sock" # use the Windows named pipe on Windows
  apiVersion: ""
  tlsVerify: false # compatibility-only today
  volumeBasePath: "/var/lib/kandev/volumes" # compatibility-only today

agent:
  standaloneHost: "127.0.0.1"
  standalonePort: 39429

tasks:
  preparationTimeout: "10m"
  stallDetectionThreshold: "2h"

credentials:
  file: ""

limits:
  ghMaxConcurrent: 8
  gitMaxConcurrent: 12
  lspMaxConnections: 8

messageQueue:
  maxPerSession: 10

agentctl:
  idleTimeout: "1h"
  idleReaperInterval: "1m"
  notificationQueueCapacity: 131072
  recoveryDeadline: "30s"
  recoveryReadTimeout: "2s"
  recoveryReadRetries: 2
  unownedPeriod: "10m"
  detachedEventLimit: 100

planning:
  coalesceWindowMs: 300000

observability:
  otlpEndpoint: ""

launcher:
  webPort: 0
  healthTimeoutMs: 45000
  noBrowser: false

auth:
  jwtSecret: "" # compatibility-only for the main HTTP product path
  tokenDuration: 3600 # compatibility-only for the main HTTP product path

logging:
  level: "info"
  format: "text"

repositoryDiscovery:
  roots: [] # automatic scan roots; explicit paths need not be included
  maxDepth: 5

worktree:
  enabled: true
  defaultBranch: "main" # compatibility-only today
  cleanupOnRemove: true # compatibility-only today
  fetchTimeoutSeconds: 60
  pullTimeoutSeconds: 60

repoClone:
  basePath: ""

debug:
  devMode: false
  pprofEnabled: false

office:
  jwtSigningKey: ""
  schedulerTickMs: 5000
```

Copying this entire file is unnecessary and can freeze old defaults in a deployment. Keep only deliberate overrides. On Windows, do not copy the Unix Docker host/path literals from this example.

</details>

## Runtime feature toggles

**Settings → System → Installation controls** manages stable installation policy
(Authentication & users, SSH Connection Manager and Canvases).
**Settings → System → Feature Toggles** manages experimental release toggles,
Debug and the Coordinator level:

| Key                              | Environment lock                          | Production default | Effect                                                                                                                                                                                                                                                                                                                                                                                                         |
| -------------------------------- | ----------------------------------------- | ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `features.auth`                  | `KANDEV_FEATURES_AUTH`                    | off                | Supported opt-in authentication, users, per-user workspaces, and team access. Installation controls require direction-specific confirmation before saving an effective change or reset. |
| `features.sshConnectionManager`  | `KANDEV_FEATURES_SSH_CONNECTION_MANAGER`  | on                 | Stable SSH Connection Manager control. Disabling blocks remote SSH launch and recovery after restart while local conversion remains available. |
| `features.canvases`              | `KANDEV_FEATURES_CANVASES`                | on                 | Stable agent-authored isolated web-app canvases control. The application runtime remains experimental; the installation switch is supported and permanent. High risk. |
| `features.multiTenancy`          | `KANDEV_FEATURES_MULTI_TENANCY`           | off                | Experimental organizations above authenticated users. Requires `features.auth`; startup is refused otherwise. Enable Organizations after saving Authentication on; disable Organizations before saving Authentication off. |
| `features.dynamicAgentRouting` | `KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING` | on | Single parent setting for dynamic profiles, candidate ordering and policies, plus shared circuit admission for fixed profiles even when no dynamic profile exists. Shared resource circuits use the 1, 5, 15, and 30 minute, then 1, 2, and 4 hour ladder; a clean turn resets the count and a later provider reset time can extend the wait. It also enables candidate tier controls. The flag ships on in prod, dev, and e2e and requires a restart. Setting it to `false` disables new dynamic execution and fixed-profile circuit charging/resets while retaining saved profiles and circuit history. |
| `features.usageHistory` | `KANDEV_FEATURES_USAGE_HISTORY` | on | Experimental. Retained token and cost history: native admission, preservation, background projection, the Token Usage page, and retained Host APIs. On in `prod`, `dev`, and `e2e`; requires a restart. Disabling stops retained collection, import, projection, Stats token usage, and retained plugin access while keeping existing rows, scope erasure, deletion completion, and native conversation accounting. |
| `features.needsYouInbox`         | `KANDEV_FEATURES_NEEDS_YOU_INBOX`         | off                | Opt-in workspace Inbox for questions, permissions, recovery, failed tasks, unanswered questions and pull requests. |
| `features.agentSurvival`         | `KANDEV_FEATURES_AGENT_SURVIVAL`          | off                | Experimental. Lets the `agentctl` control server and its running agents outlive a backend restart or upgrade, for the `local_pc` and worktree executors only. The restarted backend takes the surviving server over and reconnects to the sessions still running on it. **Unavailable on Windows**, where surviving the backend means giving up the Job Object that guarantees agent processes are cleaned up. |
| `features.workspaceCollaboration` | `KANDEV_FEATURES_WORKSPACE_COLLABORATION` | off | Experimental. Narrows verified conversation callers by workspace and independent read, report, prompt, and control grants, intersecting native permissions. Off in `prod`, `dev`, and `e2e`; restart required. With the flag off, native APIs keep their existing behavior and saved grants are retained. |
| `features.workbench` | `KANDEV_FEATURES_WORKBENCH` | off | Experimental. Adds the Kanban and Office switches to workspace settings, and lets a Home chat build cards for a workspace with Kanban off. Off in `prod`, `dev`, and `e2e`; restart required. With the flag off, saved workspace app choices are ignored and workspaces keep their normal routing (subject to the separate Office flag); saved choices, cards, pages, and card data are kept. |
| `debug.devMode`                  | `KANDEV_DEBUG_DEV_MODE`                   | off                | High-risk diagnostic endpoints and ACP frame logging.                                                                                                                                                                                                                                                                                                                                                          |

The `KANDEV_FEATURES_*` values have no canonical YAML keys. They are selected
from the embedded profile and can be overridden by the environment or the
database-backed controls in this section. Use **Settings → System → Installation
controls** for stable installation policy and **Settings → System → Feature
Toggles** for experimental product changes. Each page saves only its visible
group, never hidden drafts.

UI changes are persisted in the database and require a restart. An explicitly set environment value wins and locks the UI control. Otherwise a database override wins over the embedded profile/default. Resetting a toggle removes its database override.

**Upgrade notice for Navigation and retired controls.** Integrated Control now
follows the running Coordinator level (Proposals or higher) and has no separate
toggle. Coordinator defaults are unchanged; E2E keeps Autonomy. Remove
`KANDEV_FEATURES_INTEGRATED_CONTROL` and old saved
`features.integratedControl` entries; stale writes are rejected and neither old
value changes navigation. Kanban overview remains independent.

**Upgrade notice for Dynamic agent routing.** Dynamic agent routing is enabled
by default in production, development, and E2E. A saved `false` override or
`KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING=false` still disables dynamic admission
and fixed-profile circuit charging after upgrade and restart while retaining
saved profiles and circuit history. Existing fixed profiles and concrete
bindings keep their provider behavior; routing adds shared resource circuits.
On upgrade, legacy Office workspace routing, agent overrides, fallback order,
role tiers, and provider tier mappings are converted once per workspace into
deterministic dynamic profiles, and unbound Office identities are bound to
them. Existing bindings and user-edited profiles are never overwritten. Legacy
Office routing tables and rows remain unchanged but are no longer editable or
served; the former routing endpoints and settings UI are removed.
Unrepresentable settings such as wake-reason tier policy are reported as
migration warnings on the Office dashboard. With Office enabled and dynamic
routing disabled, concrete Office bindings continue to launch and dynamic
Office bindings launch their first enabled candidate without fallback. Turning
routing back on restores dynamic selection and fallback.

**Upgrade notice for Usage history.** Retained usage history is enabled by default in
production, development, and E2E. A saved `false` override or
`KANDEV_FEATURES_USAGE_HISTORY=false` still disables it after upgrade and restart.
On the first enabled boot after upgrade, Kandev resumes bounded background import of
surviving eligible native usage without a toggle cycle, manual data repair, or plugin
reinstall; startup does not wait for that import to finish. Missing source data and erased
history remain unavailable. See [Token Usage and Retained Costs](usage-history.md).

**Upgrade notice for Inbox.** Inbox is off by default in production and remains
on in development and E2E. To opt in, open **Settings > System > Feature Toggles**,
turn on **Inbox**, save, and restart Kandev. A saved or environment true enables Inbox routes,
boot count, sidebar entry and page after restart while preserving history and
existing merge metadata; old unanswered-question and duplicate-merge writes are
suppressed while off.

**Upgrade notice for Routing classification and Claude experiments.**
`features.providerKeywordContext` and
`KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT` are retired: contextual classification
applies only to eligible dynamic attempts while `features.dynamicAgentRouting` is
on, and fixed/recovery paths use the classifier-off baseline. Both Claude
concurrent-input experiments (`features.claudeBackgroundPromptHandoff` /
`KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF` and
`features.claudeMidTurnSteering` / `KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING`)
are retired. Running turns queue input in submission order even with old
opt-ins or a `promptQueueing` advertisement; saved overrides remain inert and
stale writes fail. Remove obsolete deployment variables.

**Upgrade notice for automatic agent defaults.** ACP v2 negotiation and the
OpenCode integration plugin now apply automatically to eligible launches in
every shipped profile. Kandev removes `features.acpV2`,
`KANDEV_FEATURES_ACP_V2`, `features.opencodePlugin`, and
`KANDEV_FEATURES_OPENCODE_PLUGIN` from Feature Toggles and ignores those
settings. Remove both environment variables from deployment files. Kandev keeps
saved overrides as inert rows and rejects edits to the retired keys. A retained
ACP v1 or v2 process stays usable without reconnecting. On stable OpenCode
2.5.1 and later v2 runtimes, the automatic plugin also keeps the composer
context ring current during long turns and yields to native ACP usage. See
[Agents and profiles](agents-and-profiles.md#acp-version-negotiation) and
[OpenCode terminal outcomes](agents-and-profiles.md#opencode-terminal-outcomes).

**Upgrade notice for Background Work.** Kandev now shows supported jobs, output,
history and provider controls to authorized users in managed sessions. The
`features.agentBackgroundWork` setting and `KANDEV_FEATURES_AGENT_BACKGROUND_WORK`
environment variable no longer disable inspection. Remove the variable from
deployment files. Kandev keeps saved overrides for rollback and rejects edits
to the retired key. If you require the opt-out, defer upgrading or restore the
previous compatible version and restart managed agents. Rolling back leaves
observations already recorded in history.

The four coordinator phase switches are presented as one **Coordinator level** selector: Disabled, Proposals, Control, Autonomy, and Measured autonomy. A level is a capability ceiling and never grants permissions inside a coordinator. The four old feature keys remain a compatibility encoding and individual patches to them are rejected. Administrators can update or reset the level with `PUT /api/v1/runtime-flags/coordinator-level` using `{ "level": "disabled" | "proposals" | "control" | "autonomy" | "measured" | null }`. An environment value on any of the four constituent variables (`KANDEV_FEATURES_COORDINATOR`, `KANDEV_FEATURES_COORDINATOR_PHASE2`, `KANDEV_FEATURES_COORDINATOR_PHASE3`, `KANDEV_FEATURES_COORDINATOR_PHASE31`) locks the selector and both saving and resetting. Upgrades resolve the consecutive-true prefix, so mixed legacy values such as coordinator and phase 3.1 without phase 2 resolve to Proposals. The retired `features.dynamicProfileTiers` value is read once during tier-classification migration and is inert afterwards. Retired rows for it and `features.officeAgentErrorSessionVerdict` stay in the database without changing later behavior.

A provider account hold in a session has no **Try now** action. Restore provider access, then release the affected concrete profile from **Settings > Agents**; the chat notice links there for viewers with settings configuration access. See [Release a provider account hold](agents-and-profiles.md#release-a-provider-account-hold).

A toggle can also be **unavailable**, which is distinct from being off: the
build or platform cannot support it, so the control is disabled and shows the
reason rather than accepting a value. Neither an environment variable nor a
database override enables an unavailable toggle.

Canvases are on in the `prod`, `dev`, and `e2e` profiles. To disable canvases, turn off
**Canvases** under **Settings → System → Installation controls** or set
`KANDEV_FEATURES_CANVASES=false`. Restart Kandev after changing the control. With the flag off,
Kandev exposes no canvas tools, routes, events, background work, or navigation.
The database can contain canvas migrations, but Kandev does not read or change
canvas data while the flag is off. See [Agent-authored Canvases](canvases.md)
for the experimental user workflow.

`features.needsYouInbox` is off in production and on in development and E2E.
Restart Kandev after changing it because the backend registers the Inbox routes
at startup. With the flag off, the Inbox routes, boot count, sidebar entry, and
page are unavailable while conversation history stays readable.

The same flag enables the unanswered clarification API. It lists eligible pending
questions from superseded turns for 14 days after the agent asked them. MCP callers can request
these questions with `include_unanswered` on `list_pending_questions_kandev`.

`features.workspaceCollaboration` is off in the `prod`, `dev`, and `e2e`
profiles and requires a restart. When enabled, conversation callers are limited
to their own workspace plus explicit grants that a native workspace manager sets
on the task. Read, report, prompt, and control are independent and never widen
native permissions. Turning the flag off restores native behavior without
deleting saved grants.

For a risky release feature that has not graduated, keep the flag off in the
shipped profiles, enable it only on a selected install through an admin override
or explicit environment, restart, and test it there. Promote the `prod` profile
default only after the feature is ready for everyone. Keep the registry entry as
a kill-switch until the planned retirement release, then remove the live flag and
move its key and environment variable to the runtime registry's append-only
retired identities.
Plugins are part of the base product and are not a runtime toggle.

The source checkout's `make dev` activates the embedded development profile, which enables Office, debug surfaces, ACP logging, and a mock agent; authentication and organizations remain opt-in. Installed `run`/desktop builds select the safe production profile unless the environment explicitly opts in. E2E mock variables and routes are test-only and must never be enabled on a public deployment.

## Credentials and product settings

The **Show New divider in transcripts** preference in **Settings > Preferences > Task Behavior > Conversation** controls the Slack-style **New** divider in session transcripts. The **Show unread dot on tasks** preference directly below it controls the unread dot on task rows in the desktop task sidebar and the mobile task switcher. Both default off for each user, persist with user settings, and take effect immediately. While either is on, that user's active transcript view advances the session read cursor. A task row shows the dot when one of its sessions has an agent message you have not seen, including sessions you have never opened; your own messages never count. Reading a session to its end clears its contribution, including messages the transcript hides. The task you have open keeps its dot while another of its sessions is unread. When you open a task that shows the dot, the dot stays for the **Unread dot hide delay**, then clears. The delay appears only while the dot is on, defaults to 2 seconds, accepts 0 to 60 seconds (0 clears it immediately), and changes only how long the dot stays visible: messages are marked read as soon as you view them. Setup output, subagent messages, session start and resume notices, recovery cards, action notices, and permission or clarification requests do not set the dot. Read cursors are shared by every user of a session, so reading a task in one window clears its dot in the others.

The **Show icon for medium priority** preference on the same tab gives medium tasks a priority icon on the board, in the task sidebar, in the mobile task switcher, and in the task list. It defaults off for each user, because medium is the default priority, and takes effect as soon as you save it. Critical, high, and low tasks always show their icon.

Most integrations, executor profiles, agent profiles, MCP servers, repository settings, and UI preferences are persistent database records edited under **Settings**. They are not fields in `config.yaml`. Secret values use an encrypted secret store backed by `<home>/data/master.key`; filesystem permissions, database backups, and key backup are part of the security boundary.

For headless injection, Kandev can also read agent credentials from the process environment by their required name (for example `ANTHROPIC_API_KEY`) or the `KANDEV_`-prefixed form. `KANDEV_CREDENTIALS_FILE` adds a fallback JSON provider:

```json
{
  "ANTHROPIC_API_KEY": "replace-at-deployment-time",
  "OPENAI_API_KEY": "replace-at-deployment-time"
}
```

The file is loaded lazily, expects a flat string-to-string object, and is cached; restart after changing it. A missing file behaves as no file credentials, while unreadable or invalid JSON produces credential-resolution errors. The database secret store and environment providers are consulted before this file. Restrict file permissions to the Kandev service account and never commit it.

Profile environment variables are eventually injected into agent subprocesses or remote executor environments. Anyone who can edit a profile, inspect a remote host/container, enable debug frame logs, or run commands as the Kandev account may be able to access them. Use least-privilege, task-scoped credentials and rotate them after exposure.

### YAML secrets and file permissions

Stable startup secrets can be stored in `config.yaml`, including
`database.password`, `nats.url`, `auth.jwtSecret`, `office.jwtSigningKey`, and
`observability.otlpEndpoint`. Kandev keeps secret values in typed
configuration, never writes those values to logs, and warns when a selected
secret-bearing file is readable by group or other users on Unix. The warning
does not block startup. Use owner-only mode `0600` and prefer the deployment's
secret injection mechanism when one is available. Do not commit secret values
to a repository.

## Advanced operator tuning

These settings are startup-only unless stated otherwise. Their YAML keys are
the canonical file form; the environment aliases remain compatibility
overrides.

| YAML key                             | Environment variable                         |  Default | Parsing and effect                                                                                                                                                                                                                                                                                   |
| ------------------------------------ | -------------------------------------------- | -------: | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `limits.ghMaxConcurrent`             | `KANDEV_GH_MAX_CONCURRENT`                   |      `8` | Positive integer process-wide cap for `gh` subprocesses; invalid/non-positive uses default.                                                                                                                                                                                                          |
| `limits.gitMaxConcurrent`            | `KANDEV_GIT_MAX_CONCURRENT`                  |     `12` | Positive integer process-wide cap for `git` subprocesses; invalid/non-positive uses default.                                                                                                                                                                                                         |
| `limits.lspMaxConnections`           | `KANDEV_LSP_MAX_CONNECTIONS`                 |      `8` | Positive integer cap for active and detached task-host language-server leases. At capacity, Kandev evicts the lease detached longest. If all leases are attached, Kandev rejects the request. Invalid values use the default.                       |
| `messageQueue.maxPerSession`         | `KANDEV_QUEUE_MAX_PER_SESSION`               |     `10` | Pending messages per session. A non-negative YAML value locks the saved UI capacity; a valid environment value overrides YAML and locks it; a negative environment value means unlimited; malformed environment input falls through to YAML, the saved setting, or default.                          |
| `agentctl.idleTimeout`               | `KANDEV_ACP_IDLE_TIMEOUT`                    |     `1h` | Go duration after which idle managed agentctl instances are reaped; `0` disables. Invalid uses default.                                                                                                                                                                                              |
| `agentctl.idleReaperInterval`        | `KANDEV_ACP_IDLE_REAPER_INTERVAL`            |     `1m` | Go duration between idle scans.                                                                                                                                                                                                                                                                      |
| `agentctl.notificationQueueCapacity` | `KANDEV_ACP_NOTIF_QUEUE`                     | `131072` | Per-connection ACP inbound notification capacity. YAML values outside `1024`-`131072` fail startup; invalid or out-of-range environment values use `131072`. Encoded notification bytes are separately bounded to 32 MiB per queue: the SDK receive queue and the adapter hand-off queue, so about 64 MiB per connection before decoding. The provider read pauses at a bound, and one oversized notification is admitted alone.                                                                                                                                         |
| `agentctl.recoveryDeadline`          | `KANDEV_ACP_RECOVERY_DEADLINE`               |    `30s` | Bound on one startup's adoption, enumeration, and session reconstruction. Accepts `1s`-`5m`. Out-of-range or unparseable values fail startup from either source; they are never replaced by the default.                                                                                             |
| `agentctl.recoveryReadTimeout`       | `KANDEV_ACP_RECOVERY_READ_TIMEOUT`           |     `2s` | Per-attempt read timeout during recovery. Accepts `100ms`-`1h`, but the combined budget below caps the usable value at the lesser of 6s and one fifth of `agentctl.recoveryDeadline`. Out-of-range or unparseable values fail startup.                                                               |
| `agentctl.recoveryReadRetries`       | `KANDEV_ACP_RECOVERY_READ_RETRIES`           |      `2` | Retries after the first recovery read attempt. Accepts `0`-`10`. Startup also fails when `recoveryReadTimeout * (retries + 1)` exceeds the lesser of 6s and one fifth of `recoveryDeadline`.                                                                                                         |
| `agentctl.unownedPeriod`             | `KANDEV_ACP_UNOWNED_PERIOD`                  |    `10m` | Time a standalone control server tolerates having no backend renew ownership before shutting itself down. Effective value is raised to a one-minute floor and, when `agentctl.idleTimeout` is enabled and not longer, clamped to half of it. Invalid or negative environment values use the default. |
| `agentctl.detachedEventLimit`        | `KANDEV_ACP_DETACHED_EVENT_LIMIT`            |    `100` | Agent events retained per instance while no backend is attached. Accepts `1`-`10000`. Out-of-range or unparseable values fail startup.                                                                                                                                                               |
| `planning.coalesceWindowMs`          | `KANDEV_PLAN_COALESCE_WINDOW_MS`             | `300000` | Non-negative milliseconds for same-author plan revision coalescing; invalid/negative uses five minutes.                                                                                                                                                                                              |
| `office.schedulerTickMs`             | `KANDEV_OFFICE_SCHEDULER_TICK_MS`            |   `5000` | Positive integer safety-net interval for queued/retry run claiming. New-run signals are event-driven.                                                                                                                                                                                                |
| `office.maxConcurrentInstance`       | `KANDEV_OFFICE_MAX_CONCURRENT_INSTANCE`      |      `8` | Maximum concurrent runs for one Office agent instance. Invalid or non-positive values use the default.                                                                                                                                                                                               |
| `office.maxConcurrentWorkspace`      | `KANDEV_OFFICE_MAX_CONCURRENT_WORKSPACE`     |      `4` | Maximum concurrent runs for one workspace. Invalid or non-positive values use the default.                                                                                                                                                                                                           |
| `office.workspaceBudgetPerHour`      | `KANDEV_OFFICE_WORKSPACE_BUDGET_PER_HOUR`    |    `120` | Maximum runs charged to one workspace in the rolling hourly budget. Invalid or non-positive values use the default.                                                                                                                                                                                  |
| `office.routineBudgetPerHour`        | `KANDEV_OFFICE_ROUTINE_BUDGET_PER_HOUR`      |     `20` | Maximum runs charged to one routine in the rolling hourly budget. Invalid or non-positive values use the default.                                                                                                                                                                                    |
| `office.promotionAgeMinutes`         | `KANDEV_OFFICE_PROMOTION_AGE_MINUTES`        |     `15` | Age in minutes after which a queued run receives priority promotion. Invalid or non-positive values use the default.                                                                                                                                                                                 |
| `office.maxCausationDepth`           | `KANDEV_OFFICE_MAX_CAUSATION_DEPTH`          |      `8` | Maximum causation depth for a run. An enqueue beyond this depth is refused. Invalid or non-positive values use the default.                                                                                                                                                                          |
| `office.selfTriggerAllowance`        | `KANDEV_OFFICE_SELF_TRIGGER_ALLOWANCE`       |      `3` | Maximum self-triggered runs for one reason in the rolling hourly window. Invalid or non-positive values use the default.                                                                                                                                                                             |
| `office.selfTriggerTotalAllowance`   | `KANDEV_OFFICE_SELF_TRIGGER_TOTAL_ALLOWANCE` |      `8` | Maximum self-triggered runs across all reasons in the rolling hourly window. Invalid or non-positive values use the default.                                                                                                                                                                         |
| `office.gateFailureThreshold`        | `KANDEV_OFFICE_GATE_FAILURE_THRESHOLD`       |      `3` | Consecutive launch-safety gate failures before the durable alert state is raised. Invalid or non-positive values use the default.                                                                                                                                                                    |
| `observability.otlpEndpoint`         | `OTEL_EXPORTER_OTLP_ENDPOINT`                |    unset | Enables OTLP/HTTP tracing for backend and agentctl spans; unset uses a no-op tracer.                                                                                                                                                                                                                 |

Changing concurrency values trades process pressure against throughput and requires a restart. Under **Settings > Preferences > Task Behavior > Runtime**, an admin can save an install-wide capacity and independently control manual and automatic merging. The merge switches apply live and persist across restarts. `messageQueue.maxPerSession` resolves as environment, YAML, saved setting, then default; a non-negative YAML value or any valid environment value locks only capacity. A negative environment value means unlimited. See [Operations](operations.md#message-queue-settings) for capacity and automatic-fold behavior.

The current OTLP exporter strips an `http://` or `https://` prefix from the configured endpoint and always uses `WithInsecure()`. Treat this as implementation-bound cleartext transport: send it only to a trusted private collector over a protected network, not directly across an untrusted network. The service name is `kandev-agentctl`, and spans can include task/session/execution IDs plus raw agent-event JSON truncated to 8192 characters. That payload can contain prompts, files, and tool data. Use collector-side access controls and retention accordingly.

### ACP debug-log controls

These apply only when `KANDEV_DEBUG_AGENT_MESSAGES=true`:

| Variable                           | Default           |
| ---------------------------------- | ----------------- |
| `KANDEV_DEBUG_LOG_DIR`             | `<home>/logs/acp` |
| `KANDEV_DEBUG_ACP_MAX_FILES`       | `200`             |
| `KANDEV_DEBUG_ACP_RETENTION_HOURS` | `48`              |
| `KANDEV_DEBUG_ACP_MAX_FILE_BYTES`  | `8388608` (8 MiB) |

Retention values must be positive integers; invalid/non-positive values use defaults. Directories and files use owner-only `0700`/`0600` modes on Unix. Rotation, age pruning, and file-count pruning bound normal growth, but these files remain highly sensitive and can exist inside a Docker executor rather than on the host.

## Configuration exclusions

The catalog records variables that are not operator startup settings. They have
no public YAML key:

- Internal launcher and process wiring: `KANDEV_INTERNAL_CONFIG_FILE`,
  `KANDEV_INTERNAL_CONFIG_HOME_FILE`,
  `KANDEV_INTERNAL_AGENTCTL_STARTUP_CONFIG`,
  `KANDEV_INTERNAL_WINDOWS_JOB_NAME`,
  `KANDEV_LAUNCHER_PARENT_PID`, `KANDEV_BACKEND_PID_FILE`,
  `KANDEV_DESKTOP_NATIVE_NOTIFICATIONS`, `KANDEV_RUNNING_AS_SERVICE`, `KANDEV_TASK_ID`,
  `KANDEV_SESSION_ID`, and `KANDEV_WORKSPACE_ID`.
- Generated or packaging values: `KANDEV_DESKTOP_HEALTH_TOKEN`,
  `KANDEV_BUNDLE_DIR`, `KANDEV_INTERNAL_CONTAINER_RUNTIME`, and `KANDEV_WEB_DIST_DIR`.
- Test and profile selectors: `KANDEV_E2E_MOCK`, `KANDEV_MOCK_AGENT`,
  `KANDEV_MOCK_GITHUB`, `KANDEV_MOCK_GITLAB`, `KANDEV_MOCK_JIRA`,
  `KANDEV_MOCK_LINEAR`, and `AGENTCTL_AUTO_APPROVE_PERMISSIONS`.
- Runtime flags and diagnostics: `KANDEV_FEATURES_OFFICE`,
  `KANDEV_FEATURES_AUTH`,
  `KANDEV_FEATURES_MULTI_TENANCY`,
  `KANDEV_FEATURES_NEEDS_YOU_INBOX`,
  `KANDEV_FEATURES_WORKSPACE_COLLABORATION`,
  `KANDEV_FEATURES_WORKBENCH`,
  `KANDEV_FEATURES_SSH_CONNECTION_MANAGER`,
  `KANDEV_FEATURES_CANVASES`,
  `KANDEV_DEBUG_AGENT_MESSAGES`, `KANDEV_DEBUG_ACP_MAX_FILES`,
  `KANDEV_DEBUG_ACP_RETENTION_HOURS`, `KANDEV_DEBUG_ACP_MAX_FILE_BYTES`,
  `KANDEV_MCP_LOG_FILE`, and `KANDEV_DEBUG_LOG_DIR`.

These values are generated, injected by a supervisor or workspace, selected by
the test/profile system, or intentionally limited to diagnostics. They are
not part of the stable YAML contract.

## Validation and troubleshooting

Startup validation currently enforces:

- `server.port`: `1`-`65535`;
- `database.driver`: `sqlite` or `postgres`;
- PostgreSQL port, non-empty user/database name, and supported SSL mode;
- positive `auth.tokenDuration`;
- logging level/format; and
- positive `repositoryDiscovery.maxDepth`.

Other fields can pass configuration validation and still fail later, for example an unreachable NATS/PostgreSQL/Docker endpoint, unwritable log path, nonsensical timeout, or incompatible pool sizes. A field appearing in the schema does not prove its subsystem is available.

If a value appears ignored:

1. confirm the exact environment spelling, especially camelCase keys;
2. inspect the launcher/service/container environment for an overriding value;
3. confirm the selected `config.yaml` candidate is the first existing file in the working-directory, home, system order;
4. restart the backend; and
5. check whether the field is marked compatibility-only above.

Use `kandev --verbose` to surface startup errors. Do not use `--debug` merely to diagnose a YAML typo on an exposed machine; verbose logs are usually sufficient.

Variables used only to assemble/test the runtime, such as `KANDEV_WEB_DIST_DIR`, `KANDEV_DESKTOP_RUNTIME_DIR`, mock/E2E switches, supervisor socket/manifest values, and bootstrap nonces, are internal implementation contracts, not supported deployment configuration. `KANDEV_MCP_LOG_FILE` remains a debug-only component variable without a YAML key. `KANDEV_BUNDLE_DIR` is the narrow exception documented for installer/package integration in [CLI](cli.md); end users should still let the installer set it.

## Disable executor types

Open **Settings > Executors > Executor policy** to disable executor types across
the instance. With authentication off, anyone who can access the instance can
edit the policy. With authentication on, sign in as an administrator or, on
an installation with organizations, as an instance operator.

Set `KANDEV_DISABLED_EXECUTOR_TYPES` or the YAML key `executors.disabledTypes`
before starting the backend to enforce
restrictions at deployment time. Use a comma-separated list such as
`local,ssh`. The available types are `local`, `worktree`, `local_docker`,
`remote_docker`, `ssh`, `sprites`, `k8s`, and `plugin_remote`. Restart
the backend after changing this setting. The settings page shows deployment
locks and applies administrator choices in addition to those locks.

**Remote Executor Providers** controls every plugin executor, including providers
installed later. To restrict one provider, use its named switch below that row.
The same restriction covers all profiles for that provider and survives plugin
reinstallation. To lock one provider at deployment, put its host-assigned
`exec-plugin-…` executor ID in `KANDEV_DISABLED_EXECUTOR_TYPES`. The executors
API returns this ID in the provider’s `executor_id` field.

Saving blocks affected starts and stops affected execution. If the settings page
reports a cleanup failure, check the backend logs, resolve the reported runtime
problem, and select **Retry cleanup**. At startup Kandev checks for surviving
execution before reporting ready. If startup cleanup fails, resolve the error
in the backend log and restart. Re-enabling an executor allows future starts.

### Native agent retry wait

Set `KANDEV_AGENT_NATIVE_RETRY_WAIT` in the agentctl server environment to
limit how long a foreground request holds its execution slot after an agent
reports its own retry. It accepts Go durations such as `20m` (default),
`90s`, or `0s` (no in-slot wait); invalid values or values over 24 hours
use the default. It is read for each new request from the server process
environment, so restart the process after changing its environment.

Only verified native retry notices are eligible; currently OpenCode ACP
supplies these for HTTP 429 and 503. Repeated notices do not extend the
deadline. Confirmed quota exhaustion or an explicit provider wait that
extends beyond the deadline ends the wait early. Normal output or a new tool
call clears the retry episode. After the agent acknowledges cancellation,
the existing recovery policy decides the next route. If the agent does not
acknowledge the cancel, the same ACP connection and session will not accept
another prompt; recover it through a fresh connection or session. This setting
does not enable model switching, replay completed tools, or change the no-events
watchdog.
