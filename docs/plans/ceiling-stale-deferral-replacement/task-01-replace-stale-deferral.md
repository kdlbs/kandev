---
id: "01-replace-stale-deferral"
specification_version: 1
title: "Replace a stale stored launch"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.4
  - AC-AGENTS-SESSION-CEILING-001.16
system_design:
  - ../../specs/agents/system-design/session-ceiling-stale-deferral.md
---

# Task 01: Replace a stale stored launch

## Summary

A refused launch takes the deferral slot from a stored launch that the retry
sweep would drop. The stored launch is settled first.

## In scope

- Validate the conflicting record in `deferCeilingRefusal` after the admission
  lock is released.
- Claim the exact record, settle it through `dropCeilingDeferral`, and record
  the refusal again.
- Reuse the exact-identity claim of the explicit discard.

## Out of scope

- Queueing the step prompt when auto-start fails with a conflict.
- Changing which launches the retry sweep drops.

## Acceptance

- A stale stored launch settles once. The new launch is stored with its prompt
  and starts once when capacity frees.
- A valid, uncertain, claimed, or unsettled stored launch is not replaced, and
  the new caller receives `ErrCeilingLaunchConflict`. A valid legacy record can
  gain its workflow binding first, unless another dispatcher has claimed it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/ceiling_defer.go",
    "apps/backend/internal/orchestrator/ceiling_defer_stale_test.go",
    "apps/backend/internal/orchestrator/ceiling_entry.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/ceiling_replay.go",
    "apps/backend/internal/orchestrator/deferred_discard.go"
  ],
  "scenarios": [
    {
      "id": "replace-stale", "owner": "01-replace-stale-deferral",
      "ac": ["AC-AGENTS-SESSION-CEILING-001.16"], "surfaces": [],
      "setup": "Defer a resume for the gate session at a full ceiling, then commit the route of the next step.",
      "action": "Start the created session of the next step, sweep, free the slot, and sweep twice.",
      "expected": "The resume settles once, the start is stored with its prompt, and it launches once.",
      "check": "TestCeilingRefusalReplacesStaleDeferralAndLaunchesOnce"
    },
    {
      "id": "keep-stored", "owner": "01-replace-stale-deferral",
      "ac": ["AC-AGENTS-SESSION-CEILING-001.4", "AC-AGENTS-SESSION-CEILING-001.16"], "surfaces": [],
      "setup": "Store a resume that is valid, unreadable, claimed, unsettled, or reached under the admission lock.",
      "action": "Refuse a different launch for the same task.",
      "expected": "The stored record is unchanged and the caller receives the conflict.",
      "check": "TestCeilingRefusalKeepsStoredDeferral"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 ./internal/orchestrator -run 'Ceiling|DeferredLaunch|Discard|SessionOpenRecovery|SendNow' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

Under `apps/backend/internal/orchestrator/`: `ceiling_defer.go`,
`ceiling_replay.go`, `ceiling_entry.go`, `deferred_discard.go`,
`queue_send_now.go`, and `ceiling_defer_stale_test.go`.

## Results

```json
[
  {
    "id": "replace-stale",
    "attempt": 1,
    "revision": "d44ff5f185962394a0350f3ccf56cc17f06fb1d6+dirty",
    "digest": "4ce7d3aefe8d9e48ffd139598f44a31fa208528bc0da18e03d073c41fc9b9f68",
    "command": "cd apps/backend && go test -v -race -trimpath -tags fts5 ./internal/orchestrator -run 'Ceiling|DeferredLaunch|Discard|SessionOpenRecovery|SendNow' -count=1",
    "observed": "The resume settled once, the start was stored with its prompt, and it launched once with that prompt.",
    "evidence": [
      "~/.cache/kdev-control/runs/ceiling-stale-deferral/focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ceiling-stale-deferral/focused.log": "2157baf431c176b816410a4f108ac12908e0cf258166da46dbd3015c66eaa464"
    },
    "verdict": "pass"
  },
  {
    "id": "keep-stored",
    "attempt": 1,
    "revision": "d44ff5f185962394a0350f3ccf56cc17f06fb1d6+dirty",
    "digest": "4ce7d3aefe8d9e48ffd139598f44a31fa208528bc0da18e03d073c41fc9b9f68",
    "command": "cd apps/backend && go test -v -race -trimpath -tags fts5 ./internal/orchestrator -run 'Ceiling|DeferredLaunch|Discard|SessionOpenRecovery|SendNow' -count=1",
    "observed": "Every kept case returned the conflict and left the stored record unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/ceiling-stale-deferral/focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ceiling-stale-deferral/focused.log": "2157baf431c176b816410a4f108ac12908e0cf258166da46dbd3015c66eaa464"
    },
    "verdict": "pass"
  }
]
```
