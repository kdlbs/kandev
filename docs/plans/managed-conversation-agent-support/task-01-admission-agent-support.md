---
id: "01-admission-agent-support"
title: "Reject unsupported agents at managed admission"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MANAGED-TOOL-POLICY-002
acceptance_criteria:
  - AC-AGENTS-MANAGED-TOOL-POLICY-002.4
system_design:
  - ../../specs/agents/system-design/managed-tool-policy.md
---

# Task 01: Reject unsupported agents at managed admission

## Summary

Check the agent's `SupportsManagedToolPolicy` capability when a managed
conversation is ensured and when it receives input. Return the typed result
`UNSUPPORTED` / `agent_unsupported_for_managed_conversation` with no side
effects. Document that no built-in agent supports managed conversations yet.

## In scope

- Add `SupportsManagedToolPolicy` to `taskservice.AgentConversationProfileInfo`.
  Populate it in `agentConversationProfileAdapter` from the profile's agent row
  and the agent registry. A dynamic agent (`agents.DynamicAgentID`), an unknown
  agent, or a registry miss is unsupported.
- Add sentinel `ErrManagedAgentUnsupported` (wrapping gRPC `FailedPrecondition`)
  in `internal/task/service`.
- Check it in `prepareManagedConversationSpec` after `resolveEffectiveProfile`,
  and in `resolveManagedInputTarget` for the stored profile ID.
- Map the sentinel in `host_managed_conversations.go` (Ensure) and
  `host_managed_inputs.go` (EnqueueInput, Dispatch) to
  `CommandUnsupported` with the typed reason. Complete the command receipt.
- Update `docs/public/plugins-authoring.md` managed conversation rows and
  section.
- Update existing profile fakes in managed conversation tests to advertise
  support where they expect success.

## Out of scope

- Setting `SupportsManagedToolPolicy` on any production adapter.
- SDK capability discovery or profile selector changes.
- Legacy `AgentConversations()` (non-managed) Ensure and `validateProfile`.
- Removing or relaxing the launch-time check in `manager_launch.go`.

## Acceptance

- Ensure with an unsupported or dynamic profile returns `UNSUPPORTED` /
  `agent_unsupported_for_managed_conversation`. It creates no task, session,
  or event, and an identical retry replays the same receipt.
- EnqueueInput and Dispatch on a conversation whose stored profile is
  unsupported return the same result and store no input.
- A profile whose agent advertises support behaves as before.
- The public guide states the requirement and the current empty supported set.

## Files likely touched

- `apps/backend/internal/task/service/agent_conversations.go`
- `apps/backend/internal/task/service/managed_conversation_settings.go`
- `apps/backend/internal/task/service/managed_conversation_inputs.go`
- `apps/backend/internal/task/service/managed_conversation_agent_support_test.go` (new)
- `apps/backend/internal/backendapp/adapters_agent_conversations.go`
- `apps/backend/internal/backendapp/adapters_agent_conversations_test.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/plugins/host_managed_conversations.go`
- `apps/backend/internal/plugins/host_managed_inputs.go`
- `apps/backend/internal/plugins/host_managed_conversation_agent_support_test.go` (new)
- `docs/public/plugins-authoring.md`

## Verification

Write `TestEnsureManagedRejectsUnsupportedAgent` first. Confirm it fails with
outcome `created` before the fix.

```bash
cd apps/backend
go test -trimpath -race ./internal/task/service/... ./internal/plugins/... ./internal/backendapp/... -run 'Managed|AgentConversation' -count=1
go test -trimpath ./internal/agent/runtime/lifecycle/... -run ManagedToolPolicy -count=1
make build
cd ../.. && bash scripts/lint-go-changed <changed-go-files>
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Dependencies and parallelism

None. Single sequential work order.

## Risks

- Profile fakes in existing tests that omit the new field will now reject
  managed Ensure. Update them, not the production default.
- The adapter needs the agent registry. Pass the existing `*registry.Registry`
  from `provideServices` and do not import lifecycle from the task service.

## Results

Implemented the capability gate at managed conversation admission and input
admission.

- `taskservice.AgentConversationProfileInfo` now carries
  `SupportsManagedToolPolicy`. The backendapp profile adapter resolves the
  profile's agent row and registry entry by the row's `Name`, matching runtime
  resolution; dynamic, unknown, and unregistered agents are unsupported.
- `ErrManagedAgentUnsupported` wraps gRPC `FailedPrecondition` and is returned
  by `prepareManagedConversationSpec` and by input admission in
  `resolveManagedInputTarget` before any session or queue effect. Reads and
  cancellation do not apply the admission gate.
- Host `Ensure`, `EnqueueInput`, and `Dispatch` map the sentinel to
  `UNSUPPORTED` / `agent_unsupported_for_managed_conversation`; duplicate
  EnqueueInput retries replay that receipt without requiring a stored input.
- `docs/public/plugins-authoring.md` documents the provider requirement, the
  current empty supported set, and the typed result.
- Fixup: the deterministic `mock-agent` E2E provider advertises
  `SupportsManagedToolPolicy` so managed conversation, automation, and mobile
  E2E fixtures continue to exercise the full lifecycle. A regression test
  asserts the mock provider capability; no production adapter advertises it.

Verification passed:

- `go test -trimpath -race ./internal/task/service/... ./internal/plugins/... ./internal/backendapp/... -run 'Managed|AgentConversation' -count=1`
- Full `./internal/task/service/...`, `./internal/plugins/...`, and
  `./internal/backendapp/...` package tests
- `go test -trimpath ./internal/agent/runtime/lifecycle/... -run ManagedToolPolicy -count=1`
- `go test -trimpath ./internal/agent/agents ./internal/agent/registry`
- `make build`
- `bash scripts/lint-go-changed <changed-go-files>`
- Local Playwright run: managed-conversation, managed-automation,
  automations-settings managed target, and mobile managed-conversation specs
  passed with the mock provider fix.
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
