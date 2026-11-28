---
id: "07-docs-release-cutover"
title: "Documentation, release, and cutover"
status: pending
wave: 6
depends_on:
  - "02-provider-sign-in-policy"
  - "03-local-login-restriction"
  - "04-identity-linking"
  - "05-setup-bootstrap"
  - "06-official-oidc-plugin"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-006
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-006.6
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 07: Documentation, release, and cutover

## Summary

Publish the IdP guides and release the official plugin. Replace stale SSO
statements so that the new requirements are the only authoritative source.

## In scope

- An SSO section in `docs/public/authentication.md`:
  - Preparing SSO while auth is disabled.
  - Guides for Authentik, Keycloak, Entra ID, Okta, and Google.
  - Admin rules.
  - Recovery with `KANDEV_AUTH_LOCAL_LOGIN`.
  - The Authentik `email_verified` mapping.
- Updates to `docs/public/plugins-manifest.md` and `plugins-authoring.md` for
  `callback` and assertion v2.
- Replacing the SSO paragraph in `docs/specs/plugins/system-design/plugins-01.md`
  and the SSO limit in `docs/specs/auth/requirements/auth.md` (lines 200-206)
  with links.
- An amendment note in ADR 0050.
- The first `kandev-plugin-oidc` release and its curated registry entry.
- Promoting the requirement and design statuses after verification.

## Out of scope

- Code changes.

## Acceptance

- A manual sign-in with the released plugin against a real Authentik instance
  succeeds, and the result is posted on #5570.
- The spec validators pass, and no document still claims that first-admin SSO
  or a published provider is missing.

## Verification

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check -- docs
```

## Files likely touched

- `docs/public/{authentication,plugins-manifest,plugins-authoring}.md`
- `docs/specs/auth/requirements/auth.md` and
  `docs/specs/plugins/system-design/plugins-01.md`
- `docs/decisions/0050-plugin-external-auth-capability.md`
- The curated plugin registry entry, following the current marketplace process

## Dependencies

Tasks 02 through 06.

## Risks

- The `email_verified` default in Authentik is [INFERENCE]. Confirm it during
  the manual run.

## Parallelism

`sequential`

## Inputs

- `docs/public/README.md` and `/docs-maintainer`.

## Results

Pending.
