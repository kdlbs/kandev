---
id: "05-e2e-git-sync"
specification_version: 1
title: "E2E git sync journeys"
status: done
wave: 4
depends_on: ["02-workflow-sync-git", "03-prompt-sync-git", "04-settings-ui-git-source"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
acceptance_criteria:
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
---

# Task 05: E2E git sync journeys

## Summary

Prove the integrated package end to end in the browser: the Git tab journey
for Workflow Sync and Prompt Sync on desktop and phone, save payloads,
sync-now results, credential redaction, and cross-service cache isolation.
This is the package's integrated journey work order; backend mechanics stay
owned by tasks 01-03.

## In scope

- `apps/web/e2e/tests/workflow/workflow-sync-git.spec.ts` (chromium):
  Git tab, URL validation, save payload, **Sync now**, status, provider
  switch warning — mirrors `workflow-sync-gitlab.spec.ts` API interception
  patterns.
- `apps/web/e2e/tests/settings/prompt-sync-git.spec.ts` (chromium): Git tab
  + credential fields + configured-state redaction + sync result.
- `apps/web/e2e/tests/workflow/mobile-workflow-sync-git.spec.ts` and an
  extension of `tests/settings/mobile-prompt-sync.spec.ts` (mobile-chrome):
  phone composition, touch targets, no horizontal overflow.
- One integrated scenario exercising both services concurrently against
  different git sources (cache isolation, independent statuses).
- Helpers reused from `e2e/helpers/prompt-sync` and the workflow-sync
  helpers; no new global fixtures.

## Out of scope

- Backend unit/integration coverage (tasks 01-03). Real network hosts: the
  journeys run against intercepted/mocked API responses consistent with the
  existing sync E2E suites; a live Azure DevOps run is optional manual
  validation, not a shipped gate.

## Acceptance

- Desktop chromium: both dialogs complete the Git journey — select tab,
  enter URL, optional credential, save, sync, observe synced state, see
  "credential configured" on readback; invalid URLs block save with the
  inline error.
- Mobile chrome: same journeys with the phone composition; inputs are
  touch-sized; the page has no horizontal overflow; the provider tabs stay
  one row.
- Integrated: Workflow Sync and Prompt Sync configured with different git
  URLs sync concurrently and independently; neither sees the other's cache
  or status.
- All new specs pass in CI-shaped runs; existing sync E2E specs stay green.

## Scenarios

```json
{"version":1,"inputs":["apps/web/e2e/tests/workflow/workflow-sync-git.spec.ts","apps/web/e2e/tests/settings/prompt-sync-git.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-sync-git.spec.ts","apps/web/e2e/tests/settings/mobile-prompt-sync.spec.ts","apps/web/e2e/helpers/prompt-sync.ts"],"scenarios":[{"id":"e2e-workflow-git-journey-desktop","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5","AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2"],"owner":"05-e2e-git-sync","setup":"chromium project; API interception serving a git sync config + sync result","action":"open Workflow Sync settings, select Git, enter an HTTPS URL, save, Sync now, observe status; enter an ssh:// URL and save; enter a plain http:// URL; then reopen the saved config","expected":"HTTPS and ssh:// save with provider=git + repo_url; plain http:// blocked inline; status shows synced workflows; readback shows repo_url and credential-configured note without a token; provider switch shows the replacement warning","check":"pnpm --dir apps/web e2e:raw --project=chromium tests/workflow/workflow-sync-git.spec.ts","surfaces":["desktop"]},{"id":"e2e-prompt-git-journey-desktop","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3","AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1"],"owner":"05-e2e-git-sync","setup":"chromium project; API interception serving a git prompt sync config","action":"open Prompt Sync settings, select Git, enter URL + credentials, save, Sync now; reopen the config","expected":"prompts reconcile per intercepted result; credential fields show configured state, never a token; editing without re-entering credentials sends no token fields","check":"pnpm --dir apps/web e2e:raw --project=chromium tests/settings/prompt-sync-git.spec.ts","surfaces":["desktop"]},{"id":"e2e-git-journey-mobile","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5","AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3"],"owner":"05-e2e-git-sync","setup":"mobile-chrome project (Pixel-class viewport)","action":"run the Git-tab journeys for both dialogs on phone","expected":"tabs render one row; inputs touch-sized; no document horizontal overflow; save and sync succeed; credential fields usable on touch","check":"pnpm --dir apps/web e2e:raw --project=mobile-chrome tests/workflow/mobile-workflow-sync-git.spec.ts tests/settings/mobile-prompt-sync.spec.ts","surfaces":["mobile"]},{"id":"e2e-git-cross-service-isolation","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2","AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2"],"owner":"05-e2e-git-sync","setup":"chromium project; two git sources (different URLs) configured in Workflow Sync and Prompt Sync","action":"trigger both syncs; inspect statuses and synced entities","expected":"each service reports its own source/status; no cross-contamination of entries, warnings, or cache state","check":"pnpm --dir apps/web e2e:raw --project=chromium tests/workflow/workflow-sync-git.spec.ts tests/settings/prompt-sync-git.spec.ts","surfaces":["desktop","mobile"]}]}
```

## Lifecycle evidence

- Entry paths (applicable): UI save, **Sync now**, and readback exercise the
  same API contract as the backend paths — all four scenarios above.
- Concurrent or merged work (applicable): two services on different git
  sources run concurrently — `e2e-git-cross-service-isolation`.
- Pause/resume, restart/recovery, duplicate/stale delivery, ownership
  changes: excluded here — owned by tasks 02/03 backend lifecycle scenarios;
  the browser cannot observe them without duplicating that coverage.

## Verification

```bash
pnpm --dir apps/web e2e:raw --project=chromium tests/workflow/workflow-sync-git.spec.ts tests/settings/prompt-sync-git.spec.ts
pnpm --dir apps/web e2e:raw --project=mobile-chrome tests/workflow/mobile-workflow-sync-git.spec.ts tests/settings/mobile-prompt-sync.spec.ts
pnpm --dir apps/web run lint:e2e-sleeps
```

Run the full sync suites (`tests/workflow/workflow-sync-gitlab.spec.ts`,
`tests/settings/prompt-sync.spec.ts`) once before finishing to prove no
regression.

## Files likely touched

- `apps/web/e2e/tests/workflow/workflow-sync-git.spec.ts` (new)
- `apps/web/e2e/tests/settings/prompt-sync-git.spec.ts` (new)
- `apps/web/e2e/tests/workflow/mobile-workflow-sync-git.spec.ts` (new)
- `apps/web/e2e/tests/settings/mobile-prompt-sync.spec.ts` (extend)
- `apps/web/e2e/helpers/` (shared helpers if needed)

## Dependencies

- `02-workflow-sync-git`, `03-prompt-sync-git`, `04-settings-ui-git-source`
  (all surfaces must exist; this is the package's final integrated order).

## Risks

- Interception-based E2E can drift from the real backend payloads; keep the
  intercepted fixtures aligned with the handler tests in tasks 02/03.
- Mobile spec runtime: keep the new mobile journey focused to stay within
  the E2E resource budget.

## Parallelism

sequential (final order; runs after 02-04 land)

## Inputs

- Tasks 01-04 outputs; `workflow-sync-gitlab.spec.ts` and
  `e2e/helpers/prompt-sync` patterns; `apps/web/e2e/README.md` run
  commands.

## Results

Done. Four journeys shipped as browser-level API interception fixtures
(`e2e/helpers/git-sync-intercept.ts`): the real backend is untouched, so the
journeys prove the browser contract (save payloads, write-only credential
redaction, sync statuses, cross-service isolation) deterministically while
the backend mechanics stay owned by tasks 02/03.

- `tests/workflow/workflow-sync-git.spec.ts` (2 tests): Git tab journey
  (plain `http://` blocked inline, HTTPS + `ssh://` saves with
  `provider=git` + `repo_url`, credential fields sent only when typed,
  readback shows `git_credential_configured` without a token, provider
  switch warning) and the cross-service isolation scenario (Workflow Sync
  and Prompt Sync on different git sources, independent statuses,
  independent sync counts, no cross-contamination of warnings or URLs).
- `tests/settings/prompt-sync-git.spec.ts` (1 test): Git tab journey with
  check-before-save, incomplete-credential gating, save ran one sync plus
  Sync now adds another, credential-free edit sends no credential fields,
  stored credential survives.
- `tests/workflow/mobile-workflow-sync-git.spec.ts` (1 test) and the
  extension of `tests/settings/mobile-prompt-sync.spec.ts` (1 test):
  phone journeys with taps, touch-sized inputs (44px), provider tabs on one
  row inside the viewport, no horizontal overflow.
- TDD: red run failed on the missing `${idPrefix}-url-invalid` testid
  (log preserved at `/tmp/opencode/task05/red-workflow-git.log`); the
  testid was added to `RepoUrlField` as stable scaffold, then green.
- Verification: desktop check command 3/3, mobile check
  command 6/6 (incl. 4 pre-existing mobile prompt-sync tests), regression
  `workflow-sync-gitlab.spec.ts` + `prompt-sync.spec.ts` 11/11,
  `lint:e2e-sleeps` and oxlint clean, web lint + typecheck clean. Full
  vitest suite: 35931 passed, 4 skipped, 1 failed of 35936. The single
  failure is `e2e/helpers/seed-repository-origin.test.ts`: it expects
  git's "cannot lock ref" wording while host git 2.53.0 reports
  "reference already exists". Pre-existing and unrelated: it fails
  identically on the unmodified tree (verified by stashing this task's
  changes), and no file in this diff is imported by it.
- Deviation: the interception helper is a new shared helper (the work
  order anticipated helpers under `e2e/helpers/`); no new global fixtures.
