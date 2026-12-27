---
id: "01-sprite-login"
specification_version: 1
title: "Enable named GitHub access"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SPRITES-GH-001
system_design:
  - ../../specs/executors/system-design/sprites-github-cli.md
acceptance_criteria:
  - AC-EXECUTORS-SPRITES-GH-001.1
  - AC-EXECUTORS-SPRITES-GH-001.2
  - AC-EXECUTORS-SPRITES-GH-001.3
  - AC-EXECUTORS-SPRITES-GH-001.4
---

# Task 01: Enable named GitHub access

## Summary

Deliver the opt-in profile through to the remote agent. Keep previous profiles inert.

## In scope

Implement the [design](../../specs/executors/system-design/sprites-github-cli.md)
including profile readback, trusted admission, verified CLI, launch and resume.
Update all locales and document setup, permissions and reauthentication.

## Out of scope

Live account transfer during tests, PR publication and unrelated executors.

## Acceptance

- Prove denial before token resolution and preserve existing policy.
- Confirm named identity and attachment capability in a fresh and resumed child.
- Verify consent, removal and recovery at both viewport sizes.

## ASCII UI preview

UI-01: Settings > Executors > Sprites > GitHub CLI (AC-EXECUTORS-SPRITES-GH-001.1).
Desktop and phone share state. Spacing and example login are illustrative.

```text
Desktop
GitHub CLI    [Use host account v]    [alex v]
              Sprite code can use all of alex's token permissions.
              [Cancel] [Save]

Phone
GitHub CLI
[Use host account       v]
[alex                   v]
Sprite code can use all of
alex's token permissions.
[Cancel]            [Save]

Off      [Off v]  Previous login method retired.
Loading  [Loading accounts...]
Empty    No host login found. [Retry]
Error    Login unavailable. [Retry] [Remove]
```

