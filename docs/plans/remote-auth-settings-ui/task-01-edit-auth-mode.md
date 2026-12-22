---
id: "01-edit-auth-mode"
title: "Edit profile authentication mode"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01. Edit profile authentication mode

## Summary

Add the authentication mode to `RemoteCredentialsCard` and the built-in remote
profile editor. Preserve the difference between automatic behavior and a saved choice.

## In scope

1. Define the two exact values and centralize the profile baseline in
   `executor-profile-baselines.ts`. For the automatic hint, count selected
   `agent:` method IDs and `agent:` bindings with a nonblank secret ID. Ignore
   Git credentials, portable bundles, unrelated environment, and the Sprites
   service token for this hint. For the hint, treat absent or invalid lists
   and maps as empty. Keep exact mode parsing even when saved data is malformed.
   Explain agent-dependent resolution without inspecting secret values or
   duplicating the backend's provider-key registry.
2. In `useRemoteAuthState`, initialize from the exact profile mode. Reuse
   `useSettingsDraft` or the adjacent form-state pattern to sync pristine
   drafts to the latest profile and keep an unsaved selection on refresh.
   Reset restores the latest committed mode, including an omitted key.
   A failed save keeps the draft. A successful save updates the baseline from
   the committed response that `useProfilePersistence` puts in the store.
3. Keep `authMode` display state out of the config serializer. Pass the
   explicit edit intent to `buildSaveConfig`. For an eligible profile,
   remove the inherited key from the cloned map when the mode is untouched.
   Set it only for a valid changed draft. Preserve unrelated profile keys.
   Leave existing uses of the serializer outside the five built-in types on
   their existing path. On Kubernetes, the profile key survives
   `replaceKubernetesProfileConfig` and never comes from the connection form.
4. Include the unsaved mode in `hasRemoteCredentialsChanges` and the existing
   settings save contributor. Keep the saved revision for ordinary profile
   fields independent of the sparse auth-mode write. For example, compare the
   mode-free payload to its saved revision and include pending mode intent in
   both `isDirty` and the contributor revision. Apply this to both edit save
   hooks. This avoids a second dirty state when the successful mode write is
   acknowledged and the next PATCH omits the key. Retain the Kubernetes
   workload confirmation, partial-save handling, and latest payload selection.
5. Pass the mode through the edit route and `SpritesSections` into the card.
   Use one labelled `@kandev/ui` radio group with two choices, visible focus,
   and native Tab, arrow, and Space behavior. Give each option a full clickable
   label. Use a polite `role="status"` for the executor notice. Keep the group
   and remote Git identity usable while the agent catalog loads or is empty.
   In `AuthSection`, hide the auth rows, auth status badge, and sections with
   no remaining content when `executor` is selected. Keep portable bundles
   selectable. Preserve the form's hidden method values across mode switches.
   Gate the selector on a supported caller, since the plugin editor shares the
   card. Honor inherited form disabled and Kubernetes read-only states.
6. Put the group label, options, descriptions, executor notice, and automatic
   hint in the `executors` namespace. Generate Traditional Chinese from
   `zh-cn` and regenerate `pseudo`. Use render-time translations and keep
   wire values and comparison tokens literal. All new copy is free of U+2014.

## Exclusions

Task 02 owns new profile creation and Task 03 owns public documentation.
Go validation and launch behavior are the existing profile contract. The
editor offers only the two auth modes and existing credential controls.

## Acceptance

1. Two labelled radios work by keyboard and touch. `executor` hides actual
   file and secret controls and keeps Git identity and portable bundles reachable.
2. A mode change enables Save and Reset. An unrelated save on a legacy profile
   keeps `auth_mode` absent in the request and in the stored config. An explicit
   mode survives a reload. Reset and save acknowledgment clear the dirty state.
3. Phone labels wrap within the card, stack at the Settings phone breakpoint,
   and have actual hit areas of at least 44px. All seven locales and `pseudo`
   provide the same keys and protect the two wire values from translation.

## ASCII UI preview

### UI-01: Remote Credentials Auth Mode Selector

