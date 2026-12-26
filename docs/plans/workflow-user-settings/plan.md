---
created: 2026-12-19
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
  - REQ-TASKS-WORKFLOW-MOVE-PREVIEW-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
system_design:
  - ../../specs/tasks/system-design/workflow-session-settings.md
  - ../../specs/tasks/system-design/workflow-move-preview.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
legacy_specs: []
---

# Implementation plan for workflow user settings

## Overview

[Issue #5945](https://github.com/kdlbs/kandev/issues/5945) exposed an intentional restriction. Both runtime and preview check initial session identity before restoring. Capture also excludes later tabs. Chat and workflow writes share one override record, so simply removing the guards loses manual preferences.

## Scope

Restore only the active conversation’s settings. Keep routing, permission modes, existing wire tokens and provider defaults unchanged. Add `restore_user_settings` alongside `restore_original`. No historical guesses or profile-plus-rule steps.

## Decisions

2026-12-19. The user chose to keep Restore original and add Restore user settings after reviewing the single-operation proposal. Criteria 1.5 and 1.7 and preview 1.3 now require distinct targets. Repeat reuse, editor and preview checks on both layouts. Review clarified 1.4 and 1.6. Repeat ownership with overlapping chat and workflow writes, and fallback with manual edits but no snapshot.

## Technical approach

First add per-session capture and sparse user choices to existing metadata, then expose the behavior through the editor and move preview. See the [design](../../specs/tasks/system-design/workflow-session-settings.md). Use existing ACP model and select-option support. Passthrough stays excluded. No new endpoints.

## ASCII UI preview

Settings > Workflow > Step, expanded rule (AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7).

```text
[x] Override session options
[Agent family v]
[Operation v]
  Set
  Keep
  Restore original
  Restore user settings (selected)
Use your latest chat choices.
Other settings return to their starting values.
[Save]
```

Shared desktop and phone order. Keep the existing editor scroll area, wrap help on phones and keep the save action reachable. The label and field order matter, spacing is illustrative. A fixed target disables the conflicting choice.

## Tests

Order 1 maps criteria 1.4 through 1.6 and move preview 1.3 to `TestSessionSettingsRestoreOriginalAndUserChoices` and `TestWorkflowAndChatRuntimeWritesOverlapInBothCommitOrders` in `workflow_session_user_settings_test.go`, route ownership, streaming and preview tests. Verify the prompt’s actual values after replay and reload.

## E2E tests

Order 2 covers editor 1.7, target exclusion 2.12 and move preview 1.3 in workflow-settings.spec.ts and workflow-move-preview.spec.ts (chromium) and their mobile- counterparts (mobile-chrome).

## Work orders

- [x] [Task 01: Restore starting values or manual choices in the active session](task-01-session-preferences.md)
- [x] [Task 02: Explain and verify restoration in the workflow editor](task-02-editor-and-preview.md)

## Verification results

Implemented on 2026-12-19 with focused backend, frontend, browser, and documentation checks recorded under `/root/.cache/kdev-control/runs/5945-workflow-user-settings/`:

- TDD red evidence before the model-switch fix: `TestSessionSettingsRestoresReapplyOptionsAcrossModelSwitch` failed all four subtests (`tdd-red-model-reset.log`); the mobile option menu measured 28px rows with unnamed closed triggers (`tdd-red-mobile-options.log` and `tdd-red-mobile-options.png`).
- Backend green suites: orchestrator `TestSessionSettings...`, result-aware live persistence, display-only catalog, overlap gate, stale pending capture, capture lookup error, resume marker, stale route owner, and restore-preview tests; task models, service (including model-category alias), and sqlite runtime settings tests; task handler session configuration feedback tests; workflow models, service, and controller tests; lifecycle ConfigureSession, OriginalConfigurationSnapshot, and PublishOriginalConfigOptions tests; backendapp adapter compilation.
- Frontend checks: 53 Vitest tests passed; `tsrs --noEmit --fast`, Oxlint `--deny-warnings`, and Prettier on changed files passed.
- Playwright chromium: 3 passed covering the desktop editor, accessible options, keyboard navigation with focused Restore original, save/export/import/reload, disabled explicit target, carry-panel target guard, and both restore previews/moves/reloads with selector UI assertions.
- Playwright mobile-chrome: 3 passed covering 44px phone operation targets, labeled triggers, keyboard ArrowDown/Enter navigation, Escape focus and touch actions, wrapped help, no horizontal overflow, both editor restore choices, and both phone restore previews/moves/reloads with selector UI assertions.
- Documentation, localization, and repository checks: `pnpm run i18n:check`, `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check`.

## Risks

Existing Set actions can now run on later matching tabs. Explain this compatibility change alongside restoration. Pre-upgrade mixed overrides cannot reveal which values were chosen manually.
