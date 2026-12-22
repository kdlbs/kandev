---
id: "01-checkout"
specification_version: 1
title: "Resolve checkout events"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCOVERY-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.1
  - AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.4
system_design:
  - ../../specs/integrations/system-design/github-pr-discovery-health.md
---

# Task 01: Resolve checkout events

## Summary

Reproduce the missing association in TestDetectPushAndAssociatePR_SecondaryCheckout before
changing resolvePushRepo. The old resolver skips the plugin provider lookup.

## In scope

Use ListTaskSessionWorktrees on the source session, validate the matched ID
against task links and reuse provider enrichment. Preserve exact legacy names
before unique prefix matches. Exercise branch switch, status and push routing.

## Out of scope

Watch ownership transfers, schema changes, new retry loops and agent prompts.

## Acceptance

- Named events resolve to the attached checkout even after a branch change.
- Ambiguous or stale identities cannot redirect discovery to siblings.
- Both associations survive repeated discovery without agent registration.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/event_handlers_github_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_checkout_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_multi_branch_assoc_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_review_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_multi_branch_test.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_test.go",
    "apps/backend/internal/orchestrator/event_handlers_git_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go"
  ],
  "scenarios": [
    {
      "id": "checkout-routing",
      "owner": "01-checkout",
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.4"],
      "setup": "Use a slash-qualified repository with a stale directory suffix and a prefix sibling.",
      "action": "Switch branch and repeat status. Repeat with duplicate basenames, detached IDs, inventory errors, unknown tags, empty tags and legacy names.",
      "expected": "Only the intended searching watch moves. Invalid identities cause no writes or provider calls. Primary and unique legacy routes still work.",
      "check": "Run the focused command and retain resolver, branch and provider assertions including GitLab isolation.",
      "surfaces": []
    },
    {
      "id": "two-pr-readback",
      "owner": "01-checkout",
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.1"],
      "setup": "Seed core #6103 and an old plugin search in another session. Both active checkouts use fix/session-cost-import-recovery and the plugin basename from the plan.",
      "action": "Push the plugin, return an empty first search then #26 on the existing retry with controlled time. Repeat the push without MCP calls.",
      "expected": "Read the task PR collection independently and find exactly core #6103 and plugin #26 once each with correct repository IDs. No sibling watch is repurposed.",
      "check": "Retain the failing then passing TestDetectPushAndAssociatePR log with provider arguments and stored identity assertions.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^Test(DetectPushAndAssociatePR|ResolvePushRepo|IsMultiBranchSubdir|HandleBranchSwitched|TrackPushDispatchesByProvider|EnsureSessionPRWatch_MultiRepo|GitHubMultiBranchAssociationsCoexist)' -count=1 -v)
```

## Files likely touched

Under `apps/backend/internal/orchestrator/`, change `event_handlers_github.go` and
`event_handlers_git.go`. Add cases in `event_handlers_github_checkout_test.go`.
Reuse branch coverage in `event_handlers_git_test.go`.

## Dependencies

None.

## Risks

Matching a single unrelated worktree by default can silently misroute pushes.

## Parallelism

Sequential.

## Inputs

See Scenarios and the discovery design section on checkout identity.

## Results

```json
[
  {
    "id": "checkout-routing",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff",
    "digest": "8cf734777403e9c186e4d6d560f969eac5e05a9e7dd621e5b254798680c5cc28",
    "observed": "The focused orchestrator command in Verification failed on the original resolver, which selected repo1 for an ambiguous checkout. The updated resolver preserved exact and unique legacy routes, isolated providers, rejected unsafe identities and updated the mapped watch.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/red2.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/red2.txt": "34c1a6d1162419e4d78123b144689282465cd59656d60b4448cffe174d512a1f",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/green.txt": "15ee98a0ae7eb4ebcddd7bf2c8008ccc2c08699d3e1babe7a09ee2ae6c682af3"
    },
    "verdict": "pass"
  },
  {
    "id": "two-pr-readback",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff",
    "digest": "8cf734777403e9c186e4d6d560f969eac5e05a9e7dd621e5b254798680c5cc28",
    "observed": "The same command initially returned only core #6103. The rerun verified both repository IDs and numbers exactly once after a delayed lookup and repeated push, leaving the old watch untouched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/red2.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/red2.txt": "34c1a6d1162419e4d78123b144689282465cd59656d60b4448cffe174d512a1f",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/green.txt": "15ee98a0ae7eb4ebcddd7bf2c8008ccc2c08699d3e1babe7a09ee2ae6c682af3"
    },
    "verdict": "pass"
  }
]
```
