---
id: "03-copilot-app-grant"
title: "Resolve and rotate a protected Copilot App grant"
status: completed
wave: 2
depends_on:
  - "01-refresh-coordinator"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 03. Resolve and rotate a protected Copilot App grant

## Summary

Give the backend one protected source for a separately authorized Copilot
App user-to-server grant. Resolve it by the explicit binding and rotate it
through Task 01's coordinator. Ordinary GitHub personal credentials stay
behind their existing purpose boundary.

## In scope

- Add a narrow authenticated import and revoke to the GitHub backend
  controller. Proposed routes are `POST /api/v1/github/copilot/grants` and
  `DELETE /api/v1/github/copilot/grants/:id`. Reuse the installation-operator
  and workspace authorization policies and bind the grant to the consenting
  caller in that workspace. Accept a separately issued GitHub.com App user
  grant from the operator, with App OAuth client credentials, access and
  refresh expiries, and the token pair. Use the existing synthetic
  single-user operator only when auth is explicitly disabled.
- Verify the issuer, App client and user association before accepting the
  grant, using the configured GitHub origin and the App's token verification
  endpoint. Decode only the allowed identity and expiry fields from the
  response. Check the required expiring user-token shape. The operator
  supplies a Copilot-authorized App independent of a Kandev GitHub integration
  registration. Reject known integration clients and installation tokens.
  [GitHub token check](https://docs.github.com/en/rest/apps/oauth-applications#check-a-token).
- Store one encrypted bundle per verified issuer, App client and GitHub
  account in a protected `github:copilot:` namespace. Tie that binding to the
  admitted workspace and Kandev account and reject attempts to alias it to a
  second owner. Return an opaque reference only. Reimport of the same
  authorized connection replaces the pair at the same reference. Use the
  existing secret table and protect the record from generic reveal, profile
  environment expansion, and secret transfers. Clean up the record with its
  workspace and account.
- The internal resolver accepts an authorized actor, workspace, binding, and
  purpose. Recheck against the live grant before releasing an access token.
  Share one flight per canonical record, read the current revision inside it,
  reuse the valid token until expiry or a proven rejection of its issued
  revision, and commit both rotated values and expiries together. Use
  on-demand refresh. Serialize the short compare-and-write step with import
  and revoke. A stale process can request a token after its old revision was
  rejected. If rotation already advanced the revision, return the newer
  token without a second exchange. Map missing, revoked or unusable grants
  to safe authentication-required evidence. Keep transport and store
  failures retryable.

## Out of scope

- Automatic conversion of `My GitHub`, Git install-token or copied
  `COPILOT_GITHUB_TOKEN` credentials into grants. Public raw-token reads,
  provider acquisition UI and a new OAuth callback flow are outside this order.

## Acceptance

1. An authorized import creates one encrypted, purpose-specific binding.
   The owning actor can resolve it for Copilot. Wrong actors and workspaces,
   ordinary GitHub connection tokens, unauthorized callers and generic
   reveal paths cannot release the grant.
2. `TestCopilotAppGrantRotation` proves one exchange for simultaneous
   applicants and one access value from the committed pair. Revocation or
   reimport prevents late publication. An ambiguous exchange or failed
   write never emits a candidate token or raw provider diagnostic.
3. A repository reopen resolves the current committed grant with its
   original scope. APIs and logs expose only safe metadata and errors.

## Verification

Exercise the real handler, encrypted secret store and resolver against a
local fake rotating issuer. Add `TestCopilotAppGrantAuthorization` and
`TestCopilotAppGrantRotation` in `internal/github`. Reuse the existing
protected-ID tests in `internal/secrets`. Use a fixture-only HTTP transport
to exercise negative token identity and missing consent without sending
secrets to an external service.

The local grant and mock ACP tests in Tasks 03–05 are the PR's acceptance
evidence. The environment has no dedicated Copilot GitHub App account.
Live external CLI qualification belongs to the separate real-CLI work.
`CopilotACP`'s `StateSpec.Qualified` stays false until live vendor evidence
supports durable-state eligibility.

```bash
(cd apps/backend && go test -trimpath -race ./internal/github ./internal/secrets ./internal/backendapp -count=1)
```

## Files likely touched

- `apps/backend/internal/github/{controller,oauth_flow}.go`
- `apps/backend/internal/github/{copilot_grant,controller_copilot_grant,copilot_grant_test}.go` (new)
- `apps/backend/internal/secrets/` only where needed for protected record lifecycle
- `docs/specs/executors/system-design/remote-agent-credentials.md` during implementation
- `docs/public/executors.md` only in the dedicated **Copilot App Grant**
  subsection under **Remote Credentials** for import and revocation guidance

## Dependencies

[Task 01](task-01-refresh-coordinator.md).

## Risks

GitHub grants can have repository permissions as well as inference access.
Verify the dedicated App's approved scopes and the holder's authority.
The access token is visible to the selected Copilot process for its lifetime.
Record actual Copilot acceptance of the separately issued grant in the
real-CLI effort.

## Parallelism

`sequential`

## Inputs

- [Remote credential design](../../specs/executors/system-design/remote-agent-credentials.md#sanctioned-enterprise-token-minting)
- [GitHub integration credential boundaries](../../specs/integrations/system-design/github-authentication-01.md#identity-and-routing)
- `github/personal_auth_service.go` for provider identity checks and guarded refresh.

## Results

Added a protected canonical `github:copilot:grant:` record keyed by verified issuer, App client, and GitHub user. Import rejects aliases across owners/workspaces and fails closed on lookup or app-registration errors. Rotation stages a pending candidate, verifies the user, activates exact revisions, and invalidates only the observed revision. Release returns the current authorized revision, and workspace cleanup is fenced by the same commit lock. Added canonical dedup, reimport, late-failure, release, store-failure, revocation, and redaction tests.
