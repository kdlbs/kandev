---
created: 2026-12-05
status: complete
requirements:
  - REQ-AGENTS-MANAGED-TOOL-POLICY-002
system_design:
  - ../../specs/agents/system-design/managed-tool-policy.md
legacy_specs: []
---

# Implementation plan: Reject unsupported agents at managed conversation admission

## Overview

Fixes [kdlbs/kandev#5745](https://github.com/kdlbs/kandev/issues/5745). A plugin
can ensure a managed conversation and enqueue input with any agent profile. Both
calls succeed, but every turn then fails at launch with
`agent does not support managed tool policy`. The fix rejects an unsupported
agent profile when the conversation is ensured or receives input. It also states
in the public plugin guide that no built-in agent supports managed conversations
yet.

Making Claude, Codex, or another adapter support the policy is out of scope. The
[managed tool policy design](../../specs/agents/system-design/managed-tool-policy.md#provider-and-lifecycle-enforcement)
requires a real launch/resume smoke matrix before any adapter advertises the
capability. That is a separate feature.

## Evidence and root cause

- `internal/agent/runtime/lifecycle/manager_launch.go:136` (`validateManagedToolPolicyProvider`)
  rejects any agent whose `RuntimeConfig.SupportsManagedToolPolicy` is false.
- No production adapter sets that flag. Only
  `manager_launch_managed_tool_policy_test.go` sets it. The
  [task 04 results](../plugin-coordinator-platform/task-04-restricted-tools.md#results)
  record that the supported provider set is intentionally **empty**.
- `AgentConversationService.EnsureManaged`
  (`internal/task/service/managed_conversation_settings.go`) checks only that
  the profile exists and is enabled (`resolveEffectiveProfile` →
  `validateProfile`). It never checks provider support.
- `resolveManagedInputTarget` (`internal/task/service/managed_conversation_inputs.go`)
  is shared by `EnqueueManagedInput` and `DispatchManagedInput`. It also does not
  check provider support, so input is accepted and its turn fails in the
  orchestrator's queue drain.

**Root cause:** the capability gate exists only at launch. The design rule
"reject unsupported profile/executor combinations before creating an execution"
was never applied to the managed conversation admission boundary.

**Reproduction:** in a service test, ensure a managed conversation with a
profile whose concrete agent has `SupportsManagedToolPolicy == false`. Today
the call returns `created`. It should return the unsupported-agent outcome.

## Requirement conformance

Classification: the intended behavior was missing from requirements. Added
`AC-AGENTS-MANAGED-TOOL-POLICY-002.4` to
[REQ-AGENTS-MANAGED-TOOL-POLICY-002](../../specs/agents/requirements/managed-tool-policy.md).
The [system design](../../specs/agents/system-design/managed-tool-policy.md#provider-and-lifecycle-enforcement)
now names the admission check, the typed reason, and the dynamic-profile rule.
The existing launch-time check is kept as the final guard.

No ADR is needed. The capability flag and its fail-closed rule already exist;
this plan applies them earlier.

## Scope and technical approach

1. **Profile capability lookup.** Add `SupportsManagedToolPolicy bool` to
   `taskservice.AgentConversationProfileInfo`. The backendapp
   `agentConversationProfileAdapter` resolves the profile's agent row
   (`GetAgent(profile.AgentID)`). The flag is true only when that agent is not
   `agents.DynamicAgentID` and the agent registry entry has
   `Runtime().SupportsManagedToolPolicy`. Inject the registry already passed to
   `provideServices`.
2. **Ensure admission.** In `prepareManagedConversationSpec`, after resolving
   the effective profile, return the sentinel `ErrManagedAgentUnsupported`
   (gRPC `FailedPrecondition`) when the flag is false. This runs before any
   create or reconcile, so no task, session, or event is produced.
   `validateProfile` stays unchanged because legacy agent conversations share it.
3. **Input admission.** In `resolveManagedInputTarget`, check the stored
   `MetaKeyAgentProfileID` with the same lookup and return the same sentinel.
   This covers `EnqueueManagedInput` and `DispatchManagedInput`, and existing
   conversations created before this fix.
4. **Host mapping.** In `internal/plugins/host_managed_conversations.go` and
   `host_managed_inputs.go`, map `errors.Is(err, ErrManagedAgentUnsupported)` to
   `CommandResult{Status: CommandUnsupported, Reason: "agent_unsupported_for_managed_conversation"}`.
   Complete the command receipt with that result so an identical retry replays
   it.
5. **Public docs.** In `docs/public/plugins-authoring.md`, note in the managed
   conversation rows and the managed conversation section that the agent
   profile's provider must support restricted managed execution, that no
   built-in agent does yet, and that Ensure and input calls return
   `UNSUPPORTED` / `agent_unsupported_for_managed_conversation`.

## Tests and acceptance mapping

| Acceptance criterion | Regression test |
| --- | --- |
| `AC-AGENTS-MANAGED-TOOL-POLICY-002.4` (Ensure) | `internal/task/service/managed_conversation_agent_support_test.go`: `TestEnsureManagedRejectsUnsupportedAgent`. Fails before the fix with outcome `created`. Asserts no task or session row and no published event. |
| `AC-AGENTS-MANAGED-TOOL-POLICY-002.4` (input) | Same file: `TestManagedInputRejectsUnsupportedAgent`. A retained conversation whose profile is unsupported rejects Enqueue and Dispatch with no stored input. |
| `AC-AGENTS-MANAGED-TOOL-POLICY-002.4` (supported path) | Same file: a profile with support set still ensures and enqueues. |
| `AC-AGENTS-MANAGED-TOOL-POLICY-002.4` (adapter) | `internal/backendapp/adapters_agent_conversations_test.go`: concrete supported, concrete unsupported, dynamic, and unknown agent rows. |
| Host typed result | `internal/plugins/host_managed_conversation_agent_support_test.go`: Ensure and EnqueueInput return `UNSUPPORTED` with the typed reason, and an identical retry replays it. |

Existing managed conversation tests use bare services where `s.profile == nil`
(fail open) or profile fakes. Fakes that back a successful managed Ensure must
set `SupportsManagedToolPolicy: true`.

## Work orders

- [x] [Task 01: Reject unsupported agents at managed admission](task-01-admission-agent-support.md) (done)

## Verification

```bash
cd apps/backend
go test -trimpath -race ./internal/task/service/... ./internal/plugins/... ./internal/backendapp/... -run 'Managed|AgentConversation' -count=1
go test -trimpath ./internal/agent/runtime/lifecycle/... -run ManagedToolPolicy -count=1
make build
cd ../.. && bash scripts/lint-go-changed <changed-go-files>
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Verification results

- Targeted managed/admin tests passed: `go test -trimpath -race ./internal/task/service/... ./internal/plugins/... ./internal/backendapp/... -run 'Managed|AgentConversation' -count=1`.
- Full `./internal/plugins/...`, `./internal/backendapp/...`, and `./internal/task/service/...` test packages passed.
- `go test -trimpath ./internal/agent/runtime/lifecycle/... -run ManagedToolPolicy -count=1` passed.
- `make build`, `bash scripts/lint-go-changed <changed-go-files>`, `python3 scripts/list-docs.py validate`, and `python3 scripts/lint-spec-files.py --all` passed.
- Fixup: the deterministic E2E `mock-agent` provider now advertises managed-policy support, with an agents regression test. Local managed-conversation, managed-automation, automations-settings, and mobile managed-conversation Playwright specs passed.

## Risks and exclusions

- Existing conversations created with an unsupported profile stop accepting
  input with a clear reason instead of queuing turns that always fail. Nothing
  that worked before stops working.
- Executor support is not checked here. Today the agent capability alone
  decides launch, and the design ties support to the adapter.
- Exposing the capability through SDK capability discovery and the profile
  selector is a follow-up. The typed result is enough to fix the reported
  failure.
- Making a real adapter support the policy is excluded (see Overview).
