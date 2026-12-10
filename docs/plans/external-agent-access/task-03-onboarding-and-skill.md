---
id: external-agent-access-03
title: External agent onboarding and skill
status: done
wave: 3
depends_on:
  - external-agent-access-02
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.6
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.7
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.1
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.3
system_design:
  - ../../specs/integrations/system-design/external-agent-access.md
---

# External agent onboarding and skill

## Scope

Add the external token choice to Account settings. Publish the compatible
skill, OpenAPI file, and a deployment guide with a Cloudflare Tunnel example.
Use the prepared GitHub tag checkout to package the Stable ZIP and schema in
`verify-release-assets`. Add their download links in `publish-release`.
The guide gives npm Nightly users raw file URLs based on their build commit.
Work order 04 adds the CLI path to the skill. [Release distribution](../../specs/integrations/system-design/external-agent-access.md#release-distribution)

## Acceptance

1. A user can mint, copy, and revoke an external token from desktop and phone.
   The form explains the automation effect and the list shows validity.
   Direct visits to API Tokens use the correct disabled and setup states.
2. The skill demonstrates discovery, submission, and retry. The Stable ZIP,
   standalone YAML, and Nightly source links resolve to the matching release
   files. The staged schema and the ZIP's schema match byte for byte.
3. The guide begins with authentication setup. It covers the API prefix,
   Service Auth, rate limits, and rotation.

## ASCII UI preview

**UI-01** opens from Account > API Tokens. The form starts at Read only.
This view shows the notice after the user selects Submit tasks.

```text
+---------------------------------------------+
| Create API token                            |
| Type        [ External agent             v ]|
| Name        [ Dot                          ]|
| Workspace   [ Homelab                   v ]|
| Access      [ Submit tasks              v ]|
| Submitted tasks can trigger automation.    |
| Expires in 30 days                          |
|                         [Cancel] [Create]   |
+---------------------------------------------+
```

Use an inset drawer on phone with a single scroll body and a safe-area action
footer. Copy and Done replace the form actions after creation.

```text
 +---------------------------+
 | Create API token          |
 | Type                      |
 | [ External agent       v ]|
 | Name                      |
 | [ Dot                    ]|
 | Workspace                 |
 | [ Homelab             v  ]|
 | Access                    |
 | [ Submit tasks        v  ]|
 | Submitted tasks can       |
 | trigger automation.       |
 | Expires in 30 days        |
 |---------------------------|
 | [Cancel]         [Create] |
 +---------------------------+
```

Use shared form state and accessible labels. Align with the existing token
result interaction and preserve focus return. [Full preview](plan.md#ascii-ui-preview)

**UI-02** appears for a direct visit when authentication is disabled. The
setup wizard takes over while the instance is in setup mode.

```text
API Tokens
Enable Authentication & users to create API tokens.
[ Open Feature Toggles ]
```

In the enabled list, show the selected workspace and granted access alongside
the expiration date. Keep the Revoke action for Expired and Workspace
unavailable rows within the phone viewport.

## Files and dependencies

- `apps/web/components/settings/account/api-tokens.tsx` and adjacent focused tests.
- `apps/web/src/settings-routes.tsx` for direct-route auth states.
- `apps/web/lib/api/domains/auth-api.ts` and `apps/web/src/locales/*/account.json`.
- `apps/web/e2e/tests/auth/external-agent-access.spec.ts` and
  `apps/web/e2e/tests/auth/mobile-external-agent-access.spec.ts`.
- `skills/kandev-external/SKILL.md` and `skills/kandev-external/references/api.md`.
- `docs/public/{external-agent-access.md,authentication.md,release-process.md,meta.json}`.
- `.github/workflows/release.yml` and `.github/scripts/release-workflow-contract_test.py`.
- `scripts/release/external-agent-assets.sh` and its staged-asset tests.

Work order 02 supplies the supported API. Check the published API examples
against that contract. Keep the release's skill and guide links version aligned.
Use a workspace with tasks on the test fixture. Avoid including real tokens
or production URLs in artifacts.

## Verification

The desktop test selects a workspace and Submit tasks. A separate HTTP client
uses the token to discover, create, and read a task. It gets 401 after
revocation. The phone test runs the same flow through the drawer, measures
the primary touch target, and checks for horizontal overflow. Both confirm
that a closed result loses the raw token and submission levels show the
automation notice. Check the expiration date, a revocable unavailable
workspace record, the disabled route prompt, and the setup wizard.

Stage from a fixture of the selected release source. Verify the archive layout,
checksums, and byte equality of the ZIP and standalone schemas. Verify both
asset names and tag-specific links in the Stable publication path. Cover
older tags and immutable backfill verification. Confirm the Nightly examples
use the build commit for all source files.

```bash
(cd apps/web && pnpm exec vitest run components/settings/account/api-tokens.test.tsx lib/api/domains/auth-api.test.ts)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project auth tests/auth/external-agent-access.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/auth/mobile-external-agent-access.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
bash scripts/release/external-agent-assets.test.sh
python3 .github/scripts/release-workflow-contract_test.py
```

The isolated HTTP flow validates the API and skill operations. Exercise the
guide's path restriction against a disposable reverse proxy. Report a live
Cloudflare or provider test only when the corresponding environment is available.

## Results

Implemented the external token flow in API Tokens, including workspace and
access selection, the automation notice, mobile-safe token rows, and the
authentication-disabled prompt. Added the portable skill, public guide,
release staging script, release workflow upload and immutable verification,
and the matching contract tests.

Evidence:

- `pnpm exec vitest run components/settings/account/api-tokens.test.tsx components/settings/account/api-tokens-external.test.tsx`
- `pnpm run i18n:check`
- `node --test scripts/validate-public-docs.test.mjs`
- `node scripts/validate-public-docs.mjs`
- `bash scripts/release/external-agent-assets.test.sh`
- `python3 .github/scripts/release-workflow-contract_test.py`

Desktop and phone Playwright specs were added for a real token discovery,
create, replay, and revoke flow. They were not executed in this environment
because the E2E backend and Vite build artifacts were not prepared. Hosted
agent and live Cloudflare validation also remain deployment checks.


Review follow-up: the phone flow now uses the shared inset Drawer with a
safe-area action footer and an accessible Copy action. Release notes append
the external links after the verified asset download, immutable reuse uses the
trusted publication helper, and runtime archive verification excludes the
skill ZIP. Upgrade fixtures assert both new auth token columns and retain a
scoped token through same-database replay.
