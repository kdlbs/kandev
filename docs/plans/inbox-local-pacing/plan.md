---
created: 2026-12-16
status: implemented
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
legacy_specs: []
---

# Implementation Plan: Keep local scheduling out of Inbox PR health

## Overview

[Issue #5958](https://github.com/kdlbs/kandev/issues/5958) reports a recurring GitHub rate warning for a running task with 13 PRs. Integrations owns the provider observations behind [Inbox PR attention](../../specs/integrations/requirements/inbox-pr-attention.md). The [existing design](../../specs/integrations/system-design/inbox-pr-attention.md#observation-provenance-and-existing-polling) already excludes local deferral from failure. Apply AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12 in one backend change.

## Scope

### In scope

Ignore local scheduling outcomes when recording health for monitored and refreshed PRs. Preserve real failures through local waits.

### Out of scope

No scheduling, quota policy, transport, API shape, persistence, client rendering or copy changes. Independently missing PR evidence can still make the section incomplete.

## Technical approach

Read-only reproduction at `754bd756046b` in `apps/backend/internal/github/`:

1. Acquire and release a background slot, then request it again within the one-second pace as in `TestRateCoordinatorNonBlockingBackgroundAdmissionDefersLocalPacing`. In `rate_coordinator.go`, a positive delay gives `background_pacing` a future `RetryAt` and `RetrySourceConservativeFallback` even with healthy quota.
2. Follow the pending watch through `recordInboxWatchOutcome` or the explicit refresh through `applyInboxRefreshStatuses` in `service_inbox_refresh.go`. Both reach `recordInboxSyncOutcome` in `service_inbox_attention.go`. The current admission check ignores only an empty retry source. Thus `inboxHealthFromError` assigns `degraded/rate_limited` and records the local deadline. Running hides the PR row but keeps the target relevant. Expiry alone cannot clear the record.
3. Filter the three local reasons in `inboxOutcomeIgnored` before recording. Leave provider classification and continuation intact. A skipped observation must never write success.

## Tests

AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12 maps to `TestInboxAttentionHealthLocalAdmission` in `apps/backend/internal/github/service_inbox_health_test.go`. Exercise positive delays and a real limit with the same fallback source. Retain the existing running-task and sibling deadline tests.

## E2E tests

Use the real Gin GET route over seeded service state in the regression for AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12. This covers the response consumed by desktop and phone. No layout or client logic changes. Existing browser coverage in `apps/web/e2e/tests/chat/inbox-pr-attention.spec.ts` (chromium) and `mobile-inbox-pr-attention.spec.ts` (mobile-chrome) exercises general recovery controls and cannot establish the origin of a deadline.

## Work orders

- [x] [Task 01: Filter local admission outcomes](task-01-filter-local-admission.md)

## Verification results

`TestInboxAttentionHealthLocalAdmission` failed on the expected health regressions before the production edit and passed after the filter. It reads the real Inbox GET route for local admission and provider recovery, including a joined local/provider result. The adjacent Inbox/rate coordinator suite, changed-file Go lint, formatting, diff check and package validation passed. The mixed-error correction exposed and fixed two test failures: treating an empty filtered local outcome as a recovery and treating a successful `nil` outcome as ignored. Both failed logs are retained. An earlier shared Go cache failure is retained; a later compile wait was interrupted by turn rollover, leaving an empty log that is not used as evidence.

Evidence is retained in `/root/.cache/kdev-control/runs/inbox-local-pacing-5958/`.

## Risks

Ignoring all fallback deadlines would suppress genuine secondary throttling. Overwriting a previous failure with ready would enable premature Retry.
