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
  - AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.7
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
before unique prefix matches. Preserve searching watches for every active
checkout branch and make repoint writes conditional on the watch still
searching. Re-arm push detection after temporary inventory or task-link read
errors. Exercise branch switch, status and push routing.

## Out of scope

Watch ownership transfers, schema changes, timer-based retry loops and agent prompts.

## Acceptance

- Named events resolve to the attached checkout even after a branch change.
- Ambiguous or stale identities cannot redirect discovery to siblings.
- Active checkout branches keep independent searching watches; a concurrent PR
  discovery cannot be cleared by a branch-switch update.
- Temporary resolution errors retry on a later status event without guessing a
  repository for ambiguous or detached checkout names.
- Both associations survive repeated discovery without agent registration.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6106.json",
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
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
      "ac": ["AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.4", "AC-INTEGRATIONS-GITHUB-PR-DISCOVERY-001.7"],
      "setup": "Use a slash-qualified repository with a stale directory suffix and a prefix sibling.",
      "action": "Switch branch and repeat status. Repeat with duplicate basenames, deleted repository links, detached IDs, transient inventory errors, unknown tags, empty tags, legacy names, concurrent discovery and multiple active checkouts of one repository.",
      "expected": "Only a stale searching watch moves, no watch used by an active checkout or newly promoted PR is cleared, transient resolution errors re-arm push detection, and ambiguous identities remain unrouted.",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^Test(DetectPushAndAssociatePR|ResolvePushRepo|LegacyPushRepo|DispatchPushDetection|SearchingWatchIsPreserved|IsMultiBranchSubdir|HandleBranchSwitched|TrackPushDispatchesByProvider|EnsureSessionPRWatch_MultiRepo|GitHubMultiBranchAssociationsCoexist)' -count=1 -v)
```

## Files likely touched

Under `apps/backend/internal/orchestrator/`, change the Git discovery and watch
handlers. Keep context-window and permission handlers in
`event_handlers_context_permission.go` to satisfy the backend file limit. Add
checkout cases in `event_handlers_github_checkout_test.go` and reuse branch
coverage in `event_handlers_git_test.go`.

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
  },
  {
    "id": "checkout-routing",
    "attempt": 2,
    "revision": "66a3e6c337c6e0eceaa254e4ca4fd90a3b70e257 + dirty checkout fixup",
    "digest": "3b4d3a9a6f869e6033710398cc696e680a74a0e71ce7b396a4035bd80f335dfb",
    "observed": "The focused orchestrator suite passed on the final source. Changed-file Go lint passed before the final helper relocation; its retry remained queued behind the shared lint lock and stopped without diagnostics. The final-source architecture lint passed. Tests cover deleted links, transient retry re-arming, active branch watches and concurrent PR promotion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-checkout-routing.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-go-lint.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-architecture-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-checkout-routing.txt": "4551868d2d224fc89149070483f0bcdb8061021a2e963a9e4f59885eb1424cfb",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-go-lint.txt": "b7f8aff3ce5ee1c4204ddfac40320febd844de5180b3c082ccb6c3a6fb4c2147",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-architecture-lint.txt": "3cd595df34ecc3756641073bdb96a8e8c300792fb2d7d6317cc585640551aba0"
    },
    "verdict": "pass",
    "resolution": "Added fail-safe retries for temporary inventory and task-link errors, preserved active checkout watches through conditional repoints, and added coverage for concurrent PR promotion."
  },
  {
    "id": "two-pr-readback",
    "attempt": 2,
    "revision": "66a3e6c337c6e0eceaa254e4ca4fd90a3b70e257 + dirty checkout fixup",
    "digest": "3b4d3a9a6f869e6033710398cc696e680a74a0e71ce7b396a4035bd80f335dfb",
    "observed": "The delayed secondary-checkout regression passed with both repository-scoped PR associations present once each after retry; repeated push detection leaves the sibling watch untouched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-checkout-routing.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-checkout-routing.txt": "4551868d2d224fc89149070483f0bcdb8061021a2e963a9e4f59885eb1424cfb"
    },
    "verdict": "pass",
    "resolution": "Repeated the delayed secondary-checkout regression after the watch ownership and retry changes; both repository-scoped associations remained present."
  }
]
```
