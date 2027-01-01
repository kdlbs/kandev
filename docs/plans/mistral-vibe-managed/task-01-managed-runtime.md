---
id: "01-managed-runtime"
specification_version: 1
title: "Built-in managed Vibe runtime, registry, and routing"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-002
system_design:
  - ../../specs/agents/system-design/mistral-vibe-managed.md
acceptance_criteria:
  - AC-AGENTS-MISTRAL-VIBE-002.1
  - AC-AGENTS-MISTRAL-VIBE-002.2
  - AC-AGENTS-MISTRAL-VIBE-002.3
---

# Task 01: Built-in managed Vibe runtime, registry, and routing

## Summary

Register Mistral Vibe as a built-in agent on the native-binary ACP pattern
(the scaffold `omp_acp.go` and `goose_acp.go` use): a new adapter launching
the `vibe-acp` binary provided by the `mistral-vibe` PyPI package, a
`LoadDefaults` registry entry, native version probing with read-only PyPI
release metadata, and canonical routing for `mistral-vibe-acp`.

Mechanism note (verified 2026-12-20): Vibe is not published on npm —
`@mistralai/mistral-vibe` is the ACP implementation-name string, not a
package — so the npm managed-runtime catalogue does not apply. The agent
registers in the manual update-capability class; runtime updates remain
externally owned. Open deviation: AC-AGENTS-MISTRAL-VIBE-002.2 and the
system design still mandate an `InstallScript` using `uv tool install`,
but the implementation returns an empty script — an externally owned
runtime must not be auto-provisioned by the executor (the operator installs
Vibe themselves; guidance stays available through
`RuntimeReleaseSource.GuidanceURL`). The spec texts are unamended;
amending them or implementing the script is a maintainer decision.

## In scope

- New `apps/backend/internal/agent/agents/mistral_vibe_acp.go` adapter:
  `vibe-acp` launch command, PATH detection, `ProbeNativeRuntimeVersion`
  (`vibe-acp --version`, credential-free probe environment), read-only
  `RuntimeReleaseSource` (PyPI/GitHub), empty `InstallScript` (externally
  owned runtime; see the deviation note above), `MISTRAL_API_KEY` remote-auth
  env method,
  `{home}/.vibe` session directory, empty `RequiredEnv` (subscription login
  needs no API key).
- `LoadDefaults` registration in `registry.go`.
- `mistral-vibe-acp` in `RoutableProviderIDs`.
- Capability-matrix entry in `runtime_update_coverage_test.go` (manual
  class; the native-update-check exclusivity for omp-acp is untouched).
- AC-002.5 (re-authentication launch guard) is scoped to Task 02: an honest
  login check needs the read-only login resolver (env → keyring → .env →
  OIDC expiry) that Task 02 owns; a shallow file-presence check now would
  duplicate it and misreport subscription logins.

## Out of scope

- ACP-to-unified-session identity mapping and collector login precedence
  (Task 02).
- A pip/uv managed-runtime subsystem in core (rejected alternative; see ADR).
- Plugin repository changes.
- Credential values in profiles, logs, or UI responses.
- Native update checks (`NativeUpdateCheckAgent` stays exclusive to omp-acp
  per the registry coverage policy test).

## Acceptance

- The registry exposes a Mistral Vibe agent that launches `vibe-acp` over
  ACP; the existing Vibe HTTP MCP compatibility rule keeps applying because
  `vibe-acp` reports the same `@mistralai/mistral-vibe` implementation name.
- The installed `vibe-acp` version is probeable and release metadata is
  read-only PyPI/GitHub data; `InstallScript` returns empty because the
  runtime is externally owned (open deviation from AC-002.2's install-script
  clause, see the mechanism note); no version pinning or rollback is claimed.
