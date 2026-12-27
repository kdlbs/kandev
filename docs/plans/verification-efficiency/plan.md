---
created: 2026-12-19
status: implemented
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
legacy_specs: []
---

# Implementation plan for verification efficiency

## Overview

Reduce work performed on each full run while preserving distinct failure detection. Platform owns repository validation across local builds and CI. The [requirements](../../specs/platform/requirements/ci-performance.md) and [design](../../specs/platform/system-design/verification-efficiency.md) extend the existing [CI performance program](../ci-performance/plan.md). This package does not close its fifteen-minute goal or the [E2E rollout](../e2e-ci-efficiency/plan.md). Native toolchain and first-commit delivery evidence stay with their existing owners.

## Scope

Prioritize the shared sidebar reset and local packaging flags. Check all 23 frontend candidates, consolidate two browser setups, remove avoidable busy-turn delays, and prove any backend execution replacement. Evaluate scheduling and project placement independently. Exclude product changes, schema changes, host configuration edits, new capacity, trigger changes, unrelated deletions and publishing. No rendered interface changes or previews. Browser checks exercise existing surfaces.

## Technical approach

Start with 01 before changing browser case identities. Run 06, 02 and 05 independently as host resources permit. Then run 03 and 04 after 01, and 07 after 02. Use a single local suite at a time. Keep baseline reports outside Git. Prefer a bounded change to existing fixtures, setup lists, Make targets and workflow checks. Do not introduce a new scheduler.

The historical sample at b5d683e292 matched about 4,470 page cases per run against four other revisions. Two redundant requests per matching case suggest approximately 8,940 avoided requests. Count actual settings reads and writes in the normal setup block, including revision effects, before extrapolating. The 414-case baseline and 391-case filtered replay do not establish that deletion is safe. Each candidate needs a surviving regression check. Record the resulting inventory before benchmarking timing changes.

## Decisions

On 2026-12-19 the maintainer requested implementation after the audits, confirmed shared capacity of 60 jobs and identified local two-process tuning. Preserve existing budgets, the Go lock, platform diversity, database checks and real reaper waits. No increase to the 28 normal or six container shards. A candidate lacking equivalent proof stays in place. Never classify that as a measured improvement.

## Tests

Each linked order owns its commands and evidence. Run from repository root. In a fresh checkout install dependencies once with `(cd apps && pnpm install --frozen-lockfile)`. Use existing Go caches. Before edits capture baseline identities and outcomes. Run affected cases after restoration, record failed attempts, and include changed-file lint and formatting for touched code. Run `git diff --check` and the package checks below.

| Criterion suffix | Proof |
| --- | --- |
| 012.1 | 01 traces settings around testPage and compares default state with TestSidebarLayoutPatchIsScopedAndRevisionChecked |
| 012.2 | 02 keeper map and mutation checks, then 07 Vitest selection |
| 012.3 | 03 clarification and queue journeys with failure cleanup |
| 012.4 | 04 plan-shards, planned-subshards and Playwright discovery |
| 012.5 | 05 workflow contract faults and native race JSONL |
| 012.6 | 06 recursive Make probes in runtime-bundle.test.sh |
| 012.7 | 01 request counts, 04 scheduling, 05 execution ownership and 07 setup comparisons |

## E2E tests

Use one worker locally. Order 01 covers desktop and mobile sidebar recovery. Order 03 covers Chromium clarification and queue delivery and mobile-chrome edit, removal and clearing. Order 04 covers Chromium session removal and routing. Each owns its integrated evidence once. Keep all other projects and run selection intact.

## Work orders

- [x] [Task 01 — Remove the repeated sidebar reset](task-01-sidebar-reset.md)
- [x] [Task 02 — Consolidate repeated frontend assertions](task-02-frontend-cases.md)
- [x] [Task 03 — Share chat setup and release busy turns on observed state](task-03-chat-journeys.md)
- [x] [Task 04 — Distribute session removal journeys within the current matrix](task-04-session-scheduling.md)
- [x] [Task 05 — Require backend evidence before retiring repeat executions](task-05-backend-evidence.md)
- [x] [Task 06 — Preserve configured Go limits during runtime packaging](task-06-runtime-flags.md)
- [x] [Task 07 — Measure leaner Vitest environments for pure suites](task-07-vitest-setup.md)

## Verification results

All seven orders passed on 2026-12-19 after the design checkpoint. Retained
evidence lives under [evidence](evidence/), with per-scenario records in each
order's Results section. Web formatting, Oxlint, typecheck, e2e sleep ratchet,
spec lint and list-docs validation pass.

