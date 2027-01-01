---
id: "04-copilot-access-delivery"
title: "Deliver the Copilot token at subprocess start"
status: done
wave: 3
depends_on:
  - "03-copilot-app-grant"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 04. Deliver the Copilot token at subprocess start

## Summary

Use the protected grant resolver at the final Copilot ACP start boundary.
One resolved access token goes to each admitted child. Both fresh launch and
cold Resume use the same path.

## In scope

- Read `KANDEV_COPILOT_APP_GRANT` only from the saved concrete Copilot profile
  under the current launch authority. Treat it as a controller input and
  remove it before generic environment resolution in every mode. A selected
  grant counts as managed intent if `auth_mode` is omitted. Apply
  `executorOwnsAgentAuth` before validating the selector or calling the
  resolver. In explicit `auth_mode=executor`, use the destination login,
  skip all grant lookups and refreshes, omit Kandev's
  `COPILOT_GITHUB_TOKEN` injection, and strip
  `KANDEV_COPILOT_APP_GRANT` from the final child environment. Preserve
  current profile token precedence.
  Reject ambiguous new selections that also explicitly supply a Copilot
  token. A profile containing only the legacy credentials uses the existing
  path, including passthrough, Git helper policy, and any ambient login.
- Pass the opaque selection to lifecycle, using the existing authenticated
  actor and workspace. Resolve at `configureAndStartAgentWithPreparedArgsAndPreparation`
  after launch admission and immediately before the actual start. Check the
  current task, session and execution again after a shared flight. A
  workspace-only launch and a healthy retained-process reattach perform no
  grant resolution. Apply the same rules to a cold resume or managed-runtime
  preparation retry that creates a new process.
- Use an optional Copilot-specific field on the existing agentctl start
  request. Negotiate a helper capability and require positive exact-instance
  control authentication for this new delivery only. The process manager adds
  `COPILOT_GITHUB_TOKEN` to the final ACP child environment after command
  preparation. It keeps the value out of configure, the instance base
  environment, installer and shell environments, control probes, and
  persisted metadata. Drop the temporary value after start or failure.
  Retain the existing layout pin, `COPILOT_HOME`, and runtime gate.

## Out of scope

- Automatic expiry recovery, a Copilot proxy route, Git auth changes,
  new durable-state qualification, or an exact CLI version pin.

## Acceptance

1. A fixture with two distinct sandbox owners launches both against the same
   expired grant. A barrier ensures the second launch overlaps the first.
   The issuer sees exactly one exchange and both child processes authenticate
   with the new access value. The fake issuer invalidates the old access and
   refresh token and rejects reuse of the old refresh token. The matching
   broker refresh outcome counter increases once.
2. The auth-mode matrix covers managed and executor, omitted mode on SSH and
   container executors, PAT and `GH_TOKEN` overrides, and manually supplied
   App access. In explicit executor mode with a populated grant, fresh
   launch and cold Resume each make zero resolver calls and zero broker
   refreshes. The child sees neither the grant selector nor a Kandev-injected
   `COPILOT_GITHUB_TOKEN` and keeps its destination login. An explicit
   managed App grant fails closed on a denied actor or helper capability
   failure.
3. Check captured argv, stderr and logs, agentctl journals, instance
   configuration, and executor metadata including Docker inspect and K8s
   workload configuration. The access sentinel appears only at the
   authenticated child-start boundary and in the child. The refresh sentinel
   remains in the backend issuer/store boundary.

## Verification

Add `TestCopilotAppCredentialCoalescesAcrossSandboxes` in lifecycle with the
shared coordinator and two distinct authenticated agentctl test instances.
Use the production launch and resolver wiring with a fake upstream and an ACP
child fixture. Add `TestCopilotAppCredentialLaunchCompatibility` and
`TestCopilotAppCredentialStart` at the profile resolution and actual process
boundaries. In the compatibility case, select an expired grant that would
refresh in managed mode. Assert zero resolver calls and inspect the captured
child environment under explicit executor mode on fresh launch and cold
Resume. Use the same selection in managed mode as the positive control.
Extend the existing auth-mode and pinned-layout tests.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agent/remoteauth ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/orchestrator/executor ./internal/backendapp -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/remoteauth/` and `internal/agent/runtime/lifecycle/{environment_resolution,manager_launch,manager_startup}.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go` and `internal/agentctl/{types,server/api,server/process}/`
- `apps/backend/internal/backendapp/` for the injected resolver and compatibility fixtures
- `docs/public/executors.md` only in the dedicated **Copilot App Grant**
  subsection under **Remote Credentials** for opt-in profile selection

## Dependencies

[Task 03](task-03-copilot-app-grant.md).

## Risks

Configuration delivery and late refresh callbacks can outlive a launch
attempt. Qualify the exact-instance start check and exercise a late response
after a successor replaces the attempt. Keep the durable-state gate closed
pending live evidence about the vendor's credential writes.

## Parallelism

`sequential`

## Inputs

- [Authentication mode and precedence](../../specs/executors/system-design/remote-agent-credentials.md#auth-mode-binding-scope-and-migration)
- [Agent durable state matrix](../../specs/agents/system-design/agent-durable-state-contract.md#per-agent-contract-matrix)
- `agent/agents/copilot_acp.go`, `lifecycle/remote_auth_mode_test.go`, and
  `agentctl/server/process/remote_auth_environment_test.go`.

## Results

Saved Copilot profiles select `KANDEV_COPILOT_APP_GRANT`. The selector is extracted before generic environment resolution, excluded from profile/secret expansion, definitions, installer input, and child environment, and recognized as implicit managed intent. Launch uses the authenticated actor captured at admission; background launches without one fail closed. The access token and revision cross only the authenticated one-shot start field. Launch revalidates the exact execution and startup attempt after the flight. Added production start, executor-mode, selector, actor, and superseded-attempt tests. `TestCopilotAppCredentialCoalescesAcrossSandboxes` runs two authenticated lifecycle sandboxes through one shared coordinator and a fake rotating issuer; both child starts receive the single committed token and the issuer performs exactly one exchange.