Edit a saved profile in Settings. The full preview and scroll behavior are in
[the plan](plan.md#ui-01-remote-credentials-auth-mode-selector).
This view covers `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5`.

```text
Desktop
Authentication mode
[( ) Kandev managed]  [(o) Use remote host credentials]
Remote logins and auth dotfiles are reused.
> Git identity

Phone
Authentication mode
+-----------------------------------+
| ( ) Kandev managed                |
+-----------------------------------+
| (o) Use remote host credentials   |
+-----------------------------------+
Remote logins and auth dotfiles are reused.
> Git identity
```

## Verification

Apply the TDD test-value gate. Extend `buildSaveConfig` tests to verify key
omission and explicit updates with hidden selections intact. Extend the
`useProfileFormState` reset and save contributor cases for draft refresh and
acknowledgment. Add a table in `executor-profile-baselines.test.ts` for
explicit mode parsing and implicit SSH with or without managed selections.
The supported create defaults can share the same baseline function.

Extend the desktop agent config spec using its isolated Mock Codex catalog.
First verify an unrelated save and reload of a legacy profile with a usable
selection. Confirm absence of the key on the PATCH and the stored profile.
Use the keyboard to choose `executor`, verify Reset restores automatic mode,
then save and reload the explicit choice. Open the agent accordion in managed
mode before proving its upload and stored-secret controls are absent in
executor mode. Verify the status notice by role. Preserve the portable bundle
and Git identity assertions.

Extend the mobile agent config spec with the same positive control for auth
rows. Use the `mobile-chrome` device, `.tap()`, and the existing overflow and
touch helpers. Assert stacked order and full-width label hit areas inside the
card. Tap the label text away from the radio indicator, then save and reload.
In the desktop spec, also check fine-pointer layout at 767px and 768px.
Verify the computed layout and hitboxes, with two segments on one row at 768px.
Review the phone card at 375px and with long translated labels. Compare its
rendered composition to UI-01 and record the evidence. Seed and clean up
through the existing fixtures, and restore the mock provider after each use.

Run from the repository root with Node 24. Install the workspace dependencies
once in a fresh checkout. Run the two browser projects sequentially.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web run i18n:zh-hant --namespace executors
pnpm --dir apps/web run i18n:pseudo
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run lint:i18n components/settings/profile-edit app/settings/executors
pnpm --dir apps/web run lint
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run test components/settings/profile-edit/executor-profile-baselines.test.ts components/settings/profile-edit/serialize-executor-config.test.ts components/settings/profile-edit/executor-profile-reset.test.tsx components/settings/profile-edit/remote-credentials-card.test.tsx components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx
pnpm --dir apps/web exec playwright install --with-deps chromium
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/executor-agent-config.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-executor-agent-config.spec.ts
```

## Files likely touched

- `apps/web/app/settings/executors/[profileId]/page.tsx`
- `apps/web/components/settings/profile-edit/` for the card, `AuthSection`,
  `SpritesSections`, baselines, form state, serializer, and profile save
  contributors with their focused tests.
- `apps/web/src/locales/{en,ja,ko,pt-pt,zh-cn,zh-hk,zh-tw,pseudo}/executors.json`
- `apps/web/e2e/tests/settings/{executor-agent-config,mobile-executor-agent-config}.spec.ts`
  and the adjacent `executor-agent-config-helpers.ts` for shared interactions.

## Dependencies

#5634 provides the existing profile configuration contract.

## Risks

Copy and secret selections sit beside portable bundles in the same accordion.
Test a populated agent row in both modes. Keep the saved mode distinct from
the display hint to avoid changing legacy environment behavior.

## Parallelism

`sequential`

## Inputs

- [Requirements and system design](plan.md#overview)
- `apps/backend/internal/executors/authmode/mode.go` and
  `apps/backend/internal/task/handlers/executor_profile_handlers.go`
- `apps/web/LOCALIZATION.md`, `docs/i18n.md`, `/mobile-parity`, `/tdd`, and `/e2e`

## Results

Completed. `RemoteCredentialsCard` now owns the two-value authentication mode
selector, automatic-mode hint, executor notice, and hidden managed controls.
Exact mode parsing, per-type defaults, and managed-intent detection live with the
other profile baselines. The edit serializer writes the key only for a changed
choice and omits a stored or malformed inherited value on an unrelated save.
Both edit save contributors split the sparse mode write from ordinary profile
dirty tracking so a successful save does not leave a second dirty state.

Verification:

- Focused Vitest files passed: baselines, serializer, reset, card, and both save
  contributors.
- `pnpm --dir apps/web run typecheck` and `pnpm --dir apps/web run lint` passed.
- `pnpm --dir apps/web run i18n:check` passed, including the generated
  Traditional Chinese and pseudo locales.
- Desktop `executor-agent-config.spec.ts` passed all 6 cases and mobile
  `mobile-executor-agent-config.spec.ts` passed both cases on the host runner,
  including keyboard/touch selection, reset, explicit save/reload, hidden
  managed controls, live-region updates, invalid-mode prompts, and 767/768px
  label sizing. The existing desktop and mobile Kubernetes and Remote Docker
  specs also passed.
