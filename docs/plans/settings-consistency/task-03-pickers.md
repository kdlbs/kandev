---
id: "03-pickers"
specification_version: 1
title: "One agent profile picker and matching model fields"
status: done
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
{"version":1,"inputs":["apps/web/app/settings/workspace/workspace-edit-client.tsx","apps/web/app/settings/workspace/workspace-edit-save.test-helpers.tsx","apps/web/components/automations/config-section.tsx","apps/web/components/combobox.tsx","apps/web/components/github/issue-watch-dialog.tsx","apps/web/components/github/review-watch-dialog.tsx","apps/web/components/gitlab/watch-dialog.tsx","apps/web/components/jira/jira-issue-watch-dialog.tsx","apps/web/components/linear/linear-issue-watch-dialog.tsx","apps/web/components/model-config-selector-content.tsx","apps/web/components/model-config-selector-loading.test.tsx","apps/web/components/model-config-selector-rows.tsx","apps/web/components/model-config-selector-singletons.test.tsx","apps/web/components/model-config-selector.tsx","apps/web/components/sentry/sentry-issue-watch-dialog.tsx","apps/web/components/settings/agent-profile-picker.test.tsx","apps/web/components/settings/agent-profile-picker.tsx","apps/web/components/settings/config-chat-agent-section.tsx","apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx","apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx","apps/web/components/settings/model-combobox.tsx","apps/web/components/settings/plugins/plugin-config-form.tsx","apps/web/components/settings/profile-model-fields.tsx","apps/web/components/settings/profile-thinking-picker.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/utility-agent-profile-picker.tsx","apps/web/components/settings/utility-agents-section.tsx","apps/web/components/settings/workflow-card.tsx","apps/web/components/settings/workflow-session-target-surfaces.tsx","apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx","apps/web/components/settings/workflow-step-agent-profile-selector.tsx","apps/web/components/settings/workflow-step-agent-rules.tsx","apps/web/e2e/tests/settings/mobile-utility-agents.spec.ts","apps/web/e2e/tests/settings/utility-agents.spec.ts","apps/web/e2e/tests/workflow/workflow-agent-profile.spec.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"picker-use","ac":["AC-UI-SETTINGS-FORMS-001.1","AC-UI-SETTINGS-FORMS-001.2","AC-UI-SETTINGS-FORMS-001.3","AC-UI-SETTINGS-FORMS-001.4","AC-UI-SETTINGS-FORMS-001.8","AC-UI-SETTINGS-FORMS-001.9","AC-UI-SETTINGS-FORMS-001.10","AC-UI-SETTINGS-FORMS-001.11"],"setup":"Profiles for several agents, one with a long name","action":"Open the workspace default, utility, and model fields; search; choose by keyboard; reload","expected":"Same field height, line content, and popup on each page; the choice persists; focus returns","check":"utility-agents.spec.ts and component tests","surfaces":["desktop/open","phone/open"],"owner":"03-pickers"},{"id":"picker-states","ac":["AC-UI-SETTINGS-FORMS-001.5","AC-UI-SETTINGS-FORMS-001.6","AC-UI-SETTINGS-FORMS-001.7"],"setup":"A disabled profile, a deleted saved profile, and a field that permits none","action":"Open and close each picker without a choice","expected":"Reason and unavailable value are visible; the empty choice is first; no value changes","check":"agent-profile-picker.test.tsx","surfaces":[],"owner":"03-pickers"}]}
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

```json
[{"id":"picker-use","attempt":1,"revision":"4c990433b54ca91f38b0cd18821f516088f6fb6c","digest":"27211af8f99e1de73b4a9384312d3a32c47d61134c94c850d711c3f7b32ddee0","steps":"From apps/web, run pnpm exec vitest run for the picker, combobox, model selector, workspace editor, utility, and migrated integration-dialog tests; run pnpm e2e:run e2e/tests/settings/utility-agents.spec.ts e2e/tests/workflow/workflow-agent-profile.spec.ts; run pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-utility-agents.spec.ts; run pnpm run typecheck and pnpm run i18n:check && pnpm run i18n:parity. Changed-file Oxlint and i18n lint ran before the slower checks.","observed":"The settings profile fields and model selectors use the shared searchable picker with one-line profile, agent, and model details. Selection and inherited defaults remain visible and persistent. The focused Vitest group passed 19 files and 158 tests; changed-file lint, typecheck, and locale checks passed; desktop Chromium passed 17 E2E tests and the mobile project passed 2.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-lint.usTc0r8y.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.i18n.pLuY2qaz.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-typecheck.nQgB8x4X.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-test.ae0YgacE.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.e2e.IJ0tTs4g.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.e2e.JX2VfR57.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/manifest.json","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/desktop-picker.png","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/phone-picker.png"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-lint.usTc0r8y.log":"5ba3213c32a27d9c5d7e75ba80fca101a9d0859632d0a5536f09fc8643ee4e3e","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.i18n.pLuY2qaz.log":"0cfe521fe2900096fbda9b63c28d703814a7aaa0cc9b45eb880883cbf2e6a58b","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-typecheck.nQgB8x4X.log":"f1f750c2974affa7c7bb6ea62c9d51ce8f1a085d434e8045a51284ad7780b252","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-test.ae0YgacE.log":"ed19162b060b9d3b35b268bb34e7e76a14117fab1a4963f995ba0f3b4c0eb644","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.e2e.IJ0tTs4g.log":"9c17a6f5176a22e19bc59820a36559c024263bd3f4833f9b9e81a3b7201b5820","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.e2e.JX2VfR57.log":"77bbe92ed40098be8a1a4e572ca9cf63bf90b88522bfbec888a3d49d8e087747","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/manifest.json":"53352c3ca9c8b5ec5b37dc7d4f639383b19c22515a0b5473d2c97b441f9c399e","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/desktop-picker.png":"6d8e67f590edf57d07964a1ad84483cd18c9509d56feae6e431c53c0639586d8","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/phone-picker.png":"f04c34beb633d0bb5e8650c1928aaa7c9381fc42cef9a04ce4bf5624d615659a"},"verdict":"pass","review":{"desktop/open":{"capture":"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/desktop-picker.png","viewport":"1280x720","state":"Utility Agents settings with the default profile picker open","steps":"Opened the shared picker, inspected its searchable list, profile and agent logos, and model detail, then selected a profile and verified persistence.","simplicity_verdict":"pass","simplicity":"The picker keeps search, identity, provider details, and selection in one reusable field and popover.","visual_verdict":"pass","visual":"The open list matches the approved one-line hierarchy with the profile identity on the left and agent and model information aligned on the right.","proof_environment":"Local headless Chromium managed E2E build.","simulated_provider":"Local E2E fixture backend."},"phone/open":{"capture":"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/phone-picker.png","viewport":"Playwright Pixel 5 mobile-chrome project","state":"Utility Agents settings on a phone viewport","steps":"Opened the utility profile selector, checked the default entry and profile details, and exercised the touch selection path.","simplicity_verdict":"pass","simplicity":"The shared picker preserves a clear default option and profile details on the narrow viewport.","visual_verdict":"pass","visual":"The default choice and profile information stay visible and the picker remains reachable on the phone viewport.","proof_environment":"Local headless Chromium managed mobile E2E build.","simulated_provider":"Local E2E fixture backend."}},"resolution":"An early changed-file lint run found unused profile lookups in two utility-agent browser tests after their assertions moved to inherited defaults. The unused setup was removed; the final changed-file lint and desktop/mobile reruns pass."},{"id":"picker-states","attempt":1,"revision":"4c990433b54ca91f38b0cd18821f516088f6fb6c","digest":"27211af8f99e1de73b4a9384312d3a32c47d61134c94c850d711c3f7b32ddee0","steps":"Run pnpm exec vitest run components/settings/agent-profile-picker.test.tsx and components/combobox.test.tsx from apps/web.","observed":"The shared picker test suite verifies that empty is first, disabled reasons remain visible, unavailable saved profiles remain represented without changing the saved value, and arrow-key opening and focus behavior work.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-test.ae0YgacE.log"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/kandev-run.web-test.ae0YgacE.log":"ed19162b060b9d3b35b268bb34e7e76a14117fab1a4963f995ba0f3b4c0eb644"},"verdict":"pass"},{"id":"picker-use","attempt":2,"revision":"e6ef8089819310caff3c691d4002888984b90a96 (tested with dirty worktree inputs)","digest":"49b2129dfffad279d46a51edaa2deafbdfa4a3dd114e83d8bf5e33490f504180","steps":"From apps/web, ran the three picker component suites: 28 passed. The managed chromium run passed 31 desktop specs and the mobile-chrome run passed 11 specs, including utility-agent and workflow profile selection.","observed":"The shared profile picker keeps one-line identity and model details, supports search and keyboard selection, and preserves selection. Phone picker coverage also passed.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/picker-unit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/desktop-picker-e2e.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/phone-picker-e2e.log","apps/web/.pr-assets/utility-agents-explains-utility-actions-and-filters-profile-pickers-with-agent-icons--agent-profile-picker-open.png","apps/web/.pr-assets/mobile-utility-agents-profile-select-and-edit-button-stay-reachable-on-a-narrow-viewport--agent-profile-picker-open-mobile.png"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/picker-unit.log":"9fc0eae8c915a025f51a685f3b3bf61ef946ec0a84611c86fad8abecb3544bf0","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/desktop-picker-e2e.log":"5a9e86d78765ffbc1eb2f407f76997366e741867010171625e181d25294d5a72","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/phone-picker-e2e.log":"92458ede4ce03c0b946e362d6f264f6628e5cd3b1e2adf27ba7e8453b7ed259b","apps/web/.pr-assets/utility-agents-explains-utility-actions-and-filters-profile-pickers-with-agent-icons--agent-profile-picker-open.png":"6d8e67f590edf57d07964a1ad84483cd18c9509d56feae6e431c53c0639586d8","apps/web/.pr-assets/mobile-utility-agents-profile-select-and-edit-button-stay-reachable-on-a-narrow-viewport--agent-profile-picker-open-mobile.png":"f04c34beb633d0bb5e8650c1928aaa7c9381fc42cef9a04ce4bf5624d615659a"},"verdict":"pass","review":{"desktop/open":{"capture":"apps/web/.pr-assets/utility-agents-explains-utility-actions-and-filters-profile-pickers-with-agent-icons--agent-profile-picker-open.png","viewport":"1280x720","state":"Utility Agents settings with the profile picker open","steps":"Opened the shared picker, inspected search, profile and model detail, selected a profile and verified persistence.","simplicity_verdict":"pass","simplicity":"Search, profile identity, provider details and selection live in one reusable field and popover.","visual_verdict":"pass","visual":"The one-line option keeps profile identity on the left and agent and model information aligned on the right.","proof_environment":"Local headless Chromium managed E2E build.","simulated_provider":"Local E2E fixture backend."},"phone/open":{"capture":"apps/web/.pr-assets/mobile-utility-agents-profile-select-and-edit-button-stay-reachable-on-a-narrow-viewport--agent-profile-picker-open-mobile.png","viewport":"Playwright Pixel 5 mobile-chrome project","state":"Utility Agents picker on a phone viewport","steps":"Opened the utility profile selector, checked the default entry and profile details, and exercised touch selection.","simplicity_verdict":"pass","simplicity":"The default option and profile details stay clear in the narrow picker.","visual_verdict":"pass","visual":"The picker remains reachable and its profile details remain visible on the phone viewport.","proof_environment":"Local headless Chromium managed mobile E2E build.","simulated_provider":"Local E2E fixture backend."}},"resolution":"Refreshed after the picker work-order inputs changed. Current component, desktop, mobile and workflow picker checks pass."},{"id":"picker-states","attempt":2,"revision":"e6ef8089819310caff3c691d4002888984b90a96 (tested with dirty worktree inputs)","digest":"49b2129dfffad279d46a51edaa2deafbdfa4a3dd114e83d8bf5e33490f504180","steps":"From apps/web, ran the picker component suites in picker-unit.log: 28 passed.","observed":"Picker tests verify that empty is first, disabled reasons remain visible, unavailable saved profiles stay represented without changing the saved value, and keyboard opening/focus behavior works.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/picker-unit.log"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/evidence/task03/picker-unit.log":"9fc0eae8c915a025f51a685f3b3bf61ef946ec0a84611c86fad8abecb3544bf0"},"verdict":"pass","resolution":"Refreshed after the picker work-order inputs changed. The focused component suites pass against the current shared settings source."}]
```
