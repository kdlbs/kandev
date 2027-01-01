---
id: "01-separate-account-health"
specification_version: 1
title: "Separate OpenCode account health"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
---

# Task 01: Separate OpenCode account health

## Summary

A limit on one OpenCode account or provider must not suspend another. Give
OpenCode profiles a resource key that reflects their store and provider.

## In scope

- Add `XDG_DATA_HOME` and `OPENCODE_DB` to `credentialOverrideEnvKeys`.
- Implement `ProviderQualifiedModelAgent` on `OpenCodeACP` with a parser shared
  with OMP.

## Out of scope

- Other harnesses, circuit policy, and migration of open circuits.

## Acceptance

- The three sharing cases in the plan's root-cause table get separate keys.
- Two OpenCode profiles with the same provider and no override still share a key.
- OMP and non-provider harness keys do not change.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/credential_binding_descriptor.go","apps/backend/internal/agent/runtime/fixed_profile_provider_scope_test.go","apps/backend/internal/agent/agents/agent.go","apps/backend/internal/agent/agents/model_provider_test.go","apps/backend/internal/agent/agents/omp_acp.go","apps/backend/internal/agent/agents/opencode_acp.go"],"scenarios":[{"id":"account-scope","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2"],"owner":"01-separate-account-health","setup":"OpenCode profiles that differ by data folder, database, provider, or nothing","action":"record a quota failure on the first profile","expected":"only the profile with the same store and provider is suspended","check":"go test TestOpenCodeAccountScopedCircuit, which fails before the change","surfaces":[]}]}
```

## Verification

`account-scope` covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2. Run the test
before the change and confirm that it fails because the keys match.

```bash
(cd apps/backend && go test -p 3 -trimpath -tags fts5 ./internal/agent/runtime/ -run 'TestOpenCodeAccountScopedCircuit|TestOmpProviderScopedCircuit|TestProviderResolverLeavesOtherHarnessesUnchanged|TestStoredProfileUsesAdapterBillingBinding')
(cd apps/backend && go test -p 3 -trimpath -tags fts5 ./internal/agent/agents/ -run 'ModelProvider')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/credential_binding_descriptor.go`
- `apps/backend/internal/agent/runtime/fixed_profile_provider_scope_test.go`
- `apps/backend/internal/agent/agents/agent.go`
- `apps/backend/internal/agent/agents/model_provider_test.go`
- `apps/backend/internal/agent/agents/omp_acp.go`
- `apps/backend/internal/agent/agents/opencode_acp.go`

## Dependencies

None.

## Risks

- Separate keys for the same literal folder are intended. See the design.

## Parallelism

`parallel-safe`

## Inputs

- [Admission and persistence](../../specs/agents/system-design/dynamic-circuit-health.md#admission-and-persistence).
- `credential_binding_descriptor.go`: `hasUnverifiableCredentialEnv`.
- `omp_acp.go`: `ModelProvider`, the parser to share.
- `fixed_profile_provider_scope_test.go`: `TestOmpProviderScopedCircuit`, the
  pattern to follow.

## Results

```json
[{"id":"account-scope","attempt":1,"revision":"8d641eaf82f5991e8f5bf61d840668056d7acdbc (dirty working tree)","digest":"b59a4c7841cbc97aa17964acb1f72539dfc8ca7400cfc08b19d451c217cf68d1","observed":"Profiles with different OpenCode providers, XDG data folders, or databases no longer share account health. Matching provider and store inputs still share, and OMP and unrelated harness scope remain unchanged.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-retry.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused.log":"75977b485f63af115490fae77b6ea702f543b90072f1deb2ee3c48ecc14f039f","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-retry.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"}]
```
