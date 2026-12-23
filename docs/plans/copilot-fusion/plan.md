---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-COPILOT-FUSION-001
system_design:
  - ../../specs/agents/system-design/copilot-fusion.md
legacy_specs: []
---

# Copilot Fusion profile support

## Overview

Implement [the launch preference](../../specs/agents/requirements/copilot-fusion.md)
in one vertical slice. Qualify the runtime first, then connect discovery,
profile editing and launch. Keep the feature independent of the shared picker.

## Scope

Only concrete Copilot ACP profiles. No changes to other providers, CLI
passthrough, existing sessions or the global model catalog. No pricing,
embedded tier catalog, guessed account eligibility or background inference.

## Technical approach

Use the [profile design](../../specs/agents/system-design/copilot-fusion.md).
On 2026-12-23, CLI 1.0.129 listed `fusionTier` separately from `autoTier`
in `copilot help config`. Default ACP returned two Auto entries. With saved
effort, a Fusion launch failed during session creation. Passing
`--reasoning-effort none` in the same command allowed Standard and High to
start with current model `auto` and no tier or reasoning option. A separate
empty home lacked the normal catalog and rejected High. This is not evidence
about the user's entitlement. No model prompt was sent.

| Context | Handling | Evidence |
| --- | --- | --- |
| Copilot ACP, recognized help | Offer runtime IDs as requests | Parser, editor and launch tests |
| Unrecognized help or runtime | No guessed tiers; preserve ordinary models and saved values | Recovery test |
| Auto response without tier | Never display a verified tier | ACP handshake and mock |
| Other providers and shared pickers | No synthetic model or extra field | Negative controls |

## ASCII UI preview

UI-01: Full profile editor, desktop and phone, 001.1-001.4. IDs below are
illustrative. Only the profile Start model picker offers Fusion; mode remains independent.

```text
Desktop, off
Start model [Sonnet v]            Start mode [Agent v]

Desktop, requested
Start model [Copilot Fusion / High v]    Start mode [Agent v]
  Copilot Fusion
  Auto
  Sonnet
  Fusion tier                     Learn more
  [ Standard | High | Max ]
Applies to new sessions. Copilot decides which models run.

Phone, saved tier no longer listed
Start model     [Copilot Fusion / High v]
Start mode      [Agent v]
High unavailable. [Remove Fusion]
```

Reuse profile loading feedback in place during checks. Phone follows
`mobile-copilot-profile-long-context.spec.ts` for profile navigation and
the existing touch selector for choices. Keep 44px touch targets, normal
desktop density, page scrolling and focus return. No hover-only guidance.

## Tests

`TestCopilotFusionProfileProbe` covers runtime candidates, credential isolation and malformed help;
`TestCopilotFusionLaunch` checks final argv, conflicts and ordinary profiles.
`profile-model-fields.test.tsx` covers reversible draft changes and controls.
See [commands and scenarios](task-01-fusion-profile.md#verification).

## E2E tests

`copilot-profile-fusion.spec.ts` (chromium) and
`mobile-copilot-profile-fusion.spec.ts` (mobile-chrome) cover UI-01, save,
reload, rejection and removal, 001.1-001.4. Confirm real execution separately
from a mock or a prompt-free handshake.

## Work orders

- [x] [01: Support Fusion launch preferences](task-01-fusion-profile.md)

## Decisions

2026-12-23: The user requested both browser QA corrections for `profile`
(001.1 and 001.4). Preserve radio focus while rechecking the requested
tier and place recovery below both controls. Repeat keyboard tier selection
and verify field alignment on desktop and phone.

2026-12-23: The user's final integrated picker mock supersedes the external
dropdown for 001.1-001.2 (`profile`). Show tiers within the picker, 28px
desktop and 44px phone. Selecting an ordinary model turns Fusion off.
Keep chat unchanged. Recheck profile persistence, removal and both viewports.

2026-12-23: The user requested Fusion without hardcoded provider data and
highlighted shared picker reuse. For `profile` and `launch` use a profile
control, not the earlier synthetic model mock (001.1-001.4).

## Risks

CLI help is not a stable entitlement API. Fail closed on format changes.
Recheck the actual executor; the host and executor can have different
versions or policies. A real routing check requires an eligible account
and authorization for a potentially billable prompt.

## Verification results

The [work order](task-01-fusion-profile.md#results) covers launch arguments,
desktop and phone profile selection, and a live Fusion High turn launched
by a disposable Kandev instance.
