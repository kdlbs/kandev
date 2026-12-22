---
id: "04-status-disclosure"
title: "Add quiet connection and recovery disclosure"
status: done
wave: 4
depends_on:
  - "03-needs-you-integration"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.8
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.11
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.13
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.14
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.16
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 04: Add quiet connection and recovery disclosure

## Summary

Explain PR status gaps inline with the existing notice vocabulary, appropriate Settings/Retry actions and session-lifetime hiding. Keep a compact incomplete-status marker available after the explanation is hidden.

## In scope

- One local `PRAttentionStatusNotice` composition of current UI primitives; typed connection/auth/temporary/rate-limit states, safe Details, Settings capability/route and Retry admission feedback.
- Scoped sessionStorage explanation preference using existing `getSessionStorage`/`setSessionStorage`/`removeSessionStorage` helpers (user/workspace/notice class), mount-local fallback and explicit reopen control; no server preference.
- Retry calls the task-02 refresh API, coalesces at the existing request owner, retains the backend provider deadline independently of successful local-list reads and rechecks it before every manual/remount refresh POST, and rereads canonical local projection; accepted request and elapsed time cannot clear failure by themselves.
- Localized accessible desktop/phone composition and integration/public docs; extend existing feature E2E files with configuration/auth/rate-limit/local-error/hide/recovery coverage.

## Out of scope

Permanent suppression, closure acknowledgement, popups/toasts, a generic banner framework, raw provider-body display or a new polling/retry scheduler.

## Acceptance

1. Config/auth states offer a valid permitted workspace Settings route; temporary failure offers safe category/Details and rate-aware Retry; successful local GET must not clear provider cooldown. A healthy workspace credential works without personal GitHub auth. Auth failure cannot break Questions.
2. Hide persists only the explanation within its scoped browser-tab session, survives remount/reload, safely falls back without storage, and leaves a keyboard/touch-accessible marker/reopen action. Membership/count and other users remain unchanged.
3. Provider and local read-failure E2E cases prove incomplete counts stay qualified until observed recovery, retries obey deadlines/coalesce, details contain no raw credential-bearing provider errors, and phone/light/dark composition follows UI-02/UI-03.

## ASCII UI preview

UI-02 (excerpt; [full previews](plan.md#ascii-ui-preview)); criteria 8, 10-14, 16:

```text
Pull requests [! Status unavailable]       [Details]
  Rate limited. Retry after 14:30.
  Last known status: 14:25.
  [Retry (disabled until 14:30)] [Hide]
```

When hidden, only the first line remains. Missing/broken configuration uses Settings. UI-03 phone keeps the same order and wraps controls; no horizontal scroller or popup. Hiding returns focus to Details and never removes the marker.

## Verification

Run from repository root with task-03 dependencies/build available. Rebuild affected E2E artifacts once after the final integrated changes before running both projects. Do not repeat backend proof unless backend code changed in this work order.

```bash
(cd apps/web && pnpm exec vitest run components/needs-you-inbox/pr-attention-status-notice.test.tsx hooks/domains/needs-you-inbox/use-pr-attention-controller.test.tsx lib/needs-you-inbox/pr-attention-notice-preference.test.ts components/github/github-rate-limit.test.tsx --reporter=dot)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run i18n:ratchet)
make build-backend build-backend-linux-helpers build-web-e2e build-e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --no-strict --shards 1 --project chromium -- chat/inbox-pr-attention.spec.ts)
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --no-strict --shards 1 --project mobile-chrome -- chat/mobile-inbox-pr-attention.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Capture the required desktop/phone/light/dark states once during these runs. Public-doc validation may require its documented environment; record a failure or missing prerequisite, never silently skip. Run documentation-coverage preflight against the complete changed work-order/spec set using `.github/scripts/pr-docs.cjs` → `validateCoverage({ changedFiles, fileContents })`; include every referenced plan, work order, requirement and design in `fileContents` before publication; no live workflow/status write is part of this task.

## Files likely touched

- New `apps/web/components/needs-you-inbox/pr-attention-status-notice.tsx` and tests
- New `apps/web/lib/needs-you-inbox/pr-attention-notice-preference.ts` and tests, using current local-storage helper conventions
- PR controller/API/slice status plumbing introduced in tasks 02/03
- All affected `apps/web/src/locales/*/needsYouInbox.json`/`github.json` catalogs and pseudo generation
- `apps/web/e2e/tests/chat/{inbox-pr-attention.spec.ts,mobile-inbox-pr-attention.spec.ts}`
- `docs/public/integrations.md` and the relevant task/Inbox explanation; owning requirements/design/plan results

## Dependencies

[Task 03](task-03-needs-you-integration.md) supplies independently usable sections and counts. Task 02 owns typed health and retry transport.

## Risks

Do not reuse a per-task sessionStorage key for workspace-wide notices or inherit another user's hidden preference. Existing discovery health covers branch search, not every status read. A retry button must not call quota refresh and claim PR recovery.

## Parallelism

`sequential`

## Inputs

[Disclosure design](../../specs/integrations/system-design/inbox-pr-attention.md#connection-failure-and-retry-disclosure), UI-02/UI-03, `NotAuthenticatedNotice`, `GitHubPRDiscoveryHealthWarning`, `PRMergeAccessNotice`, `SessionDeliveryStorageNotice` and its storage/remount tests, plus `ApiError.retryAfterSeconds` and existing coordinator admission semantics.

## Results

Implemented compact status/Details, context-sensitive Settings, deadline-aware Retry, session-scoped explanation hiding and keyboard/touch focus. Missing/invalid connection and local-read failure remain independent of Questions. A successful request or elapsed deadline alone does not clear the disclosure.

Focused notice/storage/controller tests, typecheck, full web lint, localization guards and documentation validation passed. Guarded Chromium 8/8 and mobile-chrome 2/2 passed with asset capture enabled. The browser checks cover a real answerable question during PR GET failure, hide/reload/reopen, real connection configuration/auth states and Settings route, a controlled HTTP429 Retry-After response, retained failure after clock advancement, and restored connection status. Provider-target failure/recovery, retained stale facts and cross-target deadlines are verified at the backend/service boundary rather than claimed as live GitHub browser evidence.

Eight actual light/dark desktop/phone screenshots were captured; rows and disclosure were visually inspected. The phone checks assert wrapping, no horizontal page overflow, 44px controls, tap navigation and focus restoration. A separate isolated dev instance was also launched and inspected at ports 48429/47429 using mock GitHub data. [Integrated review and evidence](review.md#implementation-review-and-verification).
