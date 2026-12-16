---
id: "03-needs-you-integration"
title: "Surface PR work in Needs you and its count"
status: done
wave: 3
depends_on:
  - "02-attention-projection"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.1
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.2
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.3
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.6
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.7
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.8
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.14
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.15
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.16
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 03: Surface PR work in Needs you and its count

## Summary

Deliver the PR section and app-wide combined known count with independent question/PR reads. Preserve current question operations and explicitly represent incomplete sources before and after Inbox mounts.

## In scope

- Domain types/API/slice/controller using existing `SliceCreator` and generation/boot/error primitives and app-wide bridge; isolated local boot count seed and independent source cancellation/recovery budgets.
- Combined count/completeness selector used by the Needs you tab, desktop sidebar and phone navigation. Keep existing clarification selectors and sidecars unchanged.
- Grouped PR rows with reasons/stale context/provider links and `InboxOpenTaskLink`; bounded continuation with task/association-ID deduplication and visible incomplete sibling groups, independent loading/error states, and quiet incomplete marker. Task/PR/activity invalidation and scope fencing.
- Amend current clarification-only specs to apply their row/count invariants within Questions and reference the integration-owned PR contribution. Preserve Failed/History count isolation.
- Provider-boundary desktop/phone E2E and focused component/controller/store tests, localization/accessibility for this slice, and its public description in `docs/public/integrations.md`.

## Out of scope

Expanded connection/failure details and session hiding (task 04), PR mutations, new tabs or runtime flags, changes to question resolution.

## Acceptance

1. Boot, navigation, first-page/read rows and appended continuation agree on known count/completeness without needing Inbox to open first; partial sources never produce All caught up.
2. PR and question requests/errors/cancellation remain independent; workspace/auth changes and late boot/replies cannot leak or overwrite current-scope data. Read/approval does not clear remaining actions; fresh lifecycle/activity updates do.
3. Desktop/phone fixture tests exercise provider writes, reload/restart and independent source failure while the existing question-answer flow still resumes its agent; rendered composition matches UI-01/UI-03.

## ASCII UI preview

UI-01 (excerpt; [full previews](plan.md#ascii-ui-preview)); criteria 1, 7-8, 10, 16:

```text
Needs you [4] | Failed | History
Questions [1] ...                      [Answer]
Pull requests [3]
  Task title ...                    [Open task]
    repo #142 [Awaiting review]      [Open PR]
```

UI-03 phone excerpt: headings stack; row links/actions wrap on their own line. Preserve the section order and existing page scroll owner. Error leaves Questions available and adds the compact PR unavailable marker; task 04 owns expanded detail.

## Verification

Run from repository root. Install workspace dependencies once on a fresh checkout. New slice/controller/component paths below are planned deliverables. The build line matches the repository-managed E2E prerequisite targets; use the managed runner, not an unmanaged extra server.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/backendapp -run 'NeedsYouInbox|PRInbox' -count=1)
(cd apps/web && pnpm exec vitest run lib/state/slices/pr-attention hooks/domains/needs-you-inbox/use-pr-attention-controller.test.tsx lib/needs-you-inbox/attention-count.test.ts app/needs-you-inbox/needs-you-inbox-page-client.test.tsx components/needs-you-inbox/pr-attention-row.test.tsx lib/state/slices/needs-you-inbox/needs-you-inbox-slice.test.ts --reporter=dot)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run i18n:ratchet)
make build-backend build-backend-linux-helpers build-web-e2e build-e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --no-strict --shards 1 --project chromium -- chat/inbox-pr-attention.spec.ts chat/needs-you-inbox-answer.spec.ts chat/inbox-failed-tab.spec.ts)
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --no-strict --shards 1 --project mobile-chrome -- chat/mobile-inbox-pr-attention.spec.ts)
python3 scripts/lint-architecture.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The architecture lint command includes History isolation; never weaken it to share operational state. Map the E2E cases listed in the plan to criterion annotations. Use fixture clocks/events, not fixed sleeps.

## Files likely touched

- New `apps/web/lib/{types/pr-attention.ts,api/domains/pr-attention-api.ts,state/slices/pr-attention/}`
- New `apps/web/hooks/domains/needs-you-inbox/use-pr-attention-controller.ts` and tests; existing refresh coordinator mechanics
- New PR bridge/row/section files under `apps/web/components/needs-you-inbox/`
- `apps/web/app/needs-you-inbox/needs-you-inbox-page-client.tsx`, `components/app-sidebar/app-sidebar-primary-nav.tsx`, `components/navigation/mobile-sidebar-layout-navigation.tsx`
- New `apps/web/lib/needs-you-inbox/attention-count.ts` and tests; app-state/bootstrap/bridge registration and `apps/web/lib/ws/handlers/github.ts`
- `apps/backend/internal/backendapp/boot_state_routes.go` and new `boot_state_pr_attention_test.go`
- Existing Inbox requirements/design documents, affected locale catalogs and `docs/public/integrations.md`
- New `apps/web/e2e/tests/chat/{inbox-pr-attention.spec.ts,mobile-inbox-pr-attention.spec.ts}` and existing provider fixture helpers

## Dependencies

[Task 02](task-02-attention-projection.md) supplies the projection and safe health/read errors.

## Risks

Avoid duplicate app-shell mounts, a second interval, and shared error state. A task with one question and multiple PRs has two independently actionable rows, not one or one per PR. Zero-known incomplete is not healthy empty. The older mockups are superseded.

## Parallelism

`sequential`

## Inputs

[Client design](../../specs/integrations/system-design/inbox-pr-attention.md#client-composition-and-counts), UI-01/UI-03, web `AGENTS.md`, mobile-parity and current boot/controller/request-fencing tests. Changes to lifecycle delivery are read-only invalidation consumers; no agent start/stop ownership is introduced.

## Results

Implemented independent PR slice/controller/boot seed, Questions and Pull requests sections, combined app-wide known count, task-group continuation and localized desktop/phone presentation. Clarification sidecars, Failed/History and workflow behavior remain unchanged.

Verified: focused web selection (11 files, 109 tests), final changed row boundary tests (2 tests), typecheck, full web lint, i18n check/ratchet, and current E2E lint passed. Backend boot/Questions selection passed (4.708s), including unavailable-service isolation and missing-connection incomplete seed. Guarded Chromium passed 8/8 and mobile-chrome passed 2/2 without a freshness bypass. The provider journey checks badges before Inbox, grouped siblings, reading retention, head changes, backend restart/reload, one sibling closing before the last merges, retained links and unchanged task state/workflow/step. Legacy question answering, attachments, Quick Chat and Failed controls also passed.

The initial state-invariant browser failure exposed fixture auto-start on opening the task. The final fixture explicitly prepares an inert session, scopes/restores the existing auto-start-on-open preference, and retains the strict invariant assertion. No production behavior was changed for the fixture. [Integrated review and evidence](review.md#implementation-review-and-verification).
