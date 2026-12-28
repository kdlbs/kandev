---
id: "02-feedback-persistence"
specification_version: 1
title: "Persist feedback outside the shared read"
status: done
wave: 2
depends_on: ["01-lock-safe-status-apply"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4
system_design:
  - ../../specs/integrations/system-design/github-connection-availability.md
---
# Task 02: Persist feedback outside the shared read

## Summary

Stop a pull request feedback read from waiting for itself or for an operation that
waits for it. Keep provider reads coalesced, and update linked tasks after the
shared read returns.

## In scope

- Resolve stored workflow reasons inside the `getPRFeedback` closure.
- Keep the raw provider feedback in a local variable of the fetching caller.
- Run `persistPRFeedbackState` once after the closure, with the raw feedback and the
  derived `fetchCtx`, after a second `requireGitHubOperationCurrent` check.
- Regressions for self-join, a lock holder that joins a read, and joined readers.

## Out of scope

- Cache lifetime, keys, provider calls, feedback payloads and event delivery.

## Acceptance

- A synchronous subscriber that requests the same feedback returns, and the outer
  read completes, for PAT and CLI connections.
- A workspace lock holder can join an in-flight read without blocking either caller.
- One provider read persists the raw observation once and returns resolved workflow
  reasons to the fetching, joined and cached callers.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6397.json",
    "apps/backend/internal/github/AGENTS.md",
    "apps/backend/internal/github/service_automation_auth.go",
    "apps/backend/internal/github/service_enterprise_hosts.go",
    "apps/backend/internal/github/service_pr.go",
    "apps/backend/internal/github/service_pr_feedback_sync.go",
    "apps/backend/internal/github/service_pr_feedback_sync_test.go",
    "apps/backend/internal/github/service_pr_watch.go",
    "apps/backend/internal/github/ttl_cache.go"
  ],
  "scenarios": [
    {
      "id": "feedback-self-join",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4"],
      "owner": "02-feedback-persistence",
      "setup": "PAT and CLI workspaces; linked task PR with older state; subscriber requests the same feedback on github.task_pr.updated",
      "action": "read feedback whose provider state changes the linked row",
      "expected": "the event fires, both reads return, the row is updated and the provider is called once",
      "check": "TestPRFeedbackReadDoesNotJoinItself",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "feedback-lock-holder",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4"],
      "owner": "02-feedback-persistence",
      "setup": "PAT and CLI workspaces; a gated provider read is in flight",
      "action": "take the workspace mutation, join the read with its context, then open the gate",
      "expected": "the holder returns and unlocks, then the fetching caller persists and returns",
      "check": "TestPRFeedbackReadDoesNotBlockWorkspaceHolder",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "feedback-raw-persistence",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4"],
      "owner": "02-feedback-persistence",
      "setup": "a gated provider read with an ambiguous workflow reason; one linked row has verified evidence and another does not",
      "action": "start several readers of the same feedback, open the gate, then read again from the cache",
      "expected": "one provider call and one persistence pass; every reader gets the resolved reason; the row without evidence keeps the raw reason",
      "check": "TestPRFeedbackJoinedReadersPersistOnce plus the existing DoesNotWritePromotedReasonToOtherRows and CachedFeedbackKeepsResolvedReason cases",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the self-join and lock-holder tests first. They must fail on the current code
for both connection sources. Bound every wait, and assert that the update event fired
so the self-join case cannot pass without exercising the subscriber.

The joined-readers case and these existing cases guard current behavior, so they pass
before and after the change:

- `TestGetPRFeedbackForWorkspace_DoesNotWritePromotedReasonToOtherRows`
- `TestGetPRFeedbackForWorkspace_CachedFeedbackKeepsResolvedReason`

Confirm that the first one fails if persistence receives the resolved feedback. Count
persistence passes at the task-row write, not by update events: a repeated identical
write publishes nothing. Late readers can hit the cache instead of joining, which
must give the same result.

From the repository root, run:

```bash
(cd apps/backend && go test -trimpath -race ./internal/github -run 'TestPRFeedbackReadDoesNotJoinItself|TestPRFeedbackReadDoesNotBlockWorkspaceHolder|TestPRFeedbackJoinedReadersPersistOnce|TestGetPRFeedbackForWorkspace_DoesNotWritePromotedReasonToOtherRows|TestGetPRFeedbackForWorkspace_CachedFeedbackKeepsResolvedReason' -count=10)
(cd apps/backend && go test -trimpath ./internal/github -count=1)
(cd apps/backend && go vet -trimpath ./internal/github)
git diff --check
```

## Files likely touched

- `apps/backend/internal/github/service_pr.go`
- `apps/backend/internal/github/service_pr_feedback_sync.go`
- `apps/backend/internal/github/service_pr_feedback_sync_test.go`

## Dependencies

Task 01. The PAT lock-holder case needs credential re-entry.

## Risks

- Joined callers can return before linked rows are updated. Do not add a wait for
  them: that would restore the hang.
- The cache must retain resolved feedback, and persistence must receive the raw
  observation. Swapping them leaks one task's verified reason to another.

## Parallelism

`sequential`

## Inputs

- System design, Shared feedback reads.
- Existing persistence cases in `service_pr_feedback_sync_test.go`.

## Results

```json
[
 {
  "id": "feedback-self-join",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "78877e00526bdd3c20b6a49df4cbb58e93c7b6a5faff5aa309a66b8c52cc44ff",
  "observed": "PAT and CLI outer and nested reads returned with one provider call. Both blocked before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task02-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task02-race.log": "4874f2fd2b420f8d0dae69976e1d305a16542a6ad134be975d8be2f568db4a93",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "feedback-lock-holder",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "78877e00526bdd3c20b6a49df4cbb58e93c7b6a5faff5aa309a66b8c52cc44ff",
  "observed": "PAT and CLI lock holder and fetching reader both finished. Both blocked before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task02-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task02-race.log": "4874f2fd2b420f8d0dae69976e1d305a16542a6ad134be975d8be2f568db4a93",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "feedback-raw-persistence",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "78877e00526bdd3c20b6a49df4cbb58e93c7b6a5faff5aa309a66b8c52cc44ff",
  "observed": "One provider call, one write per linked row, resolved reason for every reader and raw reason on the row without evidence. Persisting in every reader produced 10 writes and failed.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task02-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task02-race.log": "4874f2fd2b420f8d0dae69976e1d305a16542a6ad134be975d8be2f568db4a93",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "feedback-self-join",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "2fb2e9d655ed9b8be80bbeb3bf1751624c742c354b86849623c46c58e567fe6f",
  "observed": "PAT and CLI outer and nested reads returned with one provider call. Both blocked before the fix. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log": "831ea176e26c2486f3b9f2cedfdd228de30de5ab7fe550b457679deeb8297806"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "feedback-lock-holder",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "2fb2e9d655ed9b8be80bbeb3bf1751624c742c354b86849623c46c58e567fe6f",
  "observed": "PAT and CLI lock holder and fetching reader both finished. Both blocked before the fix. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log": "831ea176e26c2486f3b9f2cedfdd228de30de5ab7fe550b457679deeb8297806"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "feedback-raw-persistence",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "2fb2e9d655ed9b8be80bbeb3bf1751624c742c354b86849623c46c58e567fe6f",
  "observed": "One provider call, one write per linked row, resolved reason for every reader and raw reason on the row without evidence. Persisting in every reader produced 10 writes and failed. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task02.log": "831ea176e26c2486f3b9f2cedfdd228de30de5ab7fe550b457679deeb8297806"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "feedback-self-join",
  "attempt": 3,
  "revision": "5e5b07a635",
  "digest": "7533f34ada140c027c06800a6ca77758dbd7e6891f2448a116f21b031fbca20a",
  "observed": "PAT and CLI outer and nested reads returned with one provider call. Both blocked before the fix. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log": "255c5baf1d646c020936dd2ba0a8131a07cebaec994b40df1907bd78973886f8"
  },
  "verdict": "pass",
  "resolution": "Declared the guidance and changelog files as inputs, then reran the checks."
 },
 {
  "id": "feedback-lock-holder",
  "attempt": 3,
  "revision": "5e5b07a635",
  "digest": "7533f34ada140c027c06800a6ca77758dbd7e6891f2448a116f21b031fbca20a",
  "observed": "PAT and CLI lock holder and fetching reader both finished. Both blocked before the fix. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log": "255c5baf1d646c020936dd2ba0a8131a07cebaec994b40df1907bd78973886f8"
  },
  "verdict": "pass",
  "resolution": "Declared the guidance and changelog files as inputs, then reran the checks."
 },
 {
  "id": "feedback-raw-persistence",
  "attempt": 3,
  "revision": "5e5b07a635",
  "digest": "7533f34ada140c027c06800a6ca77758dbd7e6891f2448a116f21b031fbca20a",
  "observed": "One provider call, one write per linked row, resolved reason for every reader and raw reason on the row without evidence. Persisting in every reader produced 10 writes and failed. Rechecked after PR review changes.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix2-task02.log": "255c5baf1d646c020936dd2ba0a8131a07cebaec994b40df1907bd78973886f8"
  },
  "verdict": "pass",
  "resolution": "Declared the guidance and changelog files as inputs, then reran the checks."
 }
]
```
