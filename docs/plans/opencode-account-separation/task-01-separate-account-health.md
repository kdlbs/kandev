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
{"version":1,"inputs":["apps/backend/internal/agent/runtime/credential_binding_descriptor.go","apps/backend/internal/agent/runtime/fixed_profile_provider_scope_test.go","apps/backend/internal/agent/agents/agent.go","apps/backend/internal/agent/agents/model_provider_test.go","apps/backend/internal/agent/agents/omp_acp.go","apps/backend/internal/agent/agents/opencode_acp.go"],"scenarios":[{"id":"account-scope","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2"],"owner":"01-separate-account-health","setup":"OpenCode profiles that differ by data folder, database, provider, or nothing","action":"record a quota failure on the first profile","expected":"only the profile with the same store and provider is suspended","check":"apply the new regression test to the pre-change implementation, then run go test TestOpenCodeAccountScopedCircuit and confirm it fails because the keys match","surfaces":[]}]}
```

## Verification

`account-scope` covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2. For the RED
baseline, apply the new regression test to the pre-change source while keeping
the implementation reverted. Run the first command below and confirm that the
test fails because the account keys match.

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
[
  {"id":"account-scope","attempt":1,"revision":"dc4f5ecbcd3e0c43d8eacc64c2b1e78344ddcc16 (dirty working tree)","digest":"5e2b1c4de4a0ddfae7c3f621e653b8ea15aa88bbe911bbae037d7f5ddc5f0961","observed":"Account-scoped provider and data-store outcomes passed; changed Go lint reported 0 issues.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused-after-gate.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-after-gate.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused-after-gate.log":"381d01297cce2e26ba0be5383e41b3186c22df3ef591e1a9f8c4a022e8340ef9","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-after-gate.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"},
  {"id":"account-scope","attempt":2,"revision":"d85c9abe4e with QA fixes","digest":"8df890dbcba5791585ea8631c647d89afee50b377ab244ac597e429139b97caf","observed":"Provider, data folder and database outcomes still pass.","resolution":"Rerun after the linked plan text changed; no production change for this order.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/go1.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/go2.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/go1.log":"859dffffec47afc08e0c90c64b1baa13588c9fc8f95da3c76b7486443ffc6ec8","/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/go2.log":"7948178c4b8b22179e5a02dd35384c5d67a03cc46a63463e1da2d174325a15f0"},"verdict":"pass"},
  {"id":"account-scope","attempt":3,"revision":"bd994d8a3b with Delivery review fixes (working tree)","digest":"0da296d505e036474289a86375589dc7da6c378c292190a350f0eba7f247b5eb","observed":"Account-scoped provider, data folder, and database checks pass after clarifying the pre-change baseline setup.","resolution":"Updated the Verification instruction to apply the regression test with production changes reverted when demonstrating the pre-change failure.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/delivery-backend-focused.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270102-qa/delivery-backend-focused.log":"52e5e37719e96c1535df737a810bffff6e37b75f134f33f35f68cfefa2915080"},"verdict":"pass"}
]
```
