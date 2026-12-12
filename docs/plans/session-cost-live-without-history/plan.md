---
created: 2026-12-11
status: done
requirements:
  - REQ-COSTS-USAGE-IMPORT-005
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
  - ../../specs/costs/system-design/usage-history.md
legacy_specs: []
---

# Keep live Session Cost available with Usage History off

## Overview

Restore the cost and token estimate for the open composer session, including explicit refresh, when Usage History is off.
The [source decision](../../decisions/2026-12-11-live-session-cost-without-history.md) keeps this display independent of the retained accounting APIs.

Reviewed baselines are core main `4f2e0673088c` and [Session Cost #10](https://github.com/kdlbs/kandev-plugin-session-cost/pull/10) at `d5b59232b1e2`. The plugin targets Kandev 0.108.0 today.

## Root cause and evidence

The Host omits `SetUsageSource` with Usage History off. The plugin's `session-usage` action requires the Host's retained current target before it calls Tokscale. The existing `TestSessionUsageActionUnsupportedHostReturnsUpgradeRequiredWithoutReadingUsage` passed on the draft plugin and reproduces the disabled Host's `Unimplemented` response.

The action relay already checks the browser's task and session. The Host also needs to check whether the live transcript belongs to that scope. A retained current-target lookup writes bindings and grants, so it cannot serve as this check.

## Scope and order

- [x] [Task 01. Verify the live source in the Host](task-01-verify-live-source.md). Add the opt-in action context, enforce transcript and caller authorization, and preserve the retained API gates.
- [x] [Task 02. Restore composer cost and refresh](task-02-restore-composer-cost.md). Consume the action context, reuse the existing composer report, and verify an installed package on desktop and phone.

Task 02 follows Task 01. Keep the existing Usage History defaults, provider coverage, retention behavior, and import workflow. The new path covers local transcripts for existing sessions.

## Compatibility and delivery

| Host | Usage History | Composer | Retained usage |
| --- | --- | --- | --- |
| Host with live source context | Off | Live estimate for an eligible session | Unavailable |
| Host with live source context | On | Existing saved and live behavior | Available |
| Kandev 0.108.0 | Off | Existing compatibility message | Unavailable |
| Kandev 0.108.0 | On | Existing saved and live behavior | Available |

The draft plugin pins the Go SDK and package tooling to the same core revision. Before publishing, align the SDK pin and the advertised minimum Host version with the first compatible release so an automatic plugin update cannot remove live cost from an installation with the flag off.

## ASCII UI preview

UI-01. Open the existing Session Cost control in the composer with Usage History off. This view uses the existing desktop and phone detail composition. The phone retains its touch-sized Refresh action. The layout and behavior are required. The amounts and line wrapping are illustrative. Covers AC-005.5 and AC-005.7 to .10.

```text
Current                              Proposed
Session cost                         Session cost                 [Refresh]
Retained usage isn't available.      Estimated cost                         $0.24
                                     Input  4,800   Output  620

Ineligible source
Session cost
Cost can't be attributed safely for this session.
```

The import settings card still reports unavailable retained usage. The live cost panel uses its existing pending and refresh states while Tokscale runs.

## Verification

Task 01 owns the SDK round trip, action access, read-only source checks on SQLite and PostgreSQL, and retained toggle regression. Task 02 owns the plugin action regression, package build, and the installed desktop and phone flows with the flag off and on. Each work order contains its commands and fixture conditions.

## Results

- Plugin baseline passed `go test ./server/... -run '^TestSessionUsageActionUnsupportedHostReturnsUpgradeRequiredWithoutReadingUsage$' -count=1 -v`. The current compatibility response arrives before the plugin reads usage or runs Tokscale.
- Core baseline passed `go test -trimpath -tags fts5 ./internal/backendapp -run '^TestUsageHistoryToggleOffStopsWritesAndKeepsErasure$' -count=1` from `apps/backend`.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
- The SDK, action relay, manifest, and SQLite and PostgreSQL source checks passed on the Host. [Core #5834](https://github.com/kdlbs/kandev/pull/5834) delivers those changes.
- Draft [Session Cost #10](https://github.com/kdlbs/kandev-plugin-session-cost/pull/10) at `5edf631` passed package verification. Eight installed cases passed across the two flag states, including the phone retention case on a focused rerun.
