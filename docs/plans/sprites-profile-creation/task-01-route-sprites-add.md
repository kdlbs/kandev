---
id: "01-route-sprites-add"
specification_version: 1
title: "Route Sprites Add to the full form"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-PROFILE-EDITOR-001
system_design:
  - ../../specs/executors/system-design/profile-editor.md
acceptance_criteria:
  - AC-EXECUTORS-PROFILE-EDITOR-001.2
  - AC-EXECUTORS-PROFILE-EDITOR-001.7
  - AC-EXECUTORS-PROFILE-EDITOR-001.18
---

# Route Sprites Add to the full form

## Summary

The name dialog omits the required token reference. Use the existing hub
creation route for Add on Sprites executors, preserving each executor ID.

## In scope

Start in `executor-profiles-card.test.tsx`. Render the actual seeded ID
`exec-sprites` with type `sprites` and `is_system: false`. Activate Add and
observe "Add opens the built-in Sprites creation form" fail because the
router never receives the destination. Then branch in the card's onCreate
callback on type. Pass custom Sprites IDs to the form, validate their owner
type, and save to the matching executor. Use `router.push` through the normal
navigation guard and retain the existing fallback.
Update the public setup steps to name API Key > Secret and Save changes.

## Out of scope

Backend, secret storage, Fly requests, other executor flows and generic
error handling. Use synthetic secrets only.

## Acceptance

- Clicking, pressing Enter or tapping Add on the built-in card opens the hub form without creating a profile or opening the name dialog.
- Save requires a selected secret. A failed write retains both inputs for retry.
- Success opens the created editor. Reload shows the correct binding and existing sibling.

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

