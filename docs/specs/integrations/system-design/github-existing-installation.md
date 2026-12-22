---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003
created: 2026-12-22
owners:
  - Kandev
---

# Existing GitHub App installation onboarding

## Purpose and boundaries

Integrations owns provider identity and workspace connection persistence. Extend the existing verified installation flow to handle an App already installed on GitHub. Preserve the boundaries in [ADR 0047](../../../decisions/0047-github-authentication-ownership.md), [workspace-selectable registrations](../../../decisions/2026-07-21-workspace-selectable-github-app-registrations.md), and [host-bound OAuth](../../../decisions/2026-10-14-github-enterprise-host-boundaries.md).

Baseline: `origin/main` at `1ee69808a05c3072e8647aee4b598b28f2c19d71`. The current start service always opens `/apps/<slug>/installations/new`. Its callback requires an installation ID, which an independent OAuth authorization does not supply. The registration catalog, broker, and connection schema already support the intended shared installation.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003` | API and persisted state; Authorization and commit; Compatibility and recovery |

## API and persisted state

Extend authenticated `POST /api/v1/github/app/install/start` with optional numeric `installation_id`. Omitted or JSON null retains the current new-installation flow; a supplied value must be a positive int64. Invalid types and non-positive values return the existing invalid-request error before creating a flow. Retain `workspace_id`, `app_registration_id`, and optional `team_managed` semantics, including management checks against the current destination.

For a supplied ID, return the existing `{url,state,expires_at}` shape, with a host-derived `/login/oauth/authorize` URL using the registration's client ID, exact existing installation callback URI, opaque state, and captured OAuth policy. No installation ID is added to `redirect_uri`. The new branch needs the nonsecret client ID in `AppInstallationConfig`, wired from the existing resolved registration. Do not make client ID a new requirement for the legacy service-only installation fixtures.

Add nullable `target_installation_id BIGINT` to `github_auth_flows`, `AuthFlow`, and `OAuthFlowRequest`. A non-null positive target identifies existing-installation authorization within `AuthFlowKindAppInstallation`; no new kind, enum constraint, table, or second state manager is needed. Preserve `ExpectedInstallationID`: it describes the old destination connection used for stale-write detection, not the new target. Persist the target in every create/read/consume path and every table-rebuild copy path that can affect this table. Old rows remain null; no workspace or registration is adopted or rewritten.

Use the existing owner migration sequence, following [replayable migration guidance](../../../decisions/0027-replayable-schema-migrations.md). Verify fresh, old-schema upgrade, and repeat initialization on SQLite and PostgreSQL. Preserve pending legacy state, hashes, expiry, PKCE material, expectation fields, and consumption status. Update the explicit historical upgrade fixture/manifest as required by persistence conformance, without replacing historical input with a current schema.

## Authorization and commit

1. `Controller` validates the optional start field. `Service.StartAppInstallation` retains workspace access and runtime selection. For targeted starts it holds the existing workspace mutation lock across `AppInstallationService.Start`, including the destination snapshot, management authorization, and flow insertion. Disconnect cannot delete and recreate the destination between snapshot and insertion. Start creates only a short-lived flow and makes no provider requests; legacy starts retain their existing behavior. Mock runtimes use the stored registration client ID, as deployed runtimes do.
2. `OAuthFlowManager` generates and persists PKCE for an App-installation flow with a target when the captured policy requires it. Personal flow policy remains unchanged; GitHub's automatic OAuth-on-new-install retains its current non-PKCE exchange. GHES uses its already established confidential-client policy, with no error-driven downgrade.
3. GitHub returns to the existing registration-specific installation callback. The controller allows an absent `installation_id` to reach the service, but rejects an explicitly malformed/non-positive value. It must not infer a target from a missing parameter. The service atomically consumes matching, unexpired, unused App-installation state and recovers the target and initiating Kandev user from that row.
4. If the stored target is null, require the legacy positive callback installation ID exactly as today. Otherwise use only the stored target; reject a supplied conflicting ID. Exchange the OAuth code with the persisted verifier when required and the exact registered redirect URI. Verify the GitHub user and exact target membership using the existing paginated `UserCanAccessInstallation`, then verify the installation using the selected registration's App client. Do not save the temporary user tokens as a personal connection.
5. Reuse `newInstallationConnection` and `serviceAppConnectionStore.ReplaceWorkspaceConnectionForActor`. This path restores the initiating account, rechecks connection-management authority under the existing mutation gate, compares source/registration/installation/generation expectations, and uses the existing host transition and personal-auth cleanup owners. No parallel connection writer or copy endpoint is introduced. For target-bound attempts, the expectation also carries the existing auth-flow row identity. Native disconnect atomically deletes target-bound installation flow rows, including consumed rows. The final commit gate requires that row still exist, preventing a held callback from reviving after disconnect even when connection absence or generation 1 recurs. Legacy null-target flows retain their existing behavior.
6. Return the existing private result redirect. Read the connection through the native API to establish persisted selection; a redirect alone is insufficient evidence. Suspended installations keep the existing suspended status behavior.

The existing commit owner preserves same-host settings; switching host intentionally uses its established reset/invalidation policy. `team_managed` remains the captured requested/effective setting, subject to current authorization at commit. The independent task Git policy is not changed by onboarding. Existing PAT replacement, personal-auth cleanup, lease validation, and credential-cache behavior remain owned by current transition code; do not duplicate them or claim new global atomicity guarantees.

## Compatibility and recovery

| Path | Policy and result | Proof boundary |
| --- | --- | --- |
| Existing installation on GitHub.com or GHE.com | Direct OAuth with PKCE; exact stored target | Simulated provider HTTP and registered callback tests |
| Existing installation on supported GHES | Existing confidential-client policy and host-derived URLs | Host-policy contract regression; no new GHES compatibility claim |
| Omitted/null target, including upgraded pending rows | Current new-installation URL and mandatory callback installation ID | Legacy start/completion regressions and migration readback |
| Personal OAuth | Separate flow kind, policy, and credential ownership | Existing personal flow regression selection |
| Provider denial/error, missing membership, wrong registration | Error; no connection write | Fake-provider requests plus independent store readback |

Cancellation or leaving GitHub leaves the old connection in place; the unused flow expires normally. A failed consumed callback is not retryable with the same state: start again. A successfully persisted attempt can complete after process reconstruction using the stored target and verifier. Registration/host/generation validation remains mandatory; a flow opened under an older registration generation fails when completed through the replacement runtime. Do not claim provider grants stay valid indefinitely: normal token resolution and signed lifecycle webhooks continue to own subsequent suspension/revocation.

Two workspaces may reference the same registration/installation with separate generations and policies. Disconnect is workspace-local through the existing delete operation; it is not an App uninstall. The integrated test must connect both through actual start/callback writes before disconnecting either, rather than seeding the final connection rows.

The workspace mutation lock is process-local; this fencing assumes the supported single-backend deployment. Start, callback, and disconnect must all run on a compatible backend. An older binary retaining the upgraded database cannot cancel targeted attempts on disconnect. Before reverting to a version without targeted onboarding, stop the backend and keep it stopped for at least ten minutes, the full App-installation state lifetime, before starting the older version. Unused attempts are then expired even if their rows remain; consumed attempts cannot be reused. After upgrading again, start fresh authorizations. This procedure does not require deleting connections or modifying the database.

## Verification and simplicity

Use one vertical work order with early persistence/security checkpoints and a registered HTTP start-to-callback-to-readback journey using a local GitHub fixture. No new runtime, dependency, token service, scheduler, feature flag, or rendered UI is required. An ID supplied only in an unbound callback query would save persistence work but would not preserve the operator's selected target. An OAuth installation picker would avoid manually supplying an ID but adds discovery, temporary-selection state, and UI beyond the accepted initial scope. A direct connection-copy endpoint cannot bootstrap our first connection. A later authorized reuse API can build on the resulting verified connections.

Implementation status and commands live in the [work package](../../../plans/github-existing-installation/plan.md). A real GitHub round trip remains deployment acceptance, distinct from fixture proof. This package neither changes deployment settings nor enables automations.
