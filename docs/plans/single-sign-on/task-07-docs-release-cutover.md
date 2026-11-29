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
  - AC-AUTH-SINGLE-SIGN-ON-006.7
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
  - Password recovery with `KANDEV_AUTH_LOCAL_LOGIN` and the offline command;
    canonical HTTPS origin and safe removal of an in-use provider.
  - The Authentik `email_verified` mapping.
  - Forced one-time browser re-login; PATs and first-run completion remain.
  - Trust migration for legacy flag overrides, installed bytes and sources.
  - Quiesce old writers, verify backup restore, and require restoration of
    pre-upgrade DB and plugin state before any binary downgrade. Contrast
    this with a rollback of a failed migration transaction.
- Updates to `docs/public/plugins-manifest.md` and `plugins-authoring.md` for
  `callback` and assertion v2.
- Replace stale external-login claims in the plugin design and every SSO
  sentence in `docs/specs/auth/requirements/auth.md` that describes future
  provider support, migration assumptions, or v1 limits. Link the SSO specs.
- An amendment note in ADR 0050.
- The first `kandev-plugin-oidc` release and its curated registry entry.
- Promoting the requirement and design statuses after verification.

## Out of scope

- Changes to production code. Own the installed-artifact smoke test.

## Acceptance

- Before publication, complete sign-in and verify callback URI and label
  on a stamped v2 host using the candidate archive. The stamped pre-v2 host
  must reject it with the version-gate reason and never activate it.
- Smoke that same candidate against a dedicated Authentik application before
  any public release or registry entry. Record archive SHA-256, both host
  SHAs/stamps and outcome on #5570. Publish only those verified bytes.

## Verification

```bash
set -e -o pipefail
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
: "${OIDC_ARCHIVE:?Absolute path to the verified official plugin archive}"
: "${V2_KANDEV:?Absolute path to the stamped v2 host executable}"
: "${PRE_V2_KANDEV:?Absolute path to a stamped pre-v2 Kandev executable}"
export OIDC_ARCHIVE V2_KANDEV PRE_V2_KANDEV
: "${TMPDIR:?Set TMPDIR to the verified cache-drive temp directory}"
sha256sum "$OIDC_ARCHIVE" "$V2_KANDEV" "$PRE_V2_KANDEV"
for host in "$V2_KANDEV" "$PRE_V2_KANDEV"; do
  "$host" --version --json | jq -e 'select(
    (.version | test("^[0-9]+\\.[0-9]+\\.[0-9]+$")) and
    (.commit | test("^[0-9a-f]{7,40}$")) and
    (.build_time | type == "string" and length > 0 and . != "unknown"))'
done
(cd apps && pnpm install --frozen-lockfile)
report=$(mktemp "$TMPDIR/sso-official.XXXXXX.json")
trap 'rm -f "$report"' EXIT
export KANDEV_E2E_SSO_OFFICIAL_PACKAGE=1 PLAYWRIGHT_JSON_OUTPUT_FILE="$report"
(cd apps/web && pnpm e2e:run --host --project sso-official-package -- --reporter=json)
jq -e '
  [.suites[] | .. | objects | select(has("tests")) |
    .title as $title | .tests[] |
    {title: $title, status, expectedStatus, final: .results[-1].status}] as $cases |
  ($cases | length == 2 and all(.[]; .status == "expected" and
    .expectedStatus == "passed" and .final == "passed"))
  and ((["stamped v2 sign-in","stamped pre-v2 rejection"] - [$cases[].title]) | length == 0)
' "$report"
git diff --check -- docs
```

## Files likely touched

- `docs/public/{authentication,plugins-manifest,plugins-authoring}.md`
- `docs/specs/auth/requirements/auth.md` and
  `docs/specs/plugins/system-design/plugins-01.md`
- `docs/decisions/0050-plugin-external-auth-capability.md`
- `apps/web/e2e/tests/auth/sso-official-package.spec.ts` gives the artifact
  tests explicit titles as above, compares both versions to the archive's
  declared minimum, and asserts the supplied binaries/bytes actually ran.
  No fallback to default fixtures or skip for missing inputs. Exclude it
  from stock projects; add the `sso-official-package` project only when
  explicitly enabled before discovery. Link the same digest to the manual
  Authentik evidence before publishing.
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
