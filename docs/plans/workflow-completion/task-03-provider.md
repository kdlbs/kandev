---
id: "03-provider"
specification_version: 1
title: "Read authoritative candidate evidence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-003
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-003.1
  - AC-TASKS-STEP-AUTHORITY-003.2
  - AC-TASKS-STEP-AUTHORITY-003.3
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 03 — Read authoritative candidate evidence

## Summary

Add capability-scoped reads and deterministic HTTP fixtures with explicit policy and registration provenance. Use an internal predicate input so this can be tested independently of policy persistence.

## In scope

Bypass the hour-long protection cache, read applicable rules and timeline, and paginate reviews as well as threads. Change rules inside the TTL, bury a dismissal beyond page one and withhold the head or author identity. Check PAT, gh and App authorization and GitLab capability failure.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-003. Use deterministic fakes at external boundaries and the real consuming service.

## Out of scope

Task mutation and provider writes.

## Acceptance

- Require a unique authorized open match and each selected predicate independently. Explain missing or ambiguous evidence without writes.
- Only complete current required success with registration proof passes. Optional reviewer failure alone cannot block.
- Return safe reasons, expected and observed state, available link and recovery action within the read budget.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/task_change_request_read.go",
    "apps/backend/internal/backendapp/task_change_link_coordinator.go",
    "apps/backend/internal/github/check_selection.go",
    "apps/backend/internal/github/check_selection_test.go",
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/client_helpers_test.go",
    "apps/backend/internal/github/rate_coordinator.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service_fork_ci_approval_review_event_test.go",
    "apps/backend/internal/github/completion_evidence.go",
    "apps/backend/internal/github/completion_ci.go",
    "apps/backend/internal/github/completion_budget.go",
    "apps/backend/internal/github/completion_budget_test.go",
    "apps/backend/internal/github/completion_provider.go",
    "apps/backend/internal/github/completion_rules.go",
    "apps/backend/internal/github/completion_rules_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/mcp/handlers/task_change_request.go",
    "apps/backend/internal/github/branch_protection.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/pat_client_test.go",
    "apps/backend/internal/github/pat_client_writes_test.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/gh_client_completion_budget_test.go",
    "apps/backend/internal/github/gh_client_commands_test.go",
    "apps/backend/internal/github/gh_client_reads_test.go",
    "apps/backend/internal/github/gh_client_runtime_test.go",
    "apps/backend/internal/github/app_client.go",
    "apps/backend/internal/github/workflow_attention.go",
    "apps/backend/internal/github/service_pr_workflow_phase.go",
    "apps/backend/internal/gitlab/client.go",
    "apps/backend/internal/gitlab/service.go",
    "apps/backend/internal/github/workflow_provider_test.go",
    "apps/backend/internal/github/workflow_trigger_evidence.go",
    "apps/backend/internal/github/workflow_trigger_evidence_test.go",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    "apps/backend/internal/github/constants.go",
    "apps/backend/internal/github/gh_client_test.go",
    "apps/backend/internal/github/completion_ci_regression_test.go"
  ],
  "scenarios": [
    {
      "id": "provider-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-003.1"
      ],
      "owner": "03-provider",
      "setup": "Zero, one or multiple links across hosts including a fork and closed PR",
      "action": "Select by candidate, vary draft state, thread pagination, approval actor and review head",
      "expected": "Require a unique authorized open match and each selected predicate independently. Explain missing or ambiguous evidence without writes",
      "check": "Go race test TestWorkflowProvider/provider-1. Inspect independent readback and side-effect counts with the Verification command.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "provider-2",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-003.2"
      ],
      "owner": "03-provider",
      "setup": "Draft success followed by promotion with unchanged head",
      "action": "Deliver empty, partial, delayed, superseded, skipped, neutral and successful required contexts alongside optional outages",
      "expected": "Only complete current required success with registration proof passes. Optional reviewer failure alone cannot block",
      "check": "Go race test TestWorkflowProvider/provider-2. Inspect independent readback and side-effect counts with the Verification command. Run the GitHub registration fixture in the design. Assert pass on last required success only, no duplicate trigger for ordinary PR or push jobs, unknown external provenance blocked, opened-ready and second promotion exercised.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "provider-3",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-003.3"
      ],
      "owner": "03-provider",
      "setup": "Contributor credentials and a held fork run",
      "action": "Inject 403, 429, partial GraphQL data, timeout and unsupported provider",
      "expected": "Return safe reasons, expected and observed state, available link and recovery action within the read budget",
      "check": "Go race test TestWorkflowProvider/provider-3, TestWorkflowCompletionReadBudget, TestWorkflowCompletionHeldRunClassification, TestRunGHAPIPages, and TestReadPullRequestReadinessEpochRejectsPartialGraphQLErrors. Inject 403, 429, partial GraphQL data and request timeout; inspect safe links and the bounded request count; verify unsupported providers perform no provider reads.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowProvider with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/backendapp/workflow_provider_test.go`. A stale green summary can hide an unregistered required job. Delay it beyond the first two reads and reject any mutation in the fake transport. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/backendapp ./internal/github -run '^Test(WorkflowProvider|WorkflowTriggerEvidence|WorkflowCompletionReadBudget|WorkflowCompletionHeldRunClassification|WorkflowCompletionCIRequiresStableBaseAndPromotionEvidence|RunGHAPIPages|ReadPullRequestReadinessEpoch)')
