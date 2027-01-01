---
created: 2026-12-04
status: complete
requirements:
  - REQ-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001
system_design:
  - ../../specs/workspaces/system-design/remote-repository-registration.md
legacy_specs: []
---

# Accept pasted self-managed GitLab repository URLs

## Overview

Restore paste, branch selection, and registration for repositories on the
selected workspace's configured GitLab origin. The shared picker also serves
**New Task > Remote** and the remote row in **Add Workspace Sources**.
[GitHub issue #5727](https://github.com/kdlbs/kandev/issues/5727)

The workspace system owns registration and the saved repository identity.
Its active criteria cover the reported behavior. The design describes
client matching, branch lookup, and server verification.
[Requirements](../../specs/workspaces/requirements/remote-repository-registration.md)
[System design](../../specs/workspaces/system-design/remote-repository-registration.md#remote-dialog)

## Diagnosis

On `6951ea7d5b11`, the shared picker's `matchesURL` checks public hosts,
the workspace's GitHub Enterprise host, and registered plugin candidates.
`useBuiltInRepositoryAccess` already reads the workspace's GitLab status,
but the URL filter omits that status's host.
[Repository discovery hook](../../../apps/web/hooks/domains/integrations/use-remote-repositories.ts)

The branch loader has the same gap. `builtInBranchRequestForURL` recognizes
only public GitLab. New Task
also clears provider metadata on paste. Add Workspace Sources requires a
provider or a public-host URL before it submits the remote row.
[Branch loader](../../../apps/web/hooks/domains/github/use-branches-by-url.ts)
[New Task row](../../../apps/web/components/task-create-dialog-remote-repo-chips.tsx)
[Source validation](../../../apps/web/components/workspace-source-picker/workspace-source-state.ts)

A temporary Vitest reproduction opened the real settings dialog and submitted
`https://gitlab.example.test:8443/group/subgroup/project.git` with that origin
in the workspace's status. The URL slot stayed empty. An independent
`useBranchesByURL` check made zero GitLab branch calls. The control rejected
the unconfigured origin. The reproduction used a synthetic status and stubbed
provider API. The temporary test file was removed after the run.

Existing Go tests accepted a matching configured origin and rejected missing
or mismatched origins. The shared preflight test covers both a bare locator
and an explicit GitLab hint.
[Registration origin tests](../../../apps/backend/internal/task/service/service_remote_repositories_origin_test.go)
[Shared preflight tests](../../../apps/backend/internal/task/service/workspace_remote_provider_test.go)

## Scope

- Accept a paste from the selected workspace's configured GitLab origin.
- Load branches for the full GitLab namespace and repository path.
- Carry the GitLab hint through the shared picker when the match is unambiguous.
- Prove registration and readback on desktop and phone with the GitLab mock.

### Out of scope

- Search-result `web_url` scheme mismatch, reported separately in the issue.
- GitLab merge request handling and additional clone transports.
- Changes to registration preflight, credentials, or branch default policy.

## Technical approach

Reuse the connection host from `useGitLabStatus` and the existing GitLab
project URL parser. Match scheme, host, and port against the selected
workspace. Reuse that match for paste admission and branch lookup.
Use the existing server-verified locator and provider hint fields.

Keep the current inspection rules for overlapping provider candidates.
For unhinted URLs the server requires one verified provider match. For
explicit GitLab hints the server verifies the workspace origin.
[Provider discovery ADR](../../decisions/2026-10-29-provider-owned-repository-url-discovery.md)

| Provider and locator | Expected picker and branch behavior | Evidence |
| --- | --- | --- |
| Configured GitLab HTTP(S), including nondefault port and nested namespace | Accept a matching project URL and send the full project path and matching origin to the workspace branch route | Hook tests and settings Playwright |
| Unconfigured GitLab origin, wrong scheme or port, or another workspace's host | Refuse the new GitLab path. A separately recognized provider uses its own path | Hook tests with a matching-origin control |
| GitHub, GitHub Enterprise, public GitLab | Use existing URL and branch routing for supported forms | Existing hook and picker tests |
| Registered plugin provider, including a candidate on a configured GitLab origin | Use current inspection. On a definitive plugin no-match, allow the configured GitLab branch fallback | Provider hook tests |

## ASCII UI preview

### UI-01. Add Remote Repository

Open **Settings > Workspaces > workspace > Repositories > Add repository >
Remote repository**. This view shows the affected row and footer.

```text
Current, after Enter on the configured GitLab URL
[ Pick or paste a repo ] [ branch disabled ] [ x ]
  [ Search repositories or paste a remote URL ]
  [ Supported repository URL error ]
                           [ Cancel ] [ Add to workspace disabled ]

Desktop, after the branch list arrives
[ gitlab.example.test:8443/.../project.git ] [ main v ] [ x ]
                           [ Cancel ] [ Add to workspace ]

Phone, after the branch list arrives
[ gitlab.example.test:8443/.../project.git ]
[ main v ] [ x ]
[ Add to workspace ]
[ Cancel ]
```

The desktop entry uses the existing menu. The phone entry uses its inset
menu and the existing touch-sized picker. The picker list scrolls vertically
inside its popover. **Add to workspace** follows the dialog's existing footer.
Use the New Task Remote picker as the reference for shared row behavior.
Spacing and truncation in the preview are illustrative. Verify paste,
branch choice, and registration under criteria `001.2`, `001.5`, and `001.8`.

## Tests

- Paste admission and provider hint in the discovery and shared row tests
  for `001.2`. Preserve the existing public and plugin controls.
- Branch routing and stale-workspace responses in the branch hook suite
  for `001.2` and `001.3`.
- Backend preflight, exact origins, and refusal without persistence under
  `001.3`, `001.4`, and `001.6`. Run the existing Go tests.

## E2E tests

Extend the existing desktop and mobile registration specs with a shared
GitLab paste scenario. Use a configured mock GitLab connection and a nested
project. Verify the branch request, choose a branch, submit, and reload the
saved repository. These runs cover `001.2` through `001.5` and `001.8`.
[Verification commands](task-01-accept-configured-gitlab-urls.md#verification)

## Work orders

- [x] [Task 01. Accept configured GitLab URLs](task-01-accept-configured-gitlab-urls.md)

## Verification results

- Investigation reproduced the two frontend failures and passed the
  control for an unconfigured origin.
- Targeted backend origin, registration, task creation, and branch route
  tests passed.
- The matcher, picker, row, settings, branch, and attachment-form suites passed
  all 141 tests; the task-create-dialog and Add Workspace Sources suites passed
  817 tests.
- The spec catalog, spec lint, public-doc checks, typecheck, and lint passed.
- Desktop Chromium and phone Chromium settings runs registered the configured
  GitLab project, carried its origin hint and branch, and read it back after
  reload.
- Review fixes parse the absolute locator for single-label and query/fragment
  pastes, keep a connected public GitLab workspace on the existing route,
  resolve the GitLab hint in Add Workspace Sources after a declining plugin,
  and capture the E2E repository before request-body assertions.
- Fixup findings made the server strip a trailing slash before `.git`, mapped a
  matching plugin descriptor into the Add Workspace Sources row, asserted the
  paste hint in the E2E flow, and aligned the plan's verification command with
  the changed suites.

## Risks

- Browser URL parsing elides explicit default ports. The Go verifier compares
  the configured origin with its port spelling. The matcher must retain the
  authority for that comparison.
- Workspace or connection changes can race a branch response. Use the existing
  branch cache invalidation for each origin change.
- A GitLab project path can match a plugin's coarse URL filter. Keep the
  current provider inspection path and test definitive no-match fallback.

## Documentation and issue

Clarified the scheme, host, and port rule for pasted self-managed GitLab URLs
in the workspace guide. [Workspace guide](../../public/use-kandev.md)

GitHub lists `carlosflorencio` as the assignee on the open issue.
[GitHub issue #5727](https://github.com/kdlbs/kandev/issues/5727)
