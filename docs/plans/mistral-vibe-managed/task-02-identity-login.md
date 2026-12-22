---
id: "02-identity-login"
specification_version: 1
title: "ACP session identity and read-only login precedence"
status: in_progress
wave: 2
depends_on: ["01-managed-runtime"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-002
  - REQ-AGENTS-MISTRAL-VIBE-003
system_design:
  - ../../specs/agents/system-design/mistral-vibe-managed.md
acceptance_criteria:
  - AC-AGENTS-MISTRAL-VIBE-002.4
  - AC-AGENTS-MISTRAL-VIBE-002.5
  - AC-AGENTS-MISTRAL-VIBE-003.1
  - AC-AGENTS-MISTRAL-VIBE-003.2
  - AC-AGENTS-MISTRAL-VIBE-003.3
---

# Task 02: ACP session identity and read-only login precedence

## Summary

Expose the stable Vibe unified-session UUID to authorized usage collectors and
implement the read-only Vibe login precedence (process env, keyring
`ai.mistral.vibe` then legacy `vibe`, `$VIBE_HOME/.env`, unexpired OIDC
`ai.mistral.vibe.oidc` entry `cli-oidc:v1:tokens`, with Vibe 3.2.7's
`$VIBE_HOME/oidc_tokens.json` file store as the auto-mode fallback).
Collectors receive only the credential source kind and usability state, never
the value.

## In scope

- AC-002.5 re-authentication launch guard (moved from Task 01): the resolver
  below doubles as the launch-time login check for the built-in agent —
  missing or expired login blocks new Vibe launches, surfaces a
  re-authentication state, exposes no credential, and leaves active sessions
  unchanged.
- Early checkpoint: run one real built-in Vibe session (from Task 01) and
  record the ACP session ID alongside
  `$VIBE_HOME/logs/session/unified/<uuid>/meta.json` `session_id`. If no stable
  mapping exists, implement explicit unavailable attribution and record the
  outcome here before proceeding.
- ACP adapter session-identity mapping per the system design; no guessing from
  Kandev task or session IDs.
- Read-only login resolver with the documented precedence, returning source
  kind and usability state only.
- Expired OIDC produces a re-login-required state; unsupported credential
  stores make only the affected reading unavailable.

## Out of scope

- Writing, rotating, or refreshing Vibe credentials or OIDC tokens.
- Logging or persisting credential values.
- A credential broker or new plugin Host API.
- Plugin repository implementation (companion packages consume these
  contracts).

## Acceptance

- A Vibe ACP session exposes the stable unified-session UUID to authorized
  collectors; an unresolved or mismatched identity makes cost attribution
  unavailable rather than assigning usage to another session.
- An authorized local collector resolves the same API key or unexpired OIDC
  credential as the existing Vibe login without a separate provider credential.
- Collectors never write, rotate, refresh, log, or persist the credential;
  expired OIDC yields re-login required.
- An unavailable or unsupported credential store makes the affected reading
  explicitly unavailable while other providers continue normally.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agent/remoteauth/provider_env.go",
    "apps/backend/internal/agent/credentials/manager.go",
    "apps/backend/internal/agent/credentials/env_provider.go",
    "apps/backend/internal/agent/credentials/file_provider.go",
    "apps/backend/internal/agent/registry/registry.go"
  ],
  "scenarios": [
    {
      "id": "identity",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.4"],
      "setup": "One real built-in Vibe session from Task 01 with its ACP session ID and unified-store meta.json recorded",
      "action": "Resolve the ACP session to the Vibe unified-session UUID, then attempt resolution with a mismatched identifier",
      "expected": "The stable unified-session UUID is exposed to authorized collectors; an unresolved or mismatched identity makes cost attribution unavailable rather than assigning usage to another session.",
      "check": "Checkpoint notes recorded in Results, then go test ./apps/backend/internal/agentctl/server/adapter/transport/acp/... -run 'TestMistralVibe.*Identity' -v",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-identity-login"
    },
    {
      "id": "login-reuse",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-003.1"],
      "setup": "Fake credential sources for each precedence tier: process env, keyring ai.mistral.vibe, legacy vibe, $VIBE_HOME/.env, unexpired OIDC",
      "action": "Resolve the Vibe login through the collector resolver with various tiers present",
      "expected": "The resolver returns the same API key or unexpired OIDC credential source kind as the existing Vibe login, following the documented precedence, without a separate provider credential.",
      "check": "go test ./apps/backend/internal/agent/... -run 'TestMistralVibe.*LoginPrecedence' -v with fake keyring and env fixtures",
      "surfaces": [],
      "owner": "02-identity-login"
    },
    {
      "id": "read-only",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-003.2"],
      "setup": "Resolver with fake keyring, env file, and an expired OIDC entry; log capture enabled",
      "action": "Resolve credentials including the expired OIDC case and inspect all writes and logs",
      "expected": "No credential store is written, rotated, or refreshed; no credential value is logged or persisted; expired OIDC produces a re-login-required state.",
      "check": "go test ./apps/backend/internal/agent/... -run 'TestMistralVibe.*ReadOnly' -v asserting zero store writes and no secret in captured logs",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-identity-login"
    },
    {
      "id": "store-unavailable",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-003.3"],
      "setup": "Credential store unavailable, then an unsupported credential format, with another provider polling normally",
      "action": "Resolve the Vibe login in each failure state while the other provider refreshes",
      "expected": "The affected Vibe usage reading is explicitly unavailable and the other provider continues to refresh normally.",
      "check": "go test ./apps/backend/internal/agent/... -run 'TestMistralVibe.*StoreUnavailable' -v",
      "surfaces": [],
      "owner": "02-identity-login"
    },
    {
      "id": "reauth-guard",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.5"],
      "setup": "Built-in Vibe agent with the login resolver reporting missing, then expired, login while one active Vibe session runs",
      "action": "Attempt a new Vibe launch in each login state",
      "expected": "A re-authentication state is shown, no new session starts, no credential is exposed, and the active session remains unchanged.",
      "check": "Launch-path test with the resolver faked per state (to be written with the guard)",
      "surfaces": [],
      "owner": "02-identity-login"
    }
  ]
}
```

## Verification

```bash
go test ./apps/backend/internal/agent/... ./apps/backend/internal/agentctl/server/adapter/transport/acp/...
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## TDD sequence