```

## Files likely touched

- `apps/backend/internal/backendapp/task_change_request_read.go`
- `apps/backend/internal/backendapp/task_change_link_coordinator.go`
- `apps/backend/internal/github/check_selection.go`
- `apps/backend/internal/github/check_selection_test.go`
- `apps/backend/internal/github/client_helpers.go`
- `apps/backend/internal/github/client_helpers_test.go`
- `apps/backend/internal/github/rate_coordinator.go`
- `apps/backend/internal/github/poller.go`
- `apps/backend/internal/github/service_fork_ci_approval_review_event_test.go`
- `apps/backend/internal/github/completion_evidence.go`
- `apps/backend/internal/github/completion_ci.go`
- `apps/backend/internal/github/completion_budget.go`
- `apps/backend/internal/github/completion_budget_test.go`
- `apps/backend/internal/github/completion_rules.go`
- `apps/backend/internal/github/completion_rules_test.go`
- `apps/backend/internal/backendapp/workflow_completion_provider.go`
- `apps/backend/internal/backendapp/workflow_provider_test.go`
- `apps/backend/internal/mcp/handlers/task_change_request.go`

- `apps/backend/internal/github/branch_protection.go`
- `apps/backend/internal/github/graphql.go`
- `apps/backend/internal/github/pat_client.go`
- `apps/backend/internal/github/pat_client_test.go`
- `apps/backend/internal/github/pat_client_writes_test.go`
- `apps/backend/internal/github/gh_client.go`
- `apps/backend/internal/github/gh_client_completion_budget_test.go`
- `apps/backend/internal/github/gh_client_commands_test.go`
- `apps/backend/internal/github/gh_client_reads_test.go`
- `apps/backend/internal/github/gh_client_runtime_test.go`
- `apps/backend/internal/github/app_client.go`
- `apps/backend/internal/github/workflow_attention.go`
- `apps/backend/internal/github/service_pr_workflow_phase.go`
- `apps/backend/internal/gitlab/client.go`
- `apps/backend/internal/gitlab/service.go`
- `apps/backend/internal/github/workflow_provider_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/github/workflow_trigger_evidence.go`
- `apps/backend/internal/github/workflow_trigger_evidence_test.go`
- `.github/workflows/backend-tests.yml`
- `.github/workflows/e2e-tests.yml`

## Dependencies

None

## Risks

A stale green summary can hide an unregistered required job. Delay it beyond the first two reads and reject any mutation in the fake transport.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
### Attempts — 2026-12-21

- The first re-read probe panicked because its fake omitted a readiness-timeline response. The corrected fixture then reproduced the stale-policy acceptance before the implementation changed; the later approval probe reproduced a stale-head approval. Both red logs are retained below.
- Provider-1 and provider-2 passed the prior race suite and lint with exact-head status-context evidence, required-workflow registration, trigger-epoch coverage, and final PR, policy, and check re-reads. Provider-3 now implements unsupported-provider, held-run link, and bounded request-budget behavior; the new 403, 429, partial GraphQL, and timeout injections were added after the last run, so 03 remains in progress until the expanded race suite and lint are current.

```json
[
  {
    "id": "provider-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "An approval for the original head remained satisfied after the candidate head changed during the provider read. The regression failed at the expected assertion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/provider-approval-reread-red-20261221.log"
    ],
    "verdict": "fail",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/provider-approval-reread-red-20261221.log": "aa74e50ea29e1ee672857d1a88ef5ba7aac7fbad020a9225da8decdce906d7db"
    },
    "resolution": "The regression harness initially lacked a timeline response; after correcting the fixture, it exposed stale approval acceptance, which the provider re-read fix addressed."
  },
  {
    "id": "provider-1",
    "attempt": 2,
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt.",
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "The provider race suite passed unique link selection, current PR state, review pagination, approval identity, stale-head rejection, and unknown-evidence handling. Changed-file lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass"
  },
  {
    "id": "provider-2",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "The first regression probe panicked because the fake readiness timeline had no response. No provider behavior was observed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/provider-final-reread-red-20261221.log"
    ],
    "verdict": "blocked",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/provider-final-reread-red-20261221.log": "6629f82d4fa89aaf005b619bd76aafd3e0b6eb1c0aad443db83effccae76efd5"
    },
    "resolution": "The timeline fake was corrected, then the regression exposed acceptance after the required context changed; the provider now re-reads identity, inventory, epoch and current check evidence."
  },
  {
    "id": "provider-2",
    "attempt": 2,
    "resolution": "The fixture now returns complete timeline responses. The regression ran before the provider re-read was implemented.",
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "A green status was accepted even though the next policy read replaced its required context. The regression failed at the expected assertion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/provider-final-reread-red-confirmed-20261221.log"
    ],
    "verdict": "fail",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/provider-final-reread-red-confirmed-20261221.log": "33fd26238c55882967975984447321eba7942d633eef9928b6ae89101debf8a8"
    }
  },
  {
    "id": "provider-2",
    "attempt": 3,
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt.",
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "Changed policy and changed PR head block. Stable current required workflow and exact-head commit status pass. All provider and trigger evidence race cases and changed-file lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass"
  },
  {
    "id": "provider-3",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "76bb10a39e4ae98877404062790bb4857108e4d023ced77fe12d77e7b8a6bcf1",
    "observed": "Generic provider errors and unknown facts return safe recovery actions. GitLab or plugin capability rejection, held-run links, and a bounded read budget remain unproven.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "blocked",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "18630d5298ee63961d484f02c4208a86c4cdffb4ad0ec8aaa67b6b9a194177de",
    "observed": "Provider and trigger evidence race suites passed candidate selection, current PR and review identity, complete pagination, exact-head status, required workflow registration, unknown/unsupported results and safe recovery behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-2",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "18630d5298ee63961d484f02c4208a86c4cdffb4ad0ec8aaa67b6b9a194177de",
    "observed": "Race tests passed stable registration and readiness epochs, exact candidate-head checks, current required-check evidence, partial GraphQL rejection, request and evaluation deadlines, HTTP cancellation, bounded pagination and selected-predicate reads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-3",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "18630d5298ee63961d484f02c4208a86c4cdffb4ad0ec8aaa67b6b9a194177de",
    "observed": "Safe error handling passed for generic, forbidden, rate-limited and timed-out reads. The GitLab fake reports unsupported capability explicitly, held required runs include safe recovery links, disabled policy performs no provider request, and the total read budget/deadlines are enforced.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-1",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree eafabb8469b872b5c38b6daa09aa3900380cab73ca387882571fab4e33dd6b57 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "abc5c211245b4f338cea390490d9dafbc4cf5603baef980063c949b48e77df60",
    "observed": "The explicit candidate-selection regression failed against the missing-state fixture, then passed after the fixture set the chosen linked candidate to open; assertions confirmed the selected link/head and no unexpected reads. The full provider and trigger evidence race selector passed candidate selection, current PR and review identity, complete pagination, exact-head status, and safe unknown-evidence handling. Changed-package lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-2",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree eafabb8469b872b5c38b6daa09aa3900380cab73ca387882571fab4e33dd6b57 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "abc5c211245b4f338cea390490d9dafbc4cf5603baef980063c949b48e77df60",
    "observed": "The provider and trigger evidence race selector passed required workflow registration and readiness epochs, exact candidate-head checks, current required-check evidence, superseded and pending results, promotion behavior, and optional-outage cases. Changed-package lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-3",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree eafabb8469b872b5c38b6daa09aa3900380cab73ca387882571fab4e33dd6b57 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "abc5c211245b4f338cea390490d9dafbc4cf5603baef980063c949b48e77df60",
    "observed": "The provider and trigger evidence race selector passed safe forbidden, rate-limited, partial GraphQL and timeout handling, unsupported-provider capability rejection, held-run recovery links, bounded pagination and read budgets. Changed-package lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-1",
    "attempt": 5,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9",
    "observed": "The backendapp and github selectors passed under race, including the new stable-base and promotion-epoch regression cases in TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-2",
    "attempt": 6,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9",
    "observed": "The backendapp and github selectors passed under race, including the new stable-base and promotion-epoch regression cases in TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-3",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9",
    "observed": "The backendapp and github selectors passed under race, including the new stable-base and promotion-epoch regression cases in TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-1",
    "attempt": 6,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "06acf932459ed82258b735e2851c22fc42415d3bfad34aac5ec17d2f5d2a3280",
    "observed": "Provider completion-rule selectors passed under race, including branch-protection and ruleset normalization of GitHub negative unrestricted app_id values and matching of ordinary check runs and proven status contexts against unrestricted required checks; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-2",
    "attempt": 7,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "06acf932459ed82258b735e2851c22fc42415d3bfad34aac5ec17d2f5d2a3280",
    "observed": "Provider completion-rule selectors passed under race with current merged inputs, including unrestricted classic/ruleset checks, stable-base and promotion evidence; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-3",
    "attempt": 5,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "06acf932459ed82258b735e2851c22fc42415d3bfad34aac5ec17d2f5d2a3280",
    "observed": "Provider read-budget, held-run classification, trigger evidence, pagination and readiness-epoch selectors passed under race with branch-protection/ruleset unrestricted check normalization; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "provider-1",
    "attempt": 7,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "daf3b7693c0705e4223b0e8dfc73e222ae4bfa073147f02f14368553423b411d",
    "observed": "Provider-1 passed under race, including unique candidate selection, review/thread pagination, current-head approval identity, draft/ready predicates and incomplete-history rejection; changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ]
  },
  {
    "id": "provider-2",
    "attempt": 8,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "daf3b7693c0705e4223b0e8dfc73e222ae4bfa073147f02f14368553423b411d",
    "observed": "Provider-2 passed under race for current required success, optional failures, incomplete or unknown registration, older-head, pending and failed required checks; changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ]
  },
  {
    "id": "provider-3",
    "attempt": 6,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "daf3b7693c0705e4223b0e8dfc73e222ae4bfa073147f02f14368553423b411d",
    "observed": "Provider-3 safe selection, incomplete history, unsupported capability, bounded read and candidate schema regressions passed in the backendapp and GitHub race selectors; changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/03-provider-pre-rebase-results.json"
    ]
  },
  {
    "id": "provider-1",
    "attempt": 8,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "980dc5ae92520da729cec23edad13a09876a68fbf9d260117890ac06fad8485a",
    "command": "Provider-1 candidate, pagination, approval identity and selected predicate race selectors from Verification Current scoped Go race selectors and changed-file lint.",
    "observed": "Provider-1 passed under race, including unique candidate selection, review/thread pagination, current-head approval identity, draft/ready predicates and incomplete-history rejection; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "provider-2",
    "attempt": 9,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "980dc5ae92520da729cec23edad13a09876a68fbf9d260117890ac06fad8485a",
    "command": "Provider-2 required-check registration, head/promotion and optional-failure race selectors from Verification Current scoped Go race selectors and changed-file lint.",
    "observed": "Provider-2 passed under race for current required success, optional failures, incomplete or unknown registration, older-head, pending and failed required checks; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "provider-3",
    "attempt": 7,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "980dc5ae92520da729cec23edad13a09876a68fbf9d260117890ac06fad8485a",
    "command": "Provider-3 safe recovery/read-budget/provider capability race selectors and candidate schema tests from Verification Current scoped Go race selectors and changed-file lint.",
    "observed": "Provider-3 safe selection, incomplete history, unsupported capability, bounded read and candidate schema regressions passed in the backendapp and GitHub race selectors; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "provider-1",
    "attempt": 9,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "65f2972189cedb9909cacf43778ac992f109b832d94edfad7765a635d02d7c44",
    "command": "Provider-1 candidate, pagination, approval identity and selected predicate race selectors from Verification Current scoped Go race selectors and changed-file lint. Current scoped Go verification on the rebased tree.",
    "observed": "Provider-1 passed under race, including unique candidate selection, review/thread pagination, current-head approval identity, draft/ready predicates and incomplete-history rejection; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-2",
    "attempt": 10,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "65f2972189cedb9909cacf43778ac992f109b832d94edfad7765a635d02d7c44",
    "command": "Provider-2 required-check registration, head/promotion and optional-failure race selectors from Verification Current scoped Go race selectors and changed-file lint. Current scoped Go verification on the rebased tree.",
    "observed": "Provider-2 passed under race for current required success, optional failures, incomplete or unknown registration, older-head, pending and failed required checks; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-3",
    "attempt": 8,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "65f2972189cedb9909cacf43778ac992f109b832d94edfad7765a635d02d7c44",
    "command": "Provider-3 safe recovery/read-budget/provider capability race selectors and candidate schema tests from Verification Current scoped Go race selectors and changed-file lint. Current scoped Go verification on the rebased tree.",
    "observed": "Provider-3 safe selection, incomplete history, unsupported capability, bounded read and candidate schema regressions passed in the backendapp and GitHub race selectors; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-1",
    "attempt": 10,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "870dab43b97845efbb33d7505944842745984807407fcc102b35b284a672c67c",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Provider-1 passed under race, including unique candidate selection, review/thread pagination, current-head approval identity, draft/ready predicates and incomplete-history rejection; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-2",
    "attempt": 11,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "870dab43b97845efbb33d7505944842745984807407fcc102b35b284a672c67c",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Provider-2 passed under race for current required success, optional failures, incomplete or unknown registration, older-head, pending and failed required checks; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-3",
    "attempt": 9,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "870dab43b97845efbb33d7505944842745984807407fcc102b35b284a672c67c",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Provider-3 safe selection, incomplete history, unsupported capability, bounded read and candidate schema regressions passed in the backendapp and GitHub race selectors; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "provider-1",
    "attempt": 11,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "77865713c6c29e0b40b8de9a2ae1aeb2efa537554fe942599bbab5f42e1a987e",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Provider-1 passed under race, including unique candidate selection, review/thread pagination, current-head approval identity, draft/ready predicates and incomplete-history rejection; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  },
  {
    "id": "provider-2",
    "attempt": 12,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "77865713c6c29e0b40b8de9a2ae1aeb2efa537554fe942599bbab5f42e1a987e",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Provider-2 passed under race for current required success, optional failures, incomplete or unknown registration, older-head, pending and failed required checks; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  },
  {
    "id": "provider-3",
    "attempt": 10,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "77865713c6c29e0b40b8de9a2ae1aeb2efa537554fe942599bbab5f42e1a987e",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Provider-3 safe selection, incomplete history, unsupported capability, bounded read and candidate schema regressions passed in the backendapp and GitHub race selectors; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  }
]
```
