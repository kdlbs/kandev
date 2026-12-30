---
created: 2026-12-22
status: in_progress
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
legacy_specs: []
---

# Implementation Plan: Session Cost recovery

## Overview

Deliver the [requirements](../../specs/costs/requirements/session-cost-recovery.md) in core and kdlbs/kandev-plugin-session-cost from main. First protect cross-batch ownership and verify the provider data, then render it and check the installed package. The 0.11.0 checkpoint recorded a timeout with 3,248 sessions over 197 days. A synthetic reproduction must locate the actual bottleneck.

## Scope

Include restart, import visibility, provider support, freshness, pricing and settings. Exclude #6029, direct edits to live installations, release and external publication. Use isolated synthetic homes and temporary databases.

## Technical approach

Follow the [design](../../specs/costs/system-design/session-cost-recovery.md). Keep plugin sources in the dedicated checkout. Use PLUGIN for its absolute directory, core root as starting directory unless marked plugin. Track plugin SHA, changed files and test results separately. Add actual core edits and tests to scenario inputs during implementation.

| Provider | Authorized local source | Evidence and fallback |
| --- | --- | --- |
| Codex app-server or ACP | bound rollout | match and replay fixture, reject ambiguous identity |
| Claude ACP | verified project and transcript | scoped fixture, native if unavailable |
| OpenCode ACP | verified session store | resumed counter fixture, native if unavailable |
| Remote or unknown | host-authorized native only | no local probe, explain missing coverage |

## ASCII UI preview

UI-01. Session cost, desktop and phone

```text
Desktop   SESSION COST      ≈ $136.29+   [Pin]
          Saved Dec 16   1 unpriced event
          Input                  15M
          Astra               ≈ $44.73+
          [Pricing details]    [Refresh]

Phone     SESSION COST   ≈ $136.29+
          Saved Dec 16     [Pin]
          1 unpriced event
          Astra           ≈ $44.73+
          [Details]     [Refresh]
```

Replace the old separate label row. Keep the amount inline. Details explain saved, temporary, estimated and partial. Empty or denied reads show provider-appropriate guidance. Preserve zero and separate unknown.

UI-02. Settings, desktop and phone

```text
Desktop   Session Cost                             [Open Stats]
          Automatically track usage          Every 10 min [On]
          Import past usage                          [Default]
          Save token counts and costs from local sessions
          in the Kandev database. See trends by day and model in Stats.
          Retrying local read                Attempt 2 of 3
          Last read timed out. Elapsed 6m. ETA unavailable.
          [Activity details]                 [Cancel import]
          > Cost alerts                      > Advanced

Phone     Session Cost            [Stats]
          Track usage                [On]
          Import past usage
          Workspace             [Default]
          Reading local sessions
          [Activity details]
          [Cancel import]
          > Alerts   > Advanced
```

Keep explanation on phone with wrapping. Before save show Save changes. After save offer Import past usage. While running show recent operation, retry and progress. Failed shows Resume. Complete shows final coverage, View Stats and Check for new usage. Gate rebuild under Advanced with confirmation.

## Tests

- AC-COSTS-SESSION-RECOVERY-001.1 · server/import_recovery_test.go · TestImportCheckpoint
- AC-COSTS-SESSION-RECOVERY-001.2 · server/providers_recovery_test.go · TestProviderEstimate
- AC-COSTS-SESSION-RECOVERY-001.3 · server/freshness_recovery_test.go · TestSessionFreshness
- AC-COSTS-SESSION-RECOVERY-001.4 · server/popover_recovery_test.go · TestPartialSessionCost
- AC-COSTS-SESSION-RECOVERY-001.5 · server/progress_recovery_test.go · TestImportProgress
- AC-COSTS-SESSION-RECOVERY-001.6 · server/settings_recovery_test.go · TestSettingsRefresh

## E2E tests

- AC-COSTS-SESSION-RECOVERY-001.2, AC-COSTS-SESSION-RECOVERY-001.3, AC-COSTS-SESSION-RECOVERY-001.4 in test/host-action-smoke.spec.mjs (chromium) and test/mobile-session-cost-action-smoke.spec.mjs (mobile-chrome).
- AC-COSTS-SESSION-RECOVERY-001.1, AC-COSTS-SESSION-RECOVERY-001.5, AC-COSTS-SESSION-RECOVERY-001.6 in test/historical-import-smoke.spec.mjs (chromium) and test/mobile-historical-import-smoke.spec.mjs (mobile-chrome). Add interruption evidence in test/historical-import-scale.spec.mjs on chromium. Use the actual installed package and both SQLite and PostgreSQL for recovery.

## Work orders

- [ ] [Task 01: Resume bounded import work](task-01-import.md)
- [ ] [Task 02: Restore provider-aware session estimates](task-02-providers.md)
- [ ] [Task 03: Trace missing turns and delayed pricing](task-03-freshness.md)
- [ ] [Task 04: Show partial costs in the compact composer](task-04-popover.md)
- [ ] [Task 05: Report real progress and bounded diagnostics](task-05-progress.md)
- [ ] [Task 06: Connect settings and Stats](task-06-settings.md)

## Verification results

Initial implementation evidence is retained below. Review fixes changed shared inputs, so the work orders are open for fresh verification.
Local changes on core 9a08c8c6cb0a and plugin ae25954. The plugin file manifest and checksums are in the work order evidence. All data was synthetic. No release or live installation change.

- Plugin ran `make test`, `make vet check-format`, `make verify-package-host KANDEV_PACK_ROOT="$KANDEV_HOST_ROOT"` and the focused Go recovery tests. The packaged reader also ran against isolated Claude project files and an OpenCode SQLite store.
- Core ran the session mapping, Codex transport, native orchestration, Office recovery and analytics repository tests with `go test -tags fts5`. The host staging, revocation, snapshot retention and accounting repair checks included a disposable PostgreSQL 18.6 database.
- Web ran `pnpm run typecheck`, focused Oxlint and Prettier, and `pnpm exec vitest run components/settings/plugins/use-plugin-config-form.test.ts`. Installed-package Playwright ran Chromium and mobile Chrome with `--grep 'Usage History off|shows source progress|adopts and imports'`. Six cases passed. The import pair ran again using the actual Stats link.
- Earlier browser checks looked for a hidden tooltip label and missed the phone overflow menu. The tests now use the visible panel and More actions. The broader suite also failed in Quick Chat setup and the retention command counter on both devices. These four failures reproduced with the unmodified ae25954 plugin against the same host. They remain open separately.
- The scale check measures synthetic cursor overhead only. No timing or disk extrapolation to a real 43 GiB history. Task 01 remains open for record-level resume within a single transcript that exceeds the read budget. Resume operates at source boundaries. The delayed native event, price correction, Office and Stats tests use separate fixtures. No production session data was repaired.

## Risks

The five-minute failure does not locate the slow operation. Replaying full input on every retry could exhaust the retry limit. A new generation per batch could duplicate shared usage. A missing historical rate cannot safely be guessed.

## Follow-up contract amendment (2026-12-29)

[Workflow usage consistency](../workflow-usage-consistency/plan.md) owns the
new plus-menu entry, production/collection defaults, eligible hover persistence
and selected task/workflow totals. Its work orders and fresh integrated proof
supersede this package only for those changed boundaries. Existing results and
unrelated pending work retain their original scope; they do not prove the new
behavior. Reconcile overlapping edits before implementation.
