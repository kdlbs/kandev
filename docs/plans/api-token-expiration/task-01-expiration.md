---
id: "01-expiration"
specification_version: 1
title: "Configure token expiration"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-AUTH-001
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001
system_design:
  - ../../specs/auth/system-design/personal-access-token-creation.md
  - ../../specs/integrations/system-design/external-agent-access.md
  - ../../specs/integrations/system-design/external-management.md
acceptance_criteria:
  - AC-AUTH-AUTH-001.18
  - AC-AUTH-AUTH-001.19
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8
---

# Task 01: Configure token expiration

## Summary

Let users choose a lifetime and verify it after issuance. Preserve defaults
and authorization for personal and both external grant formats.

## In scope

Implement the [technical approach](plan.md#technical-approach), update all account
locales and document defaults, explicit unlimited access and revocation.

## Out of scope

No migration, retroactive changes or permission expansion.

## Acceptance

- Both external issuance paths distinguish omitted hours from zero and reject invalid durations.
- Both layouts support accessible selection, correction, retry and reset.
- The one-time result and refreshed list agree with stored expiration.

## ASCII UI preview

UI-01. Settings > Account > API Tokens > New token. Desktop dialog and phone drawer.
Covers AC-AUTH-AUTH-001.18, AC-AUTH-AUTH-001.19, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2 and AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8 in the browser flows below.

```text
Desktop                               Phone
New token                        [x]  New token
Type        [External agent    v]     Type [Personal access v]
Name        [Build bot          ]     Name [CLI             ]
Expiration  [30 days           v]     Expiration
Estimated expiry Jan 14, 2027         [No expiration       v]
Workspace   [Project           v]     Valid until revoked.
Access      [Read only         v]
             [Cancel] [Create token]  [Cancel] [Create token]

Custom days (both)                    One-time result (both)
Days [0   ]                           Token created
Enter 1 to 365 whole days.            Expires Jan 14, 2027, 10:00
[Cancel] [Create token disabled]      [hidden in preview] [Copy]
                                                         [Done]
List after reload
Build bot   External agent   Expires Jan 14, 2027, 10:00   [Revoke]
CLI         Personal access  No expiration                 [Revoke]
```

Keep this field order, conditional grants and fixed actions. Scroll the body,
stack fields and wrap list metadata on phones. Show request errors above
actions with inputs retained. Disable actions during issuance. Dates and
spacing are illustrative. Use localized labels and existing controls.

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/auth/service_users.go",
    "apps/backend/internal/auth/service_external_tokens.go",
    "apps/backend/internal/auth/service_external_tokens_test.go",
    "apps/backend/internal/auth/httpapi/handlers_admin.go",
    "apps/backend/internal/auth/httpapi/external_agent_tokens_test.go",
    "apps/backend/internal/auth/store/models.go",
    "apps/web/components/settings/account/api-tokens.tsx",
    "apps/web/components/settings/account/api-tokens-external-fields.tsx",
    "apps/web/components/settings/account/api-tokens-rows.tsx",
    "apps/web/components/settings/account/api-tokens-dialog-shell.tsx",
    "apps/web/components/settings/account/api-tokens.test.tsx",
    "apps/web/components/settings/account/api-tokens-external.test.tsx",
    "apps/web/lib/api/domains/auth-api.ts",
    "apps/web/src/locales/en/account.json",
    "apps/web/src/locales/fr/account.json",
    "apps/web/src/locales/ja/account.json",
    "apps/web/src/locales/ko/account.json",
    "apps/web/src/locales/pseudo/account.json",
    "apps/web/src/locales/pt-pt/account.json",
    "apps/web/src/locales/zh-cn/account.json",
    "apps/web/src/locales/zh-hk/account.json",
    "apps/web/src/locales/zh-tw/account.json",
    "apps/web/e2e/tests/auth/api-token-repeat.spec.ts",
    "apps/web/e2e/tests/auth/mobile-api-token-repeat.spec.ts",
    "apps/web/e2e/tests/auth/api-token-repeat-helpers.ts",
    "apps/web/e2e/tests/auth/external-agent-access.spec.ts",
    "apps/web/e2e/tests/auth/mobile-external-agent-access.spec.ts",
    "apps/web/e2e/tests/auth/external-agent-access-helpers.ts",
    "apps/web/e2e/tests/auth/external-management.spec.ts",
    "apps/web/e2e/tests/auth/mobile-external-management.spec.ts",
    "apps/web/e2e/tests/auth/external-management-helpers.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/auth.ts",
    "docs/public/authentication.md",
    "docs/public/external-agent-access.md",
    "apps/web/components/settings/account/api-tokens-expiration.ts",
    "apps/web/components/settings/account/api-tokens-expiration.test.ts",
    "apps/web/components/settings/account/api-tokens-request.ts",
    "apps/web/components/settings/account/api-tokens-grants.ts",
    "apps/web/e2e/tests/auth/token-expiration-helpers.ts",
    "apps/backend/internal/backendapp/external_agent_api_expiration_test.go",
    "docs/public/feature-status.md",
    "skills/kandev-external/references/api.md",
    ".changelog/pr-5944.json"
  ],
  "scenarios": [
    {
      "id": "issuance",
      "ac": [
        "AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2",
        "AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8"
      ],
      "owner": "01-expiration",
      "setup": "Authenticated disposable owner with legacy and extended scopes",
      "action": "Mint both shapes with absent, null, 0, 1, 8760, negative, fractional, string and oversized hours. List, expire a finite fixture and revoke an unlimited one.",
      "expected": "Default 720 hours, zero null, exact finite offsets, invalid requests 400 without writes. Active credentials work and expired or revoked requests return 401.",
      "check": "Go auth HTTP and service TestExternalTokenExpiration table with redacted status and timestamp assertions",
      "surfaces": []
    },
    {
      "id": "personal",
      "ac": [
        "AC-AUTH-AUTH-001.18",
        "AC-AUTH-AUTH-001.19"
      ],
      "owner": "01-expiration",
      "setup": "Signed-in account on API Tokens",
      "action": "Open personal, check unlimited default, enter invalid then 14 custom days, reject first valid submit with 400, retry, close, reopen and reload.",
      "expected": "Inline validation prevents submission. Draft survives rejection. Result and row match saved 336 hours. Reopen is clean and unlimited.",
      "check": "api-token-repeat Playwright desktop and mobile with masked result and row captures",
      "surfaces": [
        "desktop/personal",
        "desktop/invalid",
        "desktop/retry",
        "desktop/result",
        "desktop/list",
        "phone/personal",
        "phone/invalid",
        "phone/retry",
        "phone/result",
        "phone/list"
      ]
    },
    {
      "id": "external",
      "ac": [
        "AC-AUTH-AUTH-001.18",
        "AC-AUTH-AUTH-001.19",
        "AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2",
        "AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8"
      ],
      "owner": "01-expiration",
      "setup": "Account with a workspace and management permission",
      "action": "Switch from unlimited personal to agent, check 30 days, create a 7-day scoped token. Reopen and explicitly choose unlimited management access. Copy, close, reload and revoke.",
      "expected": "Estimate changes, saved dates match 168 hours and null respectively, grants unchanged, no secret after close, revoked row gone.",
      "check": "external-agent-access and external-management Playwright desktop and mobile with masked captures of defaults, choices and reloaded metadata",
      "surfaces": [
        "desktop/agent-default",
        "desktop/preset",
        "desktop/unlimited",
        "desktop/agent-list",
        "phone/agent-default",
        "phone/preset",
        "phone/unlimited",
        "phone/agent-list"
      ]
    }
  ]
}
```

## Verification

The highest risk is silently issuing an unlimited agent credential. Switch from personal and submit the agent default, then assert a 720-hour lifetime in the saved record. Compare with explicit zero. Capture only redacted metadata and mask the one-time value.

- issuance (AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8). Authenticated disposable owner with legacy and extended scopes. Mint both shapes with absent, null, 0, 1, 8760, negative, fractional, string and oversized hours. List, expire a finite fixture and revoke an unlimited one. Default 720 hours, zero null, exact finite offsets, invalid requests 400 without writes. Active credentials work and expired or revoked requests return 401. Go auth HTTP and service TestExternalTokenExpiration table with redacted status and timestamp assertions.
- personal (AC-AUTH-AUTH-001.18, AC-AUTH-AUTH-001.19). Signed-in account on API Tokens. Open personal, check unlimited default, enter invalid then 14 custom days, reject first valid submit with 400, retry, close, reopen and reload. Inline validation prevents submission. Draft survives rejection. Result and row match saved 336 hours. Reopen is clean and unlimited. api-token-repeat Playwright desktop and mobile with masked result and row captures.
- external (AC-AUTH-AUTH-001.18, AC-AUTH-AUTH-001.19, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8). Account with a workspace and management permission. Switch from unlimited personal to agent, check 30 days, create a 7-day scoped token. Reopen and explicitly choose unlimited management access. Copy, close, reload and revoke. Estimate changes, saved dates match 168 hours and null respectively, grants unchanged, no secret after close, revoked row gone. external-agent-access and external-management Playwright desktop and mobile with masked captures of defaults, choices and reloaded metadata.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth/...)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/account/api-tokens.test.tsx components/settings/account/api-tokens-external.test.tsx components/settings/account/api-tokens-expiration.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth tests/auth/api-token-repeat.spec.ts tests/auth/external-agent-access.spec.ts tests/auth/external-management.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/auth/mobile-api-token-repeat.spec.ts tests/auth/mobile-external-agent-access.spec.ts tests/auth/mobile-external-management.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

See the scenario inputs above. Reuse the dialog shell, fixtures and store model.

## Dependencies

None.

## Risks

Old servers reject the new field. Surface the error and retain the selection.
Never retry by dropping the requested lifetime.

## Parallelism

sequential

## Inputs

Use the linked designs, account expiration criteria and existing repeat creation and external management fixtures.
## Results

Attempt 3 is the current delivery state. It adds the post-review public-doc clarification that losing access to a selected workspace does not revoke an external token (discovery empty until access returns; revocation prevents later use), declares the PR release-highlight input, and adds the attempt-3 validation record. The implementation and earlier verified behavior are unchanged: personal tokens default to No expiration and external tokens to 30 days; both support 7/30/90-day presets, custom 1..365 whole days, and explicit No expiration; inline validation, local estimates, saved expiry/No expiration in result and rows, reset behavior, and phone/desktop 44px expiration option rows are verified. External issuance accepts nullable `ttl_hours` on both grant shapes with 720-hour default, explicit zero unlimited, 1..8760 validation and 400 rejection before writes. Attempt 1 and attempt 2 proof remain preserved under `evidence/attempt-1/` and `evidence/`; the current attempt 3 proof adds `evidence/attempt-3-docs-checks.txt` and retains the separate redacted desktop and phone captures.

```json
[
  {
    "id": "issuance",
    "attempt": 1,
    "revision": "a238eeaed126+local-changes",
    "digest": "95268652d43a832f26c1d626e186e9a7a726210ba006630b6615f99a8cd20ad0",
    "observed": "Both external grant shapes accepted optional ttl_hours: omitted/null saved the 720-hour default, 0 saved NULL, 1 and 8760 saved exact finite offsets, and negative, fractional, string, boolean, oversized, and over-max requests returned 400 without writes. Active credentials resolved, expired/revoked requests returned 401 with a Bearer challenge, and the auth service/HTTP plus backendapp boundary tests passed.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/attempt-1/issuance-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/attempt-1/issuance-checks.txt": "57867edc677dddddf7202d973bc73e71170068ca8362f5f3f9736bdf20c082b5"
    },
    "verdict": "pass"
  },
  {
    "id": "personal",
    "attempt": 1,
    "revision": "a238eeaed126+local-changes",
    "digest": "95268652d43a832f26c1d626e186e9a7a726210ba006630b6615f99a8cd20ad0",
    "observed": "Personal tokens defaulted to No expiration with Valid until revoked; invalid custom days showed accessible inline alert and disabled submit; 14 days sent ttl_hours=336. The injected first-submit 400 preserved the draft; retry saved a 336-hour expiry matching the one-time result and reloaded personal row. Reopen was clean and unlimited. Focused Vitest passed 42 tests and desktop auth (5 total) plus mobile-chrome (3 total) E2E passed.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/attempt-1/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop-e2e.txt": "27c59cb9513b8efba4b24ff60c93ea962a47fde5d9e9b4f3dc95246bf5d7fd5c",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/invalid.png": "04b207777fc91843689f63b8bf0216664bf3f747fee2dd76978bc48b9e01521a",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/list.png": "09d703f6748f4c4075a4cfdfaa6772140e26042bdfac7c15c53efd8b73ce28de",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/personal.png": "5e84b6c94f87a999bc65053ced94c09e135b1b3ffd9ea550cc2db4c60c4f851d",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/result.png": "e550bd0ce15709e6a1fa6e3648b101964c224123e9b23c8e883579c210a9181b",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/retry.png": "0708cbfbbefaf3454a994064e80d4ce5682f2ee626083a855a1da26e62b89ab2",
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/attempt-1/frontend-checks.txt": "2a5c10ecc8a1de664c79c15b4e0702aace5374f4d200c59e0e8b79f69b06ad0a",
      "docs/plans/api-token-expiration/evidence/attempt-1/mobile-e2e.txt": "e3de85dd3e741fd5b86ff406803f00d3c1576ef1ee5c8e10900526ba2f3bf9ff",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/invalid.png": "02e5eea32309ab273e1827be3ec71e75c967a1aec174548338a02146d098241b",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/list.png": "9830bb55d952034fe8c090d177fed623ea32d7be008517e4a6bc01c0159effda",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/personal.png": "0446f1df8a4c79dfb1daf6599c6f5fa98f8101e0bf723cfb8e78bd1727779065",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/result.png": "a29ab61a7ead4bdfe7f6eb0efc2834b15a96830f5866f11ad636da2850819fdc",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/retry.png": "23ace1b5bca3665aa9c39776bfe9e28552c8f58e871a269315aa6920104b2287"
    },
    "verdict": "pass",
    "review": {
      "desktop/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Type, name and expiration are in the expected order with the personal No expiration default and a clear primary action.",
        "visual_verdict": "pass",
        "visual": "Fields align cleanly in the compact dialog, helper text is readable, and actions fit without clipping."
      },
      "desktop/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The custom-days error appears under the invalid field and disables the primary action.",
        "visual_verdict": "pass",
        "visual": "The invalid outline, error text and muted disabled button make the failure clear without moving the actions."
      },
      "desktop/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft visible and the retry action immediately available.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the actions, fields remain aligned, and the estimate stays readable."
      },
      "desktop/result": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The one-time result shows the saved expiry before the copy control and Done remains the obvious close action.",
        "visual_verdict": "pass",
        "visual": "The raw token is masked, the expiry line and copy button are clear, and backdrop metadata stays readable."
      },
      "desktop/list": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry beside existing token metadata with no extra steps.",
        "visual_verdict": "pass",
        "visual": "Expiration wraps cleanly with created and last-used metadata and Revoke remains reachable."
      },
      "phone/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer keeps Type, Name, Expiration, helper text and both actions visible with touch-sized footer controls.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer are clearly grouped with no horizontal overflow."
      },
      "phone/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inline validation blocks creation and keeps the field reachable inside the drawer.",
        "visual_verdict": "pass",
        "visual": "The error text and disabled primary action remain contained above the footer."
      },
      "phone/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft and retry action reachable in the drawer.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the footer without clipping and the estimate remains legible."
      },
      "phone/result": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The result shows the saved expiry and Copy and Done remain obvious touch actions.",
        "visual_verdict": "pass",
        "visual": "The masked token field, expiry metadata and footer actions fit the phone drawer without overflow."
      },
      "phone/list": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry with Revoke reachable on phone.",
        "visual_verdict": "pass",
        "visual": "Metadata wraps cleanly and touch target spacing is retained."
      }
    }
  },
  {
    "id": "external",
    "attempt": 1,
    "revision": "a238eeaed126+local-changes",
    "digest": "95268652d43a832f26c1d626e186e9a7a726210ba006630b6615f99a8cd20ad0",
    "observed": "Switching personal to external showed the 30-day default; a 7-day scoped token saved 168 hours with matching result and reloaded list metadata. An explicit No expiration management token saved NULL expiry, worked through the external API until revocation, and returned 401 after revoke. Desktop auth (5 total) and mobile-chrome (3 total) E2E passed with redacted captures of defaults, presets, unlimited and reloaded lists.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/attempt-1/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop-e2e.txt": "27c59cb9513b8efba4b24ff60c93ea962a47fde5d9e9b4f3dc95246bf5d7fd5c",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/agent-default.png": "0c570c7d818dd95fe3ed0c8e2737d4495872caa60f4afa275566613a81557445",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/agent-list.png": "e4f27052178dd4e78535d58c38a68a140e2cf5051036bcccc3d49e3d20cf2e13",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/preset.png": "a90df7e0499a28e8339584c4ff20670d5f5e4f806afc5b4c29a4ea06856777d0",
      "docs/plans/api-token-expiration/evidence/attempt-1/desktop/unlimited.png": "289862b759ffab838440ac6b3bb34b688b32b02fbfe85c419b02b29d2cef60fd",
      "docs/plans/api-token-expiration/evidence/attempt-1/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/attempt-1/frontend-checks.txt": "2a5c10ecc8a1de664c79c15b4e0702aace5374f4d200c59e0e8b79f69b06ad0a",
      "docs/plans/api-token-expiration/evidence/attempt-1/mobile-e2e.txt": "e3de85dd3e741fd5b86ff406803f00d3c1576ef1ee5c8e10900526ba2f3bf9ff",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/agent-default.png": "a01f74f9a73d05ff582f447fa2f164fb3db5f14dfa18219d11750c389f6d540f",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/agent-list.png": "858162b4b6185e98c7c0a59990f124dd2c1af17a627c305300a6d8ac3b661099",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/preset.png": "26a70ecc13e0723ad7a587c79d8b97af715353ee990b43c1adaefad4be42a5a1",
      "docs/plans/api-token-expiration/evidence/attempt-1/phone/unlimited.png": "ffda6035445f9dcfe7d1238133337293aa54da30a22682137e213edc3cb0bc8e"
    },
    "verdict": "pass",
    "review": {
      "desktop/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The external default clearly shows 30 days and estimated expiry before workspace and access choices.",
        "visual_verdict": "pass",
        "visual": "Field order is clear, the estimate sits under the select, and dialog actions remain visible."
      },
      "desktop/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting 7 days updates the visible estimate while preserving name and grants.",
        "visual_verdict": "pass",
        "visual": "The updated preset and estimate read clearly with no layout shift or clipping."
      },
      "desktop/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration shows Valid until revoked while management choices stay intact.",
        "visual_verdict": "pass",
        "visual": "The expiration state is prominent at the top, grants remain scannable, and actions stay fixed."
      },
      "desktop/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/desktop/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows saved No expiration metadata and the Revoke action.",
        "visual_verdict": "pass",
        "visual": "Row metadata wraps cleanly with workspace, grant and expiry information legible."
      },
      "phone/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer shows the 30-day default and estimated expiry with main fields visible and touch-sized actions.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer fit the viewport without horizontal overflow."
      },
      "phone/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The 7-day preset updates the estimate within the drawer while preserving the rest of the form.",
        "visual_verdict": "pass",
        "visual": "The preset and estimate are readable and contained with footer actions unchanged."
      },
      "phone/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration and Valid until revoked are visible near the top of the phone drawer.",
        "visual_verdict": "pass",
        "visual": "The no-expiration state is clear above workspace controls, with footer actions visible and contained."
      },
      "phone/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/attempt-1/phone/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded phone list shows No expiration metadata with Revoke reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped metadata remains readable and the touch-sized Revoke action clears edge overflow."
      }
    }
  },
  {
    "id": "issuance",
    "attempt": 2,
    "revision": "a238eeaed126+local-mobile-option-fix",
    "digest": "85fb3a486cb2f2024c201de7fc1b57e513674bef83be908a0e2314305629d9be",
    "observed": "Both external grant shapes accepted optional ttl_hours: omitted/null saved the 720-hour default, 0 saved NULL, 1 and 8760 saved exact finite offsets, and negative, fractional, string, boolean, oversized, and over-max requests returned 400 without writes. Active credentials resolved, expired/revoked requests returned 401 with a Bearer challenge, and the auth service/HTTP plus backendapp boundary tests passed. The preserved attempt-1 proof remains in evidence/attempt-1; this attempt adds the mobile option-row correction proof.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/issuance-checks.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/issuance-checks.txt": "57867edc677dddddf7202d973bc73e71170068ca8362f5f3f9736bdf20c082b5"
    },
    "verdict": "pass",
    "resolution": "Resolved medium mobile finding: Expiration select options now apply phone/coarse 44px minimum height while keeping compact desktop density; mobile E2E measures all five option rows and selects Custom days by tap, and desktop E2E keeps 24-32px option density. Pre-fix mobile option height was 26.9px (RED); post-fix run passed. The external-management helper now keeps the single phone-unlimited capture of the actual No expiration choice without overwriting it from the scrolled grants view."
  },
  {
    "id": "personal",
    "attempt": 2,
    "revision": "a238eeaed126+local-mobile-option-fix",
    "digest": "85fb3a486cb2f2024c201de7fc1b57e513674bef83be908a0e2314305629d9be",
    "observed": "Personal tokens defaulted to No expiration with Valid until revoked; invalid custom days showed accessible inline alert and disabled submit; 14 days sent ttl_hours=336. The injected first-submit 400 preserved the draft; retry saved a 336-hour expiry matching the one-time result and reloaded personal row. Reopen was clean and unlimited. Focused Vitest passed 42 tests and desktop auth (5 total) plus mobile-chrome (3 total) E2E passed. Mobile Expiration option rows all measured at least 44px and an actual tap selected Custom days; desktop option rows remained within 24-32px density.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt": "da5b5767466fd3d308af1e051959cc93b50cda69c54ff501a6342dd0dcdc3393",
      "docs/plans/api-token-expiration/evidence/desktop/invalid.png": "04b207777fc91843689f63b8bf0216664bf3f747fee2dd76978bc48b9e01521a",
      "docs/plans/api-token-expiration/evidence/desktop/list.png": "fe14ff94c4bba1fecf0f34696fd6da1756936c2abed1fc98cff0ffd7846ef1b0",
      "docs/plans/api-token-expiration/evidence/desktop/personal.png": "5e84b6c94f87a999bc65053ced94c09e135b1b3ffd9ea550cc2db4c60c4f851d",
      "docs/plans/api-token-expiration/evidence/desktop/result.png": "a88fe5c398dedaa1a78ebf20e74f3e4a95d135c2dc1e68adf1cd000fe9ceb69b",
      "docs/plans/api-token-expiration/evidence/desktop/retry.png": "3a14a9619e60c265d93e706d6e527b80e64495a707dcd3b669f655a83fb75355",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt": "b152bf7458d37e245e7c3f7a8f9b80f917a4a5e7d5e983c61f02275d53010ad1",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt": "0350ca9e1909a98dba0dd853b1acd7ff1e460556de8dc40168717b50a0a57e66",
      "docs/plans/api-token-expiration/evidence/phone/invalid.png": "02e5eea32309ab273e1827be3ec71e75c967a1aec174548338a02146d098241b",
      "docs/plans/api-token-expiration/evidence/phone/list.png": "4d6a464f2ece8efa9b7f12993534f8ac77818e5e149b7525ba4e20fe860687b6",
      "docs/plans/api-token-expiration/evidence/phone/personal.png": "0446f1df8a4c79dfb1daf6599c6f5fa98f8101e0bf723cfb8e78bd1727779065",
      "docs/plans/api-token-expiration/evidence/phone/result.png": "16a4f6722e7dae6df5d248653593a1e073c217db937f51842214a12853dae739",
      "docs/plans/api-token-expiration/evidence/phone/retry.png": "2f321f29ad849dc6aa8093195bcb7b087f0c271b8f3f6b48e76e3f665eb26c42"
    },
    "verdict": "pass",
    "review": {
      "desktop/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Type, name and expiration are in the expected order with the personal No expiration default and a clear primary action.",
        "visual_verdict": "pass",
        "visual": "Fields align cleanly in the compact dialog, helper text is readable, and actions fit without clipping."
      },
      "desktop/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The custom-days error appears under the invalid field and disables the primary action.",
        "visual_verdict": "pass",
        "visual": "The invalid outline, error text and muted disabled button make the failure clear without moving the actions."
      },
      "desktop/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft visible and the retry action immediately available.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the actions, fields remain aligned, and the estimate stays readable."
      },
      "desktop/result": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The one-time result shows the saved expiry before the copy control and Done remains the obvious close action.",
        "visual_verdict": "pass",
        "visual": "The raw token is masked, the expiry line and copy button are clear, and backdrop metadata stays readable."
      },
      "desktop/list": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry beside existing token metadata with no extra steps.",
        "visual_verdict": "pass",
        "visual": "Expiration wraps cleanly with created and last-used metadata and Revoke remains reachable."
      },
      "phone/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer keeps Type, Name, Expiration, helper text and both actions visible with touch-sized footer controls.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer are clearly grouped with no horizontal overflow."
      },
      "phone/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inline validation blocks creation and keeps the field reachable inside the drawer.",
        "visual_verdict": "pass",
        "visual": "The error text and disabled primary action remain contained above the footer."
      },
      "phone/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft and retry action reachable in the drawer.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the footer without clipping and the estimate remains legible."
      },
      "phone/result": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The result shows the saved expiry and Copy and Done remain obvious touch actions.",
        "visual_verdict": "pass",
        "visual": "The masked token field, expiry metadata and footer actions fit the phone drawer without overflow."
      },
      "phone/list": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry with Revoke reachable on phone.",
        "visual_verdict": "pass",
        "visual": "Metadata wraps cleanly and touch target spacing is retained."
      }
    },
    "resolution": "Resolved medium mobile finding: Expiration select options now apply phone/coarse 44px minimum height while keeping compact desktop density; mobile E2E measures all five option rows and selects Custom days by tap, and desktop E2E keeps 24-32px option density. Pre-fix mobile option height was 26.9px (RED); post-fix run passed. The external-management helper now keeps the single phone-unlimited capture of the actual No expiration choice without overwriting it from the scrolled grants view."
  },
  {
    "id": "external",
    "attempt": 2,
    "revision": "a238eeaed126+local-mobile-option-fix",
    "digest": "85fb3a486cb2f2024c201de7fc1b57e513674bef83be908a0e2314305629d9be",
    "observed": "Switching personal to external showed the 30-day default; a 7-day scoped token saved 168 hours with matching result and reloaded list metadata. An explicit No expiration management token saved NULL expiry, worked through the external API until revocation, and returned 401 after revoke. Desktop auth (5 total) and mobile-chrome (3 total) E2E passed with redacted captures of defaults, presets, unlimited and reloaded lists. The phone-unlimited proof preserves the actual No expiration selection in a single capture; shared Expiration options use the 44px touch rows.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt": "da5b5767466fd3d308af1e051959cc93b50cda69c54ff501a6342dd0dcdc3393",
      "docs/plans/api-token-expiration/evidence/desktop/agent-default.png": "a354ad71f87b5a5f409dedebd8688755f61b65f19d04278922d0cf5e11058e41",
      "docs/plans/api-token-expiration/evidence/desktop/agent-list.png": "ba0c4590daf4758db374fec2ed5691990902e3b1852c37ab909ce4d8ba7e91d4",
      "docs/plans/api-token-expiration/evidence/desktop/preset.png": "b498155f21f7d8fbb6d4c969240860dcc38b97b7ea7ef8712f1faa222bb803d9",
      "docs/plans/api-token-expiration/evidence/desktop/unlimited.png": "6475fea63e54472c6b042e6e7082708b23343f78fb27766a7538f8d8d0b0ffc8",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt": "b152bf7458d37e245e7c3f7a8f9b80f917a4a5e7d5e983c61f02275d53010ad1",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt": "0350ca9e1909a98dba0dd853b1acd7ff1e460556de8dc40168717b50a0a57e66",
      "docs/plans/api-token-expiration/evidence/phone/agent-default.png": "f15c60edc0307a3ccfd206728d4a14a440caeac5028ec00ac87f8f5c20db3a98",
      "docs/plans/api-token-expiration/evidence/phone/agent-list.png": "b520cba190b71d327eccc712b6d4ccda50ebf0e0a9161f2daa2fb0810167310a",
      "docs/plans/api-token-expiration/evidence/phone/preset.png": "ed22a4fb204075f9425640c197bbc26c42ca2015f3a6763025ca79ea3257318d",
      "docs/plans/api-token-expiration/evidence/phone/unlimited.png": "ffda6035445f9dcfe7d1238133337293aa54da30a22682137e213edc3cb0bc8e"
    },
    "verdict": "pass",
    "review": {
      "desktop/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The external default clearly shows 30 days and estimated expiry before workspace and access choices.",
        "visual_verdict": "pass",
        "visual": "Field order is clear, the estimate sits under the select, and dialog actions remain visible."
      },
      "desktop/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting 7 days updates the visible estimate while preserving name and grants.",
        "visual_verdict": "pass",
        "visual": "The updated preset and estimate read clearly with no layout shift or clipping."
      },
      "desktop/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration shows Valid until revoked while management choices stay intact.",
        "visual_verdict": "pass",
        "visual": "The expiration state is prominent at the top, grants remain scannable, and actions stay fixed."
      },
      "desktop/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows saved No expiration metadata and the Revoke action.",
        "visual_verdict": "pass",
        "visual": "Row metadata wraps cleanly with workspace, grant and expiry information legible."
      },
      "phone/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer shows the 30-day default and estimated expiry with main fields visible and touch-sized actions.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer fit the viewport without horizontal overflow."
      },
      "phone/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The 7-day preset updates the estimate within the drawer while preserving the rest of the form.",
        "visual_verdict": "pass",
        "visual": "The preset and estimate are readable and contained with footer actions unchanged."
      },
      "phone/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration and Valid until revoked are visible near the top of the phone drawer.",
        "visual_verdict": "pass",
        "visual": "The no-expiration state is clear above workspace controls, with footer actions visible and contained."
      },
      "phone/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded phone list shows No expiration metadata with Revoke reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped metadata remains readable and the touch-sized Revoke action clears edge overflow."
      }
    },
    "resolution": "Resolved medium mobile finding: Expiration select options now apply phone/coarse 44px minimum height while keeping compact desktop density; mobile E2E measures all five option rows and selects Custom days by tap, and desktop E2E keeps 24-32px option density. Pre-fix mobile option height was 26.9px (RED); post-fix run passed. The external-management helper now keeps the single phone-unlimited capture of the actual No expiration choice without overwriting it from the scrolled grants view."
  },
  {
    "id": "issuance",
    "attempt": 3,
    "revision": "a238eeaed126+local-docs-fixup",
    "digest": "49f8d5d8ab106cfa7cb802712ca4c377b2a36cee355a204e61c918e73cbac174",
    "observed": "Both external grant shapes accepted optional ttl_hours: omitted/null saved the 720-hour default, 0 saved NULL, 1 and 8760 saved exact finite offsets, and negative, fractional, string, boolean, oversized, and over-max requests returned 400 without writes. Active credentials resolved, expired/revoked requests returned 401 with a Bearer challenge, and the auth service/HTTP plus backendapp boundary tests passed. The preserved attempt-1 proof remains in evidence/attempt-1; this attempt adds the mobile option-row correction proof. Post-review documentation clarification added and validated.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/issuance-checks.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/issuance-checks.txt": "57867edc677dddddf7202d973bc73e71170068ca8362f5f3f9736bdf20c082b5",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3"
    },
    "verdict": "pass",
    "resolution": "Resolved the CodeRabbit documentation finding: clarified that losing access to a selected workspace does not revoke the token, workspace discovery returns an empty list while access is unavailable, access can resume if the workspace returns, and revocation prevents later use. Docs-only correction; public-doc/spec validators and diff check reran. Optional variadic-signature and comment-width style nits retained without behavior change."
  },
  {
    "id": "personal",
    "attempt": 3,
    "revision": "a238eeaed126+local-docs-fixup",
    "digest": "49f8d5d8ab106cfa7cb802712ca4c377b2a36cee355a204e61c918e73cbac174",
    "observed": "Personal tokens defaulted to No expiration with Valid until revoked; invalid custom days showed accessible inline alert and disabled submit; 14 days sent ttl_hours=336. The injected first-submit 400 preserved the draft; retry saved a 336-hour expiry matching the one-time result and reloaded personal row. Reopen was clean and unlimited. Focused Vitest passed 42 tests and desktop auth (5 total) plus mobile-chrome (3 total) E2E passed. Mobile Expiration option rows all measured at least 44px and an actual tap selected Custom days; desktop option rows remained within 24-32px density. Post-review documentation clarification added and validated.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt": "da5b5767466fd3d308af1e051959cc93b50cda69c54ff501a6342dd0dcdc3393",
      "docs/plans/api-token-expiration/evidence/desktop/invalid.png": "04b207777fc91843689f63b8bf0216664bf3f747fee2dd76978bc48b9e01521a",
      "docs/plans/api-token-expiration/evidence/desktop/list.png": "fe14ff94c4bba1fecf0f34696fd6da1756936c2abed1fc98cff0ffd7846ef1b0",
      "docs/plans/api-token-expiration/evidence/desktop/personal.png": "5e84b6c94f87a999bc65053ced94c09e135b1b3ffd9ea550cc2db4c60c4f851d",
      "docs/plans/api-token-expiration/evidence/desktop/result.png": "a88fe5c398dedaa1a78ebf20e74f3e4a95d135c2dc1e68adf1cd000fe9ceb69b",
      "docs/plans/api-token-expiration/evidence/desktop/retry.png": "3a14a9619e60c265d93e706d6e527b80e64495a707dcd3b669f655a83fb75355",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt": "b152bf7458d37e245e7c3f7a8f9b80f917a4a5e7d5e983c61f02275d53010ad1",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt": "0350ca9e1909a98dba0dd853b1acd7ff1e460556de8dc40168717b50a0a57e66",
      "docs/plans/api-token-expiration/evidence/phone/invalid.png": "02e5eea32309ab273e1827be3ec71e75c967a1aec174548338a02146d098241b",
      "docs/plans/api-token-expiration/evidence/phone/list.png": "4d6a464f2ece8efa9b7f12993534f8ac77818e5e149b7525ba4e20fe860687b6",
      "docs/plans/api-token-expiration/evidence/phone/personal.png": "0446f1df8a4c79dfb1daf6599c6f5fa98f8101e0bf723cfb8e78bd1727779065",
      "docs/plans/api-token-expiration/evidence/phone/result.png": "16a4f6722e7dae6df5d248653593a1e073c217db937f51842214a12853dae739",
      "docs/plans/api-token-expiration/evidence/phone/retry.png": "2f321f29ad849dc6aa8093195bcb7b087f0c271b8f3f6b48e76e3f665eb26c42",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3"
    },
    "verdict": "pass",
    "review": {
      "desktop/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Type, name and expiration are in the expected order with the personal No expiration default and a clear primary action.",
        "visual_verdict": "pass",
        "visual": "Fields align cleanly in the compact dialog, helper text is readable, and actions fit without clipping."
      },
      "desktop/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The custom-days error appears under the invalid field and disables the primary action.",
        "visual_verdict": "pass",
        "visual": "The invalid outline, error text and muted disabled button make the failure clear without moving the actions."
      },
      "desktop/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft visible and the retry action immediately available.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the actions, fields remain aligned, and the estimate stays readable."
      },
      "desktop/result": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The one-time result shows the saved expiry before the copy control and Done remains the obvious close action.",
        "visual_verdict": "pass",
        "visual": "The raw token is masked, the expiry line and copy button are clear, and backdrop metadata stays readable."
      },
      "desktop/list": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry beside existing token metadata with no extra steps.",
        "visual_verdict": "pass",
        "visual": "Expiration wraps cleanly with created and last-used metadata and Revoke remains reachable."
      },
      "phone/personal": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/personal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer keeps Type, Name, Expiration, helper text and both actions visible with touch-sized footer controls.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer are clearly grouped with no horizontal overflow."
      },
      "phone/invalid": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "Inline validation blocks creation and keeps the field reachable inside the drawer.",
        "visual_verdict": "pass",
        "visual": "The error text and disabled primary action remain contained above the footer."
      },
      "phone/retry": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected submission keeps the draft and retry action reachable in the drawer.",
        "visual_verdict": "pass",
        "visual": "The request error sits above the footer without clipping and the estimate remains legible."
      },
      "phone/result": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The result shows the saved expiry and Copy and Done remain obvious touch actions.",
        "visual_verdict": "pass",
        "visual": "The masked token field, expiry metadata and footer actions fit the phone drawer without overflow."
      },
      "phone/list": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows the saved expiry with Revoke reachable on phone.",
        "visual_verdict": "pass",
        "visual": "Metadata wraps cleanly and touch target spacing is retained."
      }
    },
    "resolution": "Resolved the CodeRabbit documentation finding: clarified that losing access to a selected workspace does not revoke the token, workspace discovery returns an empty list while access is unavailable, access can resume if the workspace returns, and revocation prevents later use. Docs-only correction; public-doc/spec validators and diff check reran. Optional variadic-signature and comment-width style nits retained without behavior change."
  },
  {
    "id": "external",
    "attempt": 3,
    "revision": "a238eeaed126+local-docs-fixup",
    "digest": "49f8d5d8ab106cfa7cb802712ca4c377b2a36cee355a204e61c918e73cbac174",
    "observed": "Switching personal to external showed the 30-day default; a 7-day scoped token saved 168 hours with matching result and reloaded list metadata. An explicit No expiration management token saved NULL expiry, worked through the external API until revocation, and returned 401 after revoke. Desktop auth (5 total) and mobile-chrome (3 total) E2E passed with redacted captures of defaults, presets, unlimited and reloaded lists. The phone-unlimited proof preserves the actual No expiration selection in a single capture; shared Expiration options use the 44px touch rows. Post-review documentation clarification added and validated.",
    "evidence": [
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt",
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt"
    ],
    "sha256": {
      "docs/plans/api-token-expiration/evidence/desktop-e2e.txt": "da5b5767466fd3d308af1e051959cc93b50cda69c54ff501a6342dd0dcdc3393",
      "docs/plans/api-token-expiration/evidence/desktop/agent-default.png": "a354ad71f87b5a5f409dedebd8688755f61b65f19d04278922d0cf5e11058e41",
      "docs/plans/api-token-expiration/evidence/desktop/agent-list.png": "ba0c4590daf4758db374fec2ed5691990902e3b1852c37ab909ce4d8ba7e91d4",
      "docs/plans/api-token-expiration/evidence/desktop/preset.png": "b498155f21f7d8fbb6d4c969240860dcc38b97b7ea7ef8712f1faa222bb803d9",
      "docs/plans/api-token-expiration/evidence/desktop/unlimited.png": "6475fea63e54472c6b042e6e7082708b23343f78fb27766a7538f8d8d0b0ffc8",
      "docs/plans/api-token-expiration/evidence/docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3",
      "docs/plans/api-token-expiration/evidence/frontend-checks.txt": "b152bf7458d37e245e7c3f7a8f9b80f917a4a5e7d5e983c61f02275d53010ad1",
      "docs/plans/api-token-expiration/evidence/mobile-e2e.txt": "0350ca9e1909a98dba0dd853b1acd7ff1e460556de8dc40168717b50a0a57e66",
      "docs/plans/api-token-expiration/evidence/phone/agent-default.png": "f15c60edc0307a3ccfd206728d4a14a440caeac5028ec00ac87f8f5c20db3a98",
      "docs/plans/api-token-expiration/evidence/phone/agent-list.png": "b520cba190b71d327eccc712b6d4ccda50ebf0e0a9161f2daa2fb0810167310a",
      "docs/plans/api-token-expiration/evidence/phone/preset.png": "ed22a4fb204075f9425640c197bbc26c42ca2015f3a6763025ca79ea3257318d",
      "docs/plans/api-token-expiration/evidence/phone/unlimited.png": "ffda6035445f9dcfe7d1238133337293aa54da30a22682137e213edc3cb0bc8e",
      "docs/plans/api-token-expiration/evidence/attempt-3-docs-checks.txt": "5ade125b0986bb108dcb7bfa133247b01fa2ba536a230686c6d3ffba543bb6d3"
    },
    "verdict": "pass",
    "review": {
      "desktop/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The external default clearly shows 30 days and estimated expiry before workspace and access choices.",
        "visual_verdict": "pass",
        "visual": "Field order is clear, the estimate sits under the select, and dialog actions remain visible."
      },
      "desktop/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting 7 days updates the visible estimate while preserving name and grants.",
        "visual_verdict": "pass",
        "visual": "The updated preset and estimate read clearly with no layout shift or clipping."
      },
      "desktop/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration shows Valid until revoked while management choices stay intact.",
        "visual_verdict": "pass",
        "visual": "The expiration state is prominent at the top, grants remain scannable, and actions stay fixed."
      },
      "desktop/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/desktop/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded list shows saved No expiration metadata and the Revoke action.",
        "visual_verdict": "pass",
        "visual": "Row metadata wraps cleanly with workspace, grant and expiry information legible."
      },
      "phone/agent-default": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/agent-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer shows the 30-day default and estimated expiry with main fields visible and touch-sized actions.",
        "visual_verdict": "pass",
        "visual": "Header, fields and footer fit the viewport without horizontal overflow."
      },
      "phone/preset": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/preset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The 7-day preset updates the estimate within the drawer while preserving the rest of the form.",
        "visual_verdict": "pass",
        "visual": "The preset and estimate are readable and contained with footer actions unchanged."
      },
      "phone/unlimited": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/unlimited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Explicit No expiration and Valid until revoked are visible near the top of the phone drawer.",
        "visual_verdict": "pass",
        "visual": "The no-expiration state is clear above workspace controls, with footer actions visible and contained."
      },
      "phone/agent-list": {
        "capture": "docs/plans/api-token-expiration/evidence/phone/agent-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reloaded phone list shows No expiration metadata with Revoke reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped metadata remains readable and the touch-sized Revoke action clears edge overflow."
      }
    },
    "resolution": "Resolved the CodeRabbit documentation finding: clarified that losing access to a selected workspace does not revoke the token, workspace discovery returns an empty list while access is unavailable, access can resume if the workspace returns, and revocation prevents later use. Docs-only correction; public-doc/spec validators and diff check reran. Optional variadic-signature and comment-width style nits retained without behavior change."
  }
]
```
