---
id: "02-saved-login-warning"
specification_version: 1
title: "Warn about a saved login"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-005
acceptance_criteria:
  - AC-AGENTS-PROFILE-DISCOVERY-005.1
  - AC-AGENTS-PROFILE-DISCOVERY-005.2
  - AC-AGENTS-PROFILE-DISCOVERY-005.3
  - AC-AGENTS-PROFILE-DISCOVERY-005.4
  - AC-AGENTS-PROFILE-DISCOVERY-005.5
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
---

# Task 02: Warn about a saved login

## Summary

When a profile provides `OPENCODE_API_KEY` but its store has an active login,
show a nonblocking warning in the editor. Document how to use two accounts.

## In scope

- The standalone store check, its OpenCode v2 runtime gate, and its optional
  response field.
- The warning, its copy in all supported locales, and desktop and phone tests.
- A "Use two OpenCode accounts" section in `docs/public/agents-and-profiles.md`.

## Out of scope

- Blocking Save, changing a login, or creating the second data folder.
- OpenCode v1, command prefixes, remote executors, and other agents.

## Acceptance

- The warning appears only when a profile key and an active login are both found.
- Identify the runtime only from the resolved command that the probe launched:
  match managed commands with the v2 runtime spec and detect native versions
  from the launched `opencode` binary. Do not reread runtime selection.
- Run the export only for a stable v2 version 2.1.2 or later. OpenCode v1,
  older or prerelease v2, unknown command shapes, missing versions, and native
  detection failures must not call the runner or show a warning.
- One 10-second deadline covers native detection and export. Every check
  failure leaves discovery unchanged and shows no warning.
- Tests with marker secrets prove that no credential data reaches the result or
  the logs.

## UI mocks

