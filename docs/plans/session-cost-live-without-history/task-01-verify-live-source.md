---
id: "01-verify-live-source"
title: "Verify the live session source in the Host"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-IMPORT-005
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-005.8
  - AC-COSTS-USAGE-IMPORT-005.9
  - AC-COSTS-USAGE-IMPORT-005.10
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
  - ../../specs/costs/system-design/usage-history.md
---

# Task 01. Verify the live session source in the Host

## Summary

Add opt-in live source context to the authenticated task action. Allow this read with Usage History off, before adoption and without creating retained context.

## Scope

- Add an optional action declaration and a backwards-compatible SDK action-context field. Restrict it to a verified task/session action with session usage read permission.
- Resolve the exact source in the shared analytics repository for SQLite and PostgreSQL. Reuse the current session transcript, fork and transfer checks, and existing source guard evidence. Read the stored guards and erasure state without invoking their write paths.
- Use the browser action's identity for authorization. Check the source before dispatch and revalidate it before returning the plugin response. Keep read, write, and worker gating for retained usage at the existing composition boundary.

## Out of scope

New retained APIs, migrations, runtime flags, and alternate transcript providers.

## Acceptance

- The verified action can describe an eligible preexisting or new session before adoption. It returns an ineligible or no-transcript result without revealing a source ID.
- A denied caller, mismatched tuple, fork, recorded transfer, cross-scope source, or erased scope cannot obtain an eligible source. A source change while the plugin handles the action suppresses its response.
- A successful lookup leaves retained rows unchanged. CurrentTarget, historical queries, and Report remain unavailable with the flag off.

## Verification

First add `TestLiveUsageActionContext` for the currently missing SDK payload and `TestReadLiveUsageSource` with the equivalent PostgreSQL matrix. Extend the existing retained toggle test only for a distinct composition regression.

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath ./... -run 'TestLiveUsageActionContext|TestFormatterActionContextWireRoundTrip' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins ./internal/plugins/manifest ./internal/backendapp ./internal/analytics/repository/sqlite -run 'TestLiveUsageActionContext|TestReadLiveUsageSource|TestUsageHistoryToggleOffStopsWritesAndKeepsErasure' -count=1)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="${KANDEV_TEST_POSTGRES_DSN:?set a disposable PostgreSQL DSN}" go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^TestReadLiveUsageSourcePostgres$' -count=1 -v)
```

## Files and risks

- `apps/backend/internal/plugins/action_handlers.go`, `internal/plugins/manifest/manifest.go` under the backend, and `apps/backend/internal/backendapp/services.go`.
- `pluginsdk/types.go` and `pluginsdk/proto/kandev/plugin/v1/plugin.proto`, regenerated wire bindings, and `docs/public/plugins-authoring.md`.
- `apps/backend/internal/analytics/repository/sqlite/usage_history_live_source.go`, source guard checks, and current-target test fixtures. The existing scope writer creates fences. The live read must use a read-only fence check and the existing indexes.

## Results

- The repository regression initially failed because the read-only live source method was absent.
- Regenerated the wire bindings with Buf 1.47.2 and the pinned Go generators. The Make target waited on tool installation, so generation used the same Buf configuration with the prebuilt tools.
- `go test -p=2 -trimpath ./... -run 'TestLiveUsageActionContext|TestFormatterActionContextWireRoundTrip' -count=1` passed in `pluginsdk`.
- `go test -p=2 -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins ./internal/plugins/manifest ./internal/backendapp -run 'TestLiveUsageActionContext|TestReadLiveUsageSource|TestUsageHistoryToggleOffStopsWritesAndKeepsErasure' -count=1 -v` passed on SQLite and PostgreSQL 18.6 in `apps/backend`.
- PR review found that a denied transfer attempt hid live cost. The regression failed before the fix and passed on SQLite and PostgreSQL 18.6 after the live check began requiring a completed transfer. Service tests passed for identity and selector forwarding, repository errors, and unavailable readers.
- The packed SDK check required a minor version bump for the additive action context. With SDK `0.9.0`, `node scripts/release/plugin-sdk.mjs --check`, all 175 release and packaging tests, and `node scripts/pluginsdk/consumer-smoke.mjs --mode local` passed. The stable release workflow will stamp the originating Host version.
- The action regression reproduced a storage failure reported as a missing session. It passed after revalidation began returning HTTP 503 for storage failures and HTTP 404 for inaccessible sessions. Public docs validation passed with the clarified release requirements.
