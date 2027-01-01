---
id: "01-reconcile-commits-from-head"
title: "Reread session commits when Git status reports an unseen HEAD"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GIT-REFRESH-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.5
system_design:
  - ../../specs/platform/system-design/git-refresh-continuity.md
---

# Task 01: Reconcile Commit History From Git HEAD

## Summary

Fix [issue #5811](https://github.com/kdlbs/kandev/issues/5811) for the confirmed Changes case. An accepted Git status whose HEAD is new and absent from the cached commits bumps the environment's commits refetch trigger. Root cause: see the [plan](plan.md#root-cause).

## Scope

- Add the pure helper `shouldReconcileCommits` and the repository-scoped HEAD comparison in the `status_update` path of `apps/web/lib/ws/handlers/git-status.ts`. Capture the previous HEAD before `setGitStatus` and act only on an accepted complete snapshot.
- Add `bumpEnvironmentCommitsRefetch(environmentId)` to the session-runtime slice and its types. `bumpSessionCommitsRefetch` resolves the environment and delegates to it.
- Detect a live commit whose parent neither continues nor amends the cached repository head and bump the same trigger.
- Fence commit snapshot settlement against live commit mutations so an in-flight read cannot overwrite a newer row.
- Exclusions: backend, wire format, sidebar, top bar, session state, and any timer or polling.

## Acceptance

1. A cached empty history plus a status with a new, uncached HEAD increments the environment trigger. A remounted Changes consumer then makes one read and shows the commit and change count.
2. These cases do not bump: first status, unchanged HEAD, HEAD already cached in the same repository, transient or incomplete status, rejected late status, and undefined cache.
3. A cached HEAD in a sibling repository does not suppress the reread, and a live commit that skips the cached repository head triggers one. Direct continuation and amend do not.
4. A snapshot that resolves after a live commit keeps the live row and schedules one follow-up read.
5. Existing reset, branch-switch, and normal commit-created behavior and tests remain unchanged.

## ASCII UI preview

UI-01 from the [plan](plan.md#ascii-ui-preview):

```text
BEFORE                                  AFTER
| Changes                        0 |    | Changes                        1 |
| Your changed files will appear   |    | Commits                          |
| here                             |    |  a1b2c3d  feat: add parser       |
```

The layout is the same on desktop and phone. There is no new copy.

## TDD

Write the `git-status-commits.test.ts` stale-empty-history case first. Confirm that it fails because the trigger stays `undefined`/0, then implement.

## Verification

Run from the repository root:

```bash
mise exec -- pnpm --dir apps/web exec vitest run lib/ws/handlers/git-status.test.ts lib/ws/handlers/git-status-commits.test.ts lib/state/slices/session-runtime/session-commits-refetch.test.ts hooks/domains/session/use-session-commits.test.ts hooks/domains/session/use-session-changes-count.test.ts lib/state/session-read-coordinator.test.ts
(cd apps && mise exec -- env NODE_OPTIONS='--dns-result-order=ipv4first --max-old-space-size=8192' pnpm --filter @kandev/web typecheck)
(cd apps && mise exec -- pnpm --filter @kandev/web lint)
mise exec -- pnpm --dir apps/web build:e2e
mise exec -- scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project chromium tests/git/git-changes-panel.spec.ts -- --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files and dependencies

- `apps/web/lib/ws/handlers/git-status.ts` and `git-status-commits.test.ts`
- `apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts`, `types.ts`, and `apps/web/lib/state/app-state-types.ts`
- `apps/web/lib/state/slices/session-runtime/session-commits-refetch.test.ts`
- `apps/web/hooks/domains/session/use-session-commits.ts` and its test
- No new dependencies.

## Results

Implemented the repository-scoped HEAD reconciliation path in `apps/web/lib/ws/handlers/git-status.ts`: the previous accepted repository HEAD is captured before `setGitStatus`, and `shouldReconcileCommits` runs only after a complete snapshot is accepted. It bumps the environment's commits refetch when the previous and next heads are nonempty and different, a commit list is cached, and the next HEAD is absent from that repository scope. `bumpEnvironmentCommitsRefetch` was added to the session-runtime slice, its slice types, and `AppState`; `bumpSessionCommitsRefetch` shares the same counter helper.

`commit_created` also compares the incoming parent with the cached repository head. A parent that neither continues nor amends the head bumps the same trigger, so a lost intermediate commit cannot hide behind a later live HEAD. `useSessionCommits` now captures the cached commits array before an authoritative read and discards a snapshot whose array changed mid-flight, letting `SessionRead` schedule the existing shared follow-up read.

Focused Vitest coverage passed: 6 files / 109 tests, including the stale empty-history refetch, every no-extra-read case, sibling-repository scope, live commit gaps, amend and direct continuation, snapshot overlap, the environment counter, and remount convergence. Broader web coverage also passed: 85 WS handler files / 932 tests and 146 session/session-runtime hook files / 1,377 tests. Web typecheck, web lint, Prettier, documentation validation, specification lint, and `git diff --check` passed.

Verification remains pending for the required full `git-changes-panel` E2E run. It passed 21 of 22 tests in two consecutive runs. The remaining `keeps a one-commit local-ahead contribution pushable` case is a pre-existing timing flake in this local environment: after its neighbor test it reaches provider `details_unavailable` because the checkout changes during Git status capture. It fails the same way on the base revision, passes in isolation, and no code in this package touches that capture path; no semantic-drop closure was logged during the failing runs. The targeted real-time external-commit E2E passed with retries disabled.