Match `UI-01` and `UI-02` in [mocks.html](mocks.html): an inline warning below
the model and mode controls, with an icon, a title, one sentence, and no action
(AC-AGENTS-PROFILE-DISCOVERY-005.1 and 005.5).

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6605.json","apps/backend/internal/agent/agents/opencode_native_detect.go","apps/backend/internal/agent/agents/opencode_native_detect_test.go","apps/backend/internal/agent/hostutility/opencode_saved_login.go","apps/backend/internal/agent/hostutility/opencode_saved_login_test.go","apps/backend/internal/agent/hostutility/profile_probe.go","apps/backend/internal/agent/hostutility/types.go","apps/backend/internal/agent/managedruntime/opencode_credentials_test.go","apps/backend/internal/agent/settings/controller/profile_discovery.go","apps/backend/internal/agent/settings/controller/profile_discovery_test.go","apps/backend/internal/agent/settings/dto/dto.go","apps/backend/internal/common/opencode/runtime.go","apps/web/components/settings/profile-form-fields.tsx","apps/web/e2e/tests/settings/mobile-opencode-saved-login-warning.spec.ts","apps/web/e2e/tests/settings/opencode-saved-login-warning-helpers.ts","apps/web/e2e/tests/settings/opencode-saved-login-warning.spec.ts","apps/web/hooks/domains/settings/use-profile-model-capabilities-saved-login.test.tsx","apps/web/hooks/domains/settings/use-profile-model-capabilities.ts","apps/web/lib/types/http-agents.ts","apps/web/src/locales/en/agents.json","apps/web/src/locales/fr/agents.json","apps/web/src/locales/ja/agents.json","apps/web/src/locales/ko/agents.json","apps/web/src/locales/pseudo/agents.json","apps/web/src/locales/pt-pt/agents.json","apps/web/src/locales/zh-cn/agents.json","apps/web/src/locales/zh-hk/agents.json","apps/web/src/locales/zh-tw/agents.json","docs/public/agents-and-profiles.md","docs/public/coverage.json"],"scenarios":[{"id":"store-check","ac":["AC-AGENTS-PROFILE-DISCOVERY-005.1","AC-AGENTS-PROFILE-DISCOVERY-005.2","AC-AGENTS-PROFILE-DISCOVERY-005.3","AC-AGENTS-PROFILE-DISCOVERY-005.4"],"owner":"02-saved-login-warning","setup":"managed v2 at and above the floor, v1, older and prerelease v2; native v2 at and below the floor, v1, prerelease, and undetectable runtimes; and a fake runner with active, inactive, unrelated, empty, malformed, failed, and timed-out exports containing marker secrets","action":"probe with and without the key, then refresh","expected":"only a proven stable v2 runtime at 2.1.2 or later calls the runner; native detection and export share one 10-second deadline; the field is set only for an active OpenCode login with a key; the command has --standalone; refresh repeats the check; and no marker is exposed","check":"go test TestOpenCodeSavedLoginOverride","surfaces":[]},{"id":"editor-warning","ac":["AC-AGENTS-PROFILE-DISCOVERY-005.1","AC-AGENTS-PROFILE-DISCOVERY-005.4","AC-AGENTS-PROFILE-DISCOVERY-005.5"],"owner":"02-saved-login-warning","setup":"an OpenCode profile whose probe response has overridden_env_key","action":"open the editor, edit a variable, then refresh with the field absent","expected":"the warning is visible, hides when stale, stays hidden after refresh, Save stays available, and the page does not overflow","check":"Playwright desktop and phone specs","surfaces":["desktop/warning","phone/warning"]}]}
```

## Verification

The highest risk is a check that exposes secrets or reads the wrong store.
`store-check` covers both. `editor-warning` covers the user journey.

```bash
(cd apps/backend && go test -p 3 -trimpath -tags fts5 ./internal/agent/hostutility/ -run 'TestOpenCodeSavedLoginOverride|TestCopilotFusionProfileProbe')
(cd apps/backend && go test -p 3 -trimpath -tags fts5 ./internal/agent/settings/controller/ -run 'ProfileDiscovery|ProfileDynamicModels')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-profile-model-capabilities-saved-login.test.tsx)
(cd apps/web && pnpm run lint:i18n)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project=chromium e2e/tests/settings/opencode-saved-login-warning.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project=mobile-chrome e2e/tests/settings/mobile-opencode-saved-login-warning.spec.ts)
```

## Files likely touched

- `apps/backend/internal/agent/hostutility/opencode_saved_login.go` and its test
- `apps/backend/internal/agent/hostutility/profile_probe.go` and `types.go`
- `apps/backend/internal/agent/agents/opencode_native_detect.go` and its test
- `apps/backend/internal/common/opencode/runtime.go`
- `apps/backend/internal/agent/managedruntime/opencode_credentials_test.go`
- `apps/backend/internal/agent/settings/controller/profile_discovery.go`
- `apps/backend/internal/agent/settings/dto/dto.go`
- `apps/web/lib/types/http-agents.ts`
- `apps/web/hooks/domains/settings/use-profile-model-capabilities.ts`
- `apps/web/hooks/domains/settings/use-profile-model-capabilities-saved-login.test.tsx`
- `apps/web/components/settings/profile-form-fields.tsx`
- `apps/web/src/locales/*/agents.json`
- `apps/web/e2e/tests/settings/opencode-saved-login-warning-helpers.ts`
- `apps/web/e2e/tests/settings/opencode-saved-login-warning.spec.ts`
- `apps/web/e2e/tests/settings/mobile-opencode-saved-login-warning.spec.ts`
- `docs/public/agents-and-profiles.md`
- `docs/public/coverage.json`

## Dependencies

None.

## Risks

- Without `--standalone`, the CLI reports the shared service's login.
- A managed runtime starts through `npx` and can be slower than 0.3 seconds.

## Parallelism

`parallel-safe`

## Inputs

- [Saved login precedence](../../specs/agents/system-design/profile-capability-discovery.md#saved-login-precedence).
- `hostutility/profile_probe.go`: `probeProfileCapabilitiesFlight`, where the
  Copilot side probe is called.
- `agents/managed_npm_runtime.go`: `MatchRuntimeCommand`, and
  `agents/opencode_native_detect.go`: `DetectOpenCodeNativeRuntime`, the two
  sources of runtime identity.
- `common/opencode/runtime.go`: `SupportsCredentials`, the version floor to
  export and reuse. `Runtime.CredentialCommand` rejects native runtimes, so do
  not use it here.
- `hostutility/copilot_plugins_test.go`: `TestCopilotFusionProfileProbe`, the
  pattern to follow.
- `copilotplugins/runner.go`: `Runner` and `ExecRunner`.
- `use-profile-model-capabilities.ts`: `copilotFusionTiers`, the ready-state
  gate to copy.

## Results

```json
[
  {"id":"store-check","attempt":1,"revision":"dc4f5ecbcd3e0c43d8eacc64c2b1e78344ddcc16 (dirty working tree)","digest":"81bb6e74e5016571d7c449a9836bdb3866e390efa76546aaa6ea0bcc912a5d49","observed":"Managed and native stable OpenCode v2 checks passed. Managed v1, older or prerelease v2, native v1, native v2 below 2.1.2, undetectable runtimes, and invalid command shapes did not call the runner. Managed and native profile flags remained supported. Native detection and export shared one deadline. Active supported exports returned only the key name; errors left discovery unchanged and leaked no secrets.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused-after-gate.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-after-gate.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-focused-after-gate.log":"381d01297cce2e26ba0be5383e41b3186c22df3ef591e1a9f8c4a022e8340ef9","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-after-gate.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"},
  {"id":"editor-warning","attempt":1,"revision":"dc4f5ecbcd3e0c43d8eacc64c2b1e78344ddcc16 (dirty working tree)","digest":"81bb6e74e5016571d7c449a9836bdb3866e390efa76546aaa6ea0bcc912a5d49","observed":"Desktop and phone journeys pass with warning visibility, save availability, stale-context hiding, refresh behavior, and no phone overflow. The first desktop attempt stopped in fixture setup because OpenCode is not seeded in E2E; the fixture now uses the seeded mock agent and stubs the OpenCode catalog and probe.","evidence":["/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/web-hook-tests.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/web-typecheck.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/i18n.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/docs-spec-after-gate.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/e2e-mobile.log"],"sha256":{"/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/web-hook-tests.log":"480dad977c9ff521b7f30f810a68013341ee89e1f152d3ab7e74f113fd02f920","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/web-typecheck.log":"077b565a5dc3f6ee0527b5b49bc1bce29b9313cefd19d90de9010b828c37518b","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/i18n.log":"87f9ffa8f543bcd313e2e52808c9cf71f345818649bfa654617ee8c409bd537f","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/docs-spec-after-gate.log":"abcd59bfde7acf68a61d1ee67217b47e59b85b3aefca510bcce81dd31dbcaa11","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/e2e-desktop.log":"1dbf4d3749f88d6086ba74f05b968172d2cb07cc3699e3f61e9c0755ed426afb","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/e2e-mobile.log":"3846962bac4392351e18295d63a5e24b424f4418861ac17cf9f6496068363602","apps/web/.pr-assets/opencode-saved-login-warning-shows-the-warning-without-blocking-save-and-hides-it-for-stale-settings--opencode-saved-login-warning.png":"8978c8c1617d07d4899c25d50b59664c8ea9321ac23cf515227d76203118a8b1","apps/web/.pr-assets/mobile-opencode-saved-login-warning-keeps-the-warning-readable-and-hidden-for-stale-settings-without-overflow--opencode-saved-login-warning.png":"2f42bcf084142615a9ca27acfeed4f93688099595fa7b00b8e90cef87f4b7fd7","/home/worker/.cache/kdev-control/runs/7718e08d-20270101-implement/go-lint-after-gate.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass","review":{"desktop/warning":{"capture":"apps/web/.pr-assets/opencode-saved-login-warning-shows-the-warning-without-blocking-save-and-hides-it-for-stale-settings--opencode-saved-login-warning.png","simplicity_verdict":"pass","simplicity":"The warning sits directly below model and mode with no action; Save remains available.","visual_verdict":"pass","visual":"The desktop warning fits its section and keeps the model controls clear."},"phone/warning":{"capture":"apps/web/.pr-assets/mobile-opencode-saved-login-warning-keeps-the-warning-readable-and-hidden-for-stale-settings-without-overflow--opencode-saved-login-warning.png","simplicity_verdict":"pass","simplicity":"The warning remains inline below model and mode controls and adds no action.","visual_verdict":"pass","visual":"The warning copy wraps on the phone and the overflow assertion passes."}}}
]
```
