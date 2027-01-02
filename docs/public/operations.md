---
title: "Operations"
description: "Operate, back up, update, monitor, and recover a local or self-hosted Kandev installation."
---

# Operations

Kandev can run as a desktop app, an interactive CLI process, an OS-managed service, or a container. All modes run the same backend and web application. Pick one owner for a given database and workspace root; do not start a second backend against the same SQLite file.

Kandev does not currently provide a user-login boundary for the web application, HTTP API, WebSocket, or external MCP routes. Treat anyone who can reach the backend as an operator. Keep it on a trusted host or private network, or put the entire origin behind an authenticated TLS reverse proxy.

## Quick path

1. Choose one process owner for the database and Kandev home.
2. Check `/ready` for readiness and **System > Status** for diagnostics.
3. Back up the database and `master.key` before upgrades, resets, or recovery work.
4. Preserve Git branches and external provider state separately from database backups.

## Choose an operating model

| Mode                 | Start and stop                               | Durable state                                                                                            | Update path                                                                                                                                                 |
| -------------------- | -------------------------------------------- | -------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Desktop              | Launch or quit Kandev                        | `~/.kandev` by default                                                                                   | **Settings > System > Updates** uses the signed desktop updater when supported                                                                              |
| Interactive CLI      | `kandev`, then `Ctrl-C`                      | `~/.kandev` by default                                                                                   | Upgrade the Homebrew or npm package, then restart                                                                                                           |
| Managed service      | `kandev service {start,stop,restart,status}` | `~/.kandev` for a user service, `/var/lib/kandev` for a system service, or the install-time `--home-dir` | A verified npm/npx user service can select and apply Stable or Nightly; other services use Stable and may require a package upgrade, reinstall, and restart |
| Docker or Kubernetes | Container or workload manager                | Mounted Kandev home plus any external database/provider state                                            | Replace the image and recreate the container or pod                                                                                                         |

See [Desktop app](desktop-app.md), [CLI](cli.md), [Run as a service](run-as-a-service.md), [Docker](docker.md), and [Kubernetes](k8s.md) for mode-specific prerequisites and commands.

## Recover sessions after a restart

Kandev automatically checks interrupted sessions at startup and after replacement of a crashed local agent runtime. When retained delivery records agree with the session's saved identity and the original process is proven terminated, Kandev restores the same native conversation without resending its interrupted prompt. Recovery checks continue while Kandev runs, so a temporarily unavailable runtime can recover later. These checks are enabled by default; the Agent Survival feature toggle separately controls whether local agents survive a graceful backend shutdown.

Provider startup can take longer when network requests time out. Native startup has a two-minute budget for each automatic restore attempt. If startup fails, Kandev verifies that the failed runtime stopped before allowing a replacement. Missing execution evidence keeps recovery blocked.

The interrupted prompt's historical outcome remains unknown unless a retained terminal event proves it. Recovery also reconciles a shutdown failure label that lacks terminal evidence with the backend's unknown outcome. It preserves both historical records and repairs missing recovery associations only after verifying the saved conversation and retired work. Missing native state, conflicting records, or an owner whose termination cannot be verified keep the session blocked. **Retry connection** checks retained evidence without sending another prompt. A successful native **Resume** clears the matching interrupted notice, including after a page reload, while preserving the conversation history.

If the session you are viewing fails to start or resume, its transcript and recovery actions stay on screen on desktop and phone. Kandev does not switch to a sibling just because that sibling becomes primary. Reading the failed session does not mark other sessions read.

If an older crash left journal acknowledgments ahead of saved output, Kandev
can restore a verified conversation on a new delivery generation while keeping
the missing history explicit. **Resume** uses the same guarded recovery. A
notice remains beside the composer when some earlier output is unavailable;
the interrupted prompt's outcome remains unknown. Only a new instruction you
send starts new work. Available retained output is synchronized normally.

Recovery remains blocked if the original or replacement process cannot be
proven terminated, native state is missing, records conflict, or retained work
still needs acknowledgment. An older agent runtime may require an update
before Resume can verify a history gap. Backend SQLite commits use FULL
synchronization before output acknowledgments so new acknowledgments do not
outlive their committed receipts after a power loss.

## Prevent host sleep during active tasks

Administrators can open **Settings > Preferences > Task Behavior > Runtime** and enable
**Prevent host sleep while tasks run**. The install-wide setting is off by
default and is saved with the Kandev database. It applies only to the machine
running the backend; it does not change executor or node power policy.

When enabled, Kandev holds one host sleep-prevention request while any task
session is `STARTING` or `RUNNING`. It releases the request when the last such
session reaches `WAITING_FOR_INPUT`, `IDLE`, or a terminal state, when an
administrator disables the setting, and during backend shutdown. Missed session
events are repaired by periodic reconciliation against the session repository.

The request prevents idle system sleep but does not keep the display awake or
override an explicit user sleep action, lid-close behavior, shutdown, low-power
emergency, or another administrator/platform policy. It is supported through
macOS `caffeinate`, Windows execution state, and Linux `systemd-logind` over the
system D-Bus. A missing or denied Linux system bus, an unavailable service, or
another native failure is shown in the setting status and never blocks task
execution.

Do not enable this setting by default for Docker, Kubernetes, remote-executor,
or always-on deployments. A backend inside a container or pod cannot inhibit
sleep on the physical node, and an SSH or other remote executor runs on a
different host. Those deployments should use their normal host power and
availability policy instead. Enabling the preference is safe when moving the
database between hosts: Kandev reacquires a native request only after startup
if the new backend can provide it and a working task still exists.

Task Behavior uses **Tasks**, **Conversation**, and **Runtime** tabs on one page.
Each setting has a short description. Use its info button for technical details.
On touch devices, the info button opens a drawer. **Save changes** saves drafts across all three tabs.

## Health and readiness

Use the top-level liveness endpoint for process supervisors:

```bash
curl -fsS http://127.0.0.1:38429/health
```

It returns HTTP 200 as soon as the listener accepts connections, with:

```json
{
  "status": "ok",
  "service": "kandev",
  "mode": "websocket+http",
  "version": "1.2.3"
}
```

`/health` never returns a non-2xx status while the process is alive, even mid-startup: it confirms the process is up, not that it can serve real traffic. Use the readiness endpoint instead when you need to know the backend can actually serve requests:

```bash
curl -fsS http://127.0.0.1:38429/ready
```

It returns HTTP 503 with `status: "starting"` (plus the same `version`) until routes, the agent registry, and the listener are ready, then HTTP 200. During startup, the response also includes a bounded `startup` object:

```json
{
  "phase": "backing_up_database",
  "elapsed_ms": 42000,
  "phase_elapsed_ms": 18000
}
```

The phase is a label such as `opening_database`, `backing_up_database`,
`applying_migrations`, `initializing_services`, or `recovering_sessions`.
Elapsed values are status measurements, not progress estimates. The launcher
prints phase changes and periodic elapsed status, and names the last phase if
the backend exits before readiness. The supplied Kubernetes liveness probe uses
`/health`; the readiness probe uses `/ready`. Both are unauthenticated even
when auth is enabled, so they're also a credential-free way for monitoring to
read the running version; there is no need to authenticate to **System > About**
just to check what build is deployed.

For application diagnostics, open **Settings > System > Status** or request:

```bash
curl -fsS http://127.0.0.1:38429/api/v1/system/health
```

This diagnostic checks the Git executable, GitHub authentication/rate limits, agent discovery, and Linux inotify pressure. It returns a JSON `healthy` field and issue list, but normally uses HTTP 200 even when `healthy` is false; do not substitute it for `/health` in a status-only probe.

GitHub is optional. No configured GitHub connection contributes no Health
issue; invalid, suspended, or revoked configured connections and provider
status failures remain visible. Actions that need GitHub still ask for setup
when they run, and workspace-specific authorization remains in effect.
After updating Kandev, reload any existing browser tabs before opening Improve
Kandev. An older loaded page can interpret the issue-free response as ready
until it loads the current setup check; backend authorization remains in force.

Required local persistence has a separate authenticated diagnostic endpoint:

```bash
curl -fsS http://127.0.0.1:38429/api/v1/system/diagnostics/persistence
```

It reports the database driver, aggregate state, and one sanitized row for
each required store. The rows include stable store IDs, state, last check
time, and a safe error description. They never include credentials, DSNs,
SQL, database paths, or row data.

After startup, a failed required-store probe makes `/ready` return HTTP 503
with `reason: "persistence"` and the affected `store_ids`. Stateful API and
WebSocket requests return HTTP 503 with the stable code
`persistence_unavailable` and an action to check the database and persistence
diagnostics. A later successful probe restores readiness and stateful traffic
without a process restart. `/health` remains a pure liveness check and stays
HTTP 200 while the process is alive.

The probe warning identifies the stage that failed. A connection the probe
cannot acquire reports `writer_acquire` or `reader_acquire`. A ping that fails
on an acquired connection reports `writer_ping` or `reader_ping`, and
`elapsed_ms` measures only that failing stage.

Connection acquisition can include opening a connection and applying its
initialization work, so it is not a measurement of SQLite lock time alone. The
warning also reports writer and reader pool counters. These counters are
correlation evidence and do not identify the transaction that holds the writer.

On SQLite, journal release also logs one warning when a shared durability run
fails or takes at least one second. The warning reports the operation, the
outcome, the current stage, and numeric timings for connection acquisition,
connection ownership, transaction entry, generation write, and commit. A stage
the run never reached has no timing field.

The warning does not change write durability, probe timing, readiness policy, or
retry behavior. It also does not identify another writer that held the database.

Stats requests have a separate temporary pressure response. When the shared
analytics limit is full for too long, a Stats endpoint returns HTTP 503 with
`error_code: "analytics_busy"` and `Retry-After: 2`. This means the analytics
work is queued or timed out while normal reads and persistence probes remain
available. The Stats page retries failed sections and keeps successful sections
visible. If `persistence_unavailable` appears instead, inspect the persistence
diagnostic because a required store failed its health check.

## Local agent runtime recovery

Kandev can replace a failed local agent runtime without restarting the backend.
Keep the page open during recovery. Existing route data stays available in the
browser. If automatic recovery stops, an administrator can select **Retry agent
runtime** in the alert. This action does not restart Kandev.

