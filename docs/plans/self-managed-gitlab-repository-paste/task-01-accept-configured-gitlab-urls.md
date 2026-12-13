---
id: "01-accept-configured-gitlab-urls"
title: "Accept configured GitLab URLs"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001
acceptance_criteria:
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.2
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.3
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.4
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.5
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.6
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.8
system_design:
  - ../../specs/workspaces/system-design/remote-repository-registration.md
---

# Task 01. Accept configured GitLab URLs

## Summary

The shared remote picker accepts a URL on the workspace's configured GitLab
origin. The branch loader uses that connection. The registration endpoint
verifies and saves the selected repository.

## In scope

1. Use the selected workspace's GitLab status host for the shared matcher.
   Gate custom matching on the configured host and authentication method.
   Apply the caller's existing provider restriction.
   Match HTTP(S) scheme, host, and port, including implicit HTTPS for
   scheme-less project URLs. Require a credential-free project locator.
   Reuse `parseGitLabProjectUrl` for the full namespace and project.
2. Extend `useRemoteRepositories.matchesURL` with that match. Pass the
   `gitlab` hint and matched origin through `RemoteRepoChip` for a paste
   when neither the GitHub parser nor a registered plugin candidate applies.
   Keep the paste source and use the existing row metadata. Carry the hint
   through `makeURLChange` and clear any metadata from the old URL.
   Workspace Settings and Add Workspace Sources already copy the provider
   from the callback. Preserve the existing bare URL and plugin inspection
   routes for competing provider candidates.
3. Use the same origin match in `useBranchesByURL`. Subscribe to the selected
   workspace's GitLab status and add its origin to the existing branch cache
   scope. Route the full project path through `listProjectBranches` with
   `workspace_id` and `expected_host`. Retain the current plugin-first lookup
   and use the built-in route after definitive plugin no-match. Skip the
   GitLab request when the workspace or origin fails the match.
4. Extend focused tests and the existing desktop and phone registration flow.
   Clarify the GitLab paste origin rule in the workspace guide.

## Out of scope

- Catalog selection and the `web_url` scheme mismatch.
- New layouts, labels, credential flows, or server API fields.

## Acceptance

- Pasting a valid configured GitLab locator accepts the URL and offers
  workspace-scoped branches. The settings request carries the GitLab hint,
  the original trimmed locator, and the user's branch choice. GitHub and
  plugin URL handling retain their existing routes.
- The new GitLab path rejects an unrelated host, a scheme or port mismatch,
  an invalid locator, and an origin from another workspace. It ignores
  stale branch responses after workspace or origin changes. Existing server
  preflight verifies both explicit hints and unhinted requests.
- The desktop and phone settings tests register the repository, verify its
  provider, origin, namespace, and default branch, and find it after reload.
  The phone path uses touch for picker and confirm actions.

## ASCII UI preview

### UI-01. Add Remote Repository

```text
Desktop
[ configured GitLab repository ] [ main v ] [ x ]
                       [ Cancel ] [ Add to workspace ]

Phone
[ configured GitLab repository ]
[ main v ] [ x ]
[ Add to workspace ]
[ Cancel ]
```

