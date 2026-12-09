---
id: "03-provider-delivery"
title: "Resolve workspace provider keys"
status: done
wave: 3
depends_on:
  - 02-environment-delivery
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
acceptance_criteria:
  - AC-WORKSPACES-PROFILE-SLOTS-001.4
  - AC-WORKSPACES-PROFILE-SLOTS-002.2
  - AC-WORKSPACES-PROFILE-SLOTS-002.3
  - AC-WORKSPACES-PROFILE-SLOTS-002.4
  - AC-WORKSPACES-PROFILE-SLOTS-002.5
  - AC-WORKSPACES-PROFILE-SLOTS-002.6
  - AC-WORKSPACES-PROFILE-SLOTS-003.1
  - AC-WORKSPACES-PROFILE-SLOTS-003.2
  - AC-WORKSPACES-PROFILE-SLOTS-003.3
system_design:
  - ../../specs/workspaces/system-design/workspace-profile-slots.md
---

# Task 03: Resolve workspace provider keys

## Summary

Use workspace-provided native provider-key inputs through the existing gateway, discovery, and supported inference paths. Keep credentialed destination validation and backend-only versus child-exposure semantics intact.

## In scope

- Carry provider slot intent through native DTO/store/`AgentProfileInfo` to actual provider consumer; reuse Task 02's binding selection and secret eligibility without a generic credential framework.
- Credentialed URL validation applies when either direct ID or slot is configured; provider kind/canonical destination change replaces slot identity.
- Creator automation validation and actual-target recovery, taskless workspace behavior, selected concrete candidates, utility inference, and unchanged native A1/A2 proxy authorization with no fabricated task/session.
- Failed pre-send resolution stays known-unsent; failed live setup preserves last accepted configuration/revision. Backend-only egress does not fabricate child exposure; actual child env/config release records native use first.

## Out of scope

New provider kinds, personal provider-key override surfaces, protected-handle changes, Config proxy slots, network-handoff cancellation, and UI.

## Acceptance

1. A slot-bound supported provider reaches only the intended HTTPS/allowed-loopback receiver with the expected workspace credential; remote HTTP is rejected before release/network. Rebinding follows fresh-resolution semantics.
2. Preflight, workspace-less discovery, creator choices, retry/recovery, concrete candidate identity, and taskless utility use obey the same slot requirements. Missing workspace never falls back to a direct/vendor/host key.
3. Provider resolution rejection returns the native provider-misconfiguration launch error before executor creation; explicit fresh launch after authority restoration succeeds. Existing Config-based proxy operation admission and durable prompt known-unsent/correlated failure handling retain their contracts; provider slots do not become proxy broker credentials or a new prompt-time resolver.

## Verification

Run from repository root. Maintained tests in `lifecycle/workspace_profile_provider_slots_test.go` include `TestWorkspaceProfileProviderSlotURLPolicy`, `TestWorkspaceProfileProviderSlotRuntimeReceiverAndRetry`, receiver/rotation, creator and proxy exposure cases.

```bash
(cd apps/backend && go test -trimpath -p=2 -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/agent/settings/controller ./internal/agent/hostutility ./internal/orchestrator -run 'WorkspaceProfileProviderSlot|WorkspaceProfileSlotsTaskless|OrgSecretTasklessUtilityAndProvider|OrgSecretProxy|ProviderGateway' -count=1)
(cd apps/backend && go test -trimpath -p=2 -race -tags fts5 ./internal/agent/remoteauth ./internal/agent/llmproxy -count=1)
git diff --check
```

The proxy package on the research baseline is `internal/agent/llmproxy`; follow its native admission owner if it moves. Run changed-Go lint on actual modified paths. Keep external-provider calls disabled: the local receiver must reject a wrong credential. Do not claim live provider integration from the synthetic fixture.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/provider_gateway.go`, provider launch/inference helpers, `automation_credential_environment.go`, resolver/types.
- `apps/backend/internal/backendapp/org_secret_proxy.go`, existing proxy/utility wiring and native proxy authorizers.
- `apps/backend/internal/agent/settings/controller/` provider normalization/discovery; native gateway/proxy integration tests.

## Dependencies

Task 02's first actual-receiver path and source/provenance contract must pass before extending it. Read [provider design](../../specs/workspaces/system-design/workspace-profile-slots.md#effective-resolution-and-admission).

## Risks

Direct-ID-only URL checks, inferred actor identity, or a provider key mirrored into child env without exposure recording can bypass existing safeguards. Preserve explicit operation admission boundaries; do not promise recall or cancellation at a later network send.

## Parallelism

`sequential`

## Inputs

Requirements 001.4/002/003; `provider_gateway.go`, existing A1/A2 proxy design and authority, native utility/profile discovery, known-unsent submission handling.

## Results

Implemented native provider-key slot propagation, destination-bound identity, workspace-aware resolution, safe discovery, and direct-or-slot URL validation. Focused URL and production launch-builder receiver tests passed, including wrong-credential rejection, authority revocation preventing consumer invocation, and explicit fresh-launch success after restoration. The final native `ErrProviderMisconfigured` assertion, unchanged proxy authority/exposure test, and durable initial-prompt settlement/callback test passed under the race detector. Terminal-prepared provider-slot launch now follows fresh native instance creation; receiver verifies current gateway authorization and child API key, unbound refuses before teardown, and executor/proxy/peer controls pass (part of the 6.579s final promotion race suite).

Implementation inspection refined the proposed evidence: executor Config owns A1/A2 broker CredentialRefs and is outside this feature. Native provider slots resolve before executor creation or at utility calls, not after agentctl reserves a prompt. Therefore the planned slot-specific durable-submission fixture would invent an unsupported route. Retain the generic known-unsent requirement at reachable native boundaries and test unchanged shared ordering separately; do not claim provider receiver evidence establishes durable prompt settlement, correlated outer launch failure, live vendor integration, or broker-only egress.


### Required-command receipts

| Required command | Recorded outcome |
| --- | --- |
| Filtered provider race recipe | Passed on review source: lifecycle 3.471s, backendapp 3.888s, hostutility 1.727s. Controller and orchestrator had no matching tests in this selector; their separate profile/source checks remain separately scoped. |
| Full `remoteauth` / `llmproxy` race recipe | Passed on review source: remoteauth 1.950s and llmproxy 10.544s, with -trimpath -p=2 -race -tags fts5. |
| `git diff --check` | Historical pass; final follow-up result recorded in task 05. |

The historical absence of a literal grouped receipt is a capture gap, not a claim that every proposed command ran. Current actual method names include `TestWorkspaceProfileProviderSlotURLPolicy`, `TestWorkspaceProfileProviderSlotRuntimeReceiverAndRetry`, `TestWorkspaceProfileProviderSlotPromotionCreatesCurrentAuth`, and `TestWorkspaceProviderSlotPromotionPreservesOtherRoutes`.
