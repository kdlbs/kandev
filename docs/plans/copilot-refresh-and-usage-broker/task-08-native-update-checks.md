---
id: "08-native-update-checks"
title: "Keep native update checks credential-free"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
  - REQ-AGENTS-RUNTIME-NATIVE-CHECK-001
  - REQ-AGENTS-RUNTIME-NATIVE-CHECK-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.3
  - AC-AGENTS-RUNTIME-NATIVE-CHECK-001.2
  - AC-AGENTS-RUNTIME-NATIVE-CHECK-002.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/runtime-native-update-checks.md
  - ../../specs/agents/system-design/runtime-native-update-check-omp-context.md
---

# Task 08. Keep native update checks credential-free

## Summary

Keep the native update path independent of provider credentials. Native
status and preview run the exact built-in check with its declared updater
configuration.

## In scope

- Inspect the declarations in `agent/agents/omp_acp.go` and the
  `native_update_check_status.go` status and preview paths. Keep the runner
  free of profile, secret store, credential broker, quota and host utility
  authentication dependencies. Use trusted executable resolution and
  `omp update --check` as the only current production native check argv.
- Close the ambient environment path in `execNativeUpdateCheckRunner`.
  Strip provider keys, GitHub token aliases, and Kandev launch/control
  credentials before cache identity and subprocess start. Reuse existing
  key and prefix definitions, including case folding on Windows. Use the
  same inputs for the corresponding trusted native updater and preserve
  its PATH, home, release-channel and registry selection. Keep the
  broader install and managed npm paths on their current environment.
- Keep OMP configuration fingerprinting through file metadata. Existing
  dotenv, npmrc, and Bun config paths remain valid inputs. Kandev never
  reads their contents or resolves provider tokens from them. The native
  release tooling retains responsibility for its own host release-feed
  configuration. Preserve timeout, cache, cancellation, and readiness
  semantics.

## Out of scope

- New check declarations, provider inference probes, native or managed
  runtime selection changes, and packaging changes.

## Acceptance

1. Real child-process assertions show exactly `update --check`, the
   expected PATH and release selection, and absent ambient Copilot, OpenAI,
   Anthropic, GitHub and Kandev control credential sentinels. An altered
   profile or provider token does not change the check fingerprint.
2. Status and preview succeed through the native runner while a credential
   resolver and an authenticated utility probe are configured to fail on
   any invocation. The fixture verifies zero reveal, refresh, or probe
   calls and a valid native result.
3. Declared OMP env and config metadata still invalidate cached status.
   Use temporary files with credential sentinels and confirm the status
   and diagnostic projections contain none of their contents.

## Verification

Extend `TestNativeCheckRunnerUsesUpdaterEnvironmentWithoutAddedArgs` with
subprocess-side environment checks. Add
`TestNativeCheckStatusAndPreviewDoNotResolveCredentials` in the existing
controller fixture. Run `TestOmpUpdateCheckContextFingerprintTracksDeclaredInputs`
and the native identity, lifetime, preview, and cache tests for regressions.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/agents ./internal/agent/settings/controller -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/settings/controller/{native_update_check_runner,agent_update}.go`
- `apps/backend/internal/agent/settings/controller/{native_update_check_runner_test,agent_update_native_check_test}.go`

## Dependencies

None.

## Risks

An overly broad environment filter could change OMP's release channel
or private registry behavior. Exercise the declared selectors and the
matching trusted updater context along with the credential exclusion.

## Parallelism

`sequential`

## Inputs

- [Native update check design](../../specs/agents/system-design/runtime-native-update-checks.md#execution)
- [OMP native check context](../../specs/agents/system-design/runtime-native-update-check-omp-context.md)
- [Native update check work package](../native-agent-update-checks/plan.md).

## Results

Native status, preview, and trusted updater runs use a sanitized environment that strips provider and Kandev control credentials while preserving PATH, release, and registry inputs. Added subprocess environment, no-credential-resolution, and fingerprint tests.
