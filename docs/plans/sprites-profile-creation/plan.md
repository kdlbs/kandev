---
created: 2026-12-22
status: implemented
requirements:
  - REQ-EXECUTORS-PROFILE-EDITOR-001
system_design:
  - ../../specs/executors/system-design/profile-editor.md
legacy_specs: []
---

# Fix Sprites.dev profile creation

## Overview

With one Sprites profile already configured, open `/settings/executor/exec-sprites`,
choose Add, enter a name and submit. The dialog sends only the name. Three
backend failures confirmed that `Service.CreateExecutorProfile` requires
`SPRITES_API_TOKEN` before insert. The HTTP handler returns "profile not created".
A temporary local check of the hub form with mocked HTTP confirmed it sends the
selected secret ID and retains both profiles.

## Scope and technical approach

Reuse the [active profile controls and creation requirements](../../specs/executors/requirements/profile-editor.md)
and [normal creation design](../../specs/executors/system-design/profile-editor.md#normal-creation-catalogue-publication).
Route Sprites Add through the full creation form. The built-in executor uses
`/settings/executors/new/sprites`. Add passes the selected executor ID to the
form for all Sprites executors. The form validates the owner type before saving.
Clarify the API Key selector in the Sprites setup steps in `docs/public/executors.md`.
Exclude token validation changes, live provisioning, runtime version selection,
and changes to other executors or storage.

## ASCII UI preview

UI-01 covers the built-in Sprites.dev Profiles > Add action on both layouts
(AC-EXECUTORS-PROFILE-EDITOR-001.2, .7, .18).

```text
Before   Add -> New Profile   [Name] [Create Profile]
                profile not created

After    Add -> New Sprites.dev Profile
                Name     [SpritesV2       ]
                API Key
                  Secret [None           v]
                Sprites API key is required.
                [Save changes disabled]

Selected        Secret [Sprites 2       v]
                [Test Connection]   [Save changes]
Saved    -> SpritesV2 editor
```

Required structure is direct navigation to the existing form, secret selection
before save, and the saved editor. Spacing and example names are illustrative.
The long form merits a full page on phones, like the direct navigation in
`kanban-with-preview.tsx`. Settings owns vertical scrolling in the dynamic
viewport. Keep the shared floating save action clear of the safe area,
44px phone targets, and no horizontal page scroll. Phone shows Save.
A failed save keeps the draft and error on the form for retry.

## Tests

Extend `executor-profiles-card.test.tsx` with "Add opens the built-in Sprites creation form"
for .2 and .7. First observe the missing navigation, then correct the callback.
Keep the generic dialog creation and refresh tests passing.

## E2E tests

Extend the settings `executor-profile-routing.spec.ts` (chromium) and
`mobile-executor-profile-routing.spec.ts` (mobile-chrome) with a shared
"Add a second Sprites profile" journey for .2, .7 and .18. Verify validation,
retry and saved identity after reload with a disposable local secret.

## Work orders

- [x] [Route Sprites Add to the full form](task-01-route-sprites-add.md)

## Risks

The creation page binds to a fixed executor ID. Guard against sending another
owner's profile there. A direct visit alone misses the broken Add action.

## Verification results

Ran the work order verification commands on the working tree based on
`9a08c8c6c` with `--reuse-build` on both browser runs. The initial card
regression failed before the fix. All 26 component tests and both routing
tests on each of Chromium and mobile Chrome passed after the fix. Reviewed
the six validation, retry and reload captures. Local persistence preserved
both secret references. The custom Sprites executor also saved under its own
ID in the three-test desktop suite. Provider responses were simulated.

Changed-file lint, public documentation tests and validation, specification
catalogue validation, specification lint and whitespace checks passed.
