---
created: 2026-12-23
status: implemented
requirements:
  - REQ-EXECUTORS-SPRITES-GH-001
system_design:
  - ../../specs/executors/system-design/sprites-github-cli.md
legacy_specs: []
---

# Implementation Plan: GitHub CLI in Sprites

## Overview

Deliver one usable profile option. Prove admission before connecting the
named resolver, then exercise the Sprite child and profile editor together.

## Scope

Include consent, launch, resume, CLI preparation, locales and executor docs.
Exclude other executor types, existing process rotation and automatic PR writes.

## Technical approach

Extend executor_profile_handlers.go and the profile config serializers with
sprites_github_login. Route through resolveRemoteCredentials and
ResolveGHAccountToken after admission. Prepare the CLI before child creation
in executor_sprites.go. Keep credentials transient across controller reuse.
Reuse profile config and existing secret transport without schema changes.

| Target | Source | Behavior | Proof |
| --- | --- | --- | --- |
| Personal Sprite | Named github.com user | Explicit override | journey |
| Shared or unsupported | Host selection | Deny before access | authority |
| Sprite without opt-in | Broker or secret | Preserve policy | authority |
| SSH and other executors | Existing selection | Ignore retired flag | authority |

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

## Tests

- AC-EXECUTORS-SPRITES-GH-001.2 covers TestSpriteHostAdmission in executor_credentials_test.go and executor_profile_handlers_test.go, record lookup counts
- AC-EXECUTORS-SPRITES-GH-001.3, AC-EXECUTORS-SPRITES-GH-001.4 covers TestSpriteGitHubLaunch in executor_sprites_github_test.go, inspect fake child output, SDK arguments, Git origin, logs and persisted state
- AC-EXECUTORS-SPRITES-GH-001.1 covers Both sprite-login Playwright specs. Check independent profile readback and UI review of keyboard, drawer, focus, wrapping and touch targets
- AC-EXECUTORS-SPRITES-GH-001.1, AC-EXECUTORS-SPRITES-GH-001.2, AC-EXECUTORS-SPRITES-GH-001.3, AC-EXECUTORS-SPRITES-GH-001.4 covers TestSpriteHostJourney in executor_credentials_test.go with injected transport and real child fixture. Retain redacted transcript

## E2E tests

Run apps/web/e2e/tests/settings/sprite-login.spec.ts on chromium and
mobile-sprite-login.spec.ts on mobile-chrome for AC-EXECUTORS-SPRITES-GH-001.1.
Use synthetic accounts and a simulated provider for the integrated journey.

## Work orders

- [x] [Task 01: Enable named GitHub access](task-01-sprite-login.md)

## Verification results

The focused Go tests, frozen workspace installation, profile serialization suite, desktop and mobile Playwright tests and diff checks passed. Type checking, localization, changed web file lint, documentation validation and the isolated CLI installation check also passed. The SDK test uses a local service fixture. No live PR was posted.

## Risks

Remote code inherits account permissions. A reused controller could keep old
credentials. The simulated journey cannot prove GitHub will permit a real upload.
