---
created: 2026-12-19
status: in_progress
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
  - REQ-AGENTS-MCP-APPLY-003
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
legacy_specs: []
---

# Automatic task MCP updates across providers

## Overview

Expand [task MCP application](../task-mcp-application/plan.md) from verified Codex app-server builds to every MCP provider.
First prove that a completed update survives a later host restart. Then prove the common path with Claude ACP.
Test each additional transport and delivery method independently. Finish with one task that uses several providers.

## Scope

A human changes built-in packages on an existing task. Preserve every [session guarantee](../../specs/agents/requirements/task-mcp-application.md)
and the [workspace lifetime](../../decisions/2026-11-15-provider-refresh-workspace-lifetime.md).
Retain the existing composer and Connections states on desktop and phone. No layout or copy changes are planned.
Exclude workspace policy triggers, third-party server edits, forced cancellation, new chats and transcript injection.

## Technical approach

Keep the SQL coordinator, provider operation journal, immutable generation scopes and queue.
Use the adapter interfaces in `apps/backend/internal/agentctl/server/adapter/provider_replacement.go` and `adapter.go`.
Reuse `verifyProviderReplacementSource`, `verifyProviderActivation` and `verifyProviderBuiltinCatalog` in the sibling API package.
Check support before prepare and after initialization. Readiness can narrow support, never widen it.
Resolve actual provider identity and negotiated protocol for each session. Never infer support from the displayed model.
A named resume or load can acknowledge the configuration without a tool inventory.
Only use this route when the adapter lacks a catalog reader. Show delivered servers with no verified tools.
Preserve strict catalog checks when supported. A stale catalog or failed read cannot use this route.
No new database, restart service, provider preference or UI polling loop is needed.

### Coverage at the starting commit

Compare the test inventory with `Registry.LoadDefaults` in `apps/backend/internal/agent/registry/registry.go`.
The groups below assign proof work. A provider can negotiate multiple paths. Test every available path separately.

| Providers | Transport or attachment | Required proof and expected behavior |
| --- | --- | --- |
| Codex app-server | Native thread on Linux | Retain proven 0.166.0, 0.169.0 and 0.172.0. Test the managed pin and each additional build with the native fixture. |
| Claude | ACP v1, deferred discovery | Prove named resume and settled history. Verify tools in the next model request. |
| OpenCode, other negotiated v2 sessions | ACP v2 | Prove replay completion, scoped servers, background state and server delivery. Verify v1 independently. |
| Pi, Cursor, Muse | Project settings or launch overlay | Verify private generation credentials, ownership, effective inventory and sibling isolation through the actual reader. |
| Codex ACP, Copilot, OpenCode v1 | ACP v1, distinct bridges | Run each managed binary. Verify the actual bridge and underlying agent identity, replay and catalog. |
| Auggie, Amp, Qwen, Kilo Code, Kimi, MiniMax, Kiro, Qoder, Trae, OMP, Devin, Grok, Hermes, Goose, FreeHand, ZCode, Antigravity | Negotiated ACP or provider-specific launch | Exercise each registered path with the same native contract. Check native restore and HTTP support at runtime. |
| Gemini, iFlow, Droid | Recovery disabled in the current agent configuration | Probe named session recovery in isolation. Implement a verified exact-ID path where possible. Never use latest. |
| Dynamic, custom ACP, plugins, passthrough and TUI | Resolved runtime | Match a proven transport and real identity. A plain terminal without MCP has no package target. Mock is test-only. |

Enable every proven combination. For missing helper support or unconfirmed native restore, keep the old provider available with a next-start reason.
For transient work, wait and wake automatically. After retirement, a mismatch closes effects and requires recovery.
Record each incompatible operation and its reproduction. Missing credentials, an absent binary or a skipped run is an evidence gap.
Do not declare universal coverage while any MCP provider lacks a passing case. A provider limitation must remain visible in the results.

## Tests