After runtime replacement, Kandev automatically reconciles interrupted sessions
as described in [Recover sessions after a restart](#recover-sessions-after-a-restart).
A session remains blocked when termination cannot be verified, retained records
conflict, or native state is missing. Use its recovery card to reconnect or stop
the original work. **Retry connection** checks retained evidence without sending
the prompt again. A successful native recovery admits new prompts while keeping
the interrupted prompt's historical outcome unknown. Stop does not prove
cancellation; an unreachable original process still has an unknown outcome.

![Settings > System > Status showing health checks, the running version, and disk usage.](../screenshots/system-status.png)

For a managed service, also check its process manager:

```bash
kandev service status
kandev service logs -f
```

Add `--system` to both commands for a system service.

## Message queue settings

Open **Settings > Preferences > Task Behavior > Runtime** to manage install-wide queue behavior. The default capacity is `10`; `0` means unlimited. Admin saves apply immediately to later admissions. Lowering the limit does not prune rows already waiting. At or above the new limit, only an eligible direct automatic fold into an existing target can still succeed; other work is rejected until messages run or are removed. Staged attachments are rejected before a fold or claim. Delivery retries for work accepted before the change are not discarded by the lower cap.

`KANDEV_QUEUE_MAX_PER_SESSION` has higher precedence than the saved capacity. A valid environment value makes only that field read-only; zero or a negative value means unlimited. Invalid text is logged and ignored in favor of the saved setting or default. Environment changes require a backend restart, while UI changes do not.

**Automatically merge queued messages** is on by default. It is the fallback for every session that has not changed its compact **Auto-merge** queue pill. Untouched sessions follow later global changes. The first per-session change creates an override that survives empty queues and restarts. Compatible adjacent messages fold into the immediate pending predecessor; agent sub-task messages additionally merge into the latest queued entry from the same sender session across intervening ordinary messages. Eligible direct folds can succeed at capacity, but staged-attachment admissions cannot use this path. Both rows must have the same strict source and compatible task, model, mode, metadata, attachments, and references. The target's ID survives. Automatic merging remains independent from manual **Enable queued message merging**.

Turning a session's Auto-merge from OFF to ON immediately compacts compatible pending messages, without changing Auto-run or starting delivery. Global changes affect later messages only and never compact the backlog. ON-to-ON and OFF writes do not compact; OFF disables both automatic fold paths without splitting previously merged content. User messages never move across intervening entries. See [queue grouping rules](coordination.md#coordinate-with-targeted-messages).

Each queued message shows a timestamp using your message-time display setting. Merged messages show the latest queued time among their contributing messages.

To recover capacity in one session, expand its queue chip in the task workbench. The compact header contains **Auto-run** and **Auto-merge** pills beside the count. **Remove** deletes one visible pending row and **Clear all** deletes all visible pending rows, including user-, agent-, workflow-, and server-origin work. After removal, merge, or drain, displayed positions immediately compact to `#1` through `#N`; durable FIFO ordering is unchanged. A row already reserved for delivery is hidden and is not cancelled by either action.

## State and storage

`KANDEV_HOME_DIR` relocates the Kandev home. Its default is `~/.kandev`; the derived data directory is always `<home>/data`.

| Path under Kandev home                        | Contents and recovery significance                                                                                                                                                                       |
| --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `data/kandev.db`, `-wal`, `-shm`              | Default SQLite database and transient WAL files                                                                                                                                                          |
| `kandev.db`, `-wal`, `-shm`                   | Legacy default SQLite database checked during startup; Kandev retains it after adoption until you verify the current database                                                                            |
| `data/master.key`                             | Owner-only AES-256 key used to decrypt database secrets and derive the default managed Git reissue signer; losing it makes existing secrets unreadable and outstanding default capabilities unverifiable |
| `data/backups/`                               | SQLite snapshots when the database uses the default path                                                                                                                                                 |
| `tasks/` and legacy `worktrees/`              | Managed Git worktrees and per-task files; may contain uncommitted or untracked work                                                                                                                      |
| `agent-projects/`                             | Shared Agent Project context files; not included in database snapshots                                                                                                                                   |
| `repos/`                                      | Kandev-managed source clones                                                                                                                                                                             |
| `sessions/`, `quick-chat/`, `agent-sessions/` | Session history, ephemeral workspaces, and isolated agent homes when used                                                                                                                                |
| `logs/`                                       | Service and optional ACP debug logs                                                                                                                                                                      |
| `service/`                                    | Owner-only managed-service install metadata plus update intents and helper files                                                                                                                         |
| `lsp-servers/`, `runtime/`, `workspaces/`     | Installed tools and feature-specific materialized state                                                                                                                                                  |
| `plugins/webapps/`                            | Immutable static web-app release artifacts, required with the database for canvas recovery                                                                                                               |

Database snapshots do not contain Git worktrees, clones, Agent Project context, the master key, service metadata, or provider-side objects. Native agent and `gh` login files also normally live in the service user's home outside `~/.kandev` (for example `~/.codex` and `~/.config/gh`). The official container instead sets `HOME=/data/home`, so those CLI credentials live on its mounted volume.

The **Data & Logs > Database** and **Data & Logs > Backups** tabs use the configured SQLite file path. Snapshots live in `backups/` under the parent directory of that file. The default remains `<home>/data/kandev.db` with snapshots in `<home>/data/backups/`. A custom path can place the database and snapshots outside the Kandev home. Kandev does not move snapshots from another directory automatically.

### Canvas artifacts and recovery

Canvas release metadata, grants, and app state live in the configured database.
Validated web-app files live separately under `<home>/plugins/webapps/`. The
artifact directory is part of the Kandev-home recovery boundary.

SQLite snapshots do not contain canvas release artifacts. PostgreSQL backups
also need a copy of `<home>/plugins/webapps/`. A complete Kandev recovery copy
includes the configured database, its matching `<home>/data/master.key`, and
the matching artifact directory. A cold copy of the complete Kandev home
includes all three.

If a database restore has no matching artifact, Kandev marks the retained
release unavailable during startup. It checks the stored digest and path before
it serves or runs the app. It does not execute a missing or changed artifact
and does not remove it silently. Restore the matching artifact directory. Use
the canvas recovery action to reload, roll back, or remove the canvas.

Canvas removal creates an artifact cleanup job before release ownership is
deleted. The worker runs after the database transaction and retries after a
restart. Do not delete `<home>/plugins/webapps/` files while their release rows
or cleanup jobs still exist.

### Incremental shell delivery

New compatible agentctl runtimes use delivery protocol v2 for supported foreground
ACP shell output. Incremental output and progress-based checkpoints reduce repeated
journal, inbox and canonical-output writes while preserving the existing output
viewer on desktop and phones. Retained v1 runtimes continue using their original
snapshot contract and storage cost. Backend delivery cleanup still uses the existing
payload grace and projection proof; unacknowledged output does not expire.

A new agentctl validates and upgrades an owned v1 journal to format v2 atomically.
Existing event bytes, sequence numbers and submission evidence remain unchanged.
An old backend cannot consume compact records: v2 data and submission endpoints
require explicit reader support. Status and Stop remain available when a reader
is incompatible. Do not delete recovery evidence or resend an uncertain prompt
as a workaround.

Use forward repair with compatible binaries for recovery. There is no transparent
in-place downgrade: older backends do not understand the new canonical output
chunks, and older agentctl binaries reject the newer journal format. Rollback
requires an offline, verified, matched pre-upgrade database and journal backup.
That backup restores only the state it captured; work accepted afterward and
external tool effects need explicit reconciliation.

The change reduces new repeated writes. It does not shrink existing SQLite files:
free pages can remain allocated after cleanup. Physical file reclamation and
manual database compaction are separate maintenance operations.

## Storage maintenance

> **Destructive:** **Force clear all** permanently removes eligible quarantine entries and discards their restore windows.

<details>
<summary>Storage maintenance details</summary>

Open **Settings > System > Storage** to inspect Kandev-managed disk usage and configure cleanup. When Office is enabled, the page has **Host** and **Office retention** tabs; when Office is disabled, the tabs are hidden and only the storage controls appear.
**Analyze** is read-only. **Review cleanup** opens a scoped review of applicable cleanup choices. Only the selected resources run, and **Clean selected** stays disabled when nothing is selected or while policy edits are unsaved. The review labels sizes as **Estimated**, **Not measured**, or **No estimate** when a scan cannot supply a value. A result replaces the choices after a run and reports what happened. When more Go-cache data can be removed, **Continue** starts one new Go-cache cleanup; History's **Continue** opens Review with only Go selected. A policy change clears a stale result and requires a fresh review. The review refuses to start while another maintenance run owns the cleanup gate or when the selected resource is busy. Cleanup normally waits for active task
resources to become idle. If they are active, the page names the work and offers **Run anyway**
only when permitted, after an explicit disruption warning. Use that override only when the active work can tolerate cleanup running alongside it. Desktop uses a dialog and phones use a bottom drawer; canceling or dismissing either returns focus to the control that opened it. Partial and failed cleanup jobs remain in the review with **View history** and **Close** actions. The review sends one deduplicated allowlist and never replays an ambiguous request.

![Storage settings showing disk capacity, completed analysis, cleanup review, and storage rules.](../screenshots/system-storage.png)

Storage analysis results are cached in the running backend for 15 minutes, so page reloads and
policy saves reuse the displayed snapshot instead of scanning disk again. Selecting a different Go cache folder starts a new scan. The page shows when that
snapshot was last analyzed. The first read can return before the scan finishes. The card then shows
which sources are complete and labels the total as **Counted so far**. When an older snapshot
expires, Kandev keeps it visible while the replacement scan runs. A failed replacement also keeps
the last successful snapshot and shows the failure state.

Select **Analyze** to force a fresh read-only scan. The timing information beside the completed
snapshot shows the scan duration, the 15-minute cache lifetime, and the next refresh time. A page
that remains open requests a new overview at that time. Restarting the backend clears the
in-memory snapshot, so the next Storage-page read starts a new scan.

The page groups two compact capacity meters: the filesystem containing Kandev's storage and the effective temporary filesystem. Additional temporary volumes appear as extra rows. Each meter shows the current percentage used, numeric free and total capacity, the last measured time, and stale or unavailable states. Known temporary path aliases collapse into one meter; expand **Details** to read all paths, warnings and the relationship to Kandev home, including when that relationship is unknown. This is host-volume capacity, not just the bytes that Kandev can classify. The meters warn at 80% used and use a critical style at 90% or when no space is available; these thresholds do not trigger cleanup.

The storage analysis total is a classified Kandev total. It does not represent all host filesystem
usage. In addition to workspaces, caches, quarantine, temporary artifacts, and Docker resources,
the card can show these database resources:

- **Database** includes the configured SQLite file and existing `-wal`, `-shm`, and `-journal`
  sidecars.
- **Database backups** includes regular files in the `backups/` directory beside the configured
  database file. Symlinks are not followed.

The card shows the measured path for each database resource. A measured resource contributes its
non-overlapping bytes to the classified total. If another category covers the complete footprint,
the row says it is already counted. If categories overlap only in a subtree, the row keeps its full
measured size and explains that only the distinct bytes contribute. An unavailable resource is not
added to the total and is marked as unavailable. Database rows are not applicable for non-SQLite
drivers. During a first scan, pending or active rows show their measurement progress.

Scheduled cleanup is disabled by default. It normally starts only after the configured resource-idle
period. **Automatic cleanup** provides **Conservative**, **Balanced**, **Aggressive** and **Custom** presets. Choosing a preset changes only the check interval, idle period, orphan grace period and quarantine retention; it does not enable permissions, dependencies, Docker cleanup, external cache adoption or Go cleanup during active builds. A matching preset is derived from saved timing fields. Manual timing edits select **Custom** and keep it selected until you reset or reload, even when the edited values match a named preset. **Custom** reveals the check interval and idle-period fields. The schedule summary shows the saved schedule, and the draft summary shows the changed periods before you save. Six collapsible cleanup rules show each provider's status and known size, keep disabled rules editable, and reveal inline validation errors by opening the owning rule and focusing the invalid field or its enabling switch.

Orphaned task workspaces and eligible temporary artifacts move into Kandev's quarantine
before permanent deletion. Each entry shows its `delete_after` retention deadline: **Delete** and
**Clear eligible** cannot remove it before that time. The deadline is the earliest safe deletion
time, not an exact promise. The first scheduled maintenance run or explicit quarantine action that reaches the
quarantine provider after the deadline performs the purge. That provider still must pass the idle
gate and avoid preemption. A run that cleans only the Go cache does not purge quarantine entries.

**Maintenance history** lists each run with a localized status and trigger. **Incomplete** means the
run stopped before it finished, for example at its time or scan limit, after the cleanup settings changed, or because changed files left the target unmet. History offers **Continue** only when eligible work can be removed now. Files kept because they changed or were used recently are reported as facts and do not make a run incomplete once no further eligible work remains. **Partial** means some cleanup
succeeded before a genuine error. **Failed** means no successful cleanup was recorded. The cleanup outcome strip above the rules shows the latest cleanup result and measured removal when available; **History** expands and focuses that row. The expanded
Go-cache result shows removed and remaining bytes, or an unknown remaining size, with one
explanation per distinct issue. Other providers show their own result facts when available. Skipped
resources are reported separately and do not turn bounded progress into a failure.

**Technical details** opens the original diagnostic message and raw result JSON. It is collapsed by
default. Long diagnostics scroll inside that disclosure instead of widening the page.

Go-cache cleanup uses a separate policy. When managed-cache use is enabled, new host-local
executions share the selected Go build-cache path. The displayed physical size includes Go's `fuzz`
corpus, while the cleanup-eligible size and trigger exclude it.

- The configured size is a cleanup trigger, not a quota. The cache can grow between maintenance
  runs.
- Above the trigger, cleanup targets 75 percent of the trigger (`floor(3 * max_bytes / 4)`). The rule shows the trigger, physical usage and target separately.
- Cleanup permanently deletes eligible build-cache data without a restorable quarantine entry. It
  keeps the cache root and ownership marker, and preserves Go's `fuzz` corpus.
- Cleanup uses UTC modification-hour buckets for deletion order and protects entries modified within the hour before the scan starts. Only critically low disk capacity (less than 10 percent available) may release protected hot entries; it still does not waive the trigger or the opt-in.
- Before deleting a file, cleanup rechecks its parent, mount, identity, size and timestamp. A changed file is kept and counted while other safe candidates are removed. A changed folder, mount or cache root invalidates the scan, so cleanup stops or starts a fresh scan without deleting through the replacement. A scan examines at most 100,000 candidates per pass and may report an incomplete result when it reaches that bound or when protection prevents reaching the target.
- Deleted build-cache data cannot be restored.

When Go-cache management is off and Kandev has no managed cache, the rule shows the safe cache
path Go currently resolves for the host. Turning management on selects that path in the draft;
Save checks that Go still resolves to the same path. If no safe existing cache is available, choose
a separate Kandev cache or use the advanced adoption flow.

The Go-cache policy includes an off-by-default **Allow cleanup while tasks are running** switch.
When enabled, Go-cache cleanup skips task-activity and idle-period checks, but it still waits for
other maintenance runs to finish. Scheduled cleanup still requires scheduling and Go-cache cleanup
to be enabled and the cleanup-eligible size to exceed its trigger. Explicit Go-cache cleanup can
also use this setting without a second force prompt. **Advanced options** holds the external path adoption flow and remains separate from saving the policy draft.

Scheduled Go-only cleanup may continue after a bounded pass with forward progress. After a scheduled run reports only Go budget exhaustion with progress, the scheduler arms a 30-second follow-up and permits at most eight follow-ups per full interval. A full due run supersedes a pending follow-up. Follow-ups run only the Go provider through the existing scheduled activity and mutation gates; they require a matching live session token and recheck the saved settings before dispatch. Continuation stops on no progress, a real error, a policy wake, cancellation or loss of the session, and it is never used to retry a manual request or purge quarantine. A backend restart waits for the next normal interval.

Other cleanup providers keep their existing admission rules. A build can fail if cleanup removes a
file that it needs, and Kandev does not retry the build automatically. A later build can repopulate
the same cache path.

Each full maintenance run also revisits at most 100 Kandev-managed local branches retained when a
task was archived before its work was integrated. Kandev considers only durable rows that still
belong to archived tasks with inactive worktrees; it does not scan branch-name patterns or fetch
remote state. The branch is removed only after the same ownership, liveness, and local integration
checks used during archive cleanup. Remote refs and branches with unpublished or ambiguous work
remain untouched.

![Settings > System > Storage showing the maintenance policy, schedule, workspace cleanup, and folder allowlist.](../screenshots/system-maintenance-policy.png)

Use **Clear eligible** to remove only entries whose deadlines have passed. It reports protected
entries that remain. **Force clear all** requires typing `DELETE ALL NOW` and attempts to permanently
remove every active quarantine entry, discarding restore windows for entries that are successfully
deleted. Safety-validation or deletion failures may leave entries visible and retryable. This
override bypasses only the retention timestamp; path, ownership, state, and filesystem safety
checks still apply.

Workspaces often contain owner read-only directories, such as Bazel outputs or a Go module cache.
On macOS and Linux, permanent deletion and archive cleanup grant owner access (`rwx`) to
service-user-owned directories inside the tree being removed when a permission error occurs, so
they no longer stay in quarantine with a `permission denied` failure. Deletion can still fail for
directories without owner read permission, entries owned by another user, or immutable flags, and
those failures remain retryable. Symlink targets and paths outside the removed tree keep their
permissions.

![Settings > System > Storage showing quarantined resources with restore, delete, and force-clear controls.](../screenshots/system-quarantine.png)

New Go-cache cleanup does not rotate or retain cache generations. Historical Go-cache quarantine
entries created by older versions remain subject to their saved retention deadline and the existing
restore and deletion safety checks.

If a historical Go-cache quarantine payload is already missing, **Delete**, **Clear eligible**, or
**Force clear all** can close its durable entry without changing the live cache. The purge reports
zero deleted bytes for that entry. **Restore** remains unavailable because Kandev cannot prove which
cache contents are currently live.

If scheduled cleanup is disabled, no independent quarantine sweeper runs. Use a quarantine action or
enable scheduling for a scheduled run to purge eligible historical entries.

Archived Git worktrees use the task cleanup worker, not the optional storage schedule. Archive
removes eligible managed worktrees and all local changes during its cleanup attempt, including
untracked and ignored files. Existing worktrees retained under the earlier dirtiness policy are
reconsidered after upgrade without its 24-hour cleanliness delay. Runtime-stop failures, active
borrowers, ownership conflicts, and deletion failures can still defer cleanup.
Active archived worktree paths protect their task workspace from storage quarantine and purge,
including **Force clear all**. An older Kandev version can move an active worktree into quarantine.
If this happens, choose **Restore** to return the workspace to its original path.

The Workspaces policy includes an off-by-default **Remove dependencies from archived or deleted
task workspaces** option. When enabled, a scheduled cleanup or the matching manual action can
recursively remove only these directories from eligible, unprotected Kandev task workspaces:

`node_modules`, `bower_components`, `.pnpm-store`, `.yarn/cache`, `.yarn/unplugged`, `.venv`,
`venv`, `.tox`, `.nox`, `__pypackages__`, `Pods`, and `.gradle`.

The Storage page always shows this exact list next to an information control. Kandev skips missing
directories, never follows symlinks, and does not target ambiguous names such as `vendor`, `target`,
`build`, `dist`, `.cache`, or `.git`. Only archived or deleted workspaces without active or
protected references qualify. This does not change the existing full-workspace lifecycle (seven
days of orphan grace followed by seven days of quarantine retention), and restoring a workspace
after dependency pruning may require reinstalling its dependencies.

Host-wide Docker build-cache and unused-image cleanup remain disabled until you confirm that Kandev
owns a dedicated Docker daemon.
Do not enable those rules on a daemon shared with unrelated workloads.

![Settings > System > Storage showing Docker cleanup controls, cache retention, unused image cleanup, and quarantine safety.](../screenshots/system-docker-cleanup.png)

The top capacity group reports the filesystem containing Kandev home and the service's effective temporary folder. On Unix, it also reports `/tmp` when it resolves to a separate root, with additional rows for extra volumes. Capacity loads independently of the folder analysis and refreshes every 30 seconds while the Host tab is visible, or while the untabbed Storage page is visible when Office is disabled. A warning starts at 80% used; a critical warning starts at 90% used or when no space
is available. Temporary-file operations can fail when this filesystem is full, even if task
workspaces have free space. When Kandev can identify a shared filesystem, the page shows the
relationship and does not add its capacity twice. These measurements do not change temporary
directory or tool-cache settings.

The Storage page also reports **System temporary folders** as a read-only footprint. It measures the
service's effective temporary folder and, on Unix, `/tmp` when it resolves to a distinct folder.
Resolved roots, measured size, and partial or unavailable status are shown. This footprint is
informational and can overlap counted categories, so it is excluded from **Total counted**. It has
no direct cleanup action. The analysis rows use the measured byte
values to order categories from largest to smallest. A decorative bar compares each displayed
measurement with the largest displayed measurement; zero measurements have an empty bar, and
unknown or unavailable measurements have no bar. These bars compare footprints and do not change
**Total counted**, capacity thresholds, or cleanup behavior. Overlapping categories can therefore
appear in more than one row.

A temporary-folder scan that reaches its deadline keeps the sampled bytes, partial status, and
skipped-entry counts. The expanded row shows one timeout explanation and keeps a bounded set of
other diagnostic examples. A timeout does not authorize cleanup or indicate that the sampled size
is a final folder total.

The expanded **System temporary folders** row can show up to 20 largest direct entries for each
selected root. These sizes are apparent regular-file bytes, not allocated filesystem blocks. Sparse
files, hard links, metadata, deleted open files, and reserved blocks can make them differ from the
capacity measurement. Partial entries keep only their observed bytes; unreadable or unvisited usage
is unknown and is not added to the displayed remainder. Names and sizes identify large paths, but
do not identify a task or process. Temporary folders can also contain tool caches, browser profiles,
archives, and test data.

An entry is marked as registered only when its exact path matches this installation's artifact
registry and its owner-only marker validates. Registration alone does not make a file eligible for
cleanup. **Review Kandev cleanup** opens the existing registered-artifact row, where the current
eligibility and confirmation rules remain in effect. It does not start cleanup or pass the selected
entry to a delete action. Reported candidate bytes do not predict how much filesystem capacity
cleanup will free.

The Storage page separately reports **Temporary Kandev files** created by services that need a short-lived
directory under the host temporary root. Each current file is registered in the Kandev database
and carries an owner-only marker in its exact directory. Active files and files created within the
last 24 hours are protected. The **Clean inactive Kandev temporary files** policy is off
by default. When enabled, scheduled maintenance and an explicit review cleanup may move eligible, registered
files into Kandev quarantine. Kandev uses a same-filesystem rename when possible. If the
quarantine is on another filesystem, it stages and verifies a copy before publishing it and removes
the original only after revalidating its identity. An explicit **Clean inactive files** action is
available even when the policy is off. Quarantine entries can be restored during the configured
retention period; this action does not permanently delete them or immediately free disk space.
The action does not inspect or claim arbitrary `/tmp` entries, shared caches, Node or Playwright
caches, preview/CI/dev-harness directories, temporary data belonging to another Kandev
installation, or legacy `/tmp/kandev-agent/*` directories. A missing registry or failed measurement
is shown as unavailable rather than as zero usage. The inherited `TMPDIR`, `TMP`, and `TEMP`
behavior below is unchanged.

Host-local agents inherit the Kandev service's `TMPDIR`, `TMP`, and `TEMP` values unchanged. If the
service leaves them unset, agent tools use their normal operating-system defaults; if an operator
sets them on the service, all host-local agents share those configured locations. This permits
tools whose caches are derived from the temporary directory, such as Node or Playwright tooling, to
reuse cache data across agent instances. Kandev does not create a per-instance temporary root or
claim ownership of arbitrary files in the shared temporary directory. On Unix, keep an explicit
service temp path short enough for local Unix-domain socket paths; an excessively long path can
exceed the platform socket-address limit.

Tasks on the worktree executor also get `KANDEV_TASK_ARTIFACTS_DIR`, the `.kandev-artifacts` folder
in the task directory beside its checkouts. It is opt-in: only tools that read the variable write
there, and temporary-directory settings stay as above. Archiving removes it with the task directory.
Deleting the task removes this folder and leaves your other files beside the checkouts. Choosing to
keep workspace files, or a workspace that another task still uses, preserves it.
To preview an artifact in rich output, pass `.kandev-artifacts/<path>` to `FilePreview`,
even though the folder is beside the checkout. In a task with one repository, you cannot save edits
to an opened artifact. In a multi-repository task, omit `repo` for task artifacts; use it for files
inside a checkout.

Persistent Go build caching is separate: Go's default `GOCACHE` is not derived from `TMPDIR`, and
Kandev injects its managed Go-cache location only when that opt-in Storage setting is enabled. If
Kandev cannot prepare that cache for a host-local execution, the agent still starts without the
managed override. This fallback does not change the saved setting or cache data. Go tools then use
an independently configured `GOCACHE` or Go's normal default; a tool can still fail if that cache
is unusable. Adoption, cleanup, restore, and deletion keep strict path checks and reject unsafe
symlinks.
Scratch cleanup in the inherited temporary directory belongs to the operating system or the host's
temporary-file policy. Archive and delete stop and reap the task's host-local processes, but do not
recursively delete shared temporary files.

Older versions may have left inactive directories under `/tmp/kandev-agent/*`. Storage analysis and
cleanup do not delete this legacy data by name or age. Remove it only through a deliberate
host-administrator procedure after confirming that no live process references the target; stopping
the Kandev service first provides the clearest maintenance boundary.

</details>

## Office run history retention

Open **Settings > System > Storage > Office retention** to manage automatic deletion of old
Office run history. This tab is available only when the Office feature is enabled.
Deletion is enabled by default. The first sweep starts five
minutes after the backend starts or after you enable deletion.

The first sweep for each history table is a preview. It reports the rows that
would be deleted and removes no rows. A later sweep can delete eligible rows.
Deletion is permanent. Back up the database before you enable deletion if you
need to keep old history outside the configured window.

The retention window controls the age of rows that can be deleted. The minimum
per routine and minimum per agent profile controls keep the newest rows for each owner, even
when those rows are older than the window. A floor of zero removes this extra
protection. Run event, route attempt, and skill rows are deleted with their
parent run.

The page shows the current policy, retained row counts, preview results, the
last sweep, and any backlog or errors. Counts continue to update when deletion
is disabled, so you can monitor growth before you enable it again.

To disable automatic deletion:

1. Open **Settings > System > Storage > Office retention**.
2. Turn off **Automatic cleanup**.
3. Select **Save changes**.
4. Check the retention status. It must show that deletion is disabled.

## Database cleanup

Open **Settings > System > Data & Logs > Database** to inspect storage and remove
selected old details without losing recorded usage. Database cleanup is independent
of Office run history retention and is unavailable on non-SQLite engines.

The top of the page shows the database size, the backup size and **Details**.
Select the backup size to open **Data & Logs > Backups**. Backups and recovery
copies are separate and cleanup never deletes backups; upgrade and pre-reset
snapshots share a two-file automatic retention pool, while maintenance snapshots
use their own retention. **Details** shows when sizes were measured,
reusable space, recovery copies, growth between two comparable daily samples,
the database driver, path, WAL, schema version, logical totals and source
status. When logical totals are stale or unavailable, use **Retry measurement**
or **Retry**. Details also stores an optional local size warning for the current
browser, signed-in user and database. It only warns and never starts cleanup.

To run a one-time cleanup:

1. Choose a period (7, 30 or 90 days) or **Custom** for independent category ages.
2. Optionally open **Options** to change which tasks qualify and which data is
   removed. The default scope is finished or archived tasks. **Any inactive task**
   is wider and warns that older unfinished tasks can qualify. Tool results and
   terminal output, historical diffs and completed cleanup job details are
   selected by default. Other types stay off, and types that cannot be safely
   identified on this database are not listed. The Options label shows when your
   choice differs from the defaults.
3. Select **Check what to remove**. The check only reads data, can be cancelled
   and ends with the amount that can be removed. If you change a choice, run the
   check again. **Options changed.** appears after you edit a choice in the
   current visit.
4. Select **Clean up...**. The review lists the size per type and what is always
   kept: conversation text, attachments, task and session identities, summaries,
   costs, models and token usage. **Back up first** is selected by default; to
   continue without a backup you must acknowledge that the removal cannot be
   undone. **Shrink the database file after** is optional and off by default.
   Both show the disk space they need. Shrink runs after the backup, so there
   may be room for one and not the other. **Show details** lists dates, item
   counts, skipped items, the backup folder and how restore works.
5. Confirm with **Remove**. One confirmation authorizes one matching run.
   Progress survives a reload. Backup and cleanup can be cancelled between
   batches; shrinking cannot.
6. The result is one line with at most one next step, such as **Try again** or
   **Retry shrink**. **Details** reports backup, cleanup and shrink separately,
   with the measured database and disk-use changes. A new backup can increase net
   disk use even when cleanup shrinks the database. **Retry shrink** never
   repeats removal. If backup preparation fails, nothing is removed.
7. Select **X** on a finished result to hide it in this browser. The next run
   shows its own result. A running cleanup and a result that offers
   **Retry shrink** cannot be dismissed.

A backup made for cleanup stores the Git history behind old diffs as one pack per
repository, next to the database copy. If the history for some old diffs is
already gone from a repository, the backup is still created and the result says
how many diffs it could not include. If a repository exists but cannot be read,
the backup fails and nothing is removed. A backup made by this version cannot be
restored with an older Kandev version.

Cleanup preserves every recorded usage event and its original attribution, provider,
model, timestamps, token breakdown, costs and pricing inputs. It preserves
conversation prose, attachments, task and session identities, plans, permissions,
and summaries. Active, queued, recently changed and protected work is skipped.
Bounded scans report partial coverage separately from zero, and skipped reasons are
aggregated without exposing content. Existing backups keep their size.

Tool cleanup keeps tool messages, titles, commands, status, timestamps and useful
summaries while removing supported result bodies and generic tool inputs. It also
removes structured results of recognized read-only GitHub tools under the selected
scope and age. GitHub write tools, Kandev tools, unrecognized tools and results that
carry usage or cost evidence stay intact. Historical diff expiry retains turn/file
summaries and applies ownership checks to checkpoint refs and archive objects. Shared
user repositories keep their branches and normal Git maintenance. After expiry, the
turn card keeps its summary and shows that the historical diff is no longer available.
Approvals made before GitHub result removal existed keep their original removal rules
until you save the schedule again; an estimate made before that change is stale and
must be checked again.

Automatic cleanup is off by default and is authorized separately from a one-time
run. The **Automatic cleanup** heading shows an **On** or **Off** badge. After
upgrade, existing history-compaction and history-retention approvals keep their
original scope, cadence and next due time as preserved rules until an administrator
explicitly reviews and replaces them. Each active preserved rule shows its name,
removed categories with ages and next check. Paused preserved rules are summarized
in one line with their count and a **Review** action; when no preserved rule is
active, only that count line and **Review** appear. **Review** opens the schedule
editor, which shows the replacement warning, requires a fresh backup choice and
saves with a revision check. Enabled schedules run every 24 hours while the backend
is running, never schedule shrink, and do not inherit a one-time backup waiver. The
previous cleanup settings remain readable for compatibility and reject changes with
`cleanup_policy_adopted` pointing to the new page. Old bookmark routes redirect to
the owning Database or Backups tab.

### Automatic compression of older detail

On SQLite, Kandev compresses command output above 4 KiB and saved archive diffs
in the background. It does this once a finished or archived task has been quiet
for seven days. Nothing is removed: command output, diffs, costs and usage still
open as before. There is no setting, and PostgreSQL databases are not changed.

Compression pauses while a cleanup, backup or shrink runs. The first pass after an
upgrade works through existing history in small batches. The freed space becomes
reusable inside the database. To make the file smaller, run **Vacuum** after the
first pass, when the reusable space shown on the Database page stops growing.

The first start after the upgrade also replaces several message indexes with
smaller ones. On a database of about 20 GB this can add a minute or more to that
start.

If you return to an earlier version, command output still opens. Compressed
archive diffs show file names and line counts without the changed lines until you
upgrade again.

## Backend delivery retention

Kandev automatically removes redundant backend transport data on SQLite and PostgreSQL.
It preserves canonical messages, tool history, turns, and unresolved recovery evidence.
This cleanup is separate from **Database cleanup** and agentctl journal pruning.

The default payload grace is one hour. Eligible projected event payloads and fully settled prompt payloads expire after this grace.
Cleanup retains compact identities, hashes, outcomes, and settlement evidence.
Independently projected nonterminal output can lose its redundant raw body even when
an older terminal is unresolved or legacy submission bookkeeping is missing. Its
exact committed projection receipt, authenticated cursor and replay hash must survive.
The unresolved terminal and prompt keep their stronger recovery protections.
Recent duplicate receipts remain for up to 24 hours or 10000 events per stream.
After that window, retirement checkpoints reject older events without applying them again.
Each expired receipt is judged on its own evidence. Cleanup removes it when its
own checks pass, even when an earlier event in the stream is protected. Permission
requests, unresolved turns, unknown notifications and events with incomplete
evidence stay stored until the session is deleted. They do not hold later receipts.
A missing, unprojected or recent event still stops the checkpoint.
A lost ACK uses the persisted projected cursor. Cleanup never resends a prompt or a tool action.

Unprojected events, uncertain prompts, pending claims, and incomplete terminal or workflow settlement remain protected.
Archive and Stop preserve this evidence. Explicit deletion retires the session identity and schedules bounded removal of its delivery records.
Protected backlog and canonical history can continue to grow. Retention is not a database quota.

Cleanup starts when the background worker starts, without an initial delay.
Each batch examines at most 200 candidates and 4 MiB of payload. Background event and settled-prompt batches target at most 50 candidates, respecting lower configured ceilings.
Admitted SQL work has a 250 ms deadline. Cleanup checks every phase once per pass, then repeats phases that commit cleanup work or advance discovery through protected candidates, without artificial sleeps between batches. Frontier wrap alone does not repeat a phase. Passes are bounded to five seconds. When productive work remains, the next pass starts immediately; exhausted or busy-only passes wait for the configured idle interval (one minute by default). Errors use bounded retry backoff.

After a batch deadline, that phase retries with half as many candidates, down to one, within the same row, byte and time ceilings. The `agent_delivery.retention.batch_failed` log records the phase, candidate limits and repository error. A failed batch is rolled back and remains a failure in the pass snapshot; successful batches in other phases do not imply that its payloads were removed.
SQLite native writer admission can wait through its existing five-second busy timeout after cancellation.
Stop joins that work before database closure. The 250 ms deadline is not a wall-clock completion promise during contention.
Startup [configuration](configuration.md#backend-delivery-retention) controls grace, replay limits, cadence, and batch size.

When a cleanup run lasts longer than 30 seconds, Kandev shows a closable **Cleaning up the database** notice in the top bar. It shows a percentage and a time estimate once Kandev can count the remaining work. Kandev may use more CPU until the run finishes, and no action is needed. **View progress** opens the **Database** section under **Settings > System > Data & Logs**, which shows the same status to administrators and members. Closing the notice hides it in this browser until the next run. A paused run shows that it will retry automatically.

After a run that lasted longer than 30 seconds, administrators see the unused space in a notice and in the **Database** section when a SQLite database file has at least 1 GiB unused and at least a quarter of the file unused. Kandev never shrinks the file automatically. **Shrink database** asks for confirmation first. The shrink blocks saves until it finishes and cannot be cancelled, so run it when no agents are working. It needs free disk space at least equal to the shrink requirement. When free space is short or unknown, the action stays disabled and says why. The shrink is optional, because Kandev reuses the freed space.

Production structured `agent_delivery.retention.*` logs report aggregate progress, removed bytes, bounded backlog samples, and skip or error reasons.
Development or pprof diagnostics also expose `agent_delivery_retention_*` counters through `/debug/vars`.
There is no production metrics endpoint. A bounded sample is not an exact database-wide total.
Batch logs separate removed receipts from receipts kept as protected evidence, with a bounded reason for each.
Unavailable backlog or age values use `-1`. These counters do not label session identities or contain payloads.

### Delivery retention upgrades and rollback

After upgrade, the normal worker revisits eligible historical payloads in bounded
batches using its persisted scan frontiers. No session reset or manual bookkeeping
deletion is needed. Large backlogs take multiple passes and can take hours of
background work; unresolved recovery evidence and canonical history remain protected.

**Preserve a verified pre-pruning backup before the pruning upgrade.** Removed transport payloads cannot be restored within the live database.
SQLite upgrade backups are verified when created and can be reused for 24 hours,
even after the live database changes. The selected snapshot can be nearly 24
hours old when an upgrade starts. Restoring it discards all database changes
since it was created, including changes accepted after the upgrade. Take a
manual backup before a risky upgrade. For the retention rollout, create and
verify a separate snapshot of the exact pre-pruning database state; the
automatic upgrade backup does not guarantee that point. Backup copying does
not rebuild the database or reclaim free pages; explicit physical compaction
remains separate.
Upgrade and pre-reset snapshots share the newest-two automatic retention pool.
Maintenance snapshots use a separate prefix and retention policy. Copy the
verified pre-pruning snapshot outside the backup directory.
PostgreSQL has no automatic upgrade snapshot. Create a `pg_dump` before the upgrade and verify restoration into an isolated database.

The rollout uses two releases. Release N provides format-1 readers, writers, checkpoints, and deletion fences without a collector.
Release N+1 activates pruning only after the actual Release N artifact passes the pruned-database rollback matrix.
Release N pauses collection and preserves pending deletion jobs until a forward upgrade.
The implementation plan records the artifact digest and required compatibility evidence.
Do not treat a pre-retention binary as a supported rollback reader.
A rollback to that binary requires a verified pre-pruning backup and loses changes after that snapshot.
A restored snapshot cannot prove that external actions did not occur. It never authorizes their automatic replay.

### Delivery retention and disk space

Logical removal makes database space reusable. It does not guarantee a smaller file or secure erasure.
SQLite file shrinkage uses the existing **Vacuum** action or verified offline [CLI compaction](cli.md#database-maintenance).
PostgreSQL operators use normal vacuum or autovacuum for reusable space. The worker never runs `VACUUM FULL`.
WAL, dead tuples, indexes, backups, and retained copies need separate capacity planning.
On platforms that report allocated block counts (excluding Windows), agent runtimes also opportunistically compact a small, mostly empty delivery journal once while idle after they reopen it.
Backups can still contain payload bytes removed from the live database.

## Database operation

Task archive, task or session deletion, transcript pruning, and message compaction preserve accepted [usage accounting](usage-history.md).
This includes native agent usage and accepted external collector observations.
Stored daily summaries and indexed records support reports without conversation or collector-file scans.

Retained accounting includes amounts and source, calendar, organization, and user evidence.
Changes to current ownership or membership do not reassign that evidence.
Unknown or mixed users remain explicit.

Explicit workspace or organization deletion erases the affected retained accounting from the live database.
Backups remain separate retained copies. Restoring an older backup can restore accounting erased after that backup.
External provider records follow their own retention rules.

Five-year benchmark evidence remains pending.
Database and backup capacity planning requires measurements of the deployed workload.

> **Single-owner rule:** SQLite uses one writer connection in WAL mode; only one Kandev backend should own the file. **Factory reset** is destructive and removes managed data after creating a pre-reset backup.

<details>
<summary>Database operation details</summary>

### SQLite

SQLite is the default and is appropriate for a desktop, CLI, service, or single-replica container installation. Kandev uses one writer connection and a read pool in WAL mode. Only one Kandev backend should own the file.

After a WAL reset, Kandev limits the retained WAL file to 64 MiB. Writes can
temporarily grow the WAL beyond that size between resets. This does not change
write durability, checkpoint timing, or the separate database compaction action.

At SQLite startup and before creating a system backup, Kandev reclaims private
`.kandev-backup-*` staging directories when neither the directory nor any direct
entry has changed for six hours. Recent crash debris remains until a later boot
or backup creation. Published backups and other staging prefixes are preserved.

#### Default database continuity and recovery

When no explicit `database.path` or `KANDEV_DATABASE_PATH` is set, startup
checks `<home>/data/kandev.db` and the legacy `<home>/kandev.db` before it
creates the current default. If only the legacy database is valid, Kandev
creates a validated snapshot at the current path. It retains the legacy
database and its `-wal` and `-shm` sidecars. Do not remove the legacy files
until you verify tasks and other required data in the current database.

If the current default has no task history and the legacy default has task
history, Kandev stops before modifying either database and reports both paths.
If inspection or snapshot validation fails, startup also stops before creating
the current database. To recover, stop other Kandev writers, preserve both
candidate databases and all sidecars, then set `database.path` or
`KANDEV_DATABASE_PATH` to the database you intend to use and restart. An
explicit path skips legacy discovery. When both defaults contain task history,
Kandev keeps the current default and does not merge the databases. Use a
verified snapshot or a later deliberate recovery procedure to reconcile them.

Open **Settings > System > Data & Logs > Database** to see the storage summary. Select **Details** for database driver, path, size, WAL, schema version, logical totals, source status, and the newest modification time among regular entries in the sibling `backups/` directory. That timestamp is a filesystem hint, not proof of a valid snapshot: an unrelated or temporary file in the directory can affect it. SQLite exposes three maintenance actions:

Logical storage totals are measured in the background and shown with their last
measurement time. During the first scan, the page still shows database details
and available maintenance actions. If a refresh fails, the last complete totals
remain visible as stale; select **Retry measurement** when the page offers it.
The logical snapshot is held by the backend for 15 minutes and is lost when the
backend restarts. The page reports the metadata measurement time separately if
the live metadata read could not refresh.

- **Optimize** runs `PRAGMA optimize`. It is quick and updates planner statistics.
- **Vacuum** runs `VACUUM`, compacts the file, and reports bytes reclaimed. It can need substantial temporary disk and can block writes, so run it during a quiet period.
- **Factory reset** is destructive and is described below.

These actions run as background system jobs. Closing the browser does not cancel a job. Check the page or logs for its terminal state before starting another maintenance operation.

Conversation history uses the task database as its source. A storage cutover
can remove the retired conversation journal tables and triggers in one startup
migration, after the normal pre-migration backup. The migration is transactional
and safe to retry after a failed attempt. Stop older Kandev backends before the
upgrade; a mixed old and new writer set is not supported. The cutover does not
run `VACUUM`, so use the existing **Vacuum** action later if you need to reduce
the SQLite file size.

#### Compact SQLite after the conversation upgrade

Compaction is an explicit maintenance operation, separate from backup, migration,
and readiness. Startup does not compact the live database. The pre-migration
snapshot copies SQLite pages into a separate backup, preserving free pages;
it does not shrink the live file.

1. Wait for the upgraded backend to become ready. Check history before proceeding.
2. Copy the verified pre-upgrade backup outside the automatic retention directory
   for rollback. Create and verify a current snapshot to preserve newer work.
3. Schedule a quiet maintenance period and pause agent runs. Ensure sufficient
   free disk space for temporary files, the WAL, and retained backups.
4. Open **Settings > System > Data & Logs > Database** and select **Vacuum**.
   Wait for the job to finish before starting other maintenance or resuming runs.
5. Check the reported reclaimed bytes, `/ready`, and conversation history.
   Existing backup files are not compacted by this operation.

For offline maintenance, stop every backend that uses the database, including
supervised services. Then run the following against the configured SQLite path:

```bash
sqlite3 "/absolute/path/to/kandev.db" 'VACUUM;'
sqlite3 "/absolute/path/to/kandev.db" 'PRAGMA integrity_check;'
```

The integrity check must return `ok` before you restart Kandev. Do not delete
`-wal` or `-shm` files manually. `PRAGMA optimize` and a WAL checkpoint do not
replace compaction. SQLite documents a worst-case requirement of twice the
original database size in additional free space for
[VACUUM](https://www.sqlite.org/lang_vacuum.html).

### PostgreSQL

PostgreSQL is an external, operator-managed database. The Database page shows driver, database-level size, and schema version, but hides SQLite path, WAL, backup time, and maintenance controls. Kandev does not take a pre-migration PostgreSQL dump and the System Backups page is not a PostgreSQL backup/restore facility. Use your platform backup policy or `pg_dump`/`pg_restore`.

One executable pattern, after setting standard `PGHOST`, `PGPORT`, `PGUSER`, `PGDATABASE`, and a secure password source such as `.pgpass`, is:

```bash
pg_dump --host "$PGHOST" --port "${PGPORT:-5432}" \
  --username "${PGUSER:-kandev}" --format=custom \
  --file "kandev-$(date -u +%Y%m%dT%H%M%SZ).dump" \
  "${PGDATABASE:-kandev}"
```

Some releases perform a one-time schema cutover that rewrites ownership tables and drops legacy schema (for example the task-worktree ownership normalization). Before such an upgrade:

1. Take and **verify** a backup. For PostgreSQL use the pattern above. For SQLite, create a manual snapshot from **Settings > System > Data & Logs > Backups** (or `sqlite3` `VACUUM INTO`) and verify it. The automatic pre-migration snapshot is selected during startup and may reuse a snapshot from the previous 24 hours; create a manual snapshot to set a fresh restore point before a risky upgrade.
2. Stop all backend writers during the cutover. Do not run a mixed-version fleet across the upgrade; the migration takes a database advisory lock and aborts on lock timeout without changing the schema or data.
3. Let exactly one schema initializer run and reach a healthy state before starting additional instances.

If the new binary reports a worktree-ownership conflict and exits, stop the
rollout. The cutover is transactional, so the legacy database remains
authoritative. Do not delete ownership rows by hand. Start a compatible
pre-cutover binary to restore service, or deploy the migration hotfix and retry
the upgrade against the unchanged database.

The normalized schema is intentionally incompatible with older binaries. To downgrade, stop all instances and restore the pre-upgrade backup; never start an older binary against a post-cutover database. SQLite restores from the verified manual snapshot created before the upgrade; PostgreSQL restores your verified `pg_dump` backup.

Switching `database.driver` does not migrate data. PostgreSQL and shared NATS remove two single-process data constraints, but they do not make Kandev horizontally scalable: WebSocket subscriptions, execution lifecycle/control state, and task workspaces remain process- or filesystem-local. The current product and supplied deployment validate one backend replica only; do not add replicas based on the database and event bus alone.

### Upgrading past the canonical PR-watch migration

A release that makes GitHub PR watches task-owned instead of session-owned (see
[ADR-2026-08-31-task-owned-pr-watch-identity](../decisions/2026-08-31-task-owned-pr-watch-identity.md))
runs a one-time, idempotent, transactional cleanup of `github_pr_watches`
during SQLite startup, after the existing version-change snapshot described
above. A failed snapshot or a failed migration aborts startup before any
destructive change; a database that has already been migrated, or a fresh
install, skips it entirely. The migration only ever removes duplicate rows
for the same task/repository/branch (keeping the newest check/comment/review
status and any discovered PR number) and rows orphaned by a deleted task or a
detached repository; it never removes normal conversation messages, snapshots,
or plans, and Review-task monitoring survives the originating session's
completion.

To upgrade safely:

1. Take and verify a SQLite backup as described above (manual snapshot from
   **Settings > System > Data & Logs > Backups**, or `sqlite3` `VACUUM INTO`).
   The automatic pre-migration snapshot is selected during startup and may
   reuse a snapshot from the previous 24 hours; create a manual snapshot for a
   fresh restore point before a risky upgrade.
2. Stop all backend writers before starting the new binary; do not run a
   mixed-version fleet across the upgrade.
3. Start exactly one instance of the new binary and let it reach a healthy
   state. Check **System > Status** or `/health`, then spot-check a task that
   has an open pull request and a Review-stage task whose originating session
   already completed: both should still show a monitored PR.
4. Optionally, after confirming health, run `kandev maintenance database`
   (dry run first) to review and, if desired, reclaim storage from the
   superseded rows the migration and prior duplicate polling left behind; see
   [Database maintenance](cli.md#database-maintenance) for its full dry-run,
   execute, compact, and rollback behavior. The maintenance command never
   deletes ordinary human/agent conversation messages, and its own retention
   deletes still require an explicit `--execute` plus a verified backup
   independent of the migration's own snapshot.

If startup aborts during the migration, the pre-migration snapshot in
`backups/` is untouched and the live database was never partially modified:
restore from that snapshot only if you need to run an older binary again,
otherwise fix the reported cause and restart the same new binary; the
migration is safe to retry because it is idempotent.

</details>

## SQLite backups

<details>
<summary>Backup details</summary>

Open **Settings > System > Data & Logs > Backups**.

1. Click **Create snapshot**. Kandev runs SQLite `VACUUM INTO`, including committed WAL frames, writes into a private temporary directory, then atomically publishes the snapshot to `manual-<nanoseconds>.db`.
2. Wait for the manual row to appear. The browser waits up to 15 seconds; on a large database the backend job can continue after that UI timeout, so reload before retrying.
3. Download the snapshot and copy it off the host.
4. Back up the matching `<home>/data/master.key` with owner-only access. It is required to decrypt stored secrets and verify outstanding default managed Git capabilities. If Kandev cannot load a valid 32-byte key at startup, it tries to generate and save a replacement; a replacement does not restore access to data signed or encrypted with the old key.
5. If canvases are enabled, copy the matching `<home>/plugins/webapps/` artifact directory.
6. Separately preserve unpushed Git work, executor/provider state, service configuration, and required CLI login files.
7. Restore into an isolated instance and verify tasks, workflows, secrets, repository references, and canvas releases before calling the backup tested.

Manual snapshots are never automatically pruned. When the recorded Kandev application version changes, or when a legacy database has user tables but no stored application-version metadata, Kandev selects a pre-migration `kandev-<stored-version-or-pre-meta>-<timestamp>.db` before repository schema initialization. If a valid automatic snapshot was completed in the previous 24 hours, Kandev reuses it without changing its age or contents. Restoring it later discards all changes made since the original snapshot, including work accepted after the upgrade; create and verify a manual snapshot before a risky upgrade to set a fresh restore point. If a new snapshot cannot be created or verified, SQLite startup stops, so keep the backup directory writable and leave enough free space. Kandev then attempts to retain the two newest automatic `kandev-*.db` upgrade and pre-reset files, but pruning is best-effort and a failed delete does not abort startup. A missing file invalidates its database's reuse receipt and causes a new snapshot on its next upgrade. Maintenance snapshots use their own prefix and retention policy. The two-file pool does not apply to `manual-*` files; monitor and delete obsolete manual files yourself.

For a cold copy of the complete default Kandev home on a user-service installation:

```bash
kandev service stop
tar -C "$HOME" -czf "$HOME/kandev-state-$(date -u +%Y%m%dT%H%M%SZ).tar.gz" .kandev
kandev service start
```

Adapt the source for a custom `--home-dir`. This archive still does not include external PostgreSQL, remote executors, provider objects, or CLI credentials stored elsewhere in the operating-system home.

</details>

## Restore and recovery

> **Restore warning:** Stop or finish active sessions, relaunch Kandev after restoring, and reconcile worktrees, containers, pull requests, credentials, and other external state before restarting automation. A database restore does not roll those systems back.

<details>
<summary>Restore details</summary>

### Duplicate environment preservation during upgrade

Startup keeps one active environment per task while preserving proven
repository inventory and Git snapshot history before it removes duplicate
rows. Only exact compatible worktree ownership is transferred. Conflicting
slots, resource handles or recovery records stop initialization and roll back
the healing transaction. Keep the original database and its matching runtime;
do not remove rows or recovery claims to force startup.

### Restore a System snapshot

The UI flow applies to the configured SQLite path:

1. Stop or finish active agent sessions and preserve unpushed work.
2. Open **Settings > System > Data & Logs > Backups**, choose **Restore**, type `RESTORE`, and confirm.
3. Kandev copies the selected snapshot to `<configured-database-path>.new` and checks the staged SQLite file for integrity. If the snapshot is damaged, truncated, or not a SQLite database, the job fails, removes the staged copy, and leaves current data and database-backed work available without requiring a restart. After verification succeeds, Kandev stops scheduling, active executions, and database-backed workers, validates the SQLite checkpoint result, and closes the pool. It then quarantines the configured database and its `-wal`/`-shm` sidecars before installing the staged file. If installation fails, Kandev restores the quarantined files. The restore job remains available long enough to report `restart_required` before process shutdown.
4. Keep the restore dialog open if the connection drops. It can check the result after reconnecting, even while the database is closed. Once the restore succeeds, click **Restart Kandev** if available. Otherwise, quit and relaunch Kandev manually. The backend must restart before database-backed work resumes.
5. Check `/ready`, **System > Status**, database schema version, secrets, and representative tasks.

Restore does not roll back worktrees or remote/provider state. A database may therefore refer to files, containers, pull requests, or credentials from a different point in time. Reconcile them before restarting automation.

### Restore PostgreSQL

Stop every Kandev backend using the database, then follow your database provider's point-in-time recovery process or restore a verified dump. With the standard PostgreSQL environment variables configured, a destructive replacement pattern is:

```bash
pg_restore --clean --if-exists --no-owner \
  --host "$PGHOST" --port "${PGPORT:-5432}" \
  --username "${PGUSER:-kandev}" --dbname "${PGDATABASE:-kandev}" \
  kandev-YYYYMMDDTHHMMSSZ.dump
```

Restart one backend, allow schema initialization to complete, then validate it as a single-replica deployment. Match the restored data with a compatible Kandev version; Kandev has no automatic database downgrade or validated multi-replica operating path.

</details>

## Factory reset

In **Settings > System > Data & Logs > Database > Database maintenance**, click **Factory reset**, type `RESET`, and confirm. This is SQLite-only. The job:

1. stops the orchestrator;
2. creates `<database-dir>/backups/kandev-pre-reset-<unix>.db` beside the configured SQLite file;
3. drops every SQLite user table while retaining `kandev_meta`;
4. removes managed `worktrees/`, `repos/`, `sessions/`, `tasks/`, and `quick-chat/` trees;
5. requires a manual quit and relaunch.

It does not erase the entire Kandev home: backups, `master.key`, logs, service metadata, installed tools, and external provider state can remain. Pre-reset files cannot be deleted through the Backups delete action, but older automatic snapshots can later age out under the two-file automatic retention policy. Download a recovery copy before further upgrades.

## Logs and diagnostics

Open **Settings > System > Logs** and select **Customize bundle** to create and
download a diagnostic ZIP. Backend and frontend diagnostic evidence are
selected by default; you can add the allow-listed runtime index, and in debug
mode raw and normalized agent-protocol (ACP) evidence. Adding ACP opens an
explicit session picker, with each session's Kandev task title linked for
identification. The archive has source directories and `manifest.json`; inspect
the manifest for requested sources, warnings, captured ranges, truncation, and
loss before treating it as complete.

Standard bundles do not read stored chat transcripts, session messages, or agent messages. Backend evidence covers startup, lifecycle, API, executor, and error events; frontend evidence covers bounded browser console errors/warnings and diagnostic toast reports. Incidental text already emitted into a backend/frontend log entry is not automatically redacted, so review the ZIP before sharing. The runtime index contains only allow-listed session status and executor metadata.

ACP evidence is a separate, debug-only opt-in. It is limited to one to ten sessions the caller is authorized to view and may contain prompts, responses, tool calls, file contents, MCP data, environment-derived values, and secrets. Collection is on demand from retained host files or reachable executors; unavailable, expired, invalid, or truncated sessions make the archive partial instead of broadening the request or continuously copying ACP frames.

Every launch writes info and above to `<home>/logs/backend-logs.log`; normal and debug stdout show warn and above. `kandev --verbose` also shows info on stdout. `kandev --debug` records debug events in the file and enables ACP message dumps.

The active backend file accepts at most 16 MiB. Before a new entry would exceed that limit, Kandev closes it as `backend-logs-YYYY-MM-DD-NNNNNN.log` and opens a new active file. Active and closed backend files use at most 256 MiB in total. Kandev removes the oldest closed segments when needed, so logging continues and high-volume periods keep the newest evidence. Three UTC days is the maximum file age, not a reserved allocation for each day. Same-day restarts append to the active file, and UTC midnight starts a new active file.

The browser keeps a bounded three-day console history locally and sends it only when an authenticated bundle request asks for frontend evidence. Console calls are not continuously uploaded. Error toasts are reported immediately, but automatic reports remove URL query strings and fragments and use count and byte rate limits. A bundle can be partial if no browser responds, IndexedDB is unavailable, queues shed entries, or byte/profile limits truncate data. Ready bundles expire after 15 minutes; one active job per user and bounded global capacity can return `429` or `503`. Standard bundles cap backend/frontend/runtime sources at 160/80/2 MiB; ACP-inclusive bundles use 96/48/2 MiB plus 96 MiB ACP, with no budget transfer between sources.

Process-manager logs remain useful for live output:

- Linux service: `kandev service logs -f` reads the systemd journal.
- macOS service: the same command tails `<home>/logs/service.out` and `service.err`.
- Docker: `docker logs -f kandev`.
- Kubernetes: `kubectl logs -f deployment/kandev`.

When reporting an incident, record timestamp/timezone, Kandev version and commit from **System > About**, task ID, session ID, executor type, repository/branch, and relevant provider request IDs. Bundles can contain install-wide backend events, full browser URLs, console arguments, and stacks; review them as sensitive data before sharing. Agents can request backend, frontend, or all sources and should search a known task ID exactly before broadening. **System > Licenses** is a generated inventory of shipped npm and Go dependencies, not a runtime health check.

### Capture an agentctl memory profile

When backend profiling is enabled, an administrator can capture the agentctl
process serving a live task session through Kandev. Enable `debug.pprofEnabled`
(`KANDEV_DEBUG_PPROF_ENABLED=true`) for the backend and the same environment
variable for the helper when it starts. `make start-debug` enables diagnostics
for its supervised processes. A helper already running without profiling must be
restarted through its normal owner before it can serve profiles; the capture does
not restart it.

Request `GET /api/v1/debug/agentctl/sessions/<session-id>/heap`, `/allocs`, or
`/memory`. Use the administrator's normal Kandev authentication when enabled.
In a local installation with authentication disabled, the normal local access
policy applies. The selected session identifies the helper process: its profile
covers all sessions in that process and may contain sensitive diagnostic data.
Store captures privately and review them before sharing.

Kandev admits one capture at a time. Heap and allocation profiles are limited
to 64 MiB; memory statistics to 1 MiB. An unavailable helper or disabled helper
profiling returns 503; retry after checking its configuration and running state.
A 429 means another capture is in progress. A 504 means capture timed out. A
completed download includes a content length; if the transfer is interrupted,
discard the partial file and retry. Validate heap and allocation profiles with
`go tool pprof -top <profile-file>` before relying on them.

## Disk use and environment cleanup

**Settings > System > Status** walks `data`, worktrees, repositories, sessions, tasks, quick chat, and the default `data/backups` directory. Results are cached for two hours; **Refresh** forces a new single-flight walk. Permission failures appear as warnings. Backup files outside the resolved home are not included in the total. The displayed total intentionally counts `data/backups` both inside the `data` row and again as the separate `backups` row, so use filesystem or volume metrics for quota enforcement.

Archiving or deleting a task stops active sessions and starts durable asynchronous cleanup. Archive removes eligible managed Git worktrees and their local changes during cleanup, including staged, unstaged, untracked, and ignored files. It does not wait for a clean checkout. Existing worktrees retained under the earlier policy are reconsidered after upgrade without the old 24-hour cleanliness delay. This task cleanup runs independently of optional scheduled storage cleanup. Unpublished and ambiguous local branches remain. Kandev can remove an integrated managed branch. The environment identity remains for later recovery. Delete can also remove the local task branch. Other cleanup can remove a container, the exact Kubernetes Pod, and a Kandev-managed PVC. It keeps an existing claim. It can destroy a Sprite, reap a host-local agent process tree, or stop a remote SSH controller.

SSH cleanup removes the per-session runtime directory. When reclamation is enabled, terminal archive or delete can also remove the SSH task directory, including ignored files and secrets. See the [SSH repository cleanup policy](executors.md#repository-sources-and-cleanup) for the opt-in and safety rules. The task directory remains when reclamation is disabled or Git safety checks skip it; Kandev does not sweep old directories.

Failed cleanup remains retryable across a backend restart. Kandev does not sweep arbitrary files from the shared temporary directory during archive or delete. Existing Kubernetes claims remain for deliberate cleanup. The task can disappear from the UI before cleanup finishes.

**Reset Environment** uses a separate teardown path. Sprites reset first uses the launch-time token reference saved with the task environment, then falls back to the profile's current token. A typed 404 or exact `sprite not found` response from that fallback may refer to another account, so Kandev reports a cleanup error and keeps the environment record for retry. Restore the launch credential or the matching profile token before retrying. See [Executors](executors.md#spritesdev) for the executor-specific lifecycle.

Before archive, delete, reset, or manual cleanup:

1. inspect tracked, untracked, and ignored files in every attached repository;
2. commit and push work that must survive, and record its remote branch or pull request;
3. stop active sessions;
4. use the Kandev action so database and runtime inventory stay coordinated;
5. check logs and the remote provider afterward, because timeout, network, or permission failures can leave a container, directory, or sandbox behind.

Never delete a managed task directory merely because its database row looks terminal. A borrowed environment or pending asynchronous cleanup can still own it.

### Retry an interrupted Worktree launch

Worktree launch gives optional submodule initialization up to 90 seconds per
repository, plus time to stop Git and its child processes. If the step times
out, Kandev logs a warning and can continue with the rest of the checkout.

If a task-local Worktree launch stops before Kandev publishes its repository
inventory, retry the launch. After Kandev confirms the first attempt has no
active owner or consumer, it can preserve the recorded preparation directory
and launch in a new directory. Files in the preserved directory stay there.
Earlier checkouts without a recorded preparation directory still need the
identity evidence described below.

### Recover a preserved Worktree inventory mismatch

If a session resume reports that canonical workspace repository inventory is incomplete, first preserve the checkout exactly as it is. Record its branch and HEAD, and inspect tracked, dirty, untracked, and ignored files. Do not use **Reset Environment**, archive/delete cleanup, `git clean`, worktree removal, or a provider reset as an inventory repair.

For duplicate physical-worktree claims or copied child environments, use the
[offline inventory repair procedure](git-operations.md#repair-inconsistent-worktree-inventory).
It requires an explicit canonical selection and preserves conversations and files.
A successful repair does not complete a pending archive or delete cleanup.

The task-scoped `repair_workspace_inventory` session recovery action is safe only for a Kandev-managed local Git worktree with exactly one missing or stale repository/branch slot. It performs read-only reciprocal Git inspection, hashes the checkout state, compares current database revisions, rejects another active session, changes only the proven inventory row, appends an immutable receipt identity, verifies the checkout again, durably records monotonic matching post-repair evidence on that receipt, and resumes once through the ordinary validator. Retrying the same operation requires the same idempotency key. See [WebSocket API](websocket-api.md#repair-preserved-workspace-inventory) for the request and receipt contract.

Stop and investigate manually when the action returns a conflict. Common causes are multiple unmatched rows, duplicate repository/branch attachments, a moved or symlinked path, a detached or unexpected branch, a missing Git worktree registration, a user-owned local repository, a Docker/SSH/Sprites-only checkout, another active session (including a child sharing the environment), configured external Git clean/process filters, or state that changed during inspection. A conflict is intentionally preservation-first: Kandev leaves checkout files and provider resources untouched and does not fall back to rematerialization.

A fresh or additional-session launch (a brand-new session, `spawn_session_kandev`, or on-entry auto-start) runs this same guarded repair automatically when it hits the identical single-slot mismatch, using a server-derived idempotency key scoped to that session; no manual action is needed. If automatic repair cannot prove a safe single match, the launch fails exactly as it did before this behavior existed, with no orphaned STARTING/RUNNING session and no primary-session change, and the manual `repair_workspace_inventory` action above remains available.

If Kandev commits the inventory row but cannot durably store positive post-repair evidence, the launch or resume remains blocked and retryable. Use the same idempotency key for manual retries; Kandev re-inspects the preserved checkout and proceeds only after it records matching evidence. Once divergent evidence is durably recorded, retries cannot replace it with a match; preserve the checkout and investigate manually.

## Updates

Stable is the default update channel. It resolves signed releases from the public GitHub Releases
API. A verified Kandev-managed npm or npx user service can select **Nightly** in
**Settings > System > Updates**, then use the shared **Save changes** action. Nightly resolves the
public npm `kandev@nightly` dist-tag. The install-wide selection survives restart. Desktop,
Homebrew, system-service, unmanaged, local-checkout, unknown, and invalid-metadata installs stay on
Stable and the page explains why Nightly is unavailable.

The backend checks the selected source once at startup and every six hours, with a 30-second HTTP
timeout, and persists the last successful Stable and Nightly results separately. **Check now**
performs a synchronous request and permits one manual check per process every 30 seconds. Offline,
rate-limited, or registry-failing installations continue to show that channel's cached state.

Nightlies are best-effort daily snapshots. A new version appears only when `main` contains commits
after the latest Stable release and that exact commit has not already been published. Nightlies do
not move npm `latest` and do not create Homebrew, Scoop, Desktop, GHCR, Git tag, or GitHub Release
artifacts.

Configure update alerts in **Settings > Preferences > Notifications > Notification Events**. Select **Kandev update available** for each notification provider that should receive it: Local delivers the in-app update indication and can use an already-granted browser or native desktop notification; System and Apprise use their configured provider transports. Notification routing is independent of the Stable/Nightly release selector. New Local and System providers include this event by default; existing Local and System providers receive it once on upgrade, while existing Apprise providers remain unchanged. Disabling the event for a provider stops that provider's delivery without disabling release checks. Each provider receives a release version at most once; a later version is a new occurrence. Returning from Nightly to a Stable version is an explicit action and does not produce a normal upgrade notification.

Local versioned Kandev release messages follow the application language, including their browser or native desktop notifications.

Before any update, finish or stop active sessions, create and export a database backup plus its master key, preserve unpushed Git work, and read release notes.

- Desktop: use **Settings > System > Updates** when signed updater assets are available; otherwise install the new desktop package.
- Managed npm/npx user service: choose Stable or Nightly, save, check the resolved exact version,
  then use **Apply update**. Apply submits the exact immutable version shown; if a newer channel
  target was cached meanwhile, the backend rejects the stale request so the page can refresh. To
  recover from Nightly, select Stable and apply the shown release. For terminal recovery, an
  npm-managed service runs `npm install -g kandev@latest` and then `kandev service install` with the
  same flags; an npx-managed service runs
  `npx -y kandev@latest service install` with the same flags. Restart afterward. An npx-managed
  service points into npm's transient `_npx` cache and stops working if that cache is pruned; prefer
  `npm install -g` for a durable service.
- Managed Homebrew user service: Stable only. Use **Apply update** when available; otherwise run
  `brew upgrade kandev`, reinstall the service with the same flags, and restart.
- System service: Stable only. Upgrade with the required privileges, reinstall with the same
  service flags, and restart; the UI never applies it.
- Unmanaged CLI: run `brew upgrade kandev`, `scoop update kandev`, or `npm install -g kandev@latest`, then restart the process.
- Transient npx: start the desired release with `npx -y kandev@latest`; this does not update a persistent package.

For a macOS user service with login-shell initialization enabled, an ordinary
reinstall without `--shell` and a supported Apply update preserve the saved
selection. Use `kandev service install --shell=none` to return to direct startup.
If the service was installed with a custom `--home-dir`, repeat its existing
path in the reset command, for example:
`kandev service install --home-dir /path/to/existing/kandev-home --shell=none`.
See [Run as a service](run-as-a-service.md#optional-macos-login-initialization)
for shell startup behavior and recovery.

- Docker/Kubernetes: replace the image and recreate the workload. Do not treat an in-container package install as a durable update.

After restart, verify `/ready`, **System > About**, **System > Status**, the database page, and one non-destructive agent session. Kandev does not perform automatic binary or database rollback. If rollback is necessary, restore a compatible pre-upgrade database and matching application release together.

## Resource metrics

Configure sampling and display at **Settings > Preferences > Appearance > Resource Metrics**. Sampling defaults to CPU, memory and disk percentage every five seconds, backend disk path `/`, and remote environment measurement off. Valid intervals are 1 to 300 seconds; at least one of CPU, memory, disk, CPU temperature, or system load remains selected. System load is the average number of tasks running or waiting for CPU during the last minute; compare it with the host's CPU core count.

**How meters look** offers Minimal, Standard, Numbers and Custom presets, each with a live sample. Minimal shows rings only and reveals numbers on hover; Standard shows letters, rings and percentages; Numbers shows icons and percentages without rings. The selected preset is derived from saved values, and any other combination is Custom. Choosing Custom without changing values keeps its controls open. Custom can show a ring, a percentage or both (at least one stays on), name each meter with letters, icons or nothing, and set up to six characters for CPU, memory and disk when using letters; an empty label shows only the ring. Standard keeps saved custom letters. Turning percentages off hides them beside rings in session meters, the top bar, status bar and phone Status drawer, while readings without a ring (no capacity, temperature, system load) keep their numbers; hovering reveals the metric name and value without opening details, and screen readers keep the value.

**Behaviour** sets **Show session meters** to Always, When busy or Never, turns **Open details on hover** on for session details and machine readings (off, both open on click or keyboard; on, hover shows details and clicking machine readings opens Task Manager) and toggles **Show this computer's usage**. **Advanced** is expanded by default and collapsible: **Measure all running sessions** is a personal setting, while **What to measure**, **Measure every**, **Disk path** and **Measure remote environments** apply to everyone on this Kandev instance. Save changes to apply.

**Show session meters** controls the composer meters for the session you are viewing: **When busy** shows them for qualifying CPU, memory or disk activity, **Always** reserves the live control while waiting, and **Never** removes their space and stops focused demand sampling for that viewer without changing background collection. Labels precede rings, and percentages appear beside rings on desktop but not on phones. When busy, a session appears for at least 0.1 CPU core, 1 MiB/s of combined disk activity, or 5% of effective memory (1 GiB when capacity is unknown). Sustained memory pressure lowers the memory threshold to the smaller of that value and 256 MiB. Idle agent processes, configured MCP servers and their descendants do not reveal the meters from memory alone, though their usage is included in displayed totals. Quiet work hides after ten continuous seconds below half of every applicable threshold without removing background job controls. An unavailable counter is shown as unavailable or waiting, never as zero. Background jobs offer **Resources** when the meters are hidden.

**Show this computer's usage** follows the selected task on the top bar and status bar. Local tasks show host readings; a cloud icon marks readings for the selected remote session. Turn on **Measure remote environments** under **Advanced** to collect machine readings from all remote environments for the status bar, task environment panel, plugins and other existing consumers. That instance-wide switch is separate from session meters and Task Manager: turning it off clears remote status readings to dashes, while authorized focused remote session meters still work and the explicit Task Manager opens with scoped data even when both **Measure remote environments** and **Show session meters** are Never. Closing the Task Manager releases that temporary demand, and neither setting changes. If collection is off, the session disconnects or a sample expires, dashes replace remote readings. A zero is a valid measurement. The task cloud of a remote task shows these readings and machine specifications even when **Show this computer's usage** is off. If collection is off there, choose **Turn on** to open **Measure remote environments**. On desktop, hover shows freshness, recent CPU and memory trends, and storage and capacity details when available only while **Open details on hover** is on. With it on, clicking or activating the readings opens the Task Manager Tasks view and closes the details popover; touch still toggles the popover, and closing the Task Manager returns focus to the readings without reopening the popover. With it off, hovering does not open the popover; click or keyboard opens it. On phones, readings appear in the **System metrics** card in the Status drawer when the status bar is enabled, or from the menu when **Show status bar** is off but resource metrics are enabled. Phone Status also offers **Task Manager**.

While you work in a session, its CPU and memory use appear beside the composer. Open the details to see totals, read and write rates, trends, and the busiest known commands. Safe executable names appear in summaries; full command lines with likely passwords and tokens masked are read only while details are open. **Processes** opens the native Task Manager for that session.

The native **Task Manager** opens from status or machine readings, the phone Status drawer, session details, background jobs, or the configurable **Task Manager** shortcut (Mod+Shift+Escape: Command+Shift+Escape on macOS, Ctrl+Shift+Escape elsewhere). It has **Tasks**, **Processes** and **Performance** tabs, with search collapsed behind a search button and no global environment selector. **Tasks** lists accessible running sessions with task, executor, CPU, RAM and disk columns, sortable headers, expandable rows, **Open task**, and a **Hide idle** toggle; its footer and controls stay unchanged. **Processes** and **Performance** put a searchable session picker at the right of the tab row, showing the task title, executor and session name, plus CPU cores and RAM when known. The picker has no empty option, works with the keyboard, closes on Escape without closing the dialog, and on phones spans a full-width line under the tabs with 44-pixel targets. Switching tabs, hiding the tab or closing releases temporary fast sampling. **Processes** follows the chosen session with its process tree, program name first with dimmed arguments and the full command in the title, PID, CPU, RAM, elapsed time and an **Output** link only for the current authorized run with readable output; the Output column is hidden when no row has output, and a stale or ambiguous selection does not open another run. Its footer shows the selected session's process count, CPU of capacity, RAM of limit and **Open task**. **Performance** places one 1, 5 or 15 minute segmented range control left of the picker and removes the repeated task title header. It shows full-width stacked CPU, RAM and Disk cards with **of N cores** and **of N GB** limits when known, gridlines, and **N min ago** and **now** axis labels; read and write rates both sit inside the Disk card. The three cards fit the dialog at 1440x900 without scrolling. Waiting states appear until counters have a baseline; unavailable sources are explained, and when instance-wide remote status collection is off the panel links to Appearance. Task Manager never changes saved settings.

Collection runs while Kandev is running, whether or not a browser is connected. The host and running sessions allowed by the collection preference are sampled at the configured frequency, and faster (2 seconds) only for what a user is hovering, focusing or inspecting. **Measure all running sessions** is on by default per user: on, all running sessions that user can access are collected in the background; off, a session is collected for that user only while its task is focused or a view inspects it, and only if **Show session meters** is not Never. The background set is the union over users with access, so another user with the setting on can keep a session collected. Host collection is not affected. Changes apply without restart.

History covers the last 15 minutes in backend memory for the host and up to 100 least recently used session sources, under 400 KiB of numeric sample data; nothing is written to the database or disk. A reload, reconnect or newly opened browser seeds the retained trend and keeps gaps where nothing was sampled. A backend restart starts history empty, and deleting a session discards its history. Only numeric readings are retained, never commands, paths or process names. Only authorized viewers receive session readings or history; switching sessions, losing access, disconnecting or an ambiguous execution identity clears affected readings immediately and never substitutes host data. Concurrent viewers share sampling; closing one view leaves other viewers' updates running and returns sampling to the background rate without starting or stopping any workload.

Machine and session trends, values and details are lightweight UI observability. Missing platform APIs, insufficient permissions or an invalid disk path can make individual readings unavailable. Set alerts, retention, CPU/memory limits and disk quotas in the host, container platform or external monitoring stack.

![Settings > Preferences > Appearance showing status-bar and resource-metrics controls.](../screenshots/settings-appearance.png)

## Status bar visibility

The status surface is off by default for each user. Open **Settings > Preferences > Appearance > Status Bar**, enable **Show status bar**, and use the page's shared **Save changes** action. The portable preference applies immediately without restarting Kandev. It shows a 24 px bottom bar on desktop and fine-pointer tablets; phones use native Status controls and an inset Status drawer.

Turning it off removes ordinary status chrome. Resource metrics remain controlled separately by **Show this computer's usage** and move to the existing top-bar fallback when enabled. A saved language-server **Status location** also falls back to the editor toolbar when the status surface is unavailable. Active WebSocket connectivity warnings remain reachable through the warning-only fallbacks described below.

## WebSocket connectivity warnings

Kandev warns when its live WebSocket connection has not recovered for three seconds: yellow means the connection is unstable and reconnecting; after ten seconds the warning turns red, meaning live updates may be stale. When the warning turns red, a **Connection lost** bar also appears above the page. The warning clears as soon as the connection recovers. With **Show status bar** on, the indicator appears in the bottom bar on desktop/tablet and through the existing Status controls on phones. When the preference is off, an active warning still appears beside the sidebar theme control on desktop/tablet and opens a connection-only Status drawer on phones.

When Kandev restarts under an open browser tab, a page you have not used since it loaded reloads once by itself. This includes a tab you closed and reopened. If you have clicked or typed in the page, Kandev keeps it open and shows a **Kandev restarted** bar with a **Reload** button, so you can save or copy your edits first.

## Feature toggles

**Settings > System > Installation controls** exposes stable installation policy once each: **Authentication & users** (off by default, confirmation required before enabling or disabling), **SSH Connection Manager** (on by default; disabling blocks remote SSH launch and recovery while local conversion remains available) and **Canvases** (on by default; its off switch is permanent, though canvas applications stay experimental). These controls retain environment locks, saved overrides, running/requested values and restart guidance.

**Settings > System > Feature Toggles** currently exposes experimental product controls, **Debug mode**, and the **Coordinator level**. Dynamic agent routing is on by default; Inbox is off by default in production and can be enabled with a restart. Saved choices and environment locks survive upgrades. The retired Integrated Control, provider keyword context and both Claude concurrent-input experiments no longer appear; remove their environment variables from deployments, and stale saved overrides remain inert. Failed saves keep the draft for retry.

- **Office mode**: experimental, medium risk, and off in the production profile by default.
- **Unread divider and unread dot**: two per-user settings at **Settings > Preferences > Task Behavior > Conversation**. Both default off and take effect immediately. **Show New divider in transcripts** controls the Slack-style **New** divider; **Show unread dot on tasks** controls the dot on task rows, and, while it is on, **Unread dot hide delay** (default 2 seconds, 0 to 60) sets how long an opened task keeps its dot without delaying read recording. Read-cursor updates run while either is on and that user's transcript view is visible. The backend always projects the unread sessions in the task status summary; the setting only hides the dot. A newly unread session's summary write is held for 1.5 seconds so a prompt read of the displayed session coalesces with it; other summary changes write immediately. A task list load repairs dots that a missed event left stale. In dev mode, the `task_status_summary_unread_flips_total` and `task_status_summary_unread_load_failures_total` counters under `/debug/vars` measure dot changes and failed unread reads.
- **Debug mode**: high risk; enables diagnostic endpoints and agent-message logging that can contain sensitive content.

Office session identity is graduated and always active. Each Office participant
uses its own task conversation, and an agent decision is evaluated against the
calling session. A live `(task_id, agent_profile_id)` pair is guarded
in-transaction on the Office session creation path; pre-existing duplicate rows
are retained and resolved by selection. Two Kandev processes must not write
the same SQLite file. Its runtime toggle and environment variable are retired,
so old false values do not disable participant sessions.

Each toggle or installation control requires restart. A value supplied explicitly by its environment variable locks the UI control and reset; the debug toggle is also locked by explicit legacy/debug-message environment variables. Otherwise the UI stores an override in the database. The page can request restart only when the native local supervisor is available. A normal Unix `kandev` terminal launch is supervised; Desktop, a service, a container, a directly started backend, a deploy preview, or Windows requires a manual application restart.

Status-bar layout is a separate per-user preference. Hold Cmd on macOS or Ctrl
elsewhere while mouse-dragging an item to move it across the desktop/tablet bar.
The backend preserves the layout across reloads and restarts; the phone Status
drawer mirrors it as the saved left sequence followed by the saved right sequence.

## Troubleshooting

| Symptom                                           | Check                                                              | Action                                                                                                                                                                                                                                                             |
| ------------------------------------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `/health` cannot connect                          | Process-manager and launcher output                                | Confirm port ownership, database reachability, writable Kandev home, and required executables; then restart once                                                                                                                                                   |
| `/ready` stays at 503 while `/health` is 200      | Backend startup logs                                               | Process is alive but still wiring routes, seeding the agent registry, or mounting test-harness routes; give it more time before restarting                                                                                                                         |
| Status page says unhealthy while `/ready` is 200  | `/api/v1/system/health` issue IDs                                  | Fix Git, configured GitHub connection, agent discovery, or Linux inotify warning; no GitHub connection configured is not itself unhealthy. Readiness and application diagnostics have different meanings                                                           |
| Stats returns `analytics_busy`                    | Stats response code and `Retry-After` header                       | Wait for the bounded retry or select **Retry** in the failed section. If pressure continues, reduce concurrent Stats loads and inspect backend logs                                                                                                                |
| Stateful reads return `persistence_unavailable`   | `/api/v1/system/diagnostics/persistence`                           | Check the affected store and database health. This is a required-store failure, so resolve it before treating the incident as temporary analytics pressure                                                                                                         |
| Backups page reports a 15-second create timeout   | Reload the backup list and inspect the `backup-create` job/log     | Large `VACUUM INTO` jobs can still finish; avoid double-clicking and ensure free disk                                                                                                                                                                              |
| Backup/maintenance fails on PostgreSQL            | Active driver on Database page                                     | Use `pg_dump`, provider snapshots, and PostgreSQL maintenance; System backup/vacuum/reset is SQLite-only                                                                                                                                                           |
| Restored data looks stale                         | Whether the backend was restarted immediately                      | Quit/restart; do not keep using the old open database connections                                                                                                                                                                                                  |
| Diagnostic bundle is partial                      | `manifest.json` warnings, source status, and loss counters         | Keep a Kandev browser open for frontend capture; use backend-only when browser evidence is unnecessary                                                                                                                                                             |
| Update check returns HTTP 429                     | Time since last **Check now**                                      | Wait at least 30 seconds; background checks retry every six hours                                                                                                                                                                                                  |
| **Apply update** is absent                        | Install mode/method and `<home>/service/install.json`              | Expected for system, unmanaged, local-checkout, or invalid-metadata installs. A managed npm, npx, or Homebrew user service should offer Apply; reinstall it with the same flags to refresh its identity and metadata, or use the manual package-manager flow.      |
| **Nightly** is disabled                           | Install mode/method and `<home>/service/install.json`              | Expected unless this is a verified managed npm/npx user service. Homebrew, Desktop, system-service, unmanaged, local-checkout, invalid-metadata, and unknown installs are Stable-only.                                                                             |
| Nightly check or save fails                       | npm access and cached checked time                                 | Verify access to `https://registry.npmjs.org/kandev`, retry after connectivity returns, or keep/select Stable. A malformed or missing npm `nightly` tag fails closed.                                                                                              |
| Metrics show unavailable                          | OS support, disk path, executor connectivity                       | Select supported metrics and verify permissions/network; the collector reports errors per sample                                                                                                                                                                   |
| Disk total exceeds filesystem expectation         | Separate `data` and `backups` rows                                 | Backups are counted twice in the UI total; use volume metrics for capacity decisions                                                                                                                                                                               |
| Legacy `/tmp/kandev-agent/*` uses disk            | Process inventory and open-file references for the exact directory | This is data from older Kandev versions, not a current Storage resource. Stop Kandev, confirm no live process references the target, then remove only the confirmed-inactive legacy directory through host administration.                                         |
| Archived task's remote resource remains           | Backend, Docker/Kubernetes/SSH/Sprites, and provider logs          | Cleanup is asynchronous and bounded. SSH task directories remain when reclamation is off or Git safety checks skip them. Existing Kubernetes claims are retained by design; for other leftovers, verify work is preserved, then remove the exact resource manually |
| Sprites reset reports that a sandbox is not found | Task environment credential reference and current profile token    | A profile-fallback 404 does not prove that the sandbox is gone; restore the launch credential or matching profile token and retry. If the sandbox was created out of band or no longer exists, ask an administrator to verify and remove the exact resource.       |

## Related pages

- [Configuration](configuration.md); paths, database, logging, NATS, Docker, and security-sensitive environment variables
- [Executors](executors.md); runtime lifecycle, credentials, cleanup, and isolation boundaries
- [Git operations](git-operations.md); branches, worktrees, push, and pull-request behavior
- [Automation and MCP](automation-and-mcp.md); external MCP authentication and deployment trust boundaries
- [Windows support](windows-support.md); Windows-native limitations and supported alternatives
