---
id: "01-minimum-version"
title: "Minimum version and startup fallback"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-001
  - REQ-AGENTS-OPENCODE-PLUGIN-002
  - REQ-AGENTS-OPENCODE-PLUGIN-004
  - REQ-AGENTS-BACKGROUND-WORK-007
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-001.1
  - AC-AGENTS-OPENCODE-PLUGIN-002.2
  - AC-AGENTS-OPENCODE-PLUGIN-002.5
  - AC-AGENTS-OPENCODE-PLUGIN-004.1
  - AC-AGENTS-OPENCODE-PLUGIN-004.2
  - AC-AGENTS-OPENCODE-PLUGIN-004.3
  - AC-AGENTS-OPENCODE-PLUGIN-004.4
  - AC-AGENTS-OPENCODE-PLUGIN-004.7
  - AC-AGENTS-OPENCODE-PLUGIN-004.8
  - AC-AGENTS-OPENCODE-PLUGIN-004.9
  - AC-AGENTS-BACKGROUND-WORK-007.6
  - AC-AGENTS-BACKGROUND-WORK-007.8
system_design:
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
---

# Minimum version and startup fallback

## Summary

Enable eligible OpenCode v2 releases to use the embedded plugin through the
normal launch path. Prove activation on the minimum and current managed default.

## In scope

- Use one minimum-version predicate at both launch checks. Validate the actual
  stable version from managed selection or native detection.
- Keep `hello` tied to the selected version. Cover rejection when the version
  changes between runtime selection and plugin startup. Require activation only
  after the subscription and behavior setup complete.
- Fail startup cleanly when the event API is missing, throws, or closes before
  readiness. Stop a pending `hello` and avoid activation when the subscription
  ends during startup. Keep the current readiness timeout and behavior
  negotiation.
- Persist the negotiated behavior set per lease. Do not serve or admit an
  unnegotiated behavior, and treat empty negotiation as unavailable.
- Emit safe launch reasons and update the flag guidance and public docs.
- Extend the existing real CLI agentctl test to the floor and managed default.

## Out of scope

- Changes to runtime selection, flag defaults, or the plugin wire protocol.
- Output collection, native turn settlement, and repair of existing jobs.

## Acceptance

1. Both launch checks accept the floor and later stable v2 releases. They skip
   older or unverified runtimes before preparing the plugin. Launch diagnostics
   identify the reason.
2. The real CLI at the floor and managed default produces one durable shell
   result. A failed subscription or `hello` leaves ordinary ACP available.
3. The settings card avoids the old exact-version instruction on both viewports.
   Public help describes the floor, startup check, and shell outcome scope.

## ASCII UI preview

**UI-01 OpenCode integration card risk note**

The affected text appears in the shared settings card on desktop and phone.
See the [plan preview](plan.md#ascii-ui-preview) for the entry and wrapping rules.

```text
OpenCode integration plugin
The plugin observes native shell terminal facts
through a private loopback callback.
```

## Verification

Run from the repository root. Start with a failing compatibility case at the
normal launch entry. Run the browser checks against the real settings endpoint.
Run the packaged agentctl test again whenever the managed OpenCode default changes.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/opencode-plugin test)
(cd apps && pnpm --filter @kandev/opencode-plugin run build)
(cd apps && pnpm --filter @kandev/opencode-plugin run check:artifact)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/common/opencodeplugin ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/server/opencodeplugin ./internal/profiles ./internal/common/config -run 'Test.*OpenCodePlugin|TestSupportsRuntimeVersion|TestFallbackOpenCode' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/runtimeflags -count=1)
(cd apps/backend && KANDEV_OPENCODE_REAL_E2E=1 go test -trimpath -tags=e2e ./internal/agentctl/server/adapter/e2e -run '^TestOpenCodePluginPackagedShellOutcome$' -count=1 -v)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/feature-toggles-restart.spec.ts --grep 'describes OpenCode plugin compatibility')
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/settings/mobile-feature-toggles-restart.spec.ts --grep 'describes OpenCode plugin compatibility')
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/common/opencodeplugin/version.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_plugin_runtime{,_test}.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch{,_test}.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/host{,_test}.go`
- `apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go`
- `apps/packages/opencode-plugin/src/core/core.ts` and `test/core.test.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/`
- `apps/backend/internal/runtimeflags/registry.go`
- `apps/web/e2e/tests/settings/feature-toggles-restart.spec.ts` and its mobile counterpart
- `docs/public/agents-and-profiles.md`, `tasks-and-workflows.md`, and `configuration.md`

## Dependencies

The existing embedded artifact, private host, and runtime version resolver.
The packaged tests use isolated OpenCode installs and a local model fixture.

## Risks

- The real CLI test must pass through agentctl. The direct plugin probe bypasses
  the launch gates and uses a fixture receiver.
- The test matrix must retain its minimum case when the managed default changes.

## Parallelism

`sequential`

## Inputs

- [Plugin requirements](../../specs/agents/requirements/opencode-kandev-plugin.md)
- [Plugin design](../../specs/agents/system-design/opencode-kandev-plugin.md#compatibility-and-rollout)
- [Background-work requirements](../../specs/agents/requirements/background-work.md)
- [Integration decision](../../decisions/2026-10-28-opencode-integration-plugin.md)
- [Original conformance evidence](../opencode-kandev-plugin/protocol-evidence.md)

## Results

Completed on 2026-12-02.

- Added `MinimumRuntimeVersion` and one strict stable SemVer predicate in
  `internal/common/opencodeplugin`. Eligibility accepts versions at or above
  2.2.0. Prereleases, invalid values, and missing evidence are rejected.
- Both launch checks use the predicate. Native commands use only observed binary
  version evidence. A tolerated probe fallback can still build the native ACP
  command, but it never enables the plugin. A native selection that runs the
  managed package on a remote executor uses the selected managed version.
- Lifecycle and agentctl log fixed skip reasons. A version is included only
  after it parses as stable SemVer. Non-OpenCode launches do not emit OpenCode
  plugin warnings. The settings risk note no longer asks operators to restrict
  the flag to 2.2.0.
- Plugin startup now requires the first native subscription read to remain
  pending or deliver an event. Immediate setup errors, failed reads, and early
  closure reject startup before `hello`. A deferred read failure or closure
  during a held `hello` cancels activation and configuration startup. Failure
  after a behavior starts disposes that behavior.
- The host becomes ready only after a later `activate` operation. It retains the
  lease's negotiated behavior set, omits unnegotiated behaviors from
  configuration, and rejects their observations atomically with the durable
  commit. Empty or repeated post-activation negotiation is unavailable.
- Added floor, later-release, invalid-evidence, probe-fallback, version-mismatch,
  behavior mismatch, empty-negotiation, activation, and startup-failure tests.
- Extended `TestOpenCodePluginPackagedShellOutcome` to install the minimum and
  the managed default from `managed_npm_runtime_versions.json`. Both cases
  committed one failed workload with exit code 3.
- Packaged OpenCode 2.2.0 conformance passed with the activation handshake and
  shipped artifact.
- Targeted Go verification used
  `-run 'Test.*OpenCodePlugin|TestSupportsRuntimeVersion|TestFallbackOpenCode'`
  so the shared predicate and probe-fallback checks ran with the plugin suites.
- Updated the three public help pages and the desktop and phone Feature Toggles
  specs for the stable version range and startup fallback. The work-order
  backend commands use `-tags fts5`.