Paths below are relative to `apps/backend/internal`. Work orders map individual scenarios to AC IDs.
Use isolated homes, an independent decoy conversation and a local model endpoint. Keep provider credentials out of evidence.
For every positive case, ask about tools once, enable Configuration, verify Connections and the provider inventory,
disable Configuration before another prompt, then ask again. Also test a follow-up between the two saves.
Inspect the actual model request or discovery result, conversation identity and number of calls. Chat text alone cannot prove removal.

| Order | AC-AGENTS-MCP-APPLY suffixes | Test file and test |
| --- | --- | --- |
| 01 | 003.6, 003.2, 002.3 | agentctl/server/process/provider_recovery_test.go · TestProviderResumeAfterAppliedUpdate |
| 02 | 001.2, 001.3, 001.6, 001.7, 002.6 | agentctl/server/api/provider_acp_conformance_test.go · TestProviderReplacementClaude and provider_conformance_test.go · TestProviderReplacementManagedCodexConformance |
| 03 | 001.7, 002.5, 002.6 | agentctl/server/adapter/transport/acpv2/provider_replacement_test.go · TestProviderReplacementV2 and real Claude v2 in the API suite |
| 04 | 001.7, 002.1, 002.4, 002.5 | agentctl/server/api/provider_attachment_test.go · TestProviderReplacementAttachment |
| 05 | 001.4, 001.5, 001.7, 002.6 | agent/registry/provider_coverage_test.go · TestProviderReplacementInventory |
| 06 | 001.1, 001.8, 002.2, 002.3, 003.1–003.5 | orchestrator/builtin_mcp_mixed_test.go · TestBuiltinApplicationMixedProviders and existing concurrent save, input, failure and lost-response tests |

## E2E tests

Under `apps/web/e2e/tests/settings/`, extend `task-mcp-application.spec.ts` (chromium) and
`mobile-task-mcp-application.spec.ts` (mobile-chrome) for 001.8, 002.3 and 003.1–003.5.
Exercise the existing UI with controlled delays. Check the real provider paths independently of browser fixtures.
Use the isolated launch procedure in `scripts/dev-isolated` for the native walkthrough. Leave the main instance untouched.

## Work orders

- [x] [01 Recover a previously updated conversation](task-01-recover.md)
- [x] [02 Prove shared ACP replacement with Claude](task-02-acp.md)
- [x] [03 Support negotiated ACP v2](task-03-v2.md)
- [ ] [04 Refresh project and launch attachments](task-04-attachments.md)
- [ ] [05 Cover the provider registry](task-05-inventory.md)
- [ ] [06 Verify mixed sessions and queue delivery](task-06-mixed.md)

Run 01 then 02. Orders 03 and 04 depend on 02. Complete both before 05, then run 06.
On Rusty, run each heavy verification block as one script under the shared lock. Check for existing jobs before starting.

```bash
flock "$XDG_RUNTIME_DIR/kandev-goal-heavy.lock" systemd-run --user --scope -p MemoryMax=8G bash -eu "$verification_script"
```

## Verification results

The starting checkpoint is `36f566f305`. The user subsequently approved configuration acknowledgement without a catalog for ACP.
The real Claude v1 and v2 tests check the model requests after enabling and disabling Configuration.
They also restore twice without an intervening prompt. Pi resumed one chat twice with a trusted project.
Signed-in Cursor on Linux kept the same chat across two replacements. Its catalog and a
read-only test call confirmed that Configuration was available only while enabled.
Windows and macOS builds passed. Native testing on those hosts, Muse and the full provider matrix remain open.
The registry test records unverified paths separately. A successful ACP handshake does not qualify a provider.

## Risks

A provider may silently open a new chat or delay discovery until the next model call.
Some runtimes expose neither a catalog nor complete activity evidence. A project attachment may be shared.
Keep automatic replacement off for the affected path until the native test proves a safe implementation.
