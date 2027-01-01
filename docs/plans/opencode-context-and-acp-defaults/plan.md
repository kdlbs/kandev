---
created: 2026-12-19
status: done
requirements:
  - REQ-AGENTS-ACP-V2-001
  - REQ-AGENTS-ACP-V2-003
  - REQ-AGENTS-OPENCODE-PLUGIN-001
  - REQ-AGENTS-OPENCODE-PLUGIN-004
  - REQ-AGENTS-OPENCODE-PLUGIN-006
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
legacy_specs: []
---

# Implementation Plan: OpenCode context and automatic ACP negotiation

## Overview

Make eligible launches automatic, then show actual model-step usage during
long tool turns. The second order exercises the shipping launch paths from
the first, including fresh fallback and retained-session adoption.

## Decisions

On 2026-12-19 the user requested full retirement of both switches and
accepted per-step reporting. Replace opt-in and rollback expectations in
AC-AGENTS-ACP-V2-001.1–2 and 003.2–3 and AC-AGENTS-OPENCODE-PLUGIN-001.1,
004.1–2 and 004.7 with automatic eligible launches and continued admission.
Repeat negotiate, plugin-launch and retire on the new defaults. Previous
off-state results cannot establish these outcomes.

On 2026-12-19 the user requested a performance review. The proposed
revision to AC-AGENTS-OPENCODE-PLUGIN-006.1, .2 and .5 replaces publication
on every step with immediate first feedback and bounded refreshes. Repeat
native-step, burst-budget, ordering and running-ring on this policy. The
ten-second interval is a design choice subject to verification.

## Scope

### In scope

Retire features.acpV2 / KANDEV_FEATURES_ACP_V2 and features.opencodePlugin /
KANDEV_FEATURES_OPENCODE_PLUGIN across prod, dev and e2e. Preserve old SQLite
rows without applying them. Remove both settings cards. Report the latest
measured context through the existing composer on desktop and phone.

### Out of scope

No new kill switch, broader v2 transport eligibility, change to acpdbg,
token estimation, provider database access, runtime upgrade or billing change.

## Technical approach

Keep protocol preference separate from OpenCode runtime compatibility.
Use the existing plugin subscription, lease, outbox and context projection.
The observed OpenCode 2.5.1 run recorded 41 completed tool steps before
any ACP usage. Treat this as motivation. Require live subscription proof.

| Provider and transport | Eligibility and outcome | Evidence and fallback |
| --- | --- | --- |
| Any local structured ACP task | Ordinary auth, eligible cold, promoted or restored launch offers v2 | negotiate checks one fresh legacy retry before session traffic and errors on ambiguity |
| Remote, gateway, utility, passthrough or non-ACP | Keep existing protocol policy | negotiate checks exclusions |
| Managed or verified native OpenCode 2.x over either ACP version | Existing plugin floor 2.2.0 and compatible executor, enabled modules negotiated separately | plugin-launch checks missing version, older peer, conflict and timeout retain ordinary chat |
| OpenCode 2.x from 2.5.1 | Bound root step and known model limit feed ring | native-step and ordering check parity, fail independently to native reports |
| Other agents or OpenCode v1 | No plugin injection | runtime eligibility tests and unchanged native usage |

## Performance budget

Inspect each completed model step locally. Publish the first valid reading
immediately, then the latest change at most once per ten seconds per active
turn. Suppress identical values before transport. Native ACP takes over
immediately. A turn ending inside the interval may retain the prior reading
if the provider sends no final report.

Timing replay of the first 41 tool-call completions on OpenCode 2.5.1
spanned 1,055 seconds with a median gap of 6.6 seconds. Scheduling a trailing
send at the fixed deadline gave 41 observations at five seconds, 33 at ten
and 28 at fifteen. Ten seconds limits bursts while keeping the ring useful
during a pause. This simulation assumes distinct values, immediate acceptance,
a final deadline and no native takeover. It measures potential submissions,
not CPU time, actual database writes or end-to-end latency.

The plugin shares a bounded queue with terminal observations. Exercise
backpressure and cancellation before rollout. Retain the single existing
subscription and cache model limits. No global polling or new setting.

## ASCII UI preview

### UI-01 Feature Toggles

Settings > System on desktop and phone, after upgrade (AC-AGENTS-ACP-V2-001.1 and AC-AGENTS-OPENCODE-PLUGIN-004.1).

```text
Before                    After
Feature Toggles           Feature Toggles
  ACP v2 preview  [ ]       Other live toggle  [ ]
  OpenCode plugin [ ]
  Other live toggle [ ]
```

Remove both cards and their pending restart notices. Keep the remaining
scrolling list, order and controls. The neighboring label is illustrative.

### UI-02 Running OpenCode chat

Desktop and phone composer during one turn (AC-AGENTS-OPENCODE-PLUGIN-006.1 through .5).

```text
Before first sample     [ Message ... ]       [ Stop ]
After a tool step       [ Message ... ] (12%) [ Stop ]
Hover or tap details    [ 120,000 / 1,000,000 tokens ]
After refresh           [ Message ... ] (12%) [ Stop ]
After refresh interval  [ Message ... ] (15%) [ Stop ]
```

Reuse the existing ring, position and anchored details in the fixed composer.
Numbers and spacing illustrate states. On phone keep the trigger reachable
by touch and the details inside the viewport. Missing evidence preserves
the existing empty or pending state. During a burst the ring holds its last
reading until the next eligible update. No new control or text is required.

## Tests

