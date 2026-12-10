---
id: "01-provider-scoped-binding"
title: "Include the OMP model provider in the credential binding"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.1
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
---

# Task 01: Include the OMP model provider in the credential binding

## Summary

A rate limit on one OMP provider must not block an OMP profile that selects a
different provider, even when both profiles use the same secret references.
A suspended provider binding must stay blocked.

## Regression test (write first, must fail before the fix)

`TestOmpProviderScopedCircuit` in a new
`apps/backend/internal/agent/runtime/fixed_profile_provider_scope_test.go`.
Reuse the fixtures in `dynamic_resolver_test.go`: a resolver with a
`CredentialBindingResolver`, the flag enabled, and an agent store whose agent
name is `omp-acp`. Set up two profiles with the same `EnvVars` secret IDs:

- A: `Model: "anthropic/claude-sonnet"`
- B: `Model: "litellm/gpt-6.2"`

Steps:

1. Call `RecordFixedProfileFailure(A.ID, ResourceCircuitKeyForProfile(A), rate_limited with reset)`.
2. Check that `FixedProfileSuspension(B)` reports known and unblocked. This
   fails today because both profiles share one key.
3. Check that `FixedProfileSuspension(A)` is still blocked.
4. Check that a third profile C with `Model: "anthropic/claude-opus"` and the
   same secrets is blocked. Same provider and same binding share the circuit.
5. Check that a dynamic candidate built for B by `dynamicProfile` has the same
   `BindingKey` as `ResourceCircuitKeyForProfile(B)`. Admission and selection
   must agree.

## Changes

- `internal/agent/agents/`: add
  `ProviderQualifiedModelAgent interface { ModelProvider(model string) string }`
  and implement it on `OmpACP`. Return the trimmed, lower-cased text before
  the first `/`. Return `""` when there is no `/` or the prefix is empty.
- `internal/agent/runtime/dynamic/fingerprint.go`: add
  `ModelProvider string \`json:"model_provider,omitempty"\`` to
  `CredentialBindingDescriptor`. Trim and lower-case it in
  `canonicalDescriptor`.
- `internal/agent/runtime/dynamic_resolver.go`:
  - Add a `modelProvider func(agentName, model string) string` field and a
    `SetModelProviderResolver` setter.
  - Turn `profileCredentialBindingDescriptor` into a resolver method that sets
    `ModelProvider` when the resolver is wired and the agent name resolves via
    `agentNameForProfile`.
  - Use it in `dynamicProfile` (which already has `ctx`) and in
    `ResourceCircuitKeyForProfile`. That function has no `ctx` because the
    lifecycle signature takes only the profile, so use
    `context.Background()` for the agent-name lookup.
  - Fill `ModelProvider` only for the credential descriptor. The `profile:`
    fallback is unchanged.
- `internal/backendapp/main.go`: before `SetResourceCircuitKeyResolver`
  (around line 747), wire `SetModelProviderResolver`. The closure looks up the
  agent in `agentRegistry`, checks it for `agents.ProviderQualifiedModelAgent`,
  and otherwise returns `""`.

## Unit tests

- `TestOmpModelProvider` (agents): covers `anthropic/x` → `anthropic`,
  `OpenAI-Codex/gpt` → `openai-codex`, `gpt-5` → `""`, `/x` → `""`, and
  `""` → `""`.
- `TestCredentialBindingFingerprintOmitsEmptyModelProvider` (dynamic): a
  descriptor without a provider fingerprints the same as the pre-change JSON
  shape (compare against a fixed fixture key and expected hex). A descriptor
  with a provider produces a different fingerprint, and case and whitespace do
  not change it.
- Extend an existing non-OMP binding test, or add one case, to check that a
  Claude profile's `ResourceCircuitKeyForProfile` is unchanged when the
  provider resolver is wired.

## Acceptance

1. A credential circuit opened by an OMP `anthropic/...` profile does not
   refuse a fixed or dynamic launch of an OMP profile with the same secrets
   that selects `litellm/...` or `openai-codex/...`.
2. OMP profiles that share a provider and a binding still share the circuit,
   and a suspended binding is still refused.
3. Resource keys for harnesses without the capability are byte-identical to
   the keys before the change.
4. Fixed admission, dynamic candidate selection, and the lifecycle-captured
   execution key produce the same key for the same profile snapshot.

## Verification

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents/ -run TestOmpModelProvider)`
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/dynamic/ -run 'TestCredentialBinding')`
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/ -run 'TestOmpProviderScopedCircuit')`
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/... ./internal/backendapp/...)`
- `bash scripts/lint-go-changed <changed-go-files>` (from repo root)
- `make -C apps/backend build`
- `python3 scripts/list-docs.py validate` (from repo root)
- `python3 scripts/lint-spec-files.py --all` (from repo root)
- `git diff --check` (from repo root)

## Results

Implemented on 2026-12-10 after the explicit implementation request.

- `ProviderQualifiedModelAgent` and the `OmpACP` implementation return the
  trimmed, lower-cased text before the first `/`.
- `CredentialBindingDescriptor.ModelProvider` is canonicalized and omitted when
  empty, so existing fingerprints stay byte-identical.
- The resolver derives the provider for fixed admission, dynamic candidate
  selection, and the lifecycle-captured key from the same descriptor; the
  backend wires the registry lookup at startup. An unknown agent name leaves
  the descriptor unqualified.
- `TestOmpProviderScopedCircuit` covers a different-provider profile, the
  same-provider sibling, and admission/selection key agreement;
  `TestProviderResolverLeavesOtherHarnessesUnchanged` covers a non-OMP key, and
  `TestProviderModelResolverOnlyQualifiesDeclaredCapabilities` covers the
  backend registry wiring.
- Verification passed: the focused agents, fingerprint, and runtime tests;
  `go test -trimpath -tags fts5 ./internal/agent/runtime/...
  ./internal/backendapp/...`; `bash scripts/lint-go-changed` on the changed Go
  files; and `make -C apps/backend build`.

### Verification results

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents/ -run TestOmpModelProvider)` — passed (`ok`).
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/dynamic/ -run 'TestCredentialBinding')` — passed (`ok`).
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/ -run 'TestOmpProviderScopedCircuit')` — passed (`ok`). The same test fails when the provider resolver is left unwired, reproducing the shared-key bug.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/... ./internal/backendapp/...)` — passed; every runtime package and `backendapp` reported `ok`.
- `bash scripts/lint-go-changed <changed-go-files>` — `0 issues.`
- `make -C apps/backend build` — passed.
- `python3 scripts/list-docs.py validate` — `Validated 495 decisions and 2264 specifications.` (exit 0).
- `python3 scripts/lint-spec-files.py --all` — `All specification files passed.` (exit 0).
- `git diff --check` — clean (exit 0).

### Fixup review dispositions

- The CodeRabbit review's two documentation findings were applied: the Go
  verification commands now run from `apps/backend`, and the spec, spec-lint,
  and diff gates are part of Verification with their actual outcomes above.
- The agent-lookup fallback remains the plan's documented choice. Admission
  already treats an unreadable profile as an unknown verdict, and a persistent
  agent-row failure blocks the downstream launch that resolves the same row.
- Cross-provider startup `FallbackModel` attribution is out of scope: the
  design keys the credential binding by the profile's configured model, and
  admission runs before the effective model is selected. Tracked as a follow-up
  if the fallback policy needs provider attribution.
