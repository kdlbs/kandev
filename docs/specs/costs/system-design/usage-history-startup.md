---
status: current
system: costs
requirements:
  - REQ-COSTS-USAGE-STARTUP-001
  - REQ-COSTS-USAGE-STARTUP-002
  - REQ-COSTS-USAGE-STARTUP-003
---

# Usage history at restart

## Activation (REQ-COSTS-USAGE-STARTUP-001)

Keep the existing repository construction order. In backendapp/main.go capture
runtimeFlagDefaults before provideRepositories for RuntimeOptionsFromAppliedConfig.
Move the single applyStartupRuntimeFlags and validateResolvedFeaturePair calls
to the end of provideRepositories after repos.RuntimeFlags exists and before
usage activation or successful ownership transfer. Preserve coordinator normalization,
failure propagation and cancellation barriers. Retain the original config loader,
runtimeflags.Service.stateFor, profiles.WasApplied and restart-required registry
metadata. Explicit KANDEV_FEATURES_USAGE_HISTORY locks features.usageHistory.
A profile-injected value is a default. Never resolve flags a second time for storage.

In storage.go register analytics cleanup immediately on construction. Keep the
transactional retainer available for deletion and erasure. Delay both
SetUsageHistoryEnabled calls and reconcileUsageHistoryToggle until resolution.
Use the concrete task repository and require analytics toggle and reconciliation
support for both drivers. Fail startup if enabled projection cannot run.
Check cancellation before reconciliation and before starting. Start one
newUsageHistoryProjection per enabled pool at the existing end of construction.
Keep UsageHistoryStop, usageHistoryControl and reverse cleanup wired to that
same instance. On later failure join it before pool close. Restore permanently
closes it even when an E2E pause is held. A late resume cannot resurrect it.
Services still choose SetUsageSource when on and SetLiveUsageSource when off.
Keep disabled Stats and retained Host gates, ordinary ledger recording and
privacy cleanup independent of plugin installation.

## Recovery (REQ-COSTS-USAGE-STARTUP-002)

Reuse [retained history](usage-history.md). Off calls ReopenUsageHistoryAfterDisabledPeriod.
On calls ResumeUsageHistoryAfterDisabledPeriod, which refreshes the high water
and restarts adoption when marked. The marker may survive into enabled startup.
BackfillUsageHistory clears it after adoption. Read native last_key and complete
alongside committed copies, then verify selection, accounting repair, publication
and scoped readback. A marker or absence of debug logs alone proves no effective value.
Keep worker cancellation, bounded transactions, retry and idle behavior. Preserve
[accepted contributions](../../../decisions/2026-12-19-accepted-usage.md),
[ownership](../../../decisions/2026-12-16-codex-usage-ownership.md) and
[adoption](../../../decisions/2026-11-01-usage-source-adoption.md).
No schema, source priority, gap, authorization or erasure changes.

## Session Cost (REQ-COSTS-USAGE-STARTUP-003)

Keep the Host contract stable. Existing plugins recover saved reads with core.
The separate kdlbs/kandev-plugin-session-cost repository owns intermediate feedback.
Its server/plugin.go dispatches verified LiveUsageSource directly for
[history off](../../../decisions/2026-12-11-live-session-cost-without-history.md).
Supplying that field on every enabled call would bypass canonical reads in older builds.

For enabled calls retain server/canonical_usage.go publication validation. Prefer
a readable prior generation with freshness. Distinguish explicit valid Host
preparation from errors and superseded reads before the savedUsageReadOnly return
in sessionUsage. Only for genuine preparation without saved amounts allow an
independent transient estimate. Mixed, unknown, malformed or superseded
publication pages fail closed without an estimate. Host unavailability and
deadlines report failures with actionable retry, never preparation, and only
retain an authorized completed saved result. Resolve the exact current target
through resolveUsageTarget, respect binding and quarantine, check membership and
revalidate before returning. Pending eligibility is insufficient. Off uses the
existing verified action and Host recheck. For a local Codex source it uses the
same bounded single transcript reader rather than an unfiltered CLI report;
directory enumeration is bounded, incomplete or ambiguous discovery fails
closed, and decoy payloads are never read. A custom configured command does not
disable that scoped reader. Missing, non-Codex, or unsupported transcripts
return specific safe availability guidance instead of falling back to an
unscoped CLI scan. Use only a matching authorized cached result or a bounded
target-scoped read in the action deadline. Check the embedded reader's actual
file access. Exclude global toolbar.Request loads, broad CLI fallback,
imports and broad scans from toolbar paths. The planned enabled-only current-target refresh exception is defined in [workflow usage consistency](workflow-usage-consistency.md); it preserves read-only failure and ownership gates. Cancel a
request-owned read with its caller. Avoid starting another read on every poll:
bound estimate cache age and size, reuse fresh observations without minting new
observation times, and refresh stale or explicitly refreshed entries once.
Unsupported or ambiguous input yields specific availability feedback. Never
widen access to obtain an estimate.

Keep saved=false and canonical_pending=true for provisional pending amounts.
Use an additive explicit estimate indicator in the plugin response and validate
it in ui/bundle.js. Keep native cost basis separate. Prefer current authorized
saved data over any estimate. Never mix generations or carry values through
identity changes, denial, invalid publication or erasure. Keep preparation
distinct from unavailability and deadlines in both server and UI state, and make
the retry control's accessible name match its visible label. Use existing
open-only two-second polls under one monotonic 130-second budget per attempt. On
expiry abort outstanding work, clear busy state, prioritize retry feedback over
old pending copy and enable Refresh. Ignore late responses and clean up on close.
Use accessible status text and existing localized controls on both layouts.
