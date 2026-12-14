---
id: "02-environment-delivery"
title: "Deliver workspace environment inputs"
status: in_progress
wave: 2
depends_on:
  - 01-slot-contract
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
acceptance_criteria:
  - AC-WORKSPACES-PROFILE-SLOTS-002.1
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

# Task 02: Deliver workspace environment inputs

## Summary

Deliver slot-backed native Agent/Executor env inputs through the existing effective-environment and secret-service owners. Cover actual actors, automation choices, taskless calls, retained execution, and subsequent admission in the same slice.

## In scope

- Preserve typed slot intent through `appendProfileDefinitions` and native auth/transport filtering; lookup/validate only effective selected slots. Retain slot-backed provenance through strict launch, partial/fill-missing restart, profile conversions, shell/terminal, and selected runtime definitions.
- Reuse `runtimeenv.Validate/Preflight/Resolve` and `ResolveWorkspaceValue`. Validate structural/source conflicts and selected-reference eligibility before releases; value-dependent validation still precedes dispatch and preserves conservative exposure after resolution; preserve unknown-value Git config preflight and strict actual-value parsing.
- Creator-authorized automation preflight/launch, personal-choice conflict on slot source, actual continuation target and concrete dynamic candidate, canonical task/run metadata, protected-choice recovery, and Kubernetes env recovery.
- Existing shared/org ledger and one-history-snapshot prompt/shell admission, task transfer, known-unsent failure handling, authority-restoration explicit retry; no automatic refresh or new retry trigger.

## Out of scope

Provider-key gateway slot delivery, generic executor Config slots, UI, and live Kubernetes changes. Preserve direct provider keys and all existing transport constraints.

## Acceptance

1. Search/Data use one concrete profile with different synthetic values received by actual repository-free child commands, including a deliberately wrong-value failure control. No host or vendor fallback succeeds when a required selected slot fails. Unbound/revoked suppressed provider env slots do not fail launch/recovery or create exposure while an unrelated selected slot still reaches its receiver; include the dynamic concrete candidate.
2. Persist inputs/binding/run -> restart services over the same DB -> invoke normal recovery/terminal/admission -> observe correct actor/profile/workspace and attribution. Rebind/transfer does not erase old exposure; revocation denies later control, restoration permits explicit retry.
3. Preflight creates no exposure or executable value. Personal choices targeting slots report incompatibility until creator removal. Actual target selection, taskless contracts, indexed Git config, source conflicts, private executors, auth-disabled local Shared use, and direct-reference compatibility remain covered.

## Verification

Run from repository root. Proposed regression files: `lifecycle/workspace_profile_slots_test.go`, `task/service/workspace_profile_slot_admission_test.go`, and targeted automation/orchestrator tests; keep tests near their owning boundary. Tests should follow the plan's failure-history matrix.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/environment ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/automation ./internal/orchestrator -run 'WorkspaceProfileSlot|OrgSecretRepoFree|OrgSecretKubernetesRecovery|OrgSecretTransfer|PreparePromptMCPSkipsTasklessRun' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/environment ./internal/secrets -count=1)
git diff --check
```

Before Task 03, require the producer -> native store commit -> reconstructed launch -> actual receiver proof. A mock returning an already-resolved profile or a test directly installing recovery metadata cannot substitute. Run changed-Go lint on actual modified paths. Record new checks distinctly from existing regression checks.

Live Kubernetes acceptance remains a separate final evidence condition: with an explicitly authorized disposable target and synthetic secret, declare/bind via native APIs, launch without repository, run the receiver and wrong-value control, restart/resume through native lifecycle, and clean up only owned resources. No such action is authorized by this planning package alone; no plan may mark AC 002.1 fully proven from local mocks.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go`, `profile_env.go`, `executor_profile_env.go`, `org_secret_resolution.go`, `org_secret_kubernetes_recovery.go`, `automation_credential_environment.go`, `utility_environment.go`, profile resolver/types and associated recovery helpers.
- Existing native launch preparation in `apps/backend/internal/orchestrator/`; actual-target validation in `internal/task/service/` and `internal/automation/`.
- `apps/backend/internal/agent/settings/controller/profile_discovery.go`, `internal/agent/hostutility/profile_environment.go`, `internal/backendapp/` wiring.

## Dependencies

Task 01. The [design](../../specs/workspaces/system-design/workspace-profile-slots.md#effective-resolution-and-admission) and [failure histories](plan.md#failure-histories-and-verification) define runtime ownership.

## Risks

Current helpers drop no-value/no-SecretID env entries, sometimes tolerate personal-secret resolution failure, or use session profile before retained environment profile. Eager resolution before native provider-env filtering rejects unused credentials; include launch and native Kubernetes recovery discriminators. Slot intent must survive or be explicitly resolved before those seams. Missing actual candidate/creator/workspace denies; never invent identity.

## Parallelism

`sequential`

## Inputs

Requirements 002/003; existing Org runtime/recovery and actual-target automation tests; task secret-use snapshot/admission owners; TDD lifecycle evidence checklist.

## Results

Implemented typed workspace source propagation through effective-input filtering, validation-only preflight, strict runtime resolution, Executor preparation, terminal/utility calls, and native retained-state recovery. Backend composition uses existing exposure/admission owners; mixed direct/slot eligibility is checked before release. Filtered provider inputs remain unobserved. Native binding-to-child and Search/Data same-profile receivers passed; creator personal-choice conflict/removal and actual run attribution passed. Existing exposure remains after rebinding and denies later control when historical policy is revoked.

Native background FireTrigger, reconstructed-services actual-target recovery, and authorized taskless proofs passed under the race detector (5.651s). The real background trigger creates run/task/session without seeded metadata; the persisted executor actor and exposure run attribution identify the collaborator. Fresh secrets/automation/lifecycle/orchestrator services recover the original session despite a changed unbound creation template; collaborator revocation blocks subsequent recovery before another child. Taskless utility resolution requires an independently authorized workspace and fails without workspace context. A late native terminal preparation -> rebind -> agent promotion regression failed with stale A, and unbound promotion incorrectly succeeded. Configure request omission cannot remove agentctl base environment keys. Repair therefore uses existing fresh agentctl instance creation for authoritative first-agent launches (including coalesced preparation) so removed inputs and provider authentication reach the actual process correctly. Native stale cleanup preserves files/remote compute; terminal connections stop/reconnect once. The final native process/actual-child regression suite passed under the race detector (6.579s), with a legacy overlay control that retains A, removed source absent, changed values B/C, ordinary literal, coalesced preparation, and provider fresh-auth controls. Unbound/denied-direct checks also prove the retained execution remains untouched (2.918s). Targeted correctness review found no remaining necessary defect.

Full runtime environment/secrets race suites passed. Final integrated race checks after the promotion repair passed for lifecycle/backend wiring/orchestrator/executor (7.461s/11.108s/5.397s/2.362s), including slot, recovery, automation, actual-child and promotion histories. The user subsequently authorized local Kubernetes acceptance. A real disposable ARM64 Kind 1.36.1 managed-PVC run passed native declaration/binding, same-profile Search/Data repository-free actual agent and PTY delivery, wrong-value controls, Search A-to-B rebind with Data unchanged, same-DB backend restart and native resume, current/historical exposure readback, retained Pod/PVC identities with new agent PIDs, and native archive cleanup. Infrastructure and credentials were removed. See the [complete local acceptance results](plan.md#local-kubernetes-acceptance). The earlier empty-directory phase passed initial delivery but exposed an unchanged native nil-journal resume failure; no empty-directory resume, vendor auth, idle suspension, Pod replacement or full official Kubernetes matrix success is claimed.
