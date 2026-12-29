---
created: 2026-12-29
status: implemented
requirements:
  - REQ-TASKS-REMOTE-CONTRIBUTION-TASKS-001
system_design:
  - ../../specs/tasks/system-design/remote-contribution-tasks.md
legacy_specs: []
---

# Unicode branches in remote contribution tasks

## Overview

[Issue #6420](https://github.com/kdlbs/kandev/issues/6420) fails before task creation.
Git accepts `feature/123-로그인` via `git check-ref-format --branch`. An isolated run of
the current Go validator rejected that source and its origin-prefixed base form,
accepted `feature/123-login` and accepted the same 40-hex SHA in both cases.
The ASCII range in `validBranchNameRegex` causes `validateGitLabContributionMR`
to return “GitLab merge request has unsafe or incomplete refs”. A provider-only
exception would fail again in `RemoteContribution.Validate`.

## Scope and technical approach

One order covers [criterion 001.8](../../specs/tasks/requirements/remote-contribution-tasks.md)
and the [binding design](../../specs/tasks/system-design/remote-contribution-tasks.md).
First reproduce the rejection. Use `^[\p{L}0-9][\p{L}\p{M}0-9._/-]*$`
for the branch character classes in `apps/backend/internal/common/securityutil/git.go` and mirror them in
`agentctl/server/api/git.go` and `agentctl/server/process/workspace_git_status.go`
under the same internal directory. Keep direct MatchString calls for CodeQL.
Pair each with the same securityutil check for invisible characters, including
the callers in `agentctl/server/api/workspace_base_branches.go` and
`agentctl/server/process/workspace_git_status_capture.go`.
Verify persistence and real Git checkout after these checks agree.

| Provider and transport | Identity and expected result | Evidence | Rejection |
| --- | --- | --- | --- |
| GitLab MR URL via MCP | Configured host, project and IID retain exact head, base and SHA | GitLab builder and handler readback | Invalid refs, SHA or denied fork edits block creation |
| GitHub PR URL via MCP | Existing repository and PR identity use the same letter policy | GitHub builder and local Git fixture | Existing identity and collaboration checks still apply |

No UI, schema, project path, generated slug, permission or error copy changes.
The policy admits noninitial combining marks for Hindi, Thai and decomposed
accents. It excludes invisible fillers and selectors that could conceal a
different ref. Emoji symbols and additional digit classes remain excluded.

### Other branch policies

Default and expected branches and remote components inherit the shared change.
The separate `internal/task/service/fresh_branch.go` expression `gitRefRe`
still restricts fresh base and new names to ASCII. Through `sanitizeGitRef`
and `validatePolicyBranchRef` it also restricts repository policy bases and
PR targets. A Unicode default may therefore be unusable in a policy. Those
user-configured rules and `internal/worktree/config.go` generated names have
separate grammars outside provider contribution resolution. Leave both intact.

Publication is deferred to the assigned PR step.

## Tests

For AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.8 start with
`internal/gitlab/service_remote_contribution_test.go` and
`TestBuildGitLabRemoteContributionUnicodeBranches`. The order maps the remaining
checks to their files. Use local provider fixtures, persisted task readback and
a bare Git remote. No hosted account or browser is required.

## Work orders

- [x] [Task 01: Preserve Unicode branch identity](task-01-branch-validation.md)

## Risks

Visually similar letters from different scripts can still look alike. Preserve
exact bytes for comparisons. A dropped target can silently change log or diff
results, so verify their contents against distinct histories.

## Verification results

The initial ref-policy result was invalid because its test did not compile. Both focused test groups passed after correction.
