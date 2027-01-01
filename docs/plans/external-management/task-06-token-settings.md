---
id: external-management-06
title: Account token settings
status: done
wave: 3
depends_on:
  - external-management-01
  - external-management-02
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.4
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.5
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.1
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Account token settings

## Summary

Make the existing API Tokens settings flow issue and display management
grants. Prove the same affordances and an external outcome on desktop
and phone.

## In scope

- Add workspace reach, selected-workspace picker, and editable management
  grants to the external token form. Start Configure agent execution and
  Permanent deletion unchecked. Identify installation-wide profile
  authority and explain host execution and permanent deletion when the
  corresponding option is available. Show issued scope, grants, expiry,
  and current ability to manage on the token row.
- Reuse the desktop dialog, phone inset drawer, one-time copy, focus return,
  expiry, and revoke paths. Keep one scroll body with the phone actions in
  the safe-area footer.
- Add desktop and phone scenarios against an auth-enabled backend. Use a
  separate HTTP client with the token issued from the form.

## Out of scope

- A new settings page or a client-specific sign-in option.
- Changes to the personal token creation contract.

## Acceptance

1. A user can choose the workspace reach and allowed actions, issue and
   copy once, then inspect and revoke the token. Preserve form state on a
   recoverable failure. Show Read-only access if all mutation permissions
   are lost and read access remains. Keep hidden workspace names out of
   the list.
2. The desktop and phone flows retain parity. A phone user can reach all
   controls and footer actions by touch, and the same draft and result
   state drives both forms.
3. A token issued in the UI manages an authorized external resource and
   fails on a disallowed resource or after revocation.

## ASCII UI preview

See the [complete preview](plan.md#ascii-ui-preview). UI-01 and UI-02 cover
`AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1`, `.2`, `.4`, and `.5`.

**UI-01. Issue a management token.** The desktop dialog groups name,
workspace reach, and access above the action row. The phone inset drawer
uses the same order in one internal scroll body.

```text
 Desktop
 [External agent v] [Name       ]
 Workspace [ All workspaces I can access v ]
 Access    [ Manage Kandev v ]
 [x] Tasks [x] Sessions and questions
 [x] Workspaces and workflows [x] Agent profiles
 [ ] Configure agent execution  [ ] Permanent deletion
                              [Cancel] [Create]

 Phone
 [External agent v]
 [Name            ]
 [Workspace access v]
 [Manage Kandev v ]
 [x] Tasks
 [x] Sessions and questions
 [x] Workspaces and workflows
 [x] Agent profiles
 [ ] Configure agent execution
 [ ] Permanent deletion
 ----------------------------
 [Cancel]            [Create]
```

**UI-02. Copy and manage an issued token.** Both surfaces show the
one-time result with Copy and Done, then a token row with wrap-friendly
scope and expiry and a visible Revoke. Replace the reach notice with a
selection list in selected mode. Keep errors in the same form state
and keep all secrets cleared after the result closes. Show the opt-in
effects before Create. Use the existing issuance and revocation path
for issuing a replacement token.

## Verification

Use the existing API Tokens drawer pattern for the temporary action.
Keep desktop controls at normal settings density and use a nominal 48 px
phone primary action to verify at least 44 px of measured height. Check
the narrow fine-pointer case, keyboard focus, overflow, and fixed footer
containment. Cover an empty selection and a failed mint without clearing
the draft. Verify that both sensitive actions are unchecked by default,
the chosen opt-ins are sent with the mint, and the token list can show
the current read-only state. Exercise archive and restore with the issued
token through the task API.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/account/api-tokens-external.test.tsx components/settings/account/api-tokens.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project auth tests/auth/external-management.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/auth/mobile-external-management.spec.ts)
```

Record Playwright discovery and actual outcomes for both projects. Use
the managed runner builds so the backend and client share the edited
token and operation contract.

## Files likely touched

- `apps/web/components/settings/account/api-tokens.tsx`,
  `api-tokens-rows.tsx`, and their focused tests.
- `apps/web/lib/api/domains/auth-api.ts` and existing workspace selectors.
- `apps/web/src/locales/*/account.json`
- `apps/web/e2e/tests/auth/external-management.spec.ts` and
  `mobile-external-management.spec.ts`

## Dependencies and risks

Requires the extended mint/list API from 01 and the task routes from 02.
The account-to-HTTP E2E uses the archive and restore operations from 02.
A transient mint error must leave the entered grant choices available
for retry.

## Parallelism

Parallel-safe with work orders 03–05 after 01 and 02. The UI consumes the
typed mint/list payload and task contract from those first two work orders.
The remaining backend work orders own OpenAPI and generated files.

## Inputs

- [Account settings design](../../specs/integrations/system-design/external-management.md#account-settings)
- [Original token onboarding](../external-agent-access/task-03-onboarding-and-skill.md)
- Existing account token result, drawer, and mobile picker components.

## Results

All 20 account token component tests passed, including first-workspace
issuance for a member. Web type checks, lint, and localization passed.
The managed `auth` project passed all three external-token
tests, including desktop keyboard focus and the narrow drawer. The managed
`mobile-chrome` project passed both external-token tests. The browser runs
verified issued reach, archive and restore, and revocation. Captures of the
desktop, narrow desktop, and phone forms were reviewed before publication.

The workspace-owner browser scenario covers the permission-aware preset,
visible issuance errors, a pending creation, and retry after a failed
revocation. The revoked token fails on the external API.