- Office routing accepts `mistral-vibe-acp`; remote launches resolve
  `MISTRAL_API_KEY` through the credential manager's env method without the
  value appearing in profiles, logs, or UI responses.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/mistral_vibe_acp.go",
    "apps/backend/internal/agent/agents/mistral_vibe_acp_test.go",
    "apps/backend/internal/agent/agents/omp_acp.go",
    "apps/backend/internal/agent/registry/registry.go",
    "apps/backend/internal/agent/registry/mistral_vibe_acp_test.go",
    "apps/backend/internal/agent/registry/canonical_routing_providers.go",
    "apps/backend/internal/agent/registry/runtime_update_coverage_test.go"
  ],
  "scenarios": [
    {
      "id": "registry",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.1"],
      "setup": "Built-in agent registry loads with the new Vibe adapter registered",
      "action": "Load defaults and inspect the Mistral Vibe agent entry and its ACP launch metadata",
      "expected": "The registry exposes a Mistral Vibe agent that launches vibe-acp over ACP; the existing Vibe HTTP MCP compatibility rule keeps applying via the shared implementation name.",
      "check": "go test ./internal/agent/registry/ -run TestRegistryLoadDefaultsIncludesMistralVibeACP -count=1 (passes); live HTTP MCP handshake verification still pending a running session",
      "surfaces": [],
      "owner": "01-managed-runtime"
    },
    {
      "id": "version-probe",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.2"],
      "setup": "vibe-acp binary on PATH reporting `vibe-acp 3.1.4` (verified against the real binary in the kandev image)",
      "action": "Probe the native runtime version, inspect release metadata and the install-script behavior",
      "expected": "ProbeNativeRuntimeVersion returns the exact semver with a credential-free environment; malformed and prerelease outputs are rejected; release metadata is read-only PyPI/GitHub data; InstallScript returns empty (externally owned runtime; open deviation from AC-002.2); the agent registers in the manual update-capability class.",
      "check": "go test ./internal/agent/agents/ -run 'TestMistralVibeACP' -count=1 (13 tests pass, including malformed/prerelease/credential-strip fixtures) and the registry coverage matrix test",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-managed-runtime"
    },
    {
      "id": "routing",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.3"],
      "setup": "Canonical routing catalogue and credential manager with a fake MISTRAL_API_KEY source",
      "action": "Route Office work to mistral-vibe-acp and resolve remote-launch credentials",
      "expected": "The routing catalogue accepts the provider ID and every routable ID resolves to a registered agent; remote launches offer MISTRAL_API_KEY as an env secret so the credential manager resolves it without the value appearing in profiles, logs, or UI responses.",
      "check": "go test ./internal/agent/registry/ -run TestMistralVibeACPIsRoutableProvider -count=1 and go test ./internal/office/routing/ -count=1 (pass); go test ./internal/agent/agents/ -run TestMistralVibeACPRemoteAuthOffersMistralAPIKeyEnvOnly (pass)",
      "surfaces": [],
      "owner": "01-managed-runtime"
    },
    {
      "id": "credential-env",
      "ac": ["AC-AGENTS-MISTRAL-VIBE-002.3"],
      "setup": "Remote launch with the credential manager holding a MISTRAL_API_KEY secret",
      "action": "Resolve the remote-auth env method for the built-in agent",
      "expected": "Only the variable name travels; the credential value appears in no profile, log, or UI response, and subscription-login launches need no API key.",
      "check": "go test ./internal/agent/agents/ -run TestMistralVibeACPRemoteAuthOffersMistralAPIKeyEnvOnly -count=1 (passes)",
      "surfaces": [],
      "owner": "01-managed-runtime"
    }
  ]
}
```

## Verification

```bash
go test ./internal/agent/agents/ ./internal/agent/registry/ ./internal/office/routing/ -count=1
go vet ./internal/agent/agents/ ./internal/agent/registry/
gofmt -l internal/agent/agents/mistral_vibe_acp.go internal/agent/agents/mistral_vibe_acp_test.go internal/agent/registry/mistral_vibe_acp_test.go
```

All three packages pass, vet is clean, and gofmt reports no files
(2026-12-20, Go 1.26.0, CGO_ENABLED=0). Environment caveat: this container
has no C compiler, so cgo-dependent packages (go-sqlite3 consumers) cannot
build here; the full `./internal/agent/...` suite must run in CI or a
CGO-equipped environment.

## TDD evidence

1. RED: registry tests failed at runtime ("expected default agent
   'mistral-vibe-acp' to be loaded", "IsRoutableProviderID = false", coverage
   matrix "registrations=30 coverage=31"); the agents package failed to
   compile with `undefined: NewMistralVibeACP`.
2. GREEN: implemented the adapter, registry entry, routing entry, and
   coverage-matrix entry; all tests pass.
3. Remote-auth env method added test-first against AC-002.3's credential
   clause; full affected suites re-run green.

## Resume

```json
{
  "progress": "Agent adapter, registry entry, routing entry, version probe, release metadata, remote-auth env method, and capability-matrix entry are implemented and tested (agents, registry, office/routing suites green; vet and gofmt clean). InstallScript deliberately returns empty (externally owned runtime; TestMistralVibeACPInstallScriptDisabledForExternallyManagedRuntime pins this), an open deviation from AC-002.2's uv tool install clause; the requirements and system-design texts are unamended and the reconcile direction is a maintainer decision.",
  "files": "apps/backend/internal/agent/agents/mistral_vibe_acp.go, apps/backend/internal/agent/agents/mistral_vibe_acp_test.go, apps/backend/internal/agent/registry/registry.go, apps/backend/internal/agent/registry/mistral_vibe_acp_test.go, apps/backend/internal/agent/registry/canonical_routing_providers.go, apps/backend/internal/agent/registry/runtime_update_coverage_test.go, docs/specs/agents/requirements/mistral-vibe-managed.md, docs/specs/agents/system-design/mistral-vibe-managed.md, docs/decisions/2026-12-20-mistral-vibe-managed-integration.md, docs/plans/mistral-vibe-managed/plan.md, docs/plans/mistral-vibe-managed/task-01-managed-runtime.md",
  "evidence": "go test ./internal/agent/agents/ ./internal/agent/registry/ ./internal/office/routing/ -count=1 all ok (2026-12-20); go vet clean; gofmt clean; RED failures recorded in TDD evidence above; real-binary fact base: vibe-acp --version prints 'vibe-acp 3.1.4' in the kandev image, PyPI mistral-vibe 3.2.7 provides vibe/vibe-acp/vibe-app-server per pyproject.toml [project.scripts]",
  "remaining": "Live verification of the Vibe HTTP MCP handshake compatibility rule with a running built-in session (needs a deployed image containing these changes — see the bespoke-stack track); full ./internal/agent/... suite in a CGO-equipped environment or CI; logo asset (currently nil, interface-permitted); maintainer decision on the AC-002.2 install-script deviation (amend the spec texts or implement the script). AC-002.5 (re-auth launch guard) moved to Task 02 because an honest login check needs the Task 02 resolver.",
  "next": "Deploy a bespoke stack with an image built from these changes to unblock the live handshake check and the Task 02 identity checkpoint; then implement the Task 02 resolver and the AC-002.5 launch guard on top of it"
}
```
