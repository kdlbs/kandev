---
id: "05-review-fixes"
title: "Repair reviewed synchronization and recovery boundaries"
status: done
wave: 5
depends_on:
  - "04-status-disclosure"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.1
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.8
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.11
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.16
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 05: Repair reviewed synchronization and recovery boundaries

## Outcome and boundaries

Fix supported findings from the completed automated reviews of PR 5663 at 69590d9. Preserve the accepted issue scope, independent Questions, existing monitoring/admission owners, retirement consent, deterministic cursor and conservative head invalidation. No new scheduler, boot cache, closure acknowledgement, provider writes or credential mechanism. Restore the original issue’s earlier-head continuity requirement: retain one bounded provider-evidence snapshot, explicitly identify its earlier commit and stale status, and never treat it as current-head readiness. The published omission was disclosed but has no verified acceptance.

## Implementation order and invariants

1. Canonical persistence owns ordering. Merge evidence groups against the transaction-locked current row by their actual observation times and compatible identity/principal; stale identity observations cannot trigger terminal watch/feedback side effects. Workflow-only writes obey the same ordering. Explicit Restore still restores the association when provider facts are older.
2. Provider reads deduplicate targets, never their consumers. Deliver watched observations to every admitted association. Keep bounded URL-only inventory with the existing orphan-sweep owner. Failure marking uses known targets and current credential scope rather than the first workspace page.
3. Refresh owns per-target outcomes. Preserve successful REST and persistence results when a sibling fails or is absent; report only the failed targets, continue the batch, and clear health after a successful fallback. Retry deadlines survive temporary task activity, but disappear when their last relevant association is removed. Reuse exact-target association lookups instead of a second unbounded inventory.
4. Before head invalidation, retain one last-known evidence snapshot in the existing JSON owner. Keep current-head applicability strict. Projection can show prior human-action context only while the relevant current-head observation is unknown; qualify the earlier SHA and incomplete count. Fresh negative observations, queue/CI/automatic-only waiting, terminal/unlink and principal changes clear or suppress that context. No membership latch or general history.
5. Classification uses current queue membership to supersede historical removal. A removal can still require requeue after checks recover; avoid implying current checks failed. Keep a queue action reason until reentry or terminal/unlink. Derive observed-none from the effective check state; qualify the nil-override constructor issue rather than claiming ordinary REST callers are broken.
6. UI uses a cancellable one-shot deadline render, app locale for dates, and existing hidden-question controls regardless of PR content. Clear stale pagination errors and show Load more only with a usable cursor. Correct capture keys and fixture sequencing so browser evidence does not manufacture recovery.
7. Remove newly introduced inert branches/helpers and correct directly affected localization and documentation. Disposition optional/duplicate/unsupported findings without expanding scope.

The simpler alternative of refreshing each association separately would avoid consumer fanout bookkeeping but duplicate provider reads and bypass the existing batched owner. Retain one target read with canonical delivery to all consumers. Per-target result handling is needed for demonstrated partial failures; avoid a generic new retry framework.

## Verification and completion

Extend existing tests at real entry points: locked writers (including PostgreSQL), watched A plus linked B, mixed success/read failure/missing result/write failure, running-task cooldown, removed-target cleanup and credential-scoped staleness. Use existing fixtures; retain adjacent successful controls. Exercise Retry expiry without unrelated clicks and Questions Restore with PR work/unavailability. A dedicated mobile response fixture checks wrapping of the earlier-head label; canonical persistence and classification are verified through the backend service/store path, independently of that presentation fixture.

Iterate with focused race-enabled Go tests (`-trimpath -race -tags fts5`) and web tests. On stable inputs run changed-Go lint, SQL guard and store conformance for persistence changes, frontend typecheck/lint/i18n, documentation validation, then rebuild and run guarded desktop/phone journeys with fresh screenshots. Run the updated isolated application locally. Do not imply local checks establish hosted CI success.

