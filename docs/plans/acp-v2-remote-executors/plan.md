---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-ACP-V2-001
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---


# Implementation Plan: ACP v2 on remote executors

## Overview

Deliver [issue 6441](https://github.com/kdlbs/kandev/issues/6441): offer ACP v2 on
SSH and Remote Docker tasks. One work order changes the eligibility check and
proves the remote paths.

## Cause

`canLaunchACPV2` in `lifecycle/acp_preview.go` accepts only `RuntimeStandalone`.
The original delivery scoped v2 to local tasks; no technical blocker is recorded.

## Findings

| Dependency | SSH and Remote Docker |
|---|---|
| Authenticated control, required by agentctl for v2 (403 otherwise) | Both use a token from the bootstrap handshake. SSH resume rejects a missing token |
| Durable stream ID | Set by the orchestrator for every executor |
| Fresh v1 fallback | Runs inside agentctl next to the agent, independent of the executor |
| Prepared and promoted workspaces | Share `canLaunchACPV2` |
| Helper version | SSH uploads by hash. Remote Docker redelivers the helper when it readopts a container |
| Backend's stored protocol version after reconnect | Only the local executor restores it, but no production code reads it |
| Antigravity | **The issue's patch changes it to v2.** See below |

Antigravity stays on v1 locally only because its launch has an auth policy.
`applyLocalRuntimeCommand` returns no policy for remote runtimes. A temporary probe
with the patch applied gave v1 for local and v2 for SSH and Remote Docker. The v2
adapter always identifies as `kandev`, while Antigravity needs the identity from
`ClientInfoForLaunch`. With an explicit exclusion, all three stayed on v1.

## Scope

### In scope

- v2 eligibility for SSH and Remote Docker, with Antigravity excluded.
- Browser-suite proof for v2, v1 fallback and restart on both executors.
- Public documentation.

### Out of scope

- Local Docker, Kubernetes, Sprites and plugin executors.
- Antigravity on v2.
- Publication is deferred to the assigned PR step.

## Technical approach

In `canLaunchACPV2`, replace the standalone comparison with a small switch over the
three runtimes, and return false when `acpcompat.IsAntigravity` matches. The cold
and promoted paths both call it, so no other production change is needed. Update
`docs/public/agents-and-profiles.md`, including the Antigravity exception.

| Provider | Executors | Behavior | Evidence |
|---|---|---|---|
| Claude | Remote Docker, SSH | v2 | Reporter's use since 28 December, 56 turns with restarts |
| Codex, OpenCode, custom ACP | Remote Docker, SSH | v2 if selected, otherwise fresh v1 | Shared negotiation; mock agent in both modes |
| Antigravity | All | v1 | Unit test |
| Gateway or non-ACP launch | All | Unchanged | Existing unit test |
| Any | Other executors | Unchanged | Unit test |

## Tests

`acp_preview_test.go`:

- 001.2: extend `TestLocalACPSelection` with SSH, Remote Docker, every excluded
  runtime and Antigravity. Run `TestPreparedWorkspaceOffersACPV2WhenAgentStarts`
  for the remote runtimes at the promotion boundary.
- 001.3: existing `process/acp_preview_test.go` fallback cases.

## E2E tests

`containers` project, in existing files so the CI shard manifests need no change:

- `ssh/launch-task.spec.ts` and `remote-docker/remote-docker-task.spec.ts`: a profile
  with `E2E_MOCK_AGENT_ACP_V2=true` answers `/e2e:acp-v2-complete`, survives a backend
  restart and answers again.
- The files' existing cases use the mock agent without that variable. It answers as
  a legacy peer, so they now cover the v1 fallback.

## Work orders

- [x] [Task 01: Offer ACP v2 remotely](task-01-remote-eligibility.md)

## Verification results

- Lifecycle ACP selection and prepared-workspace tests passed, covering local,
  SSH and Remote Docker eligibility, excluded runtimes and Antigravity.
- Agentctl ACP preview and legacy fallback tests passed.
- Public docs and specification validation passed.
- The `containers` launch specs passed: 10 SSH and 4 Remote Docker cases, including
  an ACP v2 turn before and after a backend restart on each.

## Risks

- Existing remote sessions move from v1 to v2 on their next agent start, as local
  sessions did. If v2 restore fails, Kandev reports it and keeps the saved ID.
- An agent restarted under a helper that survived a backend upgrade uses that
  helper's older v2 adapter until the helper is replaced.
- Real Codex and OpenCode agents, and an account switch at a real usage limit, are
  untested on remote executors. State this in the PR.