Each work order's Scenarios block maps exact criteria to checks.
Extend lifecycle/acp_preview_test.go (TestLocalACPSelection and new
TestRetainedACPAdmission), process/acp_preview_test.go (TestLegacyRestart),
lifecycle/opencode_plugin_runtime_test.go (TestOpenCodePluginRuntimeEligibility),
process/opencode_plugin_launch_test.go (TestOpenCodePluginLaunch cases) and
runtimeflags/registry_test.go (new TestGraduatedAgentDefaults).
Add context-window.test.mjs for step calculations and TestOpenCodeContextOrdering
in process/opencode_plugin_delivery_test.go for both protocols.
The burst-budget scenario pairs fake-clock submission counts with
TestOpenCodeContextBudget in orchestrator/event_handlers_git_test.go for
persistence and publication counts.

## E2E tests

- AC-AGENTS-ACP-V2-001.1 and AC-AGENTS-OPENCODE-PLUGIN-004.1 use settings/feature-toggles-restart.spec.ts and settings/candidate-flags.spec.ts on chromium and settings/mobile-feature-toggles-restart.spec.ts on mobile-chrome.
- AC-AGENTS-OPENCODE-PLUGIN-006.1 through .5 use chat/context-window-source.spec.ts on chromium and chat/mobile-context-window-source.spec.ts on mobile-chrome. Pair browser evidence with TestOpenCodePluginContextWindow in adapter/e2e/opencode_plugin_test.go. A seeded ring alone cannot prove provider delivery.

## Work orders

- [x] [Task 01: Retire both switches and preserve launch compatibility](task-01-agent-defaults.md)
- [x] [Task 02: Keep OpenCode context current during long turns](task-02-context-window.md)

## Verification results

All required checks passed on 2026-12-19.

- Task 01: runtime flag/profile/config tests, lifecycle/process/config tests, the features contract test, web typecheck and lint, managed desktop (7/7) and phone (3/3) settings Playwright tests, public-doc validation, spec validation and `git diff --check` passed.
- Task 02: opencode plugin typecheck, 67/67 tests, build and artifact check passed; Go plugin/process/adapter/orchestrator/SQLite/watcher/mock-agent tests passed; the opt-in real OpenCode E2E passed for 2.5.1 context refresh/native precedence plus 2.4.2 ineligible context and 2.2.0/2.4.2 shell and scheduled behavior; managed desktop (4/4) and phone (4/4) context Playwright tests passed with captured states inspected.
- Go lint passed across the changed packages after the final fixes, and `git diff --check` reported no whitespace errors.
- Post-review fixes: actual PostgreSQL 16 context-window parity (native/plugin/native, excluded baselines, reset and compaction counts) passed; plugin regression coverage passed 79/79 plus the reviewer and 64/65/100-step replay probes for native ordering, stale rebind/replay, backpressure restoration, healthy later lower readings, and bounded lookup failure/timeout/teardown recovery; the embedded plugin artifact was rebuilt and real OpenCode E2E rerun; package handoff now includes the release highlight and passes against base `ed182187b956647efffb56a9bff88e3f682ec092`.
- Merged-main recheck after base `42482de0` added the SSO workflow dependencies: the SSO editor-clock overlay and 11 workflow unit tests passed; runtimeflag/config/profile and focused Go package tests, the 79/79 plugin suite plus build and artifact verification, the web feature contract (13/13), real OpenCode E2E, desktop (11/11) and mobile (7/7) Playwright runs, public-doc validation, decision/specification validation and specification lint all passed; `git diff --check` reported no whitespace errors. The feature diff relative to `main` remains 158 files (7846 insertions, 808 deletions).
- Default ACP v2 preview parity fixup on 2026-12-20: mock-agent preview now defaults to ACP v2 single-process launch with an explicit `E2E_MOCK_AGENT_ACP_V1` opt-out for v1-only fixtures; ACP v2 parity was restored for incremental shell output compaction, silent configuration command feedback, delayed-resume stderr boot messages, prompt error retention, reset-context session close, attachment materialization, startup model notices and Codex MCP startup warnings. Final-tree acpv2, mock-agent and process Go tests (including the reviewer overlay `TestRenewalReplay`), changed-Go lint (0 issues), web typecheck/oxlint/Prettier and 99 fresh desktop/mobile Playwright tests passed; `git diff --check` reported no whitespace errors.
- CI correction on 2026-12-20 after head `22ce2edf87`: restored opt-in `E2E_MOCK_AGENT_ACP_V2` so ordinary E2E fixtures keep the legacy v1 mock-agent peer response and one-time fresh v1 fallback; explicit ACP v2 specs and launch-count-sensitive managed-runtime/launch-wrapper fixtures opt into v2. Removed the 48 broad legacy opt-outs and temporary helper. Final-tree process/acpv2/mock-agent Go tests, changed-Go lint (0 issues), web typecheck/oxlint/Prettier and 154 fresh targeted desktop/mobile Playwright tests passed (2 controlled-Sprite skips per viewport); `git diff --check` reported no whitespace errors.

Evidence is stored under `docs/plans/opencode-context-and-acp-defaults/evidence/`.

## Risks

Older peers may reject negotiation and provider event availability can differ
by version. Run the high-risk checks first in each order. No shipped override
remains after upgrade. Recovery from a regression requires a release fix or
rollback. Preserve user configuration and active sessions.

## Open questions

No product decisions remain. Packaged event timing and model limit parity
are implementation prerequisites. If either fails, record the missing evidence
and keep the context order open.
