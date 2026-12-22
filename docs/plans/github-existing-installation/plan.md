---
created: 2026-12-22
status: done
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003
system_design:
  - ../../specs/integrations/system-design/github-existing-installation.md
legacy_specs: []
---

# Implementation Plan: Connect an existing GitHub App installation

## Overview

Implement the onboarding subset of [issue #5966](https://github.com/kdlbs/kandev/issues/5966) as one vertical API-first work order. An operator supplies a known installation ID, follows verified OAuth, and reads back the workspace connection. Repeat separately for another existing workspace. Automatic reuse without another authorization remains later work.

Planning base: freshly fetched `origin/main`, commit `1ee69808a05c3072e8647aee4b598b28f2c19d71`. The design package is uncommitted on `codex/plan-github-existing-installation`. Refresh the intended base before implementation and reconsider only material owning-source changes.

## Decisions and assumption check

- Confirmed: smallest supported existing-installation onboarding fix; one browser authorization per workspace is acceptable for the first PR. Keep one connection per workspace and multiple registered Apps.
- Selected implementation shape: optional known installation ID on the current start API, persisted separately from the destination's old installation expectation. Reuse the existing callback and connection writer.
- Verified: the current start API lacks this option; direct connection PUT rejects App binding; settings copy excludes authentication; workspace cloning and the internal improve-workspace copy helper cannot bootstrap our first connection.
- Existing ownership: extend the GitHub authentication requirement document. Integrations owns credential selection and provider verification; no separate UI or workspace-owned requirement is needed.
- No material product decision blocks planning. This is nonvisual scope: there is no rendered control change, phone layout change, or new locale string. The returned URL opens GitHub and returns to the existing settings route.
- The existing authentication, installation-access-check, and CLI D-Bus packages linked by the requirement retain their historical scope and results; this package adds requirement 003 and does not reopen their completed work.

## Scope

Deliver start request validation, persisted target state, host-policy OAuth authorization, callback verification, the existing replacement path, and focused end-to-end HTTP fixtures. Add an operator example to the public integration guide with placeholders, per-workspace authorization, failure/restart behavior, and the remaining worker-credential acceptance boundary. Public docs are updated during implementation, not to advertise an unimplemented plan.

Deferred: installation discovery/picker, browser-free cross-workspace copy/reuse, automatic retry orchestration, new App registration mechanisms, native external-management API expansion, reconciler/deployment changes, and repository-free managed-worker support. Publication is deferred to a separately authorized PR step; default any new PR to draft under host instructions.

## Technical approach and order

1. Add nullable `target_installation_id` to the existing auth-flow owner. Preserve null for every old row. Extend real create/read/consume paths and PKCE generation. Run the early old-schema/round-trip checkpoint before depending on persisted target state.
2. Extend the current HTTP/service start contract and runtime client-ID wiring. For a target, generate OAuth with the exact existing callback. At callback distinguish modes from consumed server state, not from a browser flag. An absent installation query is accepted only through the target-bound service branch; the old branch still requires it.
3. Verify the GitHub user's exact target membership and selected App's installation through current clients. Reuse actor restoration, final management checks, generation expectations, same-host settings retention, host-change reset, and credential transition owners. Preserve suspended status and keep temporary authorizer tokens separate from My GitHub.
4. Exercise the registered HTTP start/callback/readback path through the real store and local GitHub HTTP fixture. Connect two workspaces before disconnecting one. Reconstruct services between start and callback to prove durable state. Do not seed final connections or manually add a callback installation ID to make the new path succeed.
5. Finish public API procedure documentation and run the combined focused checks once on stable inputs.

No new dependency, runtime, state manager, flow kind, callback route, or configuration owner is required. A new nullable field is justified because query-only selection cannot bind the operator's intent. A picker costs more maintained behavior; a copy endpoint alone leaves first onboarding blocked. No new ADR is necessary: existing identity/registration/host decisions retain their meaning, with the incremental API contract preserved in the design.

| Path | Intended behavior | Verification |
| --- | --- | --- |
| Known installation, GitHub.com/GHE.com | Direct OAuth, persisted target and PKCE | New service/store and registered HTTP tests |
| Known installation, supported GHES | Existing confidential-client policy, fixed host and callback | Host-policy regression, no new provider fallback |
| Omitted/null target | Existing installation URL and code plus installation callback contract | Existing AppInstallation regressions |
| Personal/PAT/CLI | Existing ownership and policy | Affected existing flow and connection tests |
| Provider denial, ambiguity, inaccessible target | Error and no connection replacement | Fixture access/error matrix and store readback |

## Tests and end-to-end evidence

The sole work order owns all criteria `AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1` through `003.7`. Its Scenarios block is the verification manifest. Added tests use the `TestExistingAppInstallation` prefix; executed evidence is recorded in the work order. Existing patterns are `app_installation_service_test.go`, `oauth_installation_access_integration_test.go`, `controller_app_registration_test.go`, `service_management_test.go`, and `store_postgres_test.go`.

The highest-risk history is: start targeting installation B while connection A is current; save another connection (including away-and-back to A); finish the old callback. Expect a stale failure and exact preservation of the latest connection generation. Also revoke management authority while the provider response is held and require the final commit gate to reject it. An early permission check alone is insufficient.

End-to-end here means the registered backend HTTP boundary, persisted OAuth state, fixture provider exchange, native writer, and independent connection readback. No new Playwright journey is needed for unchanged rendered UI. Local fixtures cannot establish GitHub's real redirect behavior, public routing, or worker credential delivery.

## Work orders

- [x] [Task 01: Existing-installation OAuth onboarding](task-01-existing-installation.md)
- [x] [Task 02: One AI-review improvement pass](task-02-review-improvements.md)

## Verification ownership

During implementation, run the exact grouped commands in task 01, including real isolated PostgreSQL migration coverage and the mandatory persistence conformance checks. A missing database or skipped PostgreSQL case is a gap, not a pass. The current Backend Tests workflow has pull_request/main triggers, no top-level paths filter, Backend Static Checks (build/lint/SQL guard), and Backend Postgres (packages) that explicitly includes internal/github and storeconformance with a DSN. These are source-verified coverage paths, not observed checks on this uncommitted package. Fork approval holds and head-specific job selection must be checked when publication is authorized; no local gate is silently moved to CI.

A later separately authorized rollout must verify GitHub really returns code/state for our existing all-repositories installation, read back two workspace bindings, and separately test managed workers. Keep current credentials, profiles, schedules, and automations unchanged during development. Live acceptance is not claimed by implementation fixture success.

## Verification results

Local implementation is verified against `origin/main` at `8d164879` with the task-owned unstaged/untracked diff. The corrected combined affected race suite passed in 5.440s with PostgreSQL enabled and no skips. It includes registered HTTP onboarding, reconstructed service completion, two workspaces/disconnect, target/registration failures, stale and revoked actors, delete/recreate histories, legacy App/personal controls, and SQLite/PostgreSQL schema upgrade/replay.

Required-store conformance passed with `-race`, SQLite and isolated PostgreSQL in 287.350s. The backend build, scoped Go lint (0 issues), SQL portability guard, specification catalog/lint, public docs validation (63 validator tests), formatting and documentation-coverage checks passed. Exact commands, raw proof paths and scenario receipts are in the work order.

Two independent read-only reviewers examined correctness/integration and plan/evidence conformance. Their registration-test and disconnect-lifetime findings were reproduced or corrected, then accepted on targeted reassessment with the passing race evidence. No outstanding actionable findings remain. Real GitHub callback delivery, hosted CI, deployment and managed worker use are unverified. Nothing was committed, pushed, published, deployed or applied to live configuration.

The single AI-review correction batch is locally verified: affected race suite passed in 4.857s with real PostgreSQL and no skips; backend build, correction-file lint (0 issues), DSN guard checks, and docs validators passed. Existing independent correctness and evidence reviewers accepted the delta. Previous persistence conformance and SQL-guard evidence remains applicable because those owners are unchanged. Hosted checks, new-head external review, and live GitHub/worker acceptance remain unverified. Task 02 records the correction receipts; Task 01 retains its historical attempts plus refreshed scenario evidence.

## Risks

- Confusing target installation with the old connection expectation would permit wrong selection or break stale-write protection.
- Making the controller accept missing installation IDs globally without the service's stored-target check would weaken the existing callback contract.
- Fresh-schema-only changes would break upgrades; table rebuilds must preserve target state and pending legacy attempts.
- Existing host-specific OAuth policy must be captured and enforced, without retrying a failed PKCE exchange as confidential OAuth.
- Permissions/provider access can change during a flow. Use current commit authorization and normal downstream revocation owners; do not promise continuous provider authority from one successful verification.
- API-first onboarding still needs a browser round trip for every workspace and does not prove task Git/gh behavior.

## Execution baseline

2026-12-22: refreshed and fast-forwarded to origin/main `8d164879` before production edits. The intervening commit changes only workflow handoff guidance, not GitHub implementation. Implementation remains the agreed single vertical slice. Internal optional start options will carry team management and the target together; existing omitted-option callers retain legacy behavior.

2026-12-22 review refinement: connection deletion resets the old row generation, so the native snapshot comparison alone cannot reject disconnected -> connected -> disconnected or delete/recreate histories. Retain a target-bound flow's row identity through verification; atomically invalidate those rows on native disconnect and check row existence at final commit under the existing workspace gate. This reuses durable auth-flow state instead of adding a workspace version table. Include callbacks already consumed and held at the provider. The original stale-attempt acceptance is unchanged. Fix the wrong-registration test to use a second configured runtime rather than corrupting state.

## AI-review improvement pass

The ready fork PR is [#6092](https://github.com/kdlbs/kandev/pull/6092), based on origin/main `857d68ce`. Task 01 results describe its historical pre-publication candidate. CodeRabbit and Greptile completed reviews of `08d3288f`; cubic exhausted its quota, OpenCode skipped, and Claude delivered no admitted report. The user authorized exactly one consolidated improvement batch.

Task 02 closes the start/disconnect gap by holding the existing workspace mutation lock from targeted start's connection snapshot through flow insertion. Native disconnect and callback commit already use that lock; no new state or abstraction is needed. Mock runtimes must carry the stored registration client ID. Legacy starts retain their existing behavior. Verify both the lock boundary and registered mock OAuth completion.

Older binaries cannot cancel targeted rows. Document a retained-database rollback procedure that stops the backend for the full ten-minute attempt lifetime before starting the older binary. Keep the single-backend assumption explicit. Correct the persistence command block to fail before Go executes when the DSN is absent and export the DSN when present. Preserve Task 01 receipts; task 02 owns the changed inputs and fresh proof. No schema, deployment, permission, workflow, or live setting changes are included.

The summary-only Greptile lint allegation names no rule or location. Run the repository's changed-file lint on the correction inputs and classify it from actual output. No second improvement round or merge is authorized.
