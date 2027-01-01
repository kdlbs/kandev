---
id: "01-profile-mode"
title: "Profile mode and upstream authorization"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01 — Profile mode and upstream authorization

## Summary

Add a validated, persistent choice to the existing executor profile API.
Provide one pure mode resolver for admission and launch. Refuse per-profile
proxy upstream overrides before saving a profile or starting work.

## In scope

- Add a typed mode and its parser under `internal/executors/authmode`. Read
  presence from `ExecutorProfile.Config`. Accept exactly `managed` and
  `executor`. Reject an explicit blank, padded value, or unknown string.
- Store explicit choices in the existing profile JSON. The REST create,
  update, get, list, and nested executor DTOs already carry `Config`. Use the
  same representation for WebSocket, MCP, and existing profile events.
- If an update omits the mode, preserve the current stored choice even with
  a replacement `config` from an older client. Keep the existing semantics
  for other keys. Preserve the script omission and exact-CAS behaviors in
  `UpdateExecutorProfileWithScriptIntent` and `UpdateExecutorProfileIfUnmodified`.
- Use a read-time default for both new and old rows without the key. Treat
  a nonempty file selection or a nonempty method secret ID as managed
  intent. Accept the credential lists and maps already stored as JSON
  strings. Treat null, empty collections, and empty selections as absent.
  Malformed input must fail validation before it can select the SSH default.
- Let the caller supply whether the concrete profiles declare provider auth
  env. The pure resolver takes no store or environment reader. Without
  managed intent, SSH uses `executor`. Kubernetes, both Docker types, and
  Sprites use `managed`. An explicit mode wins over the inferred result.
- In `Service.CreateExecutorProfile` and `UpdateExecutorProfile`, validate
  the config after owner authorization and before writes or provider calls.
  Use the active actor from `executorCaller`. An owned profile alone
  grants no admin authority. Reject a non-admin `proxy_upstream_url` with
  HTTP 403 and a sanitized error. An admin must use a server route, so
  reject a profile URL as invalid configuration. An edit that removes an
  invalid legacy field can save if the remaining configuration is valid.
- Repeat the upstream check on the final authorized profile in
  `PrepareExecutorAdmission` after actor restoration and before secret
  reads, lease issuance, or allocation. Ensure fresh launch, prepared
  workspace start, and cold resume reach this check for the actual profile.
  For a recorded Kubernetes resume, check again after recorded profile
  selection if the initial admission used a different profile.
  Wrap the refusal in the stable `PROVIDER_MISCONFIGURED` launch class.
  Service and lifecycle can share the class without a task-to-lifecycle
  import.
- In `executor_state.go`, keep the stored profile separate from task and
  session metadata. Clear caller-supplied policy fields at the launch
  boundary. Carry the mode in a typed field in the next work order. The
  parent Kubernetes executor uses `config.auth_mode` for `kubeconfig` or
  `in_cluster`.

## Out of scope

Server route registration, use handles, agent profile gateway changes,
transport provisioning, and changes to plugin-owned profile schemas.

## Acceptance

1. REST create/update/get/list round trip explicit choices. Invalid values
   return 400, invalid upstream overrides are forbidden for members, and
   rejected requests produce no new profile or event.
2. The resolver returns the specified mode for each supported executor and
   handles unset, malformed, and explicit choices without rewriting legacy rows.
3. A direct legacy repository fixture with an upstream override fails the
   real launch admission path for a member. Verify no credential read or
   worker call, including after durable actor restoration.

## Verification

Add the cases below first. Run the same command after the implementation.
Observe each new test in verbose output.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v \
  ./internal/executors/authmode ./internal/task/handlers ./internal/task/service \
  ./internal/task/repository/sqlite ./internal/orchestrator/executor \
  -run '^Test(ResolveExecutorProfileAuthMode|HTTPExecutorProfileAuthMode|UpdateExecutorProfilePreservesOmittedAuthModeAcrossConcurrentSave|ExecutorProfileProxyUpstreamLaunch|CreateExecutorProfileRoundTripsEveryField|UpdateExecutorProfileWritesMutableFieldsAndReportsMissing|ResolveExecutorConfig_AuthoritativeSSHKeys_ClobberTaskMetadata)$')
```

- `mode_test.go:TestResolveExecutorProfileAuthMode` uses each supported
  executor type, a real config JSON value, and an auth-env presence case.
- `executor_profile_auth_mode_test.go:TestHTTPExecutorProfileAuthMode` uses
  registered HTTP routes. Include old update payloads, a reserved key
  already stored, and a member who owns the profile.
- `executor_profile_test.go:TestUpdateExecutorProfilePreservesOmittedAuthModeAcrossConcurrentSave`
  uses the repository write boundary and `ConfigOmitted`. An omitted mode
  must preserve the concurrently saved explicit choice and return it.
- `executor_profile_upstream_test.go:TestExecutorProfileProxyUpstreamLaunch`
  uses the real task service through orchestrator launch. Reuse the
  setup in `executor_remote_selection_integration_test.go`. Use a
  permitted config to verify that the launch can reach the next boundary.

## Files likely touched

- `apps/backend/internal/executors/authmode/`
- `apps/backend/internal/task/service/{service_resources,executor_admission,executor_provider_profiles}.go`
- `apps/backend/internal/task/handlers/executor_profile_handlers.go`
- `apps/backend/internal/task/dto/dto.go` and
  `apps/backend/internal/task/repository/sqlite/executor_profile_test.go`
- `apps/backend/internal/orchestrator/executor/executor_state.go`

## Dependencies

None.

## Risks

- A concurrent config save can restore a stale mode if omission is resolved
  outside the write boundary. Use the existing guarded update or the
  transaction's current row to preserve omission correctly.
- Recorded Kubernetes resume selects its profile by the recorded profile
  ID. Test the stored profile as the authority even if a request names a
  different profile or mode.

## Parallelism

`sequential`

## Inputs

- [Profile mode, scope, and defaults](../../specs/executors/system-design/remote-agent-credentials.md#auth-mode-binding-scope-and-migration)
- [Executor ownership design](../../specs/executors/system-design/per-user-ownership.md)
- `internal/task/service/executor_ownership.go` and
  `internal/task/repository/sqlite/executor_profile.go`

## Results

Implemented.

- Added `internal/executors/authmode` with exact `managed`/`executor` parsing,
  managed-intent detection, the AC-002.3 default matrix, and an explicit
  value that wins over inference.
- Added shared `internal/executors/launchclass.ErrProviderMisconfigured`.
- Executor profile create/update validate `config.auth_mode` after owner
  authorization. Member `proxy_upstream_url` returns 403; an administrator
  value returns 400 because only server routes may select an upstream.
- Config replacement omission passes through the service; the repository
  preserves the mode inside the update transaction after ownership
  serialization and returns the committed config.
- `PrepareExecutorAdmission` re-checks the authorized profile and the
  recorded Kubernetes resume profile, wrapping refusals in
  `PROVIDER_MISCONFIGURED`.
- Tests: `TestResolveExecutorProfileAuthMode`,
  `TestHTTPExecutorProfileAuthMode`,
  `TestUpdateExecutorProfilePreservesOmittedAuthModeAcrossConcurrentSave`,
  `TestExecutorProfileProxyUpstreamLaunch`, and the extended
  `TestCreateExecutorProfileRoundTripsEveryField` pass.

