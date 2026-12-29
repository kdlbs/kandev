---
id: "01-branch-validation"
specification_version: 1
title: Preserve Unicode branch identity
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-REMOTE-CONTRIBUTION-TASKS-001
acceptance_criteria:
  - AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.8
system_design:
  - ../../specs/tasks/system-design/remote-contribution-tasks.md
---

# Task 01: Preserve Unicode branch identity

## Summary

The shared ASCII allowlist rejects GitLab's source before binding creation.
Reproduce with an open MR, valid project, full SHA and `feature/123-로그인`
against main. Change only the source to ASCII for the passing control.

## In scope

1. Add TestBuildGitLabRemoteContributionUnicodeBranches and observe the unsafe
   refs failure. Exercise head and base independently. Extend the existing
   GitHub fork identity case and shared validator tables.
2. Apply `^[\p{L}0-9][\p{L}\p{M}0-9._/-]*$` at all three declarations.
   Add a common securityutil predicate using `strings.IndexFunc` and
   `unicode.In` with `unicode.Other_Default_Ignorable_Code_Point` and
   `unicode.Variation_Selector`. Reject matches in IsValidBranchName and
   alongside every inline safeBranchRefPattern.MatchString check. Keep the
   inline regex for CodeQL, existing structural guards and byte limits.
3. Add resolveErr to recordingRemoteContributionService. Return (nil, true, err)
   on a recognized MR failure. Retry with a GitLab-specific binding and target
   resolution via repository_url. Resolve records associateURL itself, so count
   Associate calls separately and compare stored task IDs before and after.
   This fake bypasses the builder. The ref-policy scenario proves provider bytes.
4. Extend the local worktree fixture with the matching ref. Exercise tracker,
   base update, git log and cumulative diff using distinct merge bases. Supply
   a conflicting fallback anchor so a silently cleared target fails the test.

## Out of scope

Fresh branches, repository branch policies, generated branch templates, arbitrary Git-valid characters, normalization,
new providers, launch policy, UI and permission changes.

## Acceptance

- Unicode letters and noninitial marks survive byte-for-byte. Invalid inputs stay blocked.
- A corrected MR creates one linked task with unchanged source, base and SHA.
- Checkout and upstream match provider evidence and comparison uses the supplied base.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/common/securityutil/git.go",
    "apps/backend/internal/common/securityutil/git_test.go",
    "apps/backend/internal/gitlab/service_remote_contribution.go",
    "apps/backend/internal/gitlab/service_remote_contribution_test.go",
    "apps/backend/internal/github/service_remote_contribution.go",
    "apps/backend/internal/github/service_remote_contribution_test.go",
    "apps/backend/internal/task/models/remote_contribution.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/handlers_test.go",
    "apps/backend/internal/worktree/manager_contribution.go",
    "apps/backend/internal/worktree/manager_remote_contribution_test.go",
    "apps/backend/internal/agentctl/server/api/git.go",
    "apps/backend/internal/agentctl/server/api/git_handlers_test.go",
    "apps/backend/internal/agentctl/server/api/workspace_base_branches.go",
    "apps/backend/internal/agentctl/server/api/workspace_base_branches_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status_capture.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status_base_branch_test.go"
  ],
  "scenarios": [
    {
      "id":"ref-policy","owner":"01-branch-validation","ac":["AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.8"],
      "risk":"high","cadence":"early","surfaces":[],
      "setup":"Pair ASCII, Korean, Hindi (हिन्दी), Thai (ที่), composed and decomposed café branches with valid provider responses and a 40-hex SHA.",
      "action":"Validate each branch and origin-prefixed base, build MR and PR bindings, then vary one field at a time.",
      "expected":"Exact names survive. Reject initial marks, U+115F, U+1160, U+3164 and U+FFA0 alone and embedded, U+034F, variation selectors, invalid UTF-8, bidi controls, spaces, shell punctuation, leading dash, traversal, .lock, 256 bytes, invalid SHA and non-editable forks. Accept 255 bytes and retain wrapper-specific slash and symbolic checks.",
      "check":"First Go command. Save failing GitLab case before editing and verbose passing validator and provider results afterward."
    },
    {
      "id":"create-and-checkout","owner":"01-branch-validation","ac":["AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.8"],
      "cadence":"focused","surfaces":[],
      "setup":"Use a recording resolver for a GitLab MR, local bare source and distinct main and Unicode target tips.",
      "action":"Inject a recognized MR resolution error then retry with corrected refs via the MCP handler. Materialize matching refs in the worktree fixture and set an origin-prefixed target via agentctl. Request log and cumulative diff with that target, then repeat with each invisible filler embedded.",
      "expected":"No task or association on rejection. Reload exactly one corrected task and check MR URL, target repository, both refs and SHA. Verify Git HEAD and upstream, stale SHA rejection and selected comparison tip distinct from main. Assert exact log commits and diff paths for the Unicode target. Filler targets follow the existing unsafe fallback even when resolvable.",
      "check":"Second Go command. Retain verbose handler, worktree, HTTP and tracker assertions including unsafe ref controls."
    }
  ]
}
```

## Verification

Run from the root. Keep the red failure and both passing logs with the revision.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^Test(UnicodeBranchNames|IsValid.*Branch|BuildGit(Lab|Hub)RemoteContribution)' ./internal/common/securityutil ./internal/gitlab ./internal/github)
(cd apps/backend && go test -trimpath -count=1 -v -run '^Test(HandleCreateTask_.*RemoteContribution|CreateWorktree_RemoteContribution|HandleSetBaseBranches_|HandleGitLog_|HandleGitCumulativeDiff_|ResolveBaseBranch_|SetBaseBranch_)' ./internal/mcp/handlers ./internal/worktree ./internal/agentctl/server/api ./internal/agentctl/server/process)
```

