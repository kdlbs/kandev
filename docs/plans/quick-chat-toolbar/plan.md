---
created: 2026-12-19
status: implemented
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-003
  - REQ-TASKS-QUICK-CHAT-SETUP-004
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
legacy_specs: []
---

# Implementation Plan: Quick Chat toolbar

## Overview

Use a plus for workspace sources in the Quick Chat setup toolbar. Show the
code monitor for Environment when the user's catalog includes a configured
remote runtime profile. Default repository-backed drafts to Worktree.
One work order covers the controls, automatic environment, and public guides.

The task system owns setup and its source and executor interactions. The
draft amendments extend the existing setup contract. [Environment criteria](../../specs/tasks/requirements/quick-chat-setup-environment.md#proposed-toolbar-refinement) · [Source criteria](../../specs/tasks/requirements/quick-chat-setup-environment.md#proposed-source-trigger-and-toolbar-fit) · [Original delivery package](../quick-chat-setup-environment/plan.md)

## Scope

### In scope

- Icon-only Quick Chat setup triggers and their keyboard, hover, and touch behavior.
- Executor visibility and automatic environment selection in new Quick Chat drafts.
- The affected Quick Chat instructions in the user and executor guides.

### Out of scope

- New Task layout, executor configuration, API defaults, and previously started Quick Chats.

## Technical approach

`DesktopMixedRepositoryChips` requests the icon presentation on
`DesktopWorkspaceSourceMenu` for toolbar placement. Use
`IconDeviceDesktopCode` in `QuickChatEnvironmentAction` with the existing
localized Environment name, effective choice, popover and sheet. Mount it
only when `useQuickChatEnvironment` reports a visible remote runtime
profile. Derive the default in the environment resolver from the current
draft sources and catalog. Use the same destination for display, validation,
and Send. Constrain agent-label width as needed to fit the phone toolbar.

Update the Quick Chat sections of `docs/public/use-kandev.md` and
`docs/public/executors.md` with the icon entry points, profile visibility,
and Worktree default.

## Decisions

- 2026-12-20, user follow-up. Adopt the code monitor in place of the plain
  monitor and show it when the user has a configured remote runtime profile.
  Revise `AC-TASKS-QUICK-CHAT-SETUP-003.8` and add `.003.9` and `.003.10`.
  Recheck `desktop-environment-trigger`, `phone-compact-toolbar`, and
  `host-only-environment`. The design uses Kandev's runtime classification,
  which counts a saved Local Docker profile.
- 2026-12-20, user follow-up. Any repository gives Worktree priority over
  implicit Local and remote choices, including workspace defaults and
  remembered choices. A compatible explicit choice in this draft continues
  to take precedence. Add `AC-TASKS-QUICK-CHAT-SETUP-004.8` and recheck
  `repository-default-worktree` for source changes, launch binding,
  and default failure.

## ASCII UI preview

UI-01 Desktop setup with Local and Worktree profiles.

```text
Empty                     | [+] [clip] [gear]       [Agent model] [Send] |

After adding a repository | [kandev / from: main x]                      |
                          | Prompt                                      |
                          | [+] [clip] [gear]       [Agent model] [Send] |
                            A git worktree will be created from the base branch.
```

The plus opens Repositories, Folders, and Sets. Desktop hover or focus names
the action.

UI-02 Desktop setup with a remote runtime profile, and a repository added.

```text
| [+] [clip] [code monitor] [gear]       [Agent model] [Send] |

| Search profiles...             |
| Local                          |
| Worktree                     v |
| SSH / Build host               |
```

Hover or focus shows Environment and the effective profile. Activate the
code monitor to open the chooser. The `v` represents the selected check.

UI-03 Phone setup with a repository. The Environment sheet opens from the
code monitor when a remote runtime profile is configured.

```text
Local and Worktree only
| [kandev / from: main x]                   |
| [+][clip][gear]             [Agent..][>] |

With a configured remote runtime profile
| [+][clip][code mon.][gear]  [Agent..][>] |
|                 (handle)                 |
| Environment                              |
| Search profiles...                       |
| Local                                    |
| Worktree                                v |
| SSH / Build host                         |
```

The toolbar stays in the full-height setup's scroll region. Each picker
opens as a bottom sheet with a scrollable options area and safe-area
clearance. The plus goes directly to Add for an empty draft and to Manage
when the draft already has sources. Glyphs, conditional visibility, order,
touch targets, and picker type are requirements. Spacing and sample data
are illustrative. If no eligible profile can be resolved, the same draft
shows recovery guidance below the composer. [Scenario mapping](task-01-compact-setup-controls.md#scenarios)

## Tests

Extend the environment action and environment model tests for accessible
descriptions, visibility, default precedence, and unavailable or ambiguous
host profiles. Cover both automatic and explicit destinations in setup
integration tests.

## E2E tests

Extend the desktop and phone opening-composer and source flows for the
host-only toolbar and Worktree binding. Extend the shared chooser flow for
the code monitor, remote configuration, and explicit choice. Update the
tests that previously used a host-only picker to read the resolution where
it is observable. Verify outside pointer dismissal leaves focus in the prompt
for Quick Chat and New Task source pickers and the desktop Environment picker,
while Escape and selection restore focus to the trigger.
[Work order and verification commands](task-01-compact-setup-controls.md)

## Work orders

- [x] [Task 01: Compact Quick Chat controls and executor defaults](task-01-compact-setup-controls.md)

## Verification results

Implementation verified on 2026-12-20 against reviewed head
`5dfac252c73c83a21500fc79bc4884a33b964c50` plus the focus-return correction,
then `a713963e3dbba5eb58eca6c5ea461479b463a1ef` plus the renewal correction,
with implementation merge base
`2d1665f57b314f7d823fa61dd72cca0fa5683833`. The outside-pointer focus
regression was reproduced before the fix for the Quick Chat source picker,
desktop Environment picker, and shared New Task source picker; after the fix
each prompt retains focus and accepts Space then Z, while Escape and selection
still return focus. The review correction excludes inactive executors from
automatic host selection, clarifies hidden-chooser recovery guidance across
locales including same-executor ambiguity with qualified Workspace settings
and Settings > Executors actions, documents the outside-pointer exception and
Local-choice conditions, adds 320px hit-target checks, and restores plugin
cleanup attempts on installation failure. Focused Vitest passed 44 files and
318 tests; web lint, typecheck, i18n, public docs, specification inventory,
specification lint and whitespace checks passed. Managed E2E passed 14 desktop
Chromium scenarios and 10 mobile Chrome scenarios, including the
320/360/390px phone toolbar geometry and the 320px fine-pointer case. Scenario
results, hashes, correction proof and captures are in the work order Results
and `evidence/`.

## Risks

If the hidden control was the only way to resolve an ambiguous profile,
Send could dead-end. Verify automatic host selection and recovery with a
missing candidate. Verify the Worktree binding from the launch request and
the resulting session. The shared New Task trigger needs the existing
label, and the narrow phone toolbar needs room for Send with all actions.