Use the remote auth settings row and existing profile actions. Require visible
warning before Save, inline retry and disabled Save for incomplete host choice.
Keep the editor as scroll owner. Use keyboard focus on desktop and a bottom
drawer for a phone choice, safe-area padding, 44px touch targets and focus
return. Capture both layouts in the profile scenario.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_github.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_github_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/backendapp/agents.go",
    "apps/backend/internal/executors/spritelogin/login.go",
    "apps/backend/internal/github/gh_accounts.go",
    "apps/backend/internal/github/token_client.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_credentials.go",
    "apps/backend/internal/orchestrator/executor/sprite_login.go",
    "apps/backend/internal/orchestrator/executor/sprite_login_test.go",
    "apps/backend/internal/task/handlers/executor_profile_handlers_test.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile_script_update.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile_test.go",
    "apps/backend/internal/task/service/executor_profile_sprite_login.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/components/settings/profile-edit/build-create-profile-config.ts",
    "apps/web/components/settings/profile-edit/executor-profile-baselines.ts",
    "apps/web/components/settings/profile-edit/profile-edit-form-helpers.ts",
    "apps/web/components/settings/profile-edit/profile-runtime-sections.tsx",
    "apps/web/components/settings/profile-edit/remote-credentials-card.tsx",
    "apps/web/components/settings/profile-edit/serialize-executor-config.test.ts",
    "apps/web/components/settings/profile-edit/serialize-executor-config.ts",
    "apps/web/components/settings/profile-edit/sprite-host-login.tsx",
    "apps/web/e2e/tests/settings/mobile-sprite-login.spec.ts",
    "apps/web/e2e/tests/settings/sprite-login-flow.ts",
    "apps/web/e2e/tests/settings/sprite-login.spec.ts",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/fr/executors.json",
    "apps/web/src/locales/ja/executors.json",
    "apps/web/src/locales/ko/executors.json",
    "apps/web/src/locales/pseudo/executors.json",
    "apps/web/src/locales/pt-pt/executors.json",
    "apps/web/src/locales/zh-cn/executors.json",
    "apps/web/src/locales/zh-hk/executors.json",
    "apps/web/src/locales/zh-tw/executors.json",
    "docs/decisions/2026-12-23-sprites-host-login.md",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "authority",
      "ac": [
        "AC-EXECUTORS-SPRITES-GH-001.2"
      ],
      "owner": "01-sprite-login",
      "setup": "Two fake logins, shared and personal instances",
      "action": "Submit forged, stale, conflicting and valid profiles, then launch",
      "expected": "Only valid current consent reaches resolver. Existing secret and broker paths stay unchanged",
      "check": "TestSpriteHostAdmission in sprite_login_test.go and executor_profile_handlers_test.go, record lookup counts",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "runtime",
      "ac": [
        "AC-EXECUTORS-SPRITES-GH-001.3",
        "AC-EXECUTORS-SPRITES-GH-001.4"
      ],
      "owner": "01-sprite-login",
      "setup": "Fake Sprite transport, rotating sentinel and incompatible, missing or capable gh",
      "action": "Start, change active account, resume on retained controller, revoke, repair and disable. Inject wrong digest and timeout",
      "expected": "Correct child identity and attachment flag, bounded recovery, no fallback, stale token, persistent residue or unnecessary download",
      "check": "TestSpriteGitHubLaunch in executor_sprites_github_test.go, inspect fake child output, SDK arguments, Git origin, logs and persisted state",
      "surfaces": []
    },
    {
      "id": "profile",
      "ac": [
        "AC-EXECUTORS-SPRITES-GH-001.1"
      ],
      "owner": "01-sprite-login",
      "setup": "Seed retired selection and two test accounts in isolated settings",
      "action": "Open, retry failed discovery, cancel, save named account, reload, remove and reload",
      "expected": "Warning precedes save, selected name persists, removal clears it, unrelated settings survive",
      "check": "Both sprite-login Playwright specs. Check independent profile readback and UI review of keyboard, drawer, focus, wrapping and touch targets",
      "surfaces": [
        "desktop/retired",
        "desktop/error",
        "desktop/selected",
        "desktop/off",
        "phone/retired",
        "phone/error",
        "phone/drawer",
        "phone/selected",
        "phone/off"
      ]
    },
    {
      "id": "journey",
      "ac": [
        "AC-EXECUTORS-SPRITES-GH-001.1",
        "AC-EXECUTORS-SPRITES-GH-001.2",
        "AC-EXECUTORS-SPRITES-GH-001.3",
        "AC-EXECUTORS-SPRITES-GH-001.4"
      ],
      "owner": "01-sprite-login",
      "setup": "Saved profile through real handlers with fake host CLI, release server and Sprite SDK boundary",
      "action": "Run admitted launch and resume through child execution, checking viewer and PR comment help",
      "expected": "New child uses pinned login and verified binary on both runs. No credentials in browser or stored records",
      "check": "TestSpriteHostJourney in sprite_login_test.go with injected transport and real child fixture. Retain redacted transcript",
      "surfaces": [],
      "cadence": "focused",
      "verification_kind": "simulated"
    }
  ]
}
```

## Verification

Run authority first. The highest risk is a stale or shared selection granting
the host identity. Capture zero resolver calls on denied paths before wiring
the real credential. Retain redacted test output and screenshots for each
surface. Record any new fixture and implementation paths in inputs before proof.
Use local focused checks throughout. No broad CI job substitutes for them.

```bash
(cd apps/backend && go test -trimpath ./internal/task/handlers ./internal/orchestrator/executor -run TestSpriteHostAdmission -v)
(cd apps/backend && go test -trimpath ./internal/github ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run 'TestResolveGHAccountToken|TestSpriteHostJourney|TestSpriteGitHubLaunch|TestRemoteExecutors' -v)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/profile-edit/serialize-executor-config.test.ts)
(cd apps/web && pnpm e2e:raw --project=chromium e2e/tests/settings/sprite-login.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome e2e/tests/settings/mobile-sprite-login.spec.ts)
git diff --check
```

## Files likely touched

See Scenarios inputs for production paths, locales, docs and fixtures.

## Dependencies

None.

## Risks

Never use production host credentials as fixtures. Verify the child PATH after shell setup.

## Parallelism

Sequential.

## Inputs

[Requirements](../../specs/executors/requirements/sprites-github-cli.md),
[design](../../specs/executors/system-design/sprites-github-cli.md) and existing
named account and remote credential tests.

## Results

```json
[
  {
    "id": "authority",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "59545336e7891d0b619a9dfbaf083b2dc1fc49bc9a08abcaf9eb3a3f0cc89e15",
    "observed": "The initial shared profile write and six launch denials failed before implementation. HTTP saves now require synthetic admin and denied launches perform zero host lookups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/initial-denial.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/authority.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/initial-denial.txt": "6d57593be5db66ed94908a68c84ce331292cc139099d3590ee51e308693e8e1e",
      "/root/.cache/kdev-control/runs/81dd-sprite/authority.txt": "cf31f05be007d20cac1bf4c18b5b7538f4c856fce4a95d7c0d8e4cede622cb0e"
    }
  },
  {
    "id": "runtime",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "59545336e7891d0b619a9dfbaf083b2dc1fc49bc9a08abcaf9eb3a3f0cc89e15",
    "observed": "Corrected the fixture to decode v2 POST argv. Installer rejects a bad digest. Two SDK calls reused one verified fixture download. Controller and checkout script excluded the sentinel.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime-first.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime-first.txt": "5bcf6636a429f94c1231e6f3eb74f23a54feb6adfc9b87eaaa310ff5503b4cdf",
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime.txt": "9b9e8e00874473c1cd8af37e1a13058ad591b166afebe41de962365b3f9db63d"
    }
  },
  {
    "id": "profile",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "59545336e7891d0b619a9dfbaf083b2dc1fc49bc9a08abcaf9eb3a3f0cc89e15",
    "observed": "The initial serialization case lost the account. Create and edit now separate the login from legacy IDs. Both browser projects saved, independently read, reloaded and removed the selection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/initial-serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/i18n.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/typecheck.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/desktop/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "desktop/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/desktop/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/desktop/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      },
      "phone/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/phone/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/phone/drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The account choices and off action share one sheet",
        "visual_verdict": "pass",
        "visual": "All choices have separate touch rows below the permission notice"
      },
      "phone/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/phone/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/phone/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/initial-serializer.txt": "7acba1f1a1283e2942cebd11cf5a135ccb6bab945d3db563807cc0675c74de23",
      "/root/.cache/kdev-control/runs/81dd-sprite/serializer.txt": "1dd74be34f78191babed50e0bfcc562bd3e68a9abc00ee9948a6140060b98750",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop.txt": "e87741f7c1da6f6d525dfcf2bfb323d608a134bf620a56a118805dc99154a123",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone.txt": "4c64edc9fd4d9d656f4d9c2c91ea1b7b1df904735450a8bdc1a56cfd1be1e6b7",
      "/root/.cache/kdev-control/runs/81dd-sprite/i18n.txt": "fa60e3bd18e51ccd84bea098b047f7e70824ad8d55ec3ff5174d6e32a797e1c8",
      "/root/.cache/kdev-control/runs/81dd-sprite/typecheck.txt": "8b6d25b9b3d530e35fc679fe9b336c8ac0d7ecbf5aa8af4b2da4b53c54accf95",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop/retired.png": "2e2084fd662f8025a948488751d1138eaadb4d782aa245216fed854881d2a04d",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop/error.png": "2e2084fd662f8025a948488751d1138eaadb4d782aa245216fed854881d2a04d",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop/selected.png": "49c3f36f725a4bcf5ce68c74b0fb8257ef47873e25776e31d91c3082ba179922",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop/off.png": "ce20363c78ce9480ac98bf7caad6b86e102c2a5f3db45fd8acbd68fc5111bd2a",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone/retired.png": "73266290843e4ac8cecef79013c383fa68e555b6a493d14f28660e4cb643a233",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone/error.png": "73266290843e4ac8cecef79013c383fa68e555b6a493d14f28660e4cb643a233",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone/drawer.png": "6e58d0bdb61081e7a98f2d28b3b47e8bbf67dbafada250aa4f7cb2141e05b1d4",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone/selected.png": "00e204052302dedaedc7023da30f1d47cf9aa9503135c707c844cbb99a483c39",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone/off.png": "a6dff3232c682525e64c8332272dc6521cc173616507bafac678a5e093bc5642"
    }
  },
  {
    "id": "journey",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "59545336e7891d0b619a9dfbaf083b2dc1fc49bc9a08abcaf9eb3a3f0cc89e15",
    "observed": "Simulated across focused boundaries. Real profile handler and browser readback, injected account resolver through launch and resume, simulated SDK and local release archive with child viewer and attachment help. Rotation and revocation recovered without fallback. No personal token or PR used.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/authority.txt": "cf31f05be007d20cac1bf4c18b5b7538f4c856fce4a95d7c0d8e4cede622cb0e",
      "/root/.cache/kdev-control/runs/81dd-sprite/runtime.txt": "9b9e8e00874473c1cd8af37e1a13058ad591b166afebe41de962365b3f9db63d",
      "/root/.cache/kdev-control/runs/81dd-sprite/desktop.txt": "e87741f7c1da6f6d525dfcf2bfb323d608a134bf620a56a118805dc99154a123",
      "/root/.cache/kdev-control/runs/81dd-sprite/phone.txt": "4c64edc9fd4d9d656f4d9c2c91ea1b7b1df904735450a8bdc1a56cfd1be1e6b7"
    }
  },
  {
    "id": "authority",
    "attempt": 2,
    "resolution": "Declared the host login decision document as an input and repeated verification against the updated work order.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "43eb728ddd995ffbb9b268b8f5f0bed12fb5fb4a4e43b0b6cc66f45102e240c4",
    "observed": "Repeated after declaring the decision document. The initial shared profile write and six launch denials failed before implementation. HTTP saves now require synthetic admin and denied launches perform zero host lookups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc"
    }
  },
  {
    "id": "runtime",
    "attempt": 2,
    "resolution": "Declared the host login decision document as an input and repeated verification against the updated work order.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "43eb728ddd995ffbb9b268b8f5f0bed12fb5fb4a4e43b0b6cc66f45102e240c4",
    "observed": "Repeated after declaring the decision document. Corrected the fixture to decode v2 POST argv. Installer rejects a bad digest. Two SDK calls reused one verified fixture download. Controller and checkout script excluded the sentinel.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293"
    }
  },
  {
    "id": "profile",
    "attempt": 2,
    "resolution": "Declared the host login decision document as an input and repeated verification against the updated work order.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "43eb728ddd995ffbb9b268b8f5f0bed12fb5fb4a4e43b0b6cc66f45102e240c4",
    "observed": "Repeated after declaring the decision document. The initial serialization case lost the account. Create and edit now separate the login from legacy IDs. Both browser projects saved, independently read, reloaded and removed the selection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "desktop/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      },
      "phone/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The account choices and off action share one sheet",
        "visual_verdict": "pass",
        "visual": "All choices have separate touch rows below the permission notice"
      },
      "phone/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt": "57577c0ce76b8053dd2c7c36f1e4dade8e6bd8de7bf869eaf8707c94b08b7efe",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt": "8835594fe26be39236634d739c6998521b2be8c15296949699e2547af34c93cd",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png": "ff3ec688374cb2808d9a56a9a1850240cf935ac4d23b42b5f38ebd3214bd6fe0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png": "63aed7a026b496dc14b13a71e4b343ee824f67043b636864e0ecf95a69ad1a84",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png": "f1ec6ca6e72736c7d947d1af2cb95caba52c3cc68dead369998be31015ccdeea",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png": "6ae69739b12c512f75dee3c1cfa543964d74dee2dd93e3a8139648eb2918bb27",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png": "7400af18e156829183351f050a213cc534c0943382285981f0d2fbcd02cbc375"
    }
  },
  {
    "id": "journey",
    "attempt": 2,
    "resolution": "Declared the host login decision document as an input and repeated verification against the updated work order.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "43eb728ddd995ffbb9b268b8f5f0bed12fb5fb4a4e43b0b6cc66f45102e240c4",
    "observed": "Repeated after declaring the decision document. Simulated across focused boundaries. Real profile handler and browser readback, injected account resolver through launch and resume, simulated SDK and local release archive with child viewer and attachment help. Rotation and revocation recovered without fallback. No personal token or PR used.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0"
    }
  },
  {
    "id": "authority",
    "attempt": 3,
    "resolution": "Refreshed for the combined push candidate. Current backend and serialization tests passed. Reused the verified desktop and mobile captures because the settings inputs are unchanged.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "933a20a0d578b500eb3794d2a437d8bb46f8109c05cc6c8a7f81b9c8d0cfe1a9",
    "observed": "Repeated after declaring the decision document. The initial shared profile write and six launch denials failed before implementation. HTTP saves now require synthetic admin and denied launches perform zero host lookups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    }
  },
  {
    "id": "runtime",
    "attempt": 3,
    "resolution": "Refreshed for the combined push candidate. Current backend and serialization tests passed. Reused the verified desktop and mobile captures because the settings inputs are unchanged.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "933a20a0d578b500eb3794d2a437d8bb46f8109c05cc6c8a7f81b9c8d0cfe1a9",
    "observed": "Repeated after declaring the decision document. Corrected the fixture to decode v2 POST argv. Installer rejects a bad digest. Two SDK calls reused one verified fixture download. Controller and checkout script excluded the sentinel.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    }
  },
  {
    "id": "profile",
    "attempt": 3,
    "resolution": "Refreshed for the combined push candidate. Current backend and serialization tests passed. Reused the verified desktop and mobile captures because the settings inputs are unchanged.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "933a20a0d578b500eb3794d2a437d8bb46f8109c05cc6c8a7f81b9c8d0cfe1a9",
    "observed": "Repeated after declaring the decision document. The initial serialization case lost the account. Create and edit now separate the login from legacy IDs. Both browser projects saved, independently read, reloaded and removed the selection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "desktop/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      },
      "phone/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The account choices and off action share one sheet",
        "visual_verdict": "pass",
        "visual": "All choices have separate touch rows below the permission notice"
      },
      "phone/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt": "57577c0ce76b8053dd2c7c36f1e4dade8e6bd8de7bf869eaf8707c94b08b7efe",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt": "8835594fe26be39236634d739c6998521b2be8c15296949699e2547af34c93cd",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png": "ff3ec688374cb2808d9a56a9a1850240cf935ac4d23b42b5f38ebd3214bd6fe0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png": "63aed7a026b496dc14b13a71e4b343ee824f67043b636864e0ecf95a69ad1a84",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png": "f1ec6ca6e72736c7d947d1af2cb95caba52c3cc68dead369998be31015ccdeea",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png": "6ae69739b12c512f75dee3c1cfa543964d74dee2dd93e3a8139648eb2918bb27",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png": "7400af18e156829183351f050a213cc534c0943382285981f0d2fbcd02cbc375",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    }
  },
  {
    "id": "journey",
    "attempt": 3,
    "resolution": "Refreshed for the combined push candidate. Current backend and serialization tests passed. Reused the verified desktop and mobile captures because the settings inputs are unchanged.",
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "933a20a0d578b500eb3794d2a437d8bb46f8109c05cc6c8a7f81b9c8d0cfe1a9",
    "observed": "Repeated after declaring the decision document. Simulated across focused boundaries. Real profile handler and browser readback, injected account resolver through launch and resume, simulated SDK and local release archive with child viewer and attachment help. Rotation and revocation recovered without fallback. No personal token or PR used.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    }
  },
  {
    "id": "authority",
    "attempt": 4,
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout.",
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "9bcc819a88cd67cfc58efabbc71d544e3cb944120d65965c6bd47226c9422508",
    "observed": "Repeated after declaring the decision document. The initial shared profile write and six launch denials failed before implementation. HTTP saves now require synthetic admin and denied launches perform zero host lookups.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    }
  },
  {
    "id": "runtime",
    "attempt": 4,
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout.",
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "9bcc819a88cd67cfc58efabbc71d544e3cb944120d65965c6bd47226c9422508",
    "observed": "Repeated after declaring the decision document. Corrected the fixture to decode v2 POST argv. Installer rejects a bad digest. Two SDK calls reused one verified fixture download. Controller and checkout script excluded the sentinel.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    }
  },
  {
    "id": "profile",
    "attempt": 4,
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout.",
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "9bcc819a88cd67cfc58efabbc71d544e3cb944120d65965c6bd47226c9422508",
    "observed": "Repeated after declaring the decision document. The initial serialization case lost the account. Create and edit now separate the login from legacy IDs. Both browser projects saved, independently read, reloaded and removed the selection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "desktop/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      },
      "phone/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The account choices and off action share one sheet",
        "visual_verdict": "pass",
        "visual": "All choices have separate touch rows below the permission notice"
      },
      "phone/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt": "57577c0ce76b8053dd2c7c36f1e4dade8e6bd8de7bf869eaf8707c94b08b7efe",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt": "8835594fe26be39236634d739c6998521b2be8c15296949699e2547af34c93cd",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png": "ff3ec688374cb2808d9a56a9a1850240cf935ac4d23b42b5f38ebd3214bd6fe0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png": "63aed7a026b496dc14b13a71e4b343ee824f67043b636864e0ecf95a69ad1a84",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png": "f1ec6ca6e72736c7d947d1af2cb95caba52c3cc68dead369998be31015ccdeea",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png": "6ae69739b12c512f75dee3c1cfa543964d74dee2dd93e3a8139648eb2918bb27",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png": "7400af18e156829183351f050a213cc534c0943382285981f0d2fbcd02cbc375",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    }
  },
  {
    "id": "journey",
    "attempt": 4,
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout.",
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "9bcc819a88cd67cfc58efabbc71d544e3cb944120d65965c6bd47226c9422508",
    "observed": "Repeated after declaring the decision document. Simulated across focused boundaries. Real profile handler and browser readback, injected account resolver through launch and resume, simulated SDK and local release archive with child viewer and attachment help. Rotation and revocation recovered without fallback. No personal token or PR used.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/authority.txt": "b3c85aa14317332f65197ddde514ea139ea091d741e3dff329b68b3a4b22ddbc",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/runtime.txt": "958cf8bd742d5c7f1df69ed33de6a97bdbc77e67911b1938ccca42d5b3573293",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    }
  },
  {
    "id": "authority",
    "attempt": 5,
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites.",
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "d5410ef2f369dbc34dbf8d7d14cd923c7d68507926f912ae1fab2a12b3b02a9f",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    }
  },
  {
    "id": "runtime",
    "attempt": 5,
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites.",
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "d5410ef2f369dbc34dbf8d7d14cd923c7d68507926f912ae1fab2a12b3b02a9f",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    }
  },
  {
    "id": "profile",
    "attempt": 5,
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites.",
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "d5410ef2f369dbc34dbf8d7d14cd923c7d68507926f912ae1fab2a12b3b02a9f",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "desktop/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      },
      "phone/retired": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png",
        "simplicity_verdict": "pass",
        "simplicity": "The legacy setting is inert and removable",
        "visual_verdict": "pass",
        "visual": "The notice and removal control are visible together"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays beside sign-in guidance",
        "visual_verdict": "pass",
        "visual": "The two messages wrap independently with no clipped controls"
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The account choices and off action share one sheet",
        "visual_verdict": "pass",
        "visual": "All choices have separate touch rows below the permission notice"
      },
      "phone/selected": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named selection and the grant warning precede save",
        "visual_verdict": "pass",
        "visual": "The warning fits above the save bar and no competing GitHub status appears"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png",
        "simplicity_verdict": "pass",
        "simplicity": "Disabled remains explicit after reloading",
        "visual_verdict": "pass",
        "visual": "The selector and label fit within the credentials group"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/final/serializer.txt": "57577c0ce76b8053dd2c7c36f1e4dade8e6bd8de7bf869eaf8707c94b08b7efe",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop.txt": "ee808014904fc7fc0b23daf78c910ac6b57bc52f83909ce08d2d601d707d0a7a",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone.txt": "683c1f29f24e8ef3a96d3dbd788f4b88153e4bc1fd593b9fcff0f6bb2cf22ba0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/install.txt": "8835594fe26be39236634d739c6998521b2be8c15296949699e2547af34c93cd",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/retired.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/error.png": "872acb224d0a3b65bd2379e04d65627471d6840d98072d443e9ceb6bcee13678",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/selected.png": "ff3ec688374cb2808d9a56a9a1850240cf935ac4d23b42b5f38ebd3214bd6fe0",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/desktop/off.png": "63aed7a026b496dc14b13a71e4b343ee824f67043b636864e0ecf95a69ad1a84",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/retired.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/error.png": "b446188a55235a1aa670d4099206a4ea2fd1cf7385e5f2702675e8e3c07e61ef",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/drawer.png": "f1ec6ca6e72736c7d947d1af2cb95caba52c3cc68dead369998be31015ccdeea",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/selected.png": "6ae69739b12c512f75dee3c1cfa543964d74dee2dd93e3a8139648eb2918bb27",
      "/root/.cache/kdev-control/runs/81dd-sprite/final/phone/off.png": "7400af18e156829183351f050a213cc534c0943382285981f0d2fbcd02cbc375",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    }
  },
  {
    "id": "journey",
    "attempt": 5,
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites.",
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "d5410ef2f369dbc34dbf8d7d14cd923c7d68507926f912ae1fab2a12b3b02a9f",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    }
  }
]
```