The existing picker list is the popover's scroll region. The existing modal
footer shows the primary action. The rendered checks cover paste and branch
choice on both viewports. [Full preview](plan.md#ui-01-add-remote-repository)

## Regression tests

- Add `accepts pasted GitLab URLs from the configured workspace origin` to
  `use-remote-repositories.test.tsx`. Expect it to fail before the fix. Include
   matching HTTP(S), scheme-less HTTPS, explicit default and custom ports,
   mismatched origins, invalid paths, and workspace changes. Check the existing
   GitHub-only provider restriction against the configured GitLab origin.
- Add `loads branches for a configured self-managed GitLab project` in
  `use-branches-by-url-gitlab.test.ts`. Check the exact branch request and stale
  response rejection. Include the plugin no-match fallback. Keep the
  unknown-host negative control in the existing branch suite.
- Extend the shared picker and New Task row tests for the GitLab paste hint
  and plain-paste reset. Verify the existing source payload uses the hint
  and the chosen base branch.
- Extend `repository-add-remote.spec.ts` and
  `mobile-repository-add-remote.spec.ts` with the same configured GitLab paste
  scenario. Use `configureGitLab` and `mockGitLabAddBranches` in an isolated
  workspace. Arm response waits before actions. Inspect the branch request
  and real registration response. Check that the selected branch survives a
  reload and the phone view has zero document-level horizontal overflow.

## Verification

Run from the repository root. Start the Vitest regression tests before the
implementation and repeat after the correction. Start the Chromium run with
a fresh build and reuse that build for the phone run.

```bash
pnpm --dir apps --filter @kandev/web exec vitest run \
  lib/utils/gitlab-repo-url.test.ts \
  hooks/domains/integrations/use-remote-repositories.test.tsx \
  hooks/domains/integrations/use-remote-repositories-github.test.tsx \
  hooks/domains/github/use-branches-by-url.test.ts \
  hooks/domains/github/use-branches-by-url.registry.test.ts \
  hooks/domains/github/use-branches-by-url-gitlab.test.ts \
  components/task-create-dialog-remote-repo-chip-url.test.tsx \
  components/task-create-dialog-remote-repo-chips.test.tsx \
  components/workspace-source-picker/workspace-source-state.test.ts \
  components/task/add-workspace-sources/workspace-source-form.test.tsx \
  app/settings/workspace/workspace-add-remote-repository-dialog.test.tsx

(cd apps/backend && go test -trimpath -tags fts5 \
  ./internal/task/service ./internal/backendapp ./internal/gitlab \
  -run '^(TestRegisterRemoteRepositorySelfManagedGitLab|TestRegisterRemoteRepositoryReturnsExistingRepository|TestRepositoryPreflightRegistrationSharesRemoteProviderAdmission|TestGitLabRepositoryOriginVerifier|TestHTTPListProjectBranchesReturnsBranches|TestCreateTaskGitLabRepositoryOrigin)$' \
  -count=1)

pnpm --dir apps/web e2e:run --host --shards 1 --project chromium \
  tests/settings/repository-add-remote.spec.ts
pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome \
  tests/settings/mobile-repository-add-remote.spec.ts

pnpm --dir apps/web run typecheck
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/lib/utils/gitlab-repo-url.ts` and
  `apps/web/hooks/domains/integrations/use-remote-repositories.ts`
- `apps/web/hooks/domains/github/use-branches-by-url.ts` and its scoped tests
- `apps/web/components/task-create-dialog-remote-repo-chip.tsx` and
  `apps/web/components/task-create-dialog-remote-repo-chips.tsx`
- The Vitest files listed above and
  `apps/web/e2e/tests/settings/repository-add-remote-helpers.ts` with its two specs
- `docs/public/use-kandev.md`

## Dependencies

Use the existing workspace GitLab status, branch endpoint, registration
preflight, and GitLab E2E fixtures. This is the only work order.

## Risks

Use an exact origin comparison that preserves the authority supplied to the
server, including an explicit port. Guard the GitLab route with workspace
identity. Exercise the public and plugin compatibility cases during verification.

## Parallelism

`sequential`

## Inputs

- [Workspace registration requirements](../../specs/workspaces/requirements/remote-repository-registration.md)
- [Registration design](../../specs/workspaces/system-design/remote-repository-registration.md#remote-dialog)
- [Provider compatibility and evidence](plan.md#technical-approach)

## Results

Implemented.

- The shared matcher compares the pasted locator's HTTP(S) scheme, host, and
  explicit port with the workspace's GitLab connection origin. Scheme-less
  locators use HTTPS, and credentialed or incomplete locators are refused.
- `useRemoteRepositories` applies the caller's provider restriction and exposes
  the configured origin. `RemoteRepoChip` adds the `gitlab` provider hint and
  origin for a configured paste, while GitHub and registered plugin candidates
  keep their existing routes. The hint survives the row update and the settings
  request.
- `useBranchesByURL` includes the GitLab origin in its cache scope and requests
  the full project path with `workspace_id` and `expected_host`. Plugin
  inspection still runs first and falls back to the configured GitLab route
  after a definitive no-match.
- Review fixes parse the absolute locator for single-label and query/fragment
  pastes, keep a connected public GitLab workspace on the existing public
  route, resolve and apply the GitLab hint in Add Workspace Sources after a
  declining plugin, and capture the E2E repository before request-body
  assertions.
- Fixup findings make the server strip a trailing slash before `.git`, map a
  matching plugin descriptor into the Add Workspace Sources row, assert the
  paste hint in the E2E flow, and align this work order's verification command
  with the changed suites.
- Regression coverage: matcher unit tests, provider and branch hook tests,
  chip and row tests, workspace-source validation, the settings dialog test,
  the Add Workspace Sources attachment-form tests, and desktop/phone Playwright
  registration flows.
- Verification passed: 141 focused Vitest tests, 817 task-create-dialog and
  Add Workspace Sources tests, typecheck, changed-file lint, targeted Go tests,
  spec lint, public-doc validation, and both Chromium settings runs.
