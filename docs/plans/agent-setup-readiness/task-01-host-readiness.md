---
id: "01-host-readiness"
title: "Project host readiness"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SETUP-READINESS-001
acceptance_criteria:
  - AC-AGENTS-SETUP-READINESS-001.1
  - AC-AGENTS-SETUP-READINESS-001.2
  - AC-AGENTS-SETUP-READINESS-001.5
system_design:
  - ../../specs/agents/system-design/agent-setup-readiness.md
---

# Task 01. Project host readiness

## Summary

Make the existing host capability probe return a scoped, sanitized setup
result. The result distinguishes a verified login from basic model or
executable discovery.

## In scope

- Probe the detected Claude CLI and eligible Codex account in the supported
  host contexts. Use bounded execution and typed results from the runtime.
- Extend the existing host capability snapshot and available-agent result.
  Stamp the check with its time and runtime revision. Preserve compatible
  reads when a worker returns an older response.
- Use the existing install completion callback to produce fresh evidence for
  the relevant agent. Retain current errors and output for the install job.

## Outside this work order

- Rendered setup controls, task admission, and remote execution probes.
- New provider login commands, credential storage, or account settings.

## Acceptance

- The same supported host probe can report a signed-out, signed-in, or
  unverified result. Fixtures include Codex launcher-only detection, ACP
  auth rejection, custom context, and malformed or stale observations.
- An install success publishes the result of a later probe for the same
  runtime. A late probe from a prior context cannot replace newer evidence.
- Capability and catalog responses contain only typed setup status, timing,
  and scope identifiers. Fixture credential data stays in the provider process.

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/agents ./internal/agent/hostcli ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/capabilities/handlers ./internal/agentctl/server/utility ./pkg/codexappserver)
git diff --check
```

Add the focused tests named in the plan. Use fake CLI output and a disposable
app-server protocol exchange for positive, negative, and unknown status.
Assert that the Codex request omits a refresh request and that the response
projection drops account identity. Add a delayed result case to the
capability test that owns snapshot publication.

## Files likely touched

- `apps/backend/internal/agent/hostcli/`, including `codex_models.go` and
  a host sign-in status test.
- `apps/backend/internal/agent/hostutility/{types,public,manager}.go` and
  a setup readiness test.
- `apps/backend/internal/agentctl/server/utility/{types,acp_executor,codex_app_server}.go`
  and the existing protocol fixture pattern.
- `apps/backend/pkg/codexappserver/` for the typed account response.
- `apps/backend/internal/agent/settings/controller/{controller,agent_discovery}.go`
  and `apps/backend/internal/agent/settings/dto/dto.go`.

## Dependencies

None.

## Risks

- The CLI can report host credentials for a different effective home than the
  launched bridge uses. Report unknown when the context cannot be matched.
- Adding an account read to an app-server probe can consume the model probe's
  budget. Bound the optional account read and preserve model-list handling.

## Parallelism

Sequential.

## Inputs

- [Evidence and projection](../../specs/agents/system-design/agent-setup-readiness.md#evidence)
- [Requirements](../../specs/agents/requirements/agent-setup-readiness.md)
- [Authorized profile discovery](../../specs/agents/system-design/profile-capability-discovery.md)

## Results

Implemented typed host setup evidence for Claude CLI, Codex ACP, and Codex
app-server account checks, with opaque runtime revisions and generation/epoch
fencing for capability publication. The existing install completion callback
refreshes and broadcasts the updated capability snapshot.

Verification passed:

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/agents ./internal/agent/hostcli ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/capabilities/handlers ./internal/agentctl/server/utility ./pkg/codexappserver)
bash scripts/lint-go-changed $(git diff --name-only --diff-filter=ACMRT origin/main...HEAD -- '*.go')
git diff --check
```

All listed packages passed, including `internal/agent/agents`. The changed-file
Go lint reported `0 issues.`
