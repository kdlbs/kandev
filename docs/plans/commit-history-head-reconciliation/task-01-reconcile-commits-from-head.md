---
id: "01-reconcile-commits-from-head"
title: "Reread session commits when Git status reports an unseen HEAD"
status: done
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

- Add the pure helper `shouldReconcileCommits` and the HEAD comparison in the `status_update` path of `apps/web/lib/ws/handlers/git-status.ts`. Capture the previous HEAD before `setGitStatus` and act only on an accepted complete snapshot.
- Add `bumpEnvironmentCommitsRefetch(environmentId)` to the session-runtime slice and its types. `bumpSessionCommitsRefetch` resolves the environment and delegates to it.
- Exclusions: backend, wire format, sidebar, top bar, session state, and any timer or polling.

## Acceptance

1. A cached empty history plus a status with a new, uncached HEAD increments the environment trigger. A remounted Changes consumer then makes one read and shows the commit and change count.
2. These cases do not bump: first status, unchanged HEAD, HEAD already cached, transient or incomplete status, rejected late status, and undefined cache.
3. Existing reset, branch-switch, and commit-created behavior and tests remain unchanged.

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
mise exec -- pnpm --dir apps/web exec vitest run lib/ws/handlers/git-status.test.ts lib/ws/handlers/git-status-commits.test.ts hooks/domains/session/use-session-commits.test.ts hooks/domains/session/use-session-changes-count.test.ts lib/state/session-read-coordinator.test.ts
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
- `apps/web/hooks/domains/session/use-session-commits.test.ts`
- No new dependencies.

## Results

Implemented the HEAD reconciliation path in `apps/web/lib/ws/handlers/git-status.ts`: the previous accepted repository HEAD is captured before `setGitStatus`, and `shouldReconcileCommits` runs only after a complete snapshot is accepted. It bumps the environment's commits refetch when the previous and next heads are nonempty and different, a commit list is cached, and the next HEAD is absent from that list. `bumpEnvironmentCommitsRefetch` was added to the session-runtime slice, its slice types, and `AppState`; `bumpSessionCommitsRefetch` shares the same counter helper.

Focused Vitest coverage passed: 6 files / 95 tests, including the stale empty-history refetch, every no-extra-read case, multi-repo scope, the environment counter, and remount convergence where one reread returns the commit and `useSessionChangesCount` reports 1. Broader web coverage also passed: 24 session-runtime files / 179 tests, 85 WS handler files / 919 tests, and 122 session hook files / 1,197 tests. Web typecheck, web lint, Prettier, the E2E production build, documentation validation, specification lint, and `git diff --check` passed.

The targeted real-time external-commit E2E passed with retries disabled. The full `git-changes-panel` spec passed 21 of 22 tests in two consecutive runs. The remaining `keeps a one-commit local-ahead contribution pushable` case is a pre-existing timing flake in this local environment: after its neighbor test it reaches provider `details_unavailable` because the checkout changes during Git status capture. It fails the same way on the base revision, passes in isolation, and no code in this package touches that capture path; no semantic-drop closure was logged during the failing runs.
