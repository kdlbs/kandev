---
id: "03-pickers"
specification_version: 1
title: "One agent profile picker and matching model fields"
status: pending
wave: 2
depends_on:
  - "01-page-frame"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-FORMS-001
acceptance_criteria:
  - AC-UI-SETTINGS-FORMS-001.1
  - AC-UI-SETTINGS-FORMS-001.2
  - AC-UI-SETTINGS-FORMS-001.3
  - AC-UI-SETTINGS-FORMS-001.4
  - AC-UI-SETTINGS-FORMS-001.5
  - AC-UI-SETTINGS-FORMS-001.6
  - AC-UI-SETTINGS-FORMS-001.7
  - AC-UI-SETTINGS-FORMS-001.8
  - AC-UI-SETTINGS-FORMS-001.9
  - AC-UI-SETTINGS-FORMS-001.10
  - AC-UI-SETTINGS-FORMS-001.11
system_design:
  - ../../specs/ui/system-design/settings-forms.md
---

# Task 03: One agent profile picker and matching model fields

## Summary

All settings pages and dialogs choose agent profiles with `AgentProfilePicker`. Model fields and simple lists share its trigger geometry.

## In scope

- The one-line option with logo, name, agent, and model.
- The shared trigger class and arrow.
- Replacement of each caller listed in the design.
- The workflow step selector list and trigger.

## Out of scope

- Task surfaces that use `AgentSelector`.
- Profile eligibility rules.

## Acceptance

- No settings surface renders agent profiles with a raw `Select`.
- Each migrated field keeps its eligible profiles, empty choice, and saved value.

## UI mocks

`new-sel-a` (approved one-line list) and `new-sel-model`. Required: search on top, empty choice first, logo and name left, agent and model right, disabled reason in the line, effort below the models.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/app/settings/workspace/workspace-edit-client.tsx","apps/web/components/automations/config-section.tsx","apps/web/components/combobox.tsx","apps/web/components/github/issue-watch-dialog.tsx","apps/web/components/github/review-watch-dialog.tsx","apps/web/components/gitlab/watch-dialog.tsx","apps/web/components/jira/jira-issue-watch-dialog.tsx","apps/web/components/linear/linear-issue-watch-dialog.tsx","apps/web/components/sentry/sentry-issue-watch-dialog.tsx","apps/web/components/settings/agent-profile-picker.test.tsx","apps/web/components/settings/agent-profile-picker.tsx","apps/web/components/settings/config-chat-agent-section.tsx","apps/web/components/settings/plugins/plugin-config-form.tsx","apps/web/components/settings/profile-model-fields.tsx","apps/web/components/settings/profile-thinking-picker.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/utility-agent-profile-picker.tsx","apps/web/components/settings/workflow-card.tsx","apps/web/components/settings/workflow-session-target-surfaces.tsx","apps/web/components/settings/workflow-step-agent-profile-selector.tsx","apps/web/components/settings/workflow-step-agent-rules.tsx","apps/web/e2e/tests/settings/mobile-utility-agents.spec.ts","apps/web/e2e/tests/settings/utility-agents.spec.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"picker-use","ac":["AC-UI-SETTINGS-FORMS-001.1","AC-UI-SETTINGS-FORMS-001.2","AC-UI-SETTINGS-FORMS-001.3","AC-UI-SETTINGS-FORMS-001.4","AC-UI-SETTINGS-FORMS-001.8","AC-UI-SETTINGS-FORMS-001.9","AC-UI-SETTINGS-FORMS-001.10","AC-UI-SETTINGS-FORMS-001.11"],"setup":"Profiles for several agents, one with a long name","action":"Open the workspace default, utility, and model fields; search; choose by keyboard; reload","expected":"Same field height, line content, and popup on each page; the choice persists; focus returns","check":"utility-agents.spec.ts and component tests","surfaces":["desktop/open","phone/open"],"owner":"03-pickers"},{"id":"picker-states","ac":["AC-UI-SETTINGS-FORMS-001.5","AC-UI-SETTINGS-FORMS-001.6","AC-UI-SETTINGS-FORMS-001.7"],"setup":"A disabled profile, a deleted saved profile, and a field that permits none","action":"Open and close each picker without a choice","expected":"Reason and unavailable value are visible; the empty choice is first; no value changes","check":"agent-profile-picker.test.tsx","surfaces":[],"owner":"03-pickers"}]}
```

## Verification

- `picker-use`: Open the workspace default, utility, and model fields; search; choose by keyboard; reload. Expected: Same field height, line content, and popup on each page; the choice persists; focus returns. Check: utility-agents.spec.ts and component tests.
- `picker-states`: Open and close each picker without a choice. Expected: Reason and unavailable value are visible; the empty choice is first; no value changes. Check: agent-profile-picker.test.tsx.

```bash
(cd apps/web && pnpm exec vitest run components/settings/agent-profile-picker.test.tsx components/settings/workflow-step-agent-profile-selector.test.tsx components/settings/utility-sections.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/utility-agents.spec.ts e2e/tests/workflow/workflow-agent-profile.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-utility-agents.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 01](task-01-page-frame.md)

## Risks

- Each raw select filters profiles differently. Record the rule before replacing it.
- Radix Select tests use roles that a combobox does not have.

## Parallelism

`sequential`

## Inputs

- `agent-profile-picker.tsx`: `AgentProfilePicker`.
- `combobox.tsx`: `ComboboxOption.disabledReason`.
- Design section "Pickers".

## Results

Pending.
