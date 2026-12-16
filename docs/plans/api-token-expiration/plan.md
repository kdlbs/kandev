---
created: 2026-12-15
status: complete
requirements:
  - REQ-AUTH-AUTH-001
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001
system_design:
  - ../../specs/auth/system-design/personal-access-token-creation.md
  - ../../specs/integrations/system-design/external-agent-access.md
  - ../../specs/integrations/system-design/external-management.md
legacy_specs: []
---

# Implementation Plan: API token expiration

## Overview

Deliver one vertical change. Verify server defaults first, then connect the
picker and verify persisted outcomes across both layouts.

## Scope

### In scope

Personal and external account creation, result, list, localizations and public documentation.

### Out of scope

Editing existing tokens, rotation, session expiry and organization policy.

## Technical approach

Extend mintExternalAgentTokenRequest in handlers_admin.go and both issuance
paths in service_external_tokens.go with optional ttl_hours. Reuse nullable
ExpiresAt and the existing personal endpoint. Extend auth-api.ts and the
api-tokens.tsx dialog state. Replace fixed copy in api-tokens-external-fields.tsx
and share saved lifetime formatting with api-tokens-rows.tsx. No schema change.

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

## Tests

- AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8 in external_agent_tokens_test.go and service_external_tokens_test.go, TestExternalTokenExpiration.
- AC-AUTH-AUTH-001.18, AC-AUTH-AUTH-001.19 in api-tokens.test.tsx and api-tokens-external.test.tsx, "validates and resets expiration". Check preset mapping, keyboard correction, failed submit and dismissal.

## E2E tests

Use auth and mobile-chrome with the mobile- prefixed counterparts.
api-token-repeat.spec.ts covers AC-AUTH-AUTH-001.18 and AC-AUTH-AUTH-001.19.
external-agent-access.spec.ts and external-management.spec.ts cover AC-AUTH-AUTH-001.18, AC-AUTH-AUTH-001.19, AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2 and AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8.

## Work orders

- [x] [Task 01: Configure token expiration](task-01-expiration.md)

## Verification results

Completed through attempt 2 of the [work order Results](task-01-expiration.md#results). External issuance accepts optional `ttl_hours` (omitted/null defaults to 720 hours, explicit `0` means no expiration, finite values must be 1..8760 whole hours) on both single-workspace and extended grants, with HTTP 400 validation before writes. The shared create dialog defaults personal tokens to No expiration and external tokens to 30 days, supports 7/30/90-day presets, custom 1..365 whole days, and No expiration, renders validated inline feedback and local expiry estimates, shows saved expiration or No expiration in the one-time result and list rows, and resets on type change, close, and reopen. Its five Expiration options use phone/coarse 44px minimum rows while keeping compact desktop density; mobile E2E measures all five option heights and taps the selection. Public docs, all account locales, and the portable external API reference were updated.

Attempt 1 proof is preserved under `docs/plans/api-token-expiration/evidence/attempt-1/`. Current attempt 2 proof is retained separately for desktop and phone under `docs/plans/api-token-expiration/evidence/desktop/` and `evidence/phone/`, with command logs in `evidence/`; the single phone-unlimited capture preserves the actual No expiration selection. The desktop verification command uses the owning `auth` project because `chromium` excludes `tests/auth/` specs.

Checks passed after the final edits: `go test -trimpath -tags fts5 -count=1 ./internal/auth/...`; backendapp `TestExternalAgentAPI(CreateReplayAndRevoke|TokenExpirationBoundary)`; focused Vitest (`api-tokens.test.tsx`, `api-tokens-external.test.tsx`, `api-tokens-expiration.test.ts`) 42 tests; desktop auth E2E 5 tests and mobile-chrome E2E 3 tests with `CAPTURE_PR_ASSETS=true`; web lint, typecheck, i18n check and E2E sleep ratchet; Go changed-file lint; public-doc and specification validators; `git diff --check`. The implementation handoff validates with `python3 scripts/plan.py handoff docs/plans/api-token-expiration --phase implement --base origin/main --json`.

## Risks

The highest risk is silently issuing an unlimited agent credential. Switch from personal and submit the agent default, then assert a 720-hour lifetime in the saved record. Compare with explicit zero. Capture only redacted metadata and mask the one-time value.
