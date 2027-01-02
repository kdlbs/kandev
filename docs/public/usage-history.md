---
title: "Token Usage and Retained Costs"
description: "Understand workspace usage totals, retained accounting, attribution, calendars, and incomplete history."
---

# Token Usage and Retained Costs

**Stats > Token usage** explains token use and cost for the selected workspace.
The date range and provider and agent filters apply to the totals, chart, breakdown, details, and
**Copy**. Table pages change the visible rows. They do not limit those totals.

## Exploring token usage

Choose **Models**, **Agents**, **Tasks**, **Sessions**, **Days**, or **Months** to group the
breakdown. Agent rows combine connection types for the same agent and show how many models it used.
Codex and Claude use their built-in names. Other agents use the available display name; if an agent
is no longer available, its canonical recorded ID remains visible.

Select a row to open its details beside the chart and table. On a phone, details open in a sheet
with its own scroll area. Depending on the selected view, details list up to five tasks and models
for the same range and filters. Each list can retry independently. Task links appear when the task
is still available; deleted tasks remain in the accounting but have no link.

**Partial data** opens the same details surface and explains which history, token, or cost evidence
is incomplete. It also identifies usage without a consumption date and multiple currencies. Kandev
keeps different currencies separate, so a combined monetary total and cost per million tokens are
unavailable when the report contains more than one currency.

## Enabling retained usage

Retained usage history is controlled by the `features.usageHistory` release toggle
(`KANDEV_FEATURES_USAGE_HISTORY`). It is on by default in shipped production, development,
and end-to-end profiles. Enabling or disabling it requires a restart.

When it is off, Kandev does not start the retained-history worker, accept new retained rows,
serve the Token usage route, or expose the retained usage Host APIs.
Rows retained before it was turned off stay readable in the database, but the Token usage page
and new collection are unavailable.
Task deletion still detaches live links, and workspace or organization deletion still erases retained rows.

The effective setting has one precedence after a restart: an explicit environment value locks the toggle, a saved Settings override comes next, and configured or profile defaults come last.
Saving the toggle in Settings does not change running behavior until the next restart.
Published usage also feeds the Conversation summary and task Workflow usage. The turn details describe the usage recorded for individual turns.
After upgrading, restart once with Usage history enabled, which is the default unless an explicit false is saved or set in the environment. Kandev resumes interrupted adoption and publishes surviving eligible history in background batches without a toggle cycle, manual data repair, or plugin reinstall.
Missing source data and erased history remain unavailable.
While saved preparation is pending, the Session Cost toolbar prefers a still-authorized last saved result. With a compatible Session Cost plugin release that supports preparation estimates, it may otherwise show a clearly labeled live estimate that never becomes a saved charge; the automatic saved-history recovery described above does not require that plugin release.
If saved usage is unavailable or times out, a compatible Session Cost plugin release says so and offers a bounded retry instead of appearing to prepare indefinitely.

Live estimates with Usage History off become available when Kandev and the
Session Cost plugin both ship support for verified live sources. With those
releases, you can view and refresh estimates for eligible local sessions.

Existing sessions with a recorded transcript ID become available to the Session Cost plugin's
historical import after the one-time adoption migration. Forked sessions, sessions with a
transcript shared across scopes, transferred tasks, and sessions without a transcript ID stay
ineligible, so their transcript totals are never attributed to the workspace.

## Importing existing session history

> [!EXPERIMENTAL]
> Historical import requires the Session Cost plugin and enabled retained usage history, which
> ships enabled by default in production, development, and end-to-end profiles.

Install the Session Cost plugin and enable **Collect statistics** in its settings. Open
**Settings > Plugins > Session Cost**, select a workspace, and choose **Import historical usage**.
The plugin reads the local tokscale history for eligible sessions in that workspace. It imports
all-time totals first, then fills in daily history for known session dates. The settings card shows
the current step, progress, and counts. You can leave the page while an import runs. Imports for
other workspaces wait in a queue, and an interrupted import resumes after the plugin restarts.

The import can read only transcripts that still exist on the machine running tokscale. It does not
rebuild deleted history or read remote transcripts. Sessions without a local transcript and
sessions that cannot be attributed safely are skipped. Their existing retained values remain
available.

## Retained accounting

Kandev saves accepted native agent usage and external collector observations separately from the task conversation.
Archive, task or session deletion, transcript pruning, and tool payload cleanup preserve this accounting.
An archived task keeps its link while the task remains available.
A deleted task or session shows an unavailable label with no navigation link.

Retained accounting can include:

- Input, output, cache read, cache write, reasoning, total, and source-reported token amounts.
- Cost amounts, currency, cost basis, pricing versions, and coverage or freshness indicators.
- Model, provider, agent client, source identifiers, revisions, and digests that identify corrections or repeated records.
- Consumption times, source dates and calendars, coverage intervals, and collection times.
- Captured workspace, organization, user, task, session, turn, and execution identifiers, plus provider conversation or response references.