## Files likely touched

Edit the five production files in the plan for the patterns and companion guards.
Extend the test files listed in inputs. Reuse TestHandleCreateTask_AssociatesExistingRemoteContribution,
TestCreateWorktree_RemoteContributionUsesSourceRemoteAndExactHead,
TestHandleSetBaseBranches_AcceptsOriginPrefixedRefs, TestResolveBaseBranch_StoredOverridesFallback,
TestHandleGitLog_HonoursSince and TestHandleGitCumulativeDiff_AnchorsOnTargetBranch.
Exercise combining marks and filler rejection in the API and process tests too.

## Dependencies

None. Use local Git and the repository Go toolchain.

## Risks

A broad wildcard could admit command syntax. A stale ASCII mirror could drop the
target silently. Compare exact bytes and distinct commits in the assertions.

## Results

```json
[
  {
    "id": "ref-policy",
    "attempt": 1,
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8+dirty",
    "digest": "22e95a38ffd5bc7219b4b52ec7bcb79ae05e13a9006790da02b3b59c46f43b17",
    "observed": "Unicode branch names and safety checks passed, including GitLab and GitHub contribution binding.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/issue-6420/ref.log"
    ],
    "review": {},
    "verdict": "pass",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/issue-6420/ref.log": "d674b2a67ecad8d2743d87f76ae6c01073ac51c49458e50800ddc147b5023faa"
    }
  },
  {
    "id": "create-and-checkout",
    "attempt": 1,
    "revision": "d21a0236f18839d186c6bda8d22ced8cd6a82ea8+dirty",
    "digest": "22e95a38ffd5bc7219b4b52ec7bcb79ae05e13a9006790da02b3b59c46f43b17",
    "observed": "MCP retry and persisted binding, real worktree checkout, target comparison, and invisible target rejection passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/issue-6420/integration.log"
    ],
    "review": {},
    "verdict": "pass",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/issue-6420/integration.log": "b15db99f5e06f3330c4a5a5b915a4abe400e8335d0d3d65aa65fe8a10e7403c9"
    }
  }
]
```