See the [full plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6100.json",
    "apps/web/components/settings/executor-profiles-card.tsx",
    "apps/web/components/settings/executor-profiles-card.test.tsx",
    "apps/web/components/settings/executor-profiles-card-refresh.test.tsx",
    "apps/web/components/settings/executor-profile-dialog.tsx",
    "apps/web/app/settings/executor/[id]/page.tsx",
    "apps/web/app/settings/executors/new/[type]/page.tsx",
    "apps/web/app/settings/executors/new/[type]/executor-types.ts",
    "apps/web/components/settings/profile-edit/sprites-api-key-card.tsx",
    "apps/web/components/settings/profile-edit/inline-secret-select.tsx",
    "apps/web/src/settings-routes.tsx",
    "apps/web/lib/api/domains/executor-api.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/tests/settings/executor-profile-routing.spec.ts",
    "apps/web/e2e/tests/settings/mobile-executor-profile-routing.spec.ts",
    "apps/web/e2e/tests/settings/sprites-profile-creation.ts",
    "apps/backend/internal/task/service/service_resources.go",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "add-route",
      "owner": "01-route-sprites-add",
      "ac": [
        "AC-EXECUTORS-PROFILE-EDITOR-001.2",
        "AC-EXECUTORS-PROFILE-EDITOR-001.7"
      ],
      "setup": "Render built-in and custom Sprites cards and another executor type. Seed a custom Sprites owner in local backend.",
      "action": "Activate Add on each card, then save a custom profile with a secret.",
      "expected": "Each Sprites card opens the full form. The custom form saves under the selected owner. Other types retain their dialog.",
      "check": "Run card Vitest and the desktop routing spec. Read back the custom profile and secret reference.",
      "surfaces": []
    },
    {
      "id": "second-profile",
      "owner": "01-route-sprites-add",
      "ac": [
        "AC-EXECUTORS-PROFILE-EDITOR-001.2",
        "AC-EXECUTORS-PROFILE-EDITOR-001.7",
        "AC-EXECUTORS-PROFILE-EDITOR-001.18"
      ],
      "cadence": "focused",
      "setup": "Seed one Sprites profile and two distinct personal global fixture secrets in isolated Kandev. Stub only provider status and instances.",
      "action": "Open the executor detail, activate Add, enter a name, select the second secret, reject the first POST before persistence, retry and reload.",
      "expected": "No premature write. Rejection preserves the draft. One new profile persists with the selected secret ID and the sibling keeps its original binding.",
      "check": "Run both routing specs below. Compare UI-01 with captures using the shared UI review, inspect the submitted reference, read both records via GET and check the reloaded editor.",
      "surfaces": [
        "desktop/required",
        "desktop/retry",
        "desktop/saved",
        "phone/required",
        "phone/retry",
        "phone/saved"
      ]
    }
  ]
}
```

## Verification

The main risk is a passing navigation check with a missing or misdirected
secret. In both routing specs start at `/settings/executor/exec-sprites`.
Use desktop keyboard and phone tap. Before selecting the second secret,
assert required feedback, unavailable save and zero profile POSTs.
Arm causal response waits before each submission. Intercept one rejected
create and confirm the draft, error and unchanged list. Let retry reach the
real local backend. Assert the POST owner and the single token entry with
`secret_id` and no literal value. Read back both profiles by ID and verify
one new membership after reload. Clean up owned records in finally.
Inspect the six captures per [UI review](../../../.agents/skills/qa/references/ui-review.md)
for readable errors, reachable save and phone containment. Record command logs
and captures without secret values. Run from the root in Bash, installing
with `pnpm --dir apps install --frozen-lockfile` first in a fresh worktree.

```bash
pnpm --dir apps/web exec vitest run components/settings/executor-profiles-card.test.tsx components/settings/executor-profiles-card-refresh.test.tsx
pnpm --dir apps/web exec oxlint --deny-warnings components/settings/executor-profiles-card{,.test}.tsx e2e/tests/settings/{,mobile-}executor-profile-routing.spec.ts e2e/tests/settings/sprites-profile-creation.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/executor-profile-routing.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-executor-profile-routing.spec.ts
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/settings/executor-profiles-card.tsx`
- `apps/web/components/settings/executor-profiles-card.test.tsx`
- `apps/web/e2e/tests/settings/executor-profile-routing.spec.ts`
- `apps/web/e2e/tests/settings/mobile-executor-profile-routing.spec.ts`
- `apps/web/e2e/tests/settings/sprites-profile-creation.ts`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

Type alone can target the wrong owner. Test another ID with the same type.
Keep the ordinary navigation guard for unsaved executor settings.

## Parallelism

Sequential.

## Inputs

Use the linked profile editor design and the real create form in the scenario inputs.
Follow the existing Docker routing tests for saved readback and phone geometry.

## Results

```json
[
  {
    "id": "add-route",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "788f8195a05737264515b213e97f876413d3ca2b3832d9680421af7ed4c83c8c",
    "observed": "The card Vitest regression initially received zero router calls. Both card suites then passed with one navigation for the built-in owner and the normal dialog for a different owner.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/red.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/red.log": "316928bc528718ad0253e6cd37a505682c273898bb484eaab5718e9d25f503e2",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green.log": "48a7e8dcb3ce5fc3b87461c9334231264fdc5f16d6349323d4bcbd0d213aeaa1"
    }
  },
  {
    "id": "second-profile",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "788f8195a05737264515b213e97f876413d3ca2b3832d9680421af7ed4c83c8c",
    "observed": "Ran both routing specs in Verification with --reuse-build. Desktop Enter and phone tap opened the full form without a POST. After a simulated rejection, retry sent only the selected secret reference for SPRITES_API_TOKEN. Reload and local GETs confirmed one new profile and the unchanged sibling. The initial build was interrupted. The next desktop launch failed on missing libglib. Installing Playwright Chromium dependencies resolved startup.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop2.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop3.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone.log"
    ],
    "verdict": "pass",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Name and secret share one creation page.",
        "visual_verdict": "pass",
        "visual": "The required key prompt sits next to disabled Save changes and leaves the picker clear."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both inputs remain available alongside Retry save.",
        "visual_verdict": "pass",
        "visual": "The red failure message and retry action fit under the selected secret."
      },
      "desktop/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor title and name match without an extra dialog.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading are readable. The floating assistant partly covers the status badge at the lower viewport edge, away from the profile name."
      },
      "phone/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The save bar explains which input is missing before scrolling.",
        "visual_verdict": "pass",
        "visual": "The prompt fits above the disabled Save button below the name."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the selected secret and draft name.",
        "visual_verdict": "pass",
        "visual": "The picker and error bar fit the phone width and Retry save remains reachable."
      },
      "phone/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved editor replaces the draft and removes its save bar.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading show the saved name above stacked access cards. The secret field is below the fold."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop2.log": "52bd5b65f2d8c245cad188a46e14eb3582220b8032cf5a7d42cdc6230dcb0a9c",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop3.log": "7a2e9739d9e8084597749d03d7f3ca229d339621af67d57af03bf70ebd01880b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone.log": "b2c4f868a9a0fa15ceebda50ce7d28666c8be3ddf01abcfd5c9c0c4c19e378f5",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png": "0b0fa7af8ef03bf2826525e87938428b30eac0a5e010abc24b2c2d55b9047d5b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png": "3dec6fbc59f7405f7da4edb35f14845c4bff9e6d5bca45be19bbcd8629e8af8b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png": "9f71bada3116607b8ca570a8209d9ac76fb80d13826509082408131e7e23e10b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png": "22bec4a38b5c308e586339307360f4fa4e4de9c863b0a3fa2509bae9a59a9105",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png": "4fa80db719894433ddac9c673760e9fa653b73962bf6e569bca4ea77500cedb6",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png": "139e68f07a5c187c3ceeb10f0f57ce0ac96a2c1ef2825672cbeb0937de2afa50"
    }
  },
  {
    "id": "add-route",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "16436f3baaa3d6ea8003d8ee25e2588badb560d90f124d58527fdbbf7f7f8982",
    "observed": "The same 26 component tests passed after the cleanup correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-fixup.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-fixup.log": "122c86dd189a13cc1c1a95748c9151a8045ae9eace404b5bd0d5057235d2982e"
    },
    "resolution": "The previous passing evidence was stale after correcting test fixture cleanup; affected checks were rerun."
  },
  {
    "id": "second-profile",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "16436f3baaa3d6ea8003d8ee25e2588badb560d90f124d58527fdbbf7f7f8982",
    "observed": "Desktop and phone routing specs passed after attempting every fixture deletion independently while preserving the original test failure.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-fixup.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-fixup.log"
    ],
    "verdict": "pass",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Name and secret share one creation page.",
        "visual_verdict": "pass",
        "visual": "The required key prompt sits next to disabled Save changes and leaves the picker clear."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both inputs remain available alongside Retry save.",
        "visual_verdict": "pass",
        "visual": "The red failure message and retry action fit under the selected secret."
      },
      "desktop/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor title and name match without an extra dialog.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading are readable. The floating assistant partly covers the status badge at the lower viewport edge, away from the profile name."
      },
      "phone/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The save bar explains which input is missing before scrolling.",
        "visual_verdict": "pass",
        "visual": "The prompt fits above the disabled Save button below the name."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the selected secret and draft name.",
        "visual_verdict": "pass",
        "visual": "The picker and error bar fit the phone width and Retry save remains reachable."
      },
      "phone/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved editor replaces the draft and removes its save bar.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading show the saved name above stacked access cards. The secret field is below the fold."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-fixup.log": "feb4235ecad9ef38528850441f475117e259b83f223669333991f2f5f06fdb83",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-fixup.log": "51a7fbe9ee4389856a37cb631edfed61a19550ae74b8f45b7f6f8d95355c9a52",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png": "0b0fa7af8ef03bf2826525e87938428b30eac0a5e010abc24b2c2d55b9047d5b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png": "3dec6fbc59f7405f7da4edb35f14845c4bff9e6d5bca45be19bbcd8629e8af8b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png": "9f71bada3116607b8ca570a8209d9ac76fb80d13826509082408131e7e23e10b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png": "22bec4a38b5c308e586339307360f4fa4e4de9c863b0a3fa2509bae9a59a9105",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png": "4fa80db719894433ddac9c673760e9fa653b73962bf6e569bca4ea77500cedb6",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png": "139e68f07a5c187c3ceeb10f0f57ce0ac96a2c1ef2825672cbeb0937de2afa50"
    },
    "resolution": "The previous passing evidence was stale after correcting test fixture cleanup; affected checks were rerun."
  },
  {
    "id": "add-route",
    "attempt": 3,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "373f7d776b559411c0f50b8f5aadf51ad25b87ed67e9f7aebce727b7d9aa6f16",
    "observed": "The same 26 component tests passed after the cleanup correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-fixup.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-fixup.log": "122c86dd189a13cc1c1a95748c9151a8045ae9eace404b5bd0d5057235d2982e"
    },
    "resolution": "The release note was added to declared inputs. It does not affect the tested UI or backend behavior."
  },
  {
    "id": "second-profile",
    "attempt": 3,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc + working tree",
    "digest": "373f7d776b559411c0f50b8f5aadf51ad25b87ed67e9f7aebce727b7d9aa6f16",
    "observed": "Desktop and phone routing specs passed after attempting every fixture deletion independently while preserving the original test failure.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-fixup.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-fixup.log"
    ],
    "verdict": "pass",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Name and secret share one creation page.",
        "visual_verdict": "pass",
        "visual": "The required key prompt sits next to disabled Save changes and leaves the picker clear."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both inputs remain available alongside Retry save.",
        "visual_verdict": "pass",
        "visual": "The red failure message and retry action fit under the selected secret."
      },
      "desktop/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor title and name match without an extra dialog.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading are readable. The floating assistant partly covers the status badge at the lower viewport edge, away from the profile name."
      },
      "phone/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The save bar explains which input is missing before scrolling.",
        "visual_verdict": "pass",
        "visual": "The prompt fits above the disabled Save button below the name."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the selected secret and draft name.",
        "visual_verdict": "pass",
        "visual": "The picker and error bar fit the phone width and Retry save remains reachable."
      },
      "phone/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved editor replaces the draft and removes its save bar.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading show the saved name above stacked access cards. The secret field is below the fold."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-fixup.log": "feb4235ecad9ef38528850441f475117e259b83f223669333991f2f5f06fdb83",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-fixup.log": "51a7fbe9ee4389856a37cb631edfed61a19550ae74b8f45b7f6f8d95355c9a52",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png": "0b0fa7af8ef03bf2826525e87938428b30eac0a5e010abc24b2c2d55b9047d5b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png": "3dec6fbc59f7405f7da4edb35f14845c4bff9e6d5bca45be19bbcd8629e8af8b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png": "9f71bada3116607b8ca570a8209d9ac76fb80d13826509082408131e7e23e10b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png": "22bec4a38b5c308e586339307360f4fa4e4de9c863b0a3fa2509bae9a59a9105",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png": "4fa80db719894433ddac9c673760e9fa653b73962bf6e569bca4ea77500cedb6",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png": "139e68f07a5c187c3ceeb10f0f57ce0ac96a2c1ef2825672cbeb0937de2afa50"
    },
    "resolution": "The release note was added to declared inputs. It does not affect the tested UI or backend behavior."
  },
  {
    "id": "add-route",
    "attempt": 4,
    "revision": "7f5bfed440603c06165292daecf8ef6194c75220 + working tree",
    "digest": "b912af27a19816b520b3e12f5fc71dd22bd0ed51458d6f6a828971262ebf30c3",
    "observed": "26 component tests and three desktop routing tests passed. A custom Sprites owner opened the full form and the local backend saved under its ID.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-custom.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-custom.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-custom.log": "9a54e1949c455012ed8957b7c367c42aa5a640674287f5be3dee58e4cf3089ac",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-custom.log": "211fcdcc3d995049e0744396f6b5f1df178593218215b182f1ba7f3dc51d1000"
    },
    "resolution": "Reviewer requested owner-aware custom Sprites creation; the form and card were updated and affected checks rerun."
  },
  {
    "id": "second-profile",
    "attempt": 4,
    "revision": "7f5bfed440603c06165292daecf8ef6194c75220 + working tree",
    "digest": "b912af27a19816b520b3e12f5fc71dd22bd0ed51458d6f6a828971262ebf30c3",
    "observed": "Three desktop and two phone routing tests passed. Required secret, retry, readback and sibling identity remained correct.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-custom.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-custom.log"
    ],
    "verdict": "pass",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Name and secret share one creation page.",
        "visual_verdict": "pass",
        "visual": "The required key prompt sits next to disabled Save changes and leaves the picker clear."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both inputs remain available alongside Retry save.",
        "visual_verdict": "pass",
        "visual": "The red failure message and retry action fit under the selected secret."
      },
      "desktop/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor title and name match without an extra dialog.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading are readable. The floating assistant partly covers the status badge at the lower viewport edge, away from the profile name."
      },
      "phone/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The save bar explains which input is missing before scrolling.",
        "visual_verdict": "pass",
        "visual": "The prompt fits above the disabled Save button below the name."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the selected secret and draft name.",
        "visual_verdict": "pass",
        "visual": "The picker and error bar fit the phone width and Retry save remains reachable."
      },
      "phone/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved editor replaces the draft and removes its save bar.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading show the saved name above stacked access cards. The secret field is below the fold."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-custom.log": "211fcdcc3d995049e0744396f6b5f1df178593218215b182f1ba7f3dc51d1000",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-custom.log": "51b1defc2eb1c3af9b4c0fba218c0efa54fb1b7934e3d9f4f3a16612cb6eedff",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png": "0b0fa7af8ef03bf2826525e87938428b30eac0a5e010abc24b2c2d55b9047d5b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png": "3dec6fbc59f7405f7da4edb35f14845c4bff9e6d5bca45be19bbcd8629e8af8b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png": "9f71bada3116607b8ca570a8209d9ac76fb80d13826509082408131e7e23e10b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png": "22bec4a38b5c308e586339307360f4fa4e4de9c863b0a3fa2509bae9a59a9105",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png": "4fa80db719894433ddac9c673760e9fa653b73962bf6e569bca4ea77500cedb6",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png": "139e68f07a5c187c3ceeb10f0f57ce0ac96a2c1ef2825672cbeb0937de2afa50"
    },
    "resolution": "Reviewer requested owner-aware custom Sprites creation; the form and card were updated and affected checks rerun."
  },
  {
    "id": "add-route",
    "attempt": 5,
    "revision": "881c90334d672548c1a7e7fa6a13981936d4146d + working tree",
    "digest": "6c726065c0e6cf288dff996cfce7512a21aaa9becd33df97fa237a5c96173ce2",
    "observed": "26 component tests and all three desktop routing tests passed after the lint fix. Full frontend lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-ci-fix.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-ci-fix.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/green-ci-fix.log": "d83af201b215d670b77f9fa243073d926427177e5987b835bebc7ffd374a2aac",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-ci-fix.log": "ca54b7d8efc2fd1b444c9dec1fb64f8f5e6d8b54f88f8411e9f9f72d28b1a68d"
    },
    "resolution": "Frontend CI rejected a one-line function limit and an executor ID literal. Routing now carries the ID for every Sprites card and validates the owner on save."
  },
  {
    "id": "second-profile",
    "attempt": 5,
    "revision": "881c90334d672548c1a7e7fa6a13981936d4146d + working tree",
    "digest": "6c726065c0e6cf288dff996cfce7512a21aaa9becd33df97fa237a5c96173ce2",
    "observed": "Three desktop and two phone routing tests passed after Add always carried the selected executor ID.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-ci-fix.log",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-ci-fix.log"
    ],
    "verdict": "pass",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Name and secret share one creation page.",
        "visual_verdict": "pass",
        "visual": "The required key prompt sits next to disabled Save changes and leaves the picker clear."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both inputs remain available alongside Retry save.",
        "visual_verdict": "pass",
        "visual": "The red failure message and retry action fit under the selected secret."
      },
      "desktop/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor title and name match without an extra dialog.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading are readable. The floating assistant partly covers the status badge at the lower viewport edge, away from the profile name."
      },
      "phone/required": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The save bar explains which input is missing before scrolling.",
        "visual_verdict": "pass",
        "visual": "The prompt fits above the disabled Save button below the name."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the selected secret and draft name.",
        "visual_verdict": "pass",
        "visual": "The picker and error bar fit the phone width and Retry save remains reachable."
      },
      "phone/saved": {
        "capture": "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved editor replaces the draft and removes its save bar.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb and heading show the saved name above stacked access cards. The secret field is below the fold."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-ci-fix.log": "ca54b7d8efc2fd1b444c9dec1fb64f8f5e6d8b54f88f8411e9f9f72d28b1a68d",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-ci-fix.log": "08a49d19650d14dcf97c6a62725354da0058273693454d8f50abc2f3b64b021e",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-required.png": "0b0fa7af8ef03bf2826525e87938428b30eac0a5e010abc24b2c2d55b9047d5b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-retry.png": "3dec6fbc59f7405f7da4edb35f14845c4bff9e6d5bca45be19bbcd8629e8af8b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/desktop-saved.png": "9f71bada3116607b8ca570a8209d9ac76fb80d13826509082408131e7e23e10b",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-required.png": "22bec4a38b5c308e586339307360f4fa4e4de9c863b0a3fa2509bae9a59a9105",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-retry.png": "4fa80db719894433ddac9c673760e9fa653b73962bf6e569bca4ea77500cedb6",
      "~/.cache/kdev-control/runs/sprites-profile-4f56f0/phone-saved.png": "139e68f07a5c187c3ceeb10f0f57ce0ac96a2c1ef2825672cbeb0937de2afa50"
    },
    "resolution": "Frontend CI rejected a one-line function limit and an executor ID literal. Routing now carries the ID for every Sprites card and validates the owner on save."
  }
]
```