1. RED: precedence test with fake sources (env beats keyring beats .env beats
   OIDC); watch it fail.
2. GREEN: minimal read-only resolver.
3. RED: expired OIDC returns a re-login state, not a credential.
4. GREEN: expiry check.
5. RED: identity-mapping test for ACP-to-UUID (after the checkpoint result is
   known).
6. GREEN: mapping or explicit unavailable attribution.
7. Refactor only with tests green; run the full affected package suites.

## Risks

- The ACP-to-unified-session UUID mapping is unproven until the checkpoint
  runs; a mismatch must disable attribution, not guess it.
- Linux SecretService may require `secret-tool` or a dependency; choose the
  smallest existing-pattern option and test it.
- OIDC billing acceptance and tenant headers need proof; collectors must not
  refresh tokens to obtain it.

## TDD evidence

1. RED (resolver): precedence tests failed to compile against the missing
   resolver (`undefined: MistralVibeLoginResolver`); implemented the
   read-only resolver, all precedence/read-only/store-unavailable tests green.
2. RED (launch guard): guard tests failed to compile (`undefined:
   MistralVibeLoginRequiredError`, `unknown field mistralVibeLogin`);
   first GREEN placed the guard early in `Manager.Launch` calling
   `resolveAgentProfile` — all new tests passed, but reading the existing
   suite showed exact `ResolveProfile` call-count assertions
   (recovery_launch_coalescing_test.go, manager_execution_test.go) that the
   extra early resolution would break.
3. GREEN (redesign): the guard moved to the two points where the launch path
   has already resolved the agent type name (`launchInternal`,
   `promoteWorkspaceExecution`), adding no profile resolution of its own.
   All guard tests pass through full `Launch`; the 119 launch-path
   regression tests including the call-count assertions pass unchanged.

## Resume

