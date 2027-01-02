---
created: 2027-01-01
status: draft
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-006
  - REQ-UI-SETTINGS-TYPOGRAPHY-001
  - REQ-AGENTS-PROFILE-DUPLICATE-001
  - REQ-AGENTS-PROFILE-DUPLICATE-002
  - REQ-UI-SETTINGS-FORMS-001
  - REQ-UI-SETTINGS-FORMS-002
  - REQ-UI-SETTINGS-FORMS-003
  - REQ-AGENTS-PROFILE-PAGE-001
  - REQ-AGENTS-NO-SILENT-MODEL-FALLBACK-001
  - REQ-UI-SETTINGS-COMPOSITION-001
  - REQ-UI-EXECUTOR-SETTINGS-CARD-SPACING-001
  - REQ-UI-SETTINGS-COMPOSITION-004
  - REQ-UI-SETTINGS-COMPOSITION-002
  - REQ-UI-SETTINGS-COMPOSITION-007
  - REQ-AGENTS-BUILTIN-MCP-005
  - REQ-PLATFORM-ROLLOUT-003
system_design:
  - ../../specs/ui/system-design/settings-composition.md
  - ../../specs/agents/system-design/profile-duplicate.md
  - ../../specs/ui/system-design/settings-forms.md
  - ../../specs/agents/system-design/profile-settings-page.md
  - ../../specs/agents/system-design/no-silent-model-fallback-02.md
  - ../../specs/agents/system-design/builtin-mcp-management.md
  - ../../specs/platform/system-design/runtime-control-rollout.md
legacy_specs: []
---

# Implementation Plan: Settings Consistency

## Overview

All first-party settings pages get one page frame, one set of pickers, one dialog design, and one error pattern.
The agent profile page becomes one page, and Duplicate opens a dialog.
All work orders ship in **one pull request**. They order the work inside that branch and are not separate releases.

Shared parts come first, so each page is converted once. The duplicate endpoint is also early because it holds the main data risk.

## Scope

### In scope

- Every settings route and the 99 files in the [dialog inventory](dialog-inventory.md).
- Agent profile, model, and simple-list fields on those surfaces.
- The duplicate endpoint and its two entry points.
- All supported languages, desktop and phone layouts, and affected public documentation.

### Out of scope

- The settings sidebar, page destinations, and settings search.
- Task surfaces, such as Start Task, chat model selection, and ticket dialogs.
- Plugin-owned content and the plugin SDK.
- Profile fields, launch behavior, and database schema.
- Publication is deferred to the assigned PR step.

## Technical approach

Change shared primitives in `apps/web/components/settings` first: `SettingsShell`, `SETTINGS_TYPOGRAPHY`, `SettingsRow`, and `AgentProfilePicker`.
Add three small parts: `SettingsDialog` with its confirmation variant, `SettingsOperationError` with `SettingsFieldError`, and `SettingsDisclosureRow`.
Two of them replace code that already exists in a single feature. No dependency or configuration is added.

The backend accepts optional changes on the existing duplicate endpoint and applies them with the validation of a normal update.
A client-only sequence of duplicate and update was rejected, because a failed second request would leave a wrong copy.

Page conversion is mostly mechanical, but there are many files. Commit each work order separately on the branch, so a reviewer can read the pull request by commit.

## UI mocks

The user approved these choices: centered 896px column, one-page profile, Duplicate dialog, one-line picker, labels above dialog fields, and errors beside the failure.
Mock sources and images stay uncommitted by user decision. This differs from the UI mocks guide, which asks for a committed source. They are in the ignored folder `apps/web/.pr-assets/mocks/settings-ux/`.
Before images are captures of the running application, except the setup dialog, which uses the user's screenshot.

