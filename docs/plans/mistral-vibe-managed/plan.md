---
created: 2026-12-20
status: draft
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-002
  - REQ-AGENTS-MISTRAL-VIBE-003
system_design:
  - ../../specs/agents/system-design/mistral-vibe-managed.md
legacy_specs: []
---

# Implementation Plan: Managed Mistral Vibe integration

## Overview

Make Mistral Vibe a built-in managed agent in Kandev and let authorized local
usage collectors reuse the existing Vibe login read-only. The agent system owns
runtime, registry, routing, login, and ACP session identity in the
[requirement](../../specs/agents/requirements/mistral-vibe-managed.md) and
[design](../../specs/agents/system-design/mistral-vibe-managed.md). The costs
system owns the measurement contracts in
[REQ-COSTS-MISTRAL-VIBE-001/002/003](../../specs/costs/requirements/mistral-vibe-usage.md),
implemented by the companion plugin packages
`kandev-plugin-session-cost` and `kandev-plugin-provider-usage`; those packages
validate in their own repositories against the same requirement IDs.

## Scope

### In scope

- Built-in Vibe agent on the native-binary ACP pattern (`vibe-acp` from the
  `mistral-vibe` PyPI package; Vibe is not published on npm, so the npm
  managed-runtime catalogue does not apply — see the ADR).
- Registry and canonical routing for provider ID `mistral-vibe-acp`.
- Re-authentication state when the Vibe login is missing or expired.
- ACP-to-unified-session UUID identity exposed to authorized usage collectors.
- Read-only Vibe login precedence for local usage collectors.

### Out of scope

- Plugin repository implementation (session-cost reader, provider-usage
  billing adapter, UI).
- A new plugin Host API or credential broker.
- OIDC refresh or rotation by collectors.
- Replacing the existing custom-ACP contract in `REQ-AGENTS-MISTRAL-VIBE-001`.

## Technical approach

Task 01 adds the built-in adapter, registry entry, native version probing,
and routing, following the existing native-binary ACP agent contract
(`omp_acp.go`, `goose_acp.go`). Task 02 proves the ACP-to-unified-session
identity mapping and implements the read-only login precedence. Task 02
depends on Task 01 because the identity checkpoint requires a running
built-in Vibe session.

The early checkpoint in Task 02 is blocking for all cost attribution: if the
ACP session ID cannot be mapped to Vibe's unified-store UUID, cost attribution
stays unavailable rather than guessed. Companion plugin packages consume the
identity and login contracts but not core code.

## Work orders

- [ ] [Task 01: Built-in managed Vibe runtime, registry, and routing](task-01-managed-runtime.md)
- [ ] [Task 02: ACP session identity and read-only login precedence](task-02-identity-login.md)

## Implementation progress (2026-12-20)

Task 01 is in progress: the native-binary adapter, registry entry, routing
entry, version probe, read-only release metadata, remote-auth env method, and
capability-matrix entry are implemented with TDD evidence (RED failures
recorded, then green). Open deviation: `InstallScript` returns empty
(externally owned runtime) while AC-002.2 and the system design still mandate
a `uv tool install` script; the spec texts are unamended and the reconcile
direction is a maintainer decision (see the task-01 mechanism note). `go test` passes for
`internal/agent/agents`, `internal/agent/registry`, and
`internal/office/routing`; vet and gofmt are clean. AC-002.5 (re-auth launch
guard) is scoped to Task 02 because an honest login check needs the Task 02
resolver. Remaining in Task 01: a live HTTP MCP handshake check, which needs
a deployed image containing these changes. Full `./internal/agent/...`
verification needs a CGO-equipped environment (this container has no C
compiler). See the task's Resume section for details.

## Cross-repository verification

After all three repositories implement their packages:

1. Start a Kandev session on the built-in Vibe agent; confirm the launch
   command is `vibe-acp` and the probed version matches the installed binary.
2. Run one completion; confirm the live composer shows an estimated cost and
   the retained collector records the same action exactly once.
3. Confirm provider-usage shows `Vibe Code` and `API` as separate windows with
   EUR currency and the billing reset time.
4. Expire the login; confirm re-login states appear and no zero values are
   emitted.

## Risks

- The `vibe-acp` binary must be installed on the executor host (uv tool
  install); discovery reports the agent unavailable until then.
- The ACP-to-unified-session UUID mapping is unproven until the Task 02
  checkpoint runs; a mismatch must disable attribution, not guess it.
- Linux SecretService access may require `secret-tool` or a dependency;
  OIDC billing acceptance needs proof without refreshing tokens.

## Delivery boundary

This change set started as the design package only: requirements, system
design, ADR, and this plan with its work orders. Production code was later
requested explicitly (2026-12-21) and landed on this branch; pushes and PR
publication still require a separate explicit request.
