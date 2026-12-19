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

2026-12-19. The user chose to keep Restore original and add Restore user settings after reviewing the single-operation proposal. Criteria 1.5 and 1.7 and preview 1.3 now require distinct targets. Repeat reuse, editor and preview checks on both layouts. Review clarified 1.4 and 1.6. Repeat ownership with overlapping chat and workflow writes, and fallback with manual edits but no snapshot. This package has no implementation evidence yet.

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

Order 1 maps criteria 1.4 through 1.6 and move preview 1.3 to TestWorkflowSessionSettingsRestoreUserChoices in event_handlers_workflow_session_config_test.go, route ownership, streaming and preview tests. Verify the prompt’s actual values after replay and reload.

## E2E tests

Order 2 covers editor 1.7, target exclusion 2.12 and move preview 1.3 in workflow-settings.spec.ts and workflow-move-preview.spec.ts (chromium) and their mobile- counterparts (mobile-chrome).

## Work orders

- [x] [Task 01: Restore starting values or manual choices in the active session](task-01-session-preferences.md)
- [x] [Task 02: Explain and verify restoration in the workflow editor](task-02-editor-and-preview.md)

## Verification results

Implemented on 2026-12-19 with focused backend, frontend, and documentation checks:

- `(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/models ./internal/agent/runtime/lifecycle -run 'ConfigureSession|PublishOriginalConfigOptions')`
- `(cd apps/backend && go test -trimpath -count=1 ./internal/task/models ./internal/task/service ./internal/task/repository/sqlite ./internal/orchestrator -run 'SessionSettings|RuntimeConfig|WorkflowSession|ConfigureSession|OriginalEffective|WorkflowMovePreview|WorkflowAndChatWrites')`
- `(cd apps/backend && go test -trimpath -count=1 ./internal/task/handlers -run 'SessionConfiguration|RuntimeConfig|Model')`
- `(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/service ./internal/workflow/controller -run 'ConfigureSession|Import|Export|SessionTarget|Step')`
- `(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run 'Original|SessionModelsEvent|ProviderRestored|WorkflowSessionConfig|ConfigureSession')`
- Frontend unit tests: `session-config-carry-analysis`, `workflow-session-config-editor`, `workflow-session-config-carry-warning`, `use-workflow-move-preview-revision`, and `workflow-move-preview` (42 tests passed).
- Playwright chromium: targeted `workflow-settings.spec.ts` and `workflow-move-preview.spec.ts` cases passed (4 tests).
- Playwright mobile-chrome: targeted `mobile-workflow-settings.spec.ts` and `mobile-workflow-move-preview.spec.ts` cases passed (2 tests).
- Go lint on the changed packages (`lint-go-changed` package set with the same comparison base, rerun with a 20m timeout after two shared-lock timeouts) reported 0 issues.
- `pnpm run i18n:check` passed; pseudo locale regenerated from English.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check` passed.
- TypeScript check (`tsrs --noEmit --fast`) reported only the two pre-existing generated-file imports (`@/generated/changelog.json`, `@/generated/release-notes.json`).

## Risks

Existing Set actions can now run on later matching tabs. Explain this compatibility change alongside restoration. Pre-upgrade mixed overrides cannot reveal which values were chosen manually.