- 01: sidebar request trace 83 → 63 across 10 cases; 10 desktop + 10 phone
  sidebar cases, Go sidebar test and 19 API-client tests passed.
- 02: 24 focused files 414 → 391 tests; all 23 reversible keeper
  mutation proofs failed then passed after exact byte restoration; restored
  reviewed project mapping reran 391/391 tests.
- 03: 44 Chromium chat/queue cases and 29 unit tests passed; restored mobile
  queue chip tap verified by 9 mobile queue cases and 15 Chromium queue cases,
  including the full ten-row tap/scroll/edit/save/remove/clear sequence.
- 04: split experiment recorded 21/6/9 manifest and planner fallback, but
  fallback retained the original 36-case single-file layout because matched
  hosted pairs are unavailable; single-read settings capture/restore preserved,
  discovery 36 tests in 1 file, 48 planner tests and 36/36 browser cases passed.
- 05: complete-inventory owner checks and strict required SQLite root/descendant
  validation verified real static and full-shard evidence (4 required tests,
  307 SQLite child events) plus absent-package/descendant/skip cases; the
  owning normal shard also requires the exact durable retention stress test
  pass; 33 contract tests, 9 cache tests and the 82.15s normal retention case
  passed; poisoned exclusion runs only the unrelated case.
- 06: recursive runtime packaging keeps configured GOENV flags by default,
  forwards caller flags including explicit empty values, and passes the
  extended runtime-bundle contract test.
- 07: local Node trial recorded three matched pairs with lower medians
  (1.533→0.932s, 1.506→0.967s, 45.584→39.266s), but fallback retained the
  original browser/browser-locales allocation because qualifying hosted/loaded
  and runner-minute proof is unavailable; restored layout reran 78/78 tests.

Excluded or measured separately: hosted scheduling redistribution (04) and
hosted/loaded frontend timings (07) were not adopted; Go lint/module cache
policy changes (05, left unchanged) and release publication (06, not executed).

### CI follow-up

The hosted merge build exposed a Sprites WebSocket race, a workspace fixture
teardown failure and a cancelled E2E build while compiling Send Now. The mock
now consumes stdin EOF before exit. Workspace teardown stops agents while
storage is live. Completion checks execution ownership and terminal status
under the store lock. The POSIX Send Now target builds production sources,
the fixture and its leak guard, leaving full package coverage in backend CI.

Local verification included 100 race-enabled upload repetitions, ten runs of
the credential and shutdown cases, 28 E2E workflow checks and a compiled
fixture whose test list contains only TestSendNowNotDeliveredFixture.
The earlier package results predate the base merge. Renew review evidence
and check hosted CI on the updated draft before final delivery.

Review fixup keeps `go test` stderr in an uploaded diagnostics log so stdout
JSON evidence cannot fail on download diagnostics, and the backend contract
test compares the workflow and test SQLite store/capability expectations with
`requiredstores.Catalog()`. Eight targeted contract tests cover the stderr
fixture, upload artifact, catalog drift guard, owner inventory and descendants.

PR fixup also isolated E2E backends from real update polling and cached update
notification replay under `KANDEV_E2E_MOCK=true`, because the synthetic merge
with extended runner capacity exposed a live GitHub release alert during
unrelated mobile archive tests. The rebuild passed the previously failing
archive spec, updates-page/channel specs and preparation-attachments spec.
Workflow retention validation now requires the owning shard's exact durable
retention test pass as part of the 33-test contract suite.

## Measurement and rollback

Compare three matched baseline and candidate pairs for schedule or environment adoption. Record source and case maps, runner class, cache state, sample size, attempts, failures, retries, skips, runner-minutes, critical path, dependency waits, queue time and elapsed workflow time. Compare loaded and isolated runs. Use existing evidence if comparable. Hosted runs require separate authorization. Where unavailable, retain original placement and report the gap. A local fixture trace establishes request count only. Revert each unsuccessful experiment independently and rerun its baseline. Never mark blocked mandatory proof done.

## Package checks

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py handoff docs/plans/verification-efficiency --phase plan --json
git diff --check -- docs/specs docs/plans/verification-efficiency
```

## Risks

The shared reset can leak state, a combined browser flow can conceal a control failure, and a passing Go parent can hide a skipped child. Use the independent negative checks in 01, 03 and 05. Filenames affect timing history and flake tracking. An improved queue on a quiet day is insufficient evidence.
