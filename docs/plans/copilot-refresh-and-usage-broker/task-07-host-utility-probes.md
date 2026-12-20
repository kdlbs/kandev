---
id: "07-host-utility-probes"
title: "Resolve host probe credentials on the backend"
status: completed
wave: 4
depends_on:
  - "04-copilot-access-delivery"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.3
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 07. Resolve host probe credentials on the backend

## Summary

Use the existing scoped backend store and the Copilot grant resolver for
authorized profile probes. Keep native host discovery and its cache scope.

## In scope

- Consolidate `revealProfileDiscoverySecret` and the equivalent Global
  resolution in `ResolveUtilityProfileEnvironment` on
  `secrets.RevealSelected(ctx, store, id, "")`, using the existing
  user-visible store. Preserve saved and draft definition precedence,
  metadata validation, Global ownership, and existing provider defaults.
  Keep the assignment of scope with the request handlers.
- If an authorized saved Copilot profile supplies a verified workspace
  scope and a grant, use Task 03's resolver. Source the workspace from the
  server-authorized profile and recheck the caller, never from draft,
  environment or grant ID. Carry only the access credential on the
  positively authenticated one-shot host probe and inject it at child
  exec after installer preparation. Apply the same rule to model-option
  resolution. Treat an explicitly selected but unavailable grant as a safe
  probe failure using existing status codes.
- Preserve the host CLI's own login for existing unbound probes and
  trusted updater probes. Derive profile capability cache identity from
  its existing actor and launch context and the grant's safe revision.
  Keep probe and model responses, cached capability data, installer
  snapshots, and log output free of credential values. A managed probe
  may join a concurrent launch's refresh flight after its own authorization.

## Out of scope

- New workspace-selection UI or API fields, changes to utility prompts,
  task-sandbox discovery, and native update-check execution.

## Acceptance

1. A saved or draft Global secret reference resolves for an admitted actor
   through the existing secret store. A foreign or unavailable reference
   fails before launching the probe. Unbound host probes still use their
   existing credentials and produce the same capability response.
2. A workspace-proven Copilot probe and task launch can use the same
   committed access generation. An unscoped caller cannot use this
   reference or obtain capabilities cached for a different actor or grant
   revision. One-shot probes receive only the access token.
3. Real probe and options handlers return bounded model and auth evidence.
   Recorder assertions show that neither invokes task agentctl nor persists
   credential sentinels in response or cache data.

## Verification

Add `TestProfileProbeUsesBackendCredentialAuthority` in the settings
controller and extend `TestManagerProfileProbeAndModelResolutionUseScopedLaunchContext`.
Use an actual host utility probe client with a local subprocess fixture for
the managed App branch. Run the existing probe failure and managed npm
isolation tests. Reuse the exact scope-denial fixture in
`TestFetchProfileDynamicModelsRejectsUnavailableSecretsBeforeProbe`.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/settings/controller ./internal/agent/settings/handlers ./internal/agent/hostutility ./internal/agent/runtime/lifecycle ./internal/agentctl/server/utility ./internal/backendapp -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/settings/controller/profile_discovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/utility_environment.go`
- `apps/backend/internal/agent/hostutility/{profile_probe,types}.go`
- `apps/backend/internal/agentctl/server/utility/{types,handler,acp_executor}.go`
- `apps/backend/internal/backendapp/main.go` for the injected resolver and focused tests

## Dependencies

[Task 04](task-04-copilot-access-delivery.md), including the grant resolver
from Task 03.

## Risks

Some utility callers have no workspace. Giving a missing scope a default
would expose another workspace's grant. Preserve the existing Global-only
behavior in those paths and require trusted saved-profile scope for the
new grant.

## Parallelism

`sequential`

## Inputs

- [Host utility boundary](../../decisions/0002-host-utility-agentctl-for-sessionless-flows.md)
- [Non-session consumer design](../../specs/executors/system-design/remote-agent-credentials.md#sanctioned-enterprise-token-minting)
- `agent/hostutility/profile_capability_cache.go` and `secrets/selected.go`.

## Results

Profile discovery resolves Global references through `secrets.RevealSelected`. Workspace-scoped saved profiles now require the task workspace authorizer. A saved Copilot profile derives its workspace scope from the server-authorized profile, resolves the committed grant, moves the access token out of the shared environment map, scopes the cache by actor, profile, opaque grant identity, safe grant revision, and legacy token fingerprint, and sends it only to the authenticated one-shot child process. Unbound and Global behavior is unchanged. Added authority, revoked-grant, cache, and child-environment tests.
