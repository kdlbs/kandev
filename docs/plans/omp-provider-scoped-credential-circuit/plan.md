---
created: 2026-12-10
status: done
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
legacy_specs: []
---

# Implementation Plan: Scope OMP credential circuits by inference provider

## Overview

GitHub issue #5808: with `features.dynamicAgentRouting` enabled, an Anthropic
rate limit on one Oh My Pi (OMP) ACP profile caused Kandev to refuse a fixed
launch of another OMP profile that selects `litellm/...` or `openai-codex/...`
models. The refusal came from Kandev admission
(`resource suspended: scope=credential code=rate_limited`). No provider was
contacted.

This breaks AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2: "A classified failure
shall affect only the resource of the execution that produced it."

## Root cause

`profileCredentialBindingDescriptor` in
`apps/backend/internal/agent/runtime/dynamic_resolver.go` builds the credential
binding from the agent row, the billing type, and the sorted profile secret IDs.
It ignores `profile.Model`. OMP reads every provider's key from the same
environment, so two OMP profiles with the same secret references fingerprint to
the same `credential:` key. The provider prefix of the model (`anthropic/...`
or `litellm/...`) does not change the key. This descriptor is the only source of
the key for:

- fixed admission: `ResourceCircuitKeyForProfile` → `FixedProfileSuspension`,
- dynamic candidates: `dynamicProfile` → `candidate.BindingKey`,
- the execution key that lifecycle captures through
  `SetResourceCircuitKeyResolver` (`backendapp/main.go`), which later charges
  failures.

The Anthropic failure therefore opens the shared key, and every OMP profile on
that key is refused until the reset time passes.

## Approach

The fix is one work order. See [task 01](task-01-provider-scoped-binding.md).

1. Add an optional agent capability, `ProviderQualifiedModelAgent`, with
   `ModelProvider(model string) string`. Implement it on `OmpACP` only. It
   returns the lower-cased, trimmed segment before the first `/`, or `""` when
   the model has no such segment.
2. Add `ModelProvider string \`json:"model_provider,omitempty"\`` to
   `dynamic.CredentialBindingDescriptor` and normalize it in
   `canonicalDescriptor`. Because the field is `omitempty`, the JSON is
   unchanged and existing fingerprints stay byte-identical when it is empty.
3. Inject a `func(agentName, model string) string` into
   `ProfileExecutionResolver`. `backendapp` wires it from the agent registry
   next to `SetResourceCircuitKeyResolver`. `profileCredentialBindingDescriptor`
   becomes a resolver method that fills `ModelProvider`. It gets the agent name
   from the existing `agentNameForProfile`. If the name lookup fails, the
   provider is empty and the legacy shared key is used, which is the
   conservative choice.

The provider joins only the credential descriptor, not the profile-scoped
fallback key. A profile without secret references or a billing type still gets
an isolated `profile:` key.

## Scope

### In scope

- `apps/backend/internal/agent/agents/` (capability interface and the OMP
  implementation).
- `apps/backend/internal/agent/runtime/dynamic/fingerprint.go`.
- `apps/backend/internal/agent/runtime/dynamic_resolver.go` and
  `fixed_profile_circuit.go`.
- `apps/backend/internal/backendapp/main.go` (wiring).
- Regression and unit tests.

### Out of scope

- Pi ACP and other harnesses. Add the capability to another adapter only after
  its model selector is shown to be `provider/model`.
- Mid-session switches to `FallbackModel`. An execution keeps the key it
  captured at launch.
- Profiles that set `ProviderKind = openai_compatible` and
  `ProviderAPIKeySecretID` (the descriptor also ignores these). This is a
  separate gap. File it as a follow-up if confirmed.
- Migrating circuits that are already open under the legacy key. They expire
  on their own timers. Retained executions keep their captured keys.
- Automatic provider failover. The issue explicitly does not ask for it.

## Risks

- **Key change for existing OMP profiles.** OMP profiles with a
  provider-qualified model get a new key, so a circuit that is open under the
  legacy key stops blocking them. This is the intended correction. The window
  is at most one backoff period.
- **Over-segmentation.** Gating on the capability keeps harnesses whose model
  IDs contain `/` for other reasons (for example, effort suffixes) on their
  existing keys.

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
