---
id: "01-filter-local-admission"
specification_version: 1
title: "Filter local admission outcomes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 01: Filter local admission outcomes

## Summary

Keep local scheduling delays out of Inbox health. Preserve the last provider observation until an actual recovery.

## In scope

- First add `TestInboxAttentionHealthLocalAdmission` using the existing service, clock and HTTP fixtures. Confirm the local case fails with a rate warning before changing production code.
- In `inboxOutcomeIgnored`, retain sentinel checks and `RetrySourceNone`. Use `errors.As` for wrapped `*AdmissionDeferredError` and skip `rateLimitBlockBackgroundPacing`, `rateLimitBlockBackgroundBusy` and `rateLimitBlockInteractiveWaiting` even with a deadline. Interactive priority also represents local contention.
- Keep primary, reserve, secondary, provider retry and unknown reason handling unchanged. Exercise joined local-only and mixed local/provider errors in the refresh error form.

## Out of scope

No changes to coordinator waits, retry admission, evidence freshness, UI or unrelated error classification.

## Acceptance

- A local wait alone leaves health ready and adds no retry deadline.
- A real limit retains its category, observation time and deadline through local waits and unrelated successes. A fresh same-target success clears it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/service_inbox_attention.go",
    "apps/backend/internal/github/service_inbox_health_test.go",
    "apps/backend/internal/github/service_inbox_refresh.go",
    "apps/backend/internal/github/service_inbox_refresh_test.go",
    "apps/backend/internal/github/controller_inbox_attention.go",
    "apps/backend/internal/github/controller_inbox_attention_test.go",
    "apps/backend/internal/github/rate_coordinator.go",
    "apps/backend/internal/github/rate_coordinator_test.go",
    "apps/backend/internal/github/rate_error.go"
  ],
  "scenarios": [
    {
      "id": "local-wait",
      "ac": ["AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12"],
      "owner": "01-filter-local-admission",
      "setup": "Seed a connected running task with an open linked PR and capture a healthy baseline.",
      "action": "Record each local reason with positive delay, future retry and conservative fallback, including wrapped pacing. Read the Inbox endpoint after each.",
      "expected": "HTTP 200, ready health, no category or retry deadline, unchanged completeness and no running task row.",
      "check": "TestInboxAttentionHealthLocalAdmission via GET /api/v1/github/inbox-attention?workspace_id=workspace, asserting response Health.RetryAt",
      "surfaces": []
    },
    {
      "id": "provider-recovery",
      "ac": ["AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12"],
      "owner": "01-filter-local-admission",
      "setup": "Seed two relevant targets. Record primary reset and secondary conservative fallback in separate cases on A, coalesced with a local pacing admission.",
      "action": "Advance the clock, record local pacing on A and success on B, read again after deadline expiry, then record success on A.",
      "expected": "The provider error in a joined local/provider result is retained. A stays degraded and rate limited with original timestamp and deadline through later local pacing and sibling success. Deadline expiry does not recover it; same-target success restores ready with no deadline.",
      "check": "TestInboxAttentionHealthLocalAdmission via GET /api/v1/github/inbox-attention?workspace_id=workspace, asserting Health.RetryAt after each transition",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the first command before and after the edit, then run the remaining checks from the repository root. Retain failing and passing output and decoded health assertions for both scenarios. The highest risk is losing a secondary limit because pacing shares its retry source. Compare the exact provider deadline before and after a shorter local delay. Proof ends at the API boundary, with no rendered changes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run '^TestInboxAttentionHealthLocalAdmission$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run '^Test(InboxAttention|RateCoordinatorNonBlockingBackgroundAdmission)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/github/service_inbox_attention.go apps/backend/internal/github/service_inbox_health_test.go
git diff --check
```

## Files likely touched

- `apps/backend/internal/github/service_inbox_attention.go`
- `apps/backend/internal/github/service_inbox_health_test.go`

## Dependencies

None.

## Risks

A blanket fallback exemption masks provider throttling. A synthetic success clears the previous failure. Keep the early return before any health write.

## Parallelism

sequential

## Inputs

[Requirement 001, criterion 12](../../specs/integrations/requirements/inbox-pr-attention.md) and [observation provenance](../../specs/integrations/system-design/inbox-pr-attention.md#observation-provenance-and-existing-polling). Reuse `inboxHealthAttempt`, `newInboxTestService` and the controller test router pattern.

## Results

```json
[
  {
    "id": "local-wait",
    "attempt": 1,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-test",
    "digest": "pre-fix input fingerprint not captured",
    "observed": "RED: the Inbox GET returned degraded health instead of ready for background_pacing, background_in_flight, and interactive_priority. The running task row remained hidden.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red.log": "18ac78dd17033fe44e0e98311c08efc43988638b4d0c6e81ba0bb05a5cfb54c4"
    },
    "verdict": "fail"
  },
  {
    "id": "local-wait",
    "attempt": 2,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty",
    "digest": "33d92ce95ddc97da2e5ffe14cb77fbb0a6fa9f62cf7231e2a364014dd7c16861",
    "observed": "GREEN: all three joined local deferrals left the GET response ready and complete, with no category, retry_at, or observed_at; running task rows remained hidden.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final2.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final2.log": "d1f93318e8d25066bc775467b3c1abe2ec0d1462ad3981ce5431a1ca74ae39a8",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final.log": "2db66a6f8e2f6f08794871297eef2ca695d776e0545d936284057098c43c6c34",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent.log": "bed1dfade32a010e28e30b08cdb13441fe49c8da4cbc926e6abdc7d9f91b7045",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Ignored only the three local admission reasons before recording health. One later build attempt could not find shared Go cache archives; after the archives reappeared, the final current-input test and adjacent checks passed."
  },
  {
    "id": "provider-recovery",
    "attempt": 1,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-test",
    "digest": "pre-fix input fingerprint not captured",
    "observed": "RED: after local pacing, the Inbox GET's observed_at advanced from the provider failure time to the local wait time, so the prior provider observation was not preserved.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red.log": "18ac78dd17033fe44e0e98311c08efc43988638b4d0c6e81ba0bb05a5cfb54c4"
    },
    "verdict": "fail"
  },
  {
    "id": "provider-recovery",
    "attempt": 2,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty",
    "digest": "33d92ce95ddc97da2e5ffe14cb77fbb0a6fa9f62cf7231e2a364014dd7c16861",
    "observed": "GREEN: primary reset and secondary conservative fallback retained their category, observed_at, and provider deadline through local pacing and sibling success; deadline expiry kept health degraded; same-target success restored ready with no deadline.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final2.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final2.log": "d1f93318e8d25066bc775467b3c1abe2ec0d1462ad3981ce5431a1ca74ae39a8",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-targeted-final.log": "2db66a6f8e2f6f08794871297eef2ca695d776e0545d936284057098c43c6c34",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent.log": "bed1dfade32a010e28e30b08cdb13441fe49c8da4cbc926e6abdc7d9f91b7045",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Kept provider-classified errors eligible for health writes, ignored local pacing before writing, and cleared the retained failure only after a same-target success."
  },
  {
    "id": "local-wait",
    "attempt": 3,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-mixed-final",
    "digest": "0663e121ae2755b4a8e0ffa7f4a650258927f22527964ec9a51badd66ac14b9e",
    "observed": "GREEN: all three local-only reasons leave ready health unchanged; the current run also validates mixed provider retention and true success handling.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final3.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent-final.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final3.log": "4b37cb1a6a42f9dc61ca384cb0d375b2a102bcd0dd80fc1e5f1b831c9f0b3eff",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent-final.log": "6da998fd51dacd1f423096e9d45fba6b7211cc1bb48be9062ca99a5daa809079",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof against the current input digest after adding mixed-error coverage and preserving nil success semantics."
  },
  {
    "id": "provider-recovery",
    "attempt": 3,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-test-mixed",
    "digest": "mixed regression input fingerprint not captured before the production change",
    "observed": "RED: a joined local pacing admission followed by a primary reset or secondary conservative provider limit left the GET response ready instead of preserving the provider failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red-mixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/red-mixed.log": "bd540cc37508b477e48dfba7d8834ee5244fe8dccece6c0ae92d48e57a8afbbb"
    },
    "verdict": "fail",
    "resolution": "The first recursive filter removed local causes from joined outcomes while retaining provider errors."
  },
  {
    "id": "provider-recovery",
    "attempt": 4,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-filter1",
    "digest": "intermediate input fingerprint not captured",
    "observed": "The first filter implementation retained the mixed provider failure but recorded an empty local-only remainder as a successful ready observation, so the provider recovery scenario still failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed.log": "56bf74d0a14f3f7fc6cecd7ab1cf1a8a1caaca391d1300e5523e5f58dc0a6856"
    },
    "verdict": "fail",
    "resolution": "Treat a fully filtered local-only error as ignored rather than as success."
  },
  {
    "id": "provider-recovery",
    "attempt": 5,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty-filter2",
    "digest": "intermediate input fingerprint not captured",
    "observed": "After correcting local-only filtering, the run still failed recovery because the same-target nil success was treated as ignored and the provider failure remained degraded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final2.log": "84c427385a48b676372d7f0496c5aa883c4c86d5486d5fa178395e08468e7ba0"
    },
    "verdict": "fail",
    "resolution": "Preserve the original nil input as a successful observation before filtering local causes."
  },
  {
    "id": "provider-recovery",
    "attempt": 6,
    "revision": "754bd756046be063af071afd2b78d68de628eb61+dirty",
    "digest": "0663e121ae2755b4a8e0ffa7f4a650258927f22527964ec9a51badd66ac14b9e",
    "observed": "GREEN: primary reset and secondary conservative fallback survive joined local pacing, later local waits and sibling success with their original category, observed_at and deadline. Deadline expiry keeps health degraded; same-target nil success restores ready.",
    "evidence": [
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final3.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent-final.log",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/green-mixed-final3.log": "4b37cb1a6a42f9dc61ca384cb0d375b2a102bcd0dd80fc1e5f1b831c9f0b3eff",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/adjacent-final.log": "6da998fd51dacd1f423096e9d45fba6b7211cc1bb48be9062ca99a5daa809079",
      "/root/.cache/kdev-control/runs/inbox-local-pacing-5958/lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Filter only local admission leaves before health classification, treat an empty filtered local outcome as ignored, and continue treating original nil as a successful provider observation."
  },
  {
    "id": "local-wait",
    "attempt": 4,
    "revision": "301581dd5c5b97a05338fdc2e256a80ca9b64856+dirty-review-correction",
    "digest": "55e7379eb76535cdb23ba18ed1e876ac55f37909ddddabcdcd1d6f06f4ec0a20",
    "observed": "PASS: The HTTP test reads InboxAttentionPage.Health from GET and verifies no local-only retry deadline. The scenario check now describes that response assertion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review5958-1797466562689/local-admission-review-fix.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review5958-1797466562689/local-admission-review-fix.log": "b4380248d344effd09194a589dca1ea768c338e831071b5982f81cbb5482b125"
    },
    "verdict": "pass",
    "resolution": "Removed the unsupported InboxAttentionRetryAt claim from the scenario check; the test's GET response assertions are unchanged."
  },
  {
    "id": "provider-recovery",
    "attempt": 7,
    "revision": "301581dd5c5b97a05338fdc2e256a80ca9b64856+dirty-review-correction",
    "digest": "55e7379eb76535cdb23ba18ed1e876ac55f37909ddddabcdcd1d6f06f4ec0a20",
    "observed": "PASS: The HTTP test reads InboxAttentionPage.Health from GET after each provider/local transition and verifies the retained RetryAt and same-target recovery. The scenario check now describes those response assertions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review5958-1797466562689/local-admission-review-fix.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review5958-1797466562689/local-admission-review-fix.log": "b4380248d344effd09194a589dca1ea768c338e831071b5982f81cbb5482b125"
    },
    "verdict": "pass",
    "resolution": "Removed the unsupported InboxAttentionRetryAt and direct ListInboxAttention readback claims; the existing HTTP response assertions are unchanged."
  }
]
```