Accounting does not require saved prompts, responses, source code, task titles, credentials, or personal display names.
Existing backups can contain data removed from the live database.
See [data operations](operations.md#database-operation) for backup and reset behavior.

Kandev keeps captured organization and user evidence with each observation.
Later ownership, membership, or profile changes do not rewrite that evidence.
User attribution comes from saved admission evidence, not the user who opens Stats or a collector account name.

Workspace access still controls retained statistics after task deletion.
When organizations are enabled, a workspace transfer does not give its new organization access to accounting captured by its former organization.
Organization suspension blocks access.

Task cleanup preserves accounting. Explicit workspace or organization deletion erases the affected retained accounting from the live database.
Backups and external provider records follow their own retention rules.

## Sources and collector corrections

Native agent observations and installed collectors can describe the same work.
Kandev selects token and cost evidence independently to avoid adding overlapping representations twice.
Collectors normalize their source data before they submit observations to the shared accounting store.
The same accounting rules apply to each collector.
A later accepted collector correction replaces the earlier revision of that observation after the updated history becomes available.
Repeated delivery does not add the same accepted observation again.

Collector state is for bounded progress markers.
Plugin state must not contain raw transcripts, copied source records, or copies of token and cost amounts.
See the [plugin storage decision table](plugins-authoring.md#storage-decision-table) for the storage contract.

## Tokens, costs, and attribution

The details distinguish these values:

- **Model** and **Provider** identify the supplied model and its provider.
- **Agent client** identifies the client. A client name does not establish a provider.
- **Token user attribution** and **Cost user attribution** describe each selected source independently.
- **Mixed users** means the evidence covers multiple users. **Unknown** means attribution is unavailable.
- **Reported cost**, **Estimated cost**, **Cost unavailable**, or **Mixed cost basis** describes the selected cost evidence.

Unknown provider and user values remain explicit.

Unknown categories remain unavailable. A measured zero remains zero.
Source totals can differ from category totals when a provider uses different token semantics.
Kandev preserves these distinctions and displays large integer amounts without rounding them through JavaScript numbers.

Reasoning can be part of output tokens. Cache reads can be part of input tokens.
Kandev preserves known relationships and the total reported by the source.
Adding all categories can count the same tokens twice.
Sources can also report reasoning separately.
When category relationships are unsupported, the affected reasoning amount or derived rate remains unavailable.

Several provider responses can belong to one Kandev turn.
Native response counts do not establish a user turn total.
Turns remain unavailable unless a source supplies a supported turn aggregate.

Reported cost comes from the selected source's monetary usage record.
Estimated cost comes from a pricing calculation.
Unpriced usage can retain known token amounts while its cost remains unavailable.
A known zero cost remains zero.

Costs keep their original currency. Kandev does not convert currencies or add unlike currencies into one monetary total.
An effective cost rate is available only when complete token and cost coverage supports that calculation in one currency.
Partial or unknown coverage can make the rate unavailable even when some amounts are known.

Coverage describes the source evidence for the selected metric and period.
Known amounts do not establish complete coverage of all providers, sessions, or users.
Token and cost coverage can differ.

## Calendars and lifetime values

Observations with an exact consumption time use the selected browser calendar.
Calendar conversion respects daylight saving changes and fractional UTC offsets.
Coarse daily evidence keeps its original source date and calendar when exact conversion is unavailable.
Details identify that source calendar. A range that overlaps only part of such an interval shows partial coverage.
An interval total does not identify the amount consumed on each day.

Lifetime values without consumption dates remain undated.
They can appear in lifetime breakdowns, but never become invented points on a daily or monthly chart.
Collection time describes freshness. It does not establish when consumption occurred.

## Preparation and saved values

On the first build, **Preparing usage history** means Kandev does not yet have a complete publication.
The page does not substitute a zero or an empty-history result.
During a later rebuild, the page keeps the last complete values and shows **Updating history**.

If a read fails, **Retry** requests the same selected scope again and keeps its saved values visible.
An access denial clears those values.
When a publication changes during a multi-page chart read, Kandev rejects the mixed result and offers a retry.

Stale values remain saved accounting with their last known freshness.
A successful read of saved values does not establish complete current collector coverage.

Older databases migrate in bounded background batches before retained reporting becomes ready.
A history-gap notice means some earlier usage cannot be included.
Evidence can be missing or lack trustworthy workspace and organization ownership.
A rebuild cannot recreate deleted source evidence or supply missing ownership proof.

Before source adoption completes, Kandev blocks task or session deletion if it cannot retain a native usage event.
After adoption completes, deletion can proceed when a gap exists for the event.
Task deletion removes the event, and the workspace keeps a history-gap notice.
You can archive the task while adoption is incomplete.

The phone view provides the same filters, totals, and details.
Open a row to inspect its categories, sources, attribution, and calendar.
Use **Copy** for complete filtered totals, including rows outside the current table page.

## Storage and performance

Kandev stores durable daily summaries and indexed accounting records in the database.
Reports apply range and provider filters, grouping, totals, and pagination in SQL.
Stats reads saved accounting without rescanning conversations or collector files.

Benchmark evidence for five years of history is still pending.
Performance and capacity limits require measurements of the deployed workload.
