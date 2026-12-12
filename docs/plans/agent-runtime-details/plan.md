---
created: 2026-12-12
status: implemented
requirements:
  - REQ-AGENTS-RUNTIME-IDENTITY-001
  - REQ-AGENTS-CODEX-SETTINGS-001
  - REQ-AGENTS-HOST-CLI-001
system_design:
  - ../../specs/agents/system-design/runtime-identity-display.md
  - ../../specs/agents/system-design/codex-settings-labels.md
  - ../../specs/agents/system-design/host-cli-model-discovery.md
legacy_specs: []
---

# Simplify the installed agent cards

## Overview

Make Settings > Agents easier to scan by moving runtime text and diagnostics
behind a single info action on every installed agent card. The agent system
owns this change because it owns selected runtime identity and local CLI
evidence. One work order delivers the card, its details surface, and desktop
and phone verification.

## Scope

Cover installed cards, including saved agents shown as unavailable. Keep
identity, status badges, sign-in or setup guidance, profile actions, runtime
updates, and profile collapse directly accessible as applicable. Move the
passive runtime fields and local diagnostic evidence into one surface.

Out of scope are the install catalog, profile editor, Runtime updates
manager, and backend runtime selection, discovery, and update behavior.

## Technical approach

Move the entry point for `AgentRuntimeSummary` from `InstalledAgentIdentity`
to a ghost info button in `InstalledAgentCard`'s action group. Reuse
`presentAgentRuntimeIdentity` and `presentHostCLIVersion`. Use the shared
`Popover` and `Drawer` primitives. The Settings info control provides the
icon and drawer precedent. A click-open layer makes technical values
selectable and keeps the card in view. See the [runtime identity design](../../specs/agents/system-design/runtime-identity-display.md).

## ASCII UI preview

### UI-01 Compact card and open popover

Settings > Agents, fine-pointer desktop. The closed header sits above the
profile list. The open layer is anchored to the info button and stays inside
the viewport.

```text
+-----------------------------------------------------------------------+
| Pi  [MCP] [Configured]         [i] [Updates] [Collapse] [New profile] |
+-----------------------------------------------------------------------+
| Pi profile                                                            |
+-----------------------------------------------------------------------+

                                +-------------------------------------+
                                | Pi runtime details                  |
                                |                                     |
                                | For new sessions                    |
                                | Managed by Kandev                   |
                                | pi-acp / 0.0.35                     |
                                +-------------------------------------+
```

With a detected CLI, the same panel shows Diagnostics directly beneath
the selected runtime. A managed Codex ACP example makes the distinction
between the selected bridge and local CLI visible.

```text
+----------------------------------------------+
| Codex runtime details                        |
|                                              |
| For new sessions                             |
| ACP bridge / 2.14.0                          |
| Managed by Kandev                            |
| @agentclientprotocol/codex-acp               |
|                                              |
| Diagnostics                                  |
| /opt/homebrew/bin/codex                      |
| Local CLI: Codex 0.177.1                     |
+----------------------------------------------+
```

### UI-02 Phone card and open drawer

Settings > Agents at phone width. The title and state sit above the card
actions. Tapping the info icon opens a bottom drawer over the list.

```text
+------------------------------------------+
| Codex  [MCP] [Configured]                |
| [i] [Updates] [Collapse] [New profile]   |
+------------------------------------------+

+------------------------------------------+
| Codex runtime details                    |
|                                          |
| For new sessions                         |
| ACP bridge / 2.14.0                      |
| Managed by Kandev                        |
| @agentclientprotocol/codex-acp           |
|                                          |
| Diagnostics                              |
| /opt/homebrew/bin/codex                  |
| Local CLI: Codex 0.177.1                 |
|                                          |
| [                Close                 ] |
+------------------------------------------+
```

The title and Close action stay in view when the body scrolls. Leave space
below Close for the bottom safe area. The icon has a 44px touch target.
Grouping, action placement, and selected-versus-local distinction are
structural. Agent names, paths, and versions illustrate the layout.
Both views cover AC-AGENTS-RUNTIME-IDENTITY-001.1 through .7.

## Tests

Extend `installed-agent-card.test.tsx` for opening details while profiles
are collapsed. Update `agent-runtime-summary.test.tsx` for managed Codex
identity, distinct CLI evidence, package visibility without host evidence,
and unknown version. The identity reducer tests cover native, managed,
harness-owned, and custom data.

## E2E tests

- **Chromium**. Extend `agent-runtime-identity.spec.ts` for the compact header,
  keyboard activation and dismissal, focus return, the two distinct
  version sources, and the 44px target and drawer at narrow fine-pointer width.
- **Mobile Chrome**. Extend `mobile-agent-runtime-identity.spec.ts` for tap,
  drawer closure and focus, 44px targets, and a long path that fits and scrolls
  inside the surface. Both identity specs retain the read-only request checks.
- **Both projects**. Update the existing host CLI cases to open Runtime details
  for the Codex bridge and local CLI assertions. Run the existing Antigravity
  setup cases for the direct CLI setup action.

See the [work order](task-01-runtime-details-action.md#verification) for the
commands and criteria.

## Work orders

- [x] [Task 01: Move runtime details behind the info action](task-01-runtime-details-action.md)

## Verification results

Verified on 2026-12-12 with 38 focused Vitest tests, seven Chromium tests,
and seven Mobile Chrome tests. Typecheck, localization, and documentation
checks passed. The [work order](task-01-runtime-details-action.md#results)
records the rendered states and verification details.

## Risks

The existing Antigravity setup guide is rendered alongside passive runtime
text. Keep it directly accessible on the card. Preserve the difference
between effective runtime and observed CLI versions, especially for Codex
and agents with a managed fallback. Check portaled details in the rendered
viewport so long values cannot extend the page width.