Record a disposition for every available review thread, preserve review history with additive commits, push the PR branch, and refresh exact-head checks. Native upstream workflows require maintainer approval with current read-only credentials; handle executable feedback without calling missing checks clean. Any changed PR description needs technical-docs guidance and independent text review before publication.

## Results

Implementation and local verification are complete. PR publication and hosted checks are reported separately; this status does not establish merge readiness.

- The complete GitHub package passed with `-trimpath -race -tags fts5` and `KANDEV_TEST_POSTGRES_DSN` (99.772s). Coverage includes watched/linked consumers, legacy deduplication, locked group merges, older terminal observations, partial results, Restore, earlier-head continuity, source times and credential-scoped failures beyond the scan bound.
- SQLite/PostgreSQL store conformance passed with race detection (212.184s). SQL guard passed. Affected boot/activity integration tests passed with race detection: backendapp 4.293s and SQLite task repository 6.266s.
- Web typecheck, full web lint, i18n checks/ratchet and focused feature tests passed (53 tests; the final badge markup also passed its 2 row tests). The broad web run passed 32,818 tests and failed five assertions in four unchanged tooling files using macOS symlinked temporary paths. All 54 tests in those four files passed with `TMPDIR=/private/tmp`; the whole broad suite was not repeated after that environment correction.
- Fresh-artifact guarded Chromium 8/8 passed. After visual inspection found clipped commit qualification, a geometric regression failed against the fixed-height badge; the growing badge then passed the affected Chromium 2/2 and mobile Chrome 3/3 runs. Ten final light/dark feature captures retain all five scenario owners; representative images were visually inspected. The phone earlier-head image uses an explicit presentation response fixture, while the canonical persistence/classification case runs through the real service/store path.
- The rebuilt application ran separately at backend 48430 / web 47430 with the dev mock profile and Inbox enabled. A desktop/phone browser check verified one grouped task, two provider links and no horizontal overflow. No live GitHub credentials, production deployment or shared instance settings were changed.

### Follow-up after merging main

The boot seed scans at most 200 candidates within a 200 ms read deadline. If the scan reaches its limit with zero known items, the badge shows incomplete coverage. The app-wide controller loads the regular page.

The watched REST fallback applies one provider result to all consumers. Health clears after a successful write and stays degraded if a consumer write fails. A regression injects a persistence error and verifies that the sibling watch still receives the result.

Web lint, typecheck, and 181 focused Vitest tests passed. The selection covered the Inbox controller, page, badge, and slice, including continuation and a zero-count partial boot seed.

The focused GitHub package tests passed with `go test -trimpath -tags fts5 ./internal/github -run 'Inbox|PATClient_GetPR|PRWatch.*(Fallback|Feedback)' -count=1`. The shared compiler queue delayed the local race build, so that attempt stopped during compilation. Hosted CI supplies the race check for the PR.

The built orchestrator test fixture passed `-test.run '^TestCIAutomationMergeQueueRecovery' -test.count=1`. Both desktop Inbox tests and all three phone Inbox tests passed through the managed host runner with retries disabled. The desktop recovery test now supplies a mock provider response and verifies the stored PR closure after the user selects Retry.

## Broader verification limits

`make test-backend` was attempted and stopped after failures in unchanged native/runtime suites, including a Go `signal_recv: inconsistent state` runtime failure, process-identity/containment failures, a TLS fixture connection reset and other native lifecycle/API cases. It is a failed/incomplete broad run, not a full backend pass or proof that every failure is independent of this patch. The complete affected GitHub package and selected integration paths passed separately.

`make test-cli test-scripts` passed CLI and many script checks but failed the unchanged `dev-prod-db-path.test.sh` Make-variable-home case on local GNU Make 3.81. No unrelated runtime/Make fixes were added. Upstream required CI and maintainer approval remain separate gaps; local focused evidence cannot replace those checks.