```json
{
  "progress": "Read-only Vibe login resolver (env > keyring ai.mistral.vibe > legacy vibe > $VIBE_HOME/.env > unexpired OIDC) implemented with Projection() exposing kind+state only, plus the AC-002.5 launch guard: new mistral-vibe-acp launches are refused with a typed MistralVibeLoginRequiredError (sentinel ErrMistralVibeReauthRequired) when the login state is setup_required, reauth_required, or unavailable. Guard runs in launchInternal and promoteWorkspaceExecution after the existing profile resolution, before credential preparation, workspace mutation, runtime allocation, or command building; recovery and interaction paths are never guarded so active sessions are unchanged.",
  "files": "apps/backend/internal/agent/agents/mistral_vibe_login.go, apps/backend/internal/agent/agents/mistral_vibe_login_test.go, apps/backend/internal/agent/runtime/lifecycle/manager_mistral_vibe_login.go, apps/backend/internal/agent/runtime/lifecycle/manager_mistral_vibe_login_test.go, apps/backend/internal/agent/runtime/lifecycle/manager.go, apps/backend/internal/agent/runtime/lifecycle/manager_launch.go, docs/plans/mistral-vibe-managed/task-02-identity-login.md",
  "evidence": "go test ./internal/agent/agents/ ./internal/agent/registry/ ok; lifecycle guard tests 5/5 (6 subtests) pass through full Launch on a NewManager fixture; 119 launch-path regression tests pass including exact ResolveProfile call-count assertions; go vet clean; gofmt clean (2026-12-21, golang:1.26-bookworm container on the build host — the agent container cannot build lifecycle, it needs CGO sqlite). Full lifecycle suite exceeds the 10m default go test timeout on the host; CI remains the full-suite gate.",
  "remaining": "Identity checkpoint ran 2026-12-21 (result recorded below): the ACP session ID is identical to the Vibe unified-store UUID, so no ACP adapter mapping code is needed in core — the host already derives usage targets from session metadata agent-agnostically, and the session-cost plugin resolves the store from the recorded ACP session ID and fails closed on a store whose CURRENT session_id mismatches its directory. Deferred, not implemented in core: AC-003.1 collector wiring inside core (authorized collectors resolve credentials plugin-side — the provider-usage plugin proves the pattern end-to-end) and API/UI surfacing of the re-authentication state (the typed MistralVibeLoginRequiredError exists; no API/UI mapping consumes it yet).",
  "next": "None in core. Optional follow-ups: surface the re-authentication state in the API/UI, and wire an in-core authorized collector to the resolver if one is ever added"
}
```

## Identity checkpoint result (2026-12-21)

One real built-in Vibe session ran on the bespoke kandev-dev stack as a
repo-less quick-chat task (user-approved API credit spend).

- kandev task_id: `9895639b-d335-4d7e-91d2-b98b8da2d397`
- kandev session_id: `5b92d01b-aad1-43cf-8f38-bf567f566d35`
- kandev agent_execution_id: `c114fc68-5d77-4cd8-8f7c-79d59f01feb8`
- ACP session ID, as recorded by kandev in session metadata
  `metadata.acp.session_id`: `b6700971-f1f5-9467-0874-c4e231ccc993`
- Vibe unified-store UUID (`$VIBE_HOME/logs/session/unified/<uuid>/`,
  directory name and `meta.json` `session_id`): `b6700971-f1f5-9467-0874-c4e231ccc993`

**The ACP session ID is identical to the Vibe unified-session UUID.** The
mapping is a direct 1:1 identity, not a derivation: vibe-acp names its
unified-store session with the same UUID it reports in the ACP
`session/new` response, and kandev already records that value in session
metadata. Secondary corroboration: the store's `meta.json`
`environment.working_directory` is `/data/quick-chat/<kandev-session-id>`,
the workspace kandev created for the session.

The agent replied `CHECKPOINT OK` (recorded in the store journal); turn
usage: 16164 input + 33 output tokens, model `mistral-5-0-flash`, mode
`accept-edits`; session state `WAITING_FOR_INPUT` after the turn.

Implementation consequence for the ACP adapter mapping: resolve the
unified-store UUID from the recorded ACP session ID directly, and verify
the store directory exists; if it does not, attribution is unavailable
rather than guessed (per AC-AGENTS-MISTRAL-VIBE-002.4). Landed in the
session-cost plugin (reader verifies the store directory exists and that
its `CURRENT` `session_id` matches the directory name, failing closed on
mismatch); no core adapter change was needed.
