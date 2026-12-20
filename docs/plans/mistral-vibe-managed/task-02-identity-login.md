---
id: "02-identity-login"
specification_version: 1
title: "ACP session identity and read-only login precedence"
status: pending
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
`ai.mistral.vibe.oidc` entry `cli-oidc:v1:tokens`). Collectors receive only the
credential source kind and usability state, never the value.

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