| View | Shows | Criteria |
| --- | --- | --- |
| `final-utility`, `final-executor`, `width-b` | Page frame on desktop, 1480px | AC-UI-SETTINGS-COMPOSITION-006.1 to .5 |
| `final-profile-b`, `profile-b-open` | Profile page, closed and open rows | AC-AGENTS-PROFILE-PAGE-001.1 to .8 |
| `phone-profile` | Profile page, 390px | AC-AGENTS-PROFILE-PAGE-001.12 |
| `final-dup-a`, `phone-dup` | Duplicate dialog and sheet | AC-AGENTS-PROFILE-DUPLICATE-002.2, .3, .10 |
| `new-sel-a`, `new-sel-model` | Open profile and model pickers | AC-UI-SETTINGS-FORMS-001.2 to .8 |
| `new-dlg-a`, `new-dlg-err`, `new-dlg-more` | Setup, utility agent, and delete dialogs | AC-UI-SETTINGS-FORMS-002.1 to .5, 003.1, 003.3 |
| `new-phone-dlg` | Setup sheet with errors, 390px | AC-UI-SETTINGS-FORMS-002.7 |
| `new-err-page` | Field, section, and save bar errors | AC-UI-SETTINGS-FORMS-003.1, .4, .5 |

On 2027-01-01 the user also approved Before and After mocks of 62 settings views. In the same folder, `review.html` lists all pairs, and `all/after/<page>.png` holds each approved page.
Page structure, grouping, and control types follow these mocks. They cover AC-UI-SETTINGS-COMPOSITION-002.1 to .3, 002.8, 007.1 to .10, and AC-AGENTS-BUILTIN-MCP-005.3.
Two details differ from the images: agent logos stay on Install agents, and installation details stay visible in the language server table.
The mocks do not show the open workflow step editor, the other tabs of Plugins, MCP servers, and SSH connections, or most individual dialogs. These follow the shared frame and dialog rules.

Required structure is stated in each work order. Sample text, names, and failures are illustrative.

## Tests

| Criteria | Evidence |
| --- | --- |
| Page frame and text roles | `settings-page-width.test.ts`, `settings-group.test.tsx`, `settings-composition.spec.ts`, `settings-typography.spec.ts` |
| Pickers | `agent-profile-picker.test.tsx`, `utility-agents.spec.ts` |
| Dialogs and errors | `settings-dialog.test.tsx`, `settings-error.test.tsx`, `settings-dialogs.spec.ts`, `settings-manual-save.spec.ts` |
| Profile page | `unavailable-model-choice.test.ts`, `agent-profile-layout.spec.ts`, agent-specific specs |
| Duplicate | `profile_duplicate_test.go`, `profile_duplicate_handlers_test.go`, `agent-profile-duplicate.spec.ts` |

## E2E tests

The `chromium` and `mobile-chrome` projects run the specs named in each work order. Extend existing cases first.
New files are `settings-dialogs.spec.ts`, `settings-consistency.spec.ts`, and their `mobile-` versions.
Task 10 owns the one matrix over all routes. Broad suites stay in CI.

## Work orders

- [x] [Task 01: Shared page width, headings, and rows](task-01-page-frame.md)
- [x] [Task 02: Duplicate with changed values in one operation](task-02-duplicate-api.md)
- [x] [Task 03: One agent profile picker and matching model fields](task-03-pickers.md)
- [ ] [Task 04: Dialog shell, error placement, and save bar link](task-04-dialog-and-errors.md)
- [ ] [Task 05: One-page agent profile settings](task-05-profile-page.md)
- [ ] [Task 06: Duplicate dialog for agent profiles](task-06-duplicate-dialog.md)
- [ ] [Task 07: Agents, executors, utility agents, and prompts](task-07-agents-executors.md)
- [ ] [Task 08: Preferences, system, account, and plugins](task-08-preferences-system.md)
- [ ] [Task 09: Workspaces, workflows, automations, secrets, and integrations](task-09-workspaces-integrations.md)
- [ ] [Task 10: Remove old paths and check the whole settings area](task-10-integrated-check.md)

## Verification results

Pending.

## Risks

- The pull request is large. Other settings changes on `main` will conflict, so merge `main` after each work order.
- Many browser tests find settings by old structure. A changed selector must keep the original assertion about the outcome.
- `UpdateProfile` validation is order-sensitive. Task 02 checks it before any client work uses it.
- The MCP package selector replaces switches that the user requested in November 2026. Task and automation switches stay.
- Mocks for API tokens, Users, Organizations, Single sign-on, and Kubernetes use field names from the code, because those pages were unavailable in the capture instance. Compare them with the live pages before conversion.
- The setup dialog needs a remote executor in tests. The existing environment setup fixtures provide one.
