---
created: 2026-12-17
status: draft
requirements:
  - REQ-AGENTS-ZCODE-001
  - REQ-AGENTS-ZCODE-002
system_design:
  - ../../specs/agents/system-design/zcode-acp-agent.md
legacy_specs: []
---

# Implementation plan for ZCode model selection

## Overview

Deliver the [ZCode requirements](../../specs/agents/requirements/zcode-acp-agent.md)
in one work order. Expose all models advertised by ZCode and exercise the same launch command
through model discovery, a saved profile and a real task. These steps belong
together because a successful probe can still yield an unusable model.

## Scope

### In scope

- Local structured chat through an operator-installed ZCode CLI and managed community
  bridge, profile selection, model enforcement and recovery.
- Setup instructions in `docs/public/agents-and-profiles.md` and desktop and
  phone checks of existing controls.

### Out of scope

Native CLI installation, remote provisioning, credential storage, passthrough,
direct model APIs, new protocol adapters and changes to other agents.

## Technical approach

Implement the [runtime design](../../specs/agents/system-design/zcode-acp-agent.md)
as `NewZCodeACP` in `apps/backend/internal/agent/agents/zcode_acp.go`.
Wire `Registry.LoadDefaults` in `agent/registry/registry.go` and the managed
package in `agent/agents/managed_npm_runtime.go` and its version catalog under the same backend
internal root. Reuse typed ACP selection and the existing profile policy.

| Runtime | Transport and identity | Behavior | Evidence | Unavailable or incompatible |
| --- | --- | --- | --- | --- |
| ZCode via zcode-acp-server 0.118.1 | ACP v1, provider-qualified model select | Launch the chosen GLM-5.3 on ZCode | Fixture transcript and signed-in task | Missing binary fails detection. Exact selection failure stops launch. |
| ZCode CLI alone | ZCode Protocol | No ACP launch | CLI-only detection test | Require the community bridge |
| Other ACP agents | Existing typed or legacy catalogs | Keep their own selection and permission behavior | Utility allowlist and sessionmodel suites | Existing policy applies |

## ASCII UI preview

**UI-01. Settings > Agents > ZCode > profile** covers AC-AGENTS-ZCODE-001.2.
The model selector uses a popover on desktop and a bottom drawer on phone.

```text
Desktop                               Phone
ZCode / Profile                       < ZCode / Profile
Start model  [GLM-5.3 v]              Start model [GLM-5.3 v]
             | * GLM-5.3       |      +-----------------------+
             |   GLM-5.3-Flash |      | Model             [x] |
Fallback settings                     | * GLM-5.3             |
[x] Require exact model               |   GLM-5.3-Flash       |
                    [Save]            +-----------------------+
```

After closing the drawer the phone profile offers the same fallback controls
and Save. Keep the existing ModelConfigSheet fixed header, single scrolling
body and safe-area clearance. Preserve keyboard focus return and 44px touch
targets. If a refresh loses the model, retain the saved value with the
existing advisory.

**UI-02. Task chat** covers AC-AGENTS-ZCODE-002.1 through 002.4.
Use existing task navigation and chat controls on both layouts.

```text
ZCode / GLM-5.3
  Assistant response
  File approval       [Deny] [Allow]

  Model unavailable   (strict launch stopped)
  Sign-in needed      (refresh after signing in)
```

Rows illustrate separate states. Text, alignment and sample alternatives
are illustrative. The existing controls, model identity, visible outcome and
recovery route are required. No layout or translation changes are planned.

## Tests

- AC-AGENTS-ZCODE-001.1 and 002.2 use `TestZCodeACPDiscovery` and
  `TestZCodeACPCommands` in `zcode_acp_test.go`, plus
  `TestEveryDefaultRegistrationHasAnExplicitRuntimeUpdateCapability` in
  `runtime_update_coverage_test.go` and
  `TestProbeAllowlist_CoversEveryEnabledInferenceAgent` in `probe_allowlist_test.go`.
- AC-AGENTS-ZCODE-002.1 and 002.3 reuse `TestApply_UsesModelConfigOption`
  and `TestApply_PropagatesSetConfigOptionError` in
  `sessionmodel/sessionmodel_test.go`. Prove identity and ordering at the
  consuming session using the fixture below.

## E2E tests

Run `exerciseZCodeProfile` from `apps/web/e2e/tests/settings/zcode-agent.spec.ts`
(chromium) and `mobile-zcode-agent.spec.ts` (mobile-chrome). Both cover
AC-AGENTS-ZCODE-001.2 and AC-AGENTS-ZCODE-002.1 through 002.4. Use the
MiniMax setup helper as the example for isolated PATH fixtures, persisted
profile readback and task execution. A signed-in local smoke check completes
the evidence for 002.1. See the [verification steps](task-01-zcode-profile.md#verification).

## Work orders

- [ ] [Task 01. Run GLM-5.3 tasks with a ZCode profile](task-01-zcode-profile.md)

## Verification results

The registration tests first failed with the absent package and missing
registry entry. The isolated ZCode Go tests now pass, including the managed
version and discovery checks. A clean-home probe of 0.118.1 reported HTTP MCP,
GLM-5.3 and build mode. The test peer separately handled model rejection,
permission denial, authentication errors and follow-up prompts.

The catalog regression tests first reproduced six concurrent version
processes and a missing CLI entry. The focused run now passes. In an
isolated test with synthetic providers, resolving the JavaScript entry
expanded the bridge's list from three to five. Kandev returned all five
IDs and persisted each exact choice. A CLI-only login returned the bridge's
single fallback option. Providing the corresponding Desktop plan selection
in an isolated preview exposed GLM-5.4, GLM-5.3 and GLM-5.3-Flash. Kandev
does not create that selection or change ZCode account files.

The interrupted Chromium build produced no browser result or capture.
Desktop and mobile verification, broader tests and
linters remain for CI. A signed-in turn with an eligible test account is
still required to verify GLM-5.3 access.

## Risks

- An unauthenticated bridge can advertise GLM-5.3. Require a completed
  turn with runtime model evidence. A label or model self-report cannot prove it.
- A different provider prefix after session creation can invalidate a saved
  selection. Preserve exact identity and show the failure.
- The independent bridge has access to local ZCode state. Document its
  provenance, supported version, permission defaults and configuration precedence.

## Decisions

2026-12-17. The user requested full implementation after the recommendation
to follow Claude and Codex with a pinned managed npm bridge. This replaces
manual bridge installation in AC-AGENTS-ZCODE-001.1. Repeat discovery and
all dependent profile, conversation, model-recovery, sign-in and live
checks with the managed command. Native ZCode remains user-installed.

2026-12-17. The user restricted local verification to isolated tests.
Keep builds, Playwright, full suites and linters on CI. This leaves profile,
conversation, model-recovery and sign-in open. Run live verification on a
separate authorized runner with an eligible account.

2026-12-17. The user asked for every advertised model. Extend
AC-AGENTS-ZCODE-001.1, 001.2 and 002.1 beyond GLM-5.3 to the complete ACP
catalog, including custom providers. Keep GLM-5.3 as the live test case.
The preview returned one fallback option through a shell launcher and hit
its memory limit during concurrent discovery. Resolve linked CLI entries
and share overlapping version checks. Repeat discovery, profile,
conversation, model-recovery, sign-in and live checks with these changes.
