---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-GROK-001
  - REQ-AGENTS-GROK-002
  - REQ-AGENTS-GROK-003
system_design:
  - ../../specs/agents/system-design/unified-grok.md
legacy_specs: []
---

# Unified Grok CLI support

## Overview

[Requirements](../../specs/agents/requirements/unified-grok.md) cover the transition from two installed CLIs. Establish runtime identity before enabling terminal support and migration. The debugger correction is independent.

## Scope

### In scope

Setup, manual update guidance, discovery, optional profile migration, chat, diagnostic MCP and terminal parity.

### Out of scope

Transcript conversion, subscription management and automatic updates.

## Technical approach

Reuse GrokACP, NativeUpdateCheckSpec, the concrete Settings > Agents create route and ADR 0014. No database migration. Keep the existing provider IDs. See the [design](../../specs/agents/system-design/unified-grok.md) for command contracts.

| Runtime and transport | Identity and behavior | Proof | Unsupported case |
| --- | --- | --- | --- |
| Unified Grok ACP v1 | grok-acp, native JSON, dynamic config | runtime and profiles | Unknown status or reselect |
| Grok PTY | 2.x project tools | terminal | Refuse unsafe launch |
| Legacy Grok ACP | 1.x existing launch | runtime | Manual migration guidance |
| Cursor ACP | cursor-acp, independent executable | settings journey | Preserve unavailable profile |
| Diagnostic ACP | v1 booleans, v2 existing parser | sentinel | Report missing observations |

Use apps/web/app/settings/agents/page.tsx, installed-agent-card.tsx and agents/agent-profiles-section.tsx for entry. Open /settings/agents/grok-acp?mode=create with a source ID. Use [agentId]/page.tsx, agent-save-helpers.ts, agent-profile-page.tsx and profile-form-fields.tsx for the draft. The manual runtime guidance surface owns Retry. Localize agents.json in every supported locale. Task 01 covers both production version readers and cache invalidation. Task 03 requires exclusive local worktree ownership. Task 04 verifies typed and legacy switching and account refresh before save.

## ASCII UI preview

UI-01. Setup and Settings > Agents. Desktop and phone use the same vertical order. On phone stack actions, keep the body scrollable and the save action reachable. Reuse localized controls. Labels and spacing are illustrative. Keep the warning before Save and automatic approval off by default.

```text
Grok (recommended)      [Set up]
  Update guidance
  Checking... / 2.0.25 current / Unknown [Retry]
  Update available      [View instructions]
Cursor (legacy)         [Create Grok profile]

New Grok profile (separate page)
  Account               [Sign in]
  Model                 [grok-4.7 v]
  Reasoning             [High v]
  Fast                  [ ]
  CLI passthrough       [ ]
  Always approve tools  [ ]
  Review omitted Cursor settings
  [Cancel]              [Save profile]
```

Show only the applicable status, authentication and supported option rows. When a model is unavailable show a labelled replacement selector and disable save until valid. Verify in the integrated settings journey.

UI-01 covers AC-AGENTS-GROK-001.1, AC-AGENTS-GROK-001.2, AC-AGENTS-GROK-002.1, AC-AGENTS-GROK-002.2 and AC-AGENTS-GROK-003.2.

## Tests

Planned cases under apps/backend/internal cover both 001 criteria in agent/agents/grok_update_check_test.go (TestGrokNativeCheck) and grok_acp_test.go (TestGrokDiscovery), 002.2 in agentctl/acpcompat/grok_test.go (TestGrokModelSwitch), 003.1 in agent/acpdbg/ops_test.go (TestMCPGrok) and 003.2 in agent/mcpconfig/passthrough_test.go (TestGrokPassthrough). Cover 002.1 in components/settings/grok-profile-migration.test.ts with a safe migration draft test. Run focused local checks per order. Keep broad Go lint and suite runs in existing CI.

## E2E tests

Run tests/settings/unified-grok.spec.ts on chromium and tests/settings/mobile-unified-grok.spec.ts on mobile-chrome for all UI-01 criteria. Record the shared journey once in task 05. Use controlled fixtures for account changes and check actual protocol discovery separately in task 02.

## Work orders

- [x] [Task 01: Detect and check unified Grok](task-01-runtime.md)
- [x] [Task 02: Match ACP server discovery frames](task-02-sentinel.md)
- [x] [Task 03: Launch isolated Grok terminals](task-03-terminal.md)
- [x] [Task 04: Offer migration and refresh model options](task-04-profiles.md)
- [x] [Task 05: Verify Grok setup through session recovery](task-05-settings-journey.md)

## Verification results

Focused backend checks and the isolated process regression passed. The live debugger reached MCP initialization and tools/list with unified Grok 2.0.25. Web type checks and 39 targeted tests passed. Chromium passed both Playwright cases, and mobile Chrome passed its journey. Work orders retain the command evidence and the desktop and phone captures.

## Risks

The public npm version diverges from the executable. Older Cursor builds may lack channel support. A model change can remove effort controls. A copied permission could bypass prompts. Assert these cases before relying on migration.
