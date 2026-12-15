---
id: "02-operator-actions"
title: "Prevent operator self-lockout"
status: implemented
wave: 2
depends_on: ["01-flag-dependency"]
plan: "plan.md"
requirements:
  - REQ-AUTH-ORG-GUARDS-001
acceptance_criteria:
  - AC-AUTH-ORG-GUARDS-001.3
system_design:
  - ../../specs/auth/system-design/organization-access-guards.md
---

# Prevent operator self-lockout

## Summary

Reject destructive self-actions before any mutation. Explain disabled actions
in both organization layouts.

## In scope

Use authenticated organization identity. Cover combined patches, deletion,
stale UI, all locales and the second organization's full lifecycle.

## Out of scope

Restoring access to previously suspended accounts.

## Acceptance

- Self-suspension and deletion return 409 without changing identity, name or session.
- Desktop and mobile show the reason. Other organizations can still be managed.

## ASCII UI preview

    Your organization    Active
    [Suspend disabled] [Delete disabled]
    You can't suspend or delete your own organization.

## Verification

From the repository root, install web dependencies once, add the desktop case, extend mobile coverage and run

    make install-web
    (cd apps/backend && go test -trimpath -tags fts5 ./internal/org ./internal/auth/...)
    pnpm --dir apps/web e2e:run --host --project auth tests/auth/organizations.spec.ts
    pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-organizations-layout.spec.ts

## Files likely touched

- apps/backend/internal/org/controller.go
- apps/web/components/settings/system/organizations/organizations-page.tsx
- apps/web/e2e/tests/auth/mobile-organizations-layout.spec.ts

## Dependencies

Task 01 establishes valid startup for the test matrix.

## Risks

Default organization and current organization can differ. Keep existing
permission checks and default deletion rules.

## Results

Implemented on 2026-12-15.

- The controller rejects self-suspension, self-deletion and combined rename-and-suspend before any write with HTTP 409, `error_code: organization_self_action_forbidden`, and the refused action type.
- Rejected actions leave the organization name, status, accounts and sessions intact; standalone rename and the second organization's lifecycle remain available.
- Organizations disables suspend and delete on the operator's own row, shows a localized reason in desktop and phone layouts, and refreshes current state when a stale request still receives the conflict.
- Only the action type is logged; no credentials or account details are recorded.

Verification passed:

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/org ./internal/auth/...)`
- `(cd apps/web && pnpm e2e:run --host --project auth tests/auth/organizations.spec.ts)`
- `(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-organizations-layout.spec.ts)`
